#!/usr/bin/env bash
# Sends a correctly signed express_wallet.paid IPN to YOUR handler.
#
#   PAYERNEX_WEBHOOK_SECRET=... ./send-test-express-ipn.sh <url> [merchant_client_id] [amount] [deposit_id]
#
# The deposit_id is fake, so a handler that confirms with
# GET /api/v1/express-wallet/deposits/{id} will (correctly) refuse to credit it.
# Run it twice with the same deposit_id to check you never credit twice.
set -euo pipefail
URL="${1:?usage: PAYERNEX_WEBHOOK_SECRET=... $0 <url> [merchant_client_id] [amount] [deposit_id]}"
CLIENT="${2:-test-user-1}"
AMOUNT="${3:-25}"
DEP="${4:-999999999}"
SECRET="${PAYERNEX_WEBHOOK_SECRET:?set PAYERNEX_WEBHOOK_SECRET (Dashboard -> Developer -> Webhook Secret)}"
NOW="$(date -u +%Y-%m-%dT%H:%M:%S.000Z)"
FEE="0.10"
CREDIT=$(awk -v a="$AMOUNT" -v f="$FEE" 'BEGIN { printf "%.2f", a - f }')
TX="0x$(openssl rand -hex 32)"

BODY=$(printf '{"id":"evt_ew_%s","type":"express_wallet.paid","created_at":"%s","data":{"deposit_id":%s,"merchant_client_id":"%s","customer_name":null,"customer_email":null,"network":"bsc","network_name":"Binance [BEP-20]","token":"USDT","amount":"%s","fee":"%s","credited_amount":"%s","currency":"USD","address":"0x0000000000000000000000000000000000000001","tx_hash":"%s","log_index":0,"block_number":"1","from":null,"explorer_url":"https://bscscan.com/tx/%s","status":"credited"}}' \
  "$DEP" "$NOW" "$DEP" "$CLIENT" "$AMOUNT" "$FEE" "$CREDIT" "$TX" "$TX")
SIG=$(printf '%s' "$BODY" | openssl dgst -sha256 -hmac "$SECRET" | sed 's/^.* //')

echo "POST $URL"
echo "X-Signature: $SIG"
curl -sS -i -X POST "$URL" \
  -H "Content-Type: application/json" \
  -H "Accept: application/json" \
  -H "X-Signature: $SIG" \
  -H "X-PayerNex-Signature: $SIG" \
  -H "X-Webhook-Event: express_wallet.paid" \
  --data-raw "$BODY"
echo
