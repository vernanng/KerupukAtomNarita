package checkout

import (
	"encoding/json"
	"html/template"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"

	"example.com/go-web-app/internal/sqlite"
	"example.com/go-web-app/web/preview"
)

type transport func(*http.Request) (*http.Response, error)

func (f transport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestHostedCheckout(t *testing.T) {
	db, err := sqlite.Open(filepath.Join(t.TempDir(), "narita.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	views := template.Must(template.ParseFS(preview.Files, "templates/*.html"))
	c := Config{key: "xnd_development_fixture", origin: "https://narita.example:8443", product: "Test product", price: 2500}
	var ref string
	creates, reads := 0, 0
	const sid = "ps-661f87c614802d6c402cd82d"
	const hosted = "https://dev.xen.to/example"
	wrongAmount := true
	c.client = &http.Client{Transport: transport(func(r *http.Request) (*http.Response, error) {
		key, pw, ok := r.BasicAuth()
		if !ok || key != c.key || pw != "" || r.URL.Host != "api.xendit.co" {
			t.Fatal("incorrect Xendit API authentication or host")
		}
		result := session{ID: sid, Ref: ref, Amount: c.price, Currency: "IDR", Type: "PAY", Link: hosted}
		switch {
		case r.Method == "POST" && r.URL.Path == "/sessions":
			creates++
			var payload map[string]any
			if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
				t.Fatal(err)
			}
			if payload["amount"] != float64(c.price) || payload["reference_id"] != ref || payload["mode"] != "PAYMENT_LINK" || payload["success_return_url"] != c.origin+"/checkout/"+ref || payload["currency"] != "IDR" {
				t.Fatal(payload)
			}
			result.Status = "ACTIVE"
		case r.Method == "GET" && r.URL.Path == "/sessions/"+sid:
			reads++
			result.Status = "COMPLETED"
			if wrongAmount {
				result.Amount++
			}
		default:
			t.Fatalf("unexpected %s %s", r.Method, r.URL.Path)
		}
		b, _ := json.Marshal(result)
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(string(b)))}, nil
	})}
	mux := http.NewServeMux()
	Register(mux, db.DB, views, c)
	run := func(req *http.Request) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, req)
		return w
	}
	w := run(httptest.NewRequest("GET", "/checkout", nil))
	cookie := w.Result().Cookies()[0]
	ref = cookie.Value
	if !strings.Contains(w.Body.String(), ref) || !cookie.Secure || !cookie.HttpOnly {
		t.Fatal("missing secured form token")
	}
	post := func(token string) *httptest.ResponseRecorder {
		req := httptest.NewRequest("POST", "/checkout", strings.NewReader(url.Values{"token": {token}, "amount": {"1"}, "status": {"COMPLETED"}}.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.AddCookie(cookie)
		return run(req)
	}
	if w := post("forged"); w.Code != 403 {
		t.Fatal("accepted forged form")
	}
	if w := post(ref); w.Code != 303 || w.Header().Get("Location") != hosted {
		t.Fatal(w)
	}
	if w := post(ref); w.Header().Get("Location") != "/checkout/"+ref || creates != 1 {
		t.Fatal("double submission created a second session")
	}
	receipt := func() string {
		return run(httptest.NewRequest("GET", "/checkout/"+ref+"?status=COMPLETED", nil)).Body.String()
	}
	if strings.Contains(receipt(), "Test payment successful.") {
		t.Fatal("accepted mismatched amount")
	}
	wrongAmount = false
	if !strings.Contains(receipt(), "Test payment successful.") || !strings.Contains(receipt(), "Test payment successful.") || reads != 2 {
		t.Fatal("failed to persist verified status")
	}
}

func TestDisabledCheckout(t *testing.T) {
	views := template.Must(template.ParseFS(preview.Files, "templates/*.html"))
	mux := http.NewServeMux()
	Register(mux, nil, views, Config{})
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest("GET", "/checkout", nil))
	if w.Code != 200 || strings.Contains(w.Body.String(), "<form") || !strings.Contains(w.Body.String(), "Xendit test payments are not available yet.") {
		t.Fatal(w)
	}
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest("POST", "/checkout", nil))
	if w.Code != 503 {
		t.Fatal(w)
	}
	t.Setenv("XENDIT_TEST_SECRET_KEY", "xnd_production_fixture")
	if _, err := FromEnv(); err == nil {
		t.Fatal("accepted production key")
	}
}

func TestRecoverInterruptedCheckoutAfterRestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "checkout.db")
	initial, err := sqlite.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	states := []string{"CREATING", "ACTIVE", "COMPLETED", "CANCELED", "EXPIRED", "UNCONFIRMED"}
	for _, state := range states {
		if _, err := initial.Exec("INSERT INTO checkout_orders(reference,product,amount,status) VALUES(?,'Test product',7000,?)", state, state); err != nil {
			initial.Close()
			t.Fatal(err)
		}
	}
	if err := initial.Close(); err != nil {
		t.Fatal(err)
	}

	restarted, err := sqlite.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer restarted.Close()
	for startup := 0; startup < 2; startup++ {
		if err := RecoverInterrupted(restarted.DB); err != nil {
			t.Fatal(err)
		}
		for _, state := range states {
			want := state
			if state == "CREATING" {
				want = "UNCONFIRMED"
			}
			var got string
			if err := restarted.QueryRow("SELECT status FROM checkout_orders WHERE reference=?", state).Scan(&got); err != nil {
				t.Fatal(err)
			}
			if got != want {
				t.Errorf("after startup %d, previously %s: got %s, want %s", startup+1, state, got, want)
			}
		}
	}
}
