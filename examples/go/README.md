# Go example

`net/http` only (Go 1.22+), using the [Go SDK](../../sdk/go). Same flows as the other examples: invoice payment with the hosted checkout, and Express Checkout (add funds with crypto).

```bash
cd examples/go
export PAYERNEX_API_KEY=test_...  PAYERNEX_WEBHOOK_SECRET=...  ACCEPT_TEST_PAYMENTS=1
export PAYERNEX_LIVE_API_KEY=...          # optional, for Express Wallet
cloudflared tunnel --url http://localhost:8080   # another terminal
export PUBLIC_URL=https://<your-tunnel-host>
go run .
```

Test the handlers without PayerNex:

```bash
PAYERNEX_WEBHOOK_SECRET=... ../../tools/send-test-webhook.sh http://localhost:8080/payernex/webhook
PAYERNEX_WEBHOOK_SECRET=... ../../tools/send-test-express-ipn.sh http://localhost:8080/payernex/express-ipn 42 25
```

The data lives in memory behind a mutex. In your app, use real tables with UNIQUE `order_ref` and `deposit_id`, and update the balance in the same transaction as the insert.
