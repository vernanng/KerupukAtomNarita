package httpserver

import (
	"bytes"
	"fmt"
	"html/template"
	"net/http"
	"regexp"
	"strconv"

	"example.com/go-web-app/internal/sqlite"
	"example.com/go-web-app/web"
	"github.com/microcosm-cc/bluemonday"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/renderer/html"
)

type blogArticle struct {
	slug, title, summary, image string
	documentImage               bool
}

var blogArticles = []blogArticle{
	{
		slug:    "mi-tarempa-anambas",
		image:   "static/blog-tarempa.webp",
		title:   "Mi Tarempa, dari kering sampai berkuah",
		summary: "Di Anambas, satu nama mi mencakup tiga cara penyajian. Acar dan kerupuk punya tempat di sebelah piringnya.",
	},
	{
		slug:    "luti-gendang",
		image:   "static/blog-dermaga.webp",
		title:   "Apa isi luti gendang?",
		summary: "Belah roti goreng khas Kepulauan Riau ini untuk melihat tiga lapis tekstur, dari kulit hingga abon.",
	},
	{
		slug:    "gonggong-tanjungpinang",
		image:   "static/blog-teluk.webp",
		title:   "Gonggong di piring dan di kain batik Tanjungpinang",
		summary: "Cangkang siput laut ini mudah dikenali. Bentuknya juga muncul dalam kerajinan Tanjungpinang.",
	},
	{
		slug:          "lendot-sagu",
		image:         "static/blog-sagu.webp",
		documentImage: true,
		title:         "Apa yang membuat kuah lendot kental?",
		summary:       "Sagu, kangkung, dan hasil laut bertemu dalam semangkuk lendot khas Kepulauan Riau.",
	},
	{
		slug:    "mi-lendir-kuah-kacang",
		image:   "static/blog-pecinan.webp",
		title:   "Kacang dan ubi di balik nama mi lendir",
		summary: "Pada sajian mi kuning dari Kepulauan Riau ini, nama hidangannya justru bercerita tentang kuah.",
	},
	{
		slug:    "asal-usul-kerupuk-atom",
		image:   "static/blog-karimun.webp",
		title:   "Dari mana asal kerupuk atom?",
		summary: "Jejak camilan ikan Kepulauan Riau dari dapur keluarga, pusat oleh-oleh dan bazar hingga cerita Narita di Moro.",
	},
	{
		slug:          "kenapa-kerupuk-ikan-renyah",
		image:         "static/blog-uji-kerupuk.webp",
		documentImage: true,
		title:         "Kenapa kerupuk ikan bisa renyah?",
		summary:       "Dua percobaan menguji apa yang terjadi ketika takaran tenggiri atau jenis tapioka diubah.",
	},
	{
		slug:          "kulit-dan-tulang-tenggiri-malang-rapat",
		image:         "static/blog-tenggiri.webp",
		documentImage: true,
		title:         "Ke mana kulit dan tulang tenggiri di Malang Rapat?",
		summary:       "Di satu kelompok pengolah di Bintan, sisa ikan sudah menjadi camilan dan membuka kemungkinan pemanfaatan lain.",
	},
	{
		slug:          "produksi-kerupuk-atom-natuna-2023",
		image:         "static/blog-produksi.webp",
		documentImage: true,
		title:         "Berapa banyak kerupuk atom yang dibuat di Natuna?",
		summary:       "Membaca angka 33.361 kilogram dalam catatan produksi Natuna tahun 2023.",
	},
	{
		slug:          "usaha-rumahan-kerupuk-atom-anambas",
		image:         "static/blog-anambas.webp",
		documentImage: true,
		title:         "Menyusuri usaha kerupuk atom di Piabung dan Piasan",
		summary:       "Catatan kunjungan dan direktori usaha memperlihatkan siapa yang membuat kerupuk dan dukungan yang ditawarkan kepada mereka.",
	},
	{
		slug:          "di-balik-sebungkus-kerupuk-atom-emy",
		image:         "static/blog-modal-emy.webp",
		documentImage: true,
		title:         "Di balik sebungkus Kerupuk Atom Emy",
		summary:       "Pembukuan satu usaha di Bintan pada 2018 memperlihatkan peran pemasok ikan, enam pekerja, dan biaya kemasan.",
	},
}

