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
	}
	type page struct {
		ReturnPath             string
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
		path := r.URL.Path
		if previousPage > 0 {
			path += "?page=" + strconv.Itoa(previousPage+1)
		}
		views.ExecuteTemplate(w, name, page{
			ReturnPath: path,
			SignedIn:   signedIn,
			Title:      title, Description: description,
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
				URL:     "/blog/" + article.slug,
				Title:   article.title,
				Summary: article.summary,
				Image:   article.image,
			})
		}
		render(w, r, "blog", "Blog", "Cerita dari Moro tentang kerupuk atom Narita, pilihan oleh-oleh, dan cara mengambil pesanan di Moro Timur.", entries, "", number-1, nextPage)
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
