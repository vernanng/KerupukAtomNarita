package httpserver

import (
	"database/sql"
	"net/http"
	"net/url"
	"strings"
	"testing"
)

func TestEmailCustomerNameAndLegacyCompletion(t *testing.T) {
	store, browser := authFixture(t, nil)
	var count int
	registrant := browser()
	page := registrant.request(http.MethodGet, "/masuk?mode=register", nil)
	accessCode(t, page, 200, `name="customer_name" value="" autocomplete="name" required`)
	form := registrationForm("named@example.test", samplePassword)
	for _, name := range []string{"", " \u00a0 ", "Nama\x00lain", strings.Repeat("a", 101)} {
		form.Set("customer_name", name)
		accessCode(t, registrant.form("/masuk/email", form), 400, `id="customer-name-error"`)
	}
	if err := store.QueryRow("SELECT count(*) FROM accounts").Scan(&count); err != nil || count != 0 {
		t.Fatalf("invalid signup left %d accounts: %v", count, err)
	}
	form.Set("customer_name", "  Dian O’Neil  ")
	expectRedirect(t, registrant.form("/masuk/email", form), testNext)
	accessCode(t, registrant.loginPage(testNext), 200, `<dt>Nama pelanggan</dt><dd>Dian O’Neil</dd>`)

	legacy := browser()
	legacySession(t, store, legacy, 91, "customer")
	accessCode(t, legacy.loginPage("/orders"), 200, `action="/masuk/nama"`)
	name := url.Values{"customer_name": {"Rina Lama"}, "next": {"/orders"}, "account_id": {"1"}}
	accessCode(t, legacy.request(http.MethodPost, "/masuk/nama", name), 403, "Buka kembali")
	expectRedirect(t, legacy.form("/masuk/nama", name), "/masuk?next=%2Forders")
	accessCode(t, legacy.loginPage("/orders"), 200, `<dt>Nama pelanggan</dt><dd>Rina Lama</dd>`)
	if id, role := legacy.account(store); id != 91 || role != "customer" {
		t.Fatalf("legacy name changed the account to %d (%s)", id, role)
	}
	name.Set("customer_name", "Nama Pengganti")
	expectNotice(t, legacy.form("/masuk/nama", name), "session")
	var legacyName, registeredName string
	if err := store.QueryRow(`SELECT customer_name,(SELECT customer_name FROM accounts WHERE id=1)
		FROM accounts WHERE id=91`).Scan(&legacyName, &registeredName); err != nil || legacyName != "Rina Lama" || registeredName != "Dian O’Neil" {
		t.Fatalf("saved names legacy=%q new=%q: %v", legacyName, registeredName, err)
	}
}

func TestGoogleCustomerNameRequiredBeforeAccountExists(t *testing.T) {
	g := newMockGoogle(t, "https://mock-google.invalid/auth")
	store, browser := authFixture(t, g.googleProvider)
	first, other := browser(), browser()
	first.loginPage(testNext)
	const path = "/masuk/google/nama"
	q := g.start(first, "register", testNext, "name-subject")
	expectRedirect(t, first.request(http.MethodGet, callbackPath(q), nil), path)
	ticket := first.cookies[googleRegistrationCookie]
	if ticket == nil || !ticket.HttpOnly || ticket.Path != "/masuk" {
		t.Fatal("missing browser-bound Google registration")
	}
	namePage := first.request(http.MethodGet, path, nil)
	accessCode(t, namePage, 200, `name="customer_name"`)
	accessCode(t, namePage, 200, `name="registration_phone"`)
	accessCode(t, namePage, 200, `<div class="auth-account-switch">`)
	accessCode(t, namePage, 200, `<a href="/masuk?next=%2F%23produk">Kembali ke halaman masuk</a>`)
	expectNotice(t, other.request(http.MethodGet, path, nil), "expired")

	badBoth := first.form(path, url.Values{"customer_name": {"  "}, "registration_phone": {"021"}})
	accessCode(t, badBoth, 400, "Masukkan nama yang valid")
	accessCode(t, badBoth, 400, `id="registration-phone-error"`)

	badName := first.form(path, url.Values{"customer_name": {"  "}, "registration_phone": {"08123456789"}})
	accessCode(t, badName, 400, `id="customer-name-error"`)
	accessCode(t, badName, 400, `value="08123456789"`)

	badPhone := first.form(path, url.Values{"customer_name": {"M. Dwi"}, "registration_phone": {"+65812345678"}})
	accessCode(t, badPhone, 400, `id="registration-phone-error"`)
	accessCode(t, badPhone, 400, `value="M. Dwi"`)
	accessCode(t, badPhone, 400, `value="&#43;65812345678"`)

	var count int
	if err := store.QueryRow(`SELECT (SELECT count(*) FROM accounts)+(SELECT count(*) FROM sessions)+
		(SELECT count(*) FROM google_identities)+(SELECT count(*) FROM registration_contacts)`).Scan(&count); err != nil || count != 0 {
		t.Fatalf("invalid Google registration left identity, contact, or session rows: %d (%v)", count, err)
	}
	expectRedirect(t, first.form(path, url.Values{"customer_name": {"  M. Dwi  "}, "registration_phone": {"0812-3456-789"}, "next": {"/different"}}), testNext)
	id := wantRole(t, first, store, "customer")
	var legacyPhone sql.NullString
	var regPhone string
	if err := store.QueryRow(`SELECT a.phone, c.whatsapp FROM accounts a JOIN registration_contacts c ON c.account_id=a.id WHERE a.id=?`, id).
		Scan(&legacyPhone, &regPhone); err != nil || legacyPhone.Valid || regPhone != "+628123456789" {
		t.Fatalf("Google registration stored phone=%v regPhone=%q err=%v", legacyPhone, regPhone, err)
	}
	dash := first.loginPage(testNext)
	accessCode(t, dash, 200, `<dt>Nama pelanggan</dt><dd>M. Dwi</dd>`)
	accessCode(t, dash, 200, `<dt>Nomor HP / WhatsApp</dt><dd>&#43;628123456789</dd>`)
	other.cookies[googleRegistrationCookie] = ticket
	expectNotice(t, other.request(http.MethodGet, path, nil), "expired")
	other.loginPage(testNext)
	q = g.start(other, "signin", testNext, "name-subject")
	expectRedirect(t, other.request(http.MethodGet, callbackPath(q), nil), testNext)
	if wantRole(t, other, store, "customer") != id {
		t.Fatal("Google sign-in changed the named account")
	}
}

