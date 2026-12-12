package httpserver

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"example.com/go-web-app/internal/sqlite"
	"github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"
	"golang.org/x/oauth2"
)

const testOrigin = "http://localhost:19481"
const testNext = "/#produk"

type authBrowser struct {
	t       *testing.T
	handler http.Handler
	cookies map[string]*http.Cookie
}

func (b *authBrowser) request(method, path string, form url.Values) *httptest.ResponseRecorder {
	b.t.Helper()
	req := httptest.NewRequest(method, testOrigin+path, strings.NewReader(form.Encode()))
	for _, cookie := range b.cookies {
		req.AddCookie(cookie)
	}
	if method == http.MethodPost {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("Origin", testOrigin)
	}
	rec := httptest.NewRecorder()
	b.handler.ServeHTTP(rec, req)
	for _, cookie := range rec.Result().Cookies() {
		if cookie.MaxAge < 0 {
			delete(b.cookies, cookie.Name)
		} else {
			b.cookies[cookie.Name] = cookie
		}
	}
	return rec
}

func (b *authBrowser) loginPage(next string) *httptest.ResponseRecorder {
	return b.request(http.MethodGet, "/masuk?next="+url.QueryEscape(next), nil)
}

func (b *authBrowser) form(path string, form url.Values) *httptest.ResponseRecorder {
	b.t.Helper()
	form.Set("form_token", b.cookies[formCookie].Value)
	return b.request(http.MethodPost, path, form)
}

func (b *authBrowser) account(store *sqlite.Store) (int64, string) {
	b.t.Helper()
	cookie := b.cookies[sessionCookie]
	if cookie == nil {
		return 0, ""
	}
	req := httptest.NewRequest(http.MethodGet, testOrigin+"/masuk", nil)
	req.AddCookie(cookie)
	id, role, _ := currentAccount(store, req)
	return id, role
}

type testTransport func(*http.Request) (*http.Response, error)

func (fn testTransport) RoundTrip(r *http.Request) (*http.Response, error) { return fn(r) }

type mockGoogle struct {
	*googleProvider
	signing      jose.Signer
	claims       map[string]any
	challenge    string
	exchanges    int
	denyExchange bool
}

func newMockGoogle(t *testing.T, authURL string) *mockGoogle {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal("could not create mock signing key")
	}
	signer, err := jose.NewSigner(jose.SigningKey{Algorithm: jose.RS256, Key: key}, (&jose.SignerOptions{}).WithHeader("kid", "test"))
	if err != nil {
		t.Fatal("could not configure mock signer")
	}
	origin, err := canonicalGoogleOrigin(testOrigin)
	if err != nil {
		t.Fatal(err)
	}
	const issuer = "https://mock-google.invalid"
	provider := newGoogleProvider(origin, "fixture-client", "fixture-client-secret",
		oauth2.Endpoint{AuthURL: authURL, TokenURL: issuer + "/token", AuthStyle: oauth2.AuthStyleInParams}, issuer, issuer+"/keys")
	g := &mockGoogle{googleProvider: provider, signing: signer}
	g.client.Transport = testTransport(func(req *http.Request) (*http.Response, error) {
		response := func(status int, body string) (*http.Response, error) {
			return &http.Response{StatusCode: status, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(strings.NewReader(body))}, nil
		}
		switch req.URL.String() {
		case issuer + "/keys":
			data, err := json.Marshal(jose.JSONWebKeySet{Keys: []jose.JSONWebKey{{Key: &key.PublicKey, KeyID: "test", Algorithm: "RS256"}}})
			if err != nil {
				return nil, err
			}
			return response(http.StatusOK, string(data))
		case issuer + "/token":
			g.exchanges++
			if err := req.ParseForm(); err != nil {
				return nil, err
			}
			form := req.PostForm
			verifier := form.Get("code_verifier")
			if g.denyExchange || form.Get("code") != "fixture-code" || form.Get("client_id") != provider.config.ClientID ||
				form.Get("client_secret") != provider.config.ClientSecret || form.Get("redirect_uri") != provider.config.RedirectURL ||
				form.Get("grant_type") != "authorization_code" || len(verifier) < 43 || oauth2.S256ChallengeFromVerifier(verifier) != g.challenge {
				return response(http.StatusBadRequest, `{"error":"invalid_grant"}`)
			}
			idToken, err := jwt.Signed(g.signing).Claims(g.claims).Serialize()
			if err != nil {
				return nil, err
			}
			data, err := json.Marshal(map[string]string{"id_token": idToken, "access_token": "fixture-access", "token_type": "Bearer"})
			if err != nil {
				return nil, err
			}
			return response(http.StatusOK, string(data))
		default:
			return nil, fmt.Errorf("unexpected provider endpoint")
		}
	})
	return g
}

