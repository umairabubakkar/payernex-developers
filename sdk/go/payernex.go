// Package payernex is the PayerNex API client for Go 1.21+ (standard library only).
//
//	pnx := payernex.New(os.Getenv("PAYERNEX_API_KEY"))
//	order, err := pnx.CreateOrder(ctx, payernex.CreateOrderParams{
//		Amount: 25, Currency: "USD", IPNURL: "https://shop.example/ipn",
//	})
//	// redirect the buyer to order.CheckoutURL
//
//	// IPN handler (use the raw body):
//	var ev payernex.OrderEvent
//	if err := payernex.ParseWebhook(raw, r.Header.Get("X-Signature"), secret, &ev); err != nil { 401 }
//	fresh, _ := pnx.GetOrder(ctx, ev.OrderRef) // trust this, not the webhook body
//
// Docs: https://github.com/umairabubakkar/payernex-developers
package payernex

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// DefaultBaseURL is the PayerNex API host.
const DefaultBaseURL = "https://payernex.com"

// Client calls the PayerNex REST API. It is safe for concurrent use.
type Client struct {
	apiKey  string
	baseURL string
	http    *http.Client
}

// Option configures a Client.
type Option func(*Client)

// WithBaseURL points the client at another host (for example a mock server in tests).
func WithBaseURL(u string) Option { return func(c *Client) { c.baseURL = strings.TrimRight(u, "/") } }

// WithHTTPClient sets the HTTP client (default: 30 second timeout).
func WithHTTPClient(h *http.Client) Option { return func(c *Client) { c.http = h } }

// New returns a client for the given API key (live, or a test_ key).
func New(apiKey string, opts ...Option) *Client {
	c := &Client{apiKey: apiKey, baseURL: DefaultBaseURL, http: &http.Client{Timeout: 30 * time.Second}}
	for _, o := range opts {
		o(c)
	}
	return c
}

// TestMode reports whether the key is a sandbox (test_) key.
func (c *Client) TestMode() bool { return strings.HasPrefix(c.apiKey, "test_") }

// Error is returned for any non-2xx response or network failure (Status 0).
type Error struct {
	Status  int
	Message string
	Body    []byte
}

func (e *Error) Error() string {
	if e.Status == 0 {
		return "payernex: " + e.Message
	}
	return fmt.Sprintf("payernex: HTTP %d: %s", e.Status, e.Message)
}

// IsNotFound reports whether err is a PayerNex 404.
func IsNotFound(err error) bool {
	e, ok := err.(*Error)
	return ok && e.Status == http.StatusNotFound
}

type envelope struct {
	Success *bool           `json:"success"`
	Status  string          `json:"status"`
	Data    json.RawMessage `json:"data"`
	Error   string          `json:"error"`
	Message json.RawMessage `json:"message"`
}

// Do sends a request and decodes the response's "data" into out (may be nil).
func (c *Client) Do(ctx context.Context, method, path string, body, out any) error {
	if c.apiKey == "" {
		return &Error{Message: "an API key is required"}
	}
	var rdr io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return &Error{Message: err.Error()}
		}
		rdr = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, rdr)
	if err != nil {
		return &Error{Message: err.Error()}
	}
	req.Header.Set("Authorization", "Bearer "+c.apiKey)
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := c.http.Do(req)
	if err != nil {
		return &Error{Message: "request failed: " + err.Error()}
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(res.Body, 8<<20))

	var env envelope
	jsonErr := json.Unmarshal(raw, &env)
	failed := res.StatusCode < 200 || res.StatusCode >= 300 || jsonErr != nil ||
		(env.Success != nil && !*env.Success) || env.Status == "error"
	if failed {
		msg := env.Error
		if msg == "" {
			var s string
			if json.Unmarshal(env.Message, &s) == nil {
				msg = s
			}
		}
		if msg == "" {
			msg = http.StatusText(res.StatusCode)
		}
		return &Error{Status: res.StatusCode, Message: msg, Body: raw}
	}
	if out == nil || len(env.Data) == 0 {
		return nil
	}
	if err := json.Unmarshal(env.Data, out); err != nil {
		return &Error{Status: res.StatusCode, Message: "decode: " + err.Error(), Body: raw}
	}
	return nil
}

func query(v url.Values) string {
	for k, vals := range v {
		if len(vals) == 0 || vals[0] == "" {
			v.Del(k)
		}
	}
	if len(v) == 0 {
		return ""
	}
	return "?" + v.Encode()
}

// ── Orders ───────────────────────────────────────────────────────────────────

