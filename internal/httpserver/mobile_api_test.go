package httpserver

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"example.com/go-web-app/internal/catalog"
	"example.com/go-web-app/internal/sqlite"
)

func TestMobileStorefrontAPI(t *testing.T) {
	store := fixtureStore(t)

	if err := store.SaveStockGrams(t.Context(), []sqlite.StockGramsEdit{
		{Variant: catalog.Bulat, PreviousGrams: 0, DesiredGrams: 47500},
		{Variant: catalog.StorageKey(catalog.WarnaWarniBulat), PreviousGrams: 0, DesiredGrams: 500},
	}); err != nil {
		t.Fatal(err)
	}

	handler, err := New(store)
	if err != nil {
		t.Fatal(err)
	}
	res := httptest.NewRecorder()
	handler.ServeHTTP(res, httptest.NewRequest(http.MethodGet, testOrigin+"/api/v1/storefront", nil))
	if res.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", res.Code, res.Body.String())
	}
	if !strings.Contains(res.Header().Get("Content-Type"), "application/json") || res.Header().Get("Content-Language") != "id" {
		t.Fatalf("unexpected headers: %v", res.Header())
	}
	etag := res.Header().Get("ETag")
	if etag == "" || res.Header().Get("Cache-Control") != "public, no-cache" {
		t.Fatalf("unexpected cache headers: ETag=%q Cache-Control=%q", etag, res.Header().Get("Cache-Control"))
	}
	rawBody := res.Body.String()
	// Storefront JSON must never expose exact online stock gram or kg counts.
	if strings.Contains(rawBody, "47500") || strings.Contains(rawBody, "stockKg") || strings.Contains(rawBody, "stockGrams") {
		t.Fatalf("storefront payload leaked exact stock count: %s", rawBody)
	}

	var payload apiStorefrontResponse
	if err := json.Unmarshal([]byte(rawBody), &payload); err != nil {
		t.Fatal(err)
	}
	if payload.PricePerKg != pricePerKg || payload.PricePer500g != pricePer500g || payload.KantorPosMinRateKg != 19800 {
		t.Fatalf("unexpected pricing metadata: %+v", payload)
	}
	if len(payload.Variants) != len(products) {
		t.Fatalf("variants = %d, want %d", len(payload.Variants), len(products))
	}
	bySlug := make(map[string]apiStorefrontVariant, len(payload.Variants))
	for _, v := range payload.Variants {
		bySlug[v.Key] = v
		if !strings.HasPrefix(v.ImagePath, "/static/varian-") {
			t.Fatalf("unexpected image path %q for %s", v.ImagePath, v.Key)
		}
	}
	if !bySlug[catalog.Bulat].InStock500g || !bySlug[catalog.Bulat].InStock1Kg {
		t.Fatalf("expected bulat in stock for 500g and 1kg: %+v", bySlug[catalog.Bulat])
	}
	if !bySlug[catalog.WarnaWarniBulat].InStock500g || bySlug[catalog.WarnaWarniBulat].InStock1Kg || !bySlug[catalog.WarnaWarniBulat].InStock {
		t.Fatalf("expected warna-warni-bulat (500g available) 500g=true, 1kg=false: %+v", bySlug[catalog.WarnaWarniBulat])
	}
	if bySlug[catalog.Panjang].InStock || bySlug[catalog.WarnaWarniPanjang].InStock {
		t.Fatalf("expected panjang variants out of stock: %+v", bySlug)
	}

	// Verify conditional GET with ETag returns 304 Not Modified with empty body.
	condReq := httptest.NewRequest(http.MethodGet, testOrigin+"/api/v1/storefront", nil)
	condReq.Header.Add("If-None-Match", `"old"`)
	condReq.Header.Add("If-None-Match", `"a,b", W/`+etag)
	condRes := httptest.NewRecorder()
	handler.ServeHTTP(condRes, condReq)
	if condRes.Code != http.StatusNotModified || condRes.Body.Len() != 0 {
		t.Fatalf("conditional GET status = %d, body len = %d", condRes.Code, condRes.Body.Len())
	}

	key := catalog.StorageKey(catalog.WarnaWarniBulat)
	if err := store.SaveStockGrams(t.Context(), []sqlite.StockGramsEdit{
		{Variant: key, PreviousGrams: 500, DesiredGrams: 0},
	}); err != nil {
		t.Fatal(err)
	}
	var grams int64
	if err := store.QueryRow("SELECT grams FROM online_stock WHERE variant=?", key).Scan(&grams); err != nil || grams != 0 {
		t.Fatalf("remaining grams = %d, err = %v", grams, err)
	}
	changed := httptest.NewRecorder()
	handler.ServeHTTP(changed, condReq)
	if tag := changed.Header().Get("ETag"); changed.Code != http.StatusOK || tag == "" || tag == etag {
		t.Fatalf("sold-out refresh status = %d, ETag = %q", changed.Code, tag)
	}
	var updated apiStorefrontResponse
	if err := json.Unmarshal(changed.Body.Bytes(), &updated); err != nil {
		t.Fatal(err)
	}
	for _, v := range updated.Variants {
		if v.Key == catalog.WarnaWarniBulat {
			if v.InStock || v.InStock500g || v.InStock1Kg {
				t.Fatalf("expected sold out: %+v", v)
			}
			return
		}
	}
	t.Fatal("sold-out variant missing")
}

