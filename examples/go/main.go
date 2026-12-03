// PayerNex example integration for Go (net/http, standard library only).
//
//  1. Orders:           POST /pay/{invoiceId} → hosted checkout → POST /payernex/webhook
//  2. Express Checkout: POST /api/add-funds → order_url in a popup/iframe
//     → POST /payernex/express-ipn → balance credited once
//
// The "database" is in memory (guarded by a mutex) so the example runs with no
// setup. In your app use real tables with UNIQUE order_ref and deposit_id.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"html/template"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"time"

	payernex "github.com/umairabubakkar/payernex-developers/sdk/go"
)

type invoice struct {
	ID, UserID    string
	Total         float64
	Currency      string
	Paid          bool
	NeedsReview   bool
	OrderRef      string
	CheckoutURL   string
	ExpiresAt     time.Time
	PayAmount     float64
	PayCurrency   string
	TransactionID string
}

type user struct {
	ID, Name, Email string
	Balance         float64
}

type app struct {
	pnx, pnxLive *payernex.Client
	secret       string
	publicURL    string
	acceptTest   bool

	mu        sync.Mutex
	invoices  map[string]*invoice
	users     map[string]*user
	credited  map[int64]bool // UNIQUE(deposit_id) in a real database
	lastDepID int64
}

func main() {
	key, secret := os.Getenv("PAYERNEX_API_KEY"), os.Getenv("PAYERNEX_WEBHOOK_SECRET")
	if key == "" || secret == "" {
		log.Fatal("set PAYERNEX_API_KEY and PAYERNEX_WEBHOOK_SECRET")
	}
	var opts []payernex.Option
	if base := os.Getenv("PAYERNEX_BASE_URL"); base != "" { // only for a mock server
		opts = append(opts, payernex.WithBaseURL(base))
	}
	liveKey := os.Getenv("PAYERNEX_LIVE_API_KEY") // Express Wallet needs the live key
	if liveKey == "" {
		liveKey = key
	}
	port := envOr("PORT", "8080")
	a := &app{
		pnx:        payernex.New(key, opts...),
		pnxLive:    payernex.New(liveKey, opts...),
		secret:     secret,
		publicURL:  envOr("PUBLIC_URL", "http://localhost:"+port),
		acceptTest: os.Getenv("ACCEPT_TEST_PAYMENTS") == "1",
		invoices:   map[string]*invoice{"1001": {ID: "1001", UserID: "42", Total: 5, Currency: "USD"}},
		users:      map[string]*user{"42": {ID: "42", Name: "Demo User", Email: "demo@example.com"}},
		credited:   map[int64]bool{},
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", a.index)
	mux.HandleFunc("POST /pay/{id}", a.pay)
	mux.HandleFunc("GET /return/{id}", a.returnPage)
	mux.HandleFunc("POST /api/add-funds", a.addFunds)
	mux.HandleFunc("POST /payernex/webhook", a.webhook)
	mux.HandleFunc("POST /payernex/express-ipn", a.expressIPN)
	mux.Handle("GET /widget/", http.StripPrefix("/widget/", http.FileServer(http.Dir(filepath.Join("..", "express-checkout-widget")))))

	go a.reconcileLoop()
	log.Printf("PayerNex Go example on http://localhost:%s (test key: %v)", port, a.pnx.TestMode())
	log.Fatal(http.ListenAndServe(":"+port, mux))
}

// ── Pay an invoice: reuse a pending order or create one, then redirect ──────
func (a *app) pay(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	a.mu.Lock()
	inv := a.invoices[r.PathValue("id")]
	var snapshot invoice
	if inv != nil {
		snapshot = *inv
	}
	a.mu.Unlock()
	if inv == nil {
		http.NotFound(w, r)
		return
	}
	if snapshot.Paid {
		http.Redirect(w, r, "/", http.StatusFound)
		return
	}
	if snapshot.OrderRef != "" && time.Until(snapshot.ExpiresAt) > 2*time.Minute {
		if o, err := a.pnx.GetOrder(ctx, snapshot.OrderRef); err == nil && o.Status == "pending" {
			http.Redirect(w, r, snapshot.CheckoutURL, http.StatusFound)
			return
		}
	}
	order, err := a.pnx.CreateOrder(ctx, payernex.CreateOrderParams{
		Amount:      snapshot.Total,
		Currency:    snapshot.Currency,
		CustomerID:  "GODEMO-" + snapshot.ID,
		Description: "Invoice #" + snapshot.ID,
		IPNURL:      a.publicURL + "/payernex/webhook",
		SuccessURL:  a.publicURL + "/return/" + snapshot.ID,
		CancelURL:   a.publicURL + "/",
		CustomerRef: snapshot.UserID,
	})
	if err != nil {
		log.Printf("[payernex] create-order: %v", err)
		http.Error(w, "This payment method is unavailable right now. Please try again.", http.StatusBadGateway)
		return
	}
	expires, _ := time.Parse(time.RFC3339, order.ExpiresAt)
	a.mu.Lock() // save BEFORE redirecting
	inv.OrderRef, inv.CheckoutURL, inv.ExpiresAt = order.OrderRef, order.CheckoutURL, expires
	inv.PayAmount, inv.PayCurrency = order.Amount, order.Currency
	a.mu.Unlock()
	http.Redirect(w, r, order.CheckoutURL, http.StatusFound)
}

// ── Order IPN ───────────────────────────────────────────────────────────────
func (a *app) webhook(w http.ResponseWriter, r *http.Request) {
	raw, err := io.ReadAll(io.LimitReader(r.Body, 1<<20)) // raw bytes: the signature covers them
	if err != nil {
		http.Error(w, "bad body", http.StatusBadRequest)
		return
	}
	var ev payernex.OrderEvent
	if err := payernex.ParseWebhook(raw, r.Header.Get("X-Signature"), a.secret, &ev); err != nil {
		http.Error(w, "invalid signature", http.StatusUnauthorized)
		return
	}
	switch ev.Event {
	case "payment.disputed":
		log.Printf("[payernex] dispute %s %s %s", ev.OrderRef, ev.Status, ev.Reason)
		fmt.Fprint(w, "ok")
		return
	case "payment.completed":
	default:
		fmt.Fprint(w, "ignored")
		return
	}
	inv := a.findByOrderRef(ev.OrderRef)
	if inv == nil {
		fmt.Fprint(w, "unknown order") // not created by this site
		return
	}
	order, err := a.pnx.GetOrder(r.Context(), ev.OrderRef) // trust the API, not the body
	if err != nil {
		http.Error(w, "retry later", http.StatusInternalServerError) // PayerNex retries
		return
	}
	result := a.applyPaidOrder(inv, order, ev.TransactionID)
	if result == "not-paid" {
		w.WriteHeader(http.StatusConflict)
	}
	fmt.Fprint(w, result)
}

// ── Express Checkout ────────────────────────────────────────────────────────
func (a *app) addFunds(w http.ResponseWriter, r *http.Request) {
	a.mu.Lock()
	u := *a.users["42"] // your session user in real code, never from the request
	a.mu.Unlock()
	wl, err := a.pnxLive.CreateExpressWallet(r.Context(), payernex.ExpressWalletParams{
		MerchantClientID:    u.ID,
		MerchantClientEmail: u.Email,
		MerchantClientName:  u.Name,
		IPNURL:              a.publicURL + "/payernex/express-ipn",
	})
	w.Header().Set("Content-Type", "application/json")
	if err != nil {
		log.Printf("[payernex] express_wallet: %v", err)
		w.WriteHeader(http.StatusServiceUnavailable)
		json.NewEncoder(w).Encode(map[string]string{"error": "Crypto top-up is not available right now."})
		return
	}
	json.NewEncoder(w).Encode(map[string]any{
		"order_url": wl.OrderURL, "address": wl.Address, "networks": wl.Networks,
		"min_deposit": wl.MinDeposit, "fee": wl.Fee,
	})
}

func (a *app) expressIPN(w http.ResponseWriter, r *http.Request) {
	raw, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		http.Error(w, "bad body", http.StatusBadRequest)
		return
	}
	var ev payernex.ExpressEvent
	if err := payernex.ParseWebhook(raw, r.Header.Get("X-Signature"), a.secret, &ev); err != nil {
		http.Error(w, "invalid signature", http.StatusUnauthorized)
		return
	}
	if ev.Type != "express_wallet.paid" || ev.Data.DepositID == 0 {
		fmt.Fprint(w, "ignored")
		return
	}
	dep, err := a.pnxLive.GetExpressDeposit(r.Context(), ev.Data.DepositID) // confirm with the API
	if payernex.IsNotFound(err) {
		http.Error(w, "unknown deposit", http.StatusConflict)
		return
	} else if err != nil {
		http.Error(w, "retry later", http.StatusInternalServerError)
		return
	}
	fmt.Fprint(w, a.creditDeposit(dep))
}

