<?php
// Express Checkout: create or fetch the logged-in customer's permanent deposit address.
require __DIR__ . '/bootstrap.php';
header('Content-Type: application/json');
if ($_SERVER['REQUEST_METHOD'] !== 'POST') { http_response_code(405); exit; }

// In your app: the user from YOUR session, never from the request.
$user = db()->query("SELECT * FROM users WHERE id = '42'")->fetch(PDO::FETCH_ASSOC);
try {
    $w = $pnxLive->createExpressWallet([
        'merchant_client_id'    => (string) $user['id'],
        'merchant_client_email' => $user['email'],
        'merchant_client_name'  => $user['name'],
        'ipn_url'               => $config['public_url'] . '/express-ipn.php',
    ]);
    echo json_encode([
        'order_url' => $w['order_url'], 'address' => $w['address'], 'networks' => $w['networks'],
        'min_deposit' => $w['min_deposit'], 'fee' => $w['fee'],
    ], JSON_UNESCAPED_SLASHES);
} catch (PayerNex\PayerNexException $e) {
    error_log('[payernex] express_wallet ' . $e->getCode() . ' ' . $e->getMessage());
    http_response_code(503);
    echo json_encode(['error' => 'Crypto top-up is not available right now.']);
}
