package httpserver

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"example.com/go-web-app/internal/doku"
)

func iosOrderRequest(t *testing.T, handler http.Handler, method, path, body string, headers map[string]string, status int, value any) {
	t.Helper()
	r := httptest.NewRequest(method, testOrigin+"/api/v1"+path, strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	for name, value := range headers {
		r.Header.Set(name, value)
	}
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, r)
	if w.Code != status || !strings.HasPrefix(w.Header().Get("Content-Type"), "application/json") || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("%s %s: wanted %d with private JSON, got %d %v %s", method, path, status, w.Code, w.Header(), w.Body.String())
	}
	if value != nil {
		if err := json.Unmarshal(w.Body.Bytes(), value); err != nil {
			t.Fatalf("%s %s: %s: %v", method, path, w.Body.String(), err)
		}
	}
}

func TestIOSOrderPickupAndIsolation(t *testing.T) {
	s, browser := authFixture(t, nil)
	customer, other := browser(), browser()
	legacySession(t, s, customer, 41, "customer")
	legacySession(t, s, other, 42, "customer")
	account := map[string]string{"Authorization": "Bearer " + customer.cookies[sessionCookie].Value}
	wrongAccount := map[string]string{"Authorization": "Bearer " + other.cookies[sessionCookie].Value}
	if _, err := s.Exec("UPDATE online_stock SET kg=4,grams=4000 WHERE variant='bulat'"); err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	registerIOSOrders(mux, s, nil, nil)
	const input = `{"items":[{"variant":"bulat","quantity":2,"pack_grams":1000}],"delivery_method":"moro_pickup","recipient_name":"Dian","whatsapp":"081234567890"}`
	const reserve = `{"payment_method":"pay_at_store"}`
	const cartBody = `{"items":[{"variant":"bulat","quantity":2,"pack_grams":1000}]}`
	iosOrderRequest(t, mux, "GET", "/cart", "", nil, 401, nil)
	iosOrderRequest(t, mux, "GET", "/cart", "", map[string]string{"Cookie": sessionCookie + "=" + customer.cookies[sessionCookie].Value}, 401, nil)
	iosOrderRequest(t, mux, "POST", "/checkout/quotes", input, map[string]string{"Authorization": "Bearer " + strings.Repeat("0", 64)}, 401, nil)
	iosOrderRequest(t, mux, "PUT", "/cart", cartBody, account, 200, nil)
	iosOrderRequest(t, mux, "PUT", "/cart", `{"items":[{"variant":"warna-warni-bulat","quantity":1,"pack_grams":1000},{"variant":"warna-warna-bulat","quantity":2,"pack_grams":1000}]}`, account, 400, nil)
	var saved iosCart
	iosOrderRequest(t, mux, "GET", "/cart", "", account, 200, &saved)
	if len(saved.Items) != 1 || saved.Items[0].Quantity != 2 {
		t.Fatalf("invalid PUT changed saved cart: %+v", saved)
	}
	var quote iosQuoteResponse
	iosOrderRequest(t, mux, "POST", "/checkout/quotes", strings.Replace(input, `"Dian"`, `""`, 1), account, 400, nil)
	iosOrderRequest(t, mux, "POST", "/checkout/quotes", input, account, 201, &quote)
	if quote.Total != 240000 || quote.ShippingFee != 0 || quote.GuestToken != "" || len(quote.PaymentMethods) != 1 || quote.PaymentMethods[0] != "pay_at_store" {
		t.Fatalf("pickup quote: %+v", quote)
	}
	path := "/checkout/quotes/" + quote.Key + "/reserve"
	iosOrderRequest(t, mux, "POST", path, reserve, wrongAccount, 404, nil)
	iosOrderRequest(t, mux, "POST", path, `{"payment_method":"doku"}`, account, 503, nil)
	var confirmed [2]iosOrder
	var wg sync.WaitGroup
	for n := range confirmed {
		wg.Add(1)
		go func() {
			defer wg.Done()
			headers := map[string]string{"Authorization": account["Authorization"], "Idempotency-Key": "network-retry"}
			iosOrderRequest(t, mux, "POST", path, reserve, headers, 200, &confirmed[n])
		}()
	}
	wg.Wait()
	order := confirmed[0]
	checkConflict := func(path string, headers map[string]string, key string, want iosOrder) {
		t.Helper()
		var result struct {
			Error struct {
				Code  string
				Key   string `json:"quote_key"`
				Order iosOrder
			}
		}
		iosOrderRequest(t, mux, "POST", path, `{"payment_method":"doku"}`, headers, 409, &result)
		if result.Error.Code != "payment_method_conflict" || result.Error.Key != key || !reflect.DeepEqual(result.Error.Order, want) {
			t.Fatal("conflict did not return original buyer receipt and quote")
		}
	}
	checkConflict(path, account, quote.Key, order)
	iosOrderRequest(t, mux, "POST", path, `{"payment_method":"doku"}`, wrongAccount, 404, nil)
	if confirmed[1].ID != order.ID || order.ID == 0 || order.Status != "pickup_unpaid" || order.Total != 240000 ||
		order.CanPay || order.ExpiresAt != nil || order.RecipientName != "Dian" || len(order.Items) != 1 || order.Items[0].UnitPrice != 120000 {
		t.Fatalf("orders after concurrent reservation: %+v", confirmed)
	}
	iosOrderRequest(t, mux, "GET", "/cart", "", account, 200, &saved)
	if saved.Items == nil || len(saved.Items) != 0 {
		t.Fatalf("reserved cart remaining: %+v", saved)
	}
	orderPath := fmt.Sprintf("/orders/%d", order.ID)
	iosOrderRequest(t, mux, "GET", orderPath, "", wrongAccount, 404, nil)
	iosOrderRequest(t, mux, "GET", orderPath, "", nil, 401, nil)
	if _, err := s.Exec("INSERT INTO order_alerts(order_id,kind) VALUES(?, 'pickup_ready')", order.ID); err != nil {
		t.Fatal(err)
	}
	iosOrderRequest(t, mux, "GET", orderPath, "", account, 200, &order)
	if order.FulfillmentStatus != "pickup_ready" {
		t.Fatalf("receipt omitted recorded pickup readiness: %+v", order)
	}
	var list struct{ Orders []iosOrder }
	iosOrderRequest(t, mux, "GET", "/orders?filter=unpaid&limit=1", "", account, 200, &list)
	if len(list.Orders) != 1 || list.Orders[0].ID != order.ID {
		t.Fatalf("owner list: %+v", list)
	}
	iosOrderRequest(t, mux, "GET", "/orders?filter=unpaid", "", wrongAccount, 200, &list)
	if len(list.Orders) != 0 {
		t.Fatalf("leaked others' orders: %+v", list)
	}
	iosOrderRequest(t, mux, "GET", "/orders?offset=-1", "", account, 400, nil)

	var guestQuote iosQuoteResponse
	iosOrderRequest(t, mux, "POST", "/checkout/quotes", input, nil, 201, &guestQuote)
	guestPath := "/checkout/quotes/" + guestQuote.Key + "/reserve"
	iosOrderRequest(t, mux, "POST", guestPath, reserve, nil, 401, nil)
	iosOrderRequest(t, mux, "POST", guestPath, reserve, map[string]string{"X-Guest-Token": strings.Repeat("0", 64)}, 404, nil)
	var stale, overStock iosQuoteResponse
	iosOrderRequest(t, mux, "POST", "/checkout/quotes", input, nil, 201, &stale)
	iosOrderRequest(t, mux, "POST", "/checkout/quotes", input, nil, 201, &overStock)
	if _, err := s.Exec("UPDATE delivery_quotes SET created_at=0 WHERE id=?", stale.Key); err != nil {
		t.Fatal(err)
	}
	iosOrderRequest(t, mux, "POST", "/checkout/quotes/"+stale.Key+"/reserve", reserve, map[string]string{"X-Guest-Token": stale.GuestToken}, 404, nil)
	var guest iosOrder
	iosOrderRequest(t, mux, "POST", guestPath, reserve, map[string]string{"X-Guest-Token": guestQuote.GuestToken}, 200, &guest)
	// A retry after a lost response must recover the receipt even with no stock left.
	if _, err := s.Exec("UPDATE delivery_quotes SET created_at=0 WHERE id=?", guestQuote.Key); err != nil {
		t.Fatal(err)
	}
	var recovered iosOrder
	headers := map[string]string{"X-Guest-Token": guestQuote.GuestToken, "Idempotency-Key": guestQuote.Key}
	checkConflict(guestPath, headers, guestQuote.Key, guest)
	iosOrderRequest(t, mux, "POST", guestPath, `{"payment_method":"doku"}`, map[string]string{"X-Guest-Token": stale.GuestToken}, 404, nil)
	iosOrderRequest(t, mux, "POST", guestPath, reserve, headers, 200, &recovered)
	if recovered.ID != guest.ID || recovered.AccessToken == "" || recovered.AccessToken != guest.AccessToken || recovered.Total != guest.Total {
		t.Fatal("retry did not recover the original guest receipt")
	}
	iosOrderRequest(t, mux, "POST", guestPath, reserve, map[string]string{"X-Guest-Token": stale.GuestToken}, 404, nil)
	guestReceipt := fmt.Sprintf("/orders/%d", guest.ID)
	iosOrderRequest(t, mux, "GET", guestReceipt, "", map[string]string{"X-Order-Token": guestQuote.GuestToken}, 404, nil)
	iosOrderRequest(t, mux, "GET", guestReceipt, "", map[string]string{"X-Order-Token": guest.AccessToken}, 200, nil)
	iosOrderRequest(t, mux, "GET", orderPath, "", map[string]string{"X-Order-Token": guest.AccessToken}, 404, nil)
	iosOrderRequest(t, mux, "POST", "/checkout/quotes", input, nil, 409, nil)
	iosOrderRequest(t, mux, "POST", "/checkout/quotes/"+overStock.Key+"/reserve", reserve, map[string]string{"X-Guest-Token": overStock.GuestToken}, 409, nil)
	// Losing the original session cannot orphan the receipt or consume a later cart.
	if _, err := s.Exec("DELETE FROM sessions WHERE account_id=41"); err != nil {
		t.Fatal(err)
	}
	iosOrderRequest(t, mux, "POST", path, reserve, account, 401, nil)
	if _, err := s.Exec("UPDATE delivery_quotes SET created_at=0 WHERE id=?", quote.Key); err != nil {
		t.Fatal(err)
	}
	replacement, err := token()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Exec("INSERT INTO sessions VALUES(?,?,?)", hash(replacement), 41, time.Now().Add(time.Hour).Unix()); err != nil {
		t.Fatal(err)
	}
	signedIn := map[string]string{"Authorization": "Bearer " + replacement}
	iosOrderRequest(t, mux, "PUT", "/cart", `{"items":[{"variant":"panjang","quantity":1,"pack_grams":500}]}`, signedIn, 200, nil)
	iosOrderRequest(t, mux, "POST", path, reserve, wrongAccount, 404, nil)
	var replay iosOrder
	iosOrderRequest(t, mux, "POST", path, reserve, signedIn, 200, &replay)
	iosOrderRequest(t, mux, "GET", "/cart", "", signedIn, 200, &saved)
	if replay.ID != order.ID || replay.AccessToken != "" || len(saved.Items) != 1 || saved.Items[0].Variant != "panjang" {
		t.Fatal("same-account retry lost the receipt or changed the new cart")
	}
	for query, want := range map[string]int{
		"SELECT COUNT(*) FROM orders":                          2,
		"SELECT COUNT(*) FROM order_lines":                     2,
		"SELECT grams FROM online_stock WHERE variant='bulat'": 0,
		"SELECT SUM(total) FROM orders":                        480000,
	} {
		var got int
		if err := s.QueryRow(query).Scan(&got); err != nil || got != want {
			t.Fatalf("%s = %d, want %d: %v", query, got, want, err)
		}
	}
}