func (g *mockGoogle) approve(q url.Values, subject string) {
	g.challenge = q.Get("code_challenge")
	g.claims = map[string]any{
		"iss": "https://mock-google.invalid", "aud": "fixture-client", "sub": subject,
		"exp": time.Now().Add(time.Minute).Unix(), "iat": time.Now().Unix(), "nonce": q.Get("nonce"),
		"email": "same@example.test", "email_verified": true,
	}
}

func (g *mockGoogle) start(b *authBrowser, intent, next, subject string) url.Values {
	b.t.Helper()
	res := b.form("/masuk/google", url.Values{"intent": {intent}, "next": {next}})
	u, err := url.Parse(res.Header().Get("Location"))
	if res.Code != 303 || err != nil || u.Host == "" {
		b.t.Fatal("Google authorization did not start", res.Code)
	}
	q := u.Query()
	if q.Get("redirect_uri") != testOrigin+googleCallback || q.Get("code_challenge_method") != "S256" ||
		q.Get("code_challenge") == "" || q.Get("state") == "" || q.Get("nonce") == "" || q.Get("scope") != "openid email" {
		b.t.Fatal("incomplete Google authorization parameters")
	}
	c := b.cookies[googleFlowCookie]
	if c == nil || c.Path != "/masuk" || c.SameSite != http.SameSiteLaxMode || !c.HttpOnly {
		b.t.Fatal("flow cookie is missing its protections")
	}
	g.approve(q, subject)
	return q
}

func authFixture(t *testing.T, google *googleProvider) (*sqlite.Store, func() *authBrowser) {
	t.Helper()
	return authFixtureWithOwner(t, google, "")
}

