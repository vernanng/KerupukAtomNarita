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
		{"mi-tarempa-anambas", "Mi Tarempa, dari kering sampai berkuah", "blog-mie-tarempa.webp", "Mi Tarempa disajikan di piring merah dengan sendok dan garpu.", "Sepiring mi Tarempa dalam panduan kuliner Kepulauan Riau.", "Mie Tarempa"},
		{"luti-gendang", "Apa isi luti gendang?", "blog-luti-gendang.webp", "Tumpukan roti goreng dengan potongan yang memperlihatkan isiannya.", "Potongan luti gendang memperlihatkan isian di balik kulit roti.", "Luti Gendang"},
		{"gonggong-tanjungpinang", "Gonggong di piring dan di kain batik Tanjungpinang", "blog-gong-gong.webp", "Cangkang siput gonggong di atas piring hijau.", "Gonggong disajikan bersama sambal.", "Siput Gonggong"},
		{"lendot-sagu", "Apa yang membuat kuah lendot kental?", "blog-lendot.webp", "Mangkuk berisi lendot dengan sayuran hijau dan cabai merah.", "Sayuran hijau dalam kuah lendot.", "Lendot"},
		{"mi-lendir-kuah-kacang", "Kacang dan ubi di balik nama mi lendir", "blog-mie-lendir.webp", "Mi dan taoge dalam kuah cokelat di piring hijau.", "Mi lendir dengan taoge dan kuah kacang.", "Mie Lendir"},
		{"asal-usul-kerupuk-atom", "Dari mana asal kerupuk atom?", "blog-kerupuk-natuna.webp", "Seorang perempuan menunjukkan dua bungkus kerupuk atom di depan rak berisi kerupuk.", "Kerupuk atom dalam panduan kuliner Dinas Pariwisata", "Anambas Unggulkan Kerupuk Atom di Bazar MTQ"},
		{"kenapa-kerupuk-ikan-renyah", "Kenapa kerupuk ikan bisa renyah?", "blog-tekstur-kerupuk-ikan.webp", "Permukaan berpori pada kerupuk ikan yang ditumpuk di piring putih.", "Pori-pori tampak pada permukaan kerupuk ikan.", "Jeffry Al Bukhori"},
		{"kulit-dan-tulang-tenggiri-malang-rapat", "Ke mana kulit dan tulang tenggiri di Malang Rapat?", "blog-kerupuk-kulit-semarang.webp", "Kerupuk kulit ikan dalam kemasan bening dan mangkuk kecil di depan kemasan.", "Sebagai pembanding, inilah kerupuk kulit ikan Cap Mantap dari Mlatibaru, Semarang.", "Faisal Susandi"},
		{"produksi-kerupuk-atom-natuna-2023", "Berapa banyak kerupuk atom yang dibuat di Natuna?", "blog-profil-perikanan-natuna.webp", "Sampul Buku Saku", "Sampul buku saku terbitan Dinas Perikanan", "Tabel 21"},
		{"usaha-rumahan-kerupuk-atom-anambas", "Menyusuri usaha kerupuk atom di Piabung dan Piasan", "blog-dekranasda-anambas.webp", "Rombongan Dekranasda berfoto bersama di depan gedung dalam dokumentasi kunjungan usaha.", "Dokumentasi kunjungan Dekranasda", "Direktori Data Industri Kecil dan Menengah Kabupaten Kepulauan Anambas"},
		{"di-balik-sebungkus-kerupuk-atom-emy", "Di balik sebungkus Kerupuk Atom Emy", "blog-kerupuk-atom-bu-emy.webp", "Bu Emy di samping rak berisi bungkus kerupuk atom berlabel Emy.", "Bu Emy bersama kerupuk kemasannya dalam liputan tahun 2019, setahun setelah pengumpulan data biaya.", "Suci Nurul Ulfia"},
	}

	index := get("/blog" + legacyLanguage)
	if index.Code != http.StatusOK {
		t.Fatalf("GET /blog returned %d", index.Code)
	}
	const articleCountMarker = `<article class="blog-entry">`
	if count := strings.Count(index.Body.String(), articleCountMarker); count != len(articles) {
		t.Errorf("Blog index has %d articles, want %d", count, len(articles))
	}
	checkBlogLocalURLs(t, index.Body.String())
	for _, promotion := range []string{`class="stories"`, `class="story-icon"`, "Resep turun-temurun", "Melayani grosir dan eceran", "Teman makan nasi"} {
		if strings.Contains(index.Body.String(), promotion) {
			t.Errorf("Blog index still includes %q", promotion)
		}
	}

	for _, article := range articles {
		t.Run(article.slug, func(t *testing.T) {
			path := "/blog/" + article.slug
			link := `href="` + html.EscapeString(path) + `">` + article.title + `</a>`
			if !strings.Contains(index.Body.String(), link) {
				t.Errorf("Blog index is missing %s", link)
			}

			imagePath := "/static/" + article.image
			for _, query := range []string{"", legacyLanguage} {
				response := get(path + query)
				if response.Code != http.StatusOK {
					t.Fatalf("GET %s returned %d", path+query, response.Code)
				}
				if response.Header().Get("Cache-Control") != "private, no-store" {
					t.Error("Blog articles should not cache account state")
				}
				body := response.Body.String()
				checkBlogLocalURLs(t, body)
				for _, want := range []string{
					`<html lang="id">`, "<h1>" + article.title + "</h1>", "<title>" + article.title + " · Kerupuk Atom Narita</title>",
					`href="/blog">Kembali ke Blog Narita`,
					`href="/#produk">Produk`, `href="/masuk">Masuk`,
					`src="` + imagePath + `"`, `alt="` + article.alt,
					"<figcaption>" + article.caption, `class="blog-source"`, article.citation,
				} {
					if !strings.Contains(body, want) {
						t.Errorf("GET %s is missing %q", path+query, want)
					}
				}
			}

			photo := get(imagePath)
			if photo.Code != http.StatusOK || photo.Header().Get("Content-Type") != "image/webp" {
				t.Fatalf("GET %s returned %d (%s)", imagePath, photo.Code, photo.Header().Get("Content-Type"))
			}
		})
	}

	if response := get("/blog/cerita-yang-tidak-ada" + legacyLanguage); response.Code != http.StatusNotFound {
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
