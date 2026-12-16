package httpserver

import (
	"net/http"
	"net/url"
	"testing"
)

func TestCanonicalInquiryNote(t *testing.T) {
	_, newBrowser := authFixture(t, nil)
	guest := newBrowser()
	const note = "A & B"
	want := storeWhatsAppURL + "?text=" + url.QueryEscape(genericInquiry+"\nCatatan pertanyaan: "+note)

	form := url.Values{"basket": {"1"}, "inquiry_note": {"  " + note + "  "}}
	expectRedirect(t, guest.request(http.MethodGet, "/grosir/whatsapp?"+form.Encode(), nil), want)

	form.Del("basket")
	form.Set("intent", "grosir_whatsapp")
	expectRedirect(t, guest.request(http.MethodPost, "/pesan/cepat", form), want)
}

func TestWholesaleDraftPreservesLiteralNote(t *testing.T) {
	const note = "Label %2B + A  B 📦 / #7"
	const want = "Halo Narita, saya ingin meminta penawaran grosir untuk Kerupuk Atom Narita berikut:\n- Panjang, 1 kg: 2 kemasan\nCatatan pesanan: " + note + "\nKota tujuan: Batam\nMohon informasi ongkir ke Batam."
	_, newBrowser := authFixture(t, nil)
	for _, method := range []string{http.MethodGet, http.MethodPost} {
		t.Run(method, func(t *testing.T) {
			form := url.Values{"panjang": {"2"}, "inquiry_note": {note}, "delivery_city": {"Batam"}}
			path := "/pesan/cepat"
			if method == http.MethodGet {
				form.Set("basket", "1")
				path = "/grosir/whatsapp?" + form.Encode()
				form = nil
			} else {
				form.Set("intent", "grosir_whatsapp")
			}
			res := newBrowser().request(method, path, form)
			expectRedirect(t, res, "https://wa.me/6281268415522?text="+url.QueryEscape(want))
		})
	}
}

func TestInquiryNoteRejectsAmbiguousFields(t *testing.T) {
	_, newBrowser := authFixture(t, nil)
	guest := newBrowser()
	for _, form := range []url.Values{
		{"inquiry_note": {"first", "second"}},
		{"order_note": {"first", "second"}},
		{"inquiry_note": {""}, "order_note": {"second"}},
		{"inquiry_note": {"both"}, "order_note": {"both"}},
		{"inquiry_note": {"left\u2028right"}},
	} {
		form.Set("basket", "1")
		accessCode(t, guest.request(http.MethodGet, "/grosir/whatsapp?"+form.Encode(), nil), http.StatusBadRequest, "")
		form.Del("basket")
		form.Set("intent", "grosir_whatsapp")
		accessCode(t, guest.request(http.MethodPost, "/pesan/cepat", form), http.StatusBadRequest, "")
	}
}
