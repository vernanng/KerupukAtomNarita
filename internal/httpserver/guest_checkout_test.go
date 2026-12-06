package httpserver

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"example.com/go-web-app/internal/doku"
	"example.com/go-web-app/internal/xendit"
)

func TestGuestCheckout(t *testing.T) {
	for _, sandbox := range []bool{false, true} {
		provider := "Xendit"
		if sandbox {
			provider = "DOKU Sandbox"
		}
		t.Run(provider, func(t *testing.T) {
			t.Setenv("NARITA_DOKU_MODE", "")
			t.Setenv("XENDIT_SECRET_KEY", "fixture-only")
			t.Setenv("XENDIT_WEBHOOK_TOKEN", "fixture-token")
			t.Setenv("XENDIT_BUSINESS_ID", "fixture-merchant")
			t.Setenv("NARITA_PUBLIC_URL", "https://shop.example")
			t.Setenv("NARITA_XENDIT_CALLBACK_READY", "true")
			store, browser := authFixture(t, nil)
			guest, other, customer, staff := browser(), browser(), browser(), browser()
			legacySession(t, store, customer, 31, "customer")
			legacySession(t, store, staff, 32, "staff")
			exec := func(q string) {
				t.Helper()
				if _, err := store.Exec(q); err != nil {
					t.Fatal(err)
				}
			}
			exec(`UPDATE online_stock SET kg=30 WHERE variant='bulat';
				INSERT INTO moro_delivery_eligibility VALUES (31);
				INSERT INTO orders(id,account_id,method,address,subtotal,shipping_fee,total,total_kg,created_at,expires_at,request_key,status)
				VALUES(1,31,'batam','Alamat lama',1680000,50000,1730000,21,1000,1900,'history','paid'),
				      (2,31,'moro','Alamat Moro lama',80000,0,80000,1,1000,1900,'moro-history','paid');
				INSERT INTO delivery_quotes(id,account_id,cart,method,address,subtotal,shipping_fee,total_kg,created_at)
				VALUES('prior-moro',31,'bulat=1','moro','Alamat Moro lama',80000,0,1,unixepoch());`)

			const merchant, secret = "fixture-merchant", "fixture-payment-key"
			const origin, order = "https://shop.example", "/orders/3"
			const expected = 6 * 80000
			var starts int
			var xenditSession xendit.Session
			var dokuOrder doku.Order
			var dokuRequestID string
			x := &payments{store: store, client: xendit.Client{Key: secret}, business: merchant, token: "fixture-token", origin: origin}
			x.client.HTTP = &http.Client{Transport: xenditTransport(func(r *http.Request) (*http.Response, error) {
				starts++
				var input struct {
					Reference string `json:"reference_id"`
					Return    string `json:"success_return_url"`
					Amount    int64  `json:"amount"`
				}
				if err := json.NewDecoder(r.Body).Decode(&input); err != nil || input.Amount != expected || input.Return != origin+order {
					t.Fatalf("unexpected Xendit order %v (%v)", input, err)
				}
				xenditSession = xendit.Session{ID: "ps-guest", Reference: input.Reference, Amount: expected, Type: "PAY", Status: "ACTIVE", Currency: "IDR", BusinessID: merchant, URL: "https://dev.xen.to/guest"}
				raw, _ := json.Marshal(xenditSession)
				return &http.Response{StatusCode: 201, Body: io.NopCloser(bytes.NewReader(raw))}, nil
			})}
			payLink := "https://dev.xen.to/guest"
			handler := guest.handler
			if sandbox {
				payLink = "https://staging.doku.com/checkout-link-v2/guest"
				d := &dokuPayments{store: store, origin: origin, ready: true, client: doku.Client{Merchant: merchant, Secret: secret}}
				d.client.Transport = xenditTransport(func(r *http.Request) (*http.Response, error) {
					starts++
					var input struct {
						Order struct {
							doku.Order
							Return string `json:"callback_url"`
						} `json:"order"`
					}
					if err := json.NewDecoder(r.Body).Decode(&input); err != nil || input.Order.Amount != expected || input.Order.Return != origin+order {
						t.Fatalf("unexpected DOKU order %v (%v)", input, err)
					}
					dokuOrder, dokuRequestID = input.Order.Order, r.Header.Get("Request-Id")
					stamp := r.Header.Get("Request-Timestamp")
					raw, _ := json.Marshal(map[string]any{"response": map[string]any{"order": dokuOrder, "payment": map[string]string{"url": payLink}}})
					header := make(http.Header)
					header.Set("Client-Id", merchant)
					header.Set("Request-Id", dokuRequestID)
					header.Set("Response-Timestamp", stamp)
					header.Set("Signature", fixtureDokuSign(secret, merchant, dokuRequestID, stamp, r.URL.Path, raw, true))
					return &http.Response{StatusCode: 200, Header: header, Body: io.NopCloser(bytes.NewReader(raw))}, nil
				})
				var err error
				handler, err = serverWithDoku(store, nil, "", d)
				if err != nil {
					t.Fatal(err)
				}
			} else {
				routes := http.NewServeMux()
				routes.HandleFunc("POST /orders/{id}/pay", x.pay)
				routes.Handle("/", handler)
				handler = protectBrowserWrites(routes)
			}
			for _, b := range []*authBrowser{guest, other, customer, staff} {
				b.handler = handler
			}
			check := func(b *authBrowser, method, path string, form url.Values, status int, want string) *httptest.ResponseRecorder {
				t.Helper()
				r := b.request(method, path, form)
				accessCode(t, r, status, want)
				return r
			}
			one := check(guest, "GET", "/pesan/checkout?bulat=1", nil, 200, "Pesan sebagai tamu")
			for _, want := range []string{`autocomplete="name"`, `type="tel"`, `next=%2Fpesan%2Fcheckout%3Fbulat%3D1`} {
				accessCode(t, one, 200, want)
			}
			if cookie := guest.cookies[guestCheckoutCookie]; cookie == nil || !cookie.HttpOnly || cookie.SameSite != http.SameSiteLaxMode {
				t.Fatal("missing browser-bound checkout cookie")
			}
			for _, b := range []*authBrowser{guest, customer} {
				five := check(b, "GET", "/pesan/checkout?bulat=5", nil, 200, "Ambil di toko Narita")
				if strings.Contains(five.Body.String(), `value="moro"`) {
					t.Fatal("Moro offered at exactly 5 kg")
				}
				check(b, "GET", "/pesan/checkout?bulat=6", nil, 200, `value="moro"`)
				check(b, "GET", "/pesan/checkout?bulat=20", nil, 200, "Batam · Rp 40.000")
			}
			check(other, "GET", "/pesan/checkout?bulat=6", nil, 200, "Pesan sebagai tamu")
			page := check(guest, "GET", "/pesan/checkout?bulat=6", nil, 200, `value="moro"`)
			key := regexp.MustCompile(`name="key" value="([a-f0-9]{32})"`).FindStringSubmatch(page.Body.String())
			if len(key) != 2 {
				t.Fatal("guest checkout is missing the quote key")
			}
			form := url.Values{"key": {key[1]}, "bulat": {"5"}, "method": {"moro"}, "address": {"Alamat tamu privat"}, "guest_name": {"Tamu Contoh"}, "contact_phone": {"081234567890"}, "total": {"1"}}
			check(guest, "POST", "/checkout/quotes", form, 400, moroDeliveryError)
			form.Set("bulat", "6")
			form.Set("contact_phone", "invalid")
			check(guest, "POST", "/checkout/quotes", form, 400, `href="#contact-phone"`)
			form.Set("contact_phone", "081234567890")
			quote := "/checkout/quotes/" + key[1]
			expectRedirect(t, guest.request("POST", "/checkout/quotes", form), quote)
			expectRedirect(t, guest.request("POST", "/checkout/quotes", form), quote)
			check(guest, "GET", quote, nil, 200, "Rp 480.000")
			check(other, "GET", quote, nil, 404, "")
			check(other, "POST", quote+"/reserve", nil, 404, "")
			check(customer, "GET", "/checkout/quotes/prior-moro", nil, 200, moroDeliveryError)
			expectRedirect(t, customer.request("POST", "/checkout/quotes/prior-moro/reserve", nil), "/checkout/quotes/prior-moro")
			for range 2 {
				expectRedirect(t, guest.request("POST", quote+"/reserve", nil), order)
			}
			check(guest, "GET", order+"?status=SUCCESS", nil, 200, "Menunggu pembayaran")
			for _, b := range []*authBrowser{other, customer} {
				check(b, "GET", order, nil, 404, "")
				check(b, "POST", order+"/pay", nil, 404, "")
			}
			for _, path := range []string{"/bon/1/bayar", "/bon/1/periksa"} {
				check(guest, "POST", path, url.Values{"amount": {"1"}}, 401, "")
			}
			check(guest, "GET", "/orders", nil, 303, "")
			for range 2 {
				expectRedirect(t, guest.request("POST", order+"/pay", nil), payLink)
			}
			if starts != 1 {
				t.Fatalf("started %d provider checkouts", starts)
			}
			check(guest, "GET", order, nil, 200, "Menunggu pembayaran")
			for range 2 {
				var req *http.Request
				if sandbox {
					now := time.Now().UTC()
					raw := dokuTestEvent(dokuOrder.Reference, dokuRequestID, "SUCCESS", "", expected, "IDR", "VIRTUAL_ACCOUNT_DOKU", now)
					req = httptest.NewRequest("POST", testOrigin+doku.NotificationPath, bytes.NewReader(raw))
					stamp := now.Format(time.RFC3339)
					req.Header.Set("Client-Id", merchant)
					req.Header.Set("Request-Id", "guest-payment")
					req.Header.Set("Request-Timestamp", stamp)
					req.Header.Set("Signature", fixtureDokuSign(secret, merchant, "guest-payment", stamp, doku.NotificationPath, raw, false))
				} else {
					xenditSession.Status, xenditSession.PaymentID = "COMPLETED", "py-guest"
					raw, _ := json.Marshal(map[string]any{"event": "payment_session.completed", "business_id": merchant, "data": xenditSession})
					req = httptest.NewRequest("POST", testOrigin+"/webhooks/xendit", bytes.NewReader(raw))
					req.Header.Set("x-callback-token", x.token)
				}
				rec := httptest.NewRecorder()
				handler.ServeHTTP(rec, req)
				accessCode(t, rec, 200, "")
			}
			check(guest, "GET", order, nil, 200, "Lunas")
			check(staff, "GET", "/staff/orders", nil, 200, "Tamu · Tamu Contoh")
			check(staff, "POST", "/staff/orders/3/fulfill", url.Values{"action": {"dispatched"}}, 303, "")
			check(guest, "GET", order, nil, 200, "Dikirim")
			check(customer, "GET", "/orders/1", nil, 200, "Rp 1.730.000")
			check(customer, "GET", "/orders/2", nil, 200, "Antar di Kecamatan Moro")
			for _, result := range []struct {
				query string
				want  int
			}{
				{"SELECT total FROM orders WHERE id=3 AND account_id IS NULL AND shipping_fee=0 AND method='moro'", expected},
				{"SELECT SUM(kg*unit_price) FROM order_lines WHERE order_id=3", expected},
				{"SELECT kg FROM online_stock WHERE variant='bulat'", 30 - 6},
				{"SELECT COUNT(*) FROM orders WHERE account_id IS NULL", 1},
				{"SELECT COUNT(*) FROM delivery_quotes WHERE account_id IS NULL", 1},
				{"SELECT COUNT(*) FROM moro_paid_weights WHERE order_id=3", 0},
				{"SELECT COUNT(*) FROM order_alerts WHERE order_id=3 AND kind='paid'", 1},
			} {
				var got int
				if err := store.QueryRow(result.query).Scan(&got); err != nil || got != result.want {
					t.Errorf("%s = %d, want %d (%v)", result.query, got, result.want, err)
				}
			}
		})
	}
}