// CreateOrderParams is the body of POST /api/v1/create-order. Only Amount is required.
type CreateOrderParams struct {
	Amount          float64  `json:"amount"`
	Currency        string   `json:"currency,omitempty"`
	CustomerID      string   `json:"customer_id,omitempty"`
	CustomerEmail   string   `json:"customer_email,omitempty"`
	Description     string   `json:"description,omitempty"`
	IPNURL          string   `json:"ipn_url,omitempty"`
	SuccessURL      string   `json:"success_url,omitempty"`
	CancelURL       string   `json:"cancel_url,omitempty"`
	LocalAmount     *float64 `json:"local_amount,omitempty"`
	LocalCurrency   string   `json:"local_currency,omitempty"`
	GatewayID       int      `json:"gateway_id,omitempty"`
	CustomerBalance *float64 `json:"customer_balance,omitempty"`
	SourceWebsite   string   `json:"source_website,omitempty"`
	CustomerRef     string   `json:"customer_ref,omitempty"`
	CustomerCountry string   `json:"customer_country,omitempty"`
}

// ThreeDSecure is the 3D Secure result of a card payment.
type ThreeDSecure struct {
	Result  string `json:"result"`
	Version string `json:"version"`
}

// Card describes a card (Stripe) payment.
type Card struct {
	Brand          string        `json:"brand"`
	Last4          string        `json:"last4"`
	Country        *string       `json:"country"`
	Funding        string        `json:"funding"`
	Wallet         *string       `json:"wallet"`
	ThreeDSecure   *ThreeDSecure `json:"three_d_secure"`
	LiabilityShift bool          `json:"liability_shift"`
	RiskLevel      *string       `json:"risk_level"`
	RiskScore      *float64      `json:"risk_score"`
	CVCCheck       *string       `json:"cvc_check"`
}

// Dispute is the latest chargeback on a card order.
type Dispute struct {
	Status        string  `json:"status"`
	Reason        string  `json:"reason"`
	Amount        float64 `json:"amount"`
	Currency      string  `json:"currency"`
	EvidenceDueBy *string `json:"evidence_due_by"`
	CreatedAt     *string `json:"created_at"`
}

// Order is a PayerNex order (create-order returns a subset of these fields).
type Order struct {
	OrderRef      string   `json:"order_ref"`
	NoteCode      string   `json:"note_code"`
	Amount        float64  `json:"amount"`
	Currency      string   `json:"currency"`
	Status        string   `json:"status"`
	PaidAmount    *float64 `json:"paid_amount"`
	PaidCurrency  *string  `json:"paid_currency"`
	TransactionID *string  `json:"transaction_id"`
	CustomerID    *string  `json:"customer_id"`
	CustomerEmail *string  `json:"customer_email"`
	Description   *string  `json:"description"`
	FeeCharged    float64  `json:"fee_charged"`
	PaidAt        *string  `json:"paid_at"`
	ExpiresAt     string   `json:"expires_at"`
	CreatedAt     string   `json:"created_at"`
	Test          bool     `json:"test"`
	CheckoutURL   string   `json:"checkout_url"`
	WalletAddress string   `json:"wallet_address"`
	Network       string   `json:"network"`
	Token         string   `json:"token"`
	GatewayType   string   `json:"gateway_type"`
	Card          *Card    `json:"card"`
	Dispute       *Dispute `json:"dispute"`
	FailureReason string   `json:"failure_reason"`
}

// CreateOrder calls POST /api/v1/create-order.
func (c *Client) CreateOrder(ctx context.Context, p CreateOrderParams) (*Order, error) {
	var o Order
	return &o, c.Do(ctx, http.MethodPost, "/api/v1/create-order", p, &o)
}

// GetOrder calls GET /api/v1/order/{ref}.
func (c *Client) GetOrder(ctx context.Context, orderRef string) (*Order, error) {
	var o Order
	return &o, c.Do(ctx, http.MethodGet, "/api/v1/order/"+url.PathEscape(orderRef), nil, &o)
}

// ListOrdersParams filters GET /api/v1/orders.
type ListOrdersParams struct {
	Status      string
	CreatedFrom string
	CreatedTo   string
	Limit       int
	Before      string
}

// OrderList is one page of orders.
type OrderList struct {
	Orders     []Order `json:"orders"`
	HasMore    bool    `json:"has_more"`
	NextBefore *string `json:"next_before"`
}

// ListOrders calls GET /api/v1/orders (newest first).
func (c *Client) ListOrders(ctx context.Context, p ListOrdersParams) (*OrderList, error) {
	q := url.Values{"status": {p.Status}, "created_from": {p.CreatedFrom}, "created_to": {p.CreatedTo}, "before": {p.Before}}
	if p.Limit > 0 {
		q.Set("limit", strconv.Itoa(p.Limit))
	}
	var l OrderList
	return &l, c.Do(ctx, http.MethodGet, "/api/v1/orders"+query(q), nil, &l)
}

