# 3. Webhooks

PayerNex tells your server about payments with signed HTTP POST requests. Never fulfil an order from a browser redirect; fulfil it from a verified webhook, confirmed with the API.

## 3.1 Two kinds of notification

| | Order IPN (callback) | Webhook endpoints |
|--|----------------------|-------------------|
| Set up in | `ipn_url` on each order / Express customer, or **Dashboard → Developer → Callback URL** | **Dashboard → Developer → Webhooks → Add endpoint** (as many as you like) |
| Events | `payment.completed`, `payment.disputed`, `express_wallet.paid` | `order.paid`, `order.review`, `order.expired`, `order.refunded`, `payment.disputed`, `invoice.paid`, `transaction.unclaimed`, `express_wallet.paid` (pick per endpoint) |
| Signed with | Your account **Webhook Secret** (Dashboard → Developer) | That endpoint's own signing secret |
| Signature header | `X-Signature` | `X-PayerNex-Signature` |
| Event header | `X-Webhook-Event` | `X-PayerNex-Event` |
| Retries | Yes (see 3.8) | No, sent once |
| Best for | Your shop / plugin: one handler per integration | Extra systems: a backend, n8n, Zapier, Slack |

Plugins should use the **order IPN** and send `ipn_url` on every order and every Express customer. That way each installation gets its own notifications even when one merchant runs several sites.

**Which URL gets the order IPN:** the order's `ipn_url` → the callback URL on a shared gateway (when the order was paid through a gateway another merchant shared with you) → the account Callback URL. If none is set, no IPN is sent (endpoints still get `order.paid`).

**Express Wallet IPN** goes only to the customer's own `ipn_url` (from `POST /api/v1/express_wallet`), never to the account Callback URL. To receive every deposit in one place, also subscribe an endpoint to `express_wallet.paid`.

## 3.2 Signature

```
signature = lowercase_hex( HMAC_SHA256( key = secret, message = raw request body ) )
```

- The key is the secret **exactly as shown** (a 64-character hex string). Don't hex-decode it.
- The message is the **raw bytes** of the body as received. Don't parse and re-encode the JSON first.
- No `sha256=` prefix, no timestamp, no URL, no headers are signed.
- Compare in constant time (`hash_equals` in PHP, `crypto.timingSafeEqual` in Node, `hmac.compare_digest` in Python).
- Reply `401` to a bad signature.

Because no timestamp is signed, a captured request could be replayed. Make your handler **idempotent**: process each `order_ref` (or `deposit_id`) once and return `200` for repeats. And confirm with the API before you fulfil.

### Node.js (Express)

```js
const crypto = require('crypto');
app.post('/payernex/webhook', express.raw({ type: '*/*' }), async (req, res) => {
  const expected = crypto.createHmac('sha256', process.env.PAYERNEX_WEBHOOK_SECRET).update(req.body).digest('hex');
  const got = String(req.get('X-Signature') || '');
  if (got.length !== expected.length || !crypto.timingSafeEqual(Buffer.from(got), Buffer.from(expected))) {
    return res.status(401).send('invalid signature');
  }
  const event = JSON.parse(req.body.toString('utf8'));
  // ...
  res.sendStatus(200);
});
```

Mount the webhook route with `express.raw()` **before** any global `express.json()`, or `req.body` will already be parsed and the signature check will fail.

### PHP

```php
$raw = file_get_contents('php://input');
$expected = hash_hmac('sha256', $raw, getenv('PAYERNEX_WEBHOOK_SECRET'));
if ($raw === '' || !hash_equals($expected, $_SERVER['HTTP_X_SIGNATURE'] ?? '')) {
    http_response_code(401); exit('invalid signature');
}
$event = json_decode($raw, true);
```

### Python (Flask)

```python
raw = request.get_data()
expected = hmac.new(os.environ["PAYERNEX_WEBHOOK_SECRET"].encode(), raw, hashlib.sha256).hexdigest()
if not hmac.compare_digest(expected, request.headers.get("X-Signature", "")):
    abort(401)
event = json.loads(raw)
```

