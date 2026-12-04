package httpserver

import (
	"html"
	"image/jpeg"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"example.com/go-web-app/internal/sqlite"
)

func TestBlogArticles(t *testing.T) {
	store, err := sqlite.Open(filepath.Join(t.TempDir(), "blog.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	handler, err := New(store, "")
	if err != nil {
		t.Fatal(err)
	}
	get := func(path string) *httptest.ResponseRecorder {
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, path, nil))
		return response
	}

	const cart = "?bulat=2&lonjong=1"
	articles := []struct {
		slug, title, image, alt, citation string
	}{
		{"asal-usul-kerupuk-atom", "Dari mana asal kerupuk atom?", "pesan-pack.jpg", "Kemasan bening", "Anambas Unggulkan Kerupuk Atom di Bazar MTQ"},
		{"kenapa-kerupuk-ikan-renyah", "Kenapa kerupuk ikan bisa renyah?", "sample-bulat.jpg", "Tiga kerupuk atom bulat", "Jeffry Al Bukhori"},
		{"kulit-dan-tulang-tenggiri-malang-rapat", "Ke mana kulit dan tulang tenggiri di Malang Rapat?", "sample-lonjong.jpg", "Tiga kerupuk atom lonjong", "Faisal Susandi"},
		{"produksi-kerupuk-atom-natuna-2023", "Berapa banyak kerupuk atom yang dibuat di Natuna?", "sample-bulat.jpg", "Tiga butir kerupuk atom bulat", "Tabel 21"},
		{"usaha-rumahan-kerupuk-atom-anambas", "Menyusuri usaha kerupuk atom di Piabung dan Piasan", "sample-warna-warni-panjang.jpg", "Kerupuk atom panjang berwarna", "Direktori Data Industri Kecil dan Menengah Kabupaten Kepulauan Anambas"},
		{"di-balik-sebungkus-kerupuk-atom-emy", "Di balik sebungkus Kerupuk Atom Emy", "pesan-pack.jpg", "Kantong bening berlabel Narita", "Suci Nurul Ulfia"},
	}

	index := get("/blog" + cart)
	if index.Code != http.StatusOK {
		t.Fatalf("GET /blog returned %d", index.Code)
	}
	const articleCountMarker = `<article class="blog-entry">`
	if count := strings.Count(index.Body.String(), articleCountMarker); count != len(articles) {
		t.Errorf("Blog index has %d articles, want %d", count, len(articles))
	}
	checkBlogLocalURLs(t, index.Body.String())
	for _, story := range []string{"Resep turun-temurun", "Melayani grosir dan eceran", "Teman makan nasi"} {
		if !strings.Contains(index.Body.String(), story) {
			t.Errorf("Blog index is missing %q", story)
		}
	}

	for _, article := range articles {
		t.Run(article.slug, func(t *testing.T) {
			path := "/blog/" + article.slug
			link := `href="` + html.EscapeString(path+cart) + `">` + article.title + `</a>`
			if !strings.Contains(index.Body.String(), link) {
				t.Errorf("Blog index is missing %s", link)
			}

			imagePath := "/static/" + article.image
			for _, query := range []string{"", cart} {
				response := get(path + query)
				if response.Code != http.StatusOK {
					t.Fatalf("GET %s returned %d", path+query, response.Code)
				}
				if response.Header().Get("Cache-Control") != "private, no-store" {
					t.Error("Blog articles should not cache cart or account state")
				}
				body := response.Body.String()
				checkBlogLocalURLs(t, body)
				for _, want := range []string{
					`<html lang="id">`, "<h1>" + article.title + "</h1>", "<title>" + article.title + " · Kerupuk Atom Narita</title>",
					`href="` + html.EscapeString("/blog"+query) + `">Kembali ke Blog Narita`,
					`href="` + html.EscapeString("/pesan"+query) + `">Order`,
					`src="` + imagePath + `"`, `alt="` + article.alt,
					"<figcaption>Ilustrasi", `class="blog-source"`, article.citation,
				} {
					if !strings.Contains(body, want) {
						t.Errorf("GET %s is missing %q", path+query, want)
					}
				}
				if query != "" {
					login := "/masuk?next=" + url.QueryEscape(path+cart)
					if !strings.Contains(body, `href="`+login+`">Login`) {
						t.Error("Login link should preserve the article and cart")
					}
				}
			}

			photo := get(imagePath)
			if photo.Code != http.StatusOK || photo.Header().Get("Content-Type") != "image/jpeg" {
				t.Fatalf("GET %s returned %d (%s)", imagePath, photo.Code, photo.Header().Get("Content-Type"))
			}
			if _, err := jpeg.Decode(photo.Body); err != nil {
				t.Errorf("GET %s returned an unreadable photo: %v", imagePath, err)
			}
		})
	}

	if response := get("/blog/cerita-yang-tidak-ada" + cart); response.Code != http.StatusNotFound {
		t.Errorf("Unknown blog article returned %d, want 404", response.Code)
	}
}

var blogURLAttribute = regexp.MustCompile(`(?i)\s(href|src|srcset)\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s>]+))`)

func checkBlogLocalURLs(t *testing.T, body string) {
	t.Helper()
	for _, attribute := range blogURLAttribute.FindAllStringSubmatch(body, -1) {
		value := html.UnescapeString(attribute[2] + attribute[3] + attribute[4])
		targets := []string{value}
		if strings.EqualFold(attribute[1], "srcset") {
			targets = strings.Split(value, ",")
		}
		for _, target := range targets {
			fields := strings.Fields(target)
			if len(fields) == 0 {
				t.Errorf("Empty Blog URL in %q", attribute[0])
				continue
			}
			target = fields[0]
			path := strings.HasPrefix(target, "/") && !strings.HasPrefix(target, "//")
			fragment := strings.EqualFold(attribute[1], "href") && strings.HasPrefix(target, "#")
			if (!path && !fragment) || strings.Contains(target, `\`) {
				t.Errorf("Blog URL must stay within the site: %q", attribute[0])
			}
		}
	}
}
