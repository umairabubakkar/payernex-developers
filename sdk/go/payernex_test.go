package payernex

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func mock(t *testing.T) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Header.Get("Authorization") != "Bearer test_key" {
			w.WriteHeader(401)
			io.WriteString(w, `{"error":"Invalid API key"}`)
			return
		}
		switch {
		case r.Method == "POST" && r.URL.Path == "/api/v1/create-order":
			var p map[string]any
			json.NewDecoder(r.Body).Decode(&p)
			if p["amount"] == nil {
				w.WriteHeader(422)
				io.WriteString(w, `{"error":"Valid amount is required (0.01 - 1,000,000)"}`)
				return
			}
			w.WriteHeader(201)
			io.WriteString(w, `{"success":true,"data":{"order_ref":"ORD-0000000000000001","amount":25,"currency":"USD","status":"pending","checkout_url":"https://payernex.com/checkout/x","expires_at":"2026-12-03T10:00:00.000Z","test":true}}`)
		case r.URL.Path == "/api/v1/order/ORD-0000000000000001":
			io.WriteString(w, `{"success":true,"data":{"order_ref":"ORD-0000000000000001","amount":25,"paid_amount":25,"paid_currency":"USD","currency":"USD","status":"paid","test":true}}`)
		case r.URL.Path == "/api/v1/orders":
			io.WriteString(w, `{"success":true,"data":{"orders":[],"has_more":false,"next_before":null,"q":"`+r.URL.RawQuery+`"}}`)
		case r.Method == "POST" && r.URL.Path == "/api/v1/express_wallet":
			var p map[string]any
			json.NewDecoder(r.Body).Decode(&p)
			if id, _ := p["merchant_client_id"].(string); id == "" {
				w.WriteHeader(422)
				io.WriteString(w, `{"status":"error","message":"merchant_client_id is required (max 100 characters)."}`)
				return
			}
			io.WriteString(w, `{"status":"success","data":{"merchant_client_id":"42","address":"0xabc","networks":[{"network":"bsc","name":"Binance [BEP-20]","address":"0xabc","tokens":["USDT","USDC"]}],"min_deposit":10,"fee":{"percent":0,"fixed":0.1},"order_url":"https://payernex.com/express/t"}}`)
		case r.URL.Path == "/api/v1/express-wallet/deposits/501":
			io.WriteString(w, `{"status":"success","data":{"deposit_id":501,"merchant_client_id":"42","amount":"25","fee":"0.10","credited_amount":"24.90","currency":"USD","status":"credited"}}`)
		case r.URL.Path == "/api/v1/express-wallet/deposits":
			if r.URL.RawQuery != "client_id=42&limit=5&since_id=500" {
				t.Errorf("deposits query = %q", r.URL.RawQuery)
			}
			io.WriteString(w, `{"status":"success","data":[{"deposit_id":501,"status":"credited","credited_amount":"24.90"}]}`)
		default:
			w.WriteHeader(404)
			io.WriteString(w, `{"status":"error","message":"Deposit not found."}`)
		}
	}))
}

func TestClient(t *testing.T) {
	srv := mock(t)
	defer srv.Close()
	ctx := context.Background()
	c := New("test_key", WithBaseURL(srv.URL))
	if !c.TestMode() {
		t.Fatal("expected test mode")
	}

	o, err := c.CreateOrder(ctx, CreateOrderParams{Amount: 25, Currency: "USD"})
	if err != nil || o.OrderRef != "ORD-0000000000000001" || o.CheckoutURL == "" || !o.Test {
		t.Fatalf("create: %+v %v", o, err)
	}
	g, err := c.GetOrder(ctx, o.OrderRef)
	if err != nil || g.Status != "paid" || g.PaidAmount == nil || *g.PaidAmount != 25 {
		t.Fatalf("get: %+v %v", g, err)
	}
	l, err := c.ListOrders(ctx, ListOrdersParams{Status: "paid", Limit: 5})
	if err != nil || l.HasMore {
		t.Fatalf("list: %+v %v", l, err)
	}
	wl, err := c.CreateExpressWallet(ctx, ExpressWalletParams{MerchantClientID: "42"})
	if err != nil || wl.OrderURL == "" || len(wl.Networks) != 1 || wl.Fee.Fixed != 0.1 {
		t.Fatalf("express: %+v %v", wl, err)
	}
	d, err := c.GetExpressDeposit(ctx, 501)
	if err != nil || d.CreditedAmount != "24.90" || d.Status != "credited" {
		t.Fatalf("deposit: %+v %v", d, err)
	}
	ds, err := c.ListExpressDeposits(ctx, ListDepositsParams{SinceID: 500, Limit: 5, ClientID: "42"})
	if err != nil || len(ds) != 1 || ds[0].DepositID != 501 {
		t.Fatalf("deposits: %+v %v", ds, err)
	}

	_, err = c.GetExpressDeposit(ctx, 999)
	if !IsNotFound(err) || err.(*Error).Message != "Deposit not found." {
		t.Fatalf("404: %v", err)
	}
	_, err = c.CreateExpressWallet(ctx, ExpressWalletParams{})
	if e, ok := err.(*Error); !ok || e.Status != 422 || e.Message != "merchant_client_id is required (max 100 characters)." {
		t.Fatalf("422 express: %v", err)
	}
	_, err = New("wrong", WithBaseURL(srv.URL)).GetOrder(ctx, "x")
	if e, ok := err.(*Error); !ok || e.Status != 401 || e.Message != "Invalid API key" {
		t.Fatalf("401: %v", err)
	}
	_, err = New("k", WithBaseURL("http://127.0.0.1:1")).GetOrder(ctx, "x")
	if e, ok := err.(*Error); !ok || e.Status != 0 {
		t.Fatalf("network: %v", err)
	}
}

func TestWebhook(t *testing.T) {
	body := []byte(`{"event":"payment.completed","order_ref":"ORD-1","amount":25,"status":"paid","test":true}`)
	m := hmac.New(sha256.New, []byte("s3cret"))
	m.Write(body)
	sig := hex.EncodeToString(m.Sum(nil))

	var ev OrderEvent
	if err := ParseWebhook(body, sig, "s3cret", &ev); err != nil || ev.OrderRef != "ORD-1" || !ev.Test {
		t.Fatalf("parse: %+v %v", ev, err)
	}
	if ParseWebhook(body, sig, "wrong", &ev) != ErrInvalidSignature {
		t.Fatal("wrong secret accepted")
	}
	if VerifySignature(append(body, ' '), sig, "s3cret") {
		t.Fatal("changed body accepted")
	}

	xbody := []byte(`{"id":"evt_ew_581","type":"express_wallet.paid","data":{"deposit_id":581,"merchant_client_id":"1042","credited_amount":"49.90","status":"credited","address":"0x1"}}`)
	m = hmac.New(sha256.New, []byte("s3cret"))
	m.Write(xbody)
	var xe ExpressEvent
	if err := ParseWebhook(xbody, hex.EncodeToString(m.Sum(nil)), "s3cret", &xe); err != nil ||
		xe.Type != "express_wallet.paid" || xe.Data.DepositID != 581 || xe.Data.CreditedAmount != "49.90" || xe.Data.Address != "0x1" {
		t.Fatalf("express parse: %+v %v", xe, err)
	}
}
