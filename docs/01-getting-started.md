# 1. Getting started

This page takes you from a new account to your first paid test order.

## 1.1 What you need

| Item | Where to get it |
|------|-----------------|
| A PayerNex merchant account | [payernex.com/register](https://payernex.com/register), then verify your email |
| A plan | [payernex.com/pricing](https://payernex.com/pricing). Live orders through the API need an active subscription. Test orders don't. |
| At least one gateway | **Dashboard → Payments → Gateway Settings → Add gateway** (Binance Pay, bank / Raast, USDT TRC20/BEP20 wallet, Stripe and many more) |
| Express Wallet | **Dashboard → Payments → Express Wallet**. Required for every integration, see [05-express-checkout.md](05-express-checkout.md) |
| API key | **Dashboard → Developer**. 54 lowercase hex characters, no prefix |
| Test key | **Dashboard → Developer → Create test key**. Starts with `test_` |
| Webhook Secret | **Dashboard → Developer**. 64 hex characters. Used to sign every notification sent to your `ipn_url` |

Keep the API key, the test key and the Webhook Secret **on your server only**. Never put them in browser JavaScript, a mobile app, a public repository or a support ticket. Regenerating the API key in the dashboard stops the old one immediately.

## 1.2 Base URL and authentication

```
Base URL:      https://payernex.com
API prefix:    /api/v1
Auth header:   Authorization: Bearer YOUR_API_KEY
Content-Type:  application/json   (form-encoded bodies also work, max 1 MB)
```

- Always use `https://`. Plain HTTP gets a 301 redirect, and many HTTP clients drop the body and the `Authorization` header when they follow it.
- Write `Bearer` exactly: a capital B, then one space. Keys in the query string or body are not accepted.
- Rate limit: 60 requests per minute per client IP across all `/api/*` paths. Over the limit you get `429` with a `Retry-After` header.

## 1.3 Live key and test key

| | Live key | Test key (`test_…`) |
|--|----------|---------------------|
| Orders | Real orders, real money | Test orders (`"test": true`), no money moves |
| Checkout | Your real gateways | A test checkout with **Simulate successful payment** and **Simulate expiry** |
| Webhooks | Real notifications | The same notifications, with `"test": true` in the body |
| Subscription needed | Yes | No |
| Counts toward the monthly order limit | Yes | No (up to 500 test orders per 24 hours) |
| Sees orders of | Live orders only | Test orders only. A live key gets `404` for a test `order_ref` and the other way round |
| Express Wallet API | Yes | **No** (`400`): Express Wallet addresses are real on-chain addresses. See [04-testing.md](04-testing.md#4-testing-express-wallet) |

Build and test with the test key, then switch to the live key. Your code doesn't change, only the key.

## 1.4 Your first order

```bash
export PAYERNEX_KEY="test_..."   # your test key

curl -X POST https://payernex.com/api/v1/create-order \
  -H "Authorization: Bearer $PAYERNEX_KEY" \
  -H "Content-Type: application/json" \
  -d '{
    "amount": 25.00,
    "currency": "USD",
    "customer_id": "user_1042",
    "customer_email": "buyer@example.com",
    "description": "Invoice #1042",
    "ipn_url": "https://your-site.example/payernex/webhook",
    "success_url": "https://your-site.example/orders/1042/thanks",
    "cancel_url": "https://your-site.example/orders/1042"
  }'
```

Response (`201 Created`):

```json
{
  "success": true,
  "data": {
    "order_ref": "ORD-9F2C61D04B7A3E58",
    "note_code": "482139",
    "amount": 25,
    "currency": "USD",
    "status": "pending",
    "checkout_url": "https://payernex.com/checkout/…",
    "expires_at": "2026-10-25T10:32:41.000Z",
    "test": true
  }
}
```

1. **Save `order_ref` against your invoice before you redirect.** It is how you find the invoice when the webhook arrives.
2. Redirect the buyer to `checkout_url`. The order expires 30 minutes after it is created.
3. When the order is paid, PayerNex POSTs a signed `payment.completed` webhook to your `ipn_url` (see [03-webhooks.md](03-webhooks.md)).
4. Check the signature, call `GET /api/v1/order/{order_ref}`, and if its `status` is `paid`, mark your invoice paid **once**.
5. The buyer is sent back to your `success_url`. A visit to `success_url` is **not** proof of payment: anyone can open that URL. Only the verified webhook or the API is.

## 1.5 Same thing with the SDKs (Node.js, PHP, Python, Go)

Node.js:

```js
const { PayerNex } = require('./sdk/node/payernex');
const pnx = new PayerNex(process.env.PAYERNEX_API_KEY);

const order = await pnx.createOrder({
  amount: 25, currency: 'USD', description: 'Invoice #1042',
  ipn_url: 'https://your-site.example/payernex/webhook',
  success_url: 'https://your-site.example/orders/1042/thanks',
  cancel_url: 'https://your-site.example/orders/1042',
});
// save order.order_ref with invoice 1042, then:
res.redirect(order.checkout_url);
```

PHP:

```php
require __DIR__ . '/sdk/php/PayerNex.php';
$pnx = new PayerNex\Client(getenv('PAYERNEX_API_KEY'));

$order = $pnx->createOrder([
    'amount' => 25, 'currency' => 'USD', 'description' => 'Invoice #1042',
    'ipn_url' => 'https://your-site.example/payernex/webhook.php',
    'success_url' => 'https://your-site.example/orders/1042/thanks',
    'cancel_url' => 'https://your-site.example/orders/1042',
]);
// save $order['order_ref'] with invoice 1042, then:
header('Location: ' . $order['checkout_url']);
exit;
```

Python:

```python
from payernex import PayerNex
pnx = PayerNex(os.environ["PAYERNEX_API_KEY"])

order = pnx.create_order(amount=25, currency="USD", description="Invoice #1042",
                         ipn_url="https://your-site.example/payernex/webhook",
                         success_url="https://your-site.example/orders/1042/thanks",
                         cancel_url="https://your-site.example/orders/1042")
# save order["order_ref"] with invoice 1042, then redirect to order["checkout_url"]
```

Go:

```go
pnx := payernex.New(os.Getenv("PAYERNEX_API_KEY"))
order, err := pnx.CreateOrder(ctx, payernex.CreateOrderParams{
	Amount: 25, Currency: "USD", Description: "Invoice #1042",
	IPNURL:     "https://your-site.example/payernex/webhook",
	SuccessURL: "https://your-site.example/orders/1042/thanks",
	CancelURL:  "https://your-site.example/orders/1042",
})
// save order.OrderRef with invoice 1042, then:
http.Redirect(w, r, order.CheckoutURL, http.StatusFound)
```

## 1.6 Key words

| Word | Meaning |
|------|---------|
| `order_ref` | PayerNex's ID for an order: `ORD-` + 16 uppercase hex characters |
| `note_code` | 6-digit code the buyer types in the Binance Pay note so the payment matches the order. The checkout shows it |
| `checkout_url` | Hosted payment page for one order. Its ID is encrypted and can't be guessed |
| `ipn_url` | Your webhook URL for one order. It takes priority over the account Callback URL |
| `merchant_client_id` | Your own stable ID for a customer, used by Express Wallet |
| `deposit_id` | PayerNex's ID for one Express Wallet deposit. Use it as the idempotency key when you credit |

Next: [02-api-reference.md](02-api-reference.md).
