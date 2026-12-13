package httpserver

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"example.com/go-web-app/internal/sqlite"
)

func BenchmarkHTMXFragment(b *testing.B) {
	store, err := sqlite.OpenStorefront(filepath.Join(b.TempDir(), "fragments.db"), "")
	if err != nil {
		b.Fatal(err)
	}
	b.Cleanup(func() { store.Close() })

	owner := strings.Repeat("a", 64)
	customer := strings.Repeat("b", 64)
	_, err = store.Exec(`
		UPDATE online_stock SET kg=50;
		INSERT INTO accounts(id,phone,customer_name) VALUES
			(1,'62811111111','Owner'),(2,'62822222222','Nina');
		INSERT INTO orders(id,account_id,method,address,subtotal,shipping_fee,total,total_kg,created_at,expires_at,request_key,status,payment_method)
			VALUES(41,2,'pickup','',80000,0,80000,1,1000,0,'bench-order','pickup_unpaid','at_pickup');
		INSERT INTO order_lines(order_id,variant,kg,unit_price) VALUES(41,'bulat',1,80000);
		INSERT INTO owner_access(id,email,subject,account_id) VALUES(1,'owner@example.test','benchmark-owner',1);
	`)
	if err != nil {
		b.Fatal(err)
	}
	if _, err := store.Exec("INSERT INTO sessions VALUES (?,1,unixepoch()+3600),(?,2,unixepoch()+3600)", hash(owner), hash(customer)); err != nil {
		b.Fatal(err)
	}
	if _, err := store.Exec("INSERT INTO managed_access_sessions VALUES(?,unixepoch())", hash(owner)); err != nil {
		b.Fatal(err)
	}
	handler, err := serverWithAuthAndDoku(store, nil, nil, "", nil)
	if err != nil {
		b.Fatal(err)
	}

	for _, tc := range []struct {
		name, path, cookie, marker string
		account                    int
	}{
		{"shop", "/pesan?bulat=1", "", `data-basket="shop"`, 0},
		{"cart", "/pesan/keranjang?bulat=1", "", `data-basket="cart"`, 0},
		{"stock", "/admin/stok?simpan=1", owner, "Online stock saved.", 1},
		{"customer-orders", "/masuk?view=unpaid", customer, "/orders/41", 2},
		{"owner-orders", "/admin?view=pickup", owner, "Order #41", 1},
	} {
		b.Run(tc.name, func(b *testing.B) {
			for _, mode := range []string{"full", "fragment"} {
				b.Run(mode, func(b *testing.B) {
					req := httptest.NewRequest(http.MethodGet, tc.path, nil)
					if tc.cookie != "" {
						req.AddCookie(&http.Cookie{Name: sessionCookie, Value: tc.cookie})
					}
					fragment := mode == "fragment"
					if fragment {
						req.Header.Set("HX-Request", "true")
						req.Header.Set("Narita-Fragment", tc.name)
						req.Header.Set("Narita-Account", strconv.Itoa(tc.account))
					}
					render := func() *httptest.ResponseRecorder {
						res := httptest.NewRecorder()
						handler.ServeHTTP(res, req.Clone(req.Context()))
						return res
					}
					sample := render()
					if sample.Code != http.StatusOK || !bytes.Contains(sample.Body.Bytes(), []byte(tc.marker)) {
						b.Fatalf("%s returned HTTP %d or missing %q", tc.path, sample.Code, tc.marker)
					}
					doc := bytes.Contains(sample.Body.Bytes(), []byte("<!doctype html>"))
					if doc == fragment || (sample.Header().Get("HX-Reselect") != "") != fragment {
						b.Fatalf("%s returned wrong representation, doctype=%t HX-Reselect=%q", tc.path, doc, sample.Header().Get("HX-Reselect"))
					}

					b.ReportAllocs()
					for b.Loop() {
						render()
					}
					b.ReportMetric(float64(sample.Body.Len()), "response-B/op")
				})
			}
		})
	}
}
