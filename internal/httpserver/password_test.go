package httpserver

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"example.com/go-web-app/internal/sqlite"
)

const samplePassword = "a long mock passphrase"

func emailForm(mode, email, password string) url.Values {
	return url.Values{"mode": {mode}, "email": {email}, "password": {password}, "next": {testNext}}
}

func registrationForm(email, password string) url.Values {
	form := emailForm("register", email, password)
	form.Set("registration_phone", "08123456789")
	form.Set("customer_name", "Pelanggan Narita")
	return form
}

func TestEmailRegistrationWhatsAppContact(t *testing.T) {
	store, browser := authFixture(t, nil)
	if _, err := store.Exec("INSERT INTO accounts(id,phone,role) VALUES(41,'62812345678','owner')"); err != nil {
		t.Fatal(err)
	}
	b := browser()
	page := b.request(http.MethodGet, "/masuk?mode=register", nil)
	for _, markup := range []string{`for="registration-phone"`, `type="tel"`, `autocomplete="tel" required`, `aria-describedby="registration-phone-hint"`} {
		if !strings.Contains(page.Body.String(), markup) {
			t.Fatalf("registration form is missing %s", markup)
		}
	}
	for _, path := range []string{"/masuk", "/masuk?mode=recover"} {
		if page := b.request(http.MethodGet, path, nil); strings.Contains(page.Body.String(), `name="registration_phone"`) {
			t.Fatalf("contact field is present at %s", path)
		}
	}

	for i, tc := range []struct{ phone, want string }{
		{"", ""},
		{"81234567", ""}, {"081234567", ""}, {"+6281234567", ""},
		{"81234567890123", ""}, {"081234567890123", ""}, {"+6281234567890123", ""},
		{"+620812345678", ""}, {"62812345678", ""}, {"+65812345678", ""},
		{"08123456x", ""}, {"0123456789", ""}, {"+6262812345678", ""},
		{"812345678", "+62812345678"}, {"0812345678", "+62812345678"}, {"+62812345678", "+62812345678"},
		{"+62 812-345-678", "+62812345678"},
		{"8123456789012", "+628123456789012"}, {"08123456789012", "+628123456789012"}, {"+628123456789012", "+628123456789012"},
	} {
		t.Run(fmt.Sprintf("input_%d", i), func(t *testing.T) {
			b := browser()
			b.loginPage(testNext)
			form := registrationForm(fmt.Sprintf("customer%d@example.test", i), samplePassword)
			form.Set("registration_phone", tc.phone)
			if tc.phone == "" {
				form.Del("registration_phone")
			}
			res := b.form("/masuk/email", form)
			if tc.want == "" {
				if res.Code != http.StatusBadRequest || !strings.Contains(res.Body.String(), `aria-describedby="registration-phone-hint registration-phone-error" aria-invalid="true"`) ||
					b.cookies[sessionCookie] != nil {
					t.Fatalf("invalid number %q produced HTTP %d or a session", tc.phone, res.Code)
				}
				return
			}
			expectRedirect(t, res, testNext)
			account, role := b.account(store)
			if account <= 41 || role != "customer" {
				t.Fatalf("contact %q established account %d with role %q", tc.phone, account, role)
			}
			var got string
			var legacy sql.NullString
			err := store.QueryRow(`SELECT c.whatsapp,a.phone FROM registration_contacts c JOIN accounts a ON a.id=c.account_id WHERE a.id=?`, account).Scan(&got, &legacy)
			if err != nil || got != tc.want || legacy.Valid {
				t.Fatalf("saved contact = %q, legacy phone = %v, error = %v", got, legacy, err)
			}
		})
	}

	var accounts, contacts, credentials, sessions int
	err := store.QueryRow(`SELECT (SELECT count(*) FROM accounts), (SELECT count(*) FROM registration_contacts),
		(SELECT count(*) FROM email_credentials), (SELECT count(*) FROM sessions)`).Scan(&accounts, &contacts, &credentials, &sessions)
	if err != nil || accounts != 8 || contacts != 7 || credentials != 7 || sessions != 7 {
		t.Fatalf("registration counts = %d/%d/%d/%d, error = %v", accounts, contacts, credentials, sessions, err)
	}
	for _, tc := range []struct {
		phone string
		want  int64
		err   error
	}{
		{"0812345678", 41, nil},
		{"08123456789012", 0, sql.ErrNoRows},
	} {
		got, err := findAccount(context.Background(), store, "", tc.phone, "")
		if got != tc.want || !errors.Is(err, tc.err) {
			t.Fatalf("legacy lookup = %d, %v, want %d, %v", got, err, tc.want, tc.err)
		}
	}
	delivery, err := optionsFor(context.Background(), store, 42, 1)
	if err != nil || !delivery.NeedsContact || delivery.AccountPhone != "" {
		t.Fatalf("registration unexpectedly changed checkout contacts: %+v, %v", delivery, err)
	}
	recovery := browser()
	recovery.loginPage(testNext)
	expectRedirect(t, recovery.form("/masuk/email", emailForm("recover", "recovery@example.test", samplePassword)), "/masuk?next="+url.QueryEscape(testNext))
	if err := store.ApproveAccountRecovery(context.Background(), recoveryReference(t, recovery), 42, time.Now().Unix()); !errors.Is(err, sqlite.ErrAccountRecoveryDenied) {
		t.Fatalf("registration contact qualified the account for legacy recovery: %v", err)
	}
}

