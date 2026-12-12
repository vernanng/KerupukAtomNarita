package httpserver

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"example.com/go-web-app/internal/sqlite"
	"golang.org/x/oauth2"
)

type mockFacebook struct {
	*facebookProvider
	server       *httptest.Server
	userID       string
	name         string
	email        string
	appID        string
	isValid      bool
	expiresAt    int64
	meID         string
	requireProof bool
	denyExchange bool
	exchanges    int
}

func newMockFacebook(t *testing.T, originRaw string) *mockFacebook {
	t.Helper()
	origin, err := canonicalGoogleOrigin(originRaw)
	if err != nil {
		t.Fatal(err)
	}
	m := &mockFacebook{
		userID:       "fb-user-101",
		name:         "Sari Facebook",
		email:        "sari@facebook.example",
		appID:        "fb-fixture-app",
		isValid:      true,
		expiresAt:    time.Now().Add(time.Hour).Unix(),
		meID:         "fb-user-101",
		requireProof: true,
	}
	const tokenVal = "fb-access-token"
	const secret = "fb-fixture-secret"

	m.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/oauth/access_token":
			m.exchanges++
			if err := r.ParseForm(); err != nil {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			if m.denyExchange || r.Form.Get("code") != "fb-fixture-code" ||
				r.Form.Get("client_id") != "fb-fixture-app" ||
				r.Form.Get("client_secret") != secret ||
				r.Form.Get("redirect_uri") != m.config.RedirectURL {
				w.WriteHeader(http.StatusBadRequest)
				_, _ = w.Write([]byte(`{"error":{"message":"invalid code"}}`))
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"access_token": tokenVal,
				"token_type":   "bearer",
				"expires_in":   3600,
			})
		case "/debug_token":
			if r.Header.Get("Authorization") != "Bearer fb-fixture-app|"+secret ||
				r.URL.Query().Get("input_token") != tokenVal {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"data": map[string]any{
					"app_id":     m.appID,
					"is_valid":   m.isValid,
					"user_id":    m.userID,
					"expires_at": m.expiresAt,
				},
			})
		case "/me":
			if r.Header.Get("Authorization") != "Bearer "+tokenVal {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			if m.requireProof {
				mac := hmac.New(sha256.New, []byte(secret))
				mac.Write([]byte(tokenVal))
				want := hex.EncodeToString(mac.Sum(nil))
				if !hmac.Equal([]byte(r.URL.Query().Get("appsecret_proof")), []byte(want)) {
					w.WriteHeader(http.StatusBadRequest)
					return
				}
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"id":    m.meID,
				"name":  m.name,
				"email": m.email,
			})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(m.server.Close)

	endpoint := oauth2.Endpoint{
		AuthURL:   m.server.URL + "/dialog/oauth",
		TokenURL:  m.server.URL + "/oauth/access_token",
		AuthStyle: oauth2.AuthStyleInParams,
	}
	m.facebookProvider = newFacebookProvider(origin, "fb-fixture-app", secret, endpoint, m.server.URL)
	return m
}

func (m *mockFacebook) start(b *authBrowser, intent, next string) url.Values {
	b.t.Helper()
	res := b.form("/masuk/facebook", url.Values{"intent": {intent}, "next": {next}})
	u, err := url.Parse(res.Header().Get("Location"))
	if res.Code != http.StatusSeeOther || err != nil || u.Host == "" {
		b.t.Fatalf("Facebook authorization did not start: %d %q", res.Code, res.Header().Get("Location"))
	}
	q := u.Query()
	if q.Get("redirect_uri") != m.config.RedirectURL || q.Get("state") == "" ||
		!strings.Contains(q.Get("scope"), "public_profile") || !strings.Contains(q.Get("scope"), "email") {
		b.t.Fatalf("incomplete Facebook authorization parameters: %v", q)
	}
	c := b.cookies[facebookFlowCookie]
	if c == nil || c.Path != "/masuk" || c.SameSite != http.SameSiteLaxMode || !c.HttpOnly {
		b.t.Fatal("Facebook flow cookie is missing its protections")
	}
	return q
}

func fbCallbackPath(q url.Values) string {
	return facebookCallback + "?" + url.Values{"state": {q.Get("state")}, "code": {"fb-fixture-code"}}.Encode()
}

