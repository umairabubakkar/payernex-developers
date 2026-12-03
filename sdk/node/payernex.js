/**
 * PayerNex API client for Node.js 18+ (no dependencies).
 * Docs: https://payernex.com/developers/api
 *
 *   const { PayerNex } = require('./payernex');
 *   const pnx = new PayerNex(process.env.PAYERNEX_API_KEY);
 *   const order = await pnx.createOrder({ amount: 25, currency: 'USD', ipn_url: 'https://shop.example/ipn' });
 *   // redirect the buyer to order.checkout_url
 *
 *   // In your IPN handler (use the raw request body, not re-serialised JSON):
 *   const event = PayerNex.parseWebhook(rawBody, req.get('X-Signature'), process.env.PAYERNEX_WEBHOOK_SECRET);
 *   const fresh = await pnx.getOrder(event.order_ref); // trust this, not the webhook body
 *   if (fresh.status === 'paid') { ... }
 */
'use strict';

const crypto = require('crypto');

class PayerNexError extends Error {
    constructor(message, status, body) {
        super(message);
        this.name = 'PayerNexError';
        this.status = status;
        this.body = body;
    }
}

function qs(query) {
    const p = new URLSearchParams();
    for (const [k, v] of Object.entries(query || {})) if (v !== undefined && v !== null && v !== '') p.append(k, String(v));
    const s = p.toString();
    return s ? '?' + s : '';
}

class PayerNex {
    constructor(apiKey, { baseUrl = 'https://payernex.com', timeoutMs = 30000 } = {}) {
        if (!apiKey) throw new Error('PayerNex: an API key is required');
        this.apiKey = apiKey;
        this.baseUrl = baseUrl.replace(/\/+$/, '');
        this.timeoutMs = timeoutMs;
    }

    /** True when the key is a sandbox key (orders can only be paid by simulation). */
    get testMode() { return this.apiKey.startsWith('test_'); }

    async request(method, path, body) {
        const ctrl = new AbortController();
        const timer = setTimeout(() => ctrl.abort(), this.timeoutMs);
        let res;
        try {
            res = await fetch(this.baseUrl + path, {
                method,
                headers: {
                    Authorization: 'Bearer ' + this.apiKey,
                    Accept: 'application/json',
                    ...(body ? { 'Content-Type': 'application/json' } : {})
                },
                body: body ? JSON.stringify(body) : undefined,
                signal: ctrl.signal
            });
        } catch (e) {
            throw new PayerNexError('PayerNex request failed: ' + e.message, 0, null);
        } finally {
            clearTimeout(timer);
        }
        const text = await res.text();
        let json = null;
        try { json = JSON.parse(text); } catch (_) { /* not JSON */ }
        if (!res.ok || !json || json.success === false || json.status === 'error') {
            throw new PayerNexError((json && (json.error || json.message)) || `PayerNex HTTP ${res.status}`, res.status, json || text);
        }
        return json.data;
    }

    /** POST /api/v1/create-order. Returns { order_ref, checkout_url, amount, currency, expires_at, ... }. */
    createOrder(params) { return this.request('POST', '/api/v1/create-order', params); }

    /** GET /api/v1/order/{ref}. */
    getOrder(orderRef) { return this.request('GET', '/api/v1/order/' + encodeURIComponent(orderRef)); }

    /** GET /api/v1/orders — { status?, created_from?, created_to?, limit?, before? }. Returns { orders, has_more, next_before }. */
    listOrders(query = {}) { return this.request('GET', '/api/v1/orders' + qs(query)); }

    /** POST /api/v1/cancel-order/{ref}. Only pending orders can be cancelled. */
    cancelOrder(orderRef) { return this.request('POST', '/api/v1/cancel-order/' + encodeURIComponent(orderRef)); }

    /** POST /api/v1/refunds — { order_ref, amount?, reason?, idempotency_key? }. Stripe orders only. */
    createRefund(params) { return this.request('POST', '/api/v1/refunds', params); }

    /** GET /api/v1/refunds?order_ref= */
    listRefunds(orderRef) { return this.request('GET', '/api/v1/refunds?order_ref=' + encodeURIComponent(orderRef)); }

    // ── Express Wallet (live key only) ────────────────────────────────────────

    /**
     * POST /api/v1/express_wallet — creates or returns a customer's permanent deposit address.
     * { merchant_client_id, merchant_client_email?, merchant_client_name?, ipn_url?, success_url?, fail_url? }
     * Returns { merchant_client_id, address, networks, min_deposit, fee, order_url }.
     */
    createExpressWallet(params) { return this.request('POST', '/api/v1/express_wallet', params); }

    /** GET /api/v1/express-wallet/deposits/{id} — confirm one deposit before crediting it. */
    getExpressDeposit(depositId) { return this.request('GET', '/api/v1/express-wallet/deposits/' + encodeURIComponent(depositId)); }

    /** GET /api/v1/express-wallet/deposits — { since_id?, limit?, client_id? }. Oldest first. */
    listExpressDeposits(query = {}) { return this.request('GET', '/api/v1/express-wallet/deposits' + qs(query)); }

    /** GET /api/v1/express-wallet/customers/{merchant_client_id} */
    getExpressCustomer(clientId) { return this.request('GET', '/api/v1/express-wallet/customers/' + encodeURIComponent(clientId)); }

    /**
     * Checks X-Signature (order IPN) or X-PayerNex-Signature (webhook endpoint):
     * HMAC-SHA256 of the raw body with the matching secret, lowercase hex.
     */
    static verifySignature(rawBody, signature, secret) {
        if (!rawBody || !signature || !secret) return false;
        const expected = crypto.createHmac('sha256', secret).update(Buffer.isBuffer(rawBody) ? rawBody : String(rawBody)).digest('hex');
        const got = String(signature).trim().toLowerCase();
        return got.length === expected.length && crypto.timingSafeEqual(Buffer.from(got), Buffer.from(expected));
    }

    /** Verifies and parses a webhook body. Throws PayerNexError(401) when the signature is wrong. */
    static parseWebhook(rawBody, signature, secret) {
        if (!PayerNex.verifySignature(rawBody, signature, secret)) throw new PayerNexError('Invalid PayerNex signature', 401, null);
        return JSON.parse(Buffer.isBuffer(rawBody) ? rawBody.toString('utf8') : rawBody);
    }
}

module.exports = { PayerNex, PayerNexError };