### Go (net/http)

```go
raw, _ := io.ReadAll(io.LimitReader(r.Body, 1<<20))
m := hmac.New(sha256.New, []byte(os.Getenv("PAYERNEX_WEBHOOK_SECRET")))
m.Write(raw)
expected := hex.EncodeToString(m.Sum(nil))
if !hmac.Equal([]byte(expected), []byte(r.Header.Get("X-Signature"))) {
	http.Error(w, "invalid signature", http.StatusUnauthorized)
	return
}
```

Or use the SDKs, which check and decode in one step: `PayerNex.parseWebhook(raw, signature, secret)` (Node, PHP, Python) or `payernex.ParseWebhook(raw, signature, secret, &event)` (Go).

## 3.3 `payment.completed` (order IPN)

```
POST {ipn_url}
Content-Type: application/json
X-Signature: 3f1c…e9a0
X-Webhook-Event: payment.completed
```

```json
{
  "event": "payment.completed",
  "order_ref": "ORD-9F2C61D04B7A3E58",
  "amount": 25,
  "paid_amount": 25,
  "currency": "USDT",
  "paid_currency": "USDT",
  "status": "paid",
  "transaction_id": "432459971637714944",
  "binance_internal_id": "P_A214MP961HN71116",
  "binance_order_no": "432459971637714944",
  "customer_id": "user_1042",
  "customer_email": "buyer@example.com",
  "description": "Invoice #1042",
  "fee_charged": 0,
  "paid_at": "2026-10-25T10:14:03.000Z",
  "created_at": "2026-10-25T10:02:41.000Z"
}
```

