# 6. Build a custom PayerNex plugin

Use this page to add PayerNex to any platform: a shop (OpenCart, PrestaShop, Magento, Shopify app), a billing panel, a GSM / SMM / game panel, a custom PHP site, a SaaS. The same design is used by the official WooCommerce, WHMCS and Dhru Fusion plugins; read their code as a reference:

- WooCommerce: [umairabubakkar/payernex-woocommerce-plugin](https://github.com/umairabubakkar/payernex-woocommerce-plugin)
- Dhru Fusion (with Express Wallet "Quick Pay"): [umairabubakkar/payernex-dhru-plugin](https://github.com/umairabubakkar/payernex-dhru-plugin)

A plugin has **two required parts**:

1. **Order checkout**: invoice → PayerNex order → hosted checkout → webhook → invoice paid.
2. **Express Checkout**: customer's permanent crypto address → deposit → webhook → balance credited. See [05-express-checkout.md](05-express-checkout.md).

## 1. Settings

| Setting | Type | Notes |
|---------|------|-------|
| API key (a.k.a. Merchant Token) | secret | Live (54 hex) or test (`test_…`). Store encrypted if the platform supports it; never print it back in full |
| Webhook Secret | secret | 64 hex. Used to verify `X-Signature` |
| Accept test payments | on/off, default **off** | When off, ignore orders/webhooks with `"test": true` |
| Currency handling | select | "Store is in USD/USDT", or "Convert with a fixed rate" + rate, or use the platform's own currency rates |
| Send local amount | on/off | Send the store total as `local_amount` + `local_currency` so bank-transfer buyers see their own currency |
| Express Checkout | on/off, default **on** | See [05-express-checkout.md](05-express-checkout.md#5-what-to-put-in-a-plugins-settings) |
| Express display | popup / iframe | |
| Client ID prefix | text | For merchants running several sites on one PayerNex account |
| Debug log | on/off | Log requests and webhooks, **without** the API key or secret |

On save, call `GET /api/v1/orders?limit=1` to check the key works, and show "Connected (live)" / "Connected (test)" / the error.

## 2. Order checkout

### 2.1 Pay button → create the order

```
function payInvoice(invoice):
    # 1. Reuse a pending order for this invoice (buyer pressed Pay twice / reloaded)
    if invoice.payernex_order_ref and invoice.payernex_expires_at > now + 2 minutes:
        order = GET /api/v1/order/{invoice.payernex_order_ref}
        if order.status == "pending": redirect(invoice.payernex_checkout_url)

    # 2. Convert the amount
    amount, currency = convert(invoice.total, invoice.currency)   # e.g. 7000 PKR → 25.18 USD

    # 3. Create
    order = POST /api/v1/create-order {
        amount, currency,
        customer_id:   "MYPLATFORM-" + invoice.id,
        customer_email: invoice.email,
        description:   "Invoice #" + invoice.id,
        ipn_url:       SITE + "/payernex/callback",
        success_url:   invoice.thank_you_url,
        cancel_url:    invoice.view_url,
        local_amount:  invoice.total, local_currency: invoice.currency,   # optional
        customer_ref:  invoice.user_id                                   # optional, card fraud rules
    }

    # 4. Save BEFORE redirecting
    invoice.payernex_order_ref   = order.order_ref
    invoice.payernex_checkout_url = order.checkout_url
    invoice.payernex_expires_at  = order.expires_at
    invoice.payernex_amount      = order.amount
    invoice.payernex_currency    = order.currency
    save(invoice)

    redirect(order.checkout_url)
```

- Always send **`ipn_url`** on the order. Then the plugin works without the merchant setting a Callback URL, and several sites can share one account.
- Use a prefix in `customer_id` / `description` so the merchant can tell which site an order came from.
- Handle `403` (plan expired) and `429` (monthly limit) with a clear message to the buyer ("This payment method is unavailable right now") and a log line for the merchant.

### 2.2 Callback → mark the invoice paid

```
POST /payernex/callback
    raw = raw request body
    if not hmac_equal(hmac_sha256_hex(WEBHOOK_SECRET, raw), header("X-Signature")): return 401
    event = json(raw)

    if event.event == "payment.disputed": flag_invoice(event.order_ref, event.status); return 200
    if event.event != "payment.completed":  return 200

    invoice = find_invoice_by_order_ref(event.order_ref)        # only orders THIS plugin created
    if not invoice: log("unknown order"); return 200
    if invoice.is_paid: return 200                               # idempotent

    order = GET /api/v1/order/{event.order_ref}                  # trust the API, not the body
    if order.status != "paid": return 409
    if order.test and not ACCEPT_TEST_PAYMENTS: return 200
    if order.paid_currency != invoice.payernex_currency
       or order.paid_amount + 0.01 < invoice.payernex_amount:
        mark_for_review(invoice); return 200

    mark_paid(invoice, transaction_id = event.transaction_id,
              amount = invoice.total)                            # in the invoice's own currency
    return 200
```

Do the "already paid?" check and the update **in one database transaction** (or with a row lock / unique transaction ID), so two deliveries at the same time can't pay twice.

**Bank payments on a USD order** can arrive with `paid_currency: "PKR"`. If you send `local_amount`/`local_currency`, compare against those when `paid_currency` equals `local_currency`.

### 2.3 Return page

When the buyer lands on `success_url`, show "Payment received, confirming…" and look the invoice up. If it isn't paid yet (the webhook can arrive a few seconds later), call `GET /api/v1/order/{order_ref}` yourself and, if it is `paid`, run the same `mark_paid` path as the callback. Never mark paid just because the page was opened.

### 2.4 Reconcile job

Every few minutes, for invoices with a `payernex_order_ref` that are unpaid and created in the last 24 hours, call `GET /api/v1/order/{order_ref}` and run the same paid path. This catches webhooks your server missed.

### 2.5 Status mapping

| PayerNex `status` | Do |
|-------------------|----|
| `paid` | Mark paid (after the checks above) |
| `pending` | Nothing |
| `manual_review` | Leave unpaid; optionally show "payment under review" |
| `expired`, `cancelled`, `rejected`, `failed` | Leave unpaid; clear the saved `order_ref` so the next Pay creates a new order |
| dispute (`payment.disputed`) | Flag the invoice / suspend the service until `won` |

### 2.6 Refunds

For card (Stripe) orders, call `POST /api/v1/refunds` with an `idempotency_key` such as `refund-<invoice id>-<n>`. For bank, Binance and crypto, the merchant refunds manually; your plugin can only record it.

## 3. Express Checkout in the plugin

Add, at minimum:

1. **An "Add funds" / "Pay with crypto" button** where the platform has a balance or a pay page. The handler calls `POST /api/v1/express_wallet` with `merchant_client_id = prefix + user.id` and `ipn_url = SITE + "/payernex/express-ipn"`, then opens `order_url` in a popup or iframe ([widget](../examples/express-checkout-widget)).
2. **An Express IPN handler** at `/payernex/express-ipn` that verifies the signature, confirms with `GET /api/v1/express-wallet/deposits/{id}`, and credits `credited_amount` USD **once per `deposit_id`** (unique index).
3. **A deposits table** in your plugin: `deposit_id` (unique), `client_id`, `credited_amount`, `token`, `network`, `tx_hash`, `created_at`.
4. **A reconcile job** using `?since_id=`.
5. **Networks:** render `networks[]` from the API (each entry has its own `address`; Tron's is a `T…` address), and credit any `network` value in the webhook: new networks are added over time.
6. **Currency:** credits arrive in USD. If the platform balance is in another currency, convert with the same rate setting the order checkout uses, and store both values.

If the platform has **no balance** (a plain shop), Express still works through the hosted checkout automatically (Option A in the Express guide); say so in the plugin's README.

The Dhru Fusion plugin is a full example: its "Quick Pay" button opens the Express page in a popup on the Add Funds page and the callback credits the user's Dhru balance once per deposit.

## 4. Platform quirks we've hit

| Platform | Quirk |
|----------|-------|
| Any with page caching (WP Rocket, LiteSpeed, Cloudflare APO) | Exclude the callback URLs from the cache and from "Under attack" / bot challenges |
| Dhru Fusion | `modules/gateways/callback/.htaccess` blocks unknown PHP files: add `|^payernex\.php` to its `FilesMatch` list |
| WHMCS | Use `checkCbTransID` to stop duplicates and `logTransaction` for the gateway log |
| PHP frameworks | Read the body with `file_get_contents('php://input')` before any framework parses it |
| Node / Express | `express.raw()` on the webhook routes, mounted before `express.json()` |
| Servers behind a WAF | Allow `POST` with JSON from PayerNex to the callback paths |

## 5. Security rules for plugin authors

- Never send the API key or Webhook Secret to the browser, and never log them.
- Verify every webhook signature with a constant-time comparison.
- Always confirm with the API before fulfilling, and only for orders/deposits your plugin created.
- Credit at most once per `order_ref` and per `deposit_id`, enforced by the database.
- Ignore `"test": true` unless "Accept test payments" is on.
- Don't trust `success_url` visits, browser `postMessage` events, or query strings.
- Use HTTPS for every URL you send.
- Escape everything you show from PayerNex responses (names, descriptions) in HTML.

## 6. Publishing your plugin

Tell us about it at support@payernex.com and we can list it on the [plugins page](https://payernex.com/developers/plugins). Before you send it, run the full test plan in [04-testing.md](04-testing.md#5-test-plan) and the [go-live checklist](08-go-live-checklist.md).

Next: [07-sdks-and-mcp.md](07-sdks-and-mcp.md).
