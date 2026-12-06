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
			      (2,31,'moro','Alamat Moro lama',480000,0,480000,6,1000,1900,'moro-history','paid');
				INSERT INTO order_lines(order_id,variant,kg,unit_price) VALUES(2,'bulat',6,80000);
				INSERT INTO delivery_quotes(id,account_id,cart,method,address,subtotal,shipping_fee,total_kg,created_at)
				VALUES('prior-moro',31,'bulat=20','moro','Alamat Moro lama',1600000,0,20,unixepoch()),
				      ('moro-history',31,'bulat=6','moro','Alamat Moro lama',480000,0,6,unixepoch());`)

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
			keyPattern := regexp.MustCompile(`name="key" value="([a-f0-9]{32})"`)
			noMoroChoice := func(w *httptest.ResponseRecorder) {
				t.Helper()
				for _, obsolete := range []string{`value="moro"`, "Antar di Kecamatan Moro · gratis", "pesanan di atas 5 kg"} {
					if strings.Contains(w.Body.String(), obsolete) {
						t.Errorf("checkout offers obsolete delivery: %q", obsolete)
					}
				}
			}
			makeMoroForm := func(b *authBrowser, path, kg string) url.Values {
				t.Helper()
				page := check(b, "GET", path+"?bulat="+kg, nil, 200, "Ambil di toko Narita, Moro · gratis")
				noMoroChoice(page)
				if kg == "20" {
					accessCode(t, page, 200, "Batam · Rp 40.000")
				} else if strings.Contains(page.Body.String(), `name="address"`) {
					t.Fatal("a pickup-only cart requests a delivery address")
				}
				key := keyPattern.FindStringSubmatch(page.Body.String())
				if len(key) != 2 {
					t.Fatal("checkout is missing the quote key")
				}
				form := url.Values{"key": {key[1]}, "bulat": {kg}, "method": {"moro"}, "address": {"Alamat tamu privat"}, "guest_name": {"Tamu Contoh"}, "contact_phone": {"081234567890"}, "total": {"1"}}
				rejected := check(b, "POST", "/checkout/quotes", form, 400, moroDeliveryError)
				noMoroChoice(rejected)
				if strings.Contains(rejected.Body.String(), form.Get("address")) {
					t.Fatal("disabled Moro address carried over to another delivery method")
				}
				return form
			}
			form := makeMoroForm(guest, "/pesan/checkout", "6")
			makeMoroForm(customer, "/checkout", "20")
			check(customer, "GET", "/pesan/checkout?bulat=20&method=moro", nil, 400, invalidVariant)
			check(other, "GET", "/pesan/checkout?bulat=6", nil, 200, "Pesan sebagai tamu")

			if _, err := store.Exec(`INSERT INTO delivery_quotes(id,guest_browser_hash,guest_name,contact_phone,cart,method,address,subtotal,shipping_fee,total_kg,created_at)
				VALUES('guest-moro',?,'Tamu Contoh','6281234567890','bulat=20','moro','Alamat Moro lama',1600000,0,20,unixepoch())`,
				hash(guest.cookies[guestCheckoutCookie].Value)); err != nil {
				t.Fatal(err)
			}
			for b, staleQuote := range map[*authBrowser]string{guest: "/checkout/quotes/guest-moro", customer: "/checkout/quotes/prior-moro"} {
				review := check(b, "GET", staleQuote, nil, 200, moroDeliveryError)
				if strings.Contains(review.Body.String(), "Buat pesanan</button>") {
					t.Fatal("an unreserved Moro quote offers order creation")
				}
				if strings.Contains(review.Body.String(), "<h2>Pembayaran</h2>") {
					t.Fatal("a stale Moro quote shows payment instructions")
				}
				expectRedirect(t, b.request("POST", staleQuote+"/reserve", nil), staleQuote)
				edit := check(b, "GET", staleQuote+"?ubah=1", nil, 200, moroDeliveryError)
				noMoroChoice(edit)
				for _, want := range []string{`value="pickup" required checked`, `name="bulat" value="20"`, "Batam · Rp 40.000"} {
					accessCode(t, edit, 200, want)
				}
				if keyPattern.FindString(edit.Body.String()) == "" || strings.Contains(edit.Body.String(), "Alamat Moro lama") {
					t.Fatal("editing a stale quote needs a new form without its old delivery address")
				}
			}
			check(other, "GET", "/checkout/quotes/guest-moro", nil, 404, "")
			check(other, "GET", "/checkout/quotes/moro-history", nil, 404, "")
			expectRedirect(t, customer.request("GET", "/checkout/quotes/moro-history", nil), "/orders/2")
			expectRedirect(t, customer.request("POST", "/checkout/quotes/moro-history/reserve", nil), "/orders/2")
			for query, want := range map[string]int{
				"SELECT COUNT(*) FROM delivery_quotes":              3,
				"SELECT COUNT(*) FROM orders":                       2,
				"SELECT kg FROM online_stock WHERE variant='bulat'": 30,
			} {
				var got int
				if err := store.QueryRow(query).Scan(&got); err != nil || got != want {
					t.Fatalf("%s = %d, want %d (%v)", query, got, want, err)
				}
			}

			form.Set("method", "pickup")
			form.Set("contact_phone", "invalid")
			check(guest, "POST", "/checkout/quotes", form, 400, `href="#contact-phone"`)
			form.Set("contact_phone", "081234567890")
			quote := "/checkout/quotes/" + form.Get("key")
			expectRedirect(t, guest.request("POST", "/checkout/quotes", form), quote)
			expectRedirect(t, guest.request("POST", "/checkout/quotes", form), quote)
			review := check(guest, "GET", quote, nil, 200, "Rp 480.000")
			paymentCopy := "Bayar total dari halaman pesanan. Setelah pesanan dibuat, stok disisihkan selama 15 menit."
			if !sandbox {
				paymentCopy = provider + " · " + paymentCopy
			}
			accessCode(t, review, 200, "<h2>Pembayaran</h2><p>"+paymentCopy+"</p>")
			check(other, "GET", quote, nil, 404, "")
			check(other, "POST", quote+"/reserve", nil, 404, "")
			for range 2 {
				expectRedirect(t, guest.request("POST", quote+"/reserve", nil), order)
			}
			orderPage := check(guest, "GET", order+"?status=SUCCESS", nil, 200, "Menunggu pembayaran")
			accessCode(t, orderPage, 200, "Bayar dengan "+provider+"</button>")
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
			queue := check(staff, "GET", "/staff/orders", nil, 200, "Tamu · Tamu Contoh")
			accessCode(t, queue, 200, "Antar di Moro · Alamat Moro lama")
			check(staff, "POST", "/staff/orders/3/fulfill", url.Values{"action": {"pickup_ready"}}, 303, "")
			check(guest, "GET", order, nil, 200, "Siap diambil")
			check(staff, "POST", "/staff/orders/2/fulfill", url.Values{"action": {"dispatched"}}, 303, "")
			check(customer, "GET", "/orders/1", nil, 200, "Rp 1.730.000")
			history := check(customer, "GET", "/orders/2", nil, 200, "Antar di Kecamatan Moro · Alamat Moro lama")
			accessCode(t, history, 200, "Rp 480.000")
			accessCode(t, history, 200, "Dikirim")
			for _, result := range []struct {
				query string
				want  int
			}{
				{"SELECT total FROM orders WHERE id=3 AND account_id IS NULL AND shipping_fee=0 AND method='pickup' AND address=''", expected},
				{"SELECT total FROM orders WHERE id=2 AND shipping_fee=0 AND method='moro' AND status='paid'", 6 * 80_000},
				{"SELECT SUM(kg*unit_price) FROM order_lines WHERE order_id=3", expected},
				{"SELECT kg FROM online_stock WHERE variant='bulat'", 30 - 6},
				{"SELECT COUNT(*) FROM orders WHERE account_id IS NULL", 1},
				{"SELECT COUNT(*) FROM delivery_quotes WHERE account_id IS NULL", 2},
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
