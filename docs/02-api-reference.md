# 2. API reference

Base URL: `https://payernex.com/api/v1`. Every request needs `Authorization: Bearer YOUR_API_KEY`.

- [Response format](#response-format)
- [Errors](#errors)
- [Create an order](#create-an-order) · `POST /create-order`
- [Retrieve an order](#retrieve-an-order) · `GET /order/{order_ref}`
- [List orders](#list-orders) · `GET /orders`
- [Cancel an order](#cancel-an-order) · `POST /cancel-order/{order_ref}`
- [Refunds](#refunds) · `POST /refunds`, `GET /refunds`
- [Order statuses](#order-statuses)
- [Card payments and fraud protection](#card-payments-and-fraud-protection)
- [Amounts and currencies](#amounts-and-currencies)
- [Hosted checkout](#hosted-checkout)
- [Express Wallet API](#express-wallet-api) · `POST /express_wallet`, deposits, customers

## Response format

- Order endpoints: success is `{"success": true, "data": {…}}`, an error is `{"error": "message"}` (no `success` field, so check the HTTP status).
- Express Wallet endpoints: success is `{"status": "success", "data": …}`, an error is `{"status": "error", "message": "…"}`.
- Timestamps are ISO 8601 in UTC (`2026-10-25T10:02:41.000Z`). Order amounts are JSON numbers. Express Wallet amounts are strings (`"49.90"`) so no precision is lost.

The SDKs in [`/sdk`](../sdk) handle both formats and throw an error with the HTTP status and message.

## Errors

| Status | Error | When |
|--------|-------|------|
| 401 | `API key required` | No `Authorization` header |
| 401 | `Invalid API key` | Wrong or regenerated key |
| 403 | `Account suspended` | The merchant account is disabled |
| 403 | `Merchant subscription expired. Please renew your plan.` | create-order with a live key and no active plan |
| 404 | `Order not found` | Unknown `order_ref`, another merchant's order, or a live/test key mismatch |
| 404 | `Not found` | Unknown `/api/…` path |
| 422 | `Valid amount is required (0.01 - 1,000,000)` | Bad or missing `amount` |
| 422 | `Invalid currency. Supported: USDT, BTC, ETH, BNB, BUSD, PKR, USD` | Unsupported `currency` |
| 422 | `ipn_url must be an absolute http(s) URL (max 500 characters)` | Same for `success_url`, `cancel_url` |
| 422 | `local_amount and customer_balance must be numbers` | |
| 422 | `customer_ref must be a string of at most 64 characters` | |
| 422 | `customer_country must be a 2-letter ISO country code (e.g. PK)` | |
| 422 | `Only pending orders can be cancelled` | cancel-order on a non-pending order |
| 429 | `Monthly order limit reached` (+ `current`, `max`) | Plan quota used up for this calendar month |
| 429 | `Too many requests, please slow down` | Rate limit (60/min per IP) |
| 500 | `Failed to create order` / `Failed to retrieve order` / `Failed to cancel order` | Unexpected server error |

Retry `429` after `Retry-After` seconds and `5xx` with a backoff. Don't retry `4xx` without changing the request.

---

## Create an order

`POST /api/v1/create-order`

Creates a `pending` order that expires in 30 minutes and returns the hosted `checkout_url`.

| Field | Type | Required | Description |
|-------|------|----------|-------------|
| `amount` | number or numeric string | yes | Greater than 0, at most 1,000,000, up to 8 decimals |
| `currency` | string | no | `USDT` (default), `BTC`, `ETH`, `BNB`, `BUSD`, `PKR`, `USD`. Case doesn't matter |
| `customer_id` | string ≤ 100 | no | Your reference for the buyer or invoice. Returned in the order and webhook |
| `customer_email` | string ≤ 255 | no | Buyer's email |
| `description` | string ≤ 500 | no | For example `Invoice #1042`. Returned in the order and webhook |
| `ipn_url` | URL ≤ 500 | no | Webhook URL for this order. **Recommended**: send it on every order |
| `success_url` | URL ≤ 500 | no | Where the buyer goes after paying |
| `cancel_url` | URL ≤ 500 | no | "Return to site" link, and where the buyer goes if the order expires |
| `local_amount` | number (2 dp) | no | Same price in the buyer's local currency, for example the PKR total for a bank transfer |
| `local_currency` | string ≤ 10 | no | Currency of `local_amount`, for example `PKR`. Used to decide which gateways the checkout shows |
| `gateway_id` | integer | no | One of your active gateways to attach first. The buyer can still pick any eligible gateway |
| `customer_balance` | number (2 dp) | no | The buyer's balance on your site; the checkout shows it (handy for wallet top-ups) |
| `source_website` | string ≤ 255 | no | Stored for your reference |
| `customer_ref` | string ≤ 64 | no | Your ID for the buyer. On card payments it goes into the Stripe PaymentIntent metadata |
| `customer_country` | ISO-2 string | no | Country of the buyer's verified ID (`PK`). On card payments it goes into Stripe metadata as `kyc_country` |

Text longer than its limit is cut to fit, except URLs, `customer_ref` and `customer_country`, which are rejected with `422`.

Response `201`:

```json
{
  "success": true,
  "data": {
    "order_ref": "ORD-9F2C61D04B7A3E58",
    "note_code": "482139",
    "amount": 25,
    "currency": "USDT",
    "status": "pending",
    "checkout_url": "https://payernex.com/checkout/…",
    "expires_at": "2026-10-25T10:32:41.000Z",
    "test": false
  }
}
```

When the attached gateway is a blockchain wallet, the response also has `wallet_address`, `network`, `token` and `gateway_type: "blockchain"`, and `amount` may have extra decimals (see [Amounts](#amounts-and-currencies)).

**Duplicates.** create-order has no idempotency key; each call creates a new order. Store the `order_ref` on your invoice before redirecting and reuse it while it is still `pending` and not expired. A stray duplicate does no harm: it expires after 30 minutes, or you can cancel it.

## Retrieve an order

`GET /api/v1/order/{order_ref}`

Use it to confirm a webhook before you fulfil, or to poll if you missed one.

```json
{
  "success": true,
  "data": {
    "order_ref": "ORD-9F2C61D04B7A3E58",
    "note_code": "482139",
    "amount": 25,
    "paid_amount": 25,
    "paid_currency": "USDT",
    "currency": "USDT",
    "status": "paid",
    "transaction_id": "432459971637714944",
    "customer_id": "user_1042",
    "customer_email": "buyer@example.com",
    "description": "Invoice #1042",
    "fee_charged": 0,
    "paid_at": "2026-10-25T10:14:03.000Z",
    "expires_at": "2026-10-25T10:32:41.000Z",
    "created_at": "2026-10-25T10:02:41.000Z",
    "test": false
  }
}
```

| Field | Description |
|-------|-------------|
| `paid_amount`, `paid_currency` | What was actually received. `null` until a payment is detected. It can be in another currency than `amount`, for example PKR for a bank transfer on a USDT order. Payments on a merchant's custom gateway are reported in your invoice's own currency (`local_currency` if you sent one). **Check these, not `amount`** |
| `status` | See [Order statuses](#order-statuses) |
| `transaction_id` | Payment reference, the same as in the webhook: blockchain hash → Binance order number → Binance internal ID → manual transaction ID → bank or card ID (bank transaction ID, UPI UTR, Stripe `pi_…`, other provider's ID) → `order_ref`. `null` until a payment is detected |
| `card`, `dispute` | Card (Stripe) orders only. See [Card payments](#card-payments-and-fraud-protection) |
| `failure_reason` | Only on a `failed` card order |

## List orders

`GET /api/v1/orders`

Newest first, same shape as Retrieve. A test key lists only test orders.

| Query | Description |
|-------|-------------|
| `status` | `pending`, `paid`, `manual_review`, `rejected`, `expired`, `cancelled` or `failed` |
| `created_from`, `created_to` | ISO 8601 date or date-time, both inclusive |
| `limit` | 1–100, default 20 |
| `before` | Pass the previous page's `next_before` to get the next page |

```json
{ "success": true, "data": { "orders": [ … ], "has_more": true, "next_before": "ORD-1B07E4A2C9D35F60" } }
```

## Cancel an order

`POST /api/v1/cancel-order/{order_ref}` (no body)

Moves a `pending` order to `cancelled`. Any other status returns `422`.

```json
{ "success": true, "data": { "order_ref": "ORD-9F2C61D04B7A3E58", "status": "cancelled", "message": "Order cancelled successfully" } }
```

A cancelled or expired order **can still become paid** if the buyer had already started paying through a card or global gateway and the money arrives later. Always honour a verified `paid` webhook.

## Refunds

`POST /api/v1/refunds`

Refunds a paid order through the gateway that took it. Available for Stripe payments on your own Stripe gateway. For bank, Binance and crypto, send the money back yourself.

| Field | Required | Description |
|-------|----------|-------------|
| `order_ref` | yes | The order to refund |
| `amount` | no | In the charged currency. Leave it out to refund everything still refundable. Partial refunds can repeat until the total is used |
| `reason` | no | ≤ 255 characters |
| `idempotency_key` | no | ≤ 64 characters. Retrying with the same key returns the first refund (HTTP 200). Reusing it for another order returns `409` |

```json
{
  "success": true,
  "data": {
    "order_ref": "ORD-9F2C61D04B7A3E58", "refund_id": 31, "amount": 10, "currency": "EUR",
    "status": "succeeded", "reason": "Partial refund", "error": null,
    "created_at": "2026-10-25T11:02:41.000Z"
  }
}
```

`status` is `succeeded`, `pending` or `failed` (HTTP 502, Stripe's reason in `error`). A succeeded or pending refund sends the `order.refunded` webhook event.

`GET /api/v1/refunds?order_ref={order_ref}` returns up to 100 refunds for the order, newest first.

## Order statuses

| Status | Meaning | Final? | Webhook |
|--------|---------|--------|---------|
| `pending` | Waiting for payment | no | – |
| `paid` | Payment confirmed (matched automatically, or approved by the merchant) | yes* | `payment.completed`, `order.paid` |
| `manual_review` | A payment arrived but the amount didn't match closely enough. The merchant approves (→ `paid`) or rejects | no | `order.review` (endpoints only) |
| `rejected` | The merchant rejected a `manual_review` payment | yes | – |
| `cancelled` | Cancelled with cancel-order | yes* | – |
| `expired` | Still pending after `expires_at` | yes* | `order.expired` (endpoints only) |
| `failed` | A card payment was refused after it went through (for example no 3D Secure while strict mode is on) and refunded in full | yes | – |

\* A card or global-gateway payment that arrives late can still move a `cancelled` or `expired` order to `paid`. A `paid` card order can later get a dispute (`payment.disputed`).

**Your mapping** (what most plugins do):

| PayerNex | Your invoice |
|----------|--------------|
| `paid` (verified) | Paid / processing / completed |
| `pending`, `manual_review` | Unpaid, waiting |
| `expired`, `cancelled`, `rejected`, `failed` | Unpaid (let the buyer try again with a new order) |

## Card payments and fraud protection

Card payments go through the merchant's own Stripe account. Two settings on each Stripe gateway (both on by default):

- **Require 3D Secure:** every card payment asks the card's bank to confirm the cardholder. An authenticated payment shifts fraud-chargeback liability to the card bank.
- **Only accept 3D Secure authenticated payments (strict):** a card payment that still succeeds without authentication is refunded in full, the order becomes `failed`, and no `payment.completed` is sent. Apple Pay and Google Pay count as authenticated.

A card order has these extra fields:

```json
"card": {
  "brand": "visa", "last4": "4242", "country": "PK", "funding": "debit", "wallet": null,
  "three_d_secure": { "result": "authenticated", "version": "2.2.0" },
  "liability_shift": true, "risk_level": "normal", "risk_score": 12, "cvc_check": "pass"
},
"dispute": null
```

`dispute` (when there is one): `status`, `reason`, `amount`, `currency`, `evidence_due_by`, `created_at`.

Send `customer_ref` and `customer_country` with create-order so you can write Stripe Radar rules such as `Review if :card_country: != ::kyc_country::`.

## Amounts and currencies

- `currency`: `USDT` (default), `BTC`, `ETH`, `BNB`, `BUSD`, `PKR`, `USD`.
- **Bank transfers:** also send `local_amount` + `local_currency` (for example the PKR total) so the buyer sees the amount to send. Without them the checkout converts the order amount itself.
- **Blockchain gateways (TRC20/BEP20 USDT):** on-chain payments have no memo, so PayerNex matches them by exact amount. It keeps your amount to 3 decimals and adds the smallest free extra (0.001, then 0.003, 0.005… while other orders on the same wallet are pending) so two pending orders never share an amount: 25 usually becomes 25.001. The buyer must send exactly that.
- **Binance Pay:** the buyer enters `note_code` as the note. A payment within 1% is accepted automatically; anything else goes to `manual_review`.
- **Express Wallet on the checkout:** the customer fee is added on top of the order amount so you still receive the full order amount.
- Always check `paid_amount` and `paid_currency`.

## Hosted checkout

- The buyer sees every active gateway on your account (plus gateways shared with you), filtered by each gateway's currency rules against `local_currency` (or `currency`). Card gateways are hidden below their minimum charge.
- When Express Wallet is set up and your plan includes it, **Express Wallet appears on the checkout as a payment method automatically** (live orders only). The buyer sees the exact amount to send and can add their exchange's withdrawal fee. Up to **$0.10 short** still pays the order (`payment.completed`); a larger shortfall goes to `manual_review` when the order expires (`order.review` on webhook endpoints). See [05-express-checkout.md](05-express-checkout.md#3-option-a-express-wallet-on-the-hosted-checkout-no-code).
- The page counts down to `expires_at` and updates itself when the payment is confirmed. Paid → redirect to `success_url`. Expired → "Return to site" link to `cancel_url`, redirect after 5 seconds.

---

## Express Wallet API

Express Wallet gives each of your customers one **permanent crypto deposit address**. The customer can send any amount of USDT or USDC at any time, without an order, and PayerNex tells your server who paid and how much. Full guide: [05-express-checkout.md](05-express-checkout.md).

These endpoints need the **live** key. The test key gets `400` (the addresses are real).

### Create or fetch a customer address

`POST /api/v1/express_wallet` (also `/api/v1/express-wallet`)

Idempotent: the same `merchant_client_id` always returns the same address. Call it every time the customer opens your "add funds" or pay page.

| Field | Required | Description |
|-------|----------|-------------|
| `merchant_client_id` | yes | Your stable customer ID (user ID or username), ≤ 100 characters, no control characters. Must not start with `checkout:` (reserved). Deposits are credited to this ID |
| `merchant_client_email` | no | Shown in your dashboard, ≤ 191 characters |
| `merchant_client_name` | no | Shown in your dashboard |
| `ipn_url` | no | Where `express_wallet.paid` is POSTed for this customer. **Send it on every call** |
| `success_url` | no | The hosted page goes here a few seconds after a deposit, when it is opened as a full page (not in an iframe or popup) |
| `fail_url` | no | Stored for your reference |

Response `200`:

```json
{
  "status": "success",
  "data": {
    "merchant_client_id": "1042",
    "address": "0x67BA74348b412A8F4493FDD63eaD9C5Ea5b10Bf0",
    "networks": [
      { "network": "bsc", "name": "Binance [BEP-20]", "address": "0x67BA…0Bf0", "tokens": ["USDT", "USDC"], "fee": { "percent": 0, "fixed": 0.1 } },
      { "network": "polygon", "name": "Polygon", "address": "0x67BA…0Bf0", "tokens": ["USDT", "USDC"], "fee": { "percent": 0, "fixed": 0.1 } },
      { "network": "tron", "name": "Tron [TRC-20]", "address": "TXyz…9Pq", "tokens": ["USDT"], "fee": { "percent": 0, "fixed": 1 } }
    ],
    "min_deposit": 10,
    "fee": { "percent": 0, "fixed": 0.1 },
    "order_url": "https://payernex.com/express/3f9c…"
  }
}
```

| Error | Meaning |
|-------|---------|
| `400` | Called with the test key |
| `403` `Express Wallet is not included in your plan.` / `Your subscription has expired.` | Plan problem |
| `409` `Set up your Express Wallet settlement address…` | Express Wallet not set up or switched off |
| `409` `No Express Wallet network is enabled.` | Enable at least one network |
| `422` | Invalid field |

`fee` is the merchant's default customer fee, deducted from what the customer is credited. A merchant can set a **different fee per network** (for example a higher one on Tron or Ethereum), so each entry of `networks[]` carries its own `fee` (`percent` + `fixed` USD): show the fee of the network the customer picks. The fee actually taken from a deposit is the `fee` field of `express_wallet.paid`.

`min_deposit` is the merchant's minimum per deposit; **`0` = no minimum**. Deposits up to **$0.10 short** of the minimum still count, because exchanges often take their withdrawal fee from the amount.

#### Networks

| Network | `network` value | Tokens | Address |
|---------|-----------------|--------|---------|
| BNB Smart Chain (BEP-20) | `bsc` | USDT, USDC | `0x…` (same on all EVM networks) |
| Polygon | `polygon` | USDT, USDC | same `0x…` |
| Base | `base` | USDC, USDT | same `0x…` |
| Arbitrum One | `arbitrum` | USDT, USDC | same `0x…` |
| OP Mainnet | `optimism` | USDT, USDC | same `0x…` |
| Avalanche C-Chain | `avalanche` | USDT, USDC | same `0x…` |
| opBNB | `opbnb` | USDT | same `0x…` |
| Ethereum (ERC-20) | `ethereum` | USDT, USDC | same `0x…` |
| Tron (TRC-20) | `tron` | USDT | its **own** `T…` address |

A network appears in `networks[]` only when PayerNex has switched it on **and** the merchant ticked it (Tron also needs the merchant's TRON wallet). Always show each entry with **its own** `address`, and never reject a `network` value you don't recognise: new networks are added over time.

### Read deposits

`GET /api/v1/express-wallet/deposits/{deposit_id}`: one deposit. Use it to confirm a webhook before crediting.

`GET /api/v1/express-wallet/deposits?since_id={id}&limit=50&client_id={merchant_client_id}`: deposits **oldest first**, `limit` 1–100 (default 50). Keep the highest `deposit_id` you processed and ask for newer ones to catch anything a missed webhook didn't deliver.

Deposit object:

```json
{
  "deposit_id": 581,
  "merchant_client_id": "1042",
  "network": "bsc",
  "network_name": "Binance [BEP-20]",
  "token": "USDT",
  "amount": "50",
  "fee": "0.10",
  "credited_amount": "49.90",
  "currency": "USD",
  "status": "credited",
  "tx_hash": "0x21fc…954f",
  "log_index": 0,
  "explorer_url": "https://bscscan.com/tx/0x21fc…954f",
  "swept": true,
  "created_at": "2026-11-14T08:25:00.640Z"
}
```

| `status` | Meaning | Credit the customer? |
|----------|---------|----------------------|
| `credited` | Confirmed on-chain and at least the minimum | **Yes**, `credited_amount` USD, once per `deposit_id` |
| `dust` | "Below minimum": more than $0.10 short of the merchant's minimum deposit, or nothing left after the customer fee. No webhook is sent. The funds still reach the merchant's wallet | No (or handle it by hand) |
| `unclaimed` | Arrived while Express Wallet or the account was inactive. Funds still reach your wallet | No (contact support or handle it by hand) |

Only `credited` deposits send `express_wallet.paid`.

### Read a customer

`GET /api/v1/express-wallet/customers/{merchant_client_id}`: the customer's networks and addresses, `order_url`, and their last 20 deposits. `404` if the customer doesn't exist yet.

Next: [03-webhooks.md](03-webhooks.md).