// CancelResult is the response of cancel-order.
type CancelResult struct {
	OrderRef string `json:"order_ref"`
	Status   string `json:"status"`
	Message  string `json:"message"`
}

// CancelOrder calls POST /api/v1/cancel-order/{ref}. Only pending orders can be cancelled.
func (c *Client) CancelOrder(ctx context.Context, orderRef string) (*CancelResult, error) {
	var r CancelResult
	return &r, c.Do(ctx, http.MethodPost, "/api/v1/cancel-order/"+url.PathEscape(orderRef), nil, &r)
}

// ── Refunds (Stripe orders) ──────────────────────────────────────────────────

// RefundParams is the body of POST /api/v1/refunds. Amount nil refunds everything left.
type RefundParams struct {
	OrderRef       string   `json:"order_ref"`
	Amount         *float64 `json:"amount,omitempty"`
	Reason         string   `json:"reason,omitempty"`
	IdempotencyKey string   `json:"idempotency_key,omitempty"`
}

// Refund is one refund.
type Refund struct {
	OrderRef  string  `json:"order_ref"`
	RefundID  int64   `json:"refund_id"`
	Amount    float64 `json:"amount"`
	Currency  string  `json:"currency"`
	Status    string  `json:"status"`
	Reason    *string `json:"reason"`
	Error     *string `json:"error"`
	CreatedAt string  `json:"created_at"`
}

// CreateRefund calls POST /api/v1/refunds.
func (c *Client) CreateRefund(ctx context.Context, p RefundParams) (*Refund, error) {
	var r Refund
	return &r, c.Do(ctx, http.MethodPost, "/api/v1/refunds", p, &r)
}

// ListRefunds calls GET /api/v1/refunds?order_ref=.
func (c *Client) ListRefunds(ctx context.Context, orderRef string) ([]Refund, error) {
	var out struct {
		Refunds []Refund `json:"refunds"`
	}
	err := c.Do(ctx, http.MethodGet, "/api/v1/refunds"+query(url.Values{"order_ref": {orderRef}}), nil, &out)
	return out.Refunds, err
}

// ── Express Wallet (live key only) ───────────────────────────────────────────

// ExpressWalletParams is the body of POST /api/v1/express_wallet.
type ExpressWalletParams struct {
	MerchantClientID    string `json:"merchant_client_id"`
	MerchantClientEmail string `json:"merchant_client_email,omitempty"`
	MerchantClientName  string `json:"merchant_client_name,omitempty"`
	IPNURL              string `json:"ipn_url,omitempty"`
	SuccessURL          string `json:"success_url,omitempty"`
	FailURL             string `json:"fail_url,omitempty"`
}

// ExpressNetwork is one network a customer can deposit on.
type ExpressNetwork struct {
	Network string   `json:"network"`
	Name    string   `json:"name"`
	Address string   `json:"address"`
	Tokens  []string `json:"tokens"`
}

// ExpressFee is the customer fee the merchant set.
type ExpressFee struct {
	Percent float64 `json:"percent"`
	Fixed   float64 `json:"fixed"`
}

// ExpressWallet is a customer's permanent deposit address.
type ExpressWallet struct {
	MerchantClientID string           `json:"merchant_client_id"`
	Address          string           `json:"address"`
	Networks         []ExpressNetwork `json:"networks"`
	MinDeposit       float64          `json:"min_deposit"`
	Fee              ExpressFee       `json:"fee"`
	OrderURL         string           `json:"order_url"`
}

// CreateExpressWallet creates or returns a customer's address (idempotent per MerchantClientID).
func (c *Client) CreateExpressWallet(ctx context.Context, p ExpressWalletParams) (*ExpressWallet, error) {
	var w ExpressWallet
	return &w, c.Do(ctx, http.MethodPost, "/api/v1/express_wallet", p, &w)
}

// Deposit is one Express Wallet deposit. Amounts are decimal strings.
type Deposit struct {
	DepositID        int64   `json:"deposit_id"`
	MerchantClientID string  `json:"merchant_client_id"`
	Network          string  `json:"network"`
	NetworkName      string  `json:"network_name"`
	Token            string  `json:"token"`
	Amount           string  `json:"amount"`
	Fee              string  `json:"fee"`
	CreditedAmount   string  `json:"credited_amount"`
	Currency         string  `json:"currency"`
	Status           string  `json:"status"`
	TxHash           string  `json:"tx_hash"`
	LogIndex         int     `json:"log_index"`
	ExplorerURL      *string `json:"explorer_url"`
	Swept            bool    `json:"swept"`
	CreatedAt        string  `json:"created_at"`
}

