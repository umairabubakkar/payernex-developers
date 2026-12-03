# 4. Testing your integration

Test every path before you switch to the live key. This page covers orders (with the test key), webhooks on your own computer, Express Wallet (which has no test key) and a full test plan.

## 1. Test mode for orders

1. **Dashboard → Developer → Create test key.** The key starts with `test_`. Keep it on your server like the live key.
2. Use it exactly like the live key. Every order endpoint works the same.
3. Orders created with it have `"test": true`, need no subscription, don't count toward your monthly limit (up to 500 test orders per 24 hours), and appear under **Dashboard → Orders → Test orders**.
4. Their `checkout_url` opens a **test checkout** with two buttons:
   - **Simulate successful payment**: the order becomes `paid`, your `ipn_url` gets a signed `payment.completed` with `"test": true`, endpoints get `order.paid`, and the buyer is sent to `success_url`.
   - **Simulate expiry**: the order becomes `expired`, endpoints get `order.expired`, and the buyer is sent to `cancel_url`.
5. A live key can't see test orders and a test key can't see live orders (`404`).

The SDKs tell you which key you are using: `pnx.testMode` (Node), `$pnx->isTestMode()` (PHP), `pnx.test_mode` (Python), `pnx.TestMode()` (Go).

> In your plugin, add an **"Accept test payments"** switch. When it is off, ignore any webhook or order with `"test": true`. This stops a test key that leaked into production from marking real invoices paid.

## 2. Test your webhook handler without PayerNex

The [`tools/`](../tools) folder sends a correctly signed request to any URL, so you can test your handler before you have a tunnel or an order:

```bash
# payment.completed
PAYERNEX_WEBHOOK_SECRET=your_webhook_secret \
  ./tools/send-test-webhook.sh http://localhost:3000/payernex/webhook ORD-0000000000000000

# express_wallet.paid
PAYERNEX_WEBHOOK_SECRET=your_webhook_secret \
  ./tools/send-test-express-ipn.sh http://localhost:3000/payernex/express-ipn 1042 25
```

Check that your handler:

- returns `200` for a correct signature and `401` when you change one character of the secret;
- returns `200` and does nothing the second time the same `order_ref` / `deposit_id` arrives;
- rejects the fake `order_ref` / `deposit_id` when it confirms with the API (that lookup returns `404`, which is correct: only real events pass the API check).

You can also test signatures with [`tools/verify-signature.js`](../tools/verify-signature.js) (`node tools/verify-signature.js <secret> <body-file> <signature>`).

## 3. Receive webhooks on your computer

PayerNex only delivers to public HTTPS URLs; `localhost` and private IPs are blocked. Expose your local server with any HTTPS tunnel, for example:

```bash
cloudflared tunnel --url http://localhost:3000
# or
ngrok http 3000
```

Use the public `https://…` URL as `ipn_url` when you create the test order, then press **Simulate successful payment**. Watch **Dashboard → Developer → Webhooks → Recent deliveries** for the status code your server returned.

For an endpoint: **Dashboard → Developer → Webhooks → Add endpoint**, pick events, then press **Send test** to receive a signed `test.ping`.

## 4. Testing Express Wallet

Express Wallet addresses are real smart-contract addresses on public blockchains, so **there is no test mode**: the test key gets `400`. Test it in three steps:

**Step 1. Your handler, offline.** Use `tools/send-test-express-ipn.sh` (section 2). Your handler must accept the signature, refuse to credit twice, and, if you confirm with the API, refuse the fake `deposit_id`.

**Step 2. Your page.** Call `POST /api/v1/express_wallet` with the live key and a test customer ID such as `test-user-1`. Open `order_url` in your iframe or popup and check that it shows, that **Back** closes it, and that the address and QR match `address` in the response.

**Step 3. One real small deposit.** In **Dashboard → Payments → Express Wallet**, temporarily set **Minimum deposit** to `0` (no minimum). Send 1–2 USDT on a cheap network (BNB Smart Chain or Polygon) from any wallet or exchange to the test customer's address. Then check:

| Check | Expected |
|-------|----------|
| Hosted page | Shows "Payment received" within about a minute of confirmation |
| Your page | Gets the `payernex:express_wallet.paid` browser message (if you listen for it) |
| Your server | Gets `express_wallet.paid` with `deposit_id`, credits `credited_amount` once |
| `GET /api/v1/express-wallet/deposits/{id}` | `status: "credited"`, same amounts |
| Dashboard → Express Wallet → Deposits | The deposit, its settlement and webhook status |
| Your settlement wallet | Receives the funds after the sweep |
| Resend | Dashboard → Express Wallet → Deposits → resend the webhook: your server must **not** credit again |

Set the minimum back afterwards. The deposit is real money and arrives in your own settlement wallet.

**Express Wallet on the hosted checkout** only shows on live orders (never on test orders). To test it, create a small live order (for example 2 USD), open the checkout, choose **Express Wallet**, and pay. The order becomes `paid` and you get the normal `payment.completed`.

## 5. Test plan

Run all of these before going live.

**Orders**

- [ ] Create order → redirect → simulate payment → invoice marked paid once
- [ ] Same webhook delivered twice (replay the exact body and `X-Signature` you logged, or run `tools/send-test-webhook.sh` twice with a real paid test `order_ref`) → no second credit
- [ ] Wrong secret → `401`, invoice not paid
- [ ] Simulate expiry → invoice stays unpaid; buyer can pay again (new order)
- [ ] Buyer reloads your pay page → the same pending `order_ref` is reused, not a new order every time
- [ ] Buyer opens `success_url` without paying → invoice not paid
- [ ] Currency other than USD/USDT (for example PKR store) → amount converted correctly, `local_amount`/`local_currency` sent
- [ ] Your server down during the webhook → the reconcile job picks it up
- [ ] `"test": true` webhook with "Accept test payments" off → ignored
- [ ] `payment.disputed` arrives → not treated as a payment

**Express Wallet**

- [ ] Same `merchant_client_id` → same address every time
- [ ] `ipn_url` sent on every call
- [ ] iframe and/or popup opens, Back closes it
- [ ] Real 1-USDT deposit → credited once with `credited_amount`
- [ ] Resent `express_wallet.paid` → not credited again
- [ ] Deposit more than $0.10 below the minimum → `dust` ("Below minimum"), not credited, no webhook
- [ ] Webhook with a `network` other than `bsc` (e.g. `tron` with `T…` addresses) is credited too
- [ ] `since_id` reconcile job finds a deposit whose webhook you blocked

**Go live:** swap the test key for the live key, switch "Accept test payments" off, make one small real payment. See [08-go-live-checklist.md](08-go-live-checklist.md).

Next: [05-express-checkout.md](05-express-checkout.md).
