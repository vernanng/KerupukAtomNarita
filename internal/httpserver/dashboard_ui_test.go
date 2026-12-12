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
		`class="dashboard"`, `href="/#produk">Lanjutkan`, `href="/orders"`,
		"Belum ada pesanan.", "Email terhubung", `action="/keluar"`, "</main>",
	} {
		accessCode(t, page, 200, want)
	}
	if strings.Contains(page.Body.String(), "/bon") || strings.Contains(page.Body.String(), "Tambahkan email") || strings.Contains(page.Body.String(), "Coba lagi") {
		t.Error("linked email or empty order state has an incorrect action")
	}
	legacy := browser()
	legacySession(t, store, legacy, 91, "customer")
	link := legacy.request("GET", "/masuk?mode=link", nil)
	accessCode(t, link, 200, `action="/masuk/nama"`)
	accessCode(t, link, 200, `name="mode" value="link"`)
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
	accessCode(t, b.request("GET", "/orders", nil), 200, "Pesanan #11")
	accessExec(t, store, "ALTER TABLE orders RENAME TO unavailable_orders")
	failed := b.loginPage("/")
	accessCode(t, failed, 200, "Coba lagi")
	accessCode(t, failed, 200, `action="/keluar"`)
	if strings.Contains(failed.Body.String(), "Belum ada pesanan.") {
		t.Error("read failure displayed an empty history")
	}
}