func TestMobileETagList(t *testing.T) {
	for header, want := range map[string]bool{
		`*`:                true,
		`"old", "current"`: true,
		`"old,*,other"`:    false,
		`W/"current"extra`: false,
	} {
		if got := etagMatches(header, `"current"`); got != want {
			t.Errorf("If-None-Match %q matched = %t, want %t", header, got, want)
		}
	}
}

func TestMobileShippingDestinationsAndQuoteAPI(t *testing.T) {
	store, err := sqlite.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	handler, err := New(store)
	if err != nil {
		t.Fatal(err)
	}

	destRes := httptest.NewRecorder()
	handler.ServeHTTP(destRes, httptest.NewRequest(http.MethodGet, testOrigin+"/api/v1/shipping/destinations?q=jakarta", nil))
	if destRes.Code != http.StatusOK {
		t.Fatalf("destinations status = %d, body = %s", destRes.Code, destRes.Body.String())
	}
	destETag := destRes.Header().Get("ETag")
	if destETag == "" {
		t.Fatal("expected ETag on shipping destinations")
	}
	destCondReq := httptest.NewRequest(http.MethodGet, testOrigin+"/api/v1/shipping/destinations?q=jakarta", nil)
	destCondReq.Header.Set("If-None-Match", destETag)
	destCondRes := httptest.NewRecorder()
	handler.ServeHTTP(destCondRes, destCondReq)
	if destCondRes.Code != http.StatusNotModified {
		t.Fatalf("destinations conditional GET = %d, want 304", destCondRes.Code)
	}
	var destinations []apiPostalDestination
	if err := json.Unmarshal(destRes.Body.Bytes(), &destinations); err != nil {
		t.Fatal(err)
	}
	if len(destinations) == 0 || !destinations[0].Selectable || destinations[0].RatePerKg <= 0 || destinations[0].ETADays <= 0 {
		t.Fatalf("unexpected destinations payload: %+v", destinations)
	}

	// Verify Papua district postal exception marks conflicting entry selectable=false.
	papuaRes := httptest.NewRecorder()
	handler.ServeHTTP(papuaRes, httptest.NewRequest(http.MethodGet, testOrigin+"/api/v1/shipping/destinations?q=98051", nil))
	if papuaRes.Code != http.StatusOK {
		t.Fatalf("papua exception status = %d, body = %s", papuaRes.Code, papuaRes.Body.String())
	}
	var papua []apiPostalDestination
	if err := json.Unmarshal(papuaRes.Body.Bytes(), &papua); err != nil {
		t.Fatal(err)
	}
	if len(papua) > 0 {
		for _, item := range papua {
			if item.Province != "Papua Barat Daya" && item.Selectable {
				t.Fatalf("98051 outside Papua Barat Daya should not be selectable: %+v", item)
			}
		}
	}

	tooLong := strings.Repeat("a", 81)
	badDest := httptest.NewRecorder()
	handler.ServeHTTP(badDest, httptest.NewRequest(http.MethodGet, testOrigin+"/api/v1/shipping/destinations?q="+tooLong, nil))
	if badDest.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for >80 rune query, got %d", badDest.Code)
	}

	quoteRes := httptest.NewRecorder()
	handler.ServeHTTP(quoteRes, httptest.NewRequest(http.MethodGet, testOrigin+"/api/v1/shipping/quote?province=dki_jakarta&weight=2", nil))
	if quoteRes.Code != http.StatusOK {
		t.Fatalf("quote status = %d, body = %s", quoteRes.Code, quoteRes.Body.String())
	}
	var quote apiShippingQuoteResponse
	if err := json.Unmarshal(quoteRes.Body.Bytes(), &quote); err != nil {
		t.Fatal(err)
	}
	if quote.ProvinceCode != "dki_jakarta" || quote.WeightKg != 2 || quote.WeightGrams != 2000 || quote.BillableKg != 2 || quote.ShippingCost != 87300 || quote.RatePerKg != 43650 {
		t.Fatalf("unexpected quote: %+v", quote)
	}

	// Verify 500 g step quotes bill at ceiling whole kg (1500 g -> 2 billable kg, 500 g -> 1 billable kg).
	gramsRes := httptest.NewRecorder()
	handler.ServeHTTP(gramsRes, httptest.NewRequest(http.MethodGet, testOrigin+"/api/v1/shipping/quote?province=dki_jakarta&grams=1500", nil))
	if gramsRes.Code != http.StatusOK {
		t.Fatalf("grams quote status = %d, body = %s", gramsRes.Code, gramsRes.Body.String())
	}
	var gramsQuote apiShippingQuoteResponse
	if err := json.Unmarshal(gramsRes.Body.Bytes(), &gramsQuote); err != nil {
		t.Fatal(err)
	}
	if gramsQuote.WeightGrams != 1500 || gramsQuote.BillableKg != 2 || gramsQuote.WeightKg != 2 || gramsQuote.ShippingCost != 87300 {
		t.Fatalf("unexpected 1500g quote: %+v", gramsQuote)
	}

	for _, badURL := range []string{
		"/api/v1/shipping/quote?province=dki_jakarta&weight=0",
		"/api/v1/shipping/quote?province=dki_jakarta&weight=51",
		"/api/v1/shipping/quote?province=dki_jakarta&grams=499",
		"/api/v1/shipping/quote?province=dki_jakarta&grams=50001",
		"/api/v1/shipping/quote?province=unknown_place&weight=2",
	} {
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, testOrigin+badURL, nil))
		if w.Code != http.StatusBadRequest {
			t.Fatalf("%s: status = %d, want 400 (%s)", badURL, w.Code, w.Body.String())
		}
	}
}

