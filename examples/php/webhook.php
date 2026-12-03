<?php
// Order IPN: payment.completed (and payment.disputed).
require __DIR__ . '/bootstrap.php';

$raw = file_get_contents('php://input');   // the exact bytes PayerNex signed
try {
    $event = PayerNex\Client::parseWebhook($raw, $_SERVER['HTTP_X_SIGNATURE'] ?? '', $config['webhook_secret']);
} catch (PayerNex\PayerNexException $e) {
    http_response_code(401); exit('invalid signature');
}

if (($event['event'] ?? '') === 'payment.disputed') {
    error_log('[payernex] dispute ' . ($event['order_ref'] ?? '') . ' ' . ($event['status'] ?? ''));
    exit('ok');
}
if (($event['event'] ?? '') !== 'payment.completed') exit('ignored');

$st = db()->prepare('SELECT * FROM invoices WHERE order_ref = ?');
$st->execute([(string) ($event['order_ref'] ?? '')]);
$invoice = $st->fetch(PDO::FETCH_ASSOC);
if (!$invoice) exit('unknown order');            // not created by this site
if ($invoice['paid']) exit('already paid');

try {
    $order = $pnx->getOrder($invoice['order_ref']);   // trust the API, not the body
} catch (PayerNex\PayerNexException $e) {
    http_response_code(500); exit('retry later');     // PayerNex retries
}
$result = apply_paid_order($invoice, $order, $event['transaction_id'] ?? null);
if ($result === 'not-paid') http_response_code(409);
echo $result;