func authFixtureWithOwner(t *testing.T, google *googleProvider, ownerEmail string) (*sqlite.Store, func() *authBrowser) {
	t.Helper()
	store, err := sqlite.Open(filepath.Join(t.TempDir(), "auth.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	h, err := newServer(store, google, ownerEmail)
	if err != nil {
		t.Fatal(err)
	}
	return store, func() *authBrowser { return &authBrowser{t: t, handler: h, cookies: map[string]*http.Cookie{}} }
}

func callbackPath(q url.Values) string {
	return googleCallback + "?" + url.Values{"state": {q.Get("state")}, "code": {"fixture-code"}, "next": {"//foreign.invalid"}}.Encode()
}

func completeNewGoogleCustomer(t *testing.T, b *authBrowser, q url.Values, next string) {
	t.Helper()
	finishGoogleCustomer(t, b, b.request(http.MethodGet, callbackPath(q), nil), next)
}

func finishGoogleCustomer(t *testing.T, b *authBrowser, callback *httptest.ResponseRecorder, next string) {
	t.Helper()
	const path = "/masuk/google/nama"
	expectRedirect(t, callback, path)
	accessCode(t, b.request(http.MethodGet, path, nil), 200, "Lengkapi pendaftaran Google")
	expectRedirect(t, b.form(path, url.Values{"customer_name": {"Nia Google"}, "registration_phone": {"08123456789"}}), next)
}

func expectRedirect(t *testing.T, rec *httptest.ResponseRecorder, want string) {
	t.Helper()
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != want {
		t.Fatalf("unexpected navigation HTTP %d to %q, want %q", rec.Code, rec.Header().Get("Location"), want)
	}
}

func expectNotice(t *testing.T, rec *httptest.ResponseRecorder, want string) {
	t.Helper()
	u, err := url.Parse(rec.Header().Get("Location"))
	if rec.Code != 303 || err != nil || u.Path != "/masuk" || u.Query().Get("notice") != want ||
		u.Query().Has("code") || u.Query().Has("state") || rec.Header().Get("Cache-Control") != "no-store" ||
		rec.Header().Get("Referrer-Policy") != "no-referrer" {
		t.Fatal("unexpected OAuth callback result", rec.Code, want)
	}
}

func legacySession(t *testing.T, store *sqlite.Store, b *authBrowser, id int64, role string) {
	t.Helper()
	session, err := token()
	if err != nil {
		t.Fatal("failed to generate fixture session")
	}
	phone := "628112220" + strconv.FormatInt(id, 10)
	_, err = store.Exec("INSERT INTO accounts(id,phone,role) VALUES(?,?,?)", id, phone, role)
	if err == nil {
		_, err = store.Exec("INSERT INTO sessions VALUES(?,?,?)", hash(session), id, time.Now().Add(time.Hour).Unix())
	}
	if err != nil {
		t.Fatal(err)
	}
	b.cookies[sessionCookie] = &http.Cookie{Name: sessionCookie, Value: session}
}

func TestLoginOffersGoogleOnItsCanonicalOrigin(t *testing.T) {
	origin, err := canonicalGoogleOrigin(testOrigin)
	if err != nil {
		t.Fatal(err)
	}
	_, browser := authFixture(t, &googleProvider{origin: origin})
	b := browser()
	for _, tc := range []struct{ query, want string }{
		{"next=%2F%3Flang%3Den%23produk", "next=%2F%23produk"},
		{"mode=register&next=%2Forders", "mode=register&amp;next=%2Forders"},
		{"mode=recover&next=%2Fbon", "mode=recover&amp;next=%2Fbon"},
		{"mode=link&next=https%3A%2F%2Fother.invalid&notice=canceled", "next=%2F"},
	} {
		req := httptest.NewRequest(http.MethodGet, "http://localhost:19482/masuk?"+tc.query, nil)
		rec := httptest.NewRecorder()
		b.handler.ServeHTTP(rec, req)
		body := rec.Body.String()
		if rec.Code != 200 || !strings.Contains(body, `hx-boost="false" href="`+testOrigin+`/masuk?`+tc.want+`"`) ||
			!strings.Contains(body, `action="/masuk/email"`) || strings.Contains(body, `action="/masuk/google"`) ||
			strings.Contains(body, "Google belum tersedia") {
			t.Errorf("incorrect alternate login page for %q", tc.query)
		}
	}
	req := httptest.NewRequest(http.MethodPost, "http://localhost:19482/masuk/google", nil)
	rec := httptest.NewRecorder()
	b.handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatal("alternate origin accepted an unbound OAuth start", rec.Code)
	}
}

func TestLoginKeepsEmailAvailableWithoutGoogle(t *testing.T) {
	for _, tc := range []struct{ name, enabled, id, secret string }{
		{"disabled", "false", "fixture-id", "fixture-secret"},
		{"missing client ID", "true", "", "fixture-secret"},
		{"missing secret", "true", "fixture-id", " "},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("NARITA_GOOGLE_LOGIN_ENABLED", tc.enabled)
			t.Setenv("NARITA_GOOGLE_CLIENT_ID", tc.id)
			t.Setenv("NARITA_GOOGLE_CLIENT_SECRET", tc.secret)
			t.Setenv("NARITA_PUBLIC_URL", testOrigin)
			store, browser := authFixture(t, nil)
			b := browser()
			h, err := New(store)
			if err != nil {
				t.Fatal(err)
			}
			b.handler = h
			res := b.loginPage(testNext)
			body := res.Body.String()
			if res.Code != 200 || !strings.Contains(body, "Google belum tersedia. Anda tetap bisa menggunakan email.") ||
				!strings.Contains(body, `action="/masuk/email"`) || strings.Contains(body, `action="/masuk/google"`) ||
				strings.Contains(body, "buka halaman masuk utama Narita") {
				t.Fatal("missing Google availability notice or email fallback")
			}
			expectRedirect(t, b.form("/masuk/email", registrationForm("fallback@example.test", samplePassword)), testNext)
			if id, _ := b.account(store); id == 0 {
				t.Fatal("email sign-up did not establish a session")
			}
		})
	}
}

