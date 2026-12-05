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

func TestGuestHostedCheckout(t *testing.T) {
	db, err := sqlite.Open(filepath.Join(t.TempDir(), "narita.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	views := template.Must(template.ParseFS(preview.Files, "templates/*.html"))
	t.Setenv("XENDIT_TEST_SECRET_KEY", "xnd_development_fixture")
	t.Setenv("NARITA_CHECKOUT_ORIGIN", "https://narita.example:9443")
	t.Setenv("NARITA_PRODUCT_NAME", "")
	t.Setenv("NARITA_PRICE_IDR", "")
	c, err := FromEnv()
	if err != nil {
		t.Fatal(err)
	}
	var ref string
	creates, reads := 0, 0
	const sid = "ps-661f87c614802d6c402cd82d"
	const hosted = "https://dev.xen.to/example"
	wrongAmount := true
	rejectCreation := false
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
			if payload["amount"] != float64(80000) || payload["reference_id"] != ref || payload["mode"] != "PAYMENT_LINK" || payload["success_return_url"] != c.origin+"/checkout/"+ref || payload["currency"] != "IDR" {
				t.Fatal(payload)
			}
			if rejectCreation {
				return &http.Response{StatusCode: 502, Body: http.NoBody}, nil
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
	if w.Code != 200 {
		t.Fatalf("unexpected guest checkout status: %d", w.Code)
	}
	for _, want := range []string{
		"Kerupuk Atom Narita 1 kg · <strong>Rp80.000</strong>",
		"Pay as a guest</button>",
		"No Narita account is required.",
		`href="https://gta.tail2a29a7.ts.net/masuk"`,
	} {
		if !strings.Contains(w.Body.String(), want) {
			t.Errorf("guest checkout is missing %q", want)
		}
	}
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
	var previews, accounts, orders int
	counts := "SELECT (SELECT count(*) FROM checkout_orders), (SELECT count(*) FROM accounts), (SELECT count(*) FROM orders)"
	if err := db.QueryRow(counts).Scan(&previews, &accounts, &orders); err != nil || previews != 0 || accounts != 0 || orders != 0 || creates != 0 {
		t.Fatalf("opening checkout or submitting a forged form created records or called Xendit: %d %d %d %d (%v)", previews, accounts, orders, creates, err)
	}
	if w := post(ref); w.Code != 303 || w.Header().Get("Location") != hosted {
		t.Fatal(w)
	}
	var amount int64
	var savedSession, state string
	if err := db.QueryRow("SELECT amount, session_id, status FROM checkout_orders WHERE reference = ?", ref).Scan(&amount, &savedSession, &state); err != nil || amount != 80000 || savedSession != sid || state != "ACTIVE" {
		t.Fatalf("unexpected saved guest payment: %d %q %q (%v)", amount, savedSession, state, err)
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

	rejectCreation = true
	cookie = run(httptest.NewRequest("GET", "/checkout", nil)).Result().Cookies()[0]
	ref = cookie.Value
	for attempt := 0; attempt < 2; attempt++ {
		if w := post(ref); w.Code != 303 || w.Header().Get("Location") != "/checkout/"+ref {
			t.Fatal("expected the local status page after provider rejection")
		}
	}
	if got := receipt(); !strings.Contains(got, "This test session is unconfirmed.") || strings.Contains(got, "Test payment successful.") || creates != 2 || reads != 2 {
		t.Fatalf("provider failure wasn't safely retained: %d creates, %d reads, %s", creates, reads, got)
	}
	if err := db.QueryRow("SELECT amount, session_id, status FROM checkout_orders WHERE reference = ?", ref).Scan(&amount, &savedSession, &state); err != nil || amount != 80000 || savedSession != "" || state != "UNCONFIRMED" {
		t.Fatalf("unexpected saved failed payment: %d %q %q (%v)", amount, savedSession, state, err)
	}
	if err := db.QueryRow(counts).Scan(&previews, &accounts, &orders); err != nil || previews != 2 || accounts != 0 || orders != 0 {
		t.Fatalf("unexpected record counts: %d preview, %d account, %d shop order (%v)", previews, accounts, orders, err)
	}
}

func TestDisabledCheckout(t *testing.T) {
	views := template.Must(template.ParseFS(preview.Files, "templates/*.html"))
	mux := http.NewServeMux()
	Register(mux, nil, views, Config{})
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest("GET", "/checkout", nil))
	if w.Code != 200 || strings.Contains(w.Body.String(), "<form") || !strings.Contains(w.Body.String(), "disabled>Pay as a guest</button>") || !strings.Contains(w.Body.String(), "Xendit test payments are not available yet.") || len(w.Result().Cookies()) != 0 {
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
