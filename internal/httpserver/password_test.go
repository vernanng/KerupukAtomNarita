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
	for _, markup := range []string{
		`for="registration-phone"`, `type="tel"`, `inputmode="tel"`, `maxlength="30"`, `autocomplete="tel" required`,
		`placeholder="nama@email.com"`, `placeholder="Toko Nina"`, `placeholder="08123456789"`,
		`inputmode="email"`, `autocorrect="off"`, `enterkeyhint="next"`, `data-max-bytes="1024"`, `enterkeyhint="done"`,
		`<div class="password-field">`, `class="password-toggle" hidden aria-pressed="false" aria-controls="password" aria-label="Tampilkan kata sandi"`,
	} {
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
		{"81234567", ""}, {"081234567", ""}, {"+6281234567", ""}, {"6281234567", ""},
		{"81234567890123", ""}, {"081234567890123", ""}, {"+6281234567890123", ""}, {"6281234567890123", ""},
		{"+620812345678", ""}, {"620812345678", ""}, {"+65812345678", ""},
		{"08123456x", ""}, {"0123456789", ""}, {"+6262812345678", ""}, {"6262812345678", ""},
		{"812345678", "+62812345678"}, {"0812345678", "+62812345678"}, {"+62812345678", "+62812345678"}, {"62812345678", "+62812345678"},
		{"+62 812-345-678", "+62812345678"}, {"628123456789", "+628123456789"}, {"62 812-3456-7890", "+6281234567890"},
		{"8123456789012", "+628123456789012"}, {"08123456789012", "+628123456789012"}, {"+628123456789012", "+628123456789012"}, {"628123456789012", "+628123456789012"},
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
				if res.Code != http.StatusBadRequest || !strings.Contains(res.Body.String(), `aria-describedby="registration-phone-error" aria-invalid="true"`) ||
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
	if err != nil || accounts != 12 || contacts != 11 || credentials != 11 || sessions != 11 {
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
	if err != nil || delivery.AccountPhone != "" {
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
				!strings.Contains(page.Body.String(), "Kata sandi (minimal 8 karakter)") {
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

func TestEmailAuthValidationUXAndPreservedInput(t *testing.T) {
	_, browser := authFixture(t, nil)
	b := browser()
	b.loginPage(testNext)

	badEmail := b.form("/masuk/email", registrationForm("  bukan-email  ", samplePassword))
	body := badEmail.Body.String()
	if badEmail.Code != http.StatusBadRequest ||
		!strings.Contains(body, `id="auth-alert" class="auth-alert" role="alert" tabindex="-1"`) ||
		!strings.Contains(body, `name="email" value="bukan-email"`) ||
		!strings.Contains(body, `id="email" name="email" value="bukan-email" placeholder="nama@email.com" autocomplete="username" inputmode="email" autocapitalize="none" autocorrect="off" spellcheck="false" enterkeyhint="next" required maxlength="254" aria-invalid="true" aria-describedby="auth-alert"`) {
		t.Fatalf("invalid email response did not preserve trimmed input or bind aria-invalid: HTTP %d", badEmail.Code)
	}
	if strings.Contains(body, `id="password" name="password" autocomplete="new-password" minlength="8" data-max-bytes="1024" enterkeyhint="done" required placeholder="Buat kata sandi" aria-invalid="true"`) {
		t.Fatal("valid password was marked aria-invalid when only email was invalid")
	}

	shortPass := b.form("/masuk/email", registrationForm("valid@example.test", "short"))
	body = shortPass.Body.String()
	if shortPass.Code != http.StatusBadRequest ||
		!strings.Contains(body, `id="auth-alert" class="auth-alert" role="alert" tabindex="-1"`) ||
		!strings.Contains(body, `id="password" name="password" autocomplete="new-password" minlength="8" data-max-bytes="1024" enterkeyhint="done" required placeholder="Buat kata sandi" aria-invalid="true" aria-describedby="auth-alert"`) {
		t.Fatalf("short register password did not bind aria-invalid on password: HTTP %d", shortPass.Code)
	}
	if strings.Contains(body, `id="email" name="email" value="valid@example.test" placeholder="nama@email.com" autocomplete="username" inputmode="email" autocapitalize="none" autocorrect="off" spellcheck="false" enterkeyhint="next" required maxlength="254" aria-invalid="true"`) {
		t.Fatal("valid email was marked aria-invalid when only password was short")
	}

	shortRecover := b.form("/masuk/email", emailForm("recover", "valid@example.test", "short"))
	body = shortRecover.Body.String()
	if shortRecover.Code != http.StatusBadRequest ||
		!strings.Contains(body, `aria-invalid="true" aria-describedby="auth-alert password-hint"`) {
		t.Fatalf("short recover password did not preserve password-hint alongside auth-alert: HTTP %d", shortRecover.Code)
	}

	wrongSignin := b.form("/masuk/email", emailForm("signin", "unknown@example.test", "wrong"))
	body = wrongSignin.Body.String()
	if wrongSignin.Code != http.StatusUnauthorized ||
		strings.Count(body, `aria-invalid="true" aria-describedby="auth-alert"`) != 2 {
		t.Fatalf("failed sign-in did not mark both email and password invalid: HTTP %d", wrongSignin.Code)
	}
}

func TestEmailPasswordBoundaries(t *testing.T) {
	for _, tc := range []struct {
		mode, password string
		valid          bool
	}{
		{"signin", "x", true}, {"login", " ", true}, {"login", "", false},
		{"register", strings.Repeat("🙂", 7), false}, {"register", strings.Repeat("🙂", 8), true},
		{"recover", strings.Repeat("🙂", 14), false}, {"recover", strings.Repeat("🙂", 15), true},
		{"link", strings.Repeat("é", 14), false}, {"link", strings.Repeat("é", 15), true},
		{"register", strings.Repeat("🙂", 256), true}, {"login", strings.Repeat("🙂", 256) + "x", false},
		{"signin", "\xff", false},
	} {
		if (emailPasswordIssue(tc.mode, tc.password) == "") != tc.valid {
			t.Errorf("%s with %d bytes", tc.mode, len(tc.password))
		}
	}
}

func TestWebAndMobileEmailSessions(t *testing.T) {
	store, browser := authFixture(t, nil)
	web := browser()
	web.loginPage(testNext)
	const email = "parity@example.test"
	const initial = " 🙂éabcd "
	const replacement = "  correct horse  "
	expectRedirect(t, web.form("/masuk/email", registrationForm(email, initial)), testNext)
	id, _ := web.account(store)
	if id == 0 {
		t.Fatal("no web session")
	}
	fields := map[string]string{"email": " PARITY@example.test ", "password": initial}
	login := func() iosSessionResponse {
		t.Helper()
		res := iosAccountRequest(t, web.handler, "POST", "/api/v1/auth/email/login", "", fields)
		session := iosAccountDecode[iosSessionResponse](t, res, 200)
		if session.Account.ID != id {
			t.Fatal("account changed")
		}
		return session
	}
	first, second := login(), login()
	if first.Token == second.Token {
		t.Fatal("sessions must be independent")
	}
	accessCode(t, iosAccountRequest(t, web.handler, "POST", "/api/v1/auth/logout", first.Token, nil), 204, "")
	accessCode(t, iosAccountRequest(t, web.handler, "GET", "/api/v1/account", first.Token, nil), 401, "unauthorized")
	fields["password"] = replacement
	reset := iosAccountRequest(t, web.handler, "POST", "/api/v1/auth/email/recover", "", fields)
	ref := iosAccountDecode[map[string]string](t, reset, 202)["reference"]
	if current, _ := web.account(store); current != id {
		t.Fatal("web session lost before approval")
	}
	accessCode(t, iosAccountRequest(t, web.handler, "GET", "/api/v1/account", second.Token, nil), 200, "")
	if err := store.ApprovePasswordReset(t.Context(), ref, id, time.Now().Unix()); err != nil {
		t.Fatal(err)
	}
	if current, _ := web.account(store); current != 0 {
		t.Fatal("web session survived approved reset")
	}
	accessCode(t, iosAccountRequest(t, web.handler, "GET", "/api/v1/account", second.Token, nil), 401, "unauthorized")
	login()
}

func TestWebPasswordResetRequiresApproval(t *testing.T) {
	const email, owner = "customer@example.test", "owner@example.test"
	const replacement = "new synthetic passphrase"
	store, browser := authFixtureWithOwner(t, nil, owner)
	customer := browser()
	customer.loginPage(testNext)
	expectRedirect(t, customer.form("/masuk/email", registrationForm(email, samplePassword)), testNext)
	id, _ := customer.account(store)
	b := browser()
	accessCode(t, b.loginPage(testNext), 200, "Lupa kata sandi?")
	accessCode(t, b.request("GET", "/masuk?mode=reset", nil), 200, `minlength="15"`)
	accessCode(t, b.form("/masuk/email", emailForm("reset", email, "short")), 400, "minimal 15 karakter")
	var reference string
	for _, address := range []string{"unknown@example.test", owner, email} {
		res := b.form("/masuk/email", emailForm("reset", address, replacement))
		body := res.Body.String()
		_, tail, ok := strings.Cut(body, `id="reset-reference">`)
		ref, _, _ := strings.Cut(tail, "<")
		if !ok || len(ref) != 24 || res.Code != 202 || res.Header().Get("Cache-Control") != "no-store" || strings.Contains(body, address) || strings.Contains(body, replacement) || b.cookies[sessionCookie] != nil {
			t.Fatal("expected a private, anonymous reset receipt")
		}
		if address == email {
			reference = ref
		}
	}
	var count int
	if err := store.QueryRow("SELECT count(*) FROM password_resets").Scan(&count); err != nil || count != 1 {
		t.Fatal("unexpected reset count", count, err)
	}
	if got, _ := customer.account(store); got != id {
		t.Fatal("request changed existing session")
	}
	if err := store.ApprovePasswordReset(t.Context(), reference, id, time.Now().Unix()); err != nil {
		t.Fatal(err)
	}
	if got, _ := customer.account(store); got != 0 {
		t.Fatal("approval did not revoke web session")
	}
	session := iosAccountDecode[iosSessionResponse](t, iosAccountRequest(t, b.handler, "POST", "/api/v1/auth/email/login", "", map[string]string{"email": email, "password": replacement}), 200)
	if session.Account.ID != id {
		t.Fatal("mobile sign-in did not restore original account")
	}
}
