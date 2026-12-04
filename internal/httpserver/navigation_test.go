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

	const english = "?lang=en"
	login := "/masuk?next=" + url.QueryEscape("/"+english)
	for _, tc := range []struct {
		path, query, login, products, account, content string
		signedIn                                       bool
	}{
		{"/", "", "/masuk", "Produk", "Masuk", "Oleh-oleh", false},
		{"/?bulat=-1&lonjong=1", "", "/masuk", "Produk", "Masuk", "Varian kerupuk", false},
		{"/?lang=en", english, login, "Products", "Sign in", "Cracker varieties", false},
		{"/?lang=en", english, login, "Products", "Account", "Cracker varieties", true},
		{"/blog", "", "/masuk", "Produk", "Login", "Blog Narita", false},
		{"/blog" + english, english, login, "Produk", "Akun", "Blog Narita", true},
		{login, english, login, "Produk", "Login", "Masuk dengan email", false},
		{login, english, login, "Produk", "Akun", "Pesanan saya", true},
		{"/staff/orders", "", "/masuk", "Produk", "Akun", "Pesanan toko", true},
	} {
		t.Run(tc.path, func(t *testing.T) {
			w := get(tc.path, tc.signedIn)
			body := w.Body.String()
			_, nav, ok := strings.Cut(body, `<nav id="brand-navigation"`)
			nav, _, closed := strings.Cut(nav, "</nav>")
			if w.Code != http.StatusOK || !ok || !closed || !strings.Contains(body, tc.content) {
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
				`href="/` + tc.query + `#produk">` + tc.products + "</a>",
				`href="/blog` + tc.query + `">Blog</a>`,
				`href="` + tc.login + `">` + tc.account + "</a>",
			} {
				if !strings.Contains(nav, link) {
					t.Errorf("navigation missing %s", link)
				}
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
