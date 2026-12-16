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
		`class="dashboard customer-desk"`, `href="/#produk">Lanjutkan`, `href="/orders"`,
		"Belum ada pesanan.", "Email terhubung", `action="/keluar"`, "</main>",
		`class="customer-filter du-tabs du-tabs-box"`, `class="du-tab du-tab-active"`,
		`<footer class="dashboard-footer">`, `href="/policies/contact-information"`, `href="/policies/shipping-policy"`,
		`href="/policies/refund-policy"`, `href="/policies/privacy-policy"`,
	} {
		accessCode(t, page, 200, want)
	}
	if strings.Index(page.Body.String(), "</main>") >= strings.Index(page.Body.String(), `<footer class="dashboard-footer">`) {
		t.Error("dashboard footer does not appear after </main>")
	}
	if strings.Contains(page.Body.String(), "/bon") || strings.Contains(page.Body.String(), "Tambahkan email") || strings.Contains(page.Body.String(), "Coba lagi") {
		t.Error("linked email or empty order state has an incorrect action")
	}
	for _, selfNext := range []string{"/", "/masuk"} {
		selfPage := b.loginPage(selfNext)
		accessCode(t, selfPage, 200, `<a class="customer-hero-action du-btn" href="/#produk">Belanja `)
		if strings.Contains(selfPage.Body.String(), `<a class="customer-hero-action du-btn" href="/masuk"`) {
			t.Fatalf("dashboard primary action self-looped for next=%q", selfNext)
		}
	}
	legacy := browser()
	legacySession(t, store, legacy, 91, "customer")
	link := legacy.request("GET", "/masuk?mode=link", nil)
	accessCode(t, link, 200, `action="/masuk/nama"`)
	accessCode(t, link, 200, `name="mode" value="link"`)
	badLink := legacy.form("/masuk/email", emailForm("link", "legacy@example.test", "short"))
	accessCode(t, badLink, 400, `id="auth-alert"`)
	accessCode(t, badLink, 400, `aria-invalid="true" aria-describedby="auth-alert password-hint"`)
}

func TestCustomerDashboardOrderScopeAndFailure(t *testing.T) {
	store, browser := authFixture(t, nil)
	b := browser()
	legacySession(t, store, b, 91, "customer")
	accessExec(t, store, `INSERT INTO accounts(id) VALUES(92);
		INSERT INTO orders(id,account_id,method,address,subtotal,shipping_fee,total,total_kg,created_at,expires_at,request_key,status)
		VALUES (11,91,'pickup','',80000,0,80000,1,1000,1900,'a','paid'),
		(12,91,'pickup','',80000,0,80000,1,1000,1900,'b','paid'),
		(13,91,'pickup','',80000,0,80000,1,1000,1900,'c','paid'),
		(14,91,'pickup','',160000,0,160000,2,1000,1900,'d','pending'),
		(15,92,'pickup','',80000,0,80000,1,1000,1900,'e','paid')`)
	page := b.loginPage("/")
	accessCode(t, page, 200, "Waktu pembayaran habis")
	accessCode(t, page, 200, "Rp 160.000")
	accessCode(t, page, 200, "Ambil di toko Narita, Moro")
	body := page.Body.String()
	if page.Header().Get("Cache-Control") != "no-store" || strings.Count(body, `href="/orders/`) != 3 ||
		!strings.Contains(body, "Pesanan #12") || strings.Contains(body, "Pesanan #15") ||
		strings.Index(body, "Pesanan #14") >= strings.Index(body, "Pesanan #13") ||
		strings.Index(body, "Pesanan #13") >= strings.Index(body, "Pesanan #12") {
		t.Fatal("expected private recent orders 14, 13, 12 in descending order")
	}
	var status string
	if err := store.QueryRow("SELECT status FROM orders WHERE id=14").Scan(&status); err != nil || status != "pending" {
		t.Fatalf("dashboard changed order status to %q or read failed: %v", status, err)
	}
	history := b.request("GET", "/orders", nil)
	accessCode(t, history, 200, "Pesanan #11")
	accessCode(t, history, 200, `class="customer-order-row" href="/orders/11"`)
	accessCode(t, history, 200, `class="desk-pill du-badge" data-status="paid">Lunas`)
	if strings.Contains(history.Body.String(), "Pesanan #15") {
		t.Error("history exposed another account's order")
	}
	accessExec(t, store, "ALTER TABLE orders RENAME TO unavailable_orders")
	failed := b.loginPage("/")
	accessCode(t, failed, 200, "Coba lagi")
	accessCode(t, failed, 200, `action="/keluar"`)
	if strings.Contains(failed.Body.String(), "Belum ada pesanan.") {
		t.Error("read failure displayed an empty history")
	}
}

func TestDashboardFilterNavigation(t *testing.T) {
	g := newMockGoogle(t, "https://mock-google.invalid/auth")
	store, browser := authFixtureWithOwner(t, g.googleProvider, fixtureOwner)
	owner, customer := browser(), browser()
	expectRedirect(t, accessGoogle(owner, g, "signin", "owner-sub", fixtureOwner, "", true), "/admin")
	legacySession(t, store, customer, 102, "customer")
	accessExec(t, store, `INSERT INTO orders(id,account_id,method,address,subtotal,shipping_fee,total,total_kg,created_at,expires_at,request_key,status)
	VALUES (91,102,'pickup','',80000,0,80000,1,1000,1900,'pick','paid');
	INSERT INTO order_lines(order_id,variant,kg,unit_price) VALUES(91,'bulat',1,80000)`)
	page := owner.request("GET", "/admin?view=shipping", nil)
	accessCode(t, page, 200, "No orders in this view.")
	accessCode(t, page, 200, `href="/admin?view=shipping" aria-current="page"`)
	accessCode(t, owner.request("GET", "/admin?view=pickup", nil), 200, "Bulat 1 kg")
	accessCode(t, customer.request("GET", "/admin?view=pickup", nil), 403, "pemilik")
	empty := customer.request("GET", "/masuk?view=unpaid&next=%2Fpesan", nil)
	accessCode(t, empty, 200, "Tidak ada pesanan yang perlu dibayar.")
	accessCode(t, empty, 200, `href="/masuk?next=%2Fpesan"`)
	accessCode(t, customer.request("GET", "/masuk?view=shipping", nil), 200, "Pesanan #91")
}
