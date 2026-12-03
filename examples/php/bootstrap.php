<?php
// Shared setup: config, SDK clients and a tiny SQLite database.
declare(strict_types=1);

require __DIR__ . '/../../sdk/php/PayerNex.php';

$cfgFile = file_exists(__DIR__ . '/config.php') ? __DIR__ . '/config.php' : __DIR__ . '/config.example.php';
$config = require $cfgFile;

$base = getenv('PAYERNEX_BASE_URL') ?: 'https://payernex.com';   // only for a mock server
$pnx = new PayerNex\Client($config['api_key'], $base);
$pnxLive = new PayerNex\Client($config['live_api_key'] ?: $config['api_key'], $base);

function db(): PDO
{
    static $pdo = null;
    if ($pdo) return $pdo;
    global $config;
    if (!is_dir(dirname($config['db']))) mkdir(dirname($config['db']), 0700, true);
    $pdo = new PDO('sqlite:' . $config['db'], null, null, [PDO::ATTR_ERRMODE => PDO::ERRMODE_EXCEPTION]);
    $pdo->exec('CREATE TABLE IF NOT EXISTS invoices (
        id INTEGER PRIMARY KEY, user_id TEXT NOT NULL, total REAL NOT NULL, currency TEXT NOT NULL,
        paid INTEGER NOT NULL DEFAULT 0, needs_review INTEGER NOT NULL DEFAULT 0,
        order_ref TEXT UNIQUE, checkout_url TEXT, expires_at TEXT, pay_amount REAL, pay_currency TEXT,
        transaction_id TEXT)');
    $pdo->exec('CREATE TABLE IF NOT EXISTS users (id TEXT PRIMARY KEY, name TEXT, email TEXT, balance REAL NOT NULL DEFAULT 0)');
    // UNIQUE deposit_id: a repeated webhook can never credit twice.
    $pdo->exec('CREATE TABLE IF NOT EXISTS payernex_deposits (
        deposit_id INTEGER PRIMARY KEY, client_id TEXT NOT NULL, credited_amount REAL NOT NULL,
        tx_hash TEXT, created_at TEXT DEFAULT CURRENT_TIMESTAMP)');
    $pdo->exec("INSERT OR IGNORE INTO users (id, name, email) VALUES ('42', 'Demo User', 'demo@example.com')");
    $pdo->exec("INSERT OR IGNORE INTO invoices (id, user_id, total, currency) VALUES (1001, '42', 5, 'USD')");
    return $pdo;
}

/** Marks an invoice paid if the API order really is paid. Same code for webhook, return page and cron. */
function apply_paid_order(array $invoice, array $order, ?string $transactionId): string
{
    global $config;
    if ((int) $invoice['paid'] === 1) return 'already paid';
    if (($order['status'] ?? '') !== 'paid') return 'not-paid';
    if (!empty($order['test']) && !$config['accept_test_payments']) return 'test payment ignored';
    if (($order['paid_currency'] ?? '') !== $invoice['pay_currency']
        || (float) $order['paid_amount'] + 0.01 < (float) $invoice['pay_amount']) {
        db()->prepare('UPDATE invoices SET needs_review = 1 WHERE id = ?')->execute([$invoice['id']]);
        return 'needs review';
    }
    // "AND paid = 0" makes the update itself idempotent.
    $st = db()->prepare('UPDATE invoices SET paid = 1, transaction_id = ? WHERE id = ? AND paid = 0');
    $st->execute([$transactionId ?: $order['order_ref'], $invoice['id']]);
    return $st->rowCount() ? 'ok' : 'already paid';
}

/** Credits one confirmed Express Wallet deposit exactly once. */
function credit_deposit(array $dep): string
{
    if (($dep['status'] ?? '') !== 'credited') return 'not credited';
    $pdo = db();
    $user = $pdo->prepare('SELECT id FROM users WHERE id = ?');
    $user->execute([(string) $dep['merchant_client_id']]);
    if (!$user->fetch()) return 'unknown customer';

    $pdo->beginTransaction();
    try {
        $ins = $pdo->prepare('INSERT OR IGNORE INTO payernex_deposits (deposit_id, client_id, credited_amount, tx_hash) VALUES (?, ?, ?, ?)');
        $ins->execute([(int) $dep['deposit_id'], (string) $dep['merchant_client_id'], (float) $dep['credited_amount'], $dep['tx_hash'] ?? null]);
        if ($ins->rowCount() === 0) { $pdo->rollBack(); return 'already credited'; }
        $pdo->prepare('UPDATE users SET balance = balance + ? WHERE id = ?')
            ->execute([(float) $dep['credited_amount'], (string) $dep['merchant_client_id']]);
        $pdo->commit();
        return 'ok';
    } catch (Throwable $e) {
        $pdo->rollBack();
        throw $e;
    }
}

function h($s): string { return htmlspecialchars((string) $s, ENT_QUOTES, 'UTF-8'); }
