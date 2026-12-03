<?php
// Pay button: reuse the pending order for this invoice, or create one, then redirect.
require __DIR__ . '/bootstrap.php';
if ($_SERVER['REQUEST_METHOD'] !== 'POST') { http_response_code(405); exit; }

$st = db()->prepare('SELECT * FROM invoices WHERE id = ?');
$st->execute([(int) ($_POST['invoice'] ?? 0)]);
$invoice = $st->fetch(PDO::FETCH_ASSOC);
if (!$invoice) { http_response_code(404); exit('No such invoice'); }
if ($invoice['paid']) { header('Location: index.php'); exit; }

try {
    if ($invoice['order_ref'] && strtotime($invoice['expires_at']) > time() + 120) {
        $existing = $pnx->getOrder($invoice['order_ref']);
        if ($existing['status'] === 'pending') { header('Location: ' . $invoice['checkout_url']); exit; }
    }
    $order = $pnx->createOrder([
        'amount'      => (float) $invoice['total'],
        'currency'    => $invoice['currency'],
        'customer_id' => 'PHPDEMO-' . $invoice['id'],
        'description' => 'Invoice #' . $invoice['id'],
        'ipn_url'     => $config['public_url'] . '/webhook.php',
        'success_url' => $config['public_url'] . '/return.php?invoice=' . $invoice['id'],
        'cancel_url'  => $config['public_url'] . '/index.php',
        'customer_ref'=> $invoice['user_id'],
    ]);
    // Save BEFORE redirecting.
    db()->prepare('UPDATE invoices SET order_ref = ?, checkout_url = ?, expires_at = ?, pay_amount = ?, pay_currency = ? WHERE id = ?')
        ->execute([$order['order_ref'], $order['checkout_url'], $order['expires_at'], $order['amount'], $order['currency'], $invoice['id']]);
    header('Location: ' . $order['checkout_url']);
} catch (PayerNex\PayerNexException $e) {
    error_log('[payernex] create-order ' . $e->getCode() . ' ' . $e->getMessage());
    http_response_code(502);
    echo 'This payment method is unavailable right now. Please try again.';
}
