package httpserver

import (
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestStorefrontShowcase(t *testing.T) {
	_, browser := authFixture(t, nil)
	guest := browser()
	for _, path := range []string{"/", "/?lang=en#produk", "/?lang=unknown&review=1&bulat=-1"} {
		t.Run(path, func(t *testing.T) {
			req := httptest.NewRequest("GET", testOrigin+path, nil)
			req.Header.Set("Accept-Language", "en-US,en;q=0.9")
			req.AddCookie(&http.Cookie{Name: "lang", Value: "en"})
			w := httptest.NewRecorder()
			guest.handler.ServeHTTP(w, req)
			body := w.Body.String()
			if w.Code != http.StatusOK || w.Header().Get("Content-Language") != "id" {
				t.Fatalf("got %d, Content-Language %q", w.Code, w.Header().Get("Content-Language"))
			}
			want := []string{
				`<html lang="id">`, `<title>Narita · Kerupuk Atom dari Moro</title>`, `content="Kenali varian Kerupuk Atom Narita`,
				`aria-label="Navigasi utama"`, `Lewati ke konten utama`, `Ikan Tenggiri`,
				`id="konten-utama" tabindex="-1"`, `id="produk"`, `class="et-hero"`,
				`fetchpriority="high"`, `src="/static/halal-mark.webp?v=`, `alt="Logo Halal"`, `data-slot="number-field-group"`, `data-slot="button"`,
				`class="warisan-order"`, `alt="Kerupuk Atom Narita Bulat dalam kemasan 500 g"`, `Foto menampilkan kemasan 500 g. Harga dan jumlah pesanan dihitung per kilogram.`,
				`src="/static/htmx.min.js?v=`, `hx-boost:inherited="true"`, `hx-select:inherited="#narita-page"`,
				`Pilih varian kerupuk`, `Resep turun-temurun`, `title="Peta Kerupuk Atom Narita"`, `Buka Google Maps`,
				`aria-label="Salin kode lokasi`, `data-copied="Kode lokasi tersalin"`, `Kepulauan Riau`,
			}
			for _, content := range want {
				if !strings.Contains(body, content) {
					t.Errorf("missing %q", content)
				}
			}
			rest := body
			for _, card := range []string{
				`href="/produk/bulat"><img src="/static/varian-bulat.webp?v=4"`,
				`href="/produk/warna-warni-bulat"><img src="/static/varian-warna-warni-bulat.webp?v=4"`,
				`href="/produk/panjang"><img src="/static/varian-panjang.webp?v=4"`,
				`href="/produk/warna-warni-panjang"><img src="/static/varian-warna-warni-panjang.webp?v=4"`,
			} {
				_, after, found := strings.Cut(rest, card)
				if !found {
					t.Fatalf("missing or out-of-order card %q", card)
				}
				rest = after
			}
			for _, removed := range []string{`class="toggle"`, `language-switch`, `lang="en"`, `?lang=`, `Cracker varieties`, `href="/checkout`, "/static/home-pack-labelled"} {
				if strings.Contains(body, removed) {
					t.Errorf("unexpected %q", removed)
				}
			}
		})
	}
}

func TestUnavailableCheckoutPreservesOrdersAndStock(t *testing.T) {
	t.Setenv("NARITA_BON_REQUESTS_ENABLED", "true")
	t.Setenv("NARITA_DOKU_MODE", "")
	store, browser := authFixture(t, nil)
	customer, owner := browser(), browser()
	legacySession(t, store, customer, 1, "customer")
	legacySession(t, store, owner, 2, "owner")
	grantOwnerFixture(t, store, 2, owner.cookies[sessionCookie].Value)
	for _, statement := range []string{
		"UPDATE online_stock SET kg=10 WHERE variant='bulat'",
		"INSERT INTO bon_limits(account_id,limit_kg,approved_by) VALUES(1,10,2)",
		`INSERT INTO orders(id,account_id,method,address,subtotal,shipping_fee,total,total_kg,created_at,expires_at,request_key)
		VALUES(1,1,'batam','Alamat lama',1680000,50000,1730000,21,unixepoch(),unixepoch()+900,'existing')`,
		"INSERT INTO order_lines(order_id,variant,kg,unit_price) VALUES(1,'bulat',21,80000)",
		"INSERT INTO bon_pickups(id,account_id,request_key,source,state,kg,total) VALUES(1,1,'old-pickup','online','requested',2,160000)",
		"INSERT INTO bon_lines(pickup_id,variant,kg,unit_price) VALUES(1,'bulat',2,80000)",
		`INSERT INTO delivery_quotes(id,account_id,cart,method,address,subtotal,shipping_fee,total_kg,created_at)
		VALUES('stale',1,'bulat=2','pickup','',160000,0,2,unixepoch())`,
	} {
		if _, err := store.Exec(statement); err != nil {
			t.Fatal(err)
		}
	}

	for _, visitor := range []*authBrowser{customer, owner} {
		page := visitor.request("GET", "/pesan/checkout?bulat=20", nil)
		accessCode(t, page, 200, "Pembayaran online sementara tidak tersedia")
		accessCode(t, page, 200, "Ongkir Batam Rp 40.000 per 20 kg.")
		if strings.Contains(page.Body.String(), `value="batam"`) {
			t.Fatal("checkout offered Batam delivery while online orders were unavailable")
		}
		for _, tc := range []struct {
			path, message string
			status        int
		}{
			{"/checkout/quotes", "Buka kembali pilihan pengiriman sebelum melanjutkan.", http.StatusBadRequest},
			{"/checkout/quotes/stale/reserve", invalidVariant, http.StatusBadRequest},
			{"/bon", "data bon tidak valid", http.StatusBadRequest},
		} {
			req := httptest.NewRequest(http.MethodPost, testOrigin+tc.path, strings.NewReader("bulat=2&method=pickup&key=old-bon"))
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			req.Header.Set("Origin", testOrigin)
			req.Header.Set("HX-Request", "true")
			for _, cookie := range visitor.cookies {
				req.AddCookie(cookie)
			}
			w := httptest.NewRecorder()
			visitor.handler.ServeHTTP(w, req)
			if w.Code != tc.status || w.Body.String() != tc.message+"\n" || w.Header().Get("Location") != "" || w.Header().Get("HX-Redirect") != "" {
				t.Errorf("%s returned %d, %v", tc.path, w.Code, w.Header())
			}
		}
	}

	accessCode(t, customer.request("POST", "/checkout/quotes/stale/reserve", nil), http.StatusServiceUnavailable, "Pembayaran online sementara tidak tersedia.")
	var orders, lines, quotes, pickups, stock, total int
	err := store.QueryRow(`SELECT (SELECT COUNT(*) FROM orders), (SELECT COUNT(*) FROM order_lines),
		(SELECT COUNT(*) FROM delivery_quotes), (SELECT COUNT(*) FROM bon_pickups),
		(SELECT kg FROM online_stock WHERE variant='bulat'), (SELECT total FROM orders WHERE id=1)`).
		Scan(&orders, &lines, &quotes, &pickups, &stock, &total)
	if err != nil || orders != 1 || lines != 1 || quotes != 1 || pickups != 1 || stock != 10 || total != 21*80000+50000 {
		t.Fatalf("after stale requests: orders=%d lines=%d quotes=%d pickups=%d stock=%d total=%d err=%v",
			orders, lines, quotes, pickups, stock, total, err)
	}
	for _, tc := range []struct {
		visitor          *authBrowser
		path, want, gone string
	}{
		{browser(), "/checkout?lang=en", "Pesan Kerupuk Atom", "Buat pesanan"},
		{customer, "/pesan/checkout?bulat=1", "Lihat Pesanan</button>", `value="online"`},
		{customer, "/pesan/keranjang?bulat=2", "Lanjut ke pengiriman</button>", "Bayar online</button>"},
		{customer, "/pesan/keranjang?bulat=2&warna-warni-bulat=1", "1 kg diminta, 0 kg tersedia", "Lanjut ke pengiriman</button>"},
		{customer, "/pesan/checkout?warna-warni-bulat=1", "Lihat Pesanan</button>", `value="online"`},
		{customer, "/checkout/quotes/stale", "Periksa pesanan", "Bayar online</button>"},
		{customer, "/orders", `href="/orders/1"`, "Pesan produk"},
		{customer, "/orders/1", "Pembayaran online belum tersedia.", `action="/orders/1/pay"`},
		{customer, "/bon?bulat=2", `action="/bon"`, `action="/admin/bon"`},
		{customer, "/bon/1", "Menunggu izin pemilik", `action="/bon"`},
		{owner, "/admin/bon?pelanggan=1", `action="/admin/bon"`, `action="/bon"`},
	} {
		w := tc.visitor.request("GET", tc.path, nil)
		if w.Code != 200 || !strings.Contains(w.Body.String(), tc.want) || strings.Contains(w.Body.String(), tc.gone) {
			t.Errorf("%s: %d %s", tc.path, w.Code, w.Body.String())
		}
	}
	const staffBon = "/admin/bon"
	form := owner.request("GET", staffBon+"?pelanggan=1&bulat=2&panjang=1&warna-warni-panjang=", nil)
	for _, field := range []string{`name="bulat" value="2"`, `name="panjang" value="1"`, `name="warna-warni-panjang" value="0"`, `name="warna-warni-bulat" value="0"`, `Warna Warni Bulat (kg)`} {
		if form.Code != http.StatusOK || !strings.Contains(form.Body.String(), field) {
			t.Fatalf("counter form status %d, expected %s", form.Code, field)
		}
	}
	for _, retired := range []string{"lonjong", "longjong"} {
		if w := owner.request("GET", staffBon+"?pelanggan=1&panjang=2&"+retired+"=1", nil); w.Code != http.StatusBadRequest {
			t.Fatalf("retired quantity in prefilled form returned %d", w.Code)
		}
		w := owner.request("POST", staffBon, url.Values{"customer": {"1"}, "bulat": {"2"}, retired: {"1"}, "key": {"retired-variant"}})
		if w.Code != http.StatusBadRequest {
			t.Fatalf("counter pickup with %s returned %d", retired, w.Code)
		}
	}
	for _, invalid := range [][]string{{"2", "1"}, {"0"}, {"4294967296"}} {
		w := owner.request("POST", staffBon, url.Values{
			"customer": {"1"}, "bulat": invalid, "key": {"invalid-counter-pickup"},
		})
		if w.Code != http.StatusBadRequest {
			t.Fatalf("counter pickup with bulat=%q returned %d", invalid, w.Code)
		}
	}
	request := url.Values{"customer": {"1"}, "bulat": {"2"}, "panjang": {"1"}, "key": {"counter-pickup"}}
	expectRedirect(t, owner.request("POST", staffBon, request), "/bon/2")
	expectRedirect(t, owner.request("POST", staffBon, request), "/bon/2")
	if w := customer.request("GET", "/bon/2", nil); w.Code != 200 || !strings.Contains(w.Body.String(), "Panjang · 1 kg × Rp 80.000") {
		t.Fatalf("Panjang Bon receipt returned %d: %s", w.Code, w.Body)
	}
	var kg, counterLines int
	err = store.QueryRow(`SELECT total, kg, (SELECT kg FROM online_stock WHERE variant='bulat'),
		(SELECT COUNT(*) FROM bon_pickups WHERE source='counter'),
		(SELECT COUNT(*) FROM bon_lines WHERE pickup_id=2 AND variant IN ('bulat','panjang'))
		FROM bon_pickups WHERE id=2 AND source='counter'`).Scan(&total, &kg, &stock, &pickups, &counterLines)
	if err != nil || total != 2*80000+1*80000 || kg != 3 || stock != 10 || pickups != 1 || counterLines != 2 {
		t.Fatalf("counter pickup total=%d kg=%d online stock=%d pickups=%d lines=%d err=%v", total, kg, stock, pickups, counterLines, err)
	}
	request = url.Values{"customer": {"1"}, "warna-warni-bulat": {"2"}, "key": {"new-variant-counter-pickup"}}
	const legacy = "warna-warna-bulat"
	request.Set(legacy, "2")
	if w := owner.request("POST", staffBon, request); w.Code != http.StatusBadRequest {
		t.Fatalf("counter pickup with both spellings returned %d", w.Code)
	}
	request.Del(legacy)
	expectRedirect(t, owner.request("POST", staffBon, request), "/bon/3")
	request.Del("warna-warni-bulat")
	request.Set(legacy, "2")
	expectRedirect(t, owner.request("POST", staffBon, request), "/bon/3")
	if w := customer.request("GET", "/bon/3", nil); w.Code != 200 || !strings.Contains(w.Body.String(), "Warna Warni Bulat · 2 kg × Rp 80.000") {
		t.Fatalf("counter Bon receipt returned %d: %s", w.Code, w.Body)
	}
	var unitPrice int
	err = store.QueryRow(`SELECT p.total,l.kg,l.unit_price,s.kg FROM bon_pickups p
		JOIN bon_lines l ON l.pickup_id=p.id JOIN online_stock s ON s.variant=l.variant
		WHERE p.id=3 AND p.source='counter' AND l.variant='warna-warna-bulat'`).Scan(&total, &kg, &unitPrice, &stock)
	if err != nil || total != 2*80000 || kg != 2 || unitPrice != 80000 || stock != 0 {
		t.Fatalf("new variant counter Bon: total=%d kg=%d unit price=%d online stock=%d err=%v", total, kg, unitPrice, stock, err)
	}
}

func TestStoreCompression(t *testing.T) {
	_, browser := authFixture(t, nil)
	handler := browser().handler
	check := func(encoding string) *httptest.ResponseRecorder {
		req := httptest.NewRequest("GET", "/", nil)
		req.Header.Set("Accept-Encoding", encoding)
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)
		return w
	}
	plain := check("br, gzip;q=0")
	compressed := check("br, gzip")
	if plain.Header().Get("Content-Encoding") != "" || compressed.Header().Get("Content-Encoding") != "gzip" || compressed.Body.Len() >= plain.Body.Len() {
		t.Fatal("incorrect encoding negotiation")
	}
	reader, err := gzip.NewReader(compressed.Body)
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	data, err := io.ReadAll(reader)
	if err != nil || string(data) != plain.Body.String() {
		t.Fatal("compressed homepage changed")
	}
}
