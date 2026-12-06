package httpserver

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"example.com/go-web-app/internal/bon"
	"example.com/go-web-app/internal/xendit"
)

func TestBonInstallmentSession(t *testing.T) {
	p, cookie := paymentFixture(t)
	_, err := p.store.Exec("UPDATE accounts SET role='owner' WHERE id=2")
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	s := bon.Store{DB: p.store.DB}
	if err = s.SetLimit(ctx, 2, 1, 40); err != nil {
		t.Fatal(err)
	}
	id, err := s.Create(ctx, 2, 1, "counter", "new", []bon.Line{{Variant: "bulat", Kg: 30, UnitPrice: 80000}})
	if err != nil {
		t.Fatal(err)
	}
	if err = s.Approve(ctx, 2, id, nil); err != nil {
		t.Fatal(err)
	}
	if err = s.Handover(ctx, 2, id, 1000000, "cash"); err != nil {
		t.Fatal(err)
	}
	if err = s.RecordPayment(ctx, 2, id, 500000, "transfer", "transfer-1"); err != nil {
		t.Fatal(err)
	}
	var receipt xendit.Session
	var creates, checks int
	p.client.HTTP = &http.Client{Transport: xenditTransport(func(r *http.Request) (*http.Response, error) {
		if r.Method == "POST" {
			creates++
			var body struct {
				Reference string `json:"reference_id"`
				Amount    int64  `json:"amount"`
				Return    string `json:"success_return_url"`
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Fatal(err)
			}
			if !strings.HasPrefix(body.Reference, "bon-") || body.Amount != 500000 || body.Return != "https://shop.example/bon/1" {
				t.Fatal(body)
			}
			receipt = xendit.Session{ID: "ps-installment", Reference: body.Reference, Amount: body.Amount, Status: "ACTIVE", Type: "PAY", Currency: "IDR", URL: "https://dev.xen.to/test", BusinessID: p.business}
		} else {
			checks++
			if r.Method != "GET" || r.URL.Path != "/sessions/ps-installment" {
				t.Fatal(r.Method, r.URL)
			}
		}
		b, _ := json.Marshal(receipt)
		return &http.Response{StatusCode: 200, Body: io.NopCloser(bytes.NewReader(b))}, nil
	})}
	request := func(handler http.HandlerFunc, path, cookie string) *httptest.ResponseRecorder {
		req := httptest.NewRequest("POST", path, strings.NewReader("amount=500000"))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.SetPathValue("id", "1")
		req.AddCookie(&http.Cookie{Name: sessionCookie, Value: cookie})
		w := httptest.NewRecorder()
		handler(w, req)
		return w
	}
	for range 2 {
		if w := request(p.payBon, "/bon/1/bayar", cookie); w.Code != 303 || w.Header().Get("Location") != receipt.URL {
			t.Fatal(w.Code, w.Body.String())
		}
	}
	if creates != 1 {
		t.Fatal("duplicate session")
	}
	receipt.Status = "EXPIRED"
	ownerCookie := strings.Repeat("b", 64)
	if _, err := p.store.Exec("INSERT INTO sessions VALUES(?,2,?)", hash(ownerCookie), time.Now().Add(time.Hour).Unix()); err != nil {
		t.Fatal(err)
	}
	if w := request(p.checkBon, "/bon/1/periksa", ownerCookie); w.Code != http.StatusGone || checks != 0 {
		t.Fatalf("staff check: HTTP %d, provider calls %d", w.Code, checks)
	}
	if active, err := s.ActiveAttempt(ctx, id); err != nil || active.State != "open" || active.Amount != 500000 {
		t.Fatalf("staff check changed the attempt: %+v, %v", active, err)
	}
	if w := request(p.checkBon, "/bon/1/periksa", cookie); w.Code != 303 || checks != 1 {
		t.Fatal(w.Code, w.Body.String())
	}
	// A new session can now be created. Its verified callback applies exactly once.
	p.client.HTTP.Transport = xenditTransport(func(r *http.Request) (*http.Response, error) {
		var body struct {
			Reference string `json:"reference_id"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		receipt.Status = "ACTIVE"
		receipt.ID = "ps-replacement"
		receipt.Reference = body.Reference
		b, _ := json.Marshal(receipt)
		return &http.Response{StatusCode: 201, Body: io.NopCloser(bytes.NewReader(b))}, nil
	})
	if w := request(p.payBon, "/bon/1/bayar", cookie); w.Code != 303 {
		t.Fatal(w.Code, w.Body.String())
	}
	receipt.Status = "COMPLETED"
	receipt.PaymentID = "py-installment"
	fire := func(session xendit.Session, token string) int {
		body, _ := json.Marshal(map[string]any{"event": "payment_session.completed", "business_id": p.business, "data": session})
		req := httptest.NewRequest("POST", "/webhooks/xendit", bytes.NewReader(body))
		req.Header.Set("x-callback-token", token)
		w := httptest.NewRecorder()
		p.webhook(w, req)
		return w.Code
	}
	mismatch := receipt
	mismatch.Amount--
	if fire(receipt, "wrong") != 401 || fire(mismatch, p.token) != 422 || fire(receipt, p.token) != 200 || fire(receipt, p.token) != 200 {
		t.Fatal("callback result")
	}
	result, err := s.Pickup(ctx, id)
	if err != nil || result.Due != 400000 {
		t.Fatal(result, err)
	}
}
