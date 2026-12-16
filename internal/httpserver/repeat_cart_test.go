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
	accessCode(t, guest.request("GET", "/pesan", nil), 200, `name="panjang" value="10"`)
	picker := guest.request("GET", "/pesan", nil).Body.String()
	if strings.Contains(picker, "Keranjang tersimpan") || strings.Count(picker, ">Lihat keranjang<") != 1 {
		t.Fatal("product picker should show only the bottom view-cart action")
	}
	other := newBrowser()
	accessCode(t, other.request("GET", "/pesan", nil), 200, `name="panjang" value="0"`)
	secret := guest.cookies[guestCheckoutCookie].Value
	if _, err := store.Exec(`INSERT INTO orders(guest_browser_hash,guest_name,contact_phone,method,address,subtotal,shipping_fee,total,total_kg,created_at,expires_at,request_key)
 VALUES(?,'Tamu','081234567890','pickup','',560000,0,560000,7,100,190,'repeat-test')`, hash(secret)); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Exec("INSERT INTO order_lines(order_id,variant,kg,unit_price) VALUES(1,'panjang',7,80000)"); err != nil {
		t.Fatal(err)
	}
	form := url.Values{"order": {"1"}}
	accessCode(t, edit("pay", form), 200, "Waktu pembayaran sudah habis")
	accessCode(t, guest.request("GET", "/pesan", nil), 200, `name="panjang" value="10"`)
	form.Set("expected", "panjang=10")
	expectRedirect(t, edit("merge", form), "/pesan/keranjang")
	accessCode(t, edit("merge", form), 409, "Keranjang berubah")
	accessCode(t, guest.request("GET", "/pesan", nil), 200, `name="panjang" value="17"`)
	edit("fresh", nil)
	expectRedirect(t, edit("repeat", form), "/pesan/keranjang")
	if _, err := store.Exec("UPDATE online_stock SET kg=4 WHERE variant='panjang'"); err != nil {
		t.Fatal(err)
	}
	t.Setenv("NARITA_PREORDER_WHATSAPP", "+6281234567890")
	cart := guest.request("GET", "/pesan/keranjang", nil)
	accessCode(t, cart, 200, "Pakai 4 kg · Rp 480.000")
	accessCode(t, cart, 200, "Tanya 7 kg via WhatsApp")
	if _, err := store.Exec("UPDATE online_stock SET kg=6 WHERE variant='panjang'"); err != nil {
		t.Fatal(err)
	}
	edit("panjang:available:4000", nil)
	accessCode(t, guest.request("GET", "/pesan", nil), 200, `name="panjang" value="4"`)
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
	accessCode(t, guest.request("GET", "/pesan", nil), 200, `name="panjang" value="4"`)
	delete(guest.cookies, sessionCookie)
	accessCode(t, guest.request("GET", "/pesan", nil), 200, `name="panjang" value="0"`)
}