func TestMobileAdminOverviewAuthAndFilter(t *testing.T) {
	store := fixtureStore(t)

	sessions := make(map[string]string)
	for i, role := range []string{"customer", "owner", "staff"} {
		id := int64(i + 1)
		if _, err := store.Exec("INSERT INTO accounts(id,phone,customer_name,role) VALUES(?,?,?,?)", id, "62812000000"+string(rune('1'+i)), role+" name", role); err != nil {
			t.Fatal(err)
		}
		tok, err := token()
		if err != nil {
			t.Fatal(err)
		}
		sessions[role] = tok
		if _, err := store.Exec("INSERT INTO sessions VALUES(?,?,?)", hash(tok), id, time.Now().Add(time.Hour).Unix()); err != nil {
			t.Fatal(err)
		}
	}
	grantOwnerFixture(t, store, 2, sessions["owner"])

	if err := store.SaveStockGrams(t.Context(), []sqlite.StockGramsEdit{
		{Variant: catalog.Bulat, PreviousGrams: 0, DesiredGrams: 12500},
		{Variant: catalog.Panjang, PreviousGrams: 0, DesiredGrams: 4000},
	}); err != nil {
		t.Fatal(err)
	}
	accessExec(t, store, `
		INSERT INTO orders(id,account_id,method,shipping_province,address,subtotal,shipping_fee,total,total_kg,created_at,expires_at,request_key,status,payment_method) VALUES
		(101,1,'pickup','','',160000,0,160000,2,1000,0,'req-101','pickup_unpaid','at_pickup'),
		(102,1,'kantor_pos','dki_jakarta','Jl Merdeka 1, Jakarta 10110',160000,87300,247300,2,1001,1900,'req-102','paid','online');
		INSERT INTO order_lines(order_id,variant,kg,unit_price) VALUES
		(101,'bulat',2,80000),
		(102,'panjang',2,80000);
		INSERT INTO order_alerts(order_id,kind) VALUES(101,'pickup_ready');
	`)

	handler, err := New(store)
	if err != nil {
		t.Fatal(err)
	}

	call := func(authz, path string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, testOrigin+path, nil)
		if authz != "" {
			req.Header.Set("Authorization", authz)
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)
		return w
	}

	if got := call("", "/api/v1/admin/overview"); got.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated status = %d, want 401", got.Code)
	}
	if got := call("Bearer "+strings.Repeat("0", 64), "/api/v1/admin/overview"); got.Code != http.StatusUnauthorized {
		t.Fatalf("unknown token status = %d, want 401", got.Code)
	}
	// Malformed Authorization header must not fall back to session cookie.
	cookieReq := httptest.NewRequest(http.MethodGet, testOrigin+"/api/v1/admin/overview", nil)
	cookieReq.Header.Set("Authorization", "Bearer malformed")
	cookieReq.AddCookie(&http.Cookie{Name: sessionCookie, Value: sessions["owner"]})
	cookieRes := httptest.NewRecorder()
	handler.ServeHTTP(cookieRes, cookieReq)
	if cookieRes.Code != http.StatusUnauthorized {
		t.Fatalf("malformed header + cookie fallback status = %d, want 401", cookieRes.Code)
	}

	if got := call("Bearer "+sessions["customer"], "/api/v1/admin/overview"); got.Code != http.StatusForbidden {
		t.Fatalf("customer status = %d, want 403", got.Code)
	}
	if got := call("Bearer "+sessions["staff"], "/api/v1/admin/overview"); got.Code != http.StatusForbidden {
		t.Fatalf("staff status = %d, want 403", got.Code)
	}

	if got := call("Bearer "+sessions["owner"], "/api/v1/admin/overview?filter=bogus"); got.Code != http.StatusBadRequest {
		t.Fatalf("bad filter status = %d, want 400", got.Code)
	}

	okRes := call("Bearer "+sessions["owner"], "/api/v1/admin/overview?filter=pickup")
	if okRes.Code != http.StatusOK || okRes.Header().Get("Content-Language") != "en" {
		t.Fatalf("owner overview status = %d, headers = %v, body = %s", okRes.Code, okRes.Header(), okRes.Body.String())
	}
	var overview apiAdminOverviewResponse
	if err := json.Unmarshal(okRes.Body.Bytes(), &overview); err != nil {
		t.Fatal(err)
	}
	if !overview.OrdersReady || overview.Filter != "pickup" || overview.TotalActionable != 2 ||
		overview.PickupCount != 1 || overview.ShippingCount != 1 || overview.FilteredTotal != 1 ||
		overview.TotalStockKg != 16 || overview.TotalStockGrams != 16500 || overview.LowStockCount != 1 || overview.SoldOutCount != 2 {
		t.Fatalf("unexpected overview summary: %+v", overview)
	}
	if len(overview.Orders) != 1 || overview.Orders[0].ID != 101 || overview.Orders[0].Fulfillment != "pickup_ready" {
		t.Fatalf("unexpected filtered orders: %+v", overview.Orders)
	}
	if len(overview.Stock) != len(products) || overview.Stock[0].Kg != 12 || overview.Stock[0].Grams != 12500 {
		t.Fatalf("unexpected stock slice: %+v", overview.Stock)
	}
}