func TestEmailRegistrationRollsBackContactWhenSessionFails(t *testing.T) {
	store, browser := authFixture(t, nil)
	if _, err := store.Exec(`CREATE TRIGGER reject_session BEFORE INSERT ON sessions BEGIN SELECT RAISE(ABORT,'fixture'); END`); err != nil {
		t.Fatal(err)
	}
	b := browser()
	b.loginPage(testNext)
	res := b.form("/masuk/email", registrationForm("fixture@example.test", samplePassword))
	if res.Code != http.StatusServiceUnavailable || b.cookies[sessionCookie] != nil ||
		!strings.Contains(res.Body.String(), `name="registration_phone" value="08123456789"`) {
		t.Fatal("registration failure lost the entered phone or established a session")
	}
	var count int
	err := store.QueryRow(`SELECT (SELECT count(*) FROM accounts) + (SELECT count(*) FROM email_credentials) +
		(SELECT count(*) FROM registration_contacts) + (SELECT count(*) FROM sessions)`).Scan(&count)
	if err != nil || count != 0 {
		t.Fatalf("failed registration left %d rows, error = %v", count, err)
	}
}

func TestEmailSignupPasswordMinimum(t *testing.T) {
	for _, tc := range []struct{ name, short, minimum string }{
		{"ASCII", "abcdefg", "abcdefgh"},
		{"Unicode", "é🙂é🙂é🙂é", "é🙂é🙂é🙂é🙂"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store, browser := authFixture(t, nil)
			b := browser()
			page := b.request(http.MethodGet, "/masuk?mode=register", nil)
			if page.Code != http.StatusOK || !strings.Contains(page.Body.String(), `minlength="8"`) ||
				!strings.Contains(page.Body.String(), "Gunakan minimal 8 karakter.") {
				t.Fatal("signup form does not show the password minimum")
			}
			const email = "customer@example.test"
			res := b.form("/masuk/email", registrationForm(email, tc.short))
			if res.Code != http.StatusBadRequest || !strings.Contains(res.Body.String(), "Gunakan kata sandi minimal 8 karakter.") || b.cookies[sessionCookie] != nil {
				t.Fatal("short signup password did not return the expected error")
			}
			var accounts int
			if err := store.QueryRow("SELECT COUNT(*) FROM accounts").Scan(&accounts); err != nil || accounts != 0 {
				t.Fatal("short signup password created an account", accounts, err)
			}
			expectRedirect(t, b.form("/masuk/email", registrationForm(email, tc.minimum)), testNext)
			id, role := b.account(store)
			if id == 0 || role != "customer" {
				t.Fatal("eight-character signup did not establish a customer session")
			}
			link := b.request(http.MethodGet, "/masuk?mode=link", nil)
			if strings.Contains(link.Body.String(), `id="password"`) {
				t.Fatal("customer can replace an existing email credential through linking")
			}
			returning := browser()
			page = returning.loginPage(testNext)
			if strings.Contains(page.Body.String(), "minlength=") {
				t.Fatal("sign-in unexpectedly applies a signup password minimum")
			}
			expectRedirect(t, returning.form("/masuk/email", emailForm("signin", email, tc.minimum)), testNext)
			if got, _ := returning.account(store); got != id {
				t.Fatal("eight-character password did not reopen the same account")
			}
		})
	}
}