func TestGoogleSignInCreatesAndResumesCustomer(t *testing.T) {
	g := newMockGoogle(t, "https://mock-google.invalid/auth")
	store, browser := authFixture(t, g.googleProvider)
	b := browser()
	if res := b.loginPage(testNext); res.Code != 200 || !strings.Contains(res.Body.String(), "Lanjutkan dengan Google") ||
		!strings.Contains(res.Body.String(), `action="/masuk/email"`) || strings.Contains(res.Body.String(), "Google belum tersedia") ||
		strings.Contains(res.Body.String(), "buka halaman masuk utama Narita") {
		t.Fatal("missing Google login")
	}
	if res := b.request(http.MethodGet, "/masuk?mode=register", nil); res.Code != http.StatusOK ||
		!strings.Contains(res.Body.String(), `name="intent" value="register">Lanjutkan dengan Google`) {
		t.Fatal("signup did not offer the same Google sign-in")
	}
	q := g.start(b, "signin", testNext, "first-subject")
	// Simulate a Google flow started before the language switch was retired.
	if _, err := store.Exec("UPDATE google_login_flows SET next_url=? WHERE state_hash=?", "/?lang=en#produk", hash(q.Get("state"))); err != nil {
		t.Fatal(err)
	}
	completeNewGoogleCustomer(t, b, q, testNext)
	id, role := b.account(store)
	if id <= 0 || role != "customer" {
		t.Fatal("new Google account lacks customer session")
	}
	var phone sql.NullString
	var regPhone string
	var hasPassword bool
	if err := store.QueryRow(`SELECT phone, EXISTS(SELECT 1 FROM email_credentials WHERE account_id=accounts.id),
		COALESCE((SELECT whatsapp FROM registration_contacts WHERE account_id=accounts.id),'')
		FROM accounts WHERE id=?`, id).Scan(&phone, &hasPassword, &regPhone); err != nil || phone.Valid || hasPassword || regPhone != "+628123456789" {
		t.Fatalf("Google sign-in phone=%v hasPassword=%v regPhone=%q err=%v", phone, hasPassword, regPhone, err)
	}
	expectNotice(t, b.request("GET", callbackPath(q), nil), "expired")
	if res := b.request("GET", "/?lang=en", nil); res.Code != 200 || !strings.Contains(res.Body.String(), "Pilih varian kerupuk") || !strings.Contains(res.Body.String(), ">Akun</a>") {
		t.Fatal("signed-in showcase unavailable")
	}
	another := browser()
	another.loginPage(testNext)
	q = g.start(another, "signin", testNext, "first-subject")
	g.claims["email"] = "updated@gmail.com"
	expectRedirect(t, another.request("GET", callbackPath(q), nil), testNext)
	if got, role := another.account(store); got != id || role != "customer" {
		t.Fatal("repeat sign-in did not keep the account")
	}
	var accounts int
	if err := store.QueryRow("SELECT COUNT(*) FROM accounts").Scan(&accounts); err != nil || accounts != 1 {
		t.Fatal("repeat sign-in created another account", accounts, err)
	}
}

