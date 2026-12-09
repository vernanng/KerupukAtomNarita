package httpserver

import (
	"html/template"
	"net/http"
	"strconv"

	"example.com/go-web-app/internal/sqlite"
)

type blogArticle struct {
	slug, title, summary string
}

var blogArticles = []blogArticle{
	{
		slug:    "mi-tarempa-anambas",
		title:   "Mi Tarempa, dari kering sampai berkuah",
		summary: "Di Anambas, satu nama mi mencakup tiga cara penyajian. Acar dan kerupuk punya tempat di sebelah piringnya.",
	},
	{
		slug:    "luti-gendang",
		title:   "Apa isi luti gendang?",
		summary: "Belah roti goreng khas Kepulauan Riau ini untuk melihat tiga lapis tekstur, dari kulit hingga abon.",
	},
	{
		slug:    "gonggong-tanjungpinang",
		title:   "Gonggong di piring dan di kain batik Tanjungpinang",
		summary: "Cangkang siput laut ini mudah dikenali. Bentuknya juga muncul dalam kerajinan Tanjungpinang.",
	},
	{
		slug:    "lendot-sagu",
		title:   "Apa yang membuat kuah lendot kental?",
		summary: "Sagu, kangkung, dan hasil laut bertemu dalam semangkuk lendot khas Kepulauan Riau.",
	},
	{
		slug:    "mi-lendir-kuah-kacang",
		title:   "Kacang dan ubi di balik nama mi lendir",
		summary: "Pada sajian mi kuning dari Kepulauan Riau ini, nama hidangannya justru bercerita tentang kuah.",
	},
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

const blogPageSize = 5

func blogPage(r *http.Request) (int, bool) {
	value := r.URL.Query().Get("page")
	if value == "" {
		return 1, true
	}
	n, err := strconv.Atoi(value)
	return n, err == nil && n >= 1 && n <= (len(blogArticles)+blogPageSize-1)/blogPageSize
}

func registerBlog(mux *http.ServeMux, store *sqlite.Store, views *template.Template) {
	type entry struct {
		URL, Title, Summary string
	}
	type page struct {
		SignedIn               bool
		Title, Description     string
		PreviousPage, NextPage int
		Entries                []entry
	}
	render := func(w http.ResponseWriter, r *http.Request, name, title, description string, entries []entry, previousPage, nextPage int) {
		_, _, signedIn := currentAccount(store, r)
		w.Header().Set("Cache-Control", "private, no-store")
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		views.ExecuteTemplate(w, name, page{
			SignedIn: signedIn,
			Title:    title, Description: description,
			Entries: entries, PreviousPage: previousPage, NextPage: nextPage,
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
			})
		}
		render(w, r, "blog", "Blog", "Cerita tentang kerupuk atom dan kuliner Kepulauan Riau dari Narita di Moro.", entries, number-1, nextPage)
	})
	for _, article := range blogArticles {
		mux.HandleFunc("GET /blog/"+article.slug, func(w http.ResponseWriter, r *http.Request) {
			render(w, r, article.slug, article.title, article.summary, nil, 0, 0)
		})
	}
}