func TestIOSOrderDokuAndDelivery(t *testing.T) {
	t.Run("exact stock", func(t *testing.T) { testExpiredMobileOrder(t, 2, "paid") })
	t.Run("short by one half pack", func(t *testing.T) { testExpiredMobileOrder(t, 3, "late_paid") })
}

func testExpiredMobileOrder(t *testing.T, webPacks int, status string) {
	t.Helper()
	s, browser := authFixture(t, nil)
	if _, err := s.Exec("UPDATE online_stock SET kg=21,grams=21000 WHERE variant='bulat'"); err != nil {
		t.Fatal(err)
	}
	checkStock := func(want int) {
		t.Helper()
		var grams int
		if err := s.QueryRow("SELECT grams FROM online_stock WHERE variant='bulat'").Scan(&grams); err != nil || grams != want {
			t.Fatalf("Bulat stock = %d g, want %d g: %v", grams, want, err)
		}
	}
	const merchant, secret, origin = "fixture-merchant", "fixture-key", "https://shop.example"
	const payLink = "https://staging.doku.com/checkout-link-v2/fixture"
	processor := &dokuPayments{store: s, origin: origin, ready: true, client: doku.Client{Merchant: merchant, Secret: secret}}
	var paymentOrder doku.Order
	var requestID, returnURL string
	var attempts, inquiries int
	processor.client.Transport = dokuFixtureTransport(func(r *http.Request) (*http.Response, error) {
		var raw []byte
		switch r.Method {
		case "POST":
			attempts++
			var request struct {
				Order struct {
					doku.Order
					ReturnURL string `json:"callback_url"`
				} `json:"order"`
			}
			if err := json.NewDecoder(r.Body).Decode(&request); err != nil || request.Order.Amount != 2440000 {
				t.Fatalf("provider checkout amount: %+v (%v)", request.Order, err)
			}
			paymentOrder, requestID, returnURL = request.Order.Order, r.Header.Get("Request-Id"), request.Order.ReturnURL
			raw, _ = json.Marshal(map[string]any{"response": map[string]any{"order": paymentOrder, "payment": map[string]string{"url": payLink}}})
		case "GET":
			inquiries++
			if r.URL.Path != "/orders/v1/status/"+paymentOrder.Reference {
				t.Fatalf("wrong invoice: %s", r.URL.Path)
			}
			raw = dokuTestEvent(paymentOrder.Reference, requestID, "SUCCESS", "", int64(paymentOrder.Amount), "", "VIRTUAL_ACCOUNT_DOKU", time.Now())
		default:
			t.Fatal(r.Method)
		}
		req, stamp := r.Header.Get("Request-Id"), r.Header.Get("Request-Timestamp")
		header := make(http.Header)
		header.Set("Client-Id", merchant)
		header.Set("Request-Id", req)
		header.Set("Response-Timestamp", stamp)
		var signed []byte
		if r.Method == "POST" {
			signed = raw
		}
		header.Set("Signature", fixtureDokuSign(secret, merchant, req, stamp, r.URL.Path, signed, true))
		return &http.Response{StatusCode: 200, Header: header, Body: io.NopCloser(bytes.NewReader(raw))}, nil
	})
	mux := http.NewServeMux()
	registerIOSOrders(mux, s, processor, nil)
	input := `{"items":[{"variant":"bulat","quantity":19,"pack_grams":1000},{"variant":"bulat","quantity":2,"pack_grams":500}],"delivery_method":"batam","recipient_name":"Dian","whatsapp":"081234567890","address":"Alamat contoh Batam"}`
	iosOrderRequest(t, mux, "POST", "/checkout/quotes", strings.Replace(input, `"quantity":19`, `"quantity":20`, 1), nil, 400, nil)
	badPapua := `{"items":[{"variant":"bulat","quantity":2,"pack_grams":1000}],"delivery_method":"kantor_pos","recipient_name":"Dian","whatsapp":"081234567890","province":"papua_tengah","city":"Nabire","postal_code":"10110","address":"Jalan Merdeka 5"}`
	iosOrderRequest(t, mux, "POST", "/checkout/quotes", badPapua, nil, 400, nil)
	var q iosQuoteResponse
	iosOrderRequest(t, mux, "POST", "/checkout/quotes", input, nil, 201, &q)
	if q.Subtotal != 2400000 || q.Total != 2440000 || q.ShippingFee != 40000 || len(q.PaymentMethods) != 1 || q.PaymentMethods[0] != "doku" {
		t.Fatalf("Batam quote: %+v", q)
	}
	reservation := "/checkout/quotes/" + q.Key + "/reserve"
	headers := map[string]string{"X-Guest-Token": q.GuestToken}
	iosOrderRequest(t, mux, "POST", reservation, `{"payment_method":"pay_at_store"}`, headers, 400, nil)
	var o iosOrder
	iosOrderRequest(t, mux, "POST", reservation, `{"payment_method":"doku"}`, headers, 200, &o)
	if !o.CanPay || o.ExpiresAt == nil || o.Status != "pending" || o.Address != "Alamat contoh Batam" {
		t.Fatalf("DOKU reservation: %+v", o)
	}
	path := fmt.Sprintf("/orders/%d", o.ID)
	headers = map[string]string{"X-Order-Token": o.AccessToken}
	var pay struct {
		PaymentURL string    `json:"payment_url"`
		ReturnURL  string    `json:"return_url"`
		ExpiresAt  time.Time `json:"expires_at"`
	}
	for range 2 {
		iosOrderRequest(t, mux, "POST", path+"/pay", "", headers, 200, &pay)
	}
	if attempts != 1 || pay.PaymentURL != payLink || pay.ReturnURL != returnURL ||
		!strings.HasPrefix(pay.ReturnURL, origin+path+"/terima-kasih/") || !pay.ExpiresAt.Equal(*o.ExpiresAt) {
		t.Fatalf("provider checkout: %+v with %d attempts", pay, attempts)
	}
	checkStock(1000)
	// A manual hold takes precedence even if a pending DOKU attempt exists.
	if _, err := s.Exec("INSERT INTO order_payment_holds(order_id) VALUES(?)", o.ID); err != nil {
		t.Fatal(err)
	}
	var held iosOrder
	iosOrderRequest(t, mux, "POST", path+"/check-payment", "{}", headers, 200, &held)
	if held.PaymentFollowUp != "contact_store" || held.CanPay || held.CanCheckPayment || inquiries != 0 {
		t.Fatal("held receipt must not start another inquiry or offer payment")
	}
	if _, err := s.Exec("DELETE FROM order_payment_holds WHERE order_id=?", o.ID); err != nil {
		t.Fatal(err)
	}
	// Pin the timestamps for the shared native receipt and expire the hold.
	if _, err := s.Exec("UPDATE orders SET created_at=1735689600,expires_at=1735690500 WHERE id=?", o.ID); err != nil {
		t.Fatal(err)
	}
	iosOrderRequest(t, mux, "GET", path, "", headers, 200, &o)
	if o.Status != "expired" || o.CanPay || !o.CanCheckPayment {
		t.Fatalf("expired unpaid order should still allow inquiry for its pending provider attempt: %+v", o)
	}
	iosOrderRequest(t, mux, "POST", path+"/pay", "", headers, 409, nil)
	if attempts != 1 {
		t.Fatal("expired hold opened another checkout")
	}
	if err := s.ExpireOrders(t.Context(), time.Now().Unix()); err != nil {
		t.Fatal(err)
	}
	iosOrderRequest(t, mux, "GET", path, "", headers, 200, &o)
	if o.Status != "expired" || o.CanPay || !o.CanCheckPayment {
		t.Fatal("releasing inventory must not prevent provider inquiry")
	}
	checkStock(21000)
	// A web buyer reserves half packs while the mobile order is expired.
	guest := browser()
	form := quickOrderFixture()
	form.Del("bulat")
	form.Del("panjang")
	form.Set("bulat-500g", fmt.Sprint(webPacks))
	form.Set("intent", "place")
	form.Set("key", startQuickOrderFixture(t, guest))
	form.Set("total", fmt.Sprint(webPacks*60000))
	for range 2 {
		expectRedirect(t, guest.request(http.MethodPost, "/pesan/cepat", form), "/orders/2")
	}
	remaining := 21000 - webPacks*500
	checkStock(remaining)
	if status == "paid" {
		remaining = 0
	}
	// Compare both the first response and the retry with the native fixture.
	// Keep numeric literals intact so a decimal cannot stand in for an integer.
	receiptJSON := func(raw []byte) map[string]any {
		t.Helper()
		decoder := json.NewDecoder(bytes.NewReader(raw))
		decoder.UseNumber()
		var receipt map[string]any
		if err := decoder.Decode(&receipt); err != nil {
			t.Fatal(err)
		}
		return receipt
	}
	checkReceipt := func(wantStatus, method, suffix, body string) {
		t.Helper()
		data, err := os.ReadFile("../../testdata/mobile/" + wantStatus + "-order.json")
		if err != nil {
			t.Fatal(err)
		}
		var raw json.RawMessage
		iosOrderRequest(t, mux, method, path+suffix, body, headers, 200, &raw)
		got := receiptJSON(raw)
		if !reflect.DeepEqual(got, receiptJSON(data)) || got["status"] != wantStatus || got["can_pay"] != false || got["can_check_payment"] != false {
			t.Fatalf("expected %s receipt matching shared fixture: %s", wantStatus, raw)
		}
		checkStock(remaining)
	}
	for _, body := range []string{"", "{}"} {
		checkReceipt(status, "POST", "/check-payment", body)
	}
	if inquiries != 1 {
		t.Fatalf("expected one provider inquiry, got %d", inquiries)
	}
	iosOrderRequest(t, mux, "POST", path+"/pay", "", headers, 409, nil)
	checkStock(remaining)
	check := func(query string, want int, args ...any) {
		t.Helper()
		var got int
		if err := s.QueryRow(query, args...).Scan(&got); err != nil || got != want {
			t.Fatalf("%s = %d, want %d: %v", query, got, want, err)
		}
	}
	check("SELECT COUNT(*) FROM orders", 2)
	check("SELECT SUM(quantity * pack_grams) FROM order_lines", 20000+webPacks*500)
	check("SELECT SUM(quantity * unit_price) FROM order_lines", 2400000+webPacks*60000)
	check("SELECT COUNT(*) FROM orders WHERE status=? AND total_grams=20000 AND total=2440000", 1, status)
	check("SELECT COUNT(*) FROM orders WHERE status='pickup_unpaid' AND total_grams=? AND total=?", 1, webPacks*500, webPacks*60000)
	check("SELECT COUNT(*) FROM doku_activity WHERE kind='payment'", 1)
	check("SELECT SUM(amount) FROM doku_activity WHERE kind='payment'", 2440000)
	if status != "late_paid" {
		return
	}

	// Requesting a refund alone must not show a completed refund.
	if _, err := s.Exec("INSERT INTO payment_resolutions(order_id,choice,refund_state) VALUES(?,'refund','REQUESTED')", o.ID); err != nil {
		t.Fatal(err)
	}
	var requested iosOrder
	iosOrderRequest(t, mux, "GET", path, "", headers, 200, &requested)
	if requested.Status != "late_paid" || requested.PaymentFollowUp != "refund_pending" ||
		requested.CanPay || requested.CanCheckPayment || requested.Total != 2440000 {
		t.Fatal("refund request must remain an unresolved late payment")
	}
	checkStock(remaining)
	now := time.Now().UTC()
	stamp := now.Format(time.RFC3339)
	raw := dokuTestEvent(paymentOrder.Reference, "fixture-refund", "REFUNDED", "FULL_REFUND", 2440000, "IDR", "VIRTUAL_ACCOUNT_DOKU", now)
	for range 2 {
		req := httptest.NewRequest("POST", testOrigin+doku.NotificationPath, bytes.NewReader(raw))
		req.Header.Set("Client-Id", merchant)
		req.Header.Set("Request-Id", "refund-notice")
		req.Header.Set("Request-Timestamp", stamp)
		req.Header.Set("Signature", fixtureDokuSign(secret, merchant, "refund-notice", stamp, doku.NotificationPath, raw, false))
		rec := httptest.NewRecorder()
		processor.webhook(rec, req)
		accessCode(t, rec, 200, "")
		checkReceipt("refunded", "GET", "", "")
	}
	iosOrderRequest(t, mux, "POST", path+"/pay", "", headers, 409, nil)
	check("SELECT COUNT(*) FROM doku_activity WHERE kind='refund' AND amount=2440000", 1)
	check("SELECT COUNT(*) FROM doku_activity", 2)
	checkStock(remaining)
}

