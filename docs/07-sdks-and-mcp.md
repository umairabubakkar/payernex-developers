# 7. SDKs and MCP server

## 7.1 SDKs

Each SDK has **no dependencies**. Node.js, PHP and Python are one file each: copy it into your project. Go is a module.

| Language | File | Needs |
|----------|------|-------|
| Node.js | [`sdk/node/payernex.js`](../sdk/node/payernex.js) | Node 18+ (built-in `fetch`) |
| PHP | [`sdk/php/PayerNex.php`](../sdk/php/PayerNex.php) | PHP 7.2+ with `curl` |
| Python | [`sdk/python/payernex.py`](../sdk/python/payernex.py) | Python 3.8+ |
| Go | [`sdk/go`](../sdk/go) (`go get github.com/umairabubakkar/payernex-developers/sdk/go@main`) | Go 1.21+ |

The Node.js, PHP and Python files are also downloadable from `https://payernex.com/downloads/sdk/`.

### Methods

| What | Node.js | PHP | Python | Go |
|------|---------|-----|--------|----|
| Create order | `createOrder(params)` | `createOrder($params)` | `create_order(**params)` | `CreateOrder(ctx, CreateOrderParams{…})` |
| Get order | `getOrder(ref)` | `getOrder($ref)` | `get_order(ref)` | `GetOrder(ctx, ref)` |
| List orders | `listOrders({status, limit, before, …})` | `listOrders($query)` | `list_orders(**query)` | `ListOrders(ctx, ListOrdersParams{…})` |
| Cancel order | `cancelOrder(ref)` | `cancelOrder($ref)` | `cancel_order(ref)` | `CancelOrder(ctx, ref)` |
| Create refund | `createRefund({order_ref, amount?, reason?, idempotency_key?})` | `createRefund($params)` | `create_refund(ref, amount=, reason=, idempotency_key=)` | `CreateRefund(ctx, RefundParams{…})` |
| List refunds | `listRefunds(ref)` | `listRefunds($ref)` | `list_refunds(ref)` | `ListRefunds(ctx, ref)` |
| Express: create/fetch address | `createExpressWallet(params)` | `createExpressWallet($params)` | `create_express_wallet(client_id, **params)` | `CreateExpressWallet(ctx, ExpressWalletParams{…})` |
| Express: one deposit | `getExpressDeposit(id)` | `getExpressDeposit($id)` | `get_express_deposit(id)` | `GetExpressDeposit(ctx, id)` |
| Express: list deposits | `listExpressDeposits({since_id, limit, client_id})` | `listExpressDeposits($query)` | `list_express_deposits(**query)` | `ListExpressDeposits(ctx, ListDepositsParams{…})` |
| Express: customer | `getExpressCustomer(clientId)` | `getExpressCustomer($clientId)` | `get_express_customer(client_id)` | `GetExpressCustomer(ctx, clientID)` |
| Verify signature | `PayerNex.verifySignature(raw, sig, secret)` | `Client::verifySignature(…)` | `PayerNex.verify_signature(…)` | `payernex.VerifySignature(raw, sig, secret)` |
| Verify + parse webhook | `PayerNex.parseWebhook(raw, sig, secret)` | `Client::parseWebhook(…)` | `PayerNex.parse_webhook(…)` | `payernex.ParseWebhook(raw, sig, secret, &ev)` |
| Test key? | `pnx.testMode` | `$pnx->isTestMode()` | `pnx.test_mode` | `pnx.TestMode()` |
| Any other call | `request(method, path, body)` | `request($method, $path, $body)` | `request(method, path, body)` | `Do(ctx, method, path, body, &out)` |

Every method returns the response's `data`. Errors throw `PayerNexError` (PHP: `PayerNex\PayerNexException`; Go returns a `*payernex.Error`) with the HTTP status (`.status` / `getCode()` / `.Status`, `0` for a network error) and the API's message.

### Node.js

```js
const { PayerNex, PayerNexError } = require('./payernex');
const pnx = new PayerNex(process.env.PAYERNEX_API_KEY);         // { baseUrl, timeoutMs } optional

try {
  const order = await pnx.createOrder({ amount: 25, currency: 'USD', ipn_url: 'https://shop.example/ipn' });
  console.log(order.order_ref, order.checkout_url);
} catch (e) {
  if (e instanceof PayerNexError) console.error(e.status, e.message);
}
```

### PHP

```php
require 'PayerNex.php';
$pnx = new PayerNex\Client(getenv('PAYERNEX_API_KEY'));       // ($apiKey, $baseUrl, $timeout)

try {
    $order = $pnx->createOrder(['amount' => 25, 'currency' => 'USD', 'ipn_url' => 'https://shop.example/ipn.php']);
} catch (PayerNex\PayerNexException $e) {
    error_log($e->getCode() . ' ' . $e->getMessage());
}
```

### Python

```python
from payernex import PayerNex, PayerNexError
pnx = PayerNex(os.environ["PAYERNEX_API_KEY"])                 # base_url=, timeout=

try:
    order = pnx.create_order(amount=25, currency="USD", ipn_url="https://shop.example/ipn")
except PayerNexError as e:
    print(e.status, e)
```

### Go

```go
import payernex "github.com/umairabubakkar/payernex-developers/sdk/go"

pnx := payernex.New(os.Getenv("PAYERNEX_API_KEY")) // options: payernex.WithBaseURL(…), payernex.WithHTTPClient(…)

order, err := pnx.CreateOrder(ctx, payernex.CreateOrderParams{
	Amount: 25, Currency: "USD", IPNURL: "https://shop.example/ipn",
})
var apiErr *payernex.Error
if errors.As(err, &apiErr) {
	log.Println(apiErr.Status, apiErr.Message)
}
```

Express Wallet amounts are decimal strings (`dep.CreditedAmount == "49.90"`); parse them with `strconv.ParseFloat` or a decimal library. `payernex.IsNotFound(err)` tells you an order or deposit doesn't exist. Run the SDK's tests with `cd sdk/go && go test ./...`.

## 7.2 MCP server for AI assistants

[`mcp/payernex-mcp.js`](../mcp/payernex-mcp.js) connects a PayerNex account to AI assistants that support the Model Context Protocol (Claude Desktop, Claude Code, Cursor…). It runs on your own computer, needs Node.js 18+, and only talks to the PayerNex API with your key.

**Claude Desktop** (Settings → Developer → Edit Config):

```json
{
  "mcpServers": {
    "payernex": {
      "command": "node",
      "args": ["/full/path/to/payernex-mcp.js"],
      "env": { "PAYERNEX_API_KEY": "YOUR_API_KEY" }
    }
  }
}
```

**Claude Code:**

```bash
claude mcp add payernex -e PAYERNEX_API_KEY=YOUR_API_KEY -- node /full/path/to/payernex-mcp.js
```

| Tool | What it does |
|------|--------------|
| `list_orders`, `get_order` | Find orders by status and date |
| `sales_summary` | Paid totals per currency over the last N days, plus orders waiting for review |
| `create_checkout` | Create a 30-minute payment link |
| `cancel_order` | Cancel a pending order |
| `list_refunds`, `create_refund` | See refunds and refund card payments |

Start with a test key. With a live key, keep the assistant's approval prompt on for `cancel_order` and `create_refund`.

Next: [08-go-live-checklist.md](08-go-live-checklist.md).
