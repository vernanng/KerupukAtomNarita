package httpserver

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"example.com/go-web-app/internal/sqlite"
)

func TestSharedNavigation(t *testing.T) {
	store, err := sqlite.Open(filepath.Join(t.TempDir(), "navigation.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	session := strings.Repeat("a", 64)
	if _, err := store.Exec("INSERT INTO accounts(id,phone,role) VALUES (1,'62811111111','staff')"); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Exec("INSERT INTO sessions(token_hash,account_id,expires_at) VALUES (?,1,unixepoch()+3600)", hash(session)); err != nil {
		t.Fatal(err)
	}
	grantOwnerFixture(t, store, 1, session)
	handler, err := New(store)
	if err != nil {
		t.Fatal(err)
	}
	get := func(path string, signedIn bool) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		if signedIn {
			req.AddCookie(&http.Cookie{Name: sessionCookie, Value: session})
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)
		return w
	}

	legacy := "/masuk?lang=en&next=" + url.QueryEscape("/blog?lang=en#konten-utama")
	for _, tc := range []struct {
		path, account, content, current string
		signedIn, private               bool
	}{
		{"/", "Masuk", "Ikan Tenggiri", `aria-current="page">Narita.</a>`, false, false},
		{"/?bulat=-1&panjang=1", "Masuk", "Pilih varian kerupuk", `aria-current="page">Narita.</a>`, false, false},
		{"/?lang=en", "Masuk", "Pilih varian kerupuk", `aria-current="page">Narita.</a>`, false, false},
		{"/?lang=en", "Akun", "Pilih varian kerupuk", `aria-current="page">Narita.</a>`, true, false},
		{"/blog", "Masuk", "Blog Narita", `aria-current="page">Blog</a>`, false, false},
		{"/blog?lang=en", "Akun", "Blog Narita", `aria-current="page">Blog</a>`, true, false},
		{"/blog/ambil-kerupuk-atom-di-moro", "Masuk", "Kembali ke Blog Narita", `aria-current="location">Blog</a>`, false, false},
		{legacy, "Masuk", "Masuk dengan email", `aria-current="page">Masuk</a>`, false, true},
		{"/orders", "Akun", "Pesanan saya", `aria-current="location">Akun</a>`, true, true},
	} {
		t.Run(tc.path, func(t *testing.T) {
			w := get(tc.path, tc.signedIn)
			body := w.Body.String()
			_, nav, ok := strings.Cut(body, `<nav id="brand-navigation"`)
			nav, _, closed := strings.Cut(nav, "</nav>")
			if w.Code != http.StatusOK || w.Header().Get("Content-Language") != "id" || !strings.Contains(body, `<html lang="id">`) || !ok || !closed || !strings.Contains(body, tc.content) {
				t.Fatalf("missing header or page content at HTTP %d", w.Code)
			}
			if strings.Count(body, `<header class="masthead">`) != 1 || strings.Count(body, `id="brand-navigation"`) != 1 ||
				!strings.Contains(body, `id="narita-navigation" hx-boost:inherited="true"`) || !strings.Contains(body, `id="narita-page"`) ||
				!strings.Contains(body, `href="#konten-utama">Lewati ke konten utama</a>`) || !strings.Contains(body, tc.current) {
				t.Fatal("missing shared header, skip link or current destination")
			}
			if tc.private && (!strings.Contains(body, `data-private-navigation`) || !strings.Contains(w.Header().Get("Cache-Control"), "no-store")) {
				t.Fatal("private page can be cached in history")
			}
			accountLink := "/masuk"
			if strings.HasPrefix(tc.path, "/blog") {
				accountLink += "?next=" + url.QueryEscape(strings.Split(tc.path, "?")[0])
			} else if tc.path == legacy {
				accountLink += "?next=" + url.QueryEscape("/blog#konten-utama")
			}
			for _, link := range []string{
				`aria-label="Navigasi utama"`, `href="/#produk">Produk</a>`, `href="/pesan"`,
				`popovertarget="site-menu"`, `id="site-menu" class="site-menu" popover`, `href="/blog"`, `>Blog</a>`,
				`href="` + accountLink + `"`, ">" + tc.account + "</a>",
			} {
				if !strings.Contains(nav, link) {
					t.Errorf("navigation missing %s", link)
				}
			}
			if strings.Contains(body, "lang=en") || strings.Contains(body, "lang%3Den") {
				t.Error("legacy language preference propagated into the page")
			}
		})
	}
	blog := get("/blog", false)
	if blog.Code != http.StatusOK || !strings.Contains(blog.Header().Get("Cache-Control"), "no-store") {
		t.Errorf("expected a non-cacheable blog page, got HTTP %d with %q", blog.Code, blog.Header().Get("Cache-Control"))
	}
	if w := get("/orders", false); w.Code != http.StatusSeeOther || w.Header().Get("Location") != "/masuk?next=%2Forders" {
		t.Errorf("guest orders request returned HTTP %d, location %q", w.Code, w.Header().Get("Location"))
	}
	if w := get("/admin/buku", false); w.Code != http.StatusSeeOther || w.Header().Get("Location") != "/masuk?next=%2Fadmin%2Fbuku" {
		t.Errorf("guest Buku request returned HTTP %d, location %q", w.Code, w.Header().Get("Location"))
	}
	buku := get("/admin/buku/kas", true).Body.String()
	if !strings.Contains(buku, `data-layout="buku" lang="en" data-private-navigation`) ||
		!strings.Contains(buku, `id="konten-utama" tabindex="-1" hx-boost:inherited="false"`) ||
		!strings.Contains(buku, `aria-current="page">Cash close</a>`) ||
		!strings.Contains(buku, `>Tax review</a>`) {
		t.Error("Buku lost its private layout, native forms, current report marker or role-specific reports")
	}
}

func TestNativeNavigationLoadsOnlyCurrentLayoutStyles(t *testing.T) {
	_, browser := authFixture(t, nil)
	guest := browser()
	for _, tc := range []struct {
		path   string
		active []string
	}{
		{"/", []string{"showcase", "showcase blog-page"}},
		{"/blog", []string{"blog-page", "showcase blog-page"}},
		{"/pesan", []string{"account"}},
	} {
		t.Run(tc.path, func(t *testing.T) {
			w := guest.request(http.MethodGet, tc.path, nil)
			if w.Code != http.StatusOK {
				t.Fatalf("page returned HTTP %d", w.Code)
			}
			for _, layout := range []string{"account", "showcase blog-page", "showcase", "blog-page", "buku"} {
				deferred := strings.Contains(w.Body.String(), `<template data-layout-style="`+layout+`">`)
				if deferred == slices.Contains(tc.active, layout) {
					t.Errorf("unexpected stylesheet state for %s, deferred %t", layout, deferred)
				}
			}
		})
	}
}

func TestBrowserErrorsInIndonesian(t *testing.T) {
	store, browser := authFixture(t, nil)
	guest, customer := browser(), browser()
	legacySession(t, store, customer, 1, "customer")
	for _, tc := range []struct {
		visitor                      *authBrowser
		method, path, message, allow string
		status                       int
	}{
		{guest, "GET", "/blog/tidak-ada?lang=en", "Halaman tidak ditemukan.", "", 404},
		{guest, "GET", "/static/tidak-ada.webp", "Halaman tidak ditemukan.", "", 404},
		{guest, "POST", "/blog?lang=en", "Metode permintaan tidak diizinkan.", "GET, HEAD", 405},
		{customer, "GET", "/checkout/quotes/retired?lang=en", "Halaman tidak ditemukan.", "", 404},
		{customer, "GET", "/orders/999?lang=en", "Halaman tidak ditemukan.", "", 404},
		{customer, "GET", "/admin/buku?lang=en", "Verified owner access is required.", "", 403},
	} {
		t.Run(tc.path, func(t *testing.T) {
			w := tc.visitor.request(tc.method, tc.path, nil)
			if w.Code != tc.status || w.Body.String() != tc.message+"\n" ||
				w.Header().Get("Content-Language") != "id" || w.Header().Get("Allow") != tc.allow {
				t.Fatalf("got HTTP %d, headers %v, body %q", w.Code, w.Header(), w.Body.String())
			}
		})
	}
}

func TestShopperReturnPaths(t *testing.T) {
	_, browser := authFixture(t, nil)
	b := browser()
	for _, tc := range []struct{ path, next string }{
		{"/produk/bulat?utm_source=test", "/produk/bulat"},
		{"/policies/shipping-policy?phone=private", "/policies/shipping-policy"},
		{"/pesan", "/pesan"},
		{"/pesan?panjang=1&bulat=2", "/pesan?bulat=2&panjang=1"},
		{"/pesan/keranjang?bulat=2", "/pesan/keranjang?bulat=2"},
		{"/pesan/checkout?bulat=2", "/pesan/checkout?bulat=2"},
		{"/?lanjut=1&bulat=2&panjang=1", "/?lanjut=1&bulat=2&panjang=1#quick-order"},
	} {
		t.Run(tc.path, func(t *testing.T) {
			page := b.request("GET", tc.path, nil)
			accessCode(t, page, 200, `href="/masuk?next=`+url.QueryEscape(tc.next)+`"`)
			if strings.HasPrefix(tc.path, "/pesan/keranjang") {
				accessCode(t, page, 200, `method="get" action="/pesan/checkout"`)
				accessCode(t, page, 200, `href="/pesan?bulat=2" aria-current="location">Pesan</a>`)
			}
			login := b.loginPage(tc.next)
			accessCode(t, login, 200, `mode=register&amp;next=`+url.QueryEscape(tc.next))
		})
	}
	for _, query := range []string{"lanjut=1&bulat=1&contact_phone=private", "lanjut=1&bulat=1&bulat=2", "lanjut=1&bulat=-1"} {
		if strings.Contains(b.request("GET", "/?"+query, nil).Body.String(), "data-private-navigation") {
			t.Errorf("invalid resume accepted: %s", query)
		}
	}
}

func TestCartImportAfterSignIn(t *testing.T) {
	store, browser := authFixture(t, nil)
	b := browser()
	expectRedirect(t, b.request("POST", "/pesan/keranjang", url.Values{"account": {"0"}, "action": {"bulat:5"}, "step": {"cart"}}), "/pesan/keranjang#product-bulat")
	legacySession(t, store, b, 77, "customer")
	accessExec(t, store, "INSERT INTO saved_carts(owner,cart) VALUES('a77','panjang=2')")
	accessCode(t, b.request("GET", "/pesan/keranjang?bulat=5", nil), 200, "Tambahkan ke akun")
	for range 2 {
		expectRedirect(t, b.request("POST", "/pesan/keranjang", url.Values{"account": {"77"}, "action": {"import"}, "step": {"cart"}, "base": {"bulat=5"}}), "/pesan/keranjang")
	}
	page := b.request("GET", "/pesan/keranjang", nil)
	accessCode(t, page, 200, "7 kg")
	accessCode(t, page, 200, "Rp 560.000")
}