func TestMobileAdminStockUpdateAndConflict(t *testing.T) {
	path := filepath.Join(t.TempDir(), "admin_stock.db")
	store, err := sqlite.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	if _, err := store.Exec("INSERT INTO accounts(id,phone,role) VALUES(1,'62811000011','customer'),(2,'62811000022','owner'),(3,'62811000033','staff')"); err != nil {
		t.Fatal(err)
	}
	custTok, err := token()
	if err != nil {
		t.Fatal(err)
	}
	ownerTok, err := token()
	if err != nil {
		t.Fatal(err)
	}
	staffTok, err := token()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Exec("INSERT INTO sessions VALUES(?,?,?),(?,?,?),(?,?,?)",
		hash(custTok), 1, time.Now().Add(time.Hour).Unix(),
		hash(ownerTok), 2, time.Now().Add(time.Hour).Unix(),
		hash(staffTok), 3, time.Now().Add(time.Hour).Unix(),
	); err != nil {
		t.Fatal(err)
	}
	grantOwnerFixture(t, store, 2, ownerTok)

	handler, err := New(store)
	if err != nil {
		t.Fatal(err)
	}

	postStock := func(tok, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, testOrigin+"/api/v1/admin/stock", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		if tok != "" {
			req.Header.Set("Authorization", "Bearer "+tok)
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)
		return w
	}

	if got := postStock("", `{"edits":[{"variant":"bulat","previousGrams":0,"desiredGrams":10}]}`); got.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated post = %d, want 401", got.Code)
	}
	if got := postStock(custTok, `{"edits":[{"variant":"bulat","previousGrams":0,"desiredGrams":10}]}`); got.Code != http.StatusForbidden {
		t.Fatalf("customer post = %d, want 403", got.Code)
	}
	if got := postStock(staffTok, `{"edits":[{"variant":"bulat","previousGrams":0,"desiredGrams":10}]}`); got.Code != http.StatusForbidden {
		t.Fatalf("staff post = %d, want 403", got.Code)
	}

	for _, badBody := range []string{
		`{"edits":[]}`,
		`{"edits":[{"variant":"bulat","previousGrams":0,"desiredGrams":-1}]}`,
		`{"edits":[{"variant":"bulat","previousGrams":0,"desiredGrams":501}]}`,
		`{"edits":[{"variant":"bulat","previousGrams":0,"desiredGrams":1000,"previousKg":0,"desiredKg":1}]}`,
		`{"edits":[{"variant":"unknown","previousGrams":0,"desiredGrams":5}]}`,
		`{"edits":[{"variant":"bulat","previousGrams":0}]}`,
		`{"edits":[{"variant":"bulat","desiredGrams":5}]}`,
		`{"edits":[{"variant":"bulat","previousGrams":0,"desiredGrams":null}]}`,
		`{"edits":[{"variant":"bulat","previousGrams":0,"desiredGrams":5,"extra":1}]}`,
		`{"edits":[{"variant":"warna-warni-bulat","previousGrams":0,"desiredGrams":2000},{"variant":"warna-warna-bulat","previousGrams":0,"desiredGrams":3000}]}`,
		`{"edits":[{"variant":"bulat","previousGrams":0,"desiredGrams":5}]}{"extra":1}`,
	} {
		if got := postStock(ownerTok, badBody); got.Code != http.StatusBadRequest {
			t.Fatalf("bad body %s: status = %d, want 400 (%s)", badBody, got.Code, got.Body.String())
		}
	}

	// Valid stock update commits atomically to SQLite.
	okRes := postStock(ownerTok, `{"edits":[{"variant":"bulat","previousGrams":0,"desiredGrams":10500},{"variant":"warna-warni-bulat","previousGrams":0,"desiredGrams":4000}]}`)
	if okRes.Code != http.StatusOK {
		t.Fatalf("valid post = %d, body = %s", okRes.Code, okRes.Body.String())
	}
	var updated apiStockUpdateResponse
	if err := json.Unmarshal(okRes.Body.Bytes(), &updated); err != nil {
		t.Fatal(err)
	}
	if !updated.Saved || len(updated.Stock) != len(products) || updated.Stock[0].Grams != 10500 || updated.Stock[0].Kg != 10 {
		t.Fatalf("unexpected update response: %+v", updated)
	}

	// Independently verify committed SQLite rows.
	reopened, err := sqlite.OpenExisting(path)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	for variant, wantGrams := range map[string]int64{
		catalog.Bulat: 10500,
		catalog.StorageKey(catalog.WarnaWarniBulat): 4000,
		catalog.Panjang: 0,
	} {
		var gotGrams int64
		if err := reopened.QueryRow("SELECT grams FROM online_stock WHERE variant=?", variant).Scan(&gotGrams); err != nil || gotGrams != wantGrams {
			t.Fatalf("sqlite online_stock[%s] = %d (err=%v), want %d", variant, gotGrams, err, wantGrams)
		}
	}

	// A half-kilogram reservation leaves the legacy whole-kilogram value unchanged.
	buyer := &authBrowser{t: t, handler: handler, cookies: make(map[string]*http.Cookie)}
	key := startQuickOrderFixture(t, buyer)
	expectRedirect(t, buyer.request(http.MethodPost, "/pesan/cepat", url.Values{
		"intent": {"place"}, "key": {key}, "total": {"60000"}, "bulat-500g": {"1"},
		"method": {"pickup"}, "payment_method": {"at_pickup"},
		"guest_name": {"Tamu Uji"}, "contact_phone": {"081234567890"},
	}), "/orders/1")
	var packGrams, gramsRemaining, kgRemaining int64
	err = reopened.QueryRow(`SELECT l.pack_grams, s.grams, s.kg
		FROM order_lines l JOIN online_stock s ON s.variant = l.variant
		WHERE l.order_id = 1 AND l.variant = ?`, catalog.Bulat).Scan(&packGrams, &gramsRemaining, &kgRemaining)
	if err != nil || packGrams != 500 || gramsRemaining != 10000 || kgRemaining != 10 {
		t.Fatalf("reservation committed %d g pack, %d g / %d kg remaining (%v)", packGrams, gramsRemaining, kgRemaining, err)
	}
	legacy := postStock(ownerTok, `{"edits":[{"variant":"bulat","previousKg":10,"desiredKg":20}]}`)
	if legacy.Code != http.StatusConflict || !strings.Contains(legacy.Body.String(), "Update the Narita app") {
		t.Fatalf("legacy post = %d, body = %s", legacy.Code, legacy.Body)
	}
	conflictRes := postStock(ownerTok, `{"edits":[{"variant":"panjang","previousGrams":0,"desiredGrams":9000},{"variant":"bulat","previousGrams":10500,"desiredGrams":20000}]}`)
	if conflictRes.Code != http.StatusConflict {
		t.Fatalf("stale baseline post = %d, want 409 (%s)", conflictRes.Code, conflictRes.Body.String())
	}
	var conflict apiStockConflictResponse
	if err := json.Unmarshal(conflictRes.Body.Bytes(), &conflict); err != nil {
		t.Fatal(err)
	}
	if conflict.Error != conflictStockForm || len(conflict.Stock) != len(products) || conflict.Stock[0].Grams != 10000 {
		t.Fatalf("unexpected conflict response: %+v", conflict)
	}
	var panjangGrams int64
	if err := reopened.QueryRow("SELECT grams FROM online_stock WHERE variant=?", catalog.Panjang).Scan(&panjangGrams); err != nil || panjangGrams != 0 {
		t.Fatalf("conflict rolled back check: panjang = %d, want 0 (%v)", panjangGrams, err)
	}
}