func TestIOSOrderPackInventoryAndFreight(t *testing.T) {
	s, _ := authFixture(t, nil)
	if _, err := s.Exec("UPDATE online_stock SET kg=1,grams=1500 WHERE variant='bulat'"); err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	registerIOSOrders(mux, s, &dokuPayments{ready: true}, nil)
	const pickup = `{"items":[{"variant":"bulat","quantity":1,"pack_grams":500}],"delivery_method":"moro_pickup","recipient_name":"Dian","whatsapp":"081234567890"}`
	var q iosQuoteResponse
	iosOrderRequest(t, mux, "POST", "/checkout/quotes", pickup, nil, 201, &q)
	if q.Subtotal != 60000 || q.Total != 60000 {
		t.Fatalf("500g standalone quote: %+v", q)
	}
	const shipping = `{"items":[{"variant":"bulat","quantity":1,"pack_grams":500},{"variant":"bulat","quantity":1,"pack_grams":1000}],"delivery_method":"kantor_pos","recipient_name":"Dian","whatsapp":"081234567890","province":"dki_jakarta","city":"Jakarta Pusat","postal_code":"10110","address":"Jalan Merdeka No. 5"}`
	short := strings.Replace(shipping, `"quantity":1,"pack_grams":500`, `"quantity":2,"pack_grams":500`, 1)
	iosOrderRequest(t, mux, "POST", "/checkout/quotes", short, nil, 409, nil)
	iosOrderRequest(t, mux, "POST", "/checkout/quotes", shipping, nil, 201, &q)
	if q.Subtotal != 180000 || q.ShippingFee != 87300 || q.Total != 267300 {
		t.Fatalf("mixed 1.5 kg Pos quote: %+v", q)
	}
	var receipt iosOrder
	iosOrderRequest(t, mux, "POST", "/checkout/quotes/"+q.Key+"/reserve", `{"payment_method":"doku"}`, map[string]string{"X-Guest-Token": q.GuestToken}, 200, &receipt)
	if len(receipt.Items) != 2 || receipt.Items[0].PackGrams != 500 || receipt.Items[0].Quantity != 1 ||
		receipt.Items[0].UnitPrice != 60000 || receipt.Items[1].PackGrams != 1000 || receipt.Items[1].Quantity != 1 ||
		receipt.Items[1].UnitPrice != 120000 || receipt.Total != 267300 {
		t.Fatalf("mixed packs receipt: %+v", receipt)
	}
	var grams, storedWeight, storedTotal int64
	if err := s.QueryRow("SELECT grams,(SELECT total_grams FROM orders WHERE id=?),(SELECT total FROM orders WHERE id=?) FROM online_stock WHERE variant='bulat'", receipt.ID, receipt.ID).Scan(&grams, &storedWeight, &storedTotal); err != nil || grams != 0 || storedWeight != 1500 || storedTotal != 267300 {
		t.Fatalf("inventory=%d weight=%d total=%d: %v", grams, storedWeight, storedTotal, err)
	}
}