func authFixtureWithFacebook(t *testing.T, google *googleProvider, fb *facebookProvider, ownerEmail string) (*sqlite.Store, func() *authBrowser) {
	t.Helper()
	store, err := sqlite.Open(filepath.Join(t.TempDir(), "auth.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	h, err := newServerWithAuth(store, google, fb, ownerEmail)
	if err != nil {
		t.Fatal(err)
	}
	return store, func() *authBrowser { return &authBrowser{t: t, handler: h, cookies: map[string]*http.Cookie{}} }
}

func TestConfiguredFacebookValidationAndFallback(t *testing.T) {
	t.Setenv("NARITA_FACEBOOK_LOGIN_ENABLED", "maybe")
	if _, err := configuredFacebook(); err == nil {
		t.Fatal("expected error for invalid NARITA_FACEBOOK_LOGIN_ENABLED")
	}
	for _, tc := range []struct{ name, enabled, id, secret string }{
		{"disabled", "false", "fb-id", "fb-secret"},
		{"missing id", "true", "", "fb-secret"},
		{"missing secret", "true", "fb-id", " "},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("NARITA_FACEBOOK_LOGIN_ENABLED", tc.enabled)
			t.Setenv("NARITA_FACEBOOK_APP_ID", tc.id)
			t.Setenv("NARITA_FACEBOOK_APP_SECRET", tc.secret)
			t.Setenv("NARITA_PUBLIC_URL", testOrigin)
			store, browser := authFixture(t, nil)
			h, err := New(store)
			if err != nil {
				t.Fatal(err)
			}
			b := browser()
			b.handler = h
			res := b.loginPage(testNext)
			body := res.Body.String()
			if res.Code != http.StatusOK || !strings.Contains(body, `action="/masuk/email"`) ||
				strings.Contains(body, `action="/masuk/facebook"`) ||
				strings.Contains(body, "buka halaman masuk utama Narita") {
				t.Fatal("unexpected Facebook fallback rendering when disabled")
			}
			expectNotice(t, b.form("/masuk/facebook", url.Values{"intent": {"signin"}, "next": {testNext}}), "facebook-unavailable")
			expectRedirect(t, b.form("/masuk/email", registrationForm("fb-fallback@example.test", samplePassword)), testNext)
		})
	}
}

func TestLoginOffersFacebookOnItsCanonicalOrigin(t *testing.T) {
	fb := newMockFacebook(t, testOrigin)
	_, browser := authFixtureWithFacebook(t, nil, fb.facebookProvider, "")
	b := browser()
	req := httptest.NewRequest(http.MethodGet, "http://localhost:19482/masuk?next=%2Forders&mode=register", nil)
	rec := httptest.NewRecorder()
	b.handler.ServeHTTP(rec, req)
	body := rec.Body.String()
	if rec.Code != http.StatusOK ||
		!strings.Contains(body, `Untuk menggunakan Facebook, <a hx-boost="false" href="`+testOrigin+`/masuk?mode=register&amp;next=%2Forders">buka halaman masuk utama Narita</a>`) ||
		strings.Contains(body, `action="/masuk/facebook"`) {
		t.Fatal("alternate origin did not link to canonical Facebook login")
	}
	postReq := httptest.NewRequest(http.MethodPost, "http://localhost:19482/masuk/facebook", nil)
	postRec := httptest.NewRecorder()
	b.handler.ServeHTTP(postRec, postReq)
	if postRec.Code != http.StatusForbidden {
		t.Fatalf("alternate origin accepted unbound Facebook POST: %d", postRec.Code)
	}
}

