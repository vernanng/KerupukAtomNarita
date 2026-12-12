package httpserver

import (
	"strings"
	"testing"
)

func TestCustomerDashboardActions(t *testing.T) {
	store, browser := authFixture(t, nil)
	b := browser()
	b.loginPage(testNext)
	expectRedirect(t, b.form("/masuk/email", registrationForm("shopper@example.test", samplePassword)), testNext)
	page := b.loginPage(testNext)
	for _, want := range []string{
		`class="dashboard"`, `href="/#produk">Lanjutkan`, `href="/orders"`, `href="/bon"`,
		"Belum ada pesanan.", "Email terhubung", `action="/keluar"`, "</main>",
	} {
		accessCode(t, page, 200, want)
	}
	if strings.Contains(page.Body.String(), "Tambahkan email") || strings.Contains(page.Body.String(), "Coba lagi") {
		t.Error("linked email or empty order state has an incorrect action")
	}
	legacy := browser()
	legacySession(t, store, legacy, 91, "customer")
	link := legacy.request("GET", "/masuk?mode=link", nil)
	accessCode(t, link, 200, `action="/masuk/nama"`)
	accessCode(t, link, 200, `name="mode" value="link"`)
}
