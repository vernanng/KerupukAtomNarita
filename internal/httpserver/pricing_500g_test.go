package httpserver

import (
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"testing"
)

func TestPricingAnd500gVariants(t *testing.T) {
	configureDokuCheckoutFixture(t)
	store, browser := authFixture(t, nil)
	guest, shopper, owner := browser(), browser(), browser()
	legacySession(t, store, shopper, 1, "customer")
	legacySession(t, store, owner, 2, "owner")
	grantOwnerFixture(t, store, 2, owner.cookies[sessionCookie].Value)

	keyRe := regexp.MustCompile(`name="key" value="([a-f0-9]{32})"`)
	getQuoteKey := func(b *authBrowser, query string) string {
		t.Helper()
		res := b.request(http.MethodGet, "/pesan/checkout?"+query, nil)
		if res.Code != http.StatusOK {
			t.Fatalf("GET /pesan/checkout?%s -> %d: %s", query, res.Code, res.Body.String())
		}
		m := keyRe.FindStringSubmatch(res.Body.String())
		if len(m) != 2 {
			t.Fatalf("missing quote key for %s", query)
		}
		return m[1]
	}

	// 1. 500g product route, legacy 500g redirect, /cart shortcut, and homepage shortcut.
	if _, err := store.Exec("UPDATE online_stock SET kg=50, grams=50000"); err != nil {
		t.Fatal(err)
	}
	expectCheckoutPage(t, guest.request(http.MethodGet, "/produk/bulat-500g", nil), http.StatusOK, "Rp 60.000", "500 g", `href="/produk/bulat"`)
	if legacyRedirect := guest.request(http.MethodGet, "/produk/warna-warna-bulat-500g", nil); legacyRedirect.Code != http.StatusMovedPermanently || legacyRedirect.Header().Get("Location") != "/produk/warna-warni-bulat-500g" {
		t.Fatalf("legacy 500g redirect = %d %q", legacyRedirect.Code, legacyRedirect.Header().Get("Location"))
	}
	if cartRedirect := guest.request(http.MethodGet, "/cart/bulat-500g:2", nil); cartRedirect.Code != http.StatusFound || cartRedirect.Header().Get("Location") != "/pesan/checkout?bulat-500g=2" {
		t.Fatalf("/cart/bulat-500g:2 redirect = %d %q", cartRedirect.Code, cartRedirect.Header().Get("Location"))
	}
	shortcut := guest.request(http.MethodGet, "/?bulat-500g=1", nil)
	expectCheckoutPage(t, shortcut, http.StatusOK, `data-order-weight>500 g`, `data-order-subtotal>Rp 60.000`, `Bulat · 1 × 500 g`)

	expectRedirect(t, guest.request(http.MethodPost, "/pesan/keranjang", url.Values{
		"account": {"0"}, "step": {"shop"}, "action": {"bulat-500g:1"},
	}), "/pesan#product-bulat")
	expectRedirect(t, guest.request(http.MethodPost, "/pesan/keranjang", url.Values{
		"account": {"0"}, "step": {"cart"}, "action": {"bulat-500g:1"},
	}), "/pesan/keranjang#product-bulat-500g")

	// 2. Shared-stock exhaustion: 1.5 kg stock (1500 g) blocks 1 x 1 kg + 2 x 500 g (2000 g).
	if _, err := store.Exec("UPDATE online_stock SET kg=1, grams=1500 WHERE variant='bulat'"); err != nil {
		t.Fatal(err)
	}
	quickKey := startQuickOrderFixture(t, guest)
	quickOver := url.Values{
		"bulat": {"1"}, "bulat-500g": {"2"}, "method": {"pickup"}, "payment_method": {"at_pickup"},
		"guest_name": {"Tamu Stok"}, "contact_phone": {"081234567890"},
		"intent": {"place"}, "key": {quickKey}, "total": {"240000"},
	}
	accessCode(t, guest.request(http.MethodPost, "/pesan/cepat", quickOver), http.StatusConflict, "Stok Bulat tersedia 1,5 kg")

	overKey := getQuoteKey(shopper, "bulat=1&bulat-500g=2")
	overForm := url.Values{
		"key": {overKey}, "bulat": {"1"}, "bulat-500g": {"2"},
		"method": {"pickup"}, "payment_method": {"at_pickup"}, "contact_phone": {"6281122201"},
	}
	expectRedirect(t, shopper.request(http.MethodPost, "/checkout/quotes", overForm), "/checkout/quotes/"+overKey)
	accessCode(t, shopper.request(http.MethodPost, "/checkout/quotes/"+overKey+"/reserve", nil), http.StatusConflict, "Stok tidak cukup untuk Bulat")
	var grams, kg int64
	if err := store.QueryRow("SELECT grams, kg FROM online_stock WHERE variant='bulat'").Scan(&grams, &kg); err != nil || grams != 1500 || kg != 1 {
		t.Fatalf("shortage modified stock: grams=%d kg=%d err=%v", grams, kg, err)
	}

	// Ordering exact 1 x 1 kg + 1 x 500 g = 1500 g (Rp 180.000) succeeds and empties stock to 0, then pickup_cancel restores 1500 g.
	exactKey := getQuoteKey(shopper, "bulat=1&bulat-500g=1")
	exactForm := url.Values{
		"key": {exactKey}, "bulat": {"1"}, "bulat-500g": {"1"},
		"method": {"pickup"}, "payment_method": {"at_pickup"}, "contact_phone": {"6281122201"},
	}
	expectRedirect(t, shopper.request(http.MethodPost, "/checkout/quotes", exactForm), "/checkout/quotes/"+exactKey)
	expectRedirect(t, shopper.request(http.MethodPost, "/checkout/quotes/"+exactKey+"/reserve", nil), "/orders/1")
	if err := store.QueryRow("SELECT grams, kg FROM online_stock WHERE variant='bulat'").Scan(&grams, &kg); err != nil || grams != 0 || kg != 0 {
		t.Fatalf("after 1500g reserve stock: grams=%d kg=%d err=%v", grams, kg, err)
	}
	expectRedirect(t, owner.request(http.MethodPost, "/admin/orders/1/fulfill", url.Values{"action": {"pickup_cancel"}}), "/admin/orders?pesanan=1#pesanan-1")
	if err := store.QueryRow("SELECT grams, kg FROM online_stock WHERE variant='bulat'").Scan(&grams, &kg); err != nil || grams != 1500 || kg != 1 {
		t.Fatalf("after pickup_cancel stock: grams=%d kg=%d err=%v", grams, kg, err)
	}

	// 3. Kantor Pos: 500 g -> 1 kg ceiling, 1.5 kg -> 2 kg ceiling, 50 kg allowed, 50.5 kg rejected.
	if _, err := store.Exec("UPDATE online_stock SET kg=60, grams=60000 WHERE variant='bulat'"); err != nil {
		t.Fatal(err)
	}
	dkiProv, ok := lookupKantorPosProvince("dki_jakarta")
	if !ok {
		t.Fatal("missing dki_jakarta province")
	}
	for _, tc := range []struct {
		name, bulatKg, bulat500g string
		wantSub, wantBillKg      int64
	}{
		{"500g", "0", "1", 60_000, 1},
		{"1.5kg", "1", "1", 180_000, 2},
		{"50kg", "49", "2", 6_000_000, 50},
	} {
		t.Run("kantor_pos_"+tc.name, func(t *testing.T) {
			query := fmt.Sprintf("bulat=%s&bulat-500g=%s", tc.bulatKg, tc.bulat500g)
			qKey := getQuoteKey(shopper, query)
			form := url.Values{
				"key": {qKey}, "bulat": {tc.bulatKg}, "bulat-500g": {tc.bulat500g},
				"method": {"kantor_pos"}, "province": {"dki_jakarta"}, "city": {"Jakarta Pusat"},
				"postal_code": {"10110"}, "address": {"Jl. Kebon Sirih No. 5"},
				"guest_name": {"Siti Pos"}, "contact_phone": {"081234567890"}, "payment_method": {"online"},
			}
			expectRedirect(t, shopper.request(http.MethodPost, "/checkout/quotes", form), "/checkout/quotes/"+qKey)
			wantFee := tc.wantBillKg * dkiProv.RatePerKg
			expectCheckoutPage(t, shopper.request(http.MethodGet, "/checkout/quotes/"+qKey, nil), http.StatusOK,
				rupiah(tc.wantSub), rupiah(wantFee), rupiah(tc.wantSub+wantFee))
		})
	}
	accessCode(t, shopper.request(http.MethodGet, "/pesan/checkout?bulat=50&bulat-500g=1", nil), http.StatusOK, kantorPosWeightError)
	overPosKey := getQuoteKey(shopper, "bulat=50&bulat-500g=1")
	overPosForm := url.Values{
		"key": {overPosKey}, "bulat": {"50"}, "bulat-500g": {"1"},
		"method": {"kantor_pos"}, "province": {"dki_jakarta"}, "city": {"Jakarta Pusat"},
		"postal_code": {"10110"}, "address": {"Jl. Kebon Sirih No. 5"},
		"guest_name": {"Siti Pos"}, "contact_phone": {"081234567890"}, "payment_method": {"online"},
	}
	accessCode(t, shopper.request(http.MethodPost, "/checkout/quotes", overPosForm), http.StatusBadRequest, kantorPosWeightError)
	quickOverPos := url.Values{
		"bulat": {"50"}, "bulat-500g": {"1"}, "method": {"kantor_pos"}, "province": {"dki_jakarta"},
		"city": {"Jakarta Pusat"}, "postal_code": {"10110"}, "address": {"Jl. Kebon Sirih No. 5"},
		"guest_name": {"Tamu Pos"}, "contact_phone": {"081234567890"}, "payment_method": {"online"},
		"intent": {"place"}, "key": {startQuickOrderFixture(t, guest)}, "total": {strconv.FormatInt(50*120_000+60_000+51*dkiProv.RatePerKg, 10)},
	}
	accessCode(t, guest.request(http.MethodPost, "/pesan/cepat", quickOverPos), http.StatusBadRequest, kantorPosWeightError)

	// 4. Regional 20 kg Batam: mixed 19 x 1 kg + 2 x 500 g = 20 kg accepted; 19.5 kg rejected.
	batamKey := getQuoteKey(shopper, "bulat=19&bulat-500g=2")
	batamForm := url.Values{
		"key": {batamKey}, "bulat": {"19"}, "bulat-500g": {"2"},
		"method": {"batam"}, "address": {"Batam Centre"},
		"contact_phone": {"081234567890"}, "payment_method": {"online"},
	}
	expectRedirect(t, shopper.request(http.MethodPost, "/checkout/quotes", batamForm), "/checkout/quotes/"+batamKey)
	accessCode(t, shopper.request(http.MethodGet, "/checkout/quotes/"+batamKey, nil), http.StatusOK, "Rp 2.440.000")

	halfBatamKey := getQuoteKey(shopper, "bulat=19&bulat-500g=1")
	halfBatamForm := url.Values{
		"key": {halfBatamKey}, "bulat": {"19"}, "bulat-500g": {"1"},
		"method": {"batam"}, "address": {"Batam Centre"},
		"contact_phone": {"081234567890"}, "payment_method": {"online"},
	}
	accessCode(t, shopper.request(http.MethodPost, "/checkout/quotes", halfBatamForm), http.StatusBadRequest, batamDeliveryError)

	// 5. Stale pre-hike unreserved quote (subtotal=80000 for bulat=1) returns 409 Conflict on GET and POST reserve.
	if _, err := store.Exec(`INSERT INTO delivery_quotes(id,account_id,cart,method,address,subtotal,shipping_fee,total_kg,total_grams,contact_phone,payment_method,created_at)
		VALUES('pre-hike-quote',1,'bulat=1','pickup','',80000,0,1,1000,'6281234567890','at_pickup',unixepoch())`); err != nil {
		t.Fatal(err)
	}
	accessCode(t, shopper.request(http.MethodGet, "/checkout/quotes/pre-hike-quote", nil), http.StatusConflict, "Rincian tidak valid. Buka kembali keranjang.")
	accessCode(t, shopper.request(http.MethodPost, "/checkout/quotes/pre-hike-quote/reserve", nil), http.StatusConflict, "Rincian tidak valid. Buka kembali keranjang.")
}