func TestFacebookSignInCreatesAndResumesCustomer(t *testing.T) {
	fb := newMockFacebook(t, testOrigin)
	store, browser := authFixtureWithFacebook(t, nil, fb.facebookProvider, "")
	b := browser()
	res := b.loginPage(testNext)
	accessCode(t, res, http.StatusOK, "Lanjutkan dengan Facebook")
	accessCode(t, res, http.StatusOK, `action="/masuk/facebook"`)

	q := fb.start(b, "signin", testNext)
	cb := b.request(http.MethodGet, fbCallbackPath(q), nil)
	expectRedirect(t, cb, "/masuk/facebook/nama")
	namePage := b.request(http.MethodGet, "/masuk/facebook/nama", nil)
	accessCode(t, namePage, http.StatusOK, "Lengkapi pendaftaran Facebook")
	accessCode(t, namePage, http.StatusOK, `value="Sari Facebook"`)
	accessCode(t, namePage, http.StatusOK, `name="registration_phone"`)
	badName := b.form("/masuk/facebook/nama", url.Values{"customer_name": {"   "}, "registration_phone": {"08123456789"}})
	accessCode(t, badName, http.StatusBadRequest, "customer-name-error")
	badPhone := b.form("/masuk/facebook/nama", url.Values{"customer_name": {"Toko Sari"}, "registration_phone": {"021555"}})
	accessCode(t, badPhone, http.StatusBadRequest, "registration-phone-error")
	accessCode(t, badPhone, http.StatusBadRequest, `value="Toko Sari"`)
	accessCode(t, badPhone, http.StatusBadRequest, `value="021555"`)
	expectRedirect(t, b.form("/masuk/facebook/nama", url.Values{"customer_name": {"Toko Sari"}, "registration_phone": {"0812-3456-789"}}), testNext)

	id, role := b.account(store)
	if id == 0 || role != "customer" {
		t.Fatalf("expected customer session, got id=%d role=%q", id, role)
	}
	var legacyPhone, regPhone string
	if err := store.QueryRow(`SELECT COALESCE(phone,''), COALESCE((SELECT whatsapp FROM registration_contacts WHERE account_id=accounts.id),'')
		FROM accounts WHERE id=?`, id).Scan(&legacyPhone, &regPhone); err != nil || legacyPhone != "" || regPhone != "+628123456789" {
		t.Fatalf("unexpected Facebook registration contacts legacy=%q reg=%q err=%v", legacyPhone, regPhone, err)
	}
	dash := b.loginPage(testNext)
	accessCode(t, dash, http.StatusOK, "Facebook terhubung")
	accessCode(t, dash, http.StatusOK, `<dt>Nama pelanggan</dt><dd>Toko Sari</dd>`)
	accessCode(t, dash, http.StatusOK, `<dt>Nomor HP / WhatsApp</dt><dd>&#43;628123456789</dd>`)
	if strings.Contains(dash.Body.String(), "Hubungkan akun Facebook") {
		t.Fatal("linked account still offers link Facebook button")
	}

	// Second browser signs in with the same Facebook subject directly to next.
	b2 := browser()
	b2.loginPage("/orders")
	q2 := fb.start(b2, "signin", "/orders")
	expectRedirect(t, b2.request(http.MethodGet, fbCallbackPath(q2), nil), "/orders")
	id2, role2 := b2.account(store)
	if id2 != id || role2 != "customer" {
		t.Fatalf("repeat Facebook sign-in got id=%d role=%q, want id=%d", id2, role2, id)
	}

	// Facebook user without email permission granted still succeeds cleanly.
	fb.userID, fb.meID, fb.email, fb.name = "fb-no-email", "fb-no-email", "", ""
	b3 := browser()
	b3.loginPage(testNext)
	q3 := fb.start(b3, "register", testNext)
	expectRedirect(t, b3.request(http.MethodGet, fbCallbackPath(q3), nil), "/masuk/facebook/nama")
	expectRedirect(t, b3.form("/masuk/facebook/nama", url.Values{"customer_name": {"Pembeli Tanpa Email"}, "registration_phone": {"6281999888777"}}), testNext)
	id3, role3 := b3.account(store)
	if id3 == 0 || id3 == id || role3 != "customer" {
		t.Fatalf("unexpected account for no-email Facebook user: id=%d role=%q", id3, role3)
	}
}

