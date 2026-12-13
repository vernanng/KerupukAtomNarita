package httpserver

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"example.com/go-web-app/internal/sqlite"
)

const fixtureOwner = "narita-owner-fixture@gmail.com"
const fixtureStaff = "staff@workspace.example"
const fixtureOwnerPassword = "fixture owner password length"
const fixtureOldPassword = "unverified legacy password"

func accessGoogle(b *authBrowser, g *mockGoogle, intent, subject, email, domain string, verified bool) *httptest.ResponseRecorder {
	b.loginPage("/masuk")
	q := g.start(b, intent, "/masuk", subject)
	g.claims["email"], g.claims["hd"], g.claims["email_verified"] = email, domain, verified
	return b.request(http.MethodGet, callbackPath(q), nil)
}

func accessCode(t *testing.T, rec *httptest.ResponseRecorder, want int, contains string) {
	t.Helper()
	if rec.Code != want || !strings.Contains(rec.Body.String(), contains) {
		t.Fatalf("wanted HTTP %d and %q, got %d: %.240s", want, contains, rec.Code, rec.Body.String())
	}
}

var adminFormMarker = regexp.MustCompile(`name="form_token" value="([a-f0-9]{64})"`)

func accessToken(t *testing.T, b *authBrowser) string {
	t.Helper()
	p := b.request(http.MethodGet, accessPath, nil)
	accessCode(t, p, 200, "Manage staff access")
	m := adminFormMarker.FindStringSubmatch(p.Body.String())
	if len(m) != 2 {
		t.Fatal("admin form token unavailable")
	}
	return m[1]
}

func accessPost(b *authBrowser, action, token string, form url.Values) *httptest.ResponseRecorder {
	form.Set("form_token", token)
	return b.request(http.MethodPost, accessPath+"/"+action, form)
}

func ownerPasswordForm(password string) url.Values {
	return url.Values{"password": {password}, "confirm_password": {password}}
}

func signInPassword(b *authBrowser, email, password string) *httptest.ResponseRecorder {
	b.loginPage(accessPath)
	return b.form("/masuk/email", url.Values{"mode": {"signin"}, "next": {accessPath}, "email": {email}, "password": {password}})
}

func accessExec(t *testing.T, s *sqlite.Store, query string, args ...any) {
	t.Helper()
	if _, err := s.Exec(query, args...); err != nil {
		t.Fatal(err)
	}
}

func wantRole(t *testing.T, b *authBrowser, store *sqlite.Store, want string) int64 {
	t.Helper()
	id, role := b.account(store)
	if role != want {
		t.Fatalf("role = %q, want %q", role, want)
	}
	return id
}

