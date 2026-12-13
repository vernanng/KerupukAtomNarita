package httpserver

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"example.com/go-web-app/internal/doku"
)

func TestKantorPosProvincesAndFees(t *testing.T) {
	if got := len(kantorPosProvinces); got != 38 {
		t.Fatalf("province count = %d, want 38", got)
	}
	seen := make(map[string]bool, 38)
	grouped := 0
	for _, group := range kantorPosRegionGroups() {
		for _, prov := range group.Provinces {
			grouped++
			if prov.Code == "" || prov.Name == "" || prov.Reference == "" || prov.PostalCode == "" {
				t.Fatalf("incomplete province metadata: %+v", prov)
			}
			if prov.RatePerKg <= 0 || prov.ETADays <= 0 || !prov.matchesPostalCode(prov.PostalCode) {
				t.Fatalf("invalid rate, ETA, or postal prefix for %s: %+v", prov.Code, prov)
			}
			if seen[prov.Code] {
				t.Fatalf("duplicate province code %q", prov.Code)
			}
			seen[prov.Code] = true
			for _, other := range kantorPosProvinces {
				if other.Code != prov.Code && other.matchesPostalCode(prov.PostalCode) {
					t.Errorf("province %s postal code %s unexpectedly matches %s", prov.Code, prov.PostalCode, other.Code)
				}
			}
		}
	}
	// Non-capital cities on shared regional digits route to their exact province.
	if sulsel, ok := lookupKantorPosProvince("sulawesi_selatan"); !ok || !sulsel.matchesPostalCode("91111") {
		t.Fatalf("Parepare 91111 did not match sulawesi_selatan")
	}
	if sulbar, ok := lookupKantorPosProvince("sulawesi_barat"); !ok || sulbar.matchesPostalCode("91111") {
		t.Fatalf("Parepare 91111 unexpectedly matched sulawesi_barat")
	}
	if riau, ok := lookupKantorPosProvince("riau"); !ok || !riau.matchesPostalCode("29211") || !riau.matchesPostalCode("29311") {
		t.Fatalf("Tembilahan 29211 / Rengat 29311 did not match riau")
	}
	if kepri, ok := lookupKantorPosProvince("kepulauan_riau"); !ok || kepri.matchesPostalCode("29211") || kepri.matchesPostalCode("29311") {
		t.Fatalf("Riau postal codes 29211/29311 unexpectedly matched kepulauan_riau")
	}
	if kaltim, ok := lookupKantorPosProvince("kalimantan_timur"); !ok || !kaltim.matchesPostalCode("77311") {
		t.Fatalf("Berau 77311 did not match kalimantan_timur")
	}
	if kaltara, ok := lookupKantorPosProvince("kalimantan_utara"); !ok || kaltara.matchesPostalCode("77311") {
		t.Fatalf("Berau 77311 unexpectedly matched kalimantan_utara")
	}
	if pTengah, ok := lookupKantorPosProvince("papua_tengah"); !ok || !pTengah.matchesPostalCode("98711") {
		t.Fatalf("Paniai 98711 did not match papua_tengah")
	}
	if pBarat, ok := lookupKantorPosProvince("papua_barat"); !ok || pBarat.matchesPostalCode("98711") {
		t.Fatalf("Paniai 98711 unexpectedly matched papua_barat")
	}
	if pPeg, ok := lookupKantorPosProvince("papua_pegunungan"); !ok || !pPeg.matchesPostalCode("99751") || pPeg.matchesPostalCode("99771") {
		t.Fatalf("papua_pegunungan Yahukimo/Asmat check failed")
	}
	if pSel, ok := lookupKantorPosProvince("papua_selatan"); !ok || !pSel.matchesPostalCode("99771") || !pSel.matchesPostalCode("99871") || pSel.matchesPostalCode("99751") {
		t.Fatalf("papua_selatan Asmat/Mappi/Yahukimo check failed")
	}
	if pPeg, ok := lookupKantorPosProvince("papua_pegunungan"); !ok || pPeg.matchesPostalCode("99871") {
		t.Fatalf("Mappi 99871 unexpectedly matched papua_pegunungan")
	}
	// Papua split boundaries (2022 DOB across Papua, Papua Barat, Papua Barat Daya, Papua Tengah, Papua Pegunungan, Papua Selatan).
	postalCases := []struct {
		postalCode   string
		wantProvince string
		notProvinces []string
	}{
		{"99411", "papua_pegunungan", []string{"papua", "papua_tengah", "papua_selatan"}}, // Tolikara (Karubaga) / Pegunungan Bintang (Alemsom)
		{"99027", "papua_pegunungan", []string{"papua", "papua_tengah", "papua_selatan"}}, // Tolikara (Karubaga)
		{"99415", "papua_pegunungan", []string{"papua", "papua_tengah", "papua_selatan"}}, // Pegunungan Bintang (Oksibil)
		{"99922", "papua_pegunungan", []string{"papua", "papua_tengah", "papua_selatan"}}, // Nduga (Kenyam)
		{"99751", "papua_pegunungan", []string{"papua", "papua_tengah", "papua_selatan"}}, // Yahukimo
		{"99461", "papua", []string{"papua_pegunungan", "papua_barat"}},                   // Keerom (Waris)
		{"99471", "papua", []string{"papua_pegunungan", "papua_barat"}},                   // Keerom (Arso)
		{"98511", "papua", []string{"papua_pegunungan", "papua_barat"}},                   // Biak Numfor
		{"98111", "papua", []string{"papua_pegunungan", "papua_barat"}},                   // Biak Kota
		{"98211", "papua", []string{"papua_pegunungan", "papua_barat"}},                   // Kepulauan Yapen (Serui)
		{"99111", "papua", []string{"papua_pegunungan", "papua_barat"}},                   // Jayapura
		{"99952", "papua_tengah", []string{"papua", "papua_pegunungan", "papua_barat"}},   // Mimika (Timika)
		{"99910", "papua_tengah", []string{"papua", "papua_pegunungan", "papua_barat"}},   // Mimika
		{"98711", "papua_tengah", []string{"papua", "papua_pegunungan", "papua_barat"}},   // Paniai
		{"98811", "papua_tengah", []string{"papua", "papua_pegunungan", "papua_barat"}},   // Nabire
		{"98011", "papua_barat", []string{"papua", "papua_tengah", "papua_barat_daya"}},   // Fakfak
		{"98611", "papua_barat", []string{"papua", "papua_tengah", "papua_barat_daya"}},   // Fakfak
		{"98311", "papua_barat", []string{"papua", "papua_tengah", "papua_barat_daya"}},   // Manokwari
		{"98411", "papua_barat_daya", []string{"papua", "papua_barat"}},                   // Sorong
		{"98051", "papua_barat_daya", []string{"papua_barat"}},                            // Maybrat
		{"96353", "sulawesi_tenggara", []string{"gorontalo"}},                             // Muna Barat
		{"98373", "papua_barat_daya", []string{"papua_barat"}},                            // Sausapor
		{"98372", "papua_barat_daya", []string{"papua_barat"}},                            // Tambrauw
		{"99766", "papua_selatan", []string{"papua_pegunungan"}},                          // Asmat
		{"99000", "papua_tengah", []string{"papua_pegunungan"}},                           // Mimika
		{"99611", "papua_selatan", []string{"papua", "papua_pegunungan", "papua_tengah"}}, // Merauke
		{"99771", "papua_selatan", []string{"papua", "papua_pegunungan", "papua_tengah"}}, // Asmat
		{"99871", "papua_selatan", []string{"papua", "papua_pegunungan", "papua_tengah"}}, // Mappi
	}
	for _, tc := range postalCases {
		wantProv, ok := lookupKantorPosProvince(tc.wantProvince)
		if !ok || !wantProv.matchesPostalCode(tc.postalCode) {
			t.Fatalf("postal %s did not match %s", tc.postalCode, tc.wantProvince)
		}
		for _, wrongCode := range tc.notProvinces {
			if wrongProv, ok := lookupKantorPosProvince(wrongCode); ok && wrongProv.matchesPostalCode(tc.postalCode) {
				t.Errorf("postal %s unexpectedly matched %s", tc.postalCode, wrongCode)
			}
		}
	}
	if grouped != 38 {
		t.Fatalf("grouped province count = %d, want 38", grouped)
	}
	for _, tc := range []struct {
		province string
		kg       int64
		wantFee  int64
		wantOK   bool
	}{
		{"kepulauan_riau", 1, 19_800, true},
		{"dki_jakarta", 3, 130_950, true},
		{"papua_barat_daya", 50, 9_630_000, true},
		{"dki_jakarta", 0, 0, false},
		{"dki_jakarta", 51, 0, false},
		{"unknown", 1, 0, false},
	} {
		fee, ok := kantorPosShippingFee(tc.province, tc.kg)
		if ok != tc.wantOK || fee != tc.wantFee {
			t.Errorf("kantorPosShippingFee(%q, %d) = (%d, %v), want (%d, %v)", tc.province, tc.kg, fee, ok, tc.wantFee, tc.wantOK)
		}
	}
}

