package httpserver

import (
	"bytes"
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
				`id="konten-utama" tabindex="-1"`, `id="produk"`, `class="et-hero"`, `class="order-jump" href="#quick-order" hidden`, `aria-label="Varian berikutnya"`,
				`fetchpriority="high"`, `src="/static/halal-mark.webp?v=`, `alt="Logo Halal"`, `data-slot="number-field-group"`, `data-slot="button"`,
				`class="warisan-order"`, `alt="Kerupuk Atom Narita Bulat dalam kemasan 500 g"`, `Foto menampilkan kemasan 500 g. Tersedia ukuran 500 g (Rp 60.000) dan 1 kg (Rp 120.000) dari stok yang sama.`,
				`src="/static/htmx.min.js?v=`, `hx-boost:inherited="true"`, `hx-select:inherited="#narita-page"`,
				`Pilih varian kerupuk`, `Resep turun-temurun`, `Buka Google Maps`,
				`<template><iframe tabindex="-1" title="Peta Kerupuk Atom Narita" src=`,
				`<noscript><iframe tabindex="-1" title="Peta Kerupuk Atom Narita" src=`,
				`target="_blank" rel="noopener noreferrer">Buka Google Maps`,
				`aria-label="Salin kode lokasi`, `data-copied="Kode lokasi tersalin"`, `data-copy-fallback="Kode dipilih. Salin teks yang tersorot."`,
				`inputmode="tel" placeholder="Contoh 081234567890"`, `enterkeyhint="next"`, `enterkeyhint="done"`, `Kepulauan Riau`,
				`data-stock-label hidden></p>`,
				`href="https://wa.me/6281268415522?text=Halo+Narita%2C+saya+ingin+bertanya+tentang+pesanan+grosir+Kerupuk+Atom+Narita." target="_blank" rel="noopener noreferrer" hx-boost="false">Chat WhatsApp`,
			}
			for _, content := range want {
				if !strings.Contains(body, content) {
					t.Errorf("missing %q", content)
				}
			}
			for _, item := range products {
				if strings.Count(body, `data-pack="`+item.Key+`"`) != 1 {
					t.Errorf("missing or repeated package for %s", item.Key)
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
			for _, removed := range []string{`class="toggle"`, `language-switch`, `lang="en"`, `?lang=`, `Cracker varieties`, `href="/checkout`, "/static/home-pack-labelled", "628983703325", "Stok online", "Stok diperiksa saat memesan"} {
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
		VALUES('stale',1,'bulat=2','pickup','',240000,0,2,unixepoch())`,
	} {
		if _, err := store.Exec(statement); err != nil {
			t.Fatal(err)
		}
	}

	for _, visitor := range []*authBrowser{customer, owner} {
		page := visitor.request("GET", "/pesan/checkout?bulat=20", nil)
		accessCode(t, page, 200, "Pembayaran online sementara tidak tersedia")
		accessCode(t, page, 200, "Pengiriman ke Batam, Karimun, dan Tanjung Batu memerlukan pembayaran online yang sementara belum tersedia.")
		accessCode(t, page, 200, "Ongkir Batam Rp 40.000 per 20 kg.")
		if strings.Contains(page.Body.String(), "Pengiriman ke Batam belum tersedia untuk keranjang ini.") {
			t.Fatal("offline 20 kg checkout blamed cart weight instead of online payment availability")
		}
		if strings.Contains(page.Body.String(), `value="batam"`) {
			t.Fatal("checkout offered Batam delivery while online orders were unavailable")
		}
		for _, tc := range []struct {
			path, message string
			status        int
		}{
			{"/checkout/quotes", "Buka kembali pilihan pengiriman sebelum melanjutkan.", http.StatusBadRequest},
			{"/checkout/quotes/stale/reserve", invalidVariant, http.StatusBadRequest},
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
		{customer, "/pesan/keranjang?bulat=2&warna-warni-bulat=1", "1 kg Warna Warni Bulat diminta, 0 kg tersedia", "Lanjut ke pengiriman</button>"},
		{customer, "/pesan/checkout?warna-warni-bulat=1", "Lihat Pesanan</button>", `value="online"`},
		{customer, "/checkout/quotes/stale", "Periksa pesanan", "Bayar online</button>"},
		{customer, "/orders", `href="/orders/1"`, "Pesan produk"},
		{customer, "/orders/1", "Pembayaran online belum tersedia.", `action="/orders/1/pay"`},
		{customer, "/bon/1", "Pengajuan ditutup", `action="/bon"`},
	} {
		w := tc.visitor.request("GET", tc.path, nil)
		if w.Code != 200 || !strings.Contains(w.Body.String(), tc.want) || strings.Contains(w.Body.String(), tc.gone) {
			t.Errorf("%s: %d %s", tc.path, w.Code, w.Body.String())
		}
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

func TestStorefrontHidesOnlineStockCount(t *testing.T) {
	t.Setenv("NARITA_SEARCH_INDEXING", "true")
	t.Setenv("NARITA_PUBLIC_URL", "https://shop.example.com")
	store, browser := authFixture(t, nil)
	guest, owner := browser(), browser()
	legacySession(t, store, owner, 2, "owner")
	grantOwnerFixture(t, store, 2, owner.cookies[sessionCookie].Value)
	for _, stmt := range []string{
		"UPDATE online_stock SET kg=47 WHERE variant='bulat'",
		"UPDATE online_stock SET kg=0 WHERE variant='panjang'",
		"UPDATE online_stock SET kg=10 WHERE variant='warna-warna-bulat'",
		"UPDATE online_stock SET kg=20 WHERE variant='warna-warni-panjang'",
	} {
		if _, err := store.Exec(stmt); err != nil {
			t.Fatal(err)
		}
	}

	homeRes := guest.request(http.MethodGet, "/", nil)
	accessCode(t, homeRes, http.StatusOK, `data-stock-label hidden></p>`)
	homeBody := homeRes.Body.String()
	for _, forbidden := range []string{"Stok online", "Stok diperiksa saat memesan", "47 kg"} {
		if strings.Contains(homeBody, forbidden) {
			t.Fatalf("GET / unexpectedly contained %q", forbidden)
		}
	}

	quickRes := guest.request(http.MethodGet, "/?bulat=1", nil)
	accessCode(t, quickRes, http.StatusOK, `id="quick-stock-bulat" data-stock-label data-available-grams="47000" hidden></p>`)
	quickBody := quickRes.Body.String()
	if !strings.Contains(quickBody, `id="quick-stock-panjang" data-stock-label data-available-grams="0">Stok habis</p>`) {
		t.Fatalf("GET /?bulat=1 missing sold-out indicator for panjang")
	}
	if strings.Contains(quickBody, "Stok online") || strings.Contains(quickBody, "47 kg") {
		t.Fatalf("GET /?bulat=1 exposed online stock count")
	}

	bulatRes := guest.request(http.MethodGet, "/produk/bulat", nil)
	accessCode(t, bulatRes, http.StatusOK,
		`<p class="variant-sheet__stock" data-availability="in-stock">Tersedia</p>`)
	bulatPage := bulatRes.Body.String()
	if strings.Contains(bulatPage, "Stok online") || strings.Contains(bulatPage, "47 kg") {
		t.Fatalf("GET /produk/bulat exposed online stock count")
	}

	panjangRes := guest.request(http.MethodGet, "/produk/panjang", nil)
	accessCode(t, panjangRes, http.StatusOK,
		`<p class="variant-sheet__stock" data-availability="out-of-stock">Stok habis</p>`)
	if strings.Contains(panjangRes.Body.String(), "Stok online") || !strings.Contains(panjangRes.Body.String(), `"availability":"https://schema.org/OutOfStock"`) {
		t.Fatalf("GET /produk/panjang exposed Stok online or missing OutOfStock schema")
	}

	pickerRes := guest.request(http.MethodGet, "/pesan", nil)
	accessCode(t, pickerRes, http.StatusOK,
		`<h2 id="product-panjang">Panjang</h2>`+"\n"+`<p class="checkout-product__stock">Stok habis</p>`)
	pickerBody := pickerRes.Body.String()
	if strings.Contains(pickerBody, "Stok online") || strings.Contains(pickerBody, "47 kg") {
		t.Fatalf("GET /pesan exposed online stock count")
	}

	cartRes := guest.request(http.MethodGet, "/pesan/keranjang?bulat=2", nil)
	accessCode(t, cartRes, http.StatusOK, `Bulat`)
	cartBody := cartRes.Body.String()
	if strings.Contains(cartBody, "Stok online") || strings.Contains(cartBody, "47 kg") {
		t.Fatalf("GET /pesan/keranjang?bulat=2 exposed online stock count")
	}
	accessCode(t, guest.request(http.MethodGet, "/pesan/keranjang?bulat=60", nil), http.StatusOK, "60 kg Bulat diminta, 47 kg tersedia.")

	form := url.Values{
		"intent": {"order"}, "bulat": {"60"}, "method": {"pickup"}, "payment_method": {"at_pickup"},
		"guest_name": {"Tamu Uji"}, "contact_phone": {"081234567890"},
	}
	shortRes := guest.request(http.MethodPost, "/pesan/cepat", form)
	accessCode(t, shortRes, http.StatusConflict, "Stok Bulat tersedia 47 kg. Ubah jumlah dan coba lagi.")
	shortBody := shortRes.Body.String()
	for _, want := range []string{
		`class="quick-stock quick-stock-warning" id="quick-stock-bulat" data-stock-label data-available-grams="47000">Tersedia 47 kg</p>`,
		`id="quick-stock-warna-warni-bulat" data-stock-label data-available-grams="10000" hidden></p>`,
	} {
		if !strings.Contains(shortBody, want) {
			t.Fatalf("POST /pesan/cepat 409 missing %q", want)
		}
	}
	if strings.Contains(shortBody, "Stok online") {
		t.Fatalf("POST /pesan/cepat 409 unexpectedly contained Stok online")
	}

	stockRes := owner.request(http.MethodGet, "/admin/stok", nil)
	accessCode(t, stockRes, http.StatusOK, `<output data-stock-total>77</output> kg`)
	if !strings.Contains(stockRes.Body.String(), `value="47"`) {
		t.Fatalf("GET /admin/stok missing exact stock value 47")
	}
}

func TestHomePricingCopyUsesViewPrices(t *testing.T) {
	views := loadServerViews(nil, nil, nil, googleConfig{})
	page := struct {
		storefrontPage
		Price, Price500g int64
	}{Price: 123000, Price500g: 65000}
	var w bytes.Buffer
	if err := views.ExecuteTemplate(&w, "home-page", page); err != nil {
		t.Fatal(err)
	}
	body := w.String()
	prices := "500 g (Rp 65.000) dan 1 kg (Rp 123.000)"
	if !strings.Contains(body, "Foto menampilkan kemasan 500 g. Tersedia ukuran "+prices) ||
		!strings.Contains(body, "Bagaimana pengemasannya?</summary><p>Tersedia dalam kemasan "+prices) ||
		!strings.Contains(body, "Bisa. Pilih kemasan 500 g (Rp 65.000) atau 1 kg (Rp 123.000) untuk setiap varian.") {
		t.Fatal("home pricing copy does not reflect view prices")
	}
}
