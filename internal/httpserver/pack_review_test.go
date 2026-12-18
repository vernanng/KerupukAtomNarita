package httpserver

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
)

func TestMixedPackReview(t *testing.T) {
	store, browser := authFixture(t, nil)
	accessExec(t, store, "UPDATE online_stock SET kg=1, grams=1500 WHERE variant='bulat'")
	mux := http.NewServeMux()
	registerIOSOrders(mux, store, &dokuPayments{ready: true}, nil)
	const payload = `{"items":[{"variant":"bulat","quantity":1,"pack_grams":1000},{"variant":"bulat","quantity":1,"pack_grams":500}],"delivery_method":"kantor_pos","recipient_name":"Dian","whatsapp":"081234567890","province":"dki_jakarta","city":"Jakarta Pusat","postal_code":"10110","address":"Jalan Merdeka No. 5"}`
	var legacy map[string]any
	iosOrderRequest(t, mux, "POST", "/checkout/quotes", payload, nil, 201, &legacy)
	if _, ok := legacy["items"]; ok {
		t.Fatal("unexpected items on legacy quote")
	}
	var q iosQuoteResponse
	iosOrderRequest(t, mux, "POST", "/checkout/quotes?include=items", payload, nil, 201, &q)
	if len(q.Items) != 2 || q.Items[0] != (iosOrderItem{iosCartItem{"bulat", 1, 500}, 60000}) ||
		q.Items[1] != (iosOrderItem{iosCartItem{"bulat", 1, 1000}, 120000}) ||
		q.Subtotal != 180000 || q.ShippingFee != 87300 || q.Total != 267300 {
		t.Fatalf("unexpected pack breakdown: %+v", q)
	}

	guest := browser()
	form := url.Values{"intent": {"order"}, "bulat": {"1"}, "bulat-500g": {"1"}, "method": {"pickup"}, "payment_method": {"at_pickup"}, "guest_name": {"Dian"}, "contact_phone": {"081234567890"}}
	res := guest.request("POST", "/pesan/cepat", form)
	if res.Code != http.StatusSeeOther {
		t.Fatalf("review redirect %d: %.240s", res.Code, res.Body.String())
	}
	key := strings.TrimSuffix(strings.TrimPrefix(res.Header().Get("Location"), "/pesan/cepat/"), "#quick-order")
	paths := []string{"/checkout/quotes/" + key, "/pesan/cepat/" + key}
	for _, path := range paths {
		expectCheckoutPage(t, guest.request("GET", path, nil), 200, "1,5 kg", "Rp 60.000", "Rp 120.000", "Rp 180.000", key+"/reserve")
	}
	accessExec(t, store, "UPDATE online_stock SET grams=1000 WHERE variant='bulat'")
	iosOrderRequest(t, mux, "POST", "/checkout/quotes?include=items", payload, nil, 409, nil)
	for _, path := range paths {
		page := guest.request("GET", path, nil)
		expectCheckoutPage(t, page, 200, "Stok tidak cukup untuk Bulat", "Rp 180.000")
		if strings.Contains(page.Body.String(), key+"/reserve") {
			t.Fatal("reservation still offered with insufficient shared stock")
		}
	}
}