func TestFacebookEmailCollisionAndLinking(t *testing.T) {
	fb := newMockFacebook(t, testOrigin)
	store, browser := authFixtureWithFacebook(t, nil, fb.facebookProvider, "")
	b := browser()
	b.loginPage(testNext)
	expectRedirect(t, b.form("/masuk/email", registrationForm("sari@facebook.example", samplePassword)), testNext)
	emailID, _ := b.account(store)

	// New Facebook user with same email as an existing password account must not auto-merge.
	other := browser()
	other.loginPage(testNext)
	q := fb.start(other, "signin", testNext)
	expectNotice(t, other.request(http.MethodGet, fbCallbackPath(q), nil), "facebook-email-linked")
	if id, _ := other.account(store); id != 0 {
		t.Fatal("email collision created an unexpected session")
	}

	// Customer signs in with email and explicitly links Facebook from Akun.
	dash := b.loginPage(testNext)
	accessCode(t, dash, http.StatusOK, "Hubungkan akun Facebook")
	qLink := fb.start(b, "link", testNext)
	expectNotice(t, b.request(http.MethodGet, fbCallbackPath(qLink), nil), "linked")
	accessCode(t, b.loginPage(testNext), http.StatusOK, "Facebook terhubung")

	// Linking the same Facebook subject to a second account reports conflict.
	second := browser()
	second.loginPage(testNext)
	expectRedirect(t, second.form("/masuk/email", registrationForm("second@facebook.example", samplePassword)), testNext)
	secondID, _ := second.account(store)
	if secondID == emailID {
		t.Fatal("expected distinct second account")
	}
	qConflict := fb.start(second, "link", testNext)
	expectNotice(t, second.request(http.MethodGet, fbCallbackPath(qConflict), nil), "conflict")
}

func TestFacebookCannotClaimOrLinkManagedAccess(t *testing.T) {
	g := newMockGoogle(t, "https://mock-google.invalid/auth")
	fb := newMockFacebook(t, testOrigin)
	store, browser := authFixtureWithFacebook(t, g.googleProvider, fb.facebookProvider, fixtureOwner)
	accessExec(t, store, "INSERT INTO staff_access(email) VALUES(?)", fixtureStaff)

	// Facebook sign-in with owner or staff email creates a customer account, never managed access.
	for _, email := range []string{fixtureOwner, fixtureStaff} {
		fb.email = email
		fb.userID = "fb-" + email
		fb.meID = fb.userID
		c := browser()
		c.loginPage(testNext)
		q := fb.start(c, "signin", testNext)
		expectRedirect(t, c.request(http.MethodGet, fbCallbackPath(q), nil), "/masuk/facebook/nama")
		expectRedirect(t, c.form("/masuk/facebook/nama", url.Values{"customer_name": {"Pelanggan"}, "registration_phone": {"08123456789"}}), testNext)
		if _, role := c.account(store); role != "customer" {
			t.Fatalf("Facebook sign-in with %s got role %q, want customer", email, role)
		}
		accessCode(t, c.request(http.MethodGet, "/admin/akses", nil), http.StatusForbidden, "Verified owner access is required.")
	}

	// Verified owner session cannot link Facebook.
	owner := browser()
	expectRedirect(t, accessGoogle(owner, g, "signin", "owner-sub", fixtureOwner, "", true), "/admin")
	ownerDash := owner.request(http.MethodGet, "/admin", nil)
	if strings.Contains(ownerDash.Body.String(), "Hubungkan akun Facebook") {
		t.Fatal("owner console showed customer Facebook link action")
	}
	owner.loginPage("/masuk")
	qOwner := fb.start(owner, "link", "/masuk")
	fb.userID, fb.meID = "fb-owner-link", "fb-owner-link"
	expectNotice(t, owner.request(http.MethodGet, fbCallbackPath(qOwner), nil), "session")

	// Managed staff session cannot link Facebook.
	staffReg := browser()
	finishGoogleCustomer(t, staffReg, accessGoogle(staffReg, g, "register", "staff-sub", fixtureStaff, "", true), "/masuk")
	staff := browser()
	expectRedirect(t, accessGoogle(staff, g, "signin", "staff-sub", fixtureStaff, "workspace.example", true), "/masuk")
	wantRole(t, staff, store, "staff")
	staffDash := staff.loginPage("/masuk")
	if strings.Contains(staffDash.Body.String(), "Hubungkan akun Facebook") {
		t.Fatal("managed staff account showed Facebook link action")
	}
	qStaff := fb.start(staff, "link", "/masuk")
	fb.userID, fb.meID = "fb-staff-link", "fb-staff-link"
	expectNotice(t, staff.request(http.MethodGet, fbCallbackPath(qStaff), nil), "session")

	// Legacy un-migrated staff account (managed=0) cannot link or recover via Facebook.
	legacyStaff := browser()
	legacySession(t, store, legacyStaff, 88, "staff")
	legacyDash := legacyStaff.loginPage("/masuk")
	if strings.Contains(legacyDash.Body.String(), "Hubungkan akun Facebook") {
		t.Fatal("legacy staff account showed Facebook link action")
	}
	qLegacy := fb.start(legacyStaff, "link", "/masuk")
	fb.userID, fb.meID = "fb-legacy-staff-link", "fb-legacy-staff-link"
	expectNotice(t, legacyStaff.request(http.MethodGet, fbCallbackPath(qLegacy), nil), "session")

	claimLegacyStaff := browser()
	claimLegacyStaff.loginPage("/")
	qRecStaff := fb.start(claimLegacyStaff, "recover", "/")
	expectNotice(t, claimLegacyStaff.request(http.MethodGet, fbCallbackPath(qRecStaff), nil), "")
	var staffReqID int64
	if err := store.QueryRow("SELECT id FROM account_recovery_requests WHERE method='facebook' AND identifier='fb-legacy-staff-link'").Scan(&staffReqID); err != nil {
		t.Fatal(err)
	}
	if err := store.ApproveAccountRecovery(t.Context(), staffReqID, 88, time.Now().Unix()); err == nil {
		t.Fatal("expected ApproveAccountRecovery to reject legacy staff account")
	}
}

