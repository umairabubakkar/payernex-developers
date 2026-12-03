# Security

## Reporting a vulnerability

If you find a security problem in PayerNex, the SDKs or the examples, email **support@payernex.com** with the subject "Security". Please include what you found, the steps to reproduce it, and the impact. Don't open a public issue for it, and don't test against other merchants' accounts or orders.

## Keeping your integration safe

- Keep the API key, test key and Webhook Secret on your server. Never commit them, put them in browser or app code, or paste them into support tickets or issues.
- If a key may have leaked, regenerate it in **Dashboard → Developer** straight away.
- Verify every webhook signature against the raw body, confirm with the API, and credit each `order_ref` / `deposit_id` once.
- Ignore `"test": true` events in production.
