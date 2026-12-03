<?php
// Express Wallet IPN: express_wallet.paid. Credit credited_amount once per deposit_id.
require __DIR__ . '/bootstrap.php';

$raw = file_get_contents('php://input');
try {
    $event = PayerNex\Client::parseWebhook($raw, $_SERVER['HTTP_X_SIGNATURE'] ?? '', $config['webhook_secret']);
} catch (PayerNex\PayerNexException $e) {
    http_response_code(401); exit('invalid signature');
}
if (($event['type'] ?? '') !== 'express_wallet.paid' || empty($event['data']['deposit_id'])) exit('ignored');

try {
    $dep = $pnxLive->getExpressDeposit((int) $event['data']['deposit_id']);   // confirm with the API
} catch (PayerNex\PayerNexException $e) {
    http_response_code($e->getCode() === 404 ? 409 : 500);
    exit($e->getCode() === 404 ? 'unknown deposit' : 'retry later');
}
echo credit_deposit($dep);
