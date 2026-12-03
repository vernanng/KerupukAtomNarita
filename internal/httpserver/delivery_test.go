package httpserver

import (
	"net/url"
	"testing"
)

func TestShippingQuotes(t *testing.T) {
	for _, tc := range []struct {
		kg, method, address string
		eligible            bool
		want                int64
		invalid             bool
	}{
		{"20", "batam", "Batam Kota", false, 0, true}, {"21", "batam", "Batam Kota", false, 1730000, false},
		{"1", "pickup", "", false, 80000, false}, {"1", "moro", "Moro", false, 0, true}, {"1", "moro", "Moro", true, 80000, false},
		{"21", "batam", "  ", false, 0, true}, {"1", "unknown", "", true, 0, true},
	} {
		b := readCart(url.Values{"bulat": {tc.kg}, "shipping_fee": {"0"}, "total": {"1"}})
		opt := deliveryOptions{SignedIn: true, Moro: tc.eligible, Batam: b.kilograms() > 20}
		q, err := newQuote(b, opt, tc.method, tc.address)
		if (err != nil) != tc.invalid || (!tc.invalid && q.Total != tc.want) {
			t.Fatalf("%+v: quote=%+v err=%v", tc, q, err)
		}
	}
}