func TestKantorPosCheckoutAndFulfillment(t *testing.T) {
	configureDokuCheckoutFixture(t)
	store, browser := authFixture(t, nil)
	guest, shopper, staff := browser(), browser(), browser()
	legacySession(t, store, shopper, 1, "customer")
	legacySession(t, store, staff, 2, "owner")
	grantOwnerFixture(t, store, 2, staff.cookies[sessionCookie].Value)
	if _, err := store.Exec("UPDATE online_stock SET kg=120"); err != nil {
		t.Fatal(err)
	}

	// Account profile customer_name prefills checkout and quick-order start JSON when set.
	if _, err := store.Exec("UPDATE accounts SET customer_name='Siti Profil' WHERE id=1"); err != nil {
		t.Fatal(err)
	}
	expectCheckoutPage(t, shopper.request(http.MethodGet, "/pesan/checkout?bulat=2", nil), http.StatusOK,
		`id="guest-name" name="guest_name"`, `value="Siti Profil"`)
	startRes := shopper.request(http.MethodGet, "/pesan/cepat/start", nil)
	if startRes.Code != http.StatusOK || !strings.Contains(startRes.Body.String(), `"guest_name":"Siti Profil"`) {
		t.Fatalf("quick-order start missing customer_name prefill: %d %s", startRes.Code, startRes.Body)
	}
	if _, err := store.Exec("UPDATE accounts SET customer_name='' WHERE id=1"); err != nil {
		t.Fatal(err)
	}

	keyPattern := regexp.MustCompile(`name="key" value="([a-f0-9]{32})"`)
	makeForm := func(buyer *authBrowser, quantities url.Values, province, city, postalCode, street, payment string) url.Values {
		t.Helper()
		page := buyer.request(http.MethodGet, "/pesan/checkout?"+quantities.Encode(), nil)
		expectCheckoutPage(t, page, http.StatusOK, "Kirim via Kantor Pos (Pos Reguler", `name="province"`, `name="city"`, `name="postal_code"`)
		match := keyPattern.FindStringSubmatch(page.Body.String())
		if len(match) != 2 {
			t.Fatal("missing quote key")
		}
		form := url.Values{
			"key":            {match[1]},
			"method":         {"kantor_pos"},
			"province":       {province},
			"city":           {city},
			"postal_code":    {postalCode},
			"address":        {street},
			"payment_method": {payment},
			"contact_phone":  {"081234567891"},
		}
		if buyer == guest {
			form.Set("guest_name", "Budi Tamu")
		} else {
			form.Set("guest_name", "Siti Akun")
		}
		for variant, quantity := range quantities {
			form[variant] = quantity
		}
		return form
	}

	// Signed-in and guest buyers across near, capital, and eastern provinces.
	cases := []struct {
		buyer        *authBrowser
		province     string
		provinceName string
		city         string
		postalCode   string
		street       string
		address      string
		bulatKg      string
		panjangKg    string
		subtotal     int
		fee          int
		displayTotal string
	}{
		{
			buyer:        shopper,
			province:     "kepulauan_riau",
			provinceName: "Kepulauan Riau",
			city:         "Kota Tanjungpinang",
			postalCode:   "29111",
			street:       "Jl. Merdeka No. 12",
			address:      "Jl. Merdeka No. 12, Kota Tanjungpinang 29111",
			bulatKg:      "2",
			panjangKg:    "1",
			subtotal:     240_000,
			fee:          59_400,
			displayTotal: "Rp 299.400",
		},
		{
			buyer:        guest,
			province:     "dki_jakarta",
			provinceName: "DKI Jakarta",
			city:         "Jakarta Pusat",
			postalCode:   "10110",
			street:       "Jl. Medan Merdeka Selatan No. 8, Gambir",
			address:      "Jl. Medan Merdeka Selatan No. 8, Gambir, Jakarta Pusat 10110",
			bulatKg:      "1",
			panjangKg:    "1",
			subtotal:     160_000,
			fee:          87_300,
			displayTotal: "Rp 247.300",
		},
		{
			buyer:        shopper,
			province:     "papua_barat_daya",
			provinceName: "Papua Barat Daya",
			city:         "Kota Sorong",
			postalCode:   "98411",
			street:       "Jl. Basuki Rahmat Km 8",
			address:      "Jl. Basuki Rahmat Km 8, Kota Sorong 98411",
			bulatKg:      "1",
			panjangKg:    "0",
			subtotal:     80_000,
			fee:          192_600,
			displayTotal: "Rp 272.600",
		},
	}

	for i, tc := range cases {
		orderID := i + 1
		form := makeForm(tc.buyer, url.Values{"bulat": {tc.bulatKg}, "panjang": {tc.panjangKg}}, tc.province, tc.city, tc.postalCode, tc.street, "online")
		quote := "/checkout/quotes/" + form.Get("key")
		expectRedirect(t, tc.buyer.request(http.MethodPost, "/checkout/quotes", form), quote)
		expectCheckoutPage(t, tc.buyer.request(http.MethodGet, quote, nil), http.StatusOK,
			"Kirim via Kantor Pos (Pos Reguler)", tc.provinceName, tc.address, tc.displayTotal)
		expectCheckoutPage(t, tc.buyer.request(http.MethodGet, quote+"?ubah=1", nil), http.StatusOK,
			`value="kantor_pos" checked`, `value="`+tc.province+`"`, `selected>`+tc.provinceName,
			`name="city" autocomplete="address-level2" maxlength="100" value="`+tc.city+`"`,
			`value="`+tc.postalCode+`"`, tc.street)

		recipient := "Budi Tamu"
		if tc.buyer == shopper {
			recipient = "Siti Akun"
		}
		orderPath := fmt.Sprintf("/orders/%d", orderID)
		for range 2 {
			expectRedirect(t, tc.buyer.request(http.MethodPost, quote+"/reserve", nil), orderPath)
		}
		expectCheckoutPage(t, tc.buyer.request(http.MethodGet, orderPath, nil), http.StatusOK,
			"Kirim via Kantor Pos (Pos Reguler) · "+tc.provinceName+" · "+tc.address, "Nama penerima · "+recipient, tc.displayTotal)

		var method, prov, addr, payment, status string
		var subtotal, weight, fee, total int
		err := store.QueryRow("SELECT method,shipping_province,address,payment_method,status,subtotal,total_kg,shipping_fee,total FROM orders WHERE id=?", orderID).
			Scan(&method, &prov, &addr, &payment, &status, &subtotal, &weight, &fee, &total)
		if err != nil || method != "kantor_pos" || prov != tc.province || addr != tc.address || payment != "online" ||
			status != "pending" || subtotal != tc.subtotal || weight != tc.subtotal/80_000 || fee != tc.fee || total != tc.subtotal+tc.fee {
			t.Fatalf("order %d mismatch: %s/%s/%s/%s/%s %d kg subtotal=%d fee=%d total=%d: %v",
				orderID, method, prov, addr, payment, status, weight, subtotal, fee, total, err)
		}

		if _, err := store.Exec("UPDATE orders SET status='paid' WHERE id=?", orderID); err != nil {
			t.Fatal(err)
		}
		staffQueue := staff.request(http.MethodGet, "/admin/orders", nil)
		expectCheckoutPage(t, staffQueue, http.StatusOK,
			"Kantor Pos (Pos Reguler) · "+tc.provinceName+" · "+tc.address)
		if tc.buyer == shopper {
			expectCheckoutPage(t, staffQueue, http.StatusOK, "Narita account #1", "Recipient: Siti Akun")
			if strings.Contains(staffQueue.Body.String(), "Guest · Siti Akun") {
				t.Fatalf("signed-in account order rendered as guest: %s", staffQueue.Body)
			}
			if got := formatConsoleCustomerLabel("Siti Akun", 1, ""); got != "Account #1 · Recipient: Siti Akun" {
				t.Fatalf("formatConsoleCustomerLabel(Siti Akun, 1, '') = %q", got)
			}
			if got := formatConsoleCustomerLabel("Penerima Hadiah", 1, "Siti Profil"); got != "Account #1 · Siti Profil · Recipient: Penerima Hadiah" {
				t.Fatalf("formatConsoleCustomerLabel(Penerima Hadiah, 1, Siti Profil) = %q", got)
			}
			if got := formatConsoleCustomerLabel("Siti Profil", 1, "Siti Profil"); got != "Account #1 · Siti Profil" {
				t.Fatalf("formatConsoleCustomerLabel(Siti Profil, 1, Siti Profil) = %q", got)
			}
		}
		expectRedirect(t, staff.request(http.MethodPost, fmt.Sprintf("/admin/orders/%d/fulfill", orderID), url.Values{"action": {"dispatched"}}),
			fmt.Sprintf("/admin/orders?pesanan=%d#pesanan-%d", orderID, orderID))
		expectCheckoutPage(t, tc.buyer.request(http.MethodGet, orderPath, nil), http.StatusOK, "Dikirim")
	}

	// ±5 kg review edit recalculates Kantor Pos fee while preserving the chosen province, city, postal code, and street.
	editForm := makeForm(shopper, url.Values{"bulat": {"5"}}, "dki_jakarta", "Jakarta Pusat", "10110", "Jl. Thamrin No. 1", "online")
	firstQuote := "/checkout/quotes/" + editForm.Get("key")
	expectRedirect(t, shopper.request(http.MethodPost, "/checkout/quotes", editForm), firstQuote)
	editForm.Set("review", "1")
	editForm.Set("adjust", "bulat:5")
	adjusted := shopper.request(http.MethodPost, "/checkout/quotes", editForm)
	if adjusted.Code != http.StatusSeeOther {
		t.Fatalf("review adjust returned %d: %s", adjusted.Code, adjusted.Body)
	}
	secondQuote := adjusted.Header().Get("Location")
	expectCheckoutPage(t, shopper.request(http.MethodGet, secondQuote, nil), http.StatusOK,
		"DKI Jakarta", "Jl. Thamrin No. 1, Jakarta Pusat 10110", "Rp 436.500", "Rp 1.236.500")

	// Signed-in buyer without guest_name must still be rejected on kantor_pos.
	missingRecipient := makeForm(shopper, url.Values{"bulat": {"2"}}, "dki_jakarta", "Jakarta Pusat", "10110", "Jl. Sudirman No. 1", "online")
	missingRecipient.Set("guest_name", "   ")
	expectCheckoutPage(t, shopper.request(http.MethodPost, "/checkout/quotes", missingRecipient), http.StatusBadRequest,
		`href="#guest-name"`, "Isi nama penerima, maksimal 100 karakter.")

	// Adjusting above 50 kg preserves entered destination details so stepping back to 50 kg and down to 45 kg restores them.
	overLimitForm := makeForm(shopper, url.Values{"bulat": {"50"}}, "dki_jakarta", "Jakarta Pusat", "10110", "Jl. Thamrin No. 1", "online")
	overLimitForm.Set("adjust", "bulat:5")
	overLimitRes := shopper.request(http.MethodPost, "/checkout/quotes", overLimitForm)
	expectCheckoutPage(t, overLimitRes, http.StatusOK, "Berat berubah. Pilih kembali cara menerima pesanan.",
		`name="guest_name" value="Siti Akun"`, `name="province" value="dki_jakarta"`, `name="city" value="Jakarta Pusat"`, `name="postal_code" value="10110"`, `name="address" value="Jl. Thamrin No. 1"`)
	if strings.Contains(overLimitRes.Body.String(), `value="kantor_pos"`) {
		t.Fatal("kantor_pos remained selectable at 55 kg")
	}
	stepBackKey := keyPattern.FindStringSubmatch(overLimitRes.Body.String())[1]
	stepBackForm := url.Values{
		"key": {stepBackKey}, "bulat": {"55"}, "adjust": {"bulat:-5"},
		"guest_name": {"Siti Akun"}, "province": {"dki_jakarta"}, "city": {"Jakarta Pusat"}, "postal_code": {"10110"}, "address": {"Jl. Thamrin No. 1"},
		"payment_method": {"online"}, "contact_phone": {"081234567891"},
	}
	restored := shopper.request(http.MethodPost, "/checkout/quotes", stepBackForm)
	expectCheckoutPage(t, restored, http.StatusOK, `value="kantor_pos"`, `value="Siti Akun"`, `value="dki_jakarta"`, `selected>DKI Jakarta`,
		`value="Jakarta Pusat"`, `value="10110"`, "Jl. Thamrin No. 1")
	step45Key := keyPattern.FindStringSubmatch(restored.Body.String())[1]
	step45Form := url.Values{
		"key": {step45Key}, "bulat": {"50"}, "adjust": {"bulat:-5"},
		"guest_name": {"Siti Akun"}, "province": {"dki_jakarta"}, "city": {"Jakarta Pusat"}, "postal_code": {"10110"}, "address": {"Jl. Thamrin No. 1"},
		"payment_method": {"online"}, "contact_phone": {"081234567891"},
	}
	expectCheckoutPage(t, shopper.request(http.MethodPost, "/checkout/quotes", step45Form), http.StatusOK,
		`value="kantor_pos"`, `value="Siti Akun"`, `value="dki_jakarta"`, `value="Jakarta Pusat"`, `value="10110"`, "Jl. Thamrin No. 1")

	// Failure paths.
	missingProv := makeForm(shopper, url.Values{"bulat": {"2"}}, "", "Jakarta Pusat", "10110", "Jl. Sudirman No. 1", "online")
	expectCheckoutPage(t, shopper.request(http.MethodPost, "/checkout/quotes", missingProv), http.StatusBadRequest,
		`href="#shipping-province"`, kantorPosProvinceError)

	invalidProv := makeForm(shopper, url.Values{"bulat": {"2"}}, "atlantis", "Jakarta Pusat", "10110", "Jl. Sudirman No. 1", "online")
	expectCheckoutPage(t, shopper.request(http.MethodPost, "/checkout/quotes", invalidProv), http.StatusBadRequest,
		`href="#shipping-province"`, kantorPosProvinceError)

	missingCity := makeForm(shopper, url.Values{"bulat": {"2"}}, "jawa_barat", " ", "40111", "Jl. Asia Afrika No. 10", "online")
	expectCheckoutPage(t, shopper.request(http.MethodPost, "/checkout/quotes", missingCity), http.StatusBadRequest,
		`href="#shipping-city"`, kantorPosCityError)

	badPostal := makeForm(shopper, url.Values{"bulat": {"2"}}, "jawa_barat", "Kota Bandung", "01234", "Jl. Asia Afrika No. 10", "online")
	expectCheckoutPage(t, shopper.request(http.MethodPost, "/checkout/quotes", badPostal), http.StatusBadRequest,
		`href="#shipping-postal-code"`, kantorPosPostalCodeError)

	shortPostal := makeForm(shopper, url.Values{"bulat": {"2"}}, "jawa_barat", "Kota Bandung", "4011", "Jl. Asia Afrika No. 10", "online")
	expectCheckoutPage(t, shopper.request(http.MethodPost, "/checkout/quotes", shortPostal), http.StatusBadRequest,
		`href="#shipping-postal-code"`, kantorPosPostalCodeError)

	missingAddr := makeForm(shopper, url.Values{"bulat": {"2"}}, "jawa_barat", "Kota Bandung", "40111", "   ", "online")
	expectCheckoutPage(t, shopper.request(http.MethodPost, "/checkout/quotes", missingAddr), http.StatusBadRequest,
		`href="#delivery-address"`, kantorPosAddressError)

	cityOnlyStreet := makeForm(shopper, url.Values{"bulat": {"2"}}, "dki_jakarta", "Jakarta Pusat", "10110", "Jakarta Pusat", "online")
	expectCheckoutPage(t, shopper.request(http.MethodPost, "/checkout/quotes", cityOnlyStreet), http.StatusBadRequest,
		`href="#delivery-address"`, kantorPosAddressError)

	mismatchedPostalAddr := makeForm(shopper, url.Values{"bulat": {"2"}}, "kepulauan_riau", "Kota Sorong", "98411", "Jl. Basuki Rahmat Km 8", "online")
	expectCheckoutPage(t, shopper.request(http.MethodPost, "/checkout/quotes", mismatchedPostalAddr), http.StatusBadRequest,
		`href="#shipping-postal-code"`, "Kode pos 98411 tidak sesuai dengan provinsi Kepulauan Riau.")

	papuaSorongAddr := makeForm(shopper, url.Values{"bulat": {"2"}}, "papua", "Kota Sorong", "98411", "Jl. Basuki Rahmat Km 8", "online")
	expectCheckoutPage(t, shopper.request(http.MethodPost, "/checkout/quotes", papuaSorongAddr), http.StatusBadRequest,
		`href="#shipping-postal-code"`, "Kode pos 98411 tidak sesuai dengan provinsi Papua.")

	tembilahanOnKepri := makeForm(shopper, url.Values{"bulat": {"2"}}, "kepulauan_riau", "Kab. Indragiri Hilir", "29211", "Jl. Sudirman No. 10, Tembilahan", "online")
	expectCheckoutPage(t, shopper.request(http.MethodPost, "/checkout/quotes", tembilahanOnKepri), http.StatusBadRequest,
		`href="#shipping-postal-code"`, "Kode pos 29211 tidak sesuai dengan provinsi Kepulauan Riau.")

	tembilahanForm := makeForm(shopper, url.Values{"bulat": {"2"}}, "riau", "Kab. Indragiri Hilir", "29211", "Jl. Sudirman No. 10, Tembilahan", "online")
	tembilahanQuote := "/checkout/quotes/" + tembilahanForm.Get("key")
	expectRedirect(t, shopper.request(http.MethodPost, "/checkout/quotes", tembilahanForm), tembilahanQuote)
	expectCheckoutPage(t, shopper.request(http.MethodGet, tembilahanQuote, nil), http.StatusOK, "Riau", "Rp 54.000", "Rp 214.000")

	berauOnKaltara := makeForm(shopper, url.Values{"bulat": {"2"}}, "kalimantan_utara", "Kab. Berau", "77311", "Jl. Gunung Panjang No. 5, Tanjung Redeb", "online")
	expectCheckoutPage(t, shopper.request(http.MethodPost, "/checkout/quotes", berauOnKaltara), http.StatusBadRequest,
		`href="#shipping-postal-code"`, "Kode pos 77311 tidak sesuai dengan provinsi Kalimantan Utara.")

	berauForm := makeForm(shopper, url.Values{"bulat": {"2"}}, "kalimantan_timur", "Kab. Berau", "77311", "Jl. Gunung Panjang No. 5, Tanjung Redeb", "online")
	berauQuote := "/checkout/quotes/" + berauForm.Get("key")
	expectRedirect(t, shopper.request(http.MethodPost, "/checkout/quotes", berauForm), berauQuote)
	expectCheckoutPage(t, shopper.request(http.MethodGet, berauQuote, nil), http.StatusOK, "Kalimantan Timur", "Rp 145.800", "Rp 305.800")

	parepareForm := makeForm(shopper, url.Values{"bulat": {"1"}}, "sulawesi_selatan", "Kota Parepare", "91111", "Jl. Bau Massepe No. 12", "online")
	expectRedirect(t, shopper.request(http.MethodPost, "/checkout/quotes", parepareForm), "/checkout/quotes/"+parepareForm.Get("key"))

	paniaiOnPapuaBarat := makeForm(shopper, url.Values{"bulat": {"1"}}, "papua_barat", "Kab. Paniai", "98711", "Jl. Enarotali No. 4", "online")
	expectCheckoutPage(t, shopper.request(http.MethodPost, "/checkout/quotes", paniaiOnPapuaBarat), http.StatusBadRequest,
		`href="#shipping-postal-code"`, "Kode pos 98711 tidak sesuai dengan provinsi Papua Barat.")

	paniaiForm := makeForm(shopper, url.Values{"bulat": {"1"}}, "papua_tengah", "Kab. Paniai", "98711", "Jl. Enarotali No. 4", "online")
	paniaiQuote := "/checkout/quotes/" + paniaiForm.Get("key")
	expectRedirect(t, shopper.request(http.MethodPost, "/checkout/quotes", paniaiForm), paniaiQuote)
	expectCheckoutPage(t, shopper.request(http.MethodGet, paniaiQuote, nil), http.StatusOK, "Papua Tengah", "Rp 189.900", "Rp 269.900")

	numericStreetForm := makeForm(shopper, url.Values{"bulat": {"1"}}, "dki_jakarta", "Jakarta Pusat", "10110", "Blok A 12", "online")
	numericStreetQuote := "/checkout/quotes/" + numericStreetForm.Get("key")
	expectRedirect(t, shopper.request(http.MethodPost, "/checkout/quotes", numericStreetForm), numericStreetQuote)
	expectCheckoutPage(t, shopper.request(http.MethodGet, numericStreetQuote, nil), http.StatusOK, "Blok A 12, Jakarta Pusat 10110")

	yahukimoOnSelatan := makeForm(shopper, url.Values{"bulat": {"1"}}, "papua_selatan", "Kab. Yahukimo", "99751", "Jl. Poros Dekai No. 2", "online")
	expectCheckoutPage(t, shopper.request(http.MethodPost, "/checkout/quotes", yahukimoOnSelatan), http.StatusBadRequest,
		`href="#shipping-postal-code"`, "Kode pos 99751 tidak sesuai dengan provinsi Papua Selatan.")

	tolikaraForm := makeForm(shopper, url.Values{"bulat": {"1"}}, "papua_pegunungan", "Kab. Tolikara", "99411", "Jl. Karubaga No. 2", "online")
	tolikaraQuote := "/checkout/quotes/" + tolikaraForm.Get("key")
	expectRedirect(t, shopper.request(http.MethodPost, "/checkout/quotes", tolikaraForm), tolikaraQuote)
	expectCheckoutPage(t, shopper.request(http.MethodGet, tolikaraQuote, nil), http.StatusOK, "Papua Pegunungan", "Rp 188.550", "Rp 268.550")

	tolikaraOnPapua := makeForm(shopper, url.Values{"bulat": {"1"}}, "papua", "Kab. Tolikara", "99411", "Jl. Karubaga No. 2", "online")
	expectCheckoutPage(t, shopper.request(http.MethodPost, "/checkout/quotes", tolikaraOnPapua), http.StatusBadRequest,
		`href="#shipping-postal-code"`, "Kode pos 99411 tidak sesuai dengan provinsi Papua.")

	yahukimoForm := makeForm(shopper, url.Values{"bulat": {"1"}}, "papua_pegunungan", "Kab. Yahukimo", "99751", "Jl. Poros Dekai No. 2", "online")
	yahukimoQuote := "/checkout/quotes/" + yahukimoForm.Get("key")
	expectRedirect(t, shopper.request(http.MethodPost, "/checkout/quotes", yahukimoForm), yahukimoQuote)
	expectCheckoutPage(t, shopper.request(http.MethodGet, yahukimoQuote, nil), http.StatusOK, "Papua Pegunungan", "Rp 188.550", "Rp 268.550")

	mappiOnPegunungan := makeForm(shopper, url.Values{"bulat": {"1"}}, "papua_pegunungan", "Kab. Mappi", "99871", "Jl. Poros Kepi No. 3", "online")
	expectCheckoutPage(t, shopper.request(http.MethodPost, "/checkout/quotes", mappiOnPegunungan), http.StatusBadRequest,
		`href="#shipping-postal-code"`, "Kode pos 99871 tidak sesuai dengan provinsi Papua Pegunungan.")

	mappiForm := makeForm(shopper, url.Values{"bulat": {"1"}}, "papua_selatan", "Kab. Mappi", "99871", "Jl. Poros Kepi No. 3", "online")
	mappiQuote := "/checkout/quotes/" + mappiForm.Get("key")
	expectRedirect(t, shopper.request(http.MethodPost, "/checkout/quotes", mappiForm), mappiQuote)
	expectCheckoutPage(t, shopper.request(http.MethodGet, mappiQuote, nil), http.StatusOK, "Papua Selatan", "Rp 133.200", "Rp 213.200")

	longAddr := makeForm(shopper, url.Values{"bulat": {"2"}}, "jawa_barat", "Kota Bandung", "40111", strings.Repeat("a", 351), "online")
	expectCheckoutPage(t, shopper.request(http.MethodPost, "/checkout/quotes", longAddr), http.StatusBadRequest,
		`href="#delivery-address"`, kantorPosAddressError)

	over50Page := shopper.request(http.MethodGet, "/pesan/checkout?bulat=51", nil)
	expectCheckoutPage(t, over50Page, http.StatusOK, "Pengiriman Kantor Pos (Pos Reguler) tersedia untuk berat 1–50 kg")
	if strings.Contains(over50Page.Body.String(), `value="kantor_pos"`) {
		t.Fatal("kantor_pos offered at 51 kg")
	}
	if strings.Contains(over50Page.Body.String(), `name="address"`) {
		t.Fatal("a pickup-only cart over 50 kg requests a delivery address")
	}
	over50Form := makeForm(shopper, url.Values{"bulat": {"50"}}, "dki_jakarta", "Jakarta Pusat", "10110", "Jl. Sudirman No. 1", "online")
	over50Form.Set("bulat", "51")
	expectCheckoutPage(t, shopper.request(http.MethodPost, "/checkout/quotes", over50Form), http.StatusBadRequest,
		`href="#delivery-method"`, kantorPosWeightError)

	atPickup := makeForm(shopper, url.Values{"bulat": {"2"}}, "dki_jakarta", "Jakarta Pusat", "10110", "Jl. Sudirman No. 1", "at_pickup")
	expectCheckoutPage(t, shopper.request(http.MethodPost, "/checkout/quotes", atPickup), http.StatusBadRequest,
		"Bayar saat ambil hanya tersedia di toko Narita, Moro.")

	// Stale quote fee is rejected when confirming.
	if _, err := store.Exec(`INSERT INTO delivery_quotes(id,account_id,cart,method,address,shipping_province,subtotal,shipping_fee,total_kg,created_at,contact_phone,payment_method)
		VALUES('stale-kantor-pos',1,'bulat=2','kantor_pos','Jl. Sudirman','dki_jakarta',160000,1000,2,unixepoch(),'6281234567891','online')`); err != nil {
		t.Fatal(err)
	}
	expectCheckoutPage(t, shopper.request(http.MethodGet, "/checkout/quotes/stale-kantor-pos", nil), http.StatusOK,
		"Ongkir Kantor Pos pada tinjauan ini sudah tidak berlaku.")
	expectRedirect(t, shopper.request(http.MethodPost, "/checkout/quotes/stale-kantor-pos/reserve", nil), "/checkout/quotes/stale-kantor-pos")

	staleQuick := shopper.request(http.MethodGet, "/pesan/cepat/stale-kantor-pos", nil)
	expectCheckoutPage(t, staleQuick, http.StatusOK, "Ongkir Kantor Pos pada tinjauan ini sudah tidak berlaku.", "Ubah pesanan")
	for _, unexpected := range []string{"/reserve/pay", ">Bayar online</button>"} {
		if strings.Contains(staleQuick.Body.String(), unexpected) {
			t.Fatalf("stale quick-order review unexpectedly rendered %q", unexpected)
		}
	}

	// Signed-in WhatsApp marketing opt-in keeps account customer_name instead of the Kantor Pos parcel recipient.
	if _, err := store.Exec("UPDATE accounts SET customer_name='Siti Profil' WHERE id=1"); err != nil {
		t.Fatal(err)
	}
	giftForm := makeForm(shopper, url.Values{"bulat": {"1"}}, "dki_jakarta", "Jakarta Pusat", "10110", "Jl. Sudirman No. 1", "online")
	giftForm.Set("guest_name", "Penerima Hadiah")
	giftForm.Set("contact_phone", "081234569999")
	giftForm.Set("whatsapp_marketing_opt_in", "1")
	giftQuote := "/checkout/quotes/" + giftForm.Get("key")
	expectRedirect(t, shopper.request(http.MethodPost, "/checkout/quotes", giftForm), giftQuote)
	expectRedirect(t, shopper.request(http.MethodPost, giftQuote+"/reserve", nil), "/orders/4")
	var savedRecipient, consentName string
	if err := store.QueryRow("SELECT guest_name FROM orders WHERE id=4").Scan(&savedRecipient); err != nil || savedRecipient != "Penerima Hadiah" {
		t.Fatalf("order 4 recipient = %q (%v), want Penerima Hadiah", savedRecipient, err)
	}
	if err := store.QueryRow("SELECT customer_name FROM whatsapp_marketing_consents WHERE phone='6281234569999'").Scan(&consentName); err != nil || consentName != "Siti Profil" {
		t.Fatalf("whatsapp_marketing_consents.customer_name = %q (%v), want Siti Profil", consentName, err)
	}
}

