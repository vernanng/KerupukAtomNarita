package httpserver

import (
	"bytes"
	"fmt"
	"html/template"
	"log"
	"net/http"
	"regexp"

	"example.com/go-web-app/internal/sqlite"
	"example.com/go-web-app/web"
	"github.com/microcosm-cc/bluemonday"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/renderer/html"
)

type blogArticle struct {
	slug, title, summary, image string
}

var blogArticles = []blogArticle{
	{
		slug:    "ambil-kerupuk-atom-di-moro",
		title:   "Ambil kerupuk atom langsung di Moro",
		summary: "Pesan sebelum berangkat, cek status, lalu ambil di toko Narita di Jalan Jend. Sudirman, Moro Timur.",
		image:   "static/varian-bulat.webp",
	},
	{
		slug:    "pilih-kerupuk-atom-moro",
		title:   "Empat pilihan kerupuk atom dari Moro",
		summary: "Bandingkan Bulat, Panjang, dan dua varian Warna Warni buatan Narita di Moro.",
		image:   "static/varian-warna-warni-bulat.webp",
	},
	{
		slug:    "oleh-oleh-dari-moro-timur",
		title:   "Membawa pulang oleh-oleh dari Moro Timur",
		summary: "Kenali alamat toko dan rencanakan pembelian kerupuk atom sebelum meninggalkan Moro.",
		image:   "static/varian-panjang.webp",
	},
}

type journalEntry struct {
	Slug, Title, Summary, Image string
	Body                        template.HTML
}

func loadJournal() ([]journalEntry, error) {
	entries := make([]journalEntry, 0, len(blogArticles))
	renderMarkdown := blogMarkdownRenderer()
	for _, article := range blogArticles {
		source, err := web.Files.ReadFile("posts/" + article.slug + ".md")
		if err != nil {
			return nil, err
		}
		body, err := renderMarkdown(source)
		if err != nil {
			return nil, fmt.Errorf("blog %s: %w", article.slug, err)
		}

		entries = append(entries, journalEntry{Slug: article.slug, Title: article.title, Summary: article.summary, Image: article.image, Body: body})
	}
	return entries, nil
}

func registerBlog(mux *http.ServeMux, store *sqlite.Store, views *template.Template, entries []journalEntry, publicOrigin string) {
	seo := blogSEO(publicOrigin, entries)
	mux.HandleFunc("GET /blog", func(w http.ResponseWriter, r *http.Request) {
		if page := r.URL.Query().Get("page"); page != "" && page != "1" {
			pageNotFound(w)
			return
		}
		_, _, signedIn := currentAccount(store, r)
		w.Header().Set("Cache-Control", "private, no-store")
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if err := views.ExecuteTemplate(w, "blog-page", struct {
			SignedIn bool
			Entries  []journalEntry
			SEO      seoMeta
		}{signedIn, entries, seo}); err != nil {
			log.Printf("blog template: %v", err)
		}
	})
	for _, article := range blogArticles {
		mux.HandleFunc("GET /blog/"+article.slug, func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, "/blog#blog-"+article.slug, http.StatusMovedPermanently)
		})
	}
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
	policy.AllowAttrs("loading").Matching(regexp.MustCompile("^lazy$")).OnElements("img")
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