func TestCartOneKgAdjustmentsAndLowStockPicker(t *testing.T) {
	configureDokuCheckoutFixture(t)
	store, newBrowser := authFixture(t, nil)
	guest := newBrowser()
	if _, err := store.Exec(`
		UPDATE online_stock SET kg=3 WHERE variant='bulat';
		UPDATE online_stock SET kg=20 WHERE variant='panjang';
		UPDATE online_stock SET kg=0 WHERE variant='warna-warna-bulat';
	`); err != nil {
		t.Fatal(err)
	}

	picker := guest.request("GET", "/pesan", nil)
	accessCode(t, picker, 200, `value="bulat:1" aria-label="+1 × 1 kg Bulat" >+1</button>`)
	accessCode(t, picker, 200, `value="panjang:1" aria-label="+1 × 1 kg Panjang" >+1</button>`)
	accessCode(t, picker, 200, `value="warna-warni-bulat:1" aria-label="+1 × 1 kg Warna Warni Bulat" disabled`)
	accessCode(t, picker, 200, `step="1" required name="panjang"`)

	// Increment by 1 kg on /pesan, then verify -1 kg is available when 0 < Kg < 5.
	edit := func(step, action string, base string) *httptest.ResponseRecorder {
		form := url.Values{"account": {"0"}, "step": {step}, "action": {action}}
		if base != "" {
			form.Set("base", base)
		}
		return guest.request("POST", "/pesan/keranjang", form)
	}
	expectRedirect(t, edit("shop", "bulat:1", ""), "/pesan#product-bulat")
	shopOne := guest.request("GET", "/pesan", nil)
	accessCode(t, shopOne, 200, `name="bulat" value="1"`)
	accessCode(t, shopOne, 200, `value="bulat:-1" aria-label="Kurangi 1 × 1 kg Bulat" >−1</button>`)

	// On /pesan/keranjang, both ±1 kg and ±5 kg buttons are rendered for every item.
	cartPage := guest.request("GET", "/pesan/keranjang?bulat=2&panjang=1", nil)
	for _, want := range []string{
		`value="bulat:-5"`, `value="bulat:-1"`, `value="bulat:1"`, `value="bulat:5"`,
		`value="panjang:-5"`, `value="panjang:-1"`, `value="panjang:1"`, `value="panjang:5"`,
	} {
		accessCode(t, cartPage, 200, want)
	}
	expectRedirect(t, edit("cart", "bulat:-1", "bulat=2&panjang=1"), "/pesan/keranjang#product-bulat")
	accessCode(t, guest.request("GET", "/pesan/keranjang", nil), 200, `name="bulat" value="1"`)
	expectRedirect(t, edit("cart", "bulat:1", ""), "/pesan/keranjang#product-bulat")
	accessCode(t, guest.request("GET", "/pesan/keranjang", nil), 200, `name="bulat" value="2"`)

	// Shortage on /pesan/keranjang shows clear guidance in summary card.
	shortCart := guest.request("GET", "/pesan/keranjang?bulat=5", nil)
	accessCode(t, shortCart, 200, `<p class="checkout-empty-note">Sesuaikan jumlah yang melebihi stok untuk melanjutkan ke pengiriman.</p>`)

	// GuestDraft and ResumeGuest prompts are wrapped in .basket-recovery cards.
	customer := newBrowser()
	legacySession(t, store, customer, 99, "customer")
	customer.cookies[guestCheckoutCookie] = guest.cookies[guestCheckoutCookie]
	accessCode(t, customer.request("GET", "/pesan", nil), 200, `<section class="basket-recovery"><p>Tambahkan 3 kg dari keranjang tamu ke akun ini?</p>`)
	customer.request("POST", "/pesan/keranjang", url.Values{"account": {"99"}, "action": {"skip"}})
	delete(customer.cookies, sessionCookie)
	accessCode(t, customer.request("GET", "/pesan", nil), 200, `<section class="basket-recovery"><p>Keranjang tamu tersimpan tersedia untuk dilanjutkan.</p>`)
}

func TestManualCartQuantity(t *testing.T) {
	store, browser := authFixture(t, nil)
	b := browser()
	accessExec(t, store, "UPDATE online_stock SET kg=20")
	form := url.Values{"account": {"0"}, "step": {"shop"}, "action": {"bulat:1"}, "bulat": {"6"}, "panjang": {"2"}}
	post := func() *httptest.ResponseRecorder { return b.request("POST", "/pesan/keranjang", form) }
	expectRedirect(t, post(), "/pesan#product-bulat")
	form.Set("original", "")
	accessCode(t, post(), 409, "Keranjang berubah")
	form.Set("original", "bulat=7&panjang=2")
	form.Set("bulat", "1.5")
	accessCode(t, post(), 400, "kemasan bulat")
	accessCode(t, b.request("GET", "/pesan/keranjang", nil), 200, "Rp 1.080.000")
	form.Set("bulat", "8")
	form.Set("action", "delivery")
	expectRedirect(t, post(), "/pesan/checkout?bulat=8&panjang=2")
	form.Set("original", "bulat=8&panjang=2")
	form.Set("bulat", "21")
	expectRedirect(t, post(), "/pesan/keranjang")
}
