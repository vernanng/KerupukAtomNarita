package httpserver

import (
	"html/template"
	"net/http"
	"strings"

	"example.com/go-web-app/internal/sqlite"
)

type product struct {
	Key, IDName, ENName, IDAlt, ENAlt string
}

var products = []product{
	{"bulat", "Bulat", "Round", "Kerupuk atom bulat berwarna keemasan", "Golden round fish crackers"},
	{"lonjong", "Panjang", "Long", "Kerupuk atom panjang berwarna keemasan", "Golden long fish crackers"},
	{"warna-warni-panjang", "Warna Warni Panjang", "Multicolored Long", "Kerupuk atom panjang berwarna putih, merah muda, hijau, dan kuning", "Long fish crackers in white, pink, green and yellow"},
}

type storefrontPage struct {
	sqlite.Shop
	navigation
	Lang     string
	Products []product
}

func (p storefrontPage) Text(indonesian, english string) string {
	if p.Lang == "en" {
		return english
	}
	return indonesian
}

func (p storefrontPage) AreaLabel() string {
	if p.Lang == "en" {
		return strings.NewReplacer("Kabupaten Karimun", "Karimun Regency", "Kepulauan Riau", "Riau Islands").Replace(p.Area)
	}
	return p.Area
}

func registerStorefront(mux *http.ServeMux, store *sqlite.Store, views *template.Template) {
	showcase := func(w http.ResponseWriter, r *http.Request) {
		_, _, signedIn := currentAccount(store, r)
		lang := storefrontLanguage(r.URL.Query())
		w.Header().Set("Cache-Control", "private, no-store")
		w.Header().Set("Content-Language", lang)
		page := storefrontPage{Lang: lang, navigation: storefrontNavigation(signedIn, lang), Products: products}
		shop, err := store.Shop(r.Context())
		if err != nil {
			http.Error(w, page.Text("Lokasi belum dapat dimuat.", "The shop location could not be loaded."), http.StatusInternalServerError)
			return
		}
		page.Shop = shop
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		views.ExecuteTemplate(w, "home-page", page)
	}
	mux.HandleFunc("GET /{$}", showcase)
	// The installed GTA health check expects 200 from this legacy URL.
	mux.HandleFunc("GET /checkout", showcase)
	for _, path := range []string{"/pesan", "/pesan/keranjang", "/pesan/checkout"} {
		mux.HandleFunc("GET "+path, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Cache-Control", "no-store")
			http.Redirect(w, r, storefrontURL("/", storefrontLanguage(r.URL.Query())), http.StatusSeeOther)
		})
	}
	for _, pattern := range []string{
		"GET /checkout/quotes/{key}",
		"POST /checkout/quotes",
		"POST /checkout/quotes/{key}/reserve",
		"POST /bon",
	} {
		mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Cache-Control", "no-store")
			http.Error(w, "Pemesanan online sudah ditutup. Online ordering is closed.", http.StatusGone)
		})
	}
}