func TestFacebookAccountRecoveryAndFailures(t *testing.T) {
	fb := newMockFacebook(t, testOrigin)
	store, browser := authFixtureWithFacebook(t, nil, fb.facebookProvider, "")
	accessExec(t, store, "INSERT INTO accounts(id,phone,role,customer_name) VALUES(77,'62811111077','customer','Pelanggan Lama')")

	// Request recovery with Facebook from /masuk?mode=recover.
	claimant := browser()
	recoverPage := claimant.request(http.MethodGet, "/masuk?mode=recover", nil)
	accessCode(t, recoverPage, http.StatusOK, "Pulihkan dengan Facebook")
	qRec := fb.start(claimant, "recover", "/")
	expectNotice(t, claimant.request(http.MethodGet, fbCallbackPath(qRec), nil), "")
	var reqID int64
	if err := store.QueryRow("SELECT id FROM account_recovery_requests WHERE method='facebook' AND identifier=?", fb.userID).Scan(&reqID); err != nil {
		t.Fatalf("expected facebook recovery request: %v", err)
	}
	accessCode(t, claimant.loginPage("/"), http.StatusOK, `id="recovery-reference"`)

	// Direct Facebook sign-in while recovery is pending must be denied with recovery-conflict.
	blocked := browser()
	blocked.loginPage(testNext)
	qBlocked := fb.start(blocked, "signin", testNext)
	expectNotice(t, blocked.request(http.MethodGet, fbCallbackPath(qBlocked), nil), "recovery-conflict")

	if err := store.ApproveAccountRecovery(t.Context(), reqID, 77, time.Now().Unix()); err != nil {
		t.Fatalf("ApproveAccountRecovery failed: %v", err)
	}

	// Approved claimant signs into legacy account #77.
	qSign := fb.start(claimant, "signin", "/orders")
	expectRedirect(t, claimant.request(http.MethodGet, fbCallbackPath(qSign), nil), "/orders")
	if id, _ := claimant.account(store); id != 77 {
		t.Fatalf("recovered Facebook sign-in got account %d, want 77", id)
	}

	// Already-linked Facebook subject requesting recovery must fail with recovery-conflict.
	dupRec := browser()
	dupRec.loginPage("/")
	qDupRec := fb.start(dupRec, "recover", "/")
	expectNotice(t, dupRec.request(http.MethodGet, fbCallbackPath(qDupRec), nil), "recovery-conflict")

	// Failure paths: access_denied, tampered/missing cookie, invalid debug_token app_id/expiry, subject mismatch, exchange error, appsecret_proof mismatch.
	b := browser()
	b.loginPage(testNext)
	qCancel := fb.start(b, "signin", testNext)
	expectNotice(t, b.request(http.MethodGet, facebookCallback+"?state="+url.QueryEscape(qCancel.Get("state"))+"&error=access_denied", nil), "facebook-canceled")

	qTamper := fb.start(b, "signin", testNext)
	delete(b.cookies, facebookFlowCookie)
	expectNotice(t, b.request(http.MethodGet, fbCallbackPath(qTamper), nil), "expired")

	b2 := browser()
	b2.loginPage(testNext)
	qBadApp := fb.start(b2, "signin", testNext)
	fb.appID = "wrong-app-id"
	expectNotice(t, b2.request(http.MethodGet, fbCallbackPath(qBadApp), nil), "unavailable")
	fb.appID = "fb-fixture-app"

	b3 := browser()
	b3.loginPage(testNext)
	qMismatch := fb.start(b3, "signin", testNext)
	fb.meID = "different-user"
	expectNotice(t, b3.request(http.MethodGet, fbCallbackPath(qMismatch), nil), "unavailable")
	fb.meID = fb.userID

	b4 := browser()
	b4.loginPage(testNext)
	qInvalid := fb.start(b4, "signin", testNext)
	fb.isValid = false
	expectNotice(t, b4.request(http.MethodGet, fbCallbackPath(qInvalid), nil), "unavailable")
	fb.isValid = true

	b5 := browser()
	b5.loginPage(testNext)
	qExpiredTok := fb.start(b5, "signin", testNext)
	fb.expiresAt = time.Now().Add(-time.Minute).Unix()
	expectNotice(t, b5.request(http.MethodGet, fbCallbackPath(qExpiredTok), nil), "unavailable")
	fb.expiresAt = time.Now().Add(time.Hour).Unix()

	b6 := browser()
	b6.loginPage(testNext)
	qDenyExch := fb.start(b6, "signin", testNext)
	fb.denyExchange = true
	expectNotice(t, b6.request(http.MethodGet, fbCallbackPath(qDenyExch), nil), "unavailable")
	fb.denyExchange = false

	// Verify appsecret_proof mismatch against a provider configured with a mismatched secret.
	wrongSecret := newFacebookProvider(fb.origin, "fb-fixture-app", "wrong-secret", fb.config.Endpoint, fb.graphBase)
	if _, err := wrongSecret.identity(t.Context(), "fb-fixture-code"); err == nil {
		t.Fatal("expected identity failure when appsecret_proof/app secret mismatches")
	}
}

