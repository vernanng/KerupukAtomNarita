package httpserver

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"
)

func expectCheckoutPage(t *testing.T, w *httptest.ResponseRecorder, code int, values ...string) {
	t.Helper()
	if w.Code != code {
		t.Fatalf("HTTP %d, want %d: %s", w.Code, code, w.Body)
	}
	for _, value := range values {
		if !strings.Contains(w.Body.String(), value) {
			t.Fatalf("response did not contain %q: %s", value, w.Body)
		}
	}
}

func regionalForm(t *testing.T, shopper *authBrowser, quantities url.Values, method, address, payment string) url.Values {
	t.Helper()
	page := shopper.request("GET", "/pesan/checkout?"+quantities.Encode(), nil)
	expectCheckoutPage(t, page, http.StatusOK, "Lihat Pesanan")
	match := regexp.MustCompile(`name="key" value="([a-f0-9]{32})"`).FindStringSubmatch(page.Body.String())
	if len(match) != 2 {
		t.Fatal("missing quote key")
	}
	form := url.Values{"key": {match[1]}, "method": {method}, "address": {address}, "payment_method": {payment}, "contact_phone": {"081234567891"}}
	for variant, quantity := range quantities {
		form[variant] = quantity
	}
	return form
}

func TestRegionalCheckoutPersistsShipping(t *testing.T) {
	configureDokuCheckoutFixture(t)
	store, browser := authFixture(t, nil)
	shopper, staff := browser(), browser()
	legacySession(t, store, shopper, 1, "customer")
	legacySession(t, store, staff, 2, "owner")
	grantOwnerFixture(t, store, 2, staff.cookies[sessionCookie].Value)
	if _, err := store.Exec("UPDATE online_stock SET kg=200"); err != nil {
		t.Fatal(err)
	}

	for i, tc := range []struct {
		method, address, weight, label, displayTotal string
		subtotal, fee                                int
	}{
		{"karimun", "Pelabuhan tujuan uji", "18", "Ambil di pelabuhan tujuan, Kabupaten Karimun", "Rp 1.630.000", 1_600_000, 30_000},
		{"tanjung_batu", "", "38", "Ambil di pelabuhan Tanjung Batu", "Rp 3.240.000", 3_200_000, 40_000},
		{"batam", "Alamat lengkap uji", "38", "Antar ke alamat di Batam", "Rp 3.280.000", 3_200_000, 80_000},
	} {
		t.Run(tc.method, func(t *testing.T) {
			form := regionalForm(t, shopper, url.Values{"bulat": {tc.weight}, "panjang": {"2"}}, tc.method, tc.address, "online")
			form.Set("total", "1")
			quote := "/checkout/quotes/" + form.Get("key")
			expectRedirect(t, shopper.request("POST", "/checkout/quotes", form), quote)
			expectCheckoutPage(t, shopper.request("GET", quote, nil), http.StatusOK, tc.label, tc.displayTotal)
			order := fmt.Sprintf("/orders/%d", i+1)
			for range 2 {
				expectRedirect(t, shopper.request("POST", quote+"/reserve", nil), order)
			}
			expectCheckoutPage(t, shopper.request("GET", order, nil), http.StatusOK, tc.label, tc.displayTotal)
			var method, address, payment, status string
			var subtotal, weight, fee, total int
			err := store.QueryRow("SELECT method,address,payment_method,status,subtotal,total_kg,shipping_fee,total FROM orders WHERE id=?", i+1).
				Scan(&method, &address, &payment, &status, &subtotal, &weight, &fee, &total)
			if err != nil || method != tc.method || address != tc.address || payment != "online" || status != "pending" ||
				subtotal != tc.subtotal || weight != tc.subtotal/80_000 || fee != tc.fee || total != tc.subtotal+tc.fee {
				t.Fatalf("saved %q/%q/%q/%q at %d kg subtotal %d, fee %d, total %d: %v", method, address, payment, status, weight, subtotal, fee, total, err)
			}
			if tc.method != "batam" {
				if _, err := store.Exec("UPDATE orders SET status='paid' WHERE id=?", i+1); err != nil {
					t.Fatal(err)
				}
				expectRedirect(t, staff.request("POST", fmt.Sprintf("/admin/orders/%d/fulfill", i+1), url.Values{"action": {"dispatched"}}), fmt.Sprintf("/admin/orders?pesanan=%d#pesanan-%d", i+1, i+1))
				expectCheckoutPage(t, shopper.request("GET", order, nil), http.StatusOK, tc.label, "Dikirim")
			}
		})
	}

	for _, kg := range []string{"1", "19", "21", "39", "41"} {
		for _, method := range []string{"karimun", "tanjung_batu", "batam"} {
			form := regionalForm(t, shopper, url.Values{"bulat": {kg}}, method, "Tujuan uji", "online")
			expectCheckoutPage(t, shopper.request("POST", "/checkout/quotes", form), http.StatusBadRequest, map[string]string{"batam": batamDeliveryError, "karimun": "Ongkir untuk berat ini belum tersedia.", "tanjung_batu": "Ongkir untuk berat ini belum tersedia."}[method])
		}
	}
	form := regionalForm(t, shopper, url.Values{"bulat": {"20"}}, "karimun", "", "online")
	expectCheckoutPage(t, shopper.request("POST", "/checkout/quotes", form), http.StatusBadRequest, "Isi nama pelabuhan tujuan")
	form.Set("address", "Tujuan uji")
	form.Set("payment_method", "at_pickup")
	expectCheckoutPage(t, shopper.request("POST", "/checkout/quotes", form), http.StatusBadRequest, "Bayar saat ambil hanya tersedia")
	form.Set("method", "unavailable")
	form.Set("payment_method", "online")
	expectCheckoutPage(t, shopper.request("POST", "/checkout/quotes", form), http.StatusBadRequest, "Pilih cara menerima pesanan yang tersedia.")
	var quotes, orders, bulat, panjang int
	err := store.QueryRow(`SELECT (SELECT count(*) FROM delivery_quotes), (SELECT count(*) FROM orders),
		(SELECT kg FROM online_stock WHERE variant='bulat'), (SELECT kg FROM online_stock WHERE variant='panjang')`).
		Scan(&quotes, &orders, &bulat, &panjang)
	if err != nil || quotes != 3 || orders != 3 || bulat != 106 || panjang != 194 {
		t.Fatalf("quotes=%d orders=%d Bulat=%d Panjang=%d: %v", quotes, orders, bulat, panjang, err)
	}
}