func BenchmarkMobileStorefrontAPI(b *testing.B) {
	store, err := sqlite.Open(":memory:")
	if err != nil {
		b.Fatal(err)
	}
	defer store.Close()

	if err := store.SaveStockGrams(b.Context(), []sqlite.StockGramsEdit{
		{Variant: catalog.Bulat, PreviousGrams: 0, DesiredGrams: 25000},
		{Variant: catalog.Panjang, PreviousGrams: 0, DesiredGrams: 500},
	}); err != nil {
		b.Fatal(err)
	}
	handler, err := New(store)
	if err != nil {
		b.Fatal(err)
	}

	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		req := httptest.NewRequest(http.MethodGet, testOrigin+"/api/v1/storefront", nil)
		res := httptest.NewRecorder()
		handler.ServeHTTP(res, req)
		if res.Code != http.StatusOK {
			b.Fatalf("status = %d", res.Code)
		}
	}
}

func BenchmarkMobileStorefrontETag304(b *testing.B) {
	store, err := sqlite.Open(":memory:")
	if err != nil {
		b.Fatal(err)
	}
	defer store.Close()

	handler, err := New(store)
	if err != nil {
		b.Fatal(err)
	}
	seed := httptest.NewRecorder()
	handler.ServeHTTP(seed, httptest.NewRequest(http.MethodGet, testOrigin+"/api/v1/storefront", nil))
	etag := seed.Header().Get("ETag")

	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		req := httptest.NewRequest(http.MethodGet, testOrigin+"/api/v1/storefront", nil)
		req.Header.Set("If-None-Match", etag)
		res := httptest.NewRecorder()
		handler.ServeHTTP(res, req)
		if res.Code != http.StatusNotModified {
			b.Fatalf("status = %d", res.Code)
		}
	}
}

func BenchmarkMobileDestinationsAPI(b *testing.B) {
	store, err := sqlite.Open(":memory:")
	if err != nil {
		b.Fatal(err)
	}
	defer store.Close()

	handler, err := New(store)
	if err != nil {
		b.Fatal(err)
	}

	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		req := httptest.NewRequest(http.MethodGet, testOrigin+"/api/v1/shipping/destinations?q=jakarta", nil)
		res := httptest.NewRecorder()
		handler.ServeHTTP(res, req)
		if res.Code != http.StatusOK {
			b.Fatalf("status = %d", res.Code)
		}
	}
}

func BenchmarkMobileShippingQuoteAPI(b *testing.B) {
	store, err := sqlite.Open(":memory:")
	if err != nil {
		b.Fatal(err)
	}
	defer store.Close()

	handler, err := New(store)
	if err != nil {
		b.Fatal(err)
	}

	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		req := httptest.NewRequest(http.MethodGet, testOrigin+"/api/v1/shipping/quote?province=dki_jakarta&grams=1500", nil)
		res := httptest.NewRecorder()
		handler.ServeHTTP(res, req)
		if res.Code != http.StatusOK {
			b.Fatalf("status = %d", res.Code)
		}
	}
}