func TestFacebookCheckoutCartPreservationLogoutAndFlowRetention(t *testing.T) {
	fb := newMockFacebook(t, testOrigin)
	store, browser := authFixtureWithFacebook(t, nil, fb.facebookProvider, "")
	const cart = "/pesan/checkout?bulat=2&panjang=1"

	// Cart preserved on cancel, missing flow cookie, and registration completion.
	b := browser()
	b.loginPage(cart)
	qCancel := fb.start(b, "signin", cart)
	if c := b.cookies[facebookCartCookie]; c == nil || c.Value != cart {
		t.Fatalf("missing facebook cart cookie: %v", c)
	}
	resCancel := b.request(http.MethodGet, facebookCallback+"?state="+url.QueryEscape(qCancel.Get("state"))+"&error=access_denied", nil)
	expectNotice(t, resCancel, "facebook-canceled")
	if loc, _ := url.Parse(resCancel.Header().Get("Location")); loc.Query().Get("next") != cart {
		t.Fatalf("cancel lost cart: %q", resCancel.Header().Get("Location"))
	}

	qExpired := fb.start(b, "signin", cart)
	delete(b.cookies, facebookFlowCookie)
	resExpired := b.request(http.MethodGet, fbCallbackPath(qExpired), nil)
	expectNotice(t, resExpired, "expired")
	if loc, _ := url.Parse(resExpired.Header().Get("Location")); loc.Query().Get("next") != cart {
		t.Fatalf("expired flow lost cart: %q", resExpired.Header().Get("Location"))
	}

	bReg := browser()
	bReg.loginPage(cart)
	qReg := fb.start(bReg, "register", cart)
	expectRedirect(t, bReg.request(http.MethodGet, fbCallbackPath(qReg), nil), "/masuk/facebook/nama")
	expectRedirect(t, bReg.form("/masuk/facebook/nama", url.Values{"customer_name": {"Pembeli Keranjang"}, "registration_phone": {"+628123456789"}}), cart)

	// Logout clears Facebook cookies.
	bReg.cookies[facebookFlowCookie] = &http.Cookie{Name: facebookFlowCookie, Value: strings.Repeat("a", 64)}
	bReg.cookies[facebookCartCookie] = &http.Cookie{Name: facebookCartCookie, Value: cart}
	bReg.cookies[facebookRegistrationCookie] = &http.Cookie{Name: facebookRegistrationCookie, Value: strings.Repeat("b", 64)}
	expectRedirect(t, bReg.request(http.MethodPost, "/keluar", nil), "/")
	for _, name := range []string{facebookFlowCookie, facebookCartCookie, facebookRegistrationCookie} {
		if bReg.cookies[name] != nil {
			t.Fatalf("logout did not clear %s", name)
		}
	}

	// ReplaceFacebookLoginFlow retains original flow if replacement insert fails.
	bRetain := browser()
	bRetain.loginPage(testNext)
	original := fb.start(bRetain, "signin", testNext)
	fb.userID, fb.meID = "fb-retain-user", "fb-retain-user"
	if _, err := store.Exec("CREATE TRIGGER reject_fb_replacement BEFORE INSERT ON facebook_login_flows BEGIN SELECT RAISE(ABORT,'failed replacement'); END"); err != nil {
		t.Fatal(err)
	}
	resFail := bRetain.form("/masuk/facebook", url.Values{"intent": {"signin"}, "next": {testNext}})
	if resFail.Code != http.StatusServiceUnavailable || resFail.Header().Get("Location") != "" || len(resFail.Header().Values("Set-Cookie")) != 0 {
		t.Fatalf("failed start: HTTP %d", resFail.Code)
	}
	expectRedirect(t, bRetain.request(http.MethodGet, fbCallbackPath(original), nil), "/masuk/facebook/nama")
}

