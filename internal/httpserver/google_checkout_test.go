package httpserver

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
)

func TestCheckoutGoogleCustomerResumesCartWithoutClaimingAccess(t *testing.T) {
	g := newMockGoogle(t, "https://mock-google.invalid/auth")
	store, browser := authFixtureWithOwner(t, g.googleProvider, fixtureOwner)
	const cart = "/pesan/checkout?bulat=2&panjang=1"
	guest := browser()
	accessExec(t, store, "INSERT INTO staff_access(email) VALUES(?)", fixtureStaff)
	start := func(b *authBrowser, subject string) url.Values {
		t.Helper()
		page := b.request("GET", cart, nil)
		accessCode(t, page, 200, "Ringkasan pesanan")
		if strings.Contains(page.Body.String(), "Masuk atau daftar (opsional)") || strings.Contains(page.Body.String(), "Lanjutkan dengan Google") {
			t.Fatal("delivery still shows the inline sign-in section")
		}
		for _, want := range []string{`href="/masuk?next=`, `class="button checkout-secondary" href="/pesan/keranjang?bulat=2&amp;panjang=1">Kembali ke keranjang</a>`, "Rp 240.000"} {
			if !strings.Contains(page.Body.String(), want) {
				t.Fatalf("missing checkout entry %q", want)
			}
		}
		cookie := b.cookies[checkoutGoogleCookie]
		if cookie == nil || !cookie.HttpOnly || cookie.Path != "/" {
			t.Fatal("missing checkout form binding")
		}
		rec := b.request("POST", checkoutGooglePath, url.Values{"form_token": {cookie.Value}, "next": {cart}, "intent": {"signin"}})
		dest, err := url.Parse(rec.Header().Get("Location"))
		if rec.Code != 303 || err != nil || dest.Host != "mock-google.invalid" || dest.Query().Get("code_challenge_method") != "S256" {
			t.Fatal("one checkout submission did not start the Google authorization flow")
		}
		q := dest.Query()
		g.approve(q, subject)
		return q
	}
	q := start(guest, "new-checkout-customer")
	g.claims["email"] = fixtureOwner
	g.claims["email_verified"] = true
	completeNewGoogleCustomer(t, guest, q, cart)
	id := wantRole(t, guest, store, "customer")
	second := browser()
	q = start(second, "new-checkout-customer")
	g.claims["email"] = fixtureStaff
	g.claims["hd"] = "workspace.example"
	expectRedirect(t, second.request("GET", callbackPath(q), nil), cart)
	if wantRole(t, second, store, "customer") != id {
		t.Fatal("repeat sign-in changed the customer account")
	}
	other := browser()
	q = start(other, "invited-mailbox-at-checkout")
	g.claims["email"], g.claims["hd"] = fixtureStaff, "workspace.example"
	completeNewGoogleCustomer(t, other, q, cart)
	wantRole(t, other, store, "customer")
	var privileges int
	err := store.QueryRow(`SELECT (SELECT COUNT(*) FROM owner_access)+(SELECT COUNT(*) FROM staff_access WHERE account_id IS NOT NULL)
		+(SELECT COUNT(*) FROM managed_access_sessions)`).Scan(&privileges)
	if err != nil || privileges != 0 {
		t.Fatalf("checkout claimed a managed grant: %d %v", privileges, err)
	}

	resume := func(b *authBrowser, path, notice string) {
		t.Helper()
		res := b.request("GET", path, nil)
		expectNotice(t, res, notice)
		location, _ := url.Parse(res.Header().Get("Location"))
		if location.Query().Get("next") != cart {
			t.Fatal("sign-in interruption lost the cart")
		}
	}
	cancel := browser()
	q = start(cancel, "canceled")
	resume(cancel, googleCallback+"?state=invalid&next=https%3A%2F%2Fexample.invalid", "expired")
	resume(cancel, googleCallback+"?state="+url.QueryEscape(q.Get("state"))+"&error=access_denied", "canceled")
	wantRole(t, cancel, store, "")
	expired := browser()
	q = start(expired, "expired")
	delete(expired.cookies, googleFlowCookie)
	resume(expired, callbackPath(q), "expired")
	wantRole(t, expired, store, "")

	absent := browser()
	q = start(absent, "unavailable")
	disabled, err := newServer(store, nil, fixtureOwner)
	if err != nil {
		t.Fatal(err)
	}
	absent.handler = disabled
	resume(absent, callbackPath(q), "google-unavailable")
	if res := absent.request("POST", checkoutGooglePath, url.Values{"form_token": {absent.cookies[checkoutGoogleCookie].Value}, "next": {cart}}); res.Code != 303 || !strings.Contains(res.Header().Get("Location"), url.QueryEscape(cart)) {
		t.Fatal("unavailable OAuth start did not return to email and the saved cart")
	}
	accessCode(t, absent.request("GET", cart, nil), 200, "Kembali ke keranjang")
	wantRole(t, absent, store, "")

	password := browser()
	password.loginPage(cart)
	registration := registrationForm("shopper@gmail.com", samplePassword)
	registration.Set("next", cart)
	expectRedirect(t, password.form("/masuk/email", registration), cart)
	original := wantRole(t, password, store, "customer")
	colliding := browser()
	q = start(colliding, "existing-email")
	g.claims["email"] = "shopper@gmail.com"
	resume(colliding, callbackPath(q), "email-linked")
	wantRole(t, colliding, store, "")
	linked := browser()
	linked.loginPage(cart)
	form := emailForm("signin", "shopper@gmail.com", samplePassword)
	form.Set("next", cart)
	expectRedirect(t, linked.form("/masuk/email", form), cart)
	linked.loginPage(cart)
	q = g.start(linked, "link", cart, "existing-email")
	g.claims["email"] = "shopper@gmail.com"
	resume(linked, callbackPath(q), "linked")
	after := browser()
	q = start(after, "existing-email")
	g.claims["email"] = "shopper@gmail.com"
	expectRedirect(t, after.request("GET", callbackPath(q), nil), cart)
	if wantRole(t, after, store, "customer") != original {
		t.Fatal("explicit link did not retain the original email account")
	}
	if res := after.request(http.MethodGet, "/admin/buku/jurnal", nil); res.Code != 403 {
		t.Fatal("customer reached owner journal")
	}
}
