# Python + Flask example

Same flows as the other examples: invoice payment with the hosted checkout, and Express Checkout (add funds with crypto), with SQLite so every credit is idempotent.

```bash
cd examples/python-flask
python3 -m venv .venv && . .venv/bin/activate
pip install -r requirements.txt
export PAYERNEX_API_KEY=test_...  PAYERNEX_WEBHOOK_SECRET=...  ACCEPT_TEST_PAYMENTS=1
export PAYERNEX_LIVE_API_KEY=...          # optional, for Express Wallet
cloudflared tunnel --url http://localhost:5000   # another terminal
export PUBLIC_URL=https://<your-tunnel-host>
python app.py
```

Catch-up job (cron every 5 minutes): `flask --app app reconcile`.

Test the handlers without PayerNex:

```bash
PAYERNEX_WEBHOOK_SECRET=... ../../tools/send-test-webhook.sh http://localhost:5000/payernex/webhook
PAYERNEX_WEBHOOK_SECRET=... ../../tools/send-test-express-ipn.sh http://localhost:5000/payernex/express-ipn 42 25
```
