<?php
// Copy to config.php (never commit config.php) and fill in your values.
return [
    'api_key'              => getenv('PAYERNEX_API_KEY') ?: 'test_your_test_key_here',
    'live_api_key'         => getenv('PAYERNEX_LIVE_API_KEY') ?: '',   // Express Wallet needs the live key
    'webhook_secret'       => getenv('PAYERNEX_WEBHOOK_SECRET') ?: 'your_64_char_webhook_secret',
    'public_url'           => getenv('PUBLIC_URL') ?: 'https://your-site.example/payernex-example', // no trailing slash
    'accept_test_payments' => true,                                  // false in production
    'db'                   => __DIR__ . '/data/example.sqlite',      // keep outside the web root in production
];
