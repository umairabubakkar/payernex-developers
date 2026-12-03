// PayerNex example integration for Node.js 18+ and Express.
//
//   1. Orders:  POST /pay/:invoiceId  →  hosted checkout  →  POST /payernex/webhook
//   2. Express Checkout (required):  POST /api/add-funds  →  order_url in a popup/iframe
//                                     →  POST /payernex/express-ipn  →  balance credited once
//
// The "database" here is in memory so the example runs with no setup. In your
// app, use real tables with UNIQUE indexes on order_ref and deposit_id.
'use strict';

const path = require('path');
const express = require('express');
const { PayerNex, PayerNexError } = require('../../sdk/node/payernex');

const {
  PAYERNEX_API_KEY,
  PAYERNEX_WEBHOOK_SECRET,
  PAYERNEX_LIVE_API_KEY,
  PUBLIC_URL = 'http://localhost:3000',
  PORT = 3000,
  ACCEPT_TEST_PAYMENTS = '',
} = process.env;
if (!PAYERNEX_API_KEY || !PAYERNEX_WEBHOOK_SECRET) {
  console.error('Set PAYERNEX_API_KEY and PAYERNEX_WEBHOOK_SECRET (see .env.example).');
  process.exit(1);
}

// PAYERNEX_BASE_URL is only for pointing the example at a mock server.
const sdkOpts = { baseUrl: process.env.PAYERNEX_BASE_URL || 'https://payernex.com' };
const pnx = new PayerNex(PAYERNEX_API_KEY, sdkOpts);
// Express Wallet only works with the live key. Falls back to the main key.
const pnxLive = new PayerNex(PAYERNEX_LIVE_API_KEY || PAYERNEX_API_KEY, sdkOpts);
const acceptTest = ACCEPT_TEST_PAYMENTS === '1';

// ── Demo data (replace with your database) ───────────────────────────────────
const invoices = new Map([
  ['1001', { id: '1001', userId: '42', total: 5, currency: 'USD', paid: false }],
]);
const users = new Map([['42', { id: '42', name: 'Demo User', email: 'demo@example.com', balance: 0 }]]);
const creditedDeposits = new Set();      // UNIQUE(deposit_id) in a real database
let lastDepositId = 0;                   // for the catch-up job

const app = express();

// ── Webhooks FIRST, with the raw body (the signature covers the exact bytes) ─
app.post('/payernex/webhook', express.raw({ type: '*/*', limit: '1mb' }), async (req, res) => {
  let event;
  try {
    event = PayerNex.parseWebhook(req.body, req.get('X-Signature'), PAYERNEX_WEBHOOK_SECRET);
  } catch {
    return res.status(401).send('invalid signature');
  }

  if (event.event === 'payment.disputed') {
    console.warn('[payernex] dispute', event.order_ref, event.status, event.reason);
    // e.g. suspend the service for this invoice until the dispute is won
    return res.sendStatus(200);
  }
  if (event.event !== 'payment.completed') return res.status(200).send('ignored');

  const invoice = [...invoices.values()].find(i => i.orderRef === event.order_ref);
  if (!invoice) return res.status(200).send('unknown order');   // not created by this site
  if (invoice.paid) return res.status(200).send('already paid');

  try {
    const order = await pnx.getOrder(event.order_ref);           // trust the API, not the body
    const result = applyPaidOrder(invoice, order, event.transaction_id);
    return res.status(result === 'not-paid' ? 409 : 200).send(result);
  } catch (e) {
    console.error('[payernex] confirm failed', e.message);
    return res.status(500).send('retry later');                  // PayerNex retries
  }
});

app.post('/payernex/express-ipn', express.raw({ type: '*/*', limit: '1mb' }), async (req, res) => {
  let event;
  try {
    event = PayerNex.parseWebhook(req.body, req.get('X-Signature'), PAYERNEX_WEBHOOK_SECRET);
  } catch {
    return res.status(401).send('invalid signature');
  }
  if (event.type !== 'express_wallet.paid' || !event.data) return res.status(200).send('ignored');

  try {
    const dep = await pnxLive.getExpressDeposit(event.data.deposit_id);  // confirm
    return res.status(200).send(creditDeposit(dep));
  } catch (e) {
    if (e instanceof PayerNexError && e.status === 404) return res.status(409).send('unknown deposit');
    console.error('[payernex] deposit lookup failed', e.message);
    return res.status(500).send('retry later');
  }
});

// ── Normal routes ────────────────────────────────────────────────────────────
app.use(express.json());
app.use(express.static(path.join(__dirname, 'public')));
app.use('/widget', express.static(path.join(__dirname, '..', 'express-checkout-widget')));

