package httpserver

import (
	"html"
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
	handler, err := New(store, "")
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

	const query = "?bulat=2&lonjong=1"
	checkout := "/checkout" + query
	login := "/masuk?next=" + url.QueryEscape(checkout)
	for _, tc := range []struct {
		path, query, login, content string
		signedIn                    bool
	}{
		{"/", "", "/masuk", "Oleh-oleh", false},
		{"/?bulat=-1&lonjong=1", "?lonjong=1", "/masuk?next=" + url.QueryEscape("/?lonjong=1"), "kilogram bulat", false},
		{"/pesan" + query, query, "/masuk?next=" + url.QueryEscape("/pesan"+query), "3 kg", false},
		{"/blog" + query, query, "/masuk?next=" + url.QueryEscape("/blog"+query), "Blog Narita", false},
		{"/blog", "", "/masuk", "Blog Narita", true},
		{checkout, query, login, "Rp 240.000", false},
		{checkout, query, login, "Rp 240.000", true},
		{login, query, login, "Masuk dengan WhatsApp", false},
		{login, query, login, "Pesanan saya", true},
		{"/staff/orders", "", "/masuk", "Pesanan toko", true},
	} {
		t.Run(tc.path, func(t *testing.T) {
			accountLabel := "Login"
			if tc.signedIn {
				accountLabel = "Akun"
			}
			w := get(tc.path, tc.signedIn)
			body := w.Body.String()
			_, nav, ok := strings.Cut(body, `<nav id="brand-navigation"`)
			nav, _, closed := strings.Cut(nav, "</nav>")
			if !ok || !closed || !strings.Contains(body, tc.content) {
				t.Fatalf("missing header or page content at HTTP %d", w.Code)
			}
			for _, link := range []string{
				`href="/pesan` + html.EscapeString(tc.query) + `">Order</a>`,
				`href="/blog` + html.EscapeString(tc.query) + `">Blog</a>`,
				`href="` + tc.login + `">` + accountLabel + "</a>",
			} {
				if !strings.Contains(nav, link) {
					t.Errorf("navigation missing %s", link)
				}
			}
		})
	}

	for _, path := range []string{"/", "/pesan"} {
		body := get(path, false).Body.String()
		for _, story := range []string{"Resep turun-temurun", "Melayani grosir dan eceran", "Teman makan nasi"} {
			if strings.Count(body, story) != 1 {
				t.Errorf("%s should show %q once", path, story)
			}
		}
	}
	blog := get("/blog", false)
	if blog.Code != http.StatusOK || !strings.Contains(blog.Header().Get("Cache-Control"), "no-store") {
		t.Errorf("expected a non-cacheable blog page, got HTTP %d with %q", blog.Code, blog.Header().Get("Cache-Control"))
	}
	if w := get("/orders", false); w.Code != http.StatusSeeOther || w.Header().Get("Location") != "/masuk?next=%2Forders" {
		t.Errorf("guest orders request returned HTTP %d, location %q", w.Code, w.Header().Get("Location"))
	}
}