func TestPreviewFacebookRoundTrip(t *testing.T) {
	const origin = "https://127.0.0.1:18950"
	fb := newMockFacebook(t, origin)
	if fb.config.RedirectURL != previewGoogleOrigin+previewFacebookCallback {
		t.Fatalf("unexpected preview redirect URL: %s", fb.config.RedirectURL)
	}
	_, browser := authFixtureWithFacebook(t, nil, fb.facebookProvider, "")
	handler := browser().handler
	cookies := map[string]*http.Cookie{}
	visit := func(method, path string, form url.Values) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, origin+path, strings.NewReader(form.Encode()))
		if method == http.MethodPost {
			r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			r.Header.Set("Origin", origin)
		}
		for _, c := range cookies {
			r.AddCookie(c)
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		for _, c := range w.Result().Cookies() {
			if c.MaxAge < 0 {
				delete(cookies, c.Name)
			} else {
				cookies[c.Name] = c
			}
		}
		return w
	}
	visit(http.MethodGet, "/masuk", nil)
	tok := cookies[formCookie+"_18950"]
	if tok == nil {
		t.Fatal("missing port-specific form cookie")
	}
	start := visit(http.MethodPost, "/masuk/facebook", url.Values{"form_token": {tok.Value}, "intent": {"signin"}, "next": {"/pesan"}})
	dest, err := start.Result().Location()
	if err != nil || dest.Query().Get("redirect_uri") != previewGoogleOrigin+previewFacebookCallback {
		t.Fatal("wrong preview authorization redirect")
	}
	relay := func(state string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, previewGoogleOrigin+previewFacebookCallback+"?"+url.Values{"state": {state}, "code": {"fb-fixture-code"}}.Encode(), nil)
		w := httptest.NewRecorder()
		fb.previewCallback(w, req)
		return w
	}
	state := dest.Query().Get("state")
	if bad := relay(strings.Replace(state, "18950.", "18951.", 1)); bad.Code != http.StatusBadRequest {
		t.Fatalf("modified port accepted: %d", bad.Code)
	}
	if loop := relay(previewFacebookState(fb.config.ClientSecret, "3000", strings.Repeat("a", 64))); loop.Code != http.StatusBadRequest {
		t.Fatalf("port 3000 relay loop accepted: %d", loop.Code)
	}
	ret, err := relay(state).Result().Location()
	if err != nil || ret.Scheme+"://"+ret.Host != origin {
		t.Fatal("callback did not return to originating preview")
	}
	response := visit(http.MethodGet, ret.RequestURI(), nil)
	if fb.exchanges != 1 || response.Header().Get("Location") != "/masuk/facebook/nama" {
		t.Fatalf("preview token exchange or registration failed: %d %q", response.Code, response.Header().Get("Location"))
	}
	visit(http.MethodGet, ret.RequestURI(), nil)
	if fb.exchanges != 1 {
		t.Fatal("callback reused")
	}
}
