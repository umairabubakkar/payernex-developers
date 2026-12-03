# PHP example

Plain PHP 7.4+ with `curl` and `pdo_sqlite`. No framework.

| File | What it does |
|------|--------------|
| `pay.php` | Pay button: reuses a pending order or creates one, saves `order_ref`, redirects to the checkout |
| `webhook.php` | Order IPN: verifies `X-Signature`, confirms with `GET /api/v1/order/{ref}`, marks the invoice paid once |
| `return.php` | `success_url`: confirms with the API if the webhook hasn't arrived yet |
| `add-funds.php` | **Express Checkout**: `POST /api/v1/express_wallet` for the logged-in user, returns `order_url` |
| `express-ipn.php` | **Express Checkout**: verifies the signature, confirms the deposit, credits `credited_amount` once (UNIQUE `deposit_id`) |
| `cron.php` | Catch-up job for missed webhooks (orders and deposits) |
| `bootstrap.php` | Config, SDK clients, SQLite tables, shared paid/credit logic |
| `payernex-express.js` | Copy of the [Express Checkout widget](../express-checkout-widget) |

## Run it

```bash
cd examples/php
cp config.example.php config.php      # fill in your keys, or use environment variables
php -S 127.0.0.1:8080
cloudflared tunnel --url http://127.0.0.1:8080   # PayerNex needs a public https URL for webhooks
```

Set `public_url` in `config.php` to the tunnel URL, open it, and press **Pay with PayerNex** (test key → **Simulate successful payment**).

Test the webhook handlers without PayerNex:

```bash
PAYERNEX_WEBHOOK_SECRET=... ../../tools/send-test-webhook.sh http://127.0.0.1:8080/webhook.php
PAYERNEX_WEBHOOK_SECRET=... ../../tools/send-test-express-ipn.sh http://127.0.0.1:8080/express-ipn.php 42 25
```

In production: keep `config.php` and the SQLite file outside the web root (or block them), set `accept_test_payments` to `false`, and run `php cron.php` every 5 minutes.