func TestReturningIncompleteSocialCustomerPromptsForProfile(t *testing.T) {
	g := newMockGoogle(t, "https://mock-google.invalid/auth")
	fb := newMockFacebook(t, testOrigin)
	store, browser := authFixtureWithFacebook(t, g.googleProvider, fb.facebookProvider, fixtureOwner)

	// Seed pre-existing Google and Facebook customers created without registration_contacts.
	accessExec(t, store, `
		INSERT INTO accounts(id,role,customer_name) VALUES(201,'customer','Siti Google'),(202,'customer','Budi Facebook');
		INSERT INTO google_identities(subject,account_id,linked_at) VALUES('legacy-google-no-phone',201,1000);
		INSERT INTO facebook_identities(subject,account_id,linked_at) VALUES('legacy-fb-no-phone',202,1000);
	`)

	// Google returning customer missing phone/WA is redirected to /masuk/profil?next=...
	gb := browser()
	gb.loginPage("/orders")
	qg := g.start(gb, "signin", "/orders", "legacy-google-no-phone")
	expectRedirect(t, gb.request(http.MethodGet, callbackPath(qg), nil), "/masuk/profil?next=%2Forders")
	if id, role := gb.account(store); id != 201 || role != "customer" {
		t.Fatalf("expected signed-in customer 201, got %d (%s)", id, role)
	}
	profilePage := gb.request(http.MethodGet, "/masuk/profil?next=%2Forders", nil)
	accessCode(t, profilePage, 200, "Lengkapi profil Anda")
	accessCode(t, profilePage, 200, `value="Siti Google"`)
	accessCode(t, profilePage, 200, `name="registration_phone"`)

	// Visiting /masuk directly while incomplete also offers the profile completion form.
	accessCode(t, gb.loginPage("/orders"), 200, `action="/masuk/profil"`)

	// Invalid phone returns 400 and preserves entered values.
	bad := gb.form("/masuk/profil", url.Values{"customer_name": {"Siti Baru"}, "registration_phone": {"021555"}, "next": {"/orders"}})
	accessCode(t, bad, 400, `id="registration-phone-error"`)
	accessCode(t, bad, 400, `value="Siti Baru"`)
	accessCode(t, bad, 400, `value="021555"`)

	// Invalid name returns 400 and preserves entered phone.
	badName := gb.form("/masuk/profil", url.Values{"customer_name": {"  "}, "registration_phone": {"081234567890"}, "next": {"/orders"}})
	accessCode(t, badName, 400, `id="customer-name-error"`)
	accessCode(t, badName, 400, `value="081234567890"`)

	// Unauthenticated GET/POST /masuk/profil are rejected.
	anon := browser()
	anon.loginPage("/orders")
	expectNotice(t, anon.request(http.MethodGet, "/masuk/profil?next=%2Forders", nil), "session")
	accessCode(t, anon.form("/masuk/profil", url.Values{"customer_name": {"Tamu"}, "registration_phone": {"081234567890"}}), 403, "pelanggan")

	// Valid submission saves both, keeps accounts.phone NULL, and redirects to next.
	expectRedirect(t, gb.form("/masuk/profil", url.Values{"customer_name": {"Siti Baru"}, "registration_phone": {"081234567890"}, "next": {"/orders"}}), "/orders")
	var gName string
	var gLegacy sql.NullString
	var gReg string
	if err := store.QueryRow(`SELECT a.customer_name,a.phone,c.whatsapp FROM accounts a JOIN registration_contacts c ON c.account_id=a.id WHERE a.id=201`).
		Scan(&gName, &gLegacy, &gReg); err != nil || gName != "Siti Baru" || gLegacy.Valid || gReg != "+6281234567890" {
		t.Fatalf("saved Google profile name=%q legacy=%v reg=%q err=%v", gName, gLegacy, gReg, err)
	}
	// Repeat submission after profile is complete is rejected.
	expectNotice(t, gb.form("/masuk/profil", url.Values{"customer_name": {"Other"}, "registration_phone": {"081299999999"}, "next": {"/orders"}}), "session")

	// Subsequent Google sign-in goes straight to next without prompting.
	gb2 := browser()
	gb2.loginPage("/orders")
	qg2 := g.start(gb2, "signin", "/orders", "legacy-google-no-phone")
	expectRedirect(t, gb2.request(http.MethodGet, callbackPath(qg2), nil), "/orders")

	// Facebook returning customer missing phone/WA follows the same /masuk/profil flow.
	fbb := browser()
	fbb.loginPage("/pesan")
	fb.userID, fb.meID = "legacy-fb-no-phone", "legacy-fb-no-phone"
	qf := fb.start(fbb, "signin", "/pesan")
	expectRedirect(t, fbb.request(http.MethodGet, fbCallbackPath(qf), nil), "/masuk/profil?next=%2Fpesan")
	fbPage := fbb.request(http.MethodGet, "/masuk/profil?next=%2Fpesan", nil)
	accessCode(t, fbPage, 200, `value="Budi Facebook"`)
	expectRedirect(t, fbb.form("/masuk/profil", url.Values{"customer_name": {"Budi Facebook"}, "registration_phone": {"+6285211112222"}, "next": {"/pesan"}}), "/pesan")

	fbb2 := browser()
	fbb2.loginPage("/pesan")
	qf2 := fb.start(fbb2, "signin", "/pesan")
	expectRedirect(t, fbb2.request(http.MethodGet, fbCallbackPath(qf2), nil), "/pesan")

	// Owner Google sign-in is never redirected to /masuk/profil.
	owner := browser()
	expectRedirect(t, accessGoogle(owner, g, "signin", "owner-sub", fixtureOwner, "", true), "/admin")
}