func TestEmailPasswordRegistrationLoginAndRateLimit(t *testing.T) {
	store, browser := authFixture(t, nil)
	b := browser()
	page := b.loginPage(testNext)
	if page.Code != 200 || page.Header().Get("Referrer-Policy") != "strict-origin" || !strings.Contains(page.Body.String(), "Masuk dengan email") ||
		strings.Contains(page.Body.String(), "Masuk dengan WhatsApp") || strings.Contains(page.Body.String(), "Masuk dengan Google") {
		t.Fatal("password login is unavailable or a disabled method is exposed")
	}
	if res := b.request("POST", "/masuk/email", registrationForm("alice@example.test", samplePassword)); res.Code != 403 {
		t.Fatal("password form without browser binding was accepted")
	}
	if res := b.form("/masuk/email", registrationForm("alice@example.test", "short")); res.Code != 400 {
		t.Fatal("short password was accepted")
	}
	legacyForm := registrationForm("ALICE@example.test", samplePassword)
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
	collision := registrationForm("alice@example.test", "a different mock password")
	collision.Set("registration_phone", "08123456789012")
	if res := b.form("/masuk/email", collision); res.Code != 409 ||
		!strings.Contains(res.Body.String(), `name="registration_phone" value="08123456789012"`) {
		t.Fatal("email collision replaced credentials or created an account")
	}
	var contacts int
	if err := store.QueryRow("SELECT count(*) FROM registration_contacts").Scan(&contacts); err != nil || contacts != 1 {
		t.Fatal("email collision left a registration contact", contacts, err)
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
	link := owner.request(http.MethodGet, "/masuk?mode=link", nil)
	if !strings.Contains(link.Body.String(), `minlength="15"`) ||
		owner.form("/masuk/email", emailForm("link", "same@gmail.com", "abcdefgh")).Code != http.StatusBadRequest {
		t.Fatal("linking lost its existing password minimum")
	}
	expectNotice(t, owner.form("/masuk/email", emailForm("link", "same@gmail.com", samplePassword)), "linked")
	if got, role := owner.account(store); got != 30 || role != "owner" {
		t.Fatal("email link changed the legacy session")
	}

	google := browser()
	google.loginPage(testNext)
	q := g.start(google, "signin", testNext, "other-subject")
	g.claims["email"] = "same@gmail.com"
	expectNotice(t, google.request("GET", callbackPath(q), nil), "email-linked")
	if got, _ := google.account(store); got != 0 {
		t.Fatal("matching email bypassed explicit linking")
	}
	q = g.start(google, "signin", testNext, "other-subject")
	completeNewGoogleCustomer(t, google, q, testNext)
	if got, role := google.account(store); got <= 31 || role != "customer" {
		t.Fatal("Google email assertion claimed an owner's account")
	}
	rec := google.form("/masuk/email", emailForm("link", "same@gmail.com", samplePassword))
	if rec.Code != 409 {
		t.Fatal("a signed-in Google account claimed an occupied password identity")
	}

	recovery := browser()
	page := recovery.request(http.MethodGet, "/masuk?mode=recover", nil)
	if !strings.Contains(page.Body.String(), `minlength="15"`) ||
		recovery.form("/masuk/email", emailForm("recover", "staff@example.test", "abcdefgh")).Code != http.StatusBadRequest {
		t.Fatal("recovery lost its existing password minimum")
	}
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