func TestOwnerAccessEnrollmentAndRotation(t *testing.T) {
	g := newMockGoogle(t, "https://mock-google.invalid/auth")
	store, browser := authFixtureWithOwner(t, g.googleProvider, fixtureOwner)
	guest, unverified, owner := browser(), browser(), browser()
	accessCode(t, guest.request(http.MethodGet, accessPath, nil), 303, "")
	guest.loginPage("/")
	accessCode(t, guest.form("/masuk/email", registrationForm(fixtureOwner, fixtureOldPassword)),
		409, "Permintaan belum dapat diselesaikan")

	// A signed token without verified email can create only an ordinary account.
	finishGoogleCustomer(t, unverified, accessGoogle(unverified, g, "register", "owner-sub", fixtureOwner, "", false), "/masuk")
	id := wantRole(t, unverified, store, "customer")
	accessCode(t, unverified.request(http.MethodGet, accessPath, nil), 403, "Verified owner access is required")
	expectRedirect(t, accessGoogle(owner, g, "signin", "owner-sub", fixtureOwner, "", true), "/admin")
	if wantRole(t, owner, store, "owner") != id {
		t.Fatal("Google-only account ID changed")
	}
	wantRole(t, unverified, store, "")

	accessCode(t, owner.request(http.MethodGet, "/admin", nil), 200, `href="/admin/akses"`)
	csrf := accessToken(t, owner)
	accessCode(t, accessPost(owner, "kata-sandi", "", ownerPasswordForm(fixtureOwnerPassword)), 403, "Reopen")
	accessCode(t, accessPost(owner, "kata-sandi", csrf, url.Values{"password": {fixtureOwnerPassword}}), 400, "make sure both passwords match")
	accessCode(t, accessPost(owner, "kata-sandi", csrf, ownerPasswordForm(fixtureOwnerPassword)), 303, "")
	local := browser()
	landing := browser()
	landing.loginPage("/")
	expectRedirect(t, landing.form("/masuk/email", url.Values{"mode": {"signin"}, "next": {"/"}, "email": {fixtureOwner}, "password": {fixtureOwnerPassword}}), adminPath)
	expectRedirect(t, signInPassword(local, strings.ToUpper(fixtureOwner), fixtureOwnerPassword), accessPath)
	if wantRole(t, local, store, "owner") != id {
		t.Fatal("password and Google did not return the same account")
	}
	accessCode(t, accessPost(local, "kata-sandi", accessToken(t, local), ownerPasswordForm(fixtureOldPassword)), 403, "Sign in again")
	accessCode(t, accessPost(local, "tambah", csrf, url.Values{"email": {fixtureStaff}}), 403, "Reopen")

	// Session provenance is enforced even for a session minted on that account
	// by a previous binary.
	weak := browser()
	value, err := token()
	if err != nil {
		t.Fatal(err)
	}
	accessExec(t, store, "INSERT INTO sessions VALUES(?,?,?)", hash(value), id, time.Now().Add(time.Hour).Unix())
	weak.cookies[sessionCookie] = &http.Cookie{Name: sessionCookie, Value: value}
	wantRole(t, weak, store, "customer")
	accessCode(t, weak.request(http.MethodGet, accessPath, nil), 403, "Verified owner access is required")

	for _, path := range []string{"/admin/orders", "/admin/stok", "/admin/delivery"} {
		accessCode(t, local.request(http.MethodGet, path, nil), 200, "")
	}
	accessCode(t, accessPost(owner, "kata-sandi", csrf, ownerPasswordForm(fixtureOldPassword)), 303, "")
	wantRole(t, local, store, "")
	wantRole(t, weak, store, "")
	accessCode(t, signInPassword(browser(), fixtureOwner, fixtureOwnerPassword), 401, "Email atau kata sandi salah")
	accessCode(t, signInPassword(browser(), fixtureOwner, fixtureOldPassword), 303, "")

	secondSubject := browser()
	expectNotice(t, accessGoogle(secondSubject, g, "signin", "other-owner-sub", fixtureOwner, "", true), "access-conflict")
	wantRole(t, secondSubject, store, "")

	accessExec(t, store, "UPDATE managed_access_sessions SET google_verified_at=? WHERE token_hash=?",
		time.Now().Add(-time.Hour).Unix(), hash(owner.cookies[sessionCookie].Value))
	accessCode(t, accessPost(owner, "kata-sandi", csrf, ownerPasswordForm(fixtureOwnerPassword)), 403, "Sign in again")

	accessExec(t, store, "UPDATE google_identities SET subject='replacement-owner-sub' WHERE account_id=?", id)
	replacement := browser()
	expectRedirect(t, accessGoogle(replacement, g, "signin", "replacement-owner-sub", fixtureOwner, "", true), "/masuk")
	wantRole(t, replacement, store, "customer")
	accessCode(t, replacement.request(http.MethodGet, accessPath, nil), 403, "")
}

func TestOwnerAccessPreservesPasswordAndLinkedAccountCollisions(t *testing.T) {
	t.Run("existing password alone cannot claim the owner", func(t *testing.T) {
		g := newMockGoogle(t, "https://mock-google.invalid/auth")
		store, browser := authFixtureWithOwner(t, g.googleProvider, fixtureOwner)
		legacy := browser()
		digest, err := hashPassword(fixtureOldPassword)
		if err != nil {
			t.Fatal(err)
		}
		accessExec(t, store, "INSERT INTO accounts(id) VALUES(15)")
		accessExec(t, store, "INSERT INTO email_credentials(email,account_id,password_hash) VALUES(?,?,?)", fixtureOwner, 15, digest)
		accessCode(t, signInPassword(legacy, fixtureOwner, fixtureOldPassword), 303, "")
		owner := browser()
		expectRedirect(t, accessGoogle(owner, g, "signin", "real-owner-sub", fixtureOwner, "", true), "/admin")
		if id := wantRole(t, owner, store, "owner"); id == 15 {
			t.Fatal("legacy email account was claimed")
		}
		accessCode(t, accessPost(owner, "kata-sandi", accessToken(t, owner), ownerPasswordForm(fixtureOwnerPassword)), 409, "recover access")
		if wantRole(t, legacy, store, "customer") != 15 {
			t.Fatal("legacy session changed")
		}
		accessCode(t, signInPassword(browser(), fixtureOwner, fixtureOldPassword), 303, "")
		accessCode(t, signInPassword(browser(), fixtureOwner, fixtureOwnerPassword), 401, "")
	})
	t.Run("Google link cannot elevate a mixed account", func(t *testing.T) {
		g := newMockGoogle(t, "https://mock-google.invalid/auth")
		store, browser := authFixtureWithOwner(t, g.googleProvider, fixtureOwner)
		old, claimant := browser(), browser()
		legacySession(t, store, old, 42, "customer")
		expectNotice(t, accessGoogle(old, g, "link", "previously-linked", fixtureOwner, "", true), "linked")
		expectRedirect(t, accessGoogle(claimant, g, "signin", "previously-linked", fixtureOwner, "", true), "/masuk")
		if wantRole(t, old, store, "customer") != 42 || wantRole(t, claimant, store, "customer") != 42 {
			t.Fatal("legacy account ID changed")
		}
		accessCode(t, claimant.request(http.MethodGet, accessPath, nil), 403, "Verified owner access is required")
		var owners int
		if err := store.QueryRow("SELECT count(*) FROM owner_access").Scan(&owners); err != nil || owners != 0 {
			t.Fatalf("unexpected owner binding: %d, %v", owners, err)
		}
	})
}

