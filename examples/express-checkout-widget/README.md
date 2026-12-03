# Express Checkout widget

`payernex-express.js` opens an Express Wallet page in a **popup** or an **iframe modal** and tells you when a deposit arrives. No dependencies; works on any site or plugin.

```html
<button id="add-funds">Add funds with crypto</button>
<script src="payernex-express.js"></script>
<script>
  document.getElementById('add-funds').onclick = async () => {
    // 1. YOUR server calls POST /api/v1/express_wallet with the API key and returns order_url.
    const r = await fetch('/your-server/add-funds', { method: 'POST' });
    const { order_url } = await r.json();

    // 2. Open it.
    PayerNexExpress.open({
      url: order_url,
      mode: 'popup',                      // or 'iframe'; a blocked popup falls back to the iframe
      onPaid: (d) => {                    // { deposit_id, amount, token, credited_amount }
        showMessage(`Received ${d.amount} ${d.token}`);
        reloadBalanceFromYourServer();    // UX only: credit happens from the signed webhook
      },
      onClose: () => reloadBalanceFromYourServer(),
    });
  };
</script>
```

What it does for you:

- only opens `https://payernex.com/express/…` URLs;
- adds `?embed=1` in iframe mode (borderless style, Back button closes the modal);
- accepts browser messages **only from `https://payernex.com`**;
- closes on Esc, on a click outside, or when the popup window is closed;
- falls back to the iframe when the browser blocks the popup.

**Never credit the customer from `onPaid`.** Anyone can post a browser message. Credit only from the signed `express_wallet.paid` webhook on your server (see [docs/05-express-checkout.md](../../docs/05-express-checkout.md#45-credit-the-customer-server-side)).

Open `demo.html` to try it with an `order_url` you created by hand.