func TestGoogleLegacyRegistrationFlowStillCompletes(t *testing.T) {
	g := newMockGoogle(t, "https://mock-google.invalid/auth")
	store, browser := authFixture(t, g.googleProvider)
	b := browser()
	b.loginPage(testNext)
	q := g.start(b, "register", testNext, "first-subject")
	completeNewGoogleCustomer(t, b, q, testNext)
	if id, role := b.account(store); id == 0 || role != "customer" {
		t.Fatal("legacy registration did not establish a customer session")
	}
}

func TestGoogleCallbackFailureAndRetry(t *testing.T) {
	g := newMockGoogle(t, "https://mock-google.invalid/auth")
	store, browser := authFixture(t, g.googleProvider)
	b := browser()
	b.loginPage(testNext)
	q := g.start(b, "signin", testNext, "first-subject")
	expectNotice(t, browser().request("GET", callbackPath(q), nil), "expired")
	expectNotice(t, b.request("GET", googleCallback+"?state="+strings.Repeat("a", 64), nil), "expired")
	if g.exchanges != 0 {
		t.Fatal("invalid callback contacted the provider")
	}
	cancel := googleCallback + "?" + url.Values{"state": {q.Get("state")}, "error": {"access_denied"}}.Encode()
	res := b.request("GET", cancel, nil)
	expectNotice(t, res, "canceled")
	u, _ := url.Parse(res.Header().Get("Location"))
	if u.Query().Get("next") != testNext {
		t.Fatal("cancel lost checkout")
	}
	expectNotice(t, b.request("GET", callbackPath(q), nil), "expired")
	for _, bad := range []string{"nonce", "aud", "iss", "exp", "azp", "signature", "exchange"} {
		t.Run(bad, func(t *testing.T) {
			q := g.start(b, "signin", testNext, "first-subject")
			switch bad {
			case "exp":
				g.claims[bad] = time.Now().Add(-time.Minute).Unix()
			case "exchange":
				g.denyExchange = true
				defer func() { g.denyExchange = false }()
			case "signature":
				original := g.signing
				key, err := rsa.GenerateKey(rand.Reader, 2048)
				if err != nil {
					t.Fatal("could not generate incorrect signing key")
				}
				g.signing, err = jose.NewSigner(jose.SigningKey{Algorithm: jose.RS256, Key: key}, nil)
				if err != nil {
					t.Fatal("could not configure incorrect signer")
				}
				defer func() { g.signing = original }()
			default:
				g.claims[bad] = "invalid"
			}
			expectNotice(t, b.request("GET", callbackPath(q), nil), "unavailable")
			expectNotice(t, b.request("GET", callbackPath(q), nil), "expired")
		})
	}
	q = g.start(b, "signin", testNext, "first-subject")
	if _, err := store.Exec("UPDATE google_login_flows SET expires_at=0"); err != nil {
		t.Fatal(err)
	}
	expectNotice(t, b.request("GET", callbackPath(q), nil), "expired")
	if id, _ := b.account(store); id != 0 {
		t.Fatal("failed callback created a session")
	}
	var accounts int
	if err := store.QueryRow("SELECT COUNT(*) FROM accounts").Scan(&accounts); err != nil || accounts != 0 {
		t.Fatal("failed callback created an account", accounts, err)
	}
	q = g.start(b, "signin", "/%2fevil.invalid", "first-subject")
	completeNewGoogleCustomer(t, b, q, "/")
}