const blogPageSize = 5

func blogPage(r *http.Request) (int, bool) {
	value := r.URL.Query().Get("page")
	if value == "" {
		return 1, true
	}
	n, err := strconv.Atoi(value)
	return n, err == nil && n >= 1 && n <= (len(blogArticles)+blogPageSize-1)/blogPageSize
}

func registerBlog(mux *http.ServeMux, store *sqlite.Store, views *template.Template) error {
	type entry struct {
		URL, Title, Summary, Image string
		DocumentImage              bool
	}
	type page struct {
		SignedIn               bool
		Title, Description     string
		PreviousPage, NextPage int
		Body                   template.HTML
		Entries                []entry
	}
	render := func(w http.ResponseWriter, r *http.Request, name, title, description string, entries []entry, body template.HTML, previousPage, nextPage int) {
		_, _, signedIn := currentAccount(store, r)
		w.Header().Set("Cache-Control", "private, no-store")
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		views.ExecuteTemplate(w, name, page{
			SignedIn: signedIn,
			Title:    title, Description: description,
			Entries: entries, Body: body, PreviousPage: previousPage, NextPage: nextPage,
		})
	}
	mux.HandleFunc("GET /blog", func(w http.ResponseWriter, r *http.Request) {
		number, valid := blogPage(r)
		if !valid {
			http.NotFound(w, r)
			return
		}
		start := (number - 1) * blogPageSize
		end := min(start+blogPageSize, len(blogArticles))
		nextPage := 0
		if end < len(blogArticles) {
			nextPage = number + 1
		}
		entries := make([]entry, 0, end-start)
		for _, article := range blogArticles[start:end] {
			entries = append(entries, entry{
				URL:           "/blog/" + article.slug,
				Title:         article.title,
				Summary:       article.summary,
				Image:         article.image,
				DocumentImage: article.documentImage,
			})
		}
		render(w, r, "blog", "Blog", "Cerita tentang kerupuk atom dan kuliner Kepulauan Riau dari Narita di Moro.", entries, "", number-1, nextPage)
	})
	renderMarkdown := blogMarkdownRenderer()
	for _, article := range blogArticles {
		source, err := web.Files.ReadFile("posts/" + article.slug + ".md")
		if err != nil {
			return err
		}
		body, err := renderMarkdown(source)
		if err != nil {
			return fmt.Errorf("blog %s: %w", article.slug, err)
		}
		mux.HandleFunc("GET /blog/"+article.slug, func(w http.ResponseWriter, r *http.Request) {
			render(w, r, "blog-article", article.title, article.summary, nil, body, 0, 0)
		})
	}
	return nil
}

// Markdown can include semantic figures and citations. Only this editorial
// markup and site-local URLs may cross the template.HTML boundary.
func blogMarkdownRenderer() func([]byte) (template.HTML, error) {
	markdown := goldmark.New(goldmark.WithRendererOptions(html.WithUnsafe()))
	policy := bluemonday.NewPolicy()
	policy.AllowElements("p", "h2", "h3", "em", "strong", "i", "cite", "figure", "figcaption", "ul", "ol", "li")
	policy.AllowAttrs("class").Matching(regexp.MustCompile("^blog-source$")).OnElements("p")
	local := regexp.MustCompile("^/[A-Za-z0-9_-][A-Za-z0-9_./#-]*$")
	policy.AllowAttrs("href").Matching(local).OnElements("a")
	policy.AllowAttrs("src").Matching(regexp.MustCompile("^/static/[A-Za-z0-9_-]+[.]webp$")).OnElements("img")
	policy.AllowAttrs("width", "height").Matching(regexp.MustCompile("^[0-9]+$")).OnElements("img")
	policy.AllowAttrs("alt").OnElements("img")
	policy.AllowAttrs("aria-label").OnElements("a")
	policy.AllowAttrs("hx-boost").Matching(regexp.MustCompile("^false$")).OnElements("a")
	return func(source []byte) (template.HTML, error) {
		var buf bytes.Buffer
		if err := markdown.Convert(source, &buf); err != nil {
			return "", err
		}
		return template.HTML(policy.SanitizeBytes(buf.Bytes())), nil
	}
}