func TestSocialRegistrationRollsBackWhenSessionFails(t *testing.T) {
	for _, provider := range []string{"google", "facebook"} {
		t.Run(provider, func(t *testing.T) {
			g := newMockGoogle(t, "https://mock-google.invalid/auth")
			fb := newMockFacebook(t, testOrigin)
			store, browser := authFixtureWithFacebook(t, g.googleProvider, fb.facebookProvider, "")
			b := browser()
			b.loginPage(testNext)
			var path string
			if provider == "google" {
				q := g.start(b, "register", testNext, "rollback-google")
				expectRedirect(t, b.request(http.MethodGet, callbackPath(q), nil), "/masuk/google/nama")
				path = "/masuk/google/nama"
			} else {
				fb.userID, fb.meID = "rollback-fb", "rollback-fb"
				q := fb.start(b, "register", testNext)
				expectRedirect(t, b.request(http.MethodGet, fbCallbackPath(q), nil), "/masuk/facebook/nama")
				path = "/masuk/facebook/nama"
			}
			if _, err := store.Exec(`CREATE TRIGGER reject_social_session BEFORE INSERT ON sessions BEGIN SELECT RAISE(ABORT,'fixture'); END`); err != nil {
				t.Fatal(err)
			}
			res := b.form(path, url.Values{"customer_name": {"Gagal Sesi"}, "registration_phone": {"08123456789"}})
			if res.Code != http.StatusServiceUnavailable || b.cookies[sessionCookie] != nil {
				t.Fatalf("expected 503 without session, got %d", res.Code)
			}
			var count int
			err := store.QueryRow(`SELECT (SELECT count(*) FROM accounts) + (SELECT count(*) FROM registration_contacts) +
				(SELECT count(*) FROM google_identities) + (SELECT count(*) FROM facebook_identities) +
				(SELECT count(*) FROM sessions)`).Scan(&count)
			if err != nil || count != 0 {
				t.Fatalf("failed %s registration left %d rows: %v", provider, count, err)
			}
		})
	}
}