func TestMoroPayAtPickup(t *testing.T) {
	t.Setenv("NARITA_DOKU_MODE", "")
	store, browser := authFixture(t, nil)
	shopper, staff, guest := browser(), browser(), browser()
	legacySession(t, store, shopper, 1, "customer")
	legacySession(t, store, staff, 2, "owner")
	grantOwnerFixture(t, store, 2, staff.cookies[sessionCookie].Value)
	if _, err := store.Exec("UPDATE online_stock SET kg=10 WHERE variant='bulat'"); err != nil {
		t.Fatal(err)
	}
	makeOrder := func(buyer *authBrowser, id, kg int) {
		t.Helper()
		form := regionalForm(t, buyer, url.Values{"bulat": {strconv.Itoa(kg)}}, "pickup", "Ignored", "at_pickup")
		if buyer == guest {
			form.Set("guest_name", "Tamu Uji")
			form.Set("contact_phone", "081234567891")
		}
		quote := "/checkout/quotes/" + form.Get("key")
		expectRedirect(t, buyer.request("POST", "/checkout/quotes", form), quote)
		expectCheckoutPage(t, buyer.request("GET", quote, nil), http.StatusOK, "Bayar saat ambil", "Buat pesanan")
		for range 2 {
			expectRedirect(t, buyer.request("POST", quote+"/reserve", nil), fmt.Sprintf("/orders/%d", id))
		}
	}
	checkNumber := func(query string, want int) {
		t.Helper()
		var got int
		if err := store.QueryRow(query).Scan(&got); err != nil || got != want {
			t.Fatalf("%s returned %d, want %d: %v", query, got, want, err)
		}
	}
	makeOrder(shopper, 1, 3)
	checkNumber("SELECT COUNT(*) FROM orders WHERE total=240000 AND subtotal=240000 AND shipping_fee=0 AND address='' AND payment_method='at_pickup' AND status='pickup_unpaid'", 1)
	checkNumber("SELECT kg FROM online_stock WHERE variant='bulat'", 7)
	checkNumber("SELECT COUNT(*) FROM buku_order_events", 0)
	checkNumber("SELECT COUNT(*) FROM moro_paid_weights", 0)
	expectCheckoutPage(t, shopper.request("POST", "/orders/1/pay", nil), http.StatusNotFound)
	if _, err := store.ClaimDokuAttempt(t.Context(), (checkoutBuyer{account: 1}).accountValue(), nil, 1, 0, false, time.Now().Unix()); err == nil {
		t.Fatal("DOKU accepted payment at pickup")
	}
	checkNumber("SELECT COUNT(*) FROM doku_attempts", 0)
	view := shopper.request("GET", "/orders/1", nil)
	expectCheckoutPage(t, view, http.StatusOK, "Belum dibayar", "Rp 240.000")
	if strings.Contains(view.Body.String(), `action="/orders/1/pay"`) {
		t.Fatal("pickup order exposes a hosted payment form")
	}
	expectCheckoutPage(t, staff.request("GET", "/admin/orders", nil), http.StatusOK, "Belum dibayar", "Catat pembayaran dan pengambilan")
	fulfill := "/admin/orders/1/fulfill"
	action := url.Values{"action": {"pickup_ready"}}
	expectRedirect(t, staff.request("POST", fulfill, action), "/admin/orders?pesanan=1#pesanan-1")
	expectCheckoutPage(t, shopper.request("GET", "/orders/1", nil), http.StatusOK, "Belum dibayar", "Siap diambil")
	action.Set("action", "pickup_paid")
	expectCheckoutPage(t, shopper.request("POST", fulfill, action), http.StatusForbidden, "Halaman ini hanya untuk pemilik terverifikasi")
	for range 2 {
		expectRedirect(t, staff.request("POST", fulfill, action), "/admin/orders?pesanan=1#pesanan-1")
	}
	checkNumber("SELECT COUNT(*) FROM orders WHERE id=1 AND status='paid' AND pickup_paid_by=2", 1)
	checkNumber("SELECT COUNT(*) FROM buku_order_events WHERE order_id=1 AND kind='payment'", 1)
	checkNumber("SELECT COUNT(*) FROM order_alerts WHERE order_id=1 AND state='pending'", 0)
	checkNumber("SELECT kg FROM moro_paid_weights WHERE order_id=1", 3)
	expectCheckoutPage(t, shopper.request("GET", "/orders/1", nil), http.StatusOK, "Lunas", "Sudah diambil")
	action.Set("action", "pickup_cancel")
	expectCheckoutPage(t, staff.request("POST", fulfill, action), http.StatusConflict, "Perubahan tidak sesuai")
	makeOrder(guest, 2, 2)
	checkNumber("SELECT COUNT(*) FROM orders WHERE id=2 AND account_id IS NULL AND length(guest_browser_hash)=32 AND status='pickup_unpaid' AND total=160000", 1)
	expectCheckoutPage(t, shopper.request("GET", "/orders/2", nil), http.StatusNotFound)
	expectCheckoutPage(t, staff.request("GET", "/admin/orders", nil), http.StatusOK, "Tamu Uji", "Belum dibayar")
	checkNumber("SELECT kg FROM online_stock WHERE variant='bulat'", 5)
	for range 2 {
		expectRedirect(t, staff.request("POST", "/admin/orders/2/fulfill", action), "/admin/orders?pesanan=2#pesanan-2")
	}
	checkNumber("SELECT kg FROM online_stock WHERE variant='bulat'", 7)
	expectCheckoutPage(t, guest.request("GET", "/orders/2", nil), http.StatusOK, "Dibatalkan")
	checkNumber("SELECT COUNT(*) FROM buku_order_events", 1)
}
