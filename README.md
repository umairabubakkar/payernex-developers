# PayerNex for Developers

Everything you need to accept payments with [PayerNex](https://payernex.com) on your own website, or to build a PayerNex plugin for any platform (a shop, billing panel, game panel, SaaS, anything that sells).

PayerNex is a payment gateway that runs on **your own accounts**: your Binance Pay, your bank account, your crypto wallets, your Stripe. PayerNex creates the order, shows a hosted checkout, confirms the payment, and tells your server with a signed webhook. Money goes straight to you.

> **Express Checkout is a required part of every PayerNex integration.** If you build a site integration or a plugin, also add Express Checkout (Express Wallet) so your customers can pay or top up with USDT/USDC from any wallet or exchange. See [docs/05-express-checkout.md](docs/05-express-checkout.md).

## What's in this repository

| Path | What it is |
|------|------------|
| [docs/01-getting-started.md](docs/01-getting-started.md) | Account, plan, gateways, API keys, live and test keys, your first order |
| [docs/02-api-reference.md](docs/02-api-reference.md) | Every REST endpoint, field, status and error |
| [docs/03-webhooks.md](docs/03-webhooks.md) | Payment notifications, signatures, retries, events |
| [docs/04-testing.md](docs/04-testing.md) | How to test everything: test keys, simulated payments, local webhooks, Express Wallet |
| [docs/05-express-checkout.md](docs/05-express-checkout.md) | **Required:** how to enable and integrate Express Checkout (Express Wallet) |
| [docs/06-build-a-plugin.md](docs/06-build-a-plugin.md) | How to build a custom PayerNex plugin for any platform |
| [docs/07-sdks-and-mcp.md](docs/07-sdks-and-mcp.md) | The Node.js, PHP and Python SDKs, and the MCP server for AI assistants |
| [docs/08-go-live-checklist.md](docs/08-go-live-checklist.md) | Go-live checklist and troubleshooting |
| [sdk/](sdk/) | SDKs with no dependencies: Node.js 18+, PHP 7.2+, Python 3.8+, Go 1.21+ |
| [examples/](examples/) | Working example integrations in Node.js (Express), PHP, Python (Flask) and Go (net/http), and a drop-in Express Checkout widget |
| [tools/](tools/) | Scripts that send correctly signed test webhooks to your own server |
| [postman/](postman/) | Postman collection for every endpoint |
| [mcp/](mcp/) | PayerNex MCP server (ask Claude or another AI assistant about your sales) |

## Languages

| | SDK | Example (orders + Express Checkout) | Tested |
|--|-----|-------------------------------------|--------|
| **Node.js** 18+ | [sdk/node/payernex.js](sdk/node/payernex.js) | [examples/node-express](examples/node-express) | ✔ |
| **PHP** 7.2+ | [sdk/php/PayerNex.php](sdk/php/PayerNex.php) | [examples/php](examples/php) | ✔ |
| **Python** 3.8+ | [sdk/python/payernex.py](sdk/python/payernex.py) | [examples/python-flask](examples/python-flask) | ✔ |
| **Go** 1.21+ | [sdk/go](sdk/go) | [examples/go](examples/go) | ✔ (`go test ./...`) |
| **Any language** | Plain HTTPS + JSON: [API reference](docs/02-api-reference.md) | [Postman collection](postman/PayerNex.postman_collection.json) | |

## How a payment works

```
 Your server                    PayerNex                         Buyer
 ───────────                    ────────                         ─────
 1. POST /api/v1/create-order ─▶ creates order, returns
                                 checkout_url
 2. redirect buyer ───────────────────────────────────────────▶ opens checkout_url
                                                                  pays with Binance Pay,
                                                                  bank, crypto, card or
                                                                  Express Wallet
                                 3. confirms the payment ◀──────
 4. ◀── signed webhook (payment.completed)
 5. GET /api/v1/order/{ref} ───▶ status: "paid"
 6. mark your invoice paid once
```

And Express Wallet (wallet top-ups, "add funds"):

```
 1. POST /api/v1/express_wallet  ─▶ the customer's own permanent deposit address + order_url
 2. show order_url in an iframe or popup; the customer sends USDT/USDC whenever they like
 3. ◀── signed webhook (express_wallet.paid) with deposit_id and credited_amount
 4. GET /api/v1/express-wallet/deposits/{deposit_id} ─▶ confirm, then credit the customer once
```

## Five-minute quickstart

1. Create an account at [payernex.com](https://payernex.com/register), choose a plan and add at least one gateway in **Dashboard → Gateway settings**.
2. In **Dashboard → Developer**, copy your **API key** and **Webhook Secret**, and create a **test key** (it starts with `test_`).
3. Create a test order:

```bash
curl -X POST https://payernex.com/api/v1/create-order \
  -H "Authorization: Bearer $PAYERNEX_TEST_KEY" \
  -H "Content-Type: application/json" \
  -d '{"amount": 5, "currency": "USD", "description": "Invoice #1001",
       "ipn_url": "https://your-site.example/payernex/webhook",
       "success_url": "https://your-site.example/thanks",
       "cancel_url": "https://your-site.example/cart"}'
```

4. Open the `checkout_url` from the response and press **Simulate successful payment**. Your `ipn_url` receives a signed `payment.completed` webhook with `"test": true`.
5. Follow [docs/04-testing.md](docs/04-testing.md), then [docs/05-express-checkout.md](docs/05-express-checkout.md), then go live with [docs/08-go-live-checklist.md](docs/08-go-live-checklist.md).

## Ready-made plugins

If your platform already has a plugin, you don't need to write code:

| Platform | Where |
|----------|-------|
| WooCommerce | [umairabubakkar/payernex-woocommerce-plugin](https://github.com/umairabubakkar/payernex-woocommerce-plugin) |
| Dhru Fusion (self-hosted) | [umairabubakkar/payernex-dhru-plugin](https://github.com/umairabubakkar/payernex-dhru-plugin) (includes Express Wallet "Quick Pay") |
| Dhru Fusion Pro | Built in: Custom Gateway with Post URL `https://payernex.com/api/v1/dhru-pro/checkout` |
| WHMCS | [payernex-whmcs.zip](https://payernex.com/downloads/payernex-whmcs.zip) |

These plugins are also good reference code when you build your own (see [docs/06-build-a-plugin.md](docs/06-build-a-plugin.md)).

## Links

- Online docs: <https://payernex.com/developers>
- API reference: <https://payernex.com/developers/api>
- Webhooks: <https://payernex.com/developers/webhooks>
- Support: support@payernex.com
- Security reports: see [SECURITY.md](SECURITY.md)

## License

The SDKs, examples and tools in this repository are released under the [MIT License](LICENSE). Use them in commercial and open-source projects.
