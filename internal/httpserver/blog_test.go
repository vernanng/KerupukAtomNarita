package httpserver

import (
	"html"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"regexp"
	"strconv"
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
		{"mi-tarempa-anambas", "Mi Tarempa, dari kering sampai berkuah", "blog-tarempa.webp", "Perahu berjajar di pelabuhan dengan bukit hijau di belakangnya.", "Pelabuhan Tarempa, Juni 2012.", "Mie Tarempa"},
		{"luti-gendang", "Apa isi luti gendang?", "blog-dermaga.webp", "Perahu di dekat dermaga panjang yang menjorok ke laut.", "Kartu pos dermaga Tanjungpinang sekitar 1915, salah satu persinggahan di Kepulauan Riau.", "Luti Gendang"},
		{"gonggong-tanjungpinang", "Gonggong di piring dan di kain batik Tanjungpinang", "blog-teluk.webp", "Teluk dengan beberapa kapal, dilihat dari tepi pantai berpohon.", "Teluk Tanjungpinang sebelum 1880.", "Siput Gonggong"},
		{"lendot-sagu", "Apa yang membuat kuah lendot kental?", "blog-sagu.webp", "Lembar gambar botani dengan sketsa bagian tanaman sagu.", "Gambar botani Metroxylon sagu, tanaman penghasil pati untuk mengentalkan lendot.", "Lendot"},
		{"mi-lendir-kuah-kacang", "Kacang dan ubi di balik nama mi lendir", "blog-pecinan.webp", "Jalan lebar dengan deretan rumah dan pepohonan di kawasan Pecinan Tanjungpinang.", "Kawasan Pecinan di Tanjungpinang sebelum 1880.", "Mie Lendir"},
		{"asal-usul-kerupuk-atom", "Dari mana asal kerupuk atom?", "blog-karimun.webp", "Jalan kayu dari dermaga menuju pepohonan dan bangunan di Tanjungbalai Karimun.", "Dermaga Tanjungbalai Karimun pada 1918, bagian dari jalur laut di kepulauan tempat Moro berada.", "Anambas Unggulkan Kerupuk Atom di Bazar MTQ"},
		{"kenapa-kerupuk-ikan-renyah", "Kenapa kerupuk ikan bisa renyah?", "blog-uji-kerupuk.webp", "Tabel pengujian kerenyahan, daya kembang, dan daya serap minyak pada lima perbandingan ikan dan tapioka.", "Tabel 3 memperlihatkan bagaimana hasil uji berubah ketika takaran tenggiri ditambah.", "Jeffry Al Bukhori"},
		{"kulit-dan-tulang-tenggiri-malang-rapat", "Ke mana kulit dan tulang tenggiri di Malang Rapat?", "blog-tenggiri.webp", "Gambar tampak samping ikan tenggiri dengan tubuh memanjang dan garis melintang.", "Ikan tenggiri sebagai gambaran bahan baku sebelum kulit dan tulangnya dipisahkan.", "Faisal Susandi"},
		{"produksi-kerupuk-atom-natuna-2023", "Berapa banyak kerupuk atom yang dibuat di Natuna?", "blog-produksi.webp", "Cuplikan Tabel 21 mencatat kerupuk ikan sebanyak 42.692,8 kg dan kerupuk atom sebanyak 33.361 kg.", "Empat baris pertama Tabel 21 memperlihatkan dua kategori kerupuk dalam catatan produksi 2023.", "Tabel 21"},
		{"usaha-rumahan-kerupuk-atom-anambas", "Menyusuri usaha kerupuk atom di Piabung dan Piasan", "blog-anambas.webp", "Deretan sketsa profil pulau yang dilihat dari laut.", "Profil Natuna, Anambas, dan pulau sekitarnya sebagaimana terlihat dari laut dalam lembar pemandu pelayaran terbitan 1781.", "Direktori Data Industri Kecil dan Menengah Kabupaten Kepulauan Anambas"},
		{"di-balik-sebungkus-kerupuk-atom-emy", "Di balik sebungkus Kerupuk Atom Emy", "blog-modal-emy.webp", "Tabel modal tetap usaha Emy mencantumkan mesin giling, freezer, alat penggorengan, mesin pengemasan, dan timbangan.", "Alat yang digunakan usaha Emy tercatat dalam Tabel 1 penelitian di Malang Rapat.", "Suci Nurul Ulfia"},
	}

	index := get("/blog" + legacyLanguage)
	if index.Code != http.StatusOK {
		t.Fatalf("GET /blog returned %d", index.Code)
	}
	const articleCountMarker = `<article class="blog-entry">`
	var lists []string
	for n, want := range []int{5, 5, 1} {
		path := "/blog?page=" + strconv.Itoa(n+1)
		res := get(path)
		body := res.Body.String()
		if res.Code != 200 || strings.Count(body, articleCountMarker) != want {
			t.Fatalf("wrong article count on %s", path)
		}
		if strings.Contains(body, `rel="next"`) != (n < 2) || n < 2 && !strings.Contains(body, `href="/blog?page=`+strconv.Itoa(n+2)+`">Berikutnya</a>`) {
			t.Fatal("wrong next link on " + path)
		}
		previous := []string{"", "/blog", "/blog?page=2"}[n]
		if strings.Contains(body, `rel="prev"`) != (n > 0) || n > 0 && !strings.Contains(body, `rel="prev" href="`+previous+`">Sebelumnya</a>`) {
			t.Fatal("wrong previous link on " + path)
		}
		lists = append(lists, body)
	}
	for _, page := range []string{"0", "4", "bad", "9999999999999999999999"} {
		if get("/blog?page="+page).Code != 404 {
			t.Fatal("accepted invalid page " + page)
		}
	}
	checkBlogLocalURLs(t, index.Body.String())
	for _, promotion := range []string{`class="stories"`, `class="story-icon"`, "Resep turun-temurun", "Melayani grosir dan eceran", "Teman makan nasi"} {
		if strings.Contains(index.Body.String(), promotion) {
			t.Errorf("Blog index still includes %q", promotion)
		}
	}

	for i, article := range articles {
		t.Run(article.slug, func(t *testing.T) {
			path := "/blog/" + article.slug
			link := `href="` + html.EscapeString(path) + `">` + article.title + `</a>`
			if !strings.Contains(lists[i/blogPageSize], link) {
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
					`<html lang="id">`, `<h1 itemprop="headline">` + article.title + "</h1>", "<title>" + article.title + " · Kerupuk Atom Narita</title>",
					`href="/blog">Kembali ke Blog Narita`,
					`href="/#produk">Produk`, `href="/masuk?next=` + url.QueryEscape(path) + `">Masuk`,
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
