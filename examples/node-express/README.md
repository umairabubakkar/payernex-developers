# Node.js + Express example

A small shop that shows both required parts of a PayerNex integration:

1. **Invoice payment**: `POST /pay/:invoiceId` → hosted checkout → `POST /payernex/webhook` → invoice paid once.
2. **Express Checkout**: "Add funds" → `POST /api/add-funds` → `order_url` in a popup or iframe → `POST /payernex/express-ipn` → balance credited once.

It also has a return page that confirms with the API, and a catch-up job for missed webhooks.

## Run it

```bash
cd examples/node-express
npm install
export PAYERNEX_API_KEY=test_...                 # Dashboard → Developer → test key
export PAYERNEX_WEBHOOK_SECRET=...               # Dashboard → Developer → Webhook Secret
export PAYERNEX_LIVE_API_KEY=...                 # optional, needed for Express Wallet
export ACCEPT_TEST_PAYMENTS=1
# PayerNex must reach your webhooks, so start a tunnel and use its URL:
cloudflared tunnel --url http://localhost:3000   # in another terminal
export PUBLIC_URL=https://<your-tunnel-host>
npm start
```

Open `http://localhost:3000`:

- **Pay with PayerNex** → test checkout → **Simulate successful payment** → you're sent back to the return page, which shows "Payment received".
- **Add funds** → the Express Wallet page opens. Send a small real deposit (see [docs/04-testing.md](../../docs/04-testing.md#4-testing-express-wallet)); the balance goes up once.

Test the handlers without PayerNex:

```bash
PAYERNEX_WEBHOOK_SECRET=$PAYERNEX_WEBHOOK_SECRET ../../tools/send-test-webhook.sh http://localhost:3000/payernex/webhook
PAYERNEX_WEBHOOK_SECRET=$PAYERNEX_WEBHOOK_SECRET ../../tools/send-test-express-ipn.sh http://localhost:3000/payernex/express-ipn 42 25
```

The first returns `unknown order` and the second `unknown deposit` (`409`): the signature passed, and the handlers refused fake references because the API doesn't know them. That is the correct behaviour.

## Moving it into your app

- Replace the in-memory maps with your database. Add **UNIQUE** indexes on `order_ref` and `deposit_id`, and update the balance in the same transaction as the insert.
- Take the user from your session in `/api/add-funds`, never from the request.
- Keep the two webhook routes **before** `express.json()`.
- Turn `ACCEPT_TEST_PAYMENTS` off in production.
