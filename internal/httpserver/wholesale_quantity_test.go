package httpserver

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestWholesaleWholePackSpellings(t *testing.T) {
	_, newBrowser := authFixture(t, nil)
	guest := newBrowser()
	for raw, want := range map[string]string{
		"2.0": "2", "2e1": "20", ".025e+3": "25", "0200e-2": "2",
		"42949672950E-1": "4294967295", "-0.0": "0", "0e999999999999": "0", "": "0",
	} {
		t.Run(raw, func(t *testing.T) {
			q := url.Values{"basket": {"1"}, "panjang": {raw}}
			message := genericInquiry
			canonical := "/grosir?basket=1"
			if want != "0" {
				message = "Halo Narita, saya ingin meminta penawaran grosir untuk Kerupuk Atom Narita berikut:\n- Panjang, 1 kg: " + want + " kemasan"
				canonical += "&panjang=" + want
			}
			location := storeWhatsAppURL + "?text=" + url.QueryEscape(message)
			expectRedirect(t, guest.request("GET", "/grosir/whatsapp?"+q.Encode(), nil), location)
			page := guest.request("GET", "/grosir?"+q.Encode(), nil)
			accessCode(t, page, http.StatusOK, `name="basket" value="1"`)
			if want != "0" {
				accessCode(t, page, http.StatusOK, `name="panjang" value="`+want+`"`)
			}
			q.Del("basket")
			q.Set("intent", "grosir")
			expectRedirect(t, guest.request("POST", "/pesan/cepat", q), canonical)
			q.Set("intent", "grosir_whatsapp")
			expectRedirect(t, guest.request("POST", "/pesan/cepat", q), location)
		})
	}
	for _, raw := range []string{"2.1", "2.0000000000000000001", "4294967295.0000000001", "42.94967296e8", "-1", "0x10", ".", "2.", "+2", "1e-999999999999", "1e" + strings.Repeat("9", 1000)} {
		q := url.Values{"basket": {"1"}, "panjang": {raw}}
		accessCode(t, guest.request("GET", "/grosir/whatsapp?"+q.Encode(), nil), http.StatusBadRequest, "")
		q.Del("basket")
		q.Set("intent", "grosir_whatsapp")
		accessCode(t, guest.request("POST", "/pesan/cepat", q), http.StatusBadRequest, "")
	}
	for _, values := range []url.Values{
		{"panjang": {"2.0", "2"}},
		{"warna-warni-bulat": {"2e1"}, "warna-warna-bulat": {"20"}},
		{"panjang": {"2.0"}, "unknown": {"3.0"}},
	} {
		if readWholesaleCart(values).Error == "" {
			t.Fatalf("accepted ambiguous or unknown fields: %v", values)
		}
	}
	if readCart(url.Values{"panjang": {"2.0"}}).Error == "" {
		t.Fatal("retail accepted a decimal spelling")
	}
}

func TestWholesaleRecoveryOnlyReflectsAnUnambiguousHTMLForm(t *testing.T) {
	_, newBrowser := authFixture(t, nil)
	guest := newBrowser()
	const private = "only-for-wholesale"
	const fraction = "2.0000000000000000001"
	for _, form := range []url.Values{
		{"unknown": {"value"}},
		{"panjang": {fraction, "2"}},
		{"warna-warni-bulat": {"2"}, "warna-warna-bulat": {"2"}},
		{"order_note": {"legacy"}},
		{"delivery_city": {"city", "duplicate"}},
		{"delivery_city": {"city\ninvalid"}},
	} {
		form.Set("intent", "grosir_whatsapp")
		form.Set("inquiry_note", private)
		if !form.Has("panjang") {
			form.Set("panjang", fraction)
		}
		req := httptest.NewRequest(http.MethodPost, testOrigin+"/pesan/cepat", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("Origin", testOrigin)
		req.Header.Set("Accept", "text/html")
		rec := httptest.NewRecorder()
		guest.handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest || !strings.HasPrefix(rec.Header().Get("Content-Type"), "text/plain") || strings.Contains(rec.Body.String(), private) {
			t.Fatal("ambiguous or invalid input rendered a recovery form")
		}
	}
	plain := guest.request(http.MethodPost, "/pesan/cepat", url.Values{
		"intent": {"grosir_whatsapp"}, "panjang": {fraction}, "inquiry_note": {private},
	})
	if plain.Code != http.StatusBadRequest || !strings.HasPrefix(plain.Header().Get("Content-Type"), "text/plain") || strings.Contains(plain.Body.String(), private) {
		t.Fatal("non-HTML client received shopper details")
	}
}
