package httpserver

import (
	"html/template"
	"net/http"

	"example.com/go-web-app/internal/sqlite"
)

type blogArticle struct {
	slug, title, summary string
}

var blogArticles = []blogArticle{
	{
		slug:    "asal-usul-kerupuk-atom",
		title:   "Dari mana asal kerupuk atom?",
		summary: "Jejak camilan ikan Kepulauan Riau dari dapur keluarga, pusat oleh-oleh dan bazar hingga cerita Narita di Moro.",
	},
	{
		slug:    "kenapa-kerupuk-ikan-renyah",
		title:   "Kenapa kerupuk ikan bisa renyah?",
		summary: "Dua percobaan menguji apa yang terjadi ketika takaran tenggiri atau jenis tapioka diubah.",
	},
	{
		slug:    "kulit-dan-tulang-tenggiri-malang-rapat",
		title:   "Ke mana kulit dan tulang tenggiri di Malang Rapat?",
		summary: "Di satu kelompok pengolah di Bintan, sisa ikan sudah menjadi camilan dan membuka kemungkinan pemanfaatan lain.",
	},
	{
		slug:    "produksi-kerupuk-atom-natuna-2023",
		title:   "Berapa banyak kerupuk atom yang dibuat di Natuna?",
		summary: "Membaca angka 33.361 kilogram dalam catatan produksi Natuna tahun 2023.",
	},
	{
		slug:    "usaha-rumahan-kerupuk-atom-anambas",
		title:   "Menyusuri usaha kerupuk atom di Piabung dan Piasan",
		summary: "Catatan kunjungan dan direktori usaha memperlihatkan siapa yang membuat kerupuk dan dukungan yang ditawarkan kepada mereka.",
	},
	{
		slug:    "di-balik-sebungkus-kerupuk-atom-emy",
		title:   "Di balik sebungkus Kerupuk Atom Emy",
		summary: "Pembukuan satu usaha di Bintan pada 2018 memperlihatkan peran pemasok ikan, enam pekerja, dan biaya kemasan.",
	},
}

func registerBlog(mux *http.ServeMux, store *sqlite.Store, views *template.Template) {
	type entry struct {
		URL, Title, Summary string
	}
	type page struct {
		navigation
		Title   string
		Entries []entry
	}
	render := func(w http.ResponseWriter, r *http.Request, name, title string, entries []entry, basket cart) {
		_, _, signedIn := currentAccount(store, r)
		w.Header().Set("Cache-Control", "private, no-store")
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		views.ExecuteTemplate(w, name, page{
			navigation: basket.navigation(signedIn, basket.orderURL(r.URL.Path)),
			Title:      title,
			Entries:    entries,
		})
	}
	mux.HandleFunc("GET /blog", func(w http.ResponseWriter, r *http.Request) {
		basket := readCart(r.URL.Query())
		entries := make([]entry, 0, len(blogArticles))
		for _, article := range blogArticles {
			entries = append(entries, entry{
				URL:     basket.orderURL("/blog/" + article.slug),
				Title:   article.title,
				Summary: article.summary,
			})
		}
		render(w, r, "blog", "Blog", entries, basket)
	})
	for _, article := range blogArticles {
		mux.HandleFunc("GET /blog/"+article.slug, func(w http.ResponseWriter, r *http.Request) {
			render(w, r, article.slug, article.title, nil, readCart(r.URL.Query()))
		})
	}
}
