# 8. Go-live checklist and troubleshooting

## 8.1 Before you switch to the live key

**Account**

- [ ] Plan active (live orders need it), and the plan includes Express Wallet
- [ ] At least one gateway active in **Payments → Gateway Settings**, with the right currency rules
- [ ] Stripe gateways: the Stripe webhook endpoint (URL shown on the gateway in PayerNex) listens for `payment_intent.succeeded`, `payment_intent.processing`, `payment_intent.payment_failed`, `charge.dispute.created` and `charge.dispute.closed`, and its signing secret (`whsec_…`) is saved on the gateway; 3D Secure settings on
- [ ] Bank gateways: SMS app or email forwarding set up and tested

**Express Checkout (required)**

- [ ] **Payments → Express Wallet**: settlement wallet is the merchant's own wallet (not an exchange deposit address), networks enabled, fee and minimum set
- [ ] Billing tab: fee balance topped up
- [ ] Your site / plugin: "Add funds / Pay with crypto" button calls `POST /api/v1/express_wallet` with a stable `merchant_client_id` and `ipn_url`
- [ ] Express IPN handler verified with one real small deposit, credited once
- [ ] Reconcile job with `since_id` running

**Your code**

- [ ] Live API key and Webhook Secret in server config / environment, not in code or the repo
- [ ] "Accept test payments" **off**
- [ ] Every order sends `ipn_url`, `success_url`, `cancel_url` (https)
- [ ] Webhook handlers: raw-body signature check, API confirmation, idempotent by `order_ref` / `deposit_id` (unique index)
- [ ] Amount and currency checks against `paid_amount` / `paid_currency`
- [ ] Reconcile jobs for unpaid orders and for Express deposits
- [ ] Callback URLs excluded from caching, bot challenges and redirects
- [ ] Logs don't contain the API key, the Webhook Secret or full card data

**First live payment**

- [ ] One small real order through the checkout (for example 1 USDT on Binance Pay or a small bank transfer) → invoice paid once
- [ ] One small Express deposit → balance credited once
- [ ] **Dashboard → Developer → Webhooks → Recent deliveries** shows `200` for both

## 8.2 Troubleshooting

| Symptom | Likely cause | Fix |
|---------|--------------|-----|
| `401 Invalid API key` | Key regenerated, extra space, or `bearer` in lower case | Copy the key again; header must be `Authorization: Bearer KEY` |
| `403 Merchant subscription expired` | No active plan (live key) | Renew the plan, or test with the test key |
| `404 Order not found` for an order you just made | Live/test key mismatch | Use the same key that created it |
| `429 Monthly order limit reached` | Plan quota used | Upgrade the plan |
| Webhook never arrives | No `ipn_url` and no Callback URL; URL is localhost/private; redirect | Send `ipn_url`; use a public https URL; check Recent deliveries |
| Recent deliveries shows `0` | Connection failed or URL blocked | DNS, firewall, private IP, non-standard port |
| Recent deliveries shows `401` | Signature check fails | Use the raw body and the **Webhook Secret** (not the API key); endpoint deliveries use the endpoint's own secret |
| Recent deliveries shows `403` | WAF / `.htaccess` / bot challenge | Allow the callback path (Dhru: add `^payernex\.php` to the callback `.htaccess`) |
| `301` / `302` | Redirect to https or a trailing slash | Use the final URL exactly |
| Invoice paid twice | No idempotency | Unique index on `order_ref` / `deposit_id`, transaction around the update |
| Buyer paid but order is `manual_review` | Amount didn't match (wrong amount, fees taken by the sender's exchange) | Merchant approves or rejects it in the dashboard |
| Blockchain payment not matched | Buyer didn't send the exact amount with the extra decimals | Show `amount` from the response exactly; the checkout does this |
| Express: `400` | Test key | Use the live key for Express |
| Express: `403` | Plan doesn't include Express Wallet, or expired | Change / renew the plan |
| Express: `409` | Settlement wallet not set up, switched off, or no network enabled | **Payments → Express Wallet** |
| Express deposit not credited | Below the minimum (`dust`), wrong token or network, still confirming | Check **Express Wallet → Deposits** and the explorer link |
| Express not shown on the checkout | Test order; plan or wallet not set up | Use a live order and check the setup |
| Checkout Express order not paid | More than $0.10 short (often the exchange's withdrawal fee) | The buyer sends the rest to the same address; after expiry the order is in manual review |
| Card order became `failed` | Card not 3D Secure authenticated while strict mode is on; refunded automatically | Expected. The buyer can retry with a 3D Secure card |

## 8.3 Support

- Docs: <https://payernex.com/developers>
- Email: support@payernex.com. Include the `order_ref` or `deposit_id`, the time, and what your server logged. **Never send your API key or Webhook Secret.**
- Security issues: see [SECURITY.md](../SECURITY.md).