func TestStaffAccessRequiresMailboxAndRevokesSessions(t *testing.T) {
	g := newMockGoogle(t, "https://mock-google.invalid/auth")
	store, browser := authFixtureWithOwner(t, g.googleProvider, fixtureOwner)
	owner, staff, legacyStaff, legacyOwner := browser(), browser(), browser(), browser()
	legacySession(t, store, legacyStaff, 30, "staff")
	legacySession(t, store, legacyOwner, 31, "owner")
	expectRedirect(t, accessGoogle(owner, g, "signin", "owner-sub", fixtureOwner, "", true), "/admin")
	ownerID := wantRole(t, owner, store, "owner")
	accessCode(t, legacyStaff.request(http.MethodGet, "/admin/orders", nil), 403, "")
	accessCode(t, legacyOwner.request(http.MethodGet, accessPath, nil), 403, "")
	csrf := accessToken(t, owner)
	accessCode(t, accessPost(owner, "tambah", "invalid", url.Values{"email": {fixtureStaff}}), 403, "")
	accessCode(t, accessPost(owner, "tambah", csrf, url.Values{"email": {"bad email"}}), 400, "")
	accessCode(t, accessPost(owner, "tambah", csrf, url.Values{"email": {fixtureOwner}}), 409, "")
	accessCode(t, accessPost(owner, "tambah", csrf, url.Values{"email": {strings.ToUpper(fixtureStaff)}}), 303, "")
	accessCode(t, accessPost(owner, "tambah", csrf, url.Values{"email": {fixtureStaff}}), 409, "")
	accessCode(t, owner.request(http.MethodGet, accessPath, nil), 200, "Awaiting verification")

	// Verified third-party email and an unrelated hosted domain both fail to
	// prove this mailbox. They can still sign in to their ordinary account.
	finishGoogleCustomer(t, staff, accessGoogle(staff, g, "register", "staff-sub", fixtureStaff, "", true), "/masuk")
	staffID := wantRole(t, staff, store, "customer")
	stale, wrong := browser(), browser()
	stale.cookies[sessionCookie] = staff.cookies[sessionCookie]
	expectRedirect(t, accessGoogle(wrong, g, "signin", "staff-sub", fixtureStaff, "unrelated.example", true), "/masuk")
	wantRole(t, wrong, store, "customer")
	fresh := browser()
	expectRedirect(t, accessGoogle(fresh, g, "signin", "staff-sub", fixtureStaff, "workspace.example", true), "/masuk")
	if wantRole(t, fresh, store, "staff") != staffID {
		t.Fatal("staff account ID changed")
	}
	wantRole(t, stale, store, "")
	wantRole(t, wrong, store, "")
	accessCode(t, fresh.request(http.MethodGet, accessPath, nil), 403, "")
	accessCode(t, accessPost(fresh, "tambah", csrf, url.Values{"email": {"third@workspace.example"}}), 403, "")
	accessCode(t, fresh.request(http.MethodGet, "/admin/orders", nil), 403, "")
	fresh.loginPage("/masuk")
	accessCode(t, fresh.form("/masuk/email", url.Values{
		"mode": {"link"}, "email": {"another-login@example.test"}, "password": {fixtureOldPassword},
	}), 409, "Permintaan belum dapat diselesaikan")
	accessCode(t, owner.request(http.MethodGet, accessPath, nil), 200, fixtureStaff)
	other := browser()
	expectNotice(t, accessGoogle(other, g, "signin", "different-sub", fixtureStaff, "workspace.example", true), "access-conflict")
	accessExec(t, store, "INSERT INTO moro_delivery_delegates VALUES(?)", staffID)

	cross := httptest.NewRequest(http.MethodPost, testOrigin+accessPath+"/cabut",
		strings.NewReader(url.Values{"kind": {"legacy"}, "id": {"30"}, "form_token": {csrf}}.Encode()))
	cross.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	cross.Header.Set("Origin", "https://elsewhere.invalid")
	cross.AddCookie(owner.cookies[sessionCookie])
	crossResponse := httptest.NewRecorder()
	owner.handler.ServeHTTP(crossResponse, cross)
	accessCode(t, crossResponse, 403, "lintas situs")
	accessCode(t, accessPost(owner, "cabut", csrf, url.Values{"kind": {"legacy"}, "id": {"31"}}), 409, "")
	accessCode(t, accessPost(owner, "cabut", csrf, url.Values{"kind": {"legacy"}, "id": {"30"}}), 303, "")
	wantRole(t, legacyStaff, store, "")
	wantRole(t, legacyOwner, store, "owner")
	if wantRole(t, owner, store, "owner") != ownerID {
		t.Fatal("owner access changed")
	}

	var grantID string
	if err := store.QueryRow("SELECT id FROM staff_access WHERE email=?", fixtureStaff).Scan(&grantID); err != nil {
		t.Fatal(err)
	}
	accessCode(t, accessPost(owner, "cabut", csrf, url.Values{"kind": {"email"}, "id": {grantID}}), 303, "")
	wantRole(t, fresh, store, "")
	accessCode(t, fresh.request(http.MethodGet, "/admin/orders", nil), 303, "")
	var delegates int
	if err := store.QueryRow("SELECT count(*) FROM moro_delivery_delegates WHERE account_id=?", staffID).Scan(&delegates); err != nil || delegates != 0 {
		t.Fatalf("revoked staff has delegates: %d, %v", delegates, err)
	}
	returning := browser()
	expectRedirect(t, accessGoogle(returning, g, "signin", "staff-sub", fixtureStaff, "workspace.example", true), "/masuk")
	if wantRole(t, returning, store, "customer") != staffID {
		t.Fatal("revoked staff lost their ordinary account")
	}
	accessCode(t, accessPost(owner, "tambah", csrf, url.Values{"email": {fixtureStaff}}), 303, "")
	accessCode(t, accessPost(owner, "cabut", csrf, url.Values{"kind": {"email"}, "id": {grantID}}), 409, "")
	accessCode(t, owner.request(http.MethodGet, accessPath, nil), 200, "Awaiting verification")
}

