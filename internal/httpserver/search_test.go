package httpserver

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestPublicSearch(t *testing.T) {
	const origin = "https://shop.example.com"
	t.Setenv("NARITA_PUBLIC_URL", origin)
	for _, enabled := range []string{"false", "true"} {
		t.Run(enabled, func(t *testing.T) {
			t.Setenv("NARITA_SEARCH_INDEXING", enabled)
			_, browser := authFixture(t, nil)
			handler := browser().handler
			get := func(path string) *httptest.ResponseRecorder {
				w := httptest.NewRecorder()
				handler.ServeHTTP(w, httptest.NewRequest("GET", "https://untrusted.example"+path, nil))
				return w
			}
			robots, sitemap := get("/robots.txt"), get("/sitemap.txt")
			if enabled == "false" {
				if robots.Body.String() != "User-agent: *\nDisallow: /\n" || sitemap.Code != 404 || get("/").Header().Get("X-Robots-Tag") != "noindex" {
					t.Fatal("private preview is discoverable")
				}
				return
			}
			if !strings.Contains(robots.Body.String(), "Sitemap: "+origin+"/sitemap.txt") || sitemap.Code != 200 {
				t.Fatal("missing sitemap")
			}
			urls := strings.Fields(sitemap.Body.String())
			if len(urls) != 2+len(products)+len(shopInformationPages) {
				t.Fatalf("got %d sitemap entries", len(urls))
			}
			seen := map[string]bool{}
			for _, u := range urls {
				path, ok := strings.CutPrefix(u, origin)
				if !ok || seen[path] {
					t.Fatalf("incorrect or duplicate sitemap URL %q", u)
				}
				seen[path] = true
				w := get(path)
				if w.Code != 200 || w.Header().Get("Link") != "<"+u+">; rel=\"canonical\"" || w.Header().Get("X-Robots-Tag") != "" || !strings.Contains(w.Body.String(), `<meta name="description"`) {
					t.Errorf("public page %s has status %d or missing metadata", path, w.Code)
				}
			}
			for _, path := range []string{"/masuk", "/pesan/keranjang", "/pesan/checkout", "/pesan/cepat/start", "/pesan/cepat/fixture", "/statistik/toko", "/buku", "/orders/1", "/missing", "/blog", "/blog/ambil-kerupuk-atom-di-moro"} {
				w := get(path)
				if seen[path] || w.Header().Get("Link") != "" || w.Header().Get("X-Robots-Tag") != "noindex" {
					t.Errorf("unexpected discovery of %s", path)
				}
			}
			if get("/?lang=id").Header().Get("Link") != "<"+origin+"/>; rel=\"canonical\"" {
				t.Error("query leaked into canonical URL")
			}
		})
	}
}

func TestSearchRejectsPreview(t *testing.T) {
	t.Setenv("NARITA_SEARCH_INDEXING", "true")
	for _, origin := range []string{"http://localhost", "https://127.0.0.1:3000", "https://app.localhost", "https://shop.example.com/path"} {
		t.Setenv("NARITA_PUBLIC_URL", origin)
		if _, err := registerSearch(http.NewServeMux(), false); err == nil {
			t.Errorf("accepted %q", origin)
		}
	}
	t.Setenv("NARITA_PUBLIC_URL", "https://shop.example.com")
	if _, err := registerSearch(http.NewServeMux(), true); err == nil {
		t.Error("accepted sandbox")
	}
}