| Field | Notes |
|-------|-------|
| `transaction_id` | Best payment reference: blockchain hash → Binance order number → Binance internal ID → manual transaction ID → bank or card ID (bank transaction ID, UPI UTR, Stripe `pi_…`, other provider's ID) → `order_ref` |
| `binance_internal_id`, `binance_order_no` | `null` for non-Binance payments |
| `card` | Only on card (Stripe) payments; same object as the order API |
| `test` | `true` on test orders. Never deliver real goods for a test notification |

**Handler recipe**

1. Verify `X-Signature` against the raw body. Bad → `401`.
2. If `event` isn't one you handle → `200` and stop.
3. Find your invoice by `order_ref` (not by `customer_id` or `description` alone). Unknown → `200` and log it.
4. Already paid → `200` and stop (idempotency).
5. `GET /api/v1/order/{order_ref}` with your key. Use **its** `status`, `paid_amount`, `paid_currency`.
6. `status` must be `paid`; `paid_currency` must be what you expect and `paid_amount` at least the invoice amount (allow for rounding). Otherwise flag the invoice for review. `paid_amount` never includes a customer fee the merchant charges on a bank or UPI gateway (or a card surcharge): that fee is the merchant's, not the customer's credit.
7. Mark the invoice paid, store `transaction_id`, reply `200` within 15 seconds. Do slow work (emails, provisioning) after replying or in a queue.

## 3.4 `express_wallet.paid`

Sent once per **credited** deposit, after the blockchain confirms it.

```
POST {customer's ipn_url}
Content-Type: application/json
X-Signature: 9b04…7c1d
X-PayerNex-Signature: 9b04…7c1d        (same value)
X-Webhook-Event: express_wallet.paid
```

```json
{
  "id": "evt_ew_581",
  "type": "express_wallet.paid",
  "created_at": "2026-11-14T08:25:00.640Z",
  "data": {
    "deposit_id": 581,
    "merchant_client_id": "1042",
    "customer_name": "Jane Smith",
    "customer_email": "jane@example.com",
    "network": "bsc",
    "network_name": "Binance [BEP-20]",
    "token": "USDT",
    "amount": "50",
    "fee": "0.10",
    "credited_amount": "49.90",
    "currency": "USD",
    "address": "0x67BA74348b412A8F4493FDD63eaD9C5Ea5b10Bf0",
    "tx_hash": "0x21fc…954f",
    "log_index": 0,
    "block_number": "68213377",
    "from": "0x8894…",
    "explorer_url": "https://bscscan.com/tx/0x21fc…954f",
    "status": "credited"
  }
}
```

`network` can be any enabled network (`bsc`, `polygon`, `base`, `arbitrum`, `optimism`, `avalanche`, `opbnb`, `ethereum`, `tron`); don't reject values you don't know. On Tron, `address` and `from` are `T…` addresses and `explorer_url` points to Tronscan. Deposits below the merchant's minimum (`dust`) send no webhook.

Note the different shape: the event name is in `type` and the fields are inside `data`. It is signed with your account **Webhook Secret**, like `payment.completed`.

On a **webhook endpoint** subscribed to `express_wallet.paid`, the body is flat instead: the `data` fields plus `"event": "express_wallet.paid"` and `delivered_at`, signed with the endpoint's secret in `X-PayerNex-Signature`.

**Handler recipe**

1. Verify the signature against the raw body.
2. `type` must be `express_wallet.paid`.
3. If you already credited `data.deposit_id` → `200` and stop. Use a **unique database constraint** on `deposit_id`, not just a lookup, so two deliveries arriving together can't both credit.
4. Recommended: `GET /api/v1/express-wallet/deposits/{deposit_id}` and use its `status`, `merchant_client_id` and `credited_amount`.
5. `status` must be `credited`. Credit **`credited_amount` USD** (not `amount`) to `merchant_client_id`.
6. Reply `200`.

Full guide: [05-express-checkout.md](05-express-checkout.md).

## 3.5 `payment.disputed`

Sent to the order IPN URL (signed like `payment.completed`, `X-Webhook-Event: payment.disputed`) and to subscribed endpoints, when a buyer disputes a card payment and again when the dispute closes.

```json
{
  "event": "payment.disputed",
  "order_ref": "ORD-9F2C61D04B7A3E58",
  "transaction_id": "ORD-9F2C61D04B7A3E58",
  "amount": 25,
  "currency": "USD",
  "reason": "fraudulent",
  "status": "needs_response",
  "evidence_due_by": "2026-12-06T23:59:59.000Z"
}
```

`status` ends as `won` or `lost`. A good reaction: suspend the buyer's account or digital goods until it is won, and answer with evidence in Stripe before `evidence_due_by`. This event isn't retried; the order's `dispute` field always has the latest state. The merchant's Stripe webhook must include `charge.dispute.created` and `charge.dispute.closed`.

**Your handler must not treat `payment.disputed` as a payment.** Check `event` before anything else.

## 3.6 Webhook endpoint events

All endpoint events are signed with the endpoint's secret in `X-PayerNex-Signature`, have the event name in both `event` and `X-PayerNex-Event`, and include `delivered_at`.

| Event | When | Body |
|-------|------|------|
| `order.paid` | An order becomes paid | Same fields as `payment.completed` |
| `order.review` | A payment arrived but didn't match, or an Express Wallet checkout payment arrived more than $0.10 short and the order expired; waiting for the merchant | Same fields, `status: "manual_review"`. **Don't deliver goods** |
| `order.expired` | Payment window closed | Same fields, `status: "expired"` |
| `order.refunded` | A refund succeeded or is pending | `refund_id`, `amount`, `currency`, `status`, `reason`, `total_refunded`, `fully_refunded` |
| `payment.disputed` | Card dispute opened or closed | As above |
| `invoice.paid` | A PayerNex invoice was paid through its payment link | `invoice_number`, `amount`, `currency`, `customer_name`, `customer_email`, `order_ref`, `paid_at` |
| `transaction.unclaimed` | A bank alert matched no pending order | Parsed alert fields (any can be `null`). From an India UPI gateway: `gateway_type: "upi"`, `currency: "INR"`, and `bank_tx_id` is the 12-digit UPI reference (UTR). From a custom gateway: `gateway_type: "custom"`, `currency` is that gateway's, and there is no raw text |
| `express_wallet.paid` | An Express Wallet deposit was credited | Flat deposit fields |
| `test.ping` | You pressed **Send test** on the endpoint | Use it to check your signature code |

## 3.7 Account payments (`money.in`, `money.out`)

On the Enterprise and Lifetime plans, each account in **Dashboard → Payment Inbox** can send its payments to a webhook of its own, for example to keep a record of expenses. The merchant chooses for each account whether money in, money out or both are sent.

```json
{
  "event": "money.out",
  "id": "msg_1042",
  "account": { "title": "My shop", "bank": "Bank Alfalah", "last4": "1234" },
  "amount": 1500,
  "currency": "PKR",
  "counterparty": "ALI KHAN",
  "reference": "FT0000000000TEST",
  "own_transfer": false,
  "sent_at": "2026-12-24T00:41:18.000Z",
  "received_at": "2026-12-24T00:41:20.000Z",
  "message": "PKR 1,500.00 sent to ALI KHAN ..."
}
```

- These events are for bookkeeping. Do not deliver goods because of `money.in`; use `order.paid` or `payment.completed`, which name the order.
- `counterparty` is who paid, or who was paid. It, `reference`, `sent_at` and `message` can be `null`.
- `own_transfer` comes with `money.out` only. `true` means that the money went to another account of the same merchant.
- Headers: `X-PayerNex-Event`, and `X-PayerNex-Signature` (HMAC-SHA256 of the raw body, lowercase hex) made with the webhook's own secret from the page **WhatsApp & Telegram**.
- Without a `2xx` answer it is sent again about every minute for one hour. Skip an `id` you already have.
- **Send test** posts the same fields with `"event": "test"`.

## 3.8 Delivery rules

| Rule | Behaviour |
|------|-----------|
| Method | `POST`, JSON body |
| Timeout | 15 seconds |
| Success | Any `2xx`. The response body is ignored |
| Redirects | Not followed. A `301/302` is a failure: use your final `https://` URL |
| `payment.completed` retries | Up to 5 more times, about 1 min, 5 min, 30 min, 2 h and 12 h apart |
| `express_wallet.paid` retries | Up to 7 more times, about 1 min, 5 min, 15 min, 1 h, 3 h, 6 h and 12 h apart (about 22 hours) |
| Endpoint events, `payment.disputed` | Sent once |
| Log | Every attempt and its HTTP status: **Dashboard → Developer → Webhooks → Recent deliveries**. Status `0` = connection failed or URL blocked |

**URL requirements.** `http(s)` only (use https), default port or 80/443/8080/8443, not `localhost` / `.local` / `.internal` / `.localhost`, and every IP the host resolves to must be public. Otherwise the delivery is recorded as blocked and nothing is sent. To test on your computer, use an HTTPS tunnel (see [04-testing.md](04-testing.md#3-receive-webhooks-on-your-computer)).

**Plan for missed webhooks.** If your server is down past the last retry, nothing is resent. Run a job every few minutes:
- orders: `GET /api/v1/order/{order_ref}` for your unpaid invoices until a little after `expires_at`;
- Express Wallet: `GET /api/v1/express-wallet/deposits?since_id={last processed}` and credit anything new (same idempotency rule).

## 3.9 Common mistakes

- Hashing a re-encoded body (`JSON.stringify(req.body)` after `express.json()`, `json_encode(json_decode($raw))`).
- Using the API key instead of the Webhook Secret, or the account secret for an endpoint delivery.
- Trusting the webhook's amount instead of the API's.
- Crediting a deposit twice because two retries arrived together (use a unique constraint).
- Treating `order.review`, `order.expired` or `payment.disputed` as a payment.
- Page caching or a WAF blocking POSTs to the webhook URL (exclude it).
- Answering with a redirect (for example `http` → `https`, or a trailing-slash redirect).

Next: [04-testing.md](04-testing.md).