func TestStaffAccessHTMXInviteKeepsResultAnchor(t *testing.T) {
	g := newMockGoogle(t, "https://mock-google.invalid/auth")
	_, browser := authFixtureWithOwner(t, g.googleProvider, fixtureOwner)
	owner := browser()
	expectRedirect(t, accessGoogle(owner, g, "signin", "owner-sub", fixtureOwner, "", true), "/admin")
	form := url.Values{"email": {fixtureStaff}, "form_token": {accessToken(t, owner)}}
	req := httptest.NewRequest(http.MethodPost, testOrigin+accessPath+"/tambah", strings.NewReader(form.Encode()))
	for _, cookie := range owner.cookies {
		req.AddCookie(cookie)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Origin", testOrigin)
	req.Header.Set("HX-Request", "true")

	rec := httptest.NewRecorder()
	owner.handler.ServeHTTP(rec, req)
	accessCode(t, rec, http.StatusNoContent, "")
	var location map[string]string
	dest := accessPath + "?status=ditambahkan#hasil-akses"
	if err := json.Unmarshal([]byte(rec.Header().Get("HX-Location")), &location); err != nil ||
		location["path"] != dest || location["push"] != dest {
		t.Fatalf("expected HTMX redirect to %q, got %q (%v)", dest, rec.Header().Get("HX-Location"), err)
	}
	result := owner.request(http.MethodGet, accessPath+"?status=ditambahkan", nil)
	accessCode(t, result, http.StatusOK, `id="hasil-akses"`)
	accessCode(t, result, http.StatusOK, "Staff email added. Awaiting Google verification.")
}
