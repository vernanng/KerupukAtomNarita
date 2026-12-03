package httpserver

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"example.com/go-web-app/internal/sqlite"
	"example.com/go-web-app/internal/xendit"
)

type xenditTransport func(*http.Request) (*http.Response, error)

func (f xenditTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func paymentFixture(t *testing.T) (*payments, string) {
	t.Helper()
	s, err := sqlite.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	cookie := strings.Repeat("a", 64)
	_, err = s.Exec("INSERT INTO accounts(id,phone) VALUES(1,'62811111111'),(2,'62822222222')")
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.Exec("INSERT INTO sessions(token_hash,account_id,expires_at) VALUES(?,1,?)", hash(cookie), time.Now().Add(time.Hour).Unix())
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.Exec(`INSERT INTO orders(id,account_id,method,address,subtotal,shipping_fee,total,total_kg,created_at,expires_at,request_key) VALUES(1,1,'batam','Batam Kota',1680000,50000,1730000,21,1,?,'test')`, time.Now().Add(time.Minute*15).Unix())
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.Exec("INSERT INTO order_lines VALUES(1,'bulat',21,80000)")
	if err != nil {
		t.Fatal(err)
	}
	return &payments{store: s, client: xendit.Client{Key: "test-only"}, token: "test-token", business: "test-merchant", origin: "https://shop.example"}, cookie
}
func TestXenditCheckoutAndCallback(t *testing.T) {
	p, cookie := paymentFixture(t)
	if _, err := p.store.Exec("UPDATE orders SET expires_at=? WHERE id=1", time.Now().Add(2*time.Minute).Unix()); err != nil {
		t.Fatal(err)
	}
	var calls int
	var receipt xendit.Session
	p.client.HTTP = &http.Client{Transport: xenditTransport(func(r *http.Request) (*http.Response, error) {
		calls++
		var req struct {
			Expiry    time.Time `json:"expires_at"`
			Reference string    `json:"reference_id"`
			Amount    int64     `json:"amount"`
			Return    string    `json:"success_return_url"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Fatal(err)
		}
		if req.Expiry.Before(time.Now().Add(10 * time.Minute)) {
			t.Fatal("provider expiry too short")
		}
		if r.URL.String() != "https://api.xendit.co/sessions" || req.Amount != 1730000 || req.Return != "https://shop.example/orders/1" {
			t.Fatalf("unexpected checkout request: %+v", req)
		}
		receipt = xendit.Session{ID: "ps-test", Reference: req.Reference, Amount: req.Amount, Type: "PAY", Status: "ACTIVE", URL: "https://dev.xen.to/test", BusinessID: p.business, Currency: "IDR"}
		b, _ := json.Marshal(receipt)
		return &http.Response{StatusCode: 201, Body: io.NopCloser(bytes.NewReader(b)), Header: make(http.Header)}, nil
	})}
	req := httptest.NewRequest("POST", "/orders/1/pay?amount=1", nil)
	req.SetPathValue("id", "1")
	req.AddCookie(&http.Cookie{Name: sessionCookie, Value: cookie})
	for i := 0; i < 2; i++ {
		w := httptest.NewRecorder()
		p.pay(w, req)
		if w.Code != 303 || w.Header().Get("Location") != "https://dev.xen.to/test" {
			t.Fatalf("checkout %d %s", w.Code, w.Body.String())
		}
	}
	if calls != 1 {
		t.Fatalf("created %d hosted sessions", calls)
	}
	receipt.PaymentID = "py-test"
	receipt.Status = "COMPLETED"
	fire := func(data xendit.Session, token string) int {
		event, _ := json.Marshal(map[string]any{"event": "payment_session.completed", "business_id": p.business, "data": data})
		r := httptest.NewRequest("POST", "/webhooks/xendit", bytes.NewReader(event))
		r.Header.Set("x-callback-token", token)
		w := httptest.NewRecorder()
		p.webhook(w, r)
		return w.Code
	}
	bad := receipt
	bad.Amount -= 50000
	if fire(receipt, "bad") != 401 || fire(bad, p.token) != 422 {
		t.Fatal("invalid confirmation accepted")
	}
	var status string
	if err := p.store.QueryRow("SELECT status FROM orders WHERE id=1").Scan(&status); err != nil || status != "pending" {
		t.Fatalf("before verified payment: %s, %v", status, err)
	}
	for i := 0; i < 2; i++ {
		if code := fire(receipt, p.token); code != 200 {
			t.Fatalf("confirmation: %d", code)
		}
	}
	if err := p.store.QueryRow("SELECT status FROM orders WHERE id=1").Scan(&status); err != nil || status != "paid" {
		t.Fatalf("after payment: %s, %v", status, err)
	}
}
func TestReleasedPaymentStock(t *testing.T) {
	for _, available := range []int{20, 21} {
		t.Run(fmt.Sprint(available), func(t *testing.T) {
			p, _ := paymentFixture(t)
			for _, query := range []string{"UPDATE orders SET status='expired'", "INSERT INTO xendit_attempts(order_id,reference,created_at,session_id) VALUES(1,'order-test',1,'ps-test')"} {
				if _, err := p.store.Exec(query); err != nil {
					t.Fatal(err)
				}
			}
			if _, err := p.store.Exec("UPDATE online_stock SET kg=? WHERE variant='bulat'", available); err != nil {
				t.Fatal(err)
			}
			s := xendit.Session{Reference: "order-test", PaymentID: "py-test", ID: "ps-test", Amount: 1730000}
			for i := 0; i < 2; i++ {
				if err := p.confirm(context.Background(), s); err != nil {
					t.Fatal(err)
				}
			}
			var status string
			var stock int
			if err := p.store.QueryRow("SELECT status,(SELECT kg FROM online_stock WHERE variant='bulat') FROM orders WHERE id=1").Scan(&status, &stock); err != nil {
				t.Fatal(err)
			}
			if available == 20 && (status != "late_paid" || stock != 20) || available == 21 && (status != "paid" || stock != 0) {
				t.Fatalf("status %s stock %d", status, stock)
			}
		})
	}
}