func TestKantorPosUnavailableWithoutOnlinePayment(t *testing.T) {
	t.Setenv("NARITA_DOKU_MODE", "")
	store, browser := authFixture(t, nil)
	shopper := browser()
	legacySession(t, store, shopper, 1, "customer")
	if _, err := store.Exec("UPDATE online_stock SET kg=20 WHERE variant='bulat'"); err != nil {
		t.Fatal(err)
	}
	homePageOffline := shopper.request(http.MethodGet, "/", nil)
	expectCheckoutPage(t, homePageOffline, http.StatusOK, `name="method" value="pickup"`, `name="payment_method" value="at_pickup"`)
	for _, unexpected := range []string{`value="kantor_pos"`, `id="postal-query"`, `id="delivery-address"`} {
		if strings.Contains(homePageOffline.Body.String(), unexpected) {
			t.Fatalf("offline homepage leaked %s when online payment is disabled", unexpected)
		}
	}
	page := shopper.request(http.MethodGet, "/pesan/checkout?bulat=2", nil)
	expectCheckoutPage(t, page, http.StatusOK, "Pengiriman ke seluruh Indonesia via Kantor Pos (Pos Reguler) memerlukan pembayaran online yang sementara belum tersedia.")
	if strings.Contains(page.Body.String(), `value="kantor_pos"`) {
		t.Fatal("kantor_pos offered when online payment is disabled")
	}
	if strings.Contains(page.Body.String(), `name="address"`) {
		t.Fatal("a pickup-only cart without online payment requests a delivery address")
	}
	match := regexp.MustCompile(`name="key" value="([a-f0-9]{32})"`).FindStringSubmatch(page.Body.String())
	if len(match) != 2 {
		t.Fatal("missing quote key")
	}
	form := url.Values{
		"key":            {match[1]},
		"bulat":          {"2"},
		"method":         {"kantor_pos"},
		"province":       {"dki_jakarta"},
		"city":           {"Jakarta Pusat"},
		"postal_code":    {"10110"},
		"address":        {"Jl. Merdeka No. 1"},
		"payment_method": {"online"},
		"contact_phone":  {"081234567891"},
	}
	expectCheckoutPage(t, shopper.request(http.MethodPost, "/checkout/quotes", form), http.StatusBadRequest,
		"Pembayaran online sementara tidak tersedia.")
}

