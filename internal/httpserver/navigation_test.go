package httpserver

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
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
		path, account, content string
		signedIn               bool
	}{
		{"/", "Masuk", "Oleh-oleh", false},
		{"/?bulat=-1&lonjong=1", "Masuk", "Varian kerupuk", false},
		{"/?lang=en", "Masuk", "Varian kerupuk", false},
		{"/?lang=en", "Akun", "Varian kerupuk", true},
		{"/blog", "Masuk", "Blog Narita", false},
		{"/blog?lang=en", "Akun", "Blog Narita", true},
		{legacy, "Masuk", "Masuk dengan email", false},
		{legacy, "Akun", "Pesanan saya", true},
		{"/staff/orders?lang=en", "Akun", "Pesanan toko", true},
		{"/staf/stok?lang=en", "Akun", `aria-label="Simpan stok Bulat"`, true},
	} {
		t.Run(tc.path, func(t *testing.T) {
			w := get(tc.path, tc.signedIn)
			body := w.Body.String()
			_, nav, ok := strings.Cut(body, `<nav id="brand-navigation"`)
			nav, _, closed := strings.Cut(nav, "</nav>")
			if w.Code != http.StatusOK || w.Header().Get("Content-Language") != "id" || !strings.Contains(body, `<html lang="id">`) || !ok || !closed || !strings.Contains(body, tc.content) {
				t.Fatalf("missing header or page content at HTTP %d", w.Code)
			}
			if !strings.Contains(body, `id="narita-navigation" hx-boost="true"`) || !strings.Contains(body, `id="narita-page"`) {
				t.Fatal("missing shared HTMX navigation")
			}
			private := strings.HasPrefix(tc.path, "/masuk") || strings.HasPrefix(tc.path, "/staff/")
			if private && (!strings.Contains(body, `hx-history="false"`) || !strings.Contains(w.Header().Get("Cache-Control"), "no-store")) {
				t.Fatal("private page can be cached in history")
			}
			for _, link := range []string{
				`aria-label="Navigasi utama"`, `href="/#produk">Produk</a>`,
				`href="/blog">Blog</a>`,
				`href="/masuk">` + tc.account + "</a>",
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
		{guest, "GET", "/checkout/quotes/retired?lang=en", "Pemesanan online sudah ditutup.", "", 410},
		{customer, "GET", "/orders/999?lang=en", "Halaman tidak ditemukan.", "", 404},
		{customer, "GET", "/staf/buku?lang=en", "Akses staf diperlukan.", "", 403},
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