func TestGoogleLinkAndOperatorRecovery(t *testing.T) {
	g := newMockGoogle(t, "https://mock-google.invalid/auth")
	store, browser := authFixture(t, g.googleProvider)
	owner, staff := browser(), browser()
	legacySession(t, store, owner, 30, "owner")
	legacySession(t, store, staff, 31, "staff")
	owner.loginPage(testNext)
	staff.loginPage(testNext)
	q := g.start(owner, "link", testNext, "owner-subject")
	staff.cookies[googleFlowCookie] = owner.cookies[googleFlowCookie]
	expectNotice(t, staff.request("GET", callbackPath(q), nil), "session")
	q = g.start(owner, "link", testNext, "owner-subject")
	expectNotice(t, owner.request("GET", callbackPath(q), nil), "linked")
	if id, role := owner.account(store); id != 30 || role != "owner" {
		t.Fatal("link changed the owner's legacy session")
	}
	q = g.start(staff, "link", testNext, "owner-subject")
	expectNotice(t, staff.request("GET", callbackPath(q), nil), "conflict")

	recovery := browser()
	recovery.loginPage(testNext)
	q = g.start(recovery, "recover", testNext, "staff-subject")
	expectRedirect(t, recovery.request("GET", callbackPath(q), nil), "/masuk?next="+url.QueryEscape(testNext))
	reference := recoveryReference(t, recovery)
	if _, role := recovery.account(store); role != "" {
		t.Fatal("recovery signed in before approval")
	}
	if strings.Contains(browser().loginPage(testNext).Body.String(), "recovery-reference") {
		t.Fatal("recovery reference was shown to a different browser")
	}
	q = g.start(recovery, "signin", testNext, "staff-subject")
	expectNotice(t, recovery.request("GET", callbackPath(q), nil), "recovery-conflict")
	if recovery.cookies[sessionCookie] != nil {
		t.Fatal("Google sign-in bypassed pending recovery")
	}
	if err := store.ApproveAccountRecovery(context.Background(), reference, 30, time.Now().Unix()); err == nil {
		t.Fatal("recovery replaced an existing Google identity")
	}
	if err := store.ApproveAccountRecovery(context.Background(), reference, 31, time.Now().Unix()); err != nil {
		t.Fatal(err)
	}
	if err := store.ApproveAccountRecovery(context.Background(), reference, 31, time.Now().Unix()); err == nil {
		t.Fatal("recovery approval was reused")
	}
	q = g.start(recovery, "signin", testNext, "staff-subject")
	expectRedirect(t, recovery.request("GET", callbackPath(q), nil), testNext)
	if id, role := recovery.account(store); id != 31 || role != "staff" {
		t.Fatal("recovery did not retain legacy staff ID and role")
	}
	if id, _ := staff.account(store); id != 31 {
		t.Fatal("recovery invalidated an existing session")
	}
}

var recoveryPattern = regexp.MustCompile(`id="recovery-reference">([0-9]+)</strong>`)

func recoveryReference(t *testing.T, b *authBrowser) int64 {
	t.Helper()
	match := recoveryPattern.FindStringSubmatch(b.loginPage(testNext).Body.String())
	if len(match) != 2 {
		t.Fatal("recovery reference missing")
	}
	id, _ := strconv.ParseInt(match[1], 10, 64)
	return id
}

func TestLoginRejectsCrossOriginAndOpenRedirects(t *testing.T) {
	for _, raw := range []string{"https://other.invalid", "//other.invalid", "/%2fother.invalid", "/%5cevil.invalid", "/foo/..//evil.invalid", "/%0a", ""} {
		if localNext(raw) != "/" {
			t.Fatal("unsafe redirect accepted")
		}
	}
	for raw, want := range map[string]string{
		"/?lang=en#produk": "/#produk",
		"/admin/bon?pelanggan=42&lang=en&lang=id#konten-utama": "/admin/bon?pelanggan=42#konten-utama",
	} {
		if got := localNext(raw); got != want {
			t.Errorf("localNext(%q) = %q, want %q", raw, got, want)
		}
	}
	for _, raw := range []string{"http://localhost:19481", "http://localhost:19482", "https://narita.example.test:8443"} {
		if _, err := canonicalGoogleOrigin(raw); err != nil {
			t.Fatal("valid canonical origin rejected")
		}
	}
	for _, raw := range []string{"http://narita.example.test", "https://user@narita.example.test", "https://narita.example.test/", "https://narita.example.test?", "https://narita.example.test/#"} {
		if _, err := canonicalGoogleOrigin(raw); err == nil {
			t.Fatal("invalid canonical origin accepted")
		}
	}
	h := protectBrowserWrites(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) }))
	for _, origin := range []string{"https://other.invalid", "null"} {
		r := httptest.NewRequest("POST", "https://narita.test/masuk/email", nil)
		r.Header.Set("Origin", origin)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != 403 {
			t.Fatal("cross-origin form accepted")
		}
	}
}

