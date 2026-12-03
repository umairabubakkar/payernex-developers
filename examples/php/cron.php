<?php
// Run every 5 minutes (php cron.php): catches webhooks your server missed.
require __DIR__ . '/bootstrap.php';
if (PHP_SAPI !== 'cli') { http_response_code(403); exit; }

$rows = db()->query("SELECT * FROM invoices WHERE paid = 0 AND order_ref IS NOT NULL")->fetchAll(PDO::FETCH_ASSOC);
foreach ($rows as $invoice) {
    try { echo $invoice['id'], ': ', apply_paid_order($invoice, $pnx->getOrder($invoice['order_ref']), null), PHP_EOL; }
    catch (Throwable $e) { echo $invoice['id'], ': ', $e->getMessage(), PHP_EOL; }
}

if ($config['live_api_key']) {
    $since = (int) db()->query('SELECT COALESCE(MAX(deposit_id), 0) FROM payernex_deposits')->fetchColumn();
    foreach ($pnxLive->listExpressDeposits(['since_id' => $since, 'limit' => 100]) as $dep) {
        echo 'deposit ', $dep['deposit_id'], ': ', credit_deposit($dep), PHP_EOL;
    }
}
