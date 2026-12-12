package httpserver

import (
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
	accessCode(t, registrant.loginPage(testNext), 200, "Nama pelanggan: Dian O’Neil")

	legacy := browser()
	legacySession(t, store, legacy, 91, "customer")
	accessCode(t, legacy.loginPage("/orders"), 200, `action="/masuk/nama"`)
	name := url.Values{"customer_name": {"Rina Lama"}, "next": {"/orders"}, "account_id": {"1"}}
	accessCode(t, legacy.request(http.MethodPost, "/masuk/nama", name), 403, "Buka kembali")
	expectRedirect(t, legacy.form("/masuk/nama", name), "/masuk?next=%2Forders")
	accessCode(t, legacy.loginPage("/orders"), 200, "Nama pelanggan: Rina Lama")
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
	accessCode(t, namePage, 200, `<div class="auth-account-switch">`)
	accessCode(t, namePage, 200, `<a href="/masuk?next=%2F%23produk">Kembali ke halaman masuk</a>`)
	expectNotice(t, other.request(http.MethodGet, path, nil), "expired")
	accessCode(t, first.form(path, url.Values{"customer_name": {"  "}}), 400, "Masukkan nama yang valid")
	var count int
	if err := store.QueryRow(`SELECT (SELECT count(*) FROM accounts)+(SELECT count(*) FROM sessions)+
		(SELECT count(*) FROM google_identities)`).Scan(&count); err != nil || count != 0 {
		t.Fatalf("unnamed Google registration left identity or session rows: %d (%v)", count, err)
	}
	expectRedirect(t, first.form(path, url.Values{"customer_name": {"  M. Dwi  "}, "next": {"/different"}}), testNext)
	id := wantRole(t, first, store, "customer")
	accessCode(t, first.loginPage(testNext), 200, "Nama pelanggan: M. Dwi")
	other.cookies[googleRegistrationCookie] = ticket
	expectNotice(t, other.request(http.MethodGet, path, nil), "expired")
	other.loginPage(testNext)
	q = g.start(other, "signin", testNext, "name-subject")
	expectRedirect(t, other.request(http.MethodGet, callbackPath(q), nil), testNext)
	if wantRole(t, other, store, "customer") != id {
		t.Fatal("Google sign-in changed the named account")
	}
}