// Pay an invoice: reuse a pending order, or create one, then redirect.
app.post('/pay/:invoiceId', async (req, res) => {
  const invoice = invoices.get(req.params.invoiceId);
  if (!invoice) return res.status(404).send('No such invoice');
  if (invoice.paid) return res.redirect('/?paid=' + invoice.id);

  try {
    if (invoice.orderRef && new Date(invoice.expiresAt) > new Date(Date.now() + 2 * 60 * 1000)) {
      const existing = await pnx.getOrder(invoice.orderRef);
      if (existing.status === 'pending') return res.redirect(invoice.checkoutUrl);
    }
    const order = await pnx.createOrder({
      amount: invoice.total,
      currency: invoice.currency,
      customer_id: 'DEMO-' + invoice.id,
      description: 'Invoice #' + invoice.id,
      ipn_url: PUBLIC_URL + '/payernex/webhook',
      success_url: PUBLIC_URL + '/return.html?invoice=' + invoice.id,
      cancel_url: PUBLIC_URL + '/',
      customer_ref: invoice.userId,
    });
    // Save BEFORE redirecting.
    Object.assign(invoice, {
      orderRef: order.order_ref, checkoutUrl: order.checkout_url, expiresAt: order.expires_at,
      payAmount: order.amount, payCurrency: order.currency,
    });
    return res.redirect(order.checkout_url);
  } catch (e) {
    console.error('[payernex] create-order failed', e.status, e.message);
    return res.status(502).send('This payment method is unavailable right now. Please try again.');
  }
});

// The return page asks this. If the webhook hasn't arrived yet, check the API.
app.get('/api/invoices/:id', async (req, res) => {
  const invoice = invoices.get(req.params.id);
  if (!invoice) return res.sendStatus(404);
  if (!invoice.paid && invoice.orderRef) {
    try { applyPaidOrder(invoice, await pnx.getOrder(invoice.orderRef), null); } catch { /* keep unpaid */ }
  }
  res.json({ id: invoice.id, paid: invoice.paid });
});

// Express Checkout: create/fetch the customer's permanent address.
// In a real app, the user comes from your session, never from the request body.
app.post('/api/add-funds', async (req, res) => {
  const user = users.get('42');
  try {
    const w = await pnxLive.createExpressWallet({
      merchant_client_id: user.id,
      merchant_client_email: user.email,
      merchant_client_name: user.name,
      ipn_url: PUBLIC_URL + '/payernex/express-ipn',
    });
    res.json({
      order_url: w.order_url, address: w.address, networks: w.networks,
      min_deposit: w.min_deposit, fee: w.fee,
    });
  } catch (e) {
    console.error('[payernex] express_wallet failed', e.status, e.message);
    res.status(503).json({ error: 'Crypto top-up is not available right now.' });
  }
});

app.get('/api/me', (req, res) => {
  const u = users.get('42');
  res.json({ name: u.name, balance: u.balance.toFixed(2) });
});

// ── Shared "paid" logic (webhook, return page and reconcile job all use it) ──
function applyPaidOrder(invoice, order, transactionId) {
  if (invoice.paid) return 'already paid';
  if (order.status !== 'paid') return 'not-paid';
  if (order.test && !acceptTest) return 'test payment ignored';
  if (order.paid_currency !== invoice.payCurrency || Number(order.paid_amount) + 0.01 < Number(invoice.payAmount)) {
    invoice.needsReview = true;
    console.warn('[payernex] amount mismatch', order.order_ref, order.paid_amount, order.paid_currency);
    return 'needs review';
  }
  invoice.paid = true;
  invoice.transactionId = transactionId || order.order_ref;
  console.log('[payernex] invoice', invoice.id, 'paid by', invoice.orderRef);
  return 'ok';
}

function creditDeposit(dep) {
  if (dep.status !== 'credited') return 'not credited (' + dep.status + ')';
  if (creditedDeposits.has(dep.deposit_id)) return 'already credited';
  const user = users.get(String(dep.merchant_client_id));
  if (!user) return 'unknown customer';
  // In SQL: INSERT INTO deposits (deposit_id, …) + UPDATE users SET balance = balance + ?
  // in ONE transaction; the UNIQUE index on deposit_id makes a repeat fail.
  creditedDeposits.add(dep.deposit_id);
  user.balance += Number(dep.credited_amount);
  lastDepositId = Math.max(lastDepositId, dep.deposit_id);
  console.log('[payernex] deposit', dep.deposit_id, '+', dep.credited_amount, 'USD to user', user.id, dep.explorer_url);
  return 'ok';
}

// ── Catch-up jobs (webhooks can be missed) ───────────────────────────────────
setInterval(async () => {
  for (const invoice of invoices.values()) {
    if (invoice.paid || !invoice.orderRef) continue;
    try { applyPaidOrder(invoice, await pnx.getOrder(invoice.orderRef), null); } catch { /* next time */ }
  }
  if (!PAYERNEX_LIVE_API_KEY) return;
  try {
    const deps = await pnxLive.listExpressDeposits({ since_id: lastDepositId, limit: 100 });
    for (const dep of deps) { creditDeposit(dep); lastDepositId = Math.max(lastDepositId, dep.deposit_id); }
  } catch (e) { console.error('[payernex] reconcile', e.message); }
}, 5 * 60 * 1000);

app.listen(PORT, () => console.log(`PayerNex example on http://localhost:${PORT} (${pnx.testMode ? 'test' : 'live'} key)`));
