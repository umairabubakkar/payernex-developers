# 5. Express Checkout (Express Wallet): required

**Every PayerNex integration and every PayerNex plugin must include Express Checkout.** This page explains what it is, how the merchant enables it, and the two ways to integrate it. A plugin that only does the normal order flow is not complete.

## 1. What Express Checkout is

Express Wallet gives each of your customers **one permanent crypto deposit address**. The customer pays from any wallet or exchange (Binance, OKX, Bybit, Trust Wallet, MetaMask…) in **USDT or USDC**, any amount, any time, with no order and no memo. PayerNex sees the deposit on-chain, tells your server who paid and how much, and forwards the money to your own wallet.

| | |
|--|--|
| Tokens | USDT, USDC |
| Networks | BNB Smart Chain (BEP-20), Polygon, Base, Arbitrum One, OP Mainnet, Avalanche C-Chain, opBNB, Ethereum (ERC-20), and Tron (TRC-20); the merchant chooses which are enabled. See [the network table](#networks) |
| Address | The **same `0x…` address on every EVM network**; Tron gets its own `T…` address. It is a smart-contract (CREATE2) address with **no private key**: funds sent to it can only be forwarded to the merchant's settlement wallet. Nobody, PayerNex included, can send them anywhere else |
| Settlement | Each deposit is swept automatically to the merchant's own wallet |
| Confirmation | Usually about a minute (Ethereum about 5 minutes) |
| Currency credited | USD, 1 USDT/USDC = 1 USD, minus the customer fee the merchant set |

Why it is required:

- **It works where the store's other methods don't**: no Binance Pay account needed, no bank, no card. Customers in any country can pay.
- **No mistakes with amounts or memos**: the address belongs to one customer, so every deposit is matched automatically, even a wrong amount.
- **Top-ups without an order**: perfect for "add funds" / wallet balances (GSM and SMM panels, game credits, SaaS credit).
- **Shops without their own Express code still get it**: it appears on the hosted checkout automatically (Option A).

### Networks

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

## 2. How the merchant enables it

The merchant (or you, for your own site) does this once in the dashboard. Put these steps in your plugin's setup guide.

1. **Plan.** Express Wallet must be included in the merchant's plan, with an active subscription. If it isn't, the dashboard page shows "Express Wallet is not included in your current plan" and the API returns `403`. See [pricing](https://payernex.com/pricing).
2. **Dashboard → Payments → Express Wallet → Address tab → Add wallet.**
   - **Wallet address**: an EVM address the merchant controls (Trust Wallet, MetaMask, SafePal, Ledger…). **Not an exchange deposit address.** Every deposit is forwarded here.
   - **Enabled networks**: tick the networks to accept (BNB Smart Chain, opBNB and Polygon have the lowest fees). For **Tron**, also enter the merchant's own TRON wallet (`T…`): TRON wallets use a different address from `0x` wallets.
   - **Fee %** and **Fixed fee (USD)**: the fee charged to the customer, deducted from what they are credited. Can be 0.
   - **Different fee per network** (optional): a fee for one network that replaces the one above there, for example a higher fee on Tron or Ethereum where moving funds costs more. Applies to wallet top-ups; checkout orders use the default fee.
   - **Minimum deposit**: deposits below it are not credited (status `dust`, shown as "Below minimum"); the money still reaches the wallet. Default 10; **0 = no minimum**. Up to $0.10 short of the minimum still counts (exchanges often take their fee from the amount).
   - Save. Changing the address later needs the account password and gives every customer a new address.
3. **Billing tab: platform fee balance.** PayerNex charges a small platform fee per credited deposit (shown on the Billing tab). It is taken from a **prepaid fee balance** that the merchant tops up on that tab. If the balance is empty, deposits are still credited and the fee is taken on-chain from the deposit during the sweep instead. Keep it topped up.
4. **Dashboard → Developer**: copy the API key (live) and the Webhook Secret into your site or plugin.

That's all. From now on:

- **Option A** works with no code at all.
- **Option B** works once your site or plugin calls the API.

## 3. Option A: Express Wallet on the hosted checkout (no code)

Once step 2 is done, **every live order's checkout shows "Express Wallet" as a payment method** next to the merchant's other gateways, when:

- the order is live (not a test order),
- the plan includes Express Wallet and the settlement wallet is active with at least one network,
- (the merchant's minimum deposit does **not** apply to orders).

The buyer picks Express Wallet, gets a deposit address made just for that order, and sends USDT/USDC. The customer fee is added on top of the order amount, so the merchant still receives the full order amount. When the quoted amount has arrived, the order becomes `paid` and **your normal `payment.completed` webhook fires**, exactly like any other gateway.

The checkout shows the buyer **exactly** what to send. When paying from an exchange, the buyer enters the exchange's withdrawal fee and the checkout adds it, so the right amount arrives; a popup explains that only the exact amount is confirmed automatically. Up to **$0.10 short** still pays the order. A larger shortfall waits for the rest; if the order expires first it goes to `manual_review` (`order.review` on webhook endpoints) and the merchant approves or rejects it.

So any integration that follows the normal order flow (create order → redirect → verify webhook) already supports Express on the checkout. Your job as a plugin author:

- don't hard-code `gateway_id` in a way that hides other methods unless the merchant asks for it;
- convert non-USD amounts correctly (Express charges in USD);
- tell the merchant in your settings page that Express Wallet appears on the checkout once enabled in the dashboard.

## 4. Option B: Express Wallet inside your site (API)

This is the full Express Checkout: a "Pay with crypto / Add funds" button on your own site, with the customer's permanent address. Every plugin should offer it for wallet top-ups and add-funds pages.

### 4.1 Flow

```
Customer clicks "Add funds"                (your site)
  └─▶ your server: POST /api/v1/express_wallet { merchant_client_id: user.id, ipn_url, ... }
        ◀── address, networks, min_deposit, fee, order_url
  └─▶ your page opens order_url (iframe or popup) or shows address + QR itself
Customer sends USDT/USDC from any wallet
PayerNex confirms on-chain, sweeps to the merchant's wallet
  └─▶ POST {ipn_url}  express_wallet.paid  (signed)        ◀── the only thing you credit from
        your server: verify signature → GET /deposits/{id} → credit credited_amount once
  └─▶ hosted page shows "Payment received", sends a browser message to your page (UX only)
```

### 4.2 Create or fetch the customer's address (server side)

Call it every time the customer opens the page. It is idempotent: same `merchant_client_id` → same address.

```js
// Node.js, with sdk/node/payernex.js
const wallet = await pnx.createExpressWallet({
  merchant_client_id: String(user.id),        // stable: never an email that can change
  merchant_client_email: user.email,
  merchant_client_name: user.name,
  ipn_url: 'https://your-site.example/payernex/express-ipn',   // send it every time
  success_url: 'https://your-site.example/account/balance',
});
// wallet.address, wallet.networks, wallet.min_deposit, wallet.fee, wallet.order_url
```

```php
// PHP, with sdk/php/PayerNex.php
$wallet = $pnx->createExpressWallet([
    'merchant_client_id'    => (string) $userId,
    'merchant_client_email' => $email,
    'merchant_client_name'  => $name,
    'ipn_url'               => 'https://your-site.example/payernex/express-ipn.php',
]);
```

```python
# Python, with sdk/python/payernex.py
wallet = pnx.create_express_wallet(str(user.id), merchant_client_email=user.email,
                                   merchant_client_name=user.name,
                                   ipn_url="https://your-site.example/payernex/express-ipn")
```

```go
// Go, with sdk/go
wallet, err := pnx.CreateExpressWallet(ctx, payernex.ExpressWalletParams{
	MerchantClientID: user.ID, MerchantClientEmail: user.Email, MerchantClientName: user.Name,
	IPNURL: "https://your-site.example/payernex/express-ipn",
})
```

Rules for `merchant_client_id`:

- **Stable and unique per customer** on this site: the user's numeric ID is best.
- At most 100 characters, must not start with `checkout:` (reserved for Option A).
- If one merchant runs several sites on one PayerNex account, prefix it: `shop1-1042`, `shop2-1042`. Otherwise two different customers would share an address.

Never call this endpoint from the browser: it needs the API key. Your page calls **your** server, your server calls PayerNex.

### 4.3 Show it to the customer

You have three choices. Pick what fits your site; plugins usually offer the first two as a setting.

**a) Popup** (best on most sites, works even where iframes are blocked):

```js
const popup = window.open(orderUrl, 'payernex_express', 'width=460,height=760');
```

**b) Iframe / modal** (add `?embed=1` for the borderless embedded style):

```html
<iframe src="ORDER_URL?embed=1" style="width:100%;max-width:460px;height:760px;border:0"
        allow="clipboard-write" title="Pay with crypto"></iframe>
```

**c) Your own UI**: show each entry of `networks` with **its own** `address` (Tron's is a different `T…` address) and a QR code, its tokens, `min_deposit` (hide it when `0`), and the fee. Remind the customer to send **only USDT or USDC on an enabled network**.

The hosted page already has the coin and network picker, QR, copy button, the minimum and fee, a list of networks that are **not** accepted, a "Wallet app" QR (EIP-681: opens Trust Wallet / MetaMask on the right network and token) and a live "payment received" screen.

A ready-made helper that does (a) and (b) with all the checks is in [`examples/express-checkout-widget`](../examples/express-checkout-widget).

### 4.4 Listen to the page (optional, UX only)

The hosted page sends browser messages to the page that opened or framed it:

| `data.type` | When | Extra fields |
|-------------|------|--------------|
| `payernex:express_wallet.paid` | A deposit was credited | `deposit_id`, `amount`, `token`, `credited_amount` |
| `payernex:express_wallet.close` | The customer pressed Back (iframe mode) | – |

```js
window.addEventListener('message', (e) => {
  if (e.origin !== 'https://payernex.com') return;          // always check the origin
  const d = e.data || {};
  if (d.type === 'payernex:express_wallet.paid') {
    showToast(`Received ${d.amount} ${d.token}. Updating your balance…`);
    refreshBalanceFromYourServer();                        // your server, not this message
  }
  if (d.type === 'payernex:express_wallet.close') closeModal();
});
```

**Never credit from this message.** Anyone can send a browser message. It only tells you to refresh the screen; the balance changes only when your server has processed the signed webhook.

### 4.5 Credit the customer (server side)

This is the important part. Full details in [03-webhooks.md](03-webhooks.md#34-express_walletpaid).

```js
// Node.js (Express). Mount BEFORE app.use(express.json()).
app.post('/payernex/express-ipn', express.raw({ type: '*/*' }), async (req, res) => {
  let event;
  try {
    event = PayerNex.parseWebhook(req.body, req.get('X-Signature'), process.env.PAYERNEX_WEBHOOK_SECRET);
  } catch { return res.status(401).send('invalid signature'); }
  if (event.type !== 'express_wallet.paid') return res.status(200).send('ignored');

  // Confirm with the API and trust ITS values.
  const dep = await pnx.getExpressDeposit(event.data.deposit_id).catch(() => null);
  if (!dep || dep.status !== 'credited') return res.status(409).send('not credited');

  // Credit once. deposit_id has a UNIQUE index in your table.
  await db.transaction(async (tx) => {
    const inserted = await tx.insertIgnore('payernex_deposits', {
      deposit_id: dep.deposit_id, client_id: dep.merchant_client_id,
      amount_usd: dep.credited_amount, tx_hash: dep.tx_hash,
    });
    if (inserted) await tx.addBalance(dep.merchant_client_id, dep.credited_amount);
  });
  res.status(200).send('ok');
});
```

The same handler in Go:

```go
func expressIPN(w http.ResponseWriter, r *http.Request) {
	raw, _ := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	var ev payernex.ExpressEvent
	if err := payernex.ParseWebhook(raw, r.Header.Get("X-Signature"), secret, &ev); err != nil {
		http.Error(w, "invalid signature", http.StatusUnauthorized)
		return
	}
	if ev.Type != "express_wallet.paid" {
		fmt.Fprint(w, "ignored")
		return
	}
	dep, err := pnx.GetExpressDeposit(r.Context(), ev.Data.DepositID) // trust the API
	if err != nil || dep.Status != "credited" {
		http.Error(w, "not credited", http.StatusConflict)
		return
	}
	// INSERT the deposit (UNIQUE deposit_id) + UPDATE the balance in one transaction.
	creditOnce(dep.DepositID, dep.MerchantClientID, dep.CreditedAmount)
	fmt.Fprint(w, "ok")
}
```

Checklist for this handler:

- [ ] Signature checked against the **raw** body with the **Webhook Secret** (`X-Signature`).
- [ ] `type === "express_wallet.paid"`.
- [ ] Confirmed with `GET /api/v1/express-wallet/deposits/{deposit_id}`; `status === "credited"`.
- [ ] Credits **`credited_amount`** (USD), not `amount`.
- [ ] Credits the customer in **`merchant_client_id`**, and that customer exists on your site.
- [ ] **Unique constraint on `deposit_id`**; the insert and the balance change in one transaction.
- [ ] Replies `200` quickly; a repeat replies `200` without crediting.
- [ ] Logs the `deposit_id`, `tx_hash` and `explorer_url` so support can look a payment up.

### 4.6 Catch up on missed deposits

Webhooks are retried for about 22 hours. For anything beyond that (or as a safety net), run a job every 5–15 minutes:

```js
const last = await db.getSetting('payernex_last_deposit_id') || 0;
const deps = await pnx.listExpressDeposits({ since_id: last, limit: 100 });   // oldest first
for (const dep of deps) {
  if (dep.status === 'credited') await creditOnce(dep);   // same function as the webhook
  await db.setSetting('payernex_last_deposit_id', dep.deposit_id);
}
```

### 4.7 Show history (optional)

`GET /api/v1/express-wallet/customers/{merchant_client_id}` returns the customer's addresses, `order_url` and last 20 deposits. Or list `GET /api/v1/express-wallet/deposits?client_id=…`. Show `explorer_url` so customers can see their transaction on the block explorer.

## 5. What to put in a plugin's settings

| Setting | Default | Notes |
|---------|---------|-------|
| Enable Express Checkout | on | Show the "Pay with crypto / Add funds" button |
| Display | popup | `popup`, `iframe`, or `own UI` |
| Client ID prefix | empty | For merchants with several sites on one account |
| IPN URL | (read-only) | Show the URL your plugin sends as `ipn_url` |
| Status | (read-only) | Call `POST /api/v1/express_wallet` with a probe ID on save, or `GET /customers/…`, and show "Express Wallet ready" / the error (`403` plan, `409` not set up) |

## 6. Errors you should handle

| From `POST /api/v1/express_wallet` | Show the customer | Tell the merchant (admin log) |
|---|---|---|
| `400` (test key) | "Crypto top-up is not available right now." | Use the live key for Express Wallet |
| `403` | same | Plan doesn't include Express Wallet, or subscription expired |
| `409` | same | Set up the settlement wallet / enable a network in Dashboard → Express Wallet |
| `422` | same | Bad `merchant_client_id` or URL; check your plugin |
| `429`, `5xx`, timeout | "Please try again in a moment." | Retry with backoff |

## 7. Frequently asked

**Can the customer send any amount?** Yes. Anything at or above the minimum deposit is credited (minus the fee); up to $0.10 short of the minimum still counts. Below that it is `dust` ("Below minimum") and isn't credited. With minimum `0` every deposit that is larger than the customer fee is credited.

**What if a checkout customer sends a little less?** Up to $0.10 short still pays the order. More than that waits for the rest; if the order expires first it goes to `manual_review` so the merchant can approve or reject it.

**What if they send the wrong token or network?** Only USDT and USDC on enabled networks are detected. Other tokens or networks are not credited automatically; the merchant has to handle them by hand. Say this clearly on your page.

**Does the address ever change?** Only if the merchant changes the settlement wallet. Deposits to an old address still reach the old wallet. Always use the address the API returns now; don't cache it forever.

**Who holds the funds?** Nobody: they are forwarded on-chain to the merchant's own wallet. PayerNex never holds the money.

**Does Express need a test key?** It can't use one. See [04-testing.md](04-testing.md#4-testing-express-wallet) for how to test with one small real deposit.

Next: [06-build-a-plugin.md](06-build-a-plugin.md).
