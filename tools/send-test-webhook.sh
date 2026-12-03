#!/usr/bin/env bash
# Sends a correctly signed payment.completed webhook to YOUR handler, so you can
# test signature checking and idempotency without creating an order.
#
#   PAYERNEX_WEBHOOK_SECRET=... ./send-test-webhook.sh <url> [order_ref] [amount] [currency]
#
# The order_ref is fake unless you pass a real one, so a handler that confirms
# with GET /api/v1/order/{ref} will (correctly) refuse to fulfil it.
set -euo pipefail
URL="${1:?usage: PAYERNEX_WEBHOOK_SECRET=... $0 <url> [order_ref] [amount] [currency]}"
REF="${2:-ORD-0000000000000000}"
AMOUNT="${3:-25}"
CUR="${4:-USDT}"
SECRET="${PAYERNEX_WEBHOOK_SECRET:?set PAYERNEX_WEBHOOK_SECRET (Dashboard -> Developer -> Webhook Secret)}"
NOW="$(date -u +%Y-%m-%dT%H:%M:%S.000Z)"

BODY=$(printf '{"event":"payment.completed","order_ref":"%s","amount":%s,"paid_amount":%s,"currency":"%s","paid_currency":"%s","status":"paid","transaction_id":"%s","binance_internal_id":null,"binance_order_no":null,"customer_id":"test_customer","customer_email":null,"description":"Test webhook","fee_charged":0,"paid_at":"%s","created_at":"%s","test":true}' \
  "$REF" "$AMOUNT" "$AMOUNT" "$CUR" "$CUR" "$REF" "$NOW" "$NOW")
SIG=$(printf '%s' "$BODY" | openssl dgst -sha256 -hmac "$SECRET" | sed 's/^.* //')

echo "POST $URL"
echo "X-Signature: $SIG"
curl -sS -i -X POST "$URL" \
  -H "Content-Type: application/json" \
  -H "Accept: application/json" \
  -H "X-Signature: $SIG" \
  -H "X-Webhook-Event: payment.completed" \
  --data-raw "$BODY"
echo
