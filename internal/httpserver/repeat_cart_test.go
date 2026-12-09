package httpserver

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestRepeatGuestCart(t *testing.T) {
	configureDokuCheckoutFixture(t)
	store, newBrowser := authFixture(t, nil)
	guest := newBrowser()
	edit := func(action string, extra url.Values) *httptest.ResponseRecorder {
		if extra == nil {
			extra = url.Values{}
		}
		extra.Set("action", action)
		extra.Set("account", "0")
		return guest.request("POST", "/pesan/keranjang", extra)
	}
	edit("panjang:5", nil)
	edit("panjang:-5", nil)
	edit("panjang:5", nil)
	edit("panjang:5", nil)
	accessCode(t, guest.request("GET", "/pesan", nil), 200, `<output aria-label="Jumlah Panjang">10 kg</output>`)
	picker := guest.request("GET", "/pesan", nil).Body.String()
	if strings.Contains(picker, "Keranjang tersimpan") || strings.Count(picker, ">Lihat keranjang<") != 1 {
		t.Fatal("product picker should show only the bottom view-cart action")
	}
	other := newBrowser()
	accessCode(t, other.request("GET", "/pesan", nil), 200, `<output aria-label="Jumlah Panjang">0 kg</output>`)
	secret := guest.cookies[guestCheckoutCookie].Value
	if _, err := store.Exec(`INSERT INTO orders(guest_browser_hash,guest_name,contact_phone,method,address,subtotal,shipping_fee,total,total_kg,created_at,expires_at,request_key)
 VALUES(?,'Tamu','081234567890','pickup','',560000,0,560000,7,100,190,'repeat-test')`, hash(secret)); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Exec("INSERT INTO order_lines VALUES(1,'panjang',7,80000)"); err != nil {
		t.Fatal(err)
	}
	form := url.Values{"order": {"1"}}
	accessCode(t, edit("pay", form), 200, "Waktu pembayaran sudah habis")
	accessCode(t, guest.request("GET", "/pesan", nil), 200, `<output aria-label="Jumlah Panjang">10 kg</output>`)
	form.Set("expected", "panjang=10")
	expectRedirect(t, edit("merge", form), "/pesan/keranjang")
	accessCode(t, edit("merge", form), 409, "Keranjang berubah")
	accessCode(t, guest.request("GET", "/pesan", nil), 200, `<output aria-label="Jumlah Panjang">17 kg</output>`)
	edit("fresh", nil)
	expectRedirect(t, edit("repeat", form), "/pesan/keranjang")
	if _, err := store.Exec("UPDATE online_stock SET kg=4 WHERE variant='panjang'"); err != nil {
		t.Fatal(err)
	}
	t.Setenv("NARITA_PREORDER_WHATSAPP", "+6281234567890")
	cart := guest.request("GET", "/pesan/keranjang", nil)
	accessCode(t, cart, 200, "Pakai 4 kg · Rp 320.000")
	accessCode(t, cart, 200, "Tanya 7 kg via WhatsApp")
	if _, err := store.Exec("UPDATE online_stock SET kg=6 WHERE variant='panjang'"); err != nil {
		t.Fatal(err)
	}
	edit("panjang:available:4", nil)
	accessCode(t, guest.request("GET", "/pesan", nil), 200, `<output aria-label="Jumlah Panjang">4 kg</output>`)
	var orders, available int
	if err := store.QueryRow("SELECT (SELECT count(*) FROM orders),kg FROM online_stock WHERE variant='panjang'").Scan(&orders, &available); err != nil || orders != 1 || available != 6 {
		t.Fatalf("orders=%d stock=%d err=%v", orders, available, err)
	}
	legacySession(t, store, guest, 17, "customer")
	signed := func(action string) *httptest.ResponseRecorder {
		return guest.request(http.MethodPost, "/pesan/keranjang", url.Values{"account": {"17"}, "action": {action}})
	}
	if strings.Contains(guest.request("GET", "/pesan", nil).Body.String(), "Pesanan terakhir") {
		t.Fatal("guest order shown to account")
	}
	signed("skip")
	delete(guest.cookies, sessionCookie)
	accessCode(t, guest.request("GET", "/pesan", nil), 200, "Lanjutkan keranjang tamu")
	// Restore the existing account session, then force a write failure after the guest deletion.
	signedBrowser := newBrowser()
	legacySession(t, store, signedBrowser, 18, "customer")
	guest.cookies[sessionCookie] = signedBrowser.cookies[sessionCookie]
	transfer := func() *httptest.ResponseRecorder {
		return guest.request("POST", "/pesan/keranjang", url.Values{"account": {"18"}, "action": {"import"}})
	}
	if _, err := store.Exec("CREATE TRIGGER reject_cart BEFORE INSERT ON saved_carts WHEN NEW.owner='a18' BEGIN SELECT RAISE(ABORT,'test'); END"); err != nil {
		t.Fatal(err)
	}
	if transfer().Code < 400 {
		t.Fatal("transfer unexpectedly succeeded")
	}
	if _, err := store.Exec("DROP TRIGGER reject_cart"); err != nil {
		t.Fatal(err)
	}
	transfer()
	transfer()
	accessCode(t, guest.request("GET", "/pesan", nil), 200, `<output aria-label="Jumlah Panjang">4 kg</output>`)
	delete(guest.cookies, sessionCookie)
	accessCode(t, guest.request("GET", "/pesan", nil), 200, `<output aria-label="Jumlah Panjang">0 kg</output>`)
}