func TestKantorPosQuickOrderDokuAndReturnPrivacy(t *testing.T) {
	store, browser := authFixture(t, nil)
	guest, stranger := browser(), browser()
	if _, err := store.Exec("UPDATE online_stock SET kg=30 WHERE variant='bulat'"); err != nil {
		t.Fatal(err)
	}
	const merchant, secret = "fixture-merchant", "fixture-key"
	const origin, payURL = "https://shop.example", "https://staging.doku.com/checkout-link-v2/kantor-pos"
	var returnURL string
	d := &dokuPayments{store: store, origin: origin, ready: true, client: doku.Client{Merchant: merchant, Secret: secret}}
	d.client.Transport = dokuFixtureTransport(func(r *http.Request) (*http.Response, error) {
		var sent struct {
			Order struct {
				doku.Order
				Return string `json:"callback_url"`
			} `json:"order"`
		}
		// 3 kg Bulat (240,000) + DKI Jakarta Pos Reguler (3 * 43,650 = 130,950) = 370,950.
		if err := json.NewDecoder(r.Body).Decode(&sent); err != nil || sent.Order.Amount != 370_950 {
			t.Fatalf("DOKU amount = %d, want 370950 (%v)", sent.Order.Amount, err)
		}
		returnURL = sent.Order.Return
		body, _ := json.Marshal(map[string]any{"response": map[string]any{"order": sent.Order.Order, "payment": map[string]string{"url": payURL}}})
		stamp, id := r.Header.Get("Request-Timestamp"), r.Header.Get("Request-Id")
		headers := make(http.Header)
		headers.Set("Client-Id", merchant)
		headers.Set("Request-Id", id)
		headers.Set("Response-Timestamp", stamp)
		headers.Set("Signature", fixtureDokuSign(secret, merchant, id, stamp, r.URL.Path, body, true))
		return &http.Response{StatusCode: 200, Header: headers, Body: io.NopCloser(bytes.NewReader(body))}, nil
	})
	handler, err := serverWithDoku(store, nil, "", d)
	if err != nil {
		t.Fatal(err)
	}
	guest.handler = handler
	stranger.handler = handler

	homePage := guest.request(http.MethodGet, "/", nil)
	expectCheckoutPage(t, homePage, http.StatusOK,
		`href="/grosir">Grosir</a>`, `id="delivery-method"`, `value="pickup"`, `value="kantor_pos"`,
		`id="postal-query"`, `name="province"`, `name="city"`, `name="postal_code"`, `id="delivery-address"`, `id="payment-method"`,
		`name="intent" value="grosir"`, `name="intent" value="cart"`)
	homeBody := homePage.Body.String()
	orderBtnIdx := strings.Index(homeBody, `name="intent" value="order"`)
	grosirBtnIdx := strings.Index(homeBody, `name="intent" value="grosir"`)
	cartBtnIdx := strings.Index(homeBody, `name="intent" value="cart"`)
	if orderBtnIdx <= 0 || grosirBtnIdx <= orderBtnIdx || cartBtnIdx <= orderBtnIdx {
		t.Fatalf("primary order submit must precede grosir/cart submit buttons (order=%d grosir=%d cart=%d)", orderBtnIdx, grosirBtnIdx, cartBtnIdx)
	}
	for _, forbidden := range []string{`value="batam"`, `value="karimun"`, `value="tanjung_batu"`, `<a href="/pesan">keranjang</a>`} {
		if strings.Contains(homeBody, forbidden) {
			t.Fatalf("homepage quick-order leaked wholesale route or quantity-dropping cart link %s", forbidden)
		}
	}
	expectRedirect(t, guest.request(http.MethodPost, "/pesan/cepat", url.Values{"bulat": {"3"}, "intent": {"grosir"}}), "/grosir?bulat=3")
	expectRedirect(t, guest.request(http.MethodPost, "/pesan/cepat", url.Values{"bulat": {"0"}, "intent": {"grosir"}}), "/grosir")
	expectCheckoutPage(t, guest.request(http.MethodGet, "/grosir?bulat=3", nil), http.StatusOK,
		`name="from" value="grosir"`, `value="3"`, `value="kantor_pos"`, `name="province"`, `name="city"`, `name="postal_code"`)
	expectCheckoutPage(t, guest.request(http.MethodGet, "/grosir", nil), http.StatusOK,
		`name="from" value="grosir"`, `value="kantor_pos"`, `name="province"`, `name="city"`, `name="postal_code"`)

	// Homepage validation errors stay on the homepage and preserve entered Kantor Pos fields.
	badQuick := url.Values{
		"bulat": {"3"}, "method": {"kantor_pos"}, "province": {"kepulauan_riau"},
		"city": {"Kota Tanjungpinang"}, "postal_code": {"29111"},
		"address": {"Kota Tanjungpinang"}, "payment_method": {"online"}, "guest_name": {"Tamu Pos"},
		"contact_phone": {"081234567890"}, "intent": {"order"},
	}
	badHomeRes := guest.request(http.MethodPost, "/pesan/cepat", badQuick)
	expectCheckoutPage(t, badHomeRes, http.StatusBadRequest, kantorPosAddressError, "Pilih varian kerupuk", `value="kantor_pos" selected`, `value="Kota Tanjungpinang"`)
	if strings.Contains(badHomeRes.Body.String(), "Pesanan grosir") {
		t.Fatal("homepage kantor_pos validation error switched to Grosir")
	}
	badQuick.Set("address", "Jl. Basuki Rahmat Km 8")
	badQuick.Set("city", "Kota Sorong")
	badQuick.Set("postal_code", "98411")
	expectCheckoutPage(t, guest.request(http.MethodPost, "/pesan/cepat", badQuick), http.StatusBadRequest, "Kode pos 98411 tidak sesuai dengan provinsi Kepulauan Riau.", "Pilih varian kerupuk")

	// Reject at_pickup on kantor_pos and reject unknown from marker.
	badPickupPay := url.Values{
		"bulat": {"3"}, "method": {"kantor_pos"}, "province": {"dki_jakarta"},
		"city": {"Jakarta Pusat"}, "postal_code": {"10110"}, "address": {"Jl. Kebon Sirih No. 5"},
		"payment_method": {"at_pickup"}, "guest_name": {"Tamu Pos"}, "contact_phone": {"081234567890"}, "intent": {"order"},
	}
	expectCheckoutPage(t, guest.request(http.MethodPost, "/pesan/cepat", badPickupPay), http.StatusBadRequest, "Bayar saat ambil hanya tersedia di toko Narita, Moro.")
	invalidFrom := url.Values{"bulat": {"1"}, "from": {"unexpected"}, "intent": {"order"}}
	accessCode(t, guest.request(http.MethodPost, "/pesan/cepat", invalidFrom), http.StatusBadRequest, "Formulir tidak valid.")

	// Grosir validation errors stay on Grosir, and Grosir native review/edit preserves Grosir origin.
	badGrosir := url.Values{
		"from": {"grosir"}, "bulat": {"3"}, "method": {"kantor_pos"}, "province": {"kepulauan_riau"},
		"city": {"Kota Tanjungpinang"}, "postal_code": {"29111"},
		"address": {"Kota Tanjungpinang"}, "payment_method": {"online"}, "guest_name": {"Tamu Pos"},
		"contact_phone": {"081234567890"}, "intent": {"order"},
	}
	expectCheckoutPage(t, guest.request(http.MethodPost, "/pesan/cepat", badGrosir), http.StatusBadRequest, kantorPosAddressError, "Pesanan grosir")
	badGrosir.Set("address", "Jl. Merdeka No. 12")
	grosirReview := guest.request(http.MethodPost, "/pesan/cepat", badGrosir)
	if grosirReview.Code != http.StatusSeeOther || !strings.Contains(grosirReview.Header().Get("Location"), "?from=grosir#quick-order") {
		t.Fatalf("grosir kantor_pos native review returned %d (%q)", grosirReview.Code, grosirReview.Header().Get("Location"))
	}
	grosirReviewPath, _, _ := strings.Cut(grosirReview.Header().Get("Location"), "#")
	expectCheckoutPage(t, guest.request(http.MethodGet, grosirReviewPath, nil), http.StatusOK,
		"Kota Tanjungpinang 29111", "?ubah=1&amp;from=grosir#quick-order")
	expectCheckoutPage(t, guest.request(http.MethodGet, grosirReviewPath+"&ubah=1", nil), http.StatusOK,
		"Pesanan grosir", `name="from" value="grosir"`, `value="batam"`, `value="kantor_pos" selected`, `value="Kota Tanjungpinang"`)

	// No-JS native review path on homepage Quick Pay stays on homepage and redirects through reserve/pay to DOKU.
	reviewForm := url.Values{
		"bulat":          {"3"},
		"method":         {"kantor_pos"},
		"province":       {"dki_jakarta"},
		"city":           {"Jakarta Pusat"},
		"postal_code":    {"10110"},
		"address":        {"Jl. Kebon Sirih No. 5"},
		"payment_method": {"online"},
		"guest_name":     {"Tamu Pos"},
		"contact_phone":  {"081234567890"},
		"intent":         {"order"},
	}
	reviewRedirect := guest.request(http.MethodPost, "/pesan/cepat", reviewForm)
	if reviewRedirect.Code != http.StatusSeeOther {
		t.Fatalf("native quick review returned %d: %s", reviewRedirect.Code, reviewRedirect.Body)
	}
	reviewPath, _, _ := strings.Cut(reviewRedirect.Header().Get("Location"), "#")
	reviewKey := strings.TrimPrefix(reviewPath, "/pesan/cepat/")
	reviewRes := guest.request(http.MethodGet, reviewPath, nil)
	expectCheckoutPage(t, reviewRes, http.StatusOK,
		"Kirim via Kantor Pos (Pos Reguler) · DKI Jakarta · Jl. Kebon Sirih No. 5, Jakarta Pusat 10110", "Rp 370.950",
		`action="/checkout/quotes/`+reviewKey+`/reserve/pay"`)
	editReviewRes := guest.request(http.MethodGet, reviewPath+"?ubah=1", nil)
	expectCheckoutPage(t, editReviewRes, http.StatusOK,
		"Pilih varian kerupuk", `value="kantor_pos" selected`, `value="Jakarta Pusat"`, `value="10110"`, "Jl. Kebon Sirih No. 5")
	if strings.Contains(editReviewRes.Body.String(), "Pesanan grosir") {
		t.Fatal("homepage kantor_pos ?ubah=1 rendered Grosir heading")
	}

	// Tampered total is rejected on quick place.
	const area = "Desa/Kel. Gambir, Kec. Gambir"
	for _, picked := range []bool{false, true} {
		form := reviewForm.Clone()
		if picked {
			form.Set("locality", area)
		} else {
			form.Set("address", "Gang!\n"+area)
		}
		res := guest.request(http.MethodPost, "/pesan/cepat", form)
		path, _, _ := strings.Cut(res.Header().Get("Location"), "#")
		key, _, _ := strings.Cut(path, "?")
		edit := key + "?ubah=1"
		if picked {
			edit += "&lookup=1"
		}
		if strings.Contains(path, "lookup=1") != picked {
			t.Fatalf("unexpected lookup flag in %q", path)
		}
		expectCheckoutPage(t, guest.request(http.MethodGet, path, nil), http.StatusOK, area, strings.ReplaceAll(edit, "&", "&amp;"))
		page := guest.request(http.MethodGet, edit, nil)
		expectCheckoutPage(t, page, http.StatusOK, area)
		if strings.Contains(page.Body.String(), "data-lookup") != picked {
			t.Fatalf("wrong locality source for picked=%v", picked)
		}
	}
	placeForm := url.Values{
		"bulat":          {"3"},
		"method":         {"kantor_pos"},
		"province":       {"dki_jakarta"},
		"city":           {"Jakarta Pusat"},
		"postal_code":    {"10110"},
		"address":        {"Jl. Kebon Sirih No. 5"},
		"locality":       {area},
		"payment_method": {"online"},
		"guest_name":     {"Tamu Pos"},
		"contact_phone":  {"081234567890"},
		"intent":         {"place"},
		"key":            {startQuickOrderFixture(t, guest)},
		"total":          {"240000"},
	}
	for _, street := range []string{"", "No 1", "Jakarta Pusat"} {
		invalid := placeForm.Clone()
		invalid.Set("address", street)
		expectCheckoutPage(t, guest.request(http.MethodPost, "/pesan/cepat", invalid), http.StatusBadRequest, kantorPosAddressError, area)
	}
	for _, street := range []string{strings.Repeat("a", 350), "RT 1\n" + area} {
		valid := placeForm.Clone()
		valid.Set("address", street)
		if strings.Contains(street, area) {
			valid.Del("locality")
		}
		// The street passes validation and reaches the tampered-total check.
		accessCode(t, guest.request(http.MethodPost, "/pesan/cepat", valid), http.StatusConflict, "")
	}
	accessCode(t, guest.request(http.MethodPost, "/pesan/cepat", placeForm), http.StatusConflict, "")

	placeForm.Set("total", strconv.Itoa(370_950))
	expectRedirect(t, guest.request(http.MethodPost, "/pesan/cepat", placeForm), payURL)
	guestReturnURL := returnURL
	var destination string
	if err := store.QueryRow("SELECT address FROM orders WHERE id=1").Scan(&destination); err != nil ||
		strings.ReplaceAll(destination, "\r\n", "\n") != "Jl. Kebon Sirih No. 5\n"+area+", Jakarta Pusat 10110" {
		t.Fatalf("Quick Pay destination = %q (%v)", destination, err)
	}

	// Confirm the no-JS review /reserve/pay -> /orders/2/pay -> DOKU payment page redirect.
	reservePay := guest.request(http.MethodPost, "/checkout/quotes/"+reviewKey+"/reserve/pay", nil)
	if reservePay.Code != http.StatusTemporaryRedirect || reservePay.Header().Get("Location") != "/orders/2/pay" {
		t.Fatalf("native review reserve/pay returned %d (%q)", reservePay.Code, reservePay.Header().Get("Location"))
	}
	expectRedirect(t, guest.request(http.MethodPost, "/orders/2/pay", nil), payURL)

	// Signed-in quick-order requires guest_name on kantor_pos and redirects directly to DOKU on quick place.
	signedQuick := browser()
	signedQuick.handler = handler
	legacySession(t, store, signedQuick, 9, "customer")
	badSignedQuick := url.Values{
		"bulat": {"3"}, "method": {"kantor_pos"}, "province": {"dki_jakarta"},
		"city": {"Jakarta Pusat"}, "postal_code": {"10110"}, "address": {"Jl. Kebon Sirih No. 5"},
		"payment_method": {"online"}, "contact_phone": {"081234567890"}, "intent": {"order"},
	}
	expectCheckoutPage(t, signedQuick.request(http.MethodPost, "/pesan/cepat", badSignedQuick), http.StatusBadRequest, "Isi nama penerima, maksimal 100 karakter.")
	signedPlaceForm := url.Values{
		"bulat": {"3"}, "method": {"kantor_pos"}, "province": {"dki_jakarta"},
		"city": {"Jakarta Pusat"}, "postal_code": {"10110"}, "address": {"Jl. Kebon Sirih No. 5"},
		"payment_method": {"online"}, "guest_name": {"Siti Cepat"},
		"contact_phone": {"081234567890"}, "intent": {"place"},
		"key": {startQuickOrderFixture(t, signedQuick)}, "total": {strconv.Itoa(370_950)},
	}
	expectRedirect(t, signedQuick.request(http.MethodPost, "/pesan/cepat", signedPlaceForm), payURL)
	signedReturnURL := returnURL
	var savedMethod, savedProv, savedStatus, savedCheckoutURL string
	var savedAccountID, savedFee, savedTotal, bulatStock int64
	if err := store.QueryRow(`SELECT o.account_id, o.method, o.shipping_province, o.shipping_fee, o.total, o.status, COALESCE(a.checkout_url,''), (SELECT kg FROM online_stock WHERE variant='bulat')
		FROM orders o LEFT JOIN doku_attempts a ON a.order_id=o.id WHERE o.id=3`).
		Scan(&savedAccountID, &savedMethod, &savedProv, &savedFee, &savedTotal, &savedStatus, &savedCheckoutURL, &bulatStock); err != nil ||
		savedAccountID != 9 || savedMethod != "kantor_pos" || savedProv != "dki_jakarta" || savedFee != 130_950 || savedTotal != 370_950 ||
		savedStatus != "pending" || savedCheckoutURL != payURL || bulatStock != 21 {
		t.Fatalf("signed-in quick place SQLite mismatch: acct=%d method=%s prov=%s fee=%d total=%d status=%s url=%q stock=%d err=%v",
			savedAccountID, savedMethod, savedProv, savedFee, savedTotal, savedStatus, savedCheckoutURL, bulatStock, err)
	}

	// Unauthenticated DOKU return view must hide address, destination province, and recipient name.
	for _, tc := range []struct {
		rawURL, recipient string
	}{
		{guestReturnURL, "Tamu Pos"},
		{signedReturnURL, "Siti Cepat"},
	} {
		parsedReturn, err := url.Parse(tc.rawURL)
		if err != nil {
			t.Fatal(err)
		}
		thankYou := stranger.request(http.MethodGet, parsedReturn.RequestURI(), nil)
		expectCheckoutPage(t, thankYou, http.StatusOK, "Kirim via Kantor Pos (Pos Reguler)", "Rp 370.950")
		for _, secretText := range []string{"DKI Jakarta", "Jl. Kebon Sirih", tc.recipient} {
			if strings.Contains(thankYou.Body.String(), secretText) {
				t.Fatalf("unauthenticated DOKU return page for %s leaked %q", tc.recipient, secretText)
			}
		}
	}
}