// GetExpressDeposit calls GET /api/v1/express-wallet/deposits/{id}: confirm before crediting.
func (c *Client) GetExpressDeposit(ctx context.Context, depositID int64) (*Deposit, error) {
	var d Deposit
	return &d, c.Do(ctx, http.MethodGet, "/api/v1/express-wallet/deposits/"+strconv.FormatInt(depositID, 10), nil, &d)
}

// ListDepositsParams filters GET /api/v1/express-wallet/deposits.
type ListDepositsParams struct {
	SinceID  int64
	Limit    int
	ClientID string
}

// ListExpressDeposits returns deposits oldest first (use SinceID to catch up).
func (c *Client) ListExpressDeposits(ctx context.Context, p ListDepositsParams) ([]Deposit, error) {
	q := url.Values{"client_id": {p.ClientID}}
	if p.SinceID > 0 {
		q.Set("since_id", strconv.FormatInt(p.SinceID, 10))
	}
	if p.Limit > 0 {
		q.Set("limit", strconv.Itoa(p.Limit))
	}
	var out []Deposit
	err := c.Do(ctx, http.MethodGet, "/api/v1/express-wallet/deposits"+query(q), nil, &out)
	return out, err
}

// ExpressCustomer is a customer with their addresses and last deposits.
type ExpressCustomer struct {
	MerchantClientID string           `json:"merchant_client_id"`
	Name             *string          `json:"name"`
	Email            *string          `json:"email"`
	Networks         []ExpressNetwork `json:"networks"`
	OrderURL         string           `json:"order_url"`
	Deposits         []Deposit        `json:"deposits"`
}

// GetExpressCustomer calls GET /api/v1/express-wallet/customers/{merchant_client_id}.
func (c *Client) GetExpressCustomer(ctx context.Context, clientID string) (*ExpressCustomer, error) {
	var cu ExpressCustomer
	return &cu, c.Do(ctx, http.MethodGet, "/api/v1/express-wallet/customers/"+url.PathEscape(clientID), nil, &cu)
}

// ── Webhooks ─────────────────────────────────────────────────────────────────

// OrderEvent is the body of payment.completed / payment.disputed (order IPN)
// and of the order.* webhook endpoint events.
type OrderEvent struct {
	Event         string   `json:"event"`
	OrderRef      string   `json:"order_ref"`
	Amount        float64  `json:"amount"`
	PaidAmount    *float64 `json:"paid_amount"`
	Currency      string   `json:"currency"`
	PaidCurrency  *string  `json:"paid_currency"`
	Status        string   `json:"status"`
	TransactionID string   `json:"transaction_id"`
	CustomerID    *string  `json:"customer_id"`
	CustomerEmail *string  `json:"customer_email"`
	Description   *string  `json:"description"`
	Reason        string   `json:"reason"`
	EvidenceDueBy *string  `json:"evidence_due_by"`
	Test          bool     `json:"test"`
	Card          *Card    `json:"card"`
}

// ExpressEvent is the body of express_wallet.paid sent to a customer's ipn_url.
type ExpressEvent struct {
	ID        string `json:"id"`
	Type      string `json:"type"`
	CreatedAt string `json:"created_at"`
	Data      struct {
		Deposit
		CustomerName  *string `json:"customer_name"`
		CustomerEmail *string `json:"customer_email"`
		Address       string  `json:"address"`
		BlockNumber   string  `json:"block_number"`
		From          *string `json:"from"`
	} `json:"data"`
}

// VerifySignature checks X-Signature (order and Express IPN, account Webhook Secret)
// or X-PayerNex-Signature (webhook endpoint, endpoint secret): lowercase hex
// HMAC-SHA256 of the raw body.
func VerifySignature(rawBody []byte, signature, secret string) bool {
	if len(rawBody) == 0 || signature == "" || secret == "" {
		return false
	}
	m := hmac.New(sha256.New, []byte(secret))
	m.Write(rawBody)
	expected := hex.EncodeToString(m.Sum(nil))
	return hmac.Equal([]byte(expected), []byte(strings.ToLower(strings.TrimSpace(signature))))
}

// ErrInvalidSignature is returned by ParseWebhook for a bad signature (answer 401).
var ErrInvalidSignature = &Error{Status: http.StatusUnauthorized, Message: "invalid PayerNex signature"}

// ParseWebhook verifies the signature and decodes the raw body into v.
func ParseWebhook(rawBody []byte, signature, secret string, v any) error {
	if !VerifySignature(rawBody, signature, secret) {
		return ErrInvalidSignature
	}
	return json.Unmarshal(rawBody, v)
}
