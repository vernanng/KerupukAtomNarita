package httpserver

import (
	"context"
	"html/template"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"example.com/go-web-app/internal/sqlite"
	"example.com/go-web-app/web"
)

func TestLoginCodesAndSession(t *testing.T) {
	db, err := sqlite.Open(filepath.Join(t.TempDir(), "auth.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	views := template.Must(template.New("").Funcs(template.FuncMap{"pageNavigation": pageNavigation}).
		ParseFS(web.Files, "templates/login.html", "templates/layout.html"))
	mux := http.NewServeMux()
	var sentPhone, sentCode string
	registerAuth(mux, db, views, func(_ context.Context, p, c string) error { sentPhone, sentCode = p, c; return nil })
	handler := protectBrowserWrites(mux)
	post := func(path string, values url.Values, cookie *http.Cookie) *httptest.ResponseRecorder {
		req := httptest.NewRequest("POST", path, strings.NewReader(values.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		if cookie != nil {
			req.AddCookie(cookie)
		}
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return rec
	}
	next := "/checkout?bulat=2&lonjong=1"
	form := url.Values{"phone": {"0812-3456-7890"}, "next": {next}}
	res := post("/masuk", form, nil)
	if res.Code != 200 || sentPhone != "6281234567890" || len(sentCode) != 6 || !strings.Contains(res.Body.String(), "one-time-code") {
		t.Fatal(res.Code, sentPhone)
	}
	if !strings.Contains(res.Body.String(), `href="/pesan?bulat=2&amp;lonjong=1">Order</a>`) {
		t.Fatal("cart link lost on the code verification page")
	}
	browser := res.Result().Cookies()[0]
	if !browser.HttpOnly || !browser.Secure || browser.SameSite != http.SameSiteLaxMode {
		t.Fatal("challenge cookie protections")
	}
	if post("/masuk", form, nil).Code != 429 {
		t.Fatal("resend limit")
	}
	verify := url.Values{"code": {sentCode}, "next": {next}}
	if post("/masuk/verifikasi", verify, nil).Code != 400 {
		t.Fatal("missing browser binding")
	}
	if post("/masuk/verifikasi", url.Values{"code": {"xxxxxx"}}, browser).Code != 400 {
		t.Fatal("wrong code succeeded")
	}
	res = post("/masuk/verifikasi", verify, browser)
	if res.Code != 303 || res.Header().Get("Location") != next {
		t.Fatal(res.Code, res.Header())
	}
	if post("/masuk/verifikasi", verify, browser).Code != 400 {
		t.Fatal("reused code")
	}
	var session *http.Cookie
	for _, c := range res.Result().Cookies() {
		if c.Name == sessionCookie {
			session = c
		}
	}
	if session == nil {
		t.Fatal("missing session")
	}
	req := httptest.NewRequest("GET", "/masuk", nil)
	req.AddCookie(session)
	uid, role, ok := currentAccount(db, req)
	if !ok || uid <= 0 || role != "customer" {
		t.Fatal("bad account")
	}
	other := httptest.NewRequest("GET", "/masuk", nil)
	other.AddCookie(&http.Cookie{Name: sessionCookie, Value: strings.Repeat("0", 64)})
	if _, _, ok = currentAccount(db, other); ok {
		t.Fatal("forged session")
	}
	res = post("/keluar", url.Values{"next": {next}}, session)
	if res.Code != 303 || res.Header().Get("Location") != "/?bulat=2&lonjong=1" {
		t.Fatal("logout failed to return to the selected cart", res.Code, res.Header())
	}
	if _, _, ok = currentAccount(db, req); ok {
		t.Fatal("logged-out session")
	}
	if err = issueChallenge(context.Background(), db, "62811111111", "other", strings.Repeat("a", 64), "123456"); err != nil {
		t.Fatal(err)
	}
	c := &http.Cookie{Name: challengeCookie, Value: strings.Repeat("a", 64)}
	for i := 0; i < 5; i++ {
		if post("/masuk/verifikasi", url.Values{"code": {"000000"}}, c).Code != 400 {
			t.Fatal("wrong guesses")
		}
	}
	if post("/masuk/verifikasi", url.Values{"code": {"123456"}}, c).Code != 400 {
		t.Fatal("attempt limit")
	}
	if _, err = db.Exec("UPDATE login_challenges SET created_at=?,attempts=5", time.Now().Add(-codeLifetime-time.Second).Unix()); err != nil {
		t.Fatal(err)
	}
	if post("/masuk/verifikasi", url.Values{"code": {"123456"}}, c).Code != 400 {
		t.Fatal("expired code")
	}
}

func TestLoginRejectsCrossOriginAndOpenRedirects(t *testing.T) {
	for _, raw := range []string{"https://other.invalid", "//other.invalid", "/%2fother.invalid", "/%5cevil.invalid", ""} {
		if localNext(raw) != "/" {
			t.Fatalf("unsafe next %q", raw)
		}
	}
	h := protectBrowserWrites(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) }))
	for _, origin := range []string{"https://other.invalid", "null"} {
		r := httptest.NewRequest("POST", "https://narita.test/masuk", nil)
		r.Header.Set("Origin", origin)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != 403 {
			t.Fatal("cross-origin form accepted")
		}
	}
}
