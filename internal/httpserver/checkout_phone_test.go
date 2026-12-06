package httpserver

import (
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"
)

func TestCheckoutRequiresWhatsApp(t *testing.T) {
	t.Setenv("NARITA_DOKU_MODE", "")
	t.Setenv("XENDIT_SECRET_KEY", "fixture-only")
	t.Setenv("XENDIT_WEBHOOK_TOKEN", "fixture-token")
	t.Setenv("XENDIT_BUSINESS_ID", "fixture-merchant")
	t.Setenv("NARITA_PUBLIC_URL", "https://shop.example")
	t.Setenv("NARITA_XENDIT_CALLBACK_READY", "true")

	const contact = "6281234567890"
	const savedPhone = "6281122201"
	const formPath = "/checkout/quotes"
	const reserveButton = "Buat pesanan</button>"
	const stock = 50
	keyPattern := regexp.MustCompile(`name="key" value="([a-f0-9]{32})"`)
	for _, tc := range []struct {
		name, method, defaultPhone string
		kg, fee                    int
		signedIn                   bool
	}{
		{"guest pickup", "pickup", "", 5, 0, false},
		{"guest delivery", "batam", "", 20, 40000, false},
		{"account pickup with saved phone", "pickup", savedPhone, 5, 0, true},
		{"account delivery without saved phone", "batam", "", 20, 40000, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store, browser := authFixture(t, nil)
			b := browser()
			exec := func(query string, args ...any) {
				t.Helper()
				if _, err := store.Exec(query, args...); err != nil {
					t.Fatal(err)
				}
			}
			var account any
			if tc.signedIn {
				legacySession(t, store, b, 1, "customer")
				account = 1
				if tc.defaultPhone == "" {
					exec("UPDATE accounts SET phone=NULL WHERE id=1")
				}
			}
			exec("UPDATE online_stock SET kg=? WHERE variant='bulat'", stock)
			checkState := func(wantQuotes, wantOrders, wantStock int) {
				t.Helper()
				var quotes, orders, kg int
				err := store.QueryRow(`SELECT (SELECT count(*) FROM delivery_quotes), (SELECT count(*) FROM orders),
					(SELECT kg FROM online_stock WHERE variant='bulat')`).Scan(&quotes, &orders, &kg)
				if err != nil || quotes != wantQuotes || orders != wantOrders || kg != wantStock {
					t.Fatalf("quotes=%d orders=%d stock=%d; want %d, %d, %d: %v", quotes, orders, kg, wantQuotes, wantOrders, wantStock, err)
				}
			}
			kg := fmt.Sprint(tc.kg)
			page := b.request(http.MethodGet, "/pesan/checkout?bulat="+kg, nil)
			accessCode(t, page, 200, "Nomor WhatsApp (wajib)")
			accessCode(t, page, 200, `id="contact-phone" type="tel" name="contact_phone" autocomplete="tel" maxlength="30" required value="`+tc.defaultPhone+`"`)
			key := keyPattern.FindStringSubmatch(page.Body.String())
			if len(key) != 2 {
				t.Fatal("missing delivery form key")
			}
			var guestHash []byte
			var guestName any
			form := url.Values{"key": {key[1]}, "bulat": {kg}, "method": {tc.method}}
			if !tc.signedIn {
				guestHash = hash(b.cookies[guestCheckoutCookie].Value)
				guestName = "Tamu Contoh"
				form.Set("guest_name", "Tamu Contoh")
			}
			address := ""
			if tc.method == "batam" {
				address = "Alamat Batam"
				form.Set("address", address)
			}
			for _, bad := range [][]string{nil, {""}, {"   "}, {"abc123"}} {
				form["contact_phone"] = bad
				rejected := b.request(http.MethodPost, formPath, form)
				accessCode(t, rejected, 400, checkoutPhoneError)
				accessCode(t, rejected, 400, `href="#contact-phone"`)
				accessCode(t, rejected, 400, `aria-describedby="contact-phone-hint contact-phone-error" aria-invalid="true"`)
				if rejected.Header().Get("HX-Push-Url") != "false" || strings.Contains(rejected.Body.String(), reserveButton) {
					t.Fatal("failed validation must stay on contact entry")
				}
				checkState(0, 0, stock)
			}

			subtotal := tc.kg * 80000
			const oldQuote = formPath + "/old"
			exec(`INSERT INTO delivery_quotes(id,account_id,guest_browser_hash,guest_name,cart,method,address,subtotal,shipping_fee,total_kg,contact_phone,created_at)
				VALUES('old',?,?,?,?,?,?,?,?,?,'',unixepoch())`, account, guestHash, guestName, "bulat="+kg, tc.method, address, subtotal, tc.fee, tc.kg)
			oldPhones := []any{"", "rusak"}
			if tc.signedIn {
				oldPhones = append(oldPhones, nil)
			}
			for _, oldPhone := range oldPhones {
				exec("UPDATE delivery_quotes SET contact_phone=? WHERE id='old'", oldPhone)
				expectRedirect(t, b.request(http.MethodPost, oldQuote+"/reserve", nil), oldQuote)
				checkState(1, 0, stock)
			}
			recovery := b.request(http.MethodGet, oldQuote, nil)
			accessCode(t, recovery, 200, "Nomor WhatsApp (wajib)")
			accessCode(t, recovery, 200, "Bulat · "+kg+" kg")
			if address != "" {
				accessCode(t, recovery, 200, `value="batam" aria-describedby="batam-delivery-rule" checked`)
				accessCode(t, recovery, 200, address+"</textarea>")
			}
			if strings.Contains(recovery.Body.String(), reserveButton) {
				t.Fatal("outstanding quote without a valid contact still offers order creation")
			}
			key = keyPattern.FindStringSubmatch(recovery.Body.String())
			if len(key) != 2 {
				t.Fatal("missing replacement form key")
			}
			form.Set("key", key[1])
			form.Set("contact_phone", " +62 (812) 3456-7890 ")
			quote := formPath + "/" + key[1]
			expectRedirect(t, b.request(http.MethodPost, formPath, form), quote)
			review := b.request(http.MethodGet, quote, nil)
			accessCode(t, review, 200, "WhatsApp untuk pesanan ini · "+contact)
			accessCode(t, review, 200, reserveButton)
			checkState(2, 0, stock)
			expectRedirect(t, b.request(http.MethodPost, quote+"/reserve", nil), "/orders/1")
			expectRedirect(t, b.request(http.MethodPost, quote+"/reserve", nil), "/orders/1")
			checkState(2, 1, stock-tc.kg)
			var orderPhone, quotePhone string
			var total int
			err := store.QueryRow(`SELECT o.contact_phone,q.contact_phone,o.total FROM orders o
				JOIN delivery_quotes q ON q.id=o.request_key WHERE o.id=1`).Scan(&orderPhone, &quotePhone, &total)
			if err != nil || orderPhone != contact || quotePhone != contact || total != subtotal+tc.fee {
				t.Fatalf("order phone=%q quote phone=%q total=%d; want %q, %q, %d: %v", orderPhone, quotePhone, total, contact, contact, subtotal+tc.fee, err)
			}
			if tc.signedIn {
				var phone string
				if err := store.QueryRow("SELECT COALESCE(phone,'') FROM accounts WHERE id=1").Scan(&phone); err != nil || phone != tc.defaultPhone {
					t.Fatalf("checkout changed the account phone to %q: %v", phone, err)
				}
			}
			// Model an existing order whose quote and order were both saved without a phone.
			var historicalPhone any = ""
			if tc.signedIn {
				historicalPhone = nil
			}
			exec("UPDATE delivery_quotes SET contact_phone=? WHERE id=?", historicalPhone, key[1])
			exec("UPDATE orders SET contact_phone=? WHERE id=1", historicalPhone)
			expectRedirect(t, b.request(http.MethodGet, quote, nil), "/orders/1")
			expectRedirect(t, b.request(http.MethodPost, quote+"/reserve", nil), "/orders/1")
			accessCode(t, b.request(http.MethodGet, "/orders/1", nil), 200, "Bulat · "+kg+" kg")
			checkState(2, 1, stock-tc.kg)
		})
	}
}