// ── Shared logic (webhook, return page and reconcile job use the same code) ─
func (a *app) applyPaidOrder(inv *invoice, o *payernex.Order, txID string) string {
	a.mu.Lock()
	defer a.mu.Unlock()
	if inv.Paid {
		return "already paid"
	}
	if o.Status != "paid" {
		return "not-paid"
	}
	if o.Test && !a.acceptTest {
		return "test payment ignored"
	}
	if o.PaidCurrency == nil || *o.PaidCurrency != inv.PayCurrency || o.PaidAmount == nil || *o.PaidAmount+0.01 < inv.PayAmount {
		inv.NeedsReview = true
		return "needs review"
	}
	inv.Paid = true
	if txID == "" {
		txID = o.OrderRef
	}
	inv.TransactionID = txID
	log.Printf("[payernex] invoice %s paid by %s", inv.ID, inv.OrderRef)
	return "ok"
}

func (a *app) creditDeposit(dep *payernex.Deposit) string {
	if dep.Status != "credited" {
		return "not credited (" + dep.Status + ")"
	}
	amount, err := strconv.ParseFloat(dep.CreditedAmount, 64)
	if err != nil {
		return "bad amount"
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if dep.DepositID > a.lastDepID {
		a.lastDepID = dep.DepositID
	}
	if a.credited[dep.DepositID] {
		return "already credited"
	}
	u := a.users[dep.MerchantClientID]
	if u == nil {
		return "unknown customer"
	}
	// In SQL: INSERT the deposit + UPDATE the balance in ONE transaction;
	// the UNIQUE index on deposit_id makes a repeat fail.
	a.credited[dep.DepositID] = true
	u.Balance += amount
	log.Printf("[payernex] deposit %d: +%s USD to user %s", dep.DepositID, dep.CreditedAmount, u.ID)
	return "ok"
}

func (a *app) findByOrderRef(ref string) *invoice {
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, inv := range a.invoices {
		if ref != "" && inv.OrderRef == ref {
			return inv
		}
	}
	return nil
}

// Catches webhooks your server missed.
func (a *app) reconcileLoop() {
	for range time.Tick(5 * time.Minute) {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		a.mu.Lock()
		var pending []*invoice
		for _, inv := range a.invoices {
			if !inv.Paid && inv.OrderRef != "" {
				pending = append(pending, inv)
			}
		}
		since := a.lastDepID
		a.mu.Unlock()
		for _, inv := range pending {
			if o, err := a.pnx.GetOrder(ctx, inv.OrderRef); err == nil {
				a.applyPaidOrder(inv, o, "")
			}
		}
		if os.Getenv("PAYERNEX_LIVE_API_KEY") != "" {
			if deps, err := a.pnxLive.ListExpressDeposits(ctx, payernex.ListDepositsParams{SinceID: since, Limit: 100}); err == nil {
				for i := range deps {
					a.creditDeposit(&deps[i])
				}
			}
		}
		cancel()
	}
}

// ── Pages ───────────────────────────────────────────────────────────────────
var page = template.Must(template.New("index").Parse(`<!doctype html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1">
<title>PayerNex Go example</title>
<style>body{font:16px/1.5 system-ui,sans-serif;max-width:560px;margin:40px auto;padding:0 16px}
.card{border:1px solid #e5e7eb;border-radius:12px;padding:20px;margin:16px 0}
button{font:inherit;padding:10px 16px;border-radius:8px;border:0;background:#111;color:#fff;cursor:pointer}</style></head>
<body><h1>Go example</h1>
<div class="card"><h2>Invoice #{{.Inv.ID}}: {{printf "%.2f" .Inv.Total}} {{.Inv.Currency}}</h2>
{{if .Inv.Paid}}<p><strong>Paid</strong> ({{.Inv.TransactionID}})</p>
{{else}}<form method="post" action="/pay/{{.Inv.ID}}"><button>Pay with PayerNex</button></form>{{end}}</div>
<div class="card"><h2>Balance: {{printf "%.2f" .User.Balance}} USD</h2>
<button type="button" id="add">Add funds with crypto</button></div>
<script src="/widget/payernex-express.js"></script>
<script>
document.getElementById('add').onclick = function () {
  fetch('/api/add-funds', { method: 'POST' }).then(function (r) { return r.json(); }).then(function (d) {
    if (!d.order_url) return alert(d.error || 'Not available right now');
    PayerNexExpress.open({ url: d.order_url, mode: 'popup',
      onPaid: function () { setTimeout(function () { location.reload(); }, 3000); },
      onClose: function () { location.reload(); } });
  });
};
</script></body></html>`))

func (a *app) index(w http.ResponseWriter, r *http.Request) {
	a.mu.Lock()
	data := struct {
		Inv  invoice
		User user
	}{*a.invoices["1001"], *a.users["42"]}
	a.mu.Unlock()
	page.Execute(w, data)
}

// success_url: opening it proves nothing, so ask the API if the webhook hasn't arrived.
func (a *app) returnPage(w http.ResponseWriter, r *http.Request) {
	a.mu.Lock()
	inv := a.invoices[r.PathValue("id")]
	a.mu.Unlock()
	if inv == nil {
		http.NotFound(w, r)
		return
	}
	a.mu.Lock()
	paid, ref := inv.Paid, inv.OrderRef
	a.mu.Unlock()
	if !paid && ref != "" {
		if o, err := a.pnx.GetOrder(r.Context(), ref); err == nil {
			paid = a.applyPaidOrder(inv, o, "") == "ok"
		}
	}
	if paid {
		fmt.Fprint(w, `<!doctype html><meta charset="utf-8"><h1>Payment received</h1><a href="/">Back</a>`)
		return
	}
	fmt.Fprint(w, `<!doctype html><meta charset="utf-8"><meta http-equiv="refresh" content="4"><h1>Confirming your payment…</h1><a href="/">Back</a>`)
}

func envOr(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}