func TestKantorPosShippingPolicyAndCatalogFeed(t *testing.T) {
	t.Setenv("NARITA_PUBLIC_URL", "https://shop.example.com")
	t.Setenv("NARITA_SEARCH_INDEXING", "true")
	_, browser := authFixture(t, nil)
	guest := browser()

	policy := guest.request(http.MethodGet, "/policies/shipping-policy", nil)
	if policy.Code != http.StatusOK {
		t.Fatalf("shipping policy returned %d", policy.Code)
	}
	body := policy.Body.String()
	for _, prov := range kantorPosProvinces {
		if !strings.Contains(body, prov.Name) || !strings.Contains(body, prov.PostalCode) {
			t.Errorf("shipping policy missing province %s (%s)", prov.Name, prov.PostalCode)
		}
	}

	feed := guest.request(http.MethodGet, "/feeds/products.json", nil)
	if feed.Code != http.StatusOK {
		t.Fatalf("products.json returned %d", feed.Code)
	}
	var payload struct {
		Shipping []struct {
			Method           string              `json:"method"`
			OriginPostalCode string              `json:"originPostalCode"`
			ProvincesCovered int                 `json:"provincesCovered"`
			MinKg            int64               `json:"minKg"`
			MaxKg            int64               `json:"maxKg"`
			Provinces        []kantorPosProvince `json:"provinces"`
		} `json:"shipping"`
	}
	if err := json.Unmarshal(feed.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, item := range payload.Shipping {
		if item.Method == "kantor_pos" {
			found = true
			if item.OriginPostalCode != "29663" || item.ProvincesCovered != 38 || item.MinKg != 1 || item.MaxKg != 50 || len(item.Provinces) != 38 {
				t.Fatalf("unexpected kantor_pos feed payload: %+v", item)
			}
		}
	}
	if !found {
		t.Fatal("products.json missing kantor_pos shipping entry")
	}
}

func TestPostalDestinationSearch(t *testing.T) {
	configureDokuCheckoutFixture(t)
	store, browser := authFixture(t, nil)
	if _, err := store.Exec("UPDATE online_stock SET kg=30"); err != nil {
		t.Fatal(err)
	}
	guest := browser()
	for _, path := range []string{"/", "/grosir", "/pesan/checkout?bulat=2"} {
		expectCheckoutPage(t, guest.request(http.MethodGet, path, nil), http.StatusOK,
			`id="postal-query"`, `name="province"`, `name="city"`, `name="postal_code"`)
	}
	for _, tc := range []struct{ q, want string }{
		{"moro timur 29663", `"ProvinceCode":"kepulauan_riau"`},
		{"98383 kasi baru", `"ProvinceCode":""`},
		{"00000", "[]"},
		{"12", "[]"},
	} {
		res := guest.request(http.MethodGet, "/pesan/kode-pos?q="+url.QueryEscape(tc.q), nil)
		if res.Code != http.StatusOK || !strings.Contains(res.Body.String(), tc.want) {
			t.Errorf("lookup %q: %d %s", tc.q, res.Code, res.Body)
		}
	}
	for _, q := range []string{strings.Repeat("a", 81), "%FF"} {
		if res := guest.request(http.MethodGet, "/pesan/kode-pos?q="+q, nil); res.Code != http.StatusBadRequest {
			t.Errorf("invalid query returned %d", res.Code)
		}
	}
}