func TestRepeatCart(t *testing.T) {
	s, _ := authFixture(t, nil)
	mux := http.NewServeMux()
	registerIOSOrders(mux, s, nil, nil)
	if _, err := s.Exec("UPDATE online_stock SET kg=1,grams=1500"); err != nil {
		t.Fatal(err)
	}
	iosOrderRequest(t, mux, "POST", "/cart/repeat", "{}", map[string]string{"Authorization": "Bearer expired"}, 401, nil)
	const half = `{"variant":"bulat","quantity":1,"pack_grams":500}`
	const full = `{"variant":"bulat","quantity":1,"pack_grams":1000}`
	const other = `{"variant":"panjang","quantity":1,"pack_grams":500}`
	for _, tc := range []struct{ current, add, want string }{
		{"", half + "," + full, `["bulat"]`},
		{full, half, `["bulat"]`},
		{half, half + "," + full, `[]`},
		{full, full + "," + other, `["panjang"]`},
		{full, half, `["bulat"]`},
	} {
		var got map[string]json.RawMessage
		iosOrderRequest(t, mux, "POST", "/cart/repeat", `{"current":[`+tc.current+`],"add":[`+tc.add+`]}`, nil, 200, &got)
		if len(got) != 1 || string(got["allowed"]) != tc.want {
			t.Fatalf("%+v: got %s", tc, got["allowed"])
		}
	}
	for _, body := range []string{`{"current":[],"add":[]}`, `{"current":[` + half + "," + half + `],"add":[` + full + `]}`, `{"add":[` + full + `]}`} {
		iosOrderRequest(t, mux, "POST", "/cart/repeat", body, nil, 400, nil)
	}
}