func TestGoogleFlowReplacement(t *testing.T) {
	g := newMockGoogle(t, "https://mock-google.invalid/auth")
	store, browser := authFixture(t, g.googleProvider)
	a, b := browser(), browser()
	a.loginPage(testNext)
	b.loginPage(testNext)
	old := g.start(a, "signin", testNext, "first")
	oldCookie := a.cookies[googleFlowCookie]
	other := g.start(b, "signin", testNext, "other")
	current := g.start(a, "signin", testNext, "first")
	currentCookie := a.cookies[googleFlowCookie]
	var count int
	if err := store.QueryRow("SELECT COUNT(*) FROM google_login_flows").Scan(&count); err != nil || count != 2 {
		t.Fatalf("pending flows=%d, want 2: %v", count, err)
	}
	a.cookies[googleFlowCookie] = oldCookie
	expectNotice(t, a.request("GET", callbackPath(old), nil), "expired")
	a.cookies[googleFlowCookie] = currentCookie
	expectNotice(t, b.request("GET", callbackPath(current), nil), "expired")
	if g.exchanges != 0 {
		t.Fatal("invalid callback reached Google")
	}
	expectRedirect(t, a.request("GET", callbackPath(current), nil), "/masuk/google/nama")
	// Replay with the original cookie too, so only the consumed database row can reject it.
	a.cookies[googleFlowCookie] = currentCookie
	expectNotice(t, a.request("GET", callbackPath(current), nil), "expired")
	if g.exchanges != 1 {
		t.Fatalf("Google exchanges after replay=%d, want 1", g.exchanges)
	}
	g.approve(other, "other")
	expectRedirect(t, b.request("GET", callbackPath(other), nil), "/masuk/google/nama")
	if g.exchanges != 2 {
		t.Fatalf("Google exchanges=%d, want one per browser", g.exchanges)
	}
}

func TestGoogleFlowReplacementInsertFailure(t *testing.T) {
	g := newMockGoogle(t, "https://mock-google.invalid/auth")
	store, browser := authFixture(t, g.googleProvider)
	b := browser()
	b.loginPage(testNext)
	original := g.start(b, "signin", testNext, "first")
	if _, err := store.Exec("CREATE TRIGGER reject_replacement BEFORE INSERT ON google_login_flows BEGIN SELECT RAISE(ABORT,'failed replacement'); END"); err != nil {
		t.Fatal(err)
	}
	res := b.form("/masuk/google", url.Values{"intent": {"signin"}, "next": {testNext}})
	if res.Code != http.StatusServiceUnavailable || res.Header().Get("Location") != "" || len(res.Header().Values("Set-Cookie")) != 0 {
		t.Fatalf("failed start: HTTP %d, redirect=%t, cookies=%d", res.Code, res.Header().Get("Location") != "", len(res.Header().Values("Set-Cookie")))
	}
	expectRedirect(t, b.request("GET", callbackPath(original), nil), "/masuk/google/nama")
	if g.exchanges != 1 {
		t.Fatalf("Google exchanges=%d, want 1", g.exchanges)
	}
}

// grantOwnerFixture binds an existing test account and session as the verified owner.
func grantOwnerFixture(t *testing.T, store *sqlite.Store, id int64, session string) {
	t.Helper()
	accessExec(t, store, "INSERT OR IGNORE INTO owner_access(id,email,subject,account_id) VALUES(1,?,?,?)", fixtureOwner, "fixture-owner", id)
	accessExec(t, store, "INSERT INTO managed_access_sessions VALUES(?,unixepoch())", hash(session))
}
