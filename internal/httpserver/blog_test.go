package httpserver

import (
	"html"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"example.com/go-web-app/internal/sqlite"
	"example.com/go-web-app/web"
)

func TestBlogArticles(t *testing.T) {
	store, err := sqlite.Open(filepath.Join(t.TempDir(), "blog.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	handler, err := New(store)
	if err != nil {
		t.Fatal(err)
	}
	get := func(path string) *httptest.ResponseRecorder {
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, path, nil))
		return response
	}

	const legacyLanguage = "?lang=en"
	articles := []struct {
		slug, title, image, alt, caption, citation string
	}{
		{"ambil-kerupuk-atom-di-moro", "Ambil kerupuk atom langsung di Moro", "varian-bulat.webp", "Kemasan Kerupuk Atom Narita varian Bulat.", "Kerupuk atom ikan tenggiri Narita, dibuat di Moro.", "Jalan Jend. Sudirman"},
		{"pilih-kerupuk-atom-moro", "Empat pilihan kerupuk atom dari Moro", "varian-warna-warni-bulat.webp", "Kerupuk Atom Narita varian Warna Warni Bulat.", "Varian Warna Warni Bulat buatan Narita di Moro.", "katalog produk Kerupuk Atom Narita di Moro"},
		{"oleh-oleh-dari-moro-timur", "Membawa pulang oleh-oleh dari Moro Timur", "varian-panjang.webp", "Kerupuk Atom Narita varian Panjang.", "Kerupuk atom Panjang dari Narita di Moro Timur.", "Disdukcapil Kabupaten Karimun"},
	}

	entries, err := web.Files.ReadDir("posts")
	if err != nil || len(entries) != len(articles) {
		t.Fatalf("expected only Moro articles in embedded posts, got %d, err %v", len(entries), err)
	}
	for _, path := range []string{"/", "/?bulat=1"} {
		home := get(path)
		if home.Code != 200 || !strings.Contains(home.Body.String(), `href="/blog"`) ||
			strings.Contains(home.Body.String(), `id="blog"`) || strings.Contains(home.Body.String(), "BlogPosting") {
			t.Errorf("%s should link to the blog without embedding posts", path)
		}
	}
	index := get("/blog")
	_, journal, ok := strings.Cut(index.Body.String(), `<section id="blog"`)
	body, _, closed := strings.Cut(journal, "</section>")
	if !ok || !closed {
		t.Fatal("missing blog section")
	}
	for _, path := range []string{"/blog?page=1", "/blog" + legacyLanguage} {
		if res := get(path); res.Code != 200 || !strings.Contains(res.Body.String(), `id="blog"`) {
			t.Errorf("legacy link %s: %d %s", path, res.Code, res.Header().Get("Location"))
		}
	}
	if index.Code != http.StatusOK ||
		strings.Count(body, `<article class="blog-entry">`) != len(articles) ||
		strings.Contains(body, `class="blog-pagination"`) ||
		!strings.Contains(body, "<h1>Rasa Moro.</h1>") {
		t.Fatal("expected a single archive page with only the new Moro articles")
	}
	for _, page := range []string{"0", "2", "bad", "9999999999999999999999"} {
		res := get("/blog?page=" + page)
		if res.Code != http.StatusNotFound || !strings.Contains(res.Body.String(), "Halaman tidak ditemukan.") || strings.Contains(res.Body.String(), "404 page not found") {
			t.Fatalf("invalid page %s returned %d %q", page, res.Code, res.Body.String())
		}
	}
	fullBody := index.Body.String()
	if !strings.Contains(fullBody, `href="/masuk">Masuk</a>`) {
		t.Error("Blog index should link directly to /masuk")
	}
	for _, policyPath := range []string{"/policies/contact-information", "/policies/shipping-policy", "/policies/refund-policy", "/policies/privacy-policy"} {
		if !strings.Contains(fullBody, `href="`+policyPath+`"`) {
			t.Errorf("Blog index footer is missing %s", policyPath)
		}
	}
	if strings.Index(fullBody, "</main>") >= strings.Index(fullBody, `<footer class="journal-footer">`) {
		t.Error("Blog footer does not appear after </main>")
	}
	content, footer, _ := strings.Cut(fullBody, `<footer class="journal-footer">`)
	checkBlogLocalURLs(t, content)
	footer = strings.Replace(footer, `href="https://www.facebook.com/kerupukatomnarita"`, "", 1)
	footer = strings.Replace(footer, `href="https://www.instagram.com/kerupukatomnarita/"`, "", 1)
	checkBlogLocalURLs(t, footer)
	for _, promotion := range []string{`class="stories"`, `class="story-icon"`, "Resep turun-temurun", "Melayani grosir dan eceran", "Teman makan nasi"} {
		if strings.Contains(body, promotion) {
			t.Errorf("Blog index still includes %q", promotion)
		}
	}

	for _, article := range articles {
		t.Run(article.slug, func(t *testing.T) {
			path := "/blog/" + article.slug
			link := `href="#blog-` + article.slug + `">` + article.title + `</a>`
			if !strings.Contains(body, link) {
				t.Errorf("Blog index is missing %s", link)
			}

			imagePath := "/static/" + article.image
			for _, query := range []string{"", legacyLanguage} {
				response := get(path + query)
				if response.Code != 301 || response.Header().Get("Location") != "/blog#blog-"+article.slug {
					t.Errorf("legacy story link %s: %d %s", path, response.Code, response.Header().Get("Location"))
				}
			}
			_, story, ok := strings.Cut(body, `id="blog-`+article.slug+`"`)
			story, _, closed := strings.Cut(story, "</article>")
			if !ok || !closed {
				t.Fatal("missing inline story")
			}
			for _, want := range []string{
				`<h1 itemprop="headline">` + article.title + "</h1>", `href="#blog">Kembali ke Blog Narita`,
				`loading="lazy" src="` + imagePath + `"`, `alt="` + article.alt,
				"<figcaption>" + article.caption, `class="blog-source"`, article.citation,
			} {
				if !strings.Contains(story, want) {
					t.Errorf("missing %q", want)
				}
			}
			photo := get(imagePath)
			if photo.Code != http.StatusOK || photo.Header().Get("Content-Type") != "image/webp" {
				t.Fatalf("GET %s returned %d (%s)", imagePath, photo.Code, photo.Header().Get("Content-Type"))
			}
		})
	}

	retired := []string{
		"asal-usul-kerupuk-atom", "di-balik-sebungkus-kerupuk-atom-emy",
		"gonggong-tanjungpinang", "kenapa-kerupuk-ikan-renyah",
		"kulit-dan-tulang-tenggiri-malang-rapat", "lendot-sagu", "luti-gendang",
		"mi-lendir-kuah-kacang", "mi-tarempa-anambas",
		"produksi-kerupuk-atom-natuna-2023", "usaha-rumahan-kerupuk-atom-anambas",
	}
	for _, slug := range retired {
		path := "/blog/" + slug
		if response := get(path + legacyLanguage); response.Code != http.StatusNotFound || strings.Contains(body, path) {
			t.Errorf("Retired article %s returned %d or appeared in the archive", slug, response.Code)
		}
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

func TestBlogMarkdownPolicy(t *testing.T) {
	body, err := blogMarkdownRenderer()([]byte("## Section\n\n**Bold** [local](/blog) [external](https://outside.example) ![external](//outside.example/image)\n\n<script>alert(1)</script>\n\n<p onclick=\"alert(2)\">Text</p>"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"<h2>Section</h2>", "<strong>Bold</strong>", `href="/blog"`, "<p>Text</p>"} {
		if !strings.Contains(string(body), want) {
			t.Errorf("missing %s", want)
		}
	}
	for _, bad := range []string{"outside.example", "onclick", "<script", "alert("} {
		if strings.Contains(string(body), bad) {
			t.Errorf("unexpected %s", bad)
		}
	}
}
