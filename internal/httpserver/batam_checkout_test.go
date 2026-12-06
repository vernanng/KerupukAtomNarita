package httpserver

import (
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"
)

func TestBatamCheckout(t *testing.T) {
	t.Setenv("XENDIT_SECRET_KEY", "fixture-only")
	t.Setenv("XENDIT_WEBHOOK_TOKEN", "fixture-token")
	t.Setenv("XENDIT_BUSINESS_ID", "fixture-merchant")
	t.Setenv("NARITA_PUBLIC_URL", "https://shop.example")
	t.Setenv("NARITA_XENDIT_CALLBACK_READY", "true")
	store, browser := authFixture(t, nil)
	guest, customer := browser(), browser()
	legacySession(t, store, customer, 1, "customer")
	if _, err := store.Exec(`
		UPDATE online_stock SET kg=50;
		INSERT INTO delivery_quotes(id,account_id,cart,method,address,subtotal,shipping_fee,total_kg,created_at)
		VALUES('old-weight',1,'bulat=21','batam','Batam Kota',1680000,50000,21,unixepoch()),
		      ('old-fee',1,'bulat=40','batam','Batam Kota',3200000,50000,40,unixepoch()),
		      ('old-ordered',1,'bulat=21','batam','Batam Kota',1680000,50000,21,unixepoch());
		INSERT INTO orders(id,account_id,method,address,subtotal,shipping_fee,total,total_kg,created_at,expires_at,request_key,status)
		VALUES(1,1,'batam','Batam Kota',1680000,50000,1730000,21,1000,1900,'old-ordered','paid');
	`); err != nil {
		t.Fatal(err)
	}

	const formPath = "/checkout/quotes"
	const reserveButton = "Buat pesanan</button>"
	const unavailable = "Pengiriman ke Batam belum tersedia untuk keranjang ini."
	const rule = "Ongkir Batam Rp 40.000 per 20 kg. Total berat semua varian di keranjang harus tepat 20 kg, 40 kg, 60 kg, dan seterusnya."
	keyPattern := regexp.MustCompile(`name="key" value="([a-f0-9]{32})"`)
	makeForm := func(b *authBrowser, selection string) url.Values {
		t.Helper()
		page := b.request("GET", "/pesan/checkout?"+selection, nil)
		accessCode(t, page, 200, rule)
		key := keyPattern.FindStringSubmatch(page.Body.String())
		if len(key) != 2 {
			t.Fatal("delivery form is missing its quote key")
		}
		form, err := url.ParseQuery(selection)
		if err != nil {
			t.Fatal(err)
		}
		form.Set("key", key[1])
		form.Set("method", "batam")
		form.Set("address", "Batam Kota")
		form.Set("guest_name", "Tamu Contoh")
		form.Set("contact_phone", "081234567890")
		form.Set("total", "1")
		return form
	}
	for _, b := range []*authBrowser{guest, customer} {
		for _, kg := range []int{1, 10, 19, 21, 39} {
			selection := fmt.Sprintf("bulat=%d", kg)
			page := b.request("GET", "/pesan/checkout?"+selection, nil)
			accessCode(t, page, 200, unavailable)
			if strings.Contains(page.Body.String(), `value="batam"`) {
				t.Errorf("Batam offered at %d kg", kg)
			}
			accessCode(t, b.request("POST", formPath, makeForm(b, selection)), 400, batamDeliveryError)
		}
		accessCode(t, b.request("GET", "/pesan/checkout?bulat=20", nil), 200, "Antar ke alamat di Batam · Rp 40.000")
		accessCode(t, b.request("GET", "/pesan/checkout?bulat=40", nil), 200, "Antar ke alamat di Batam · Rp 80.000")
	}
	empty := guest.request("GET", "/pesan/checkout", nil)
	accessCode(t, empty, 400, rule)
	if batamShippingFee(0) != 0 {
		t.Fatal("an empty cart qualified for Batam")
	}

	for _, old := range []struct{ key, issue string }{
		{"old-weight", batamDeliveryError},
		{"old-fee", "Ongkir Batam pada tinjauan ini sudah tidak berlaku."},
	} {
		path := formPath + "/" + old.key
		review := customer.request("GET", path, nil)
		accessCode(t, review, 200, old.issue)
		accessCode(t, review, 200, "Nomor WhatsApp (wajib)")
		if strings.Contains(review.Body.String(), reserveButton) {
			t.Errorf("outdated quote %s offered order creation", old.key)
		}
		expectRedirect(t, customer.request("POST", path+"/reserve", nil), path)
	}
	accessCode(t, customer.request("GET", formPath+"/old-weight?ubah=1", nil), 200, `value="pickup" required checked`)
	accessCode(t, customer.request("GET", formPath+"/old-fee?ubah=1", nil), 200, "Antar ke alamat di Batam · Rp 80.000")
	expectRedirect(t, customer.request("POST", formPath+"/old-ordered/reserve", nil), "/orders/1")
	accessCode(t, customer.request("GET", "/orders/1", nil), 200, "Rp 1.730.000")

	form := makeForm(guest, "bulat=10&panjang=10&warna-warni-bulat=10&warna-warni-panjang=10")
	quote := formPath + "/" + form.Get("key")
	form.Set("shipping_fee", "1")
	accessCode(t, guest.request("POST", formPath, form), 400, "Periksa kembali jumlah pesanan.")
	form.Del("shipping_fee")
	expectRedirect(t, guest.request("POST", formPath, form), quote)
	review := guest.request("GET", quote, nil)
	accessCode(t, review, 200, "Rp 3.280.000")
	accessCode(t, review, 200, reserveButton)
	accessCode(t, guest.request("POST", quote+"/reserve", url.Values{"shipping_fee": {"1"}}), 400, invalidVariant)
	expectRedirect(t, guest.request("POST", quote+"/reserve", nil), "/orders/2")
	expectRedirect(t, guest.request("POST", quote+"/reserve", nil), "/orders/2")
	accessCode(t, guest.request(http.MethodGet, "/orders/2", nil), 200, "Rp 3.280.000")
	accessCode(t, customer.request(http.MethodGet, "/orders/2", nil), 404, "")

	for _, check := range []struct {
		query string
		want  int
	}{
		{"SELECT COUNT(*) FROM delivery_quotes", 4},
		{"SELECT shipping_fee FROM delivery_quotes WHERE guest_browser_hash IS NOT NULL", 80_000},
		{"SELECT COUNT(*) FROM orders", 2},
		{"SELECT shipping_fee FROM orders WHERE id=1", 50_000},
		{"SELECT total FROM orders WHERE id=1", 1_730_000},
		{"SELECT subtotal FROM orders WHERE id=2", 4 * 10 * 80_000},
		{"SELECT shipping_fee FROM orders WHERE id=2", 2 * 40_000},
		{"SELECT total FROM orders WHERE id=2 AND method='batam' AND account_id IS NULL", 4*10*80_000 + 2*40_000},
		{"SELECT COUNT(*) FROM order_lines WHERE order_id=2 AND kg=10 AND unit_price=80000", 4},
		{"SELECT COUNT(*) FROM online_stock WHERE kg=40", 4},
	} {
		var got int
		if err := store.QueryRow(check.query).Scan(&got); err != nil || got != check.want {
			t.Errorf("%s = %d, want %d (%v)", check.query, got, check.want, err)
		}
	}
}
