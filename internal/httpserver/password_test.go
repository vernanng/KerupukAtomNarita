package httpserver

import (
	"context"
	"database/sql"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"
)

const samplePassword = "a long mock passphrase"

func emailForm(mode, email, password string) url.Values {
	return url.Values{"mode": {mode}, "email": {email}, "password": {password}, "next": {testNext}}
}

func TestEmailPasswordRegistrationLoginAndRateLimit(t *testing.T) {
	store, browser := authFixture(t, nil)
	b := browser()
	page := b.loginPage(testNext)
	if page.Code != 200 || page.Header().Get("Referrer-Policy") != "strict-origin" || !strings.Contains(page.Body.String(), "Masuk dengan email") ||
		strings.Contains(page.Body.String(), "Masuk dengan WhatsApp") || strings.Contains(page.Body.String(), "Masuk dengan Google") {
		t.Fatal("password login is unavailable or a disabled method is exposed")
	}
	if res := b.request("POST", "/masuk/email", emailForm("register", "alice@example.test", samplePassword)); res.Code != 403 {
		t.Fatal("password form without browser binding was accepted")
	}
	if res := b.form("/masuk/email", emailForm("register", "alice@example.test", "short")); res.Code != 400 {
		t.Fatal("short password was accepted")
	}
	legacyForm := emailForm("register", "ALICE@example.test", samplePassword)
	legacyForm.Set("next", "/?review=1&lang=en#produk")
	expectRedirect(t, b.form("/masuk/email", legacyForm), "/?review=1#produk")
	id, role := b.account(store)
	if id <= 0 || role != "customer" {
		t.Fatal("email sign-up did not create a customer")
	}
	var digest []byte
	var phone sql.NullString
	if err := store.QueryRow("SELECT password_hash,phone FROM email_credentials JOIN accounts ON id=account_id WHERE email='alice@example.test'").
		Scan(&digest, &phone); err != nil || phone.Valid || !validPassword(samplePassword, digest) || string(digest) == samplePassword {
		t.Fatal("password hash or phone storage is incorrect")
	}
	salted, err := hashPassword(samplePassword)
	if err != nil || string(digest) == string(salted) {
		t.Fatal("password hashes were not independently salted")
	}
	expectRedirect(t, b.request("POST", "/keluar", url.Values{"next": {"/?lang=en"}}), "/")
	if got, _ := b.account(store); got != 0 {
		t.Fatal("logout left the browser signed in")
	}
	b.loginPage(testNext)
	if res := b.form("/masuk/email", emailForm("register", "alice@example.test", "a different mock password")); res.Code != 409 {
		t.Fatal("email collision replaced credentials or created an account")
	}
	retry := b.form("/masuk/email", emailForm("signin", "alice@example.test", "wrong password"))
	if retry.Code != 401 || retry.Header().Get("HX-Push-Url") != "false" ||
		!strings.Contains(retry.Body.String(), "Email atau kata sandi salah.") ||
		!strings.Contains(retry.Body.String(), `name="email" value="alice@example.test"`) ||
		strings.Contains(retry.Body.String(), "wrong password") {
		t.Fatal("wrong password was not rejected")
	}
	unknown := b.form("/masuk/email", emailForm("signin", "unknown@example.test", "wrong password"))
	if unknown.Code != 401 || !strings.Contains(unknown.Body.String(), "Email atau kata sandi salah.") {
		t.Fatal("unknown login identifier produced a different response")
	}
	expectRedirect(t, b.form("/masuk/email", emailForm("signin", "alice@example.test", samplePassword)), testNext)
	if got, _ := b.account(store); got != id {
		t.Fatal("email login changed the account")
	}
	other := browser()
	other.loginPage(testNext)
	for i := 0; i < 4; i++ {
		if res := other.form("/masuk/email", emailForm("signin", "alice@example.test", "wrong password")); res.Code != 401 {
			t.Fatal("unexpected login attempt budget", res.Code)
		}
	}
	if res := other.form("/masuk/email", emailForm("signin", "alice@example.test", samplePassword)); res.Code != 429 {
		t.Fatal("email attempt limit did not survive a browser change")
	}
	if _, err := store.Exec("UPDATE email_attempts SET attempted_at=0"); err != nil {
		t.Fatal(err)
	}
	expectRedirect(t, other.form("/masuk/email", emailForm("signin", "alice@example.test", samplePassword)), testNext)
}

func TestEmailLinkAndRecoveryNeverMergeMatchingGoogleEmail(t *testing.T) {
	g := newMockGoogle(t, "https://mock-google.invalid/auth")
	store, browser := authFixture(t, g.googleProvider)
	owner, staff := browser(), browser()
	legacySession(t, store, owner, 30, "owner")
	legacySession(t, store, staff, 31, "staff")
	owner.loginPage(testNext)
	expectNotice(t, owner.form("/masuk/email", emailForm("link", "same@example.test", samplePassword)), "linked")
	if got, role := owner.account(store); got != 30 || role != "owner" {
		t.Fatal("email link changed the legacy session")
	}

	google := browser()
	google.loginPage(testNext)
	q := g.start(google, "register", testNext, "other-subject")
	expectRedirect(t, google.request("GET", callbackPath(q), nil), testNext)
	if got, role := google.account(store); got <= 31 || role != "customer" {
		t.Fatal("Google email assertion claimed an owner's account")
	}
	rec := google.form("/masuk/email", emailForm("link", "same@example.test", samplePassword))
	if rec.Code != 409 {
		t.Fatal("a signed-in Google account claimed an occupied password identity")
	}

	recovery := browser()
	recovery.loginPage(testNext)
	expectRedirect(t, recovery.form("/masuk/email", emailForm("recover", "staff@example.test", samplePassword)), "/masuk?next="+url.QueryEscape(testNext))
	ref := recoveryReference(t, recovery)
	if id, _ := recovery.account(store); id != 0 {
		t.Fatal("email recovery created a session before approval")
	}
	if res := recovery.form("/masuk/email", emailForm("signin", "staff@example.test", samplePassword)); res.Code != http.StatusUnauthorized {
		t.Fatal("pending password was usable before approval")
	}
	if err := store.ApproveAccountRecovery(context.Background(), ref, 31, time.Now().Add(recoveryLifetime).Unix()); err == nil {
		t.Fatal("an expired recovery request was approved")
	}
	if err := store.ApproveAccountRecovery(context.Background(), ref, 31, time.Now().Unix()); err != nil {
		t.Fatal(err)
	}
	expectRedirect(t, recovery.form("/masuk/email", emailForm("signin", "staff@example.test", samplePassword)), testNext)
	if got, role := recovery.account(store); got != 31 || role != "staff" {
		t.Fatal("email recovery changed legacy staff access")
	}
}

func TestOldWhatsAppAuthRoutesRetired(t *testing.T) {
	_, browser := authFixture(t, nil)
	b := browser()
	for _, path := range []string{"/masuk", "/masuk/verifikasi"} {
		if res := b.request("POST", path, url.Values{"phone": {"0812-0000-0000"}}); res.Code != 404 && res.Code != 405 {
			t.Fatal("legacy WhatsApp authentication route still accepts submissions")
		}
	}
}
