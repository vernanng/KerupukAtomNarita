package httpserver

import (
	"html/template"
	"net/http"

	"example.com/go-web-app/internal/sqlite"
)

type product struct {
	Key, Name, Alt string
}

var products = []product{
	{"bulat", "Bulat", "Kerupuk atom bulat berwarna keemasan"},
	{"lonjong", "Panjang", "Kerupuk atom panjang berwarna keemasan"},
	{"warna-warni-panjang", "Warna Warni Panjang", "Kerupuk atom panjang berwarna putih, merah muda, hijau, dan kuning"},
}

type storefrontPage struct {
	sqlite.Shop
	SignedIn bool
	Products []product
}

func registerStorefront(mux *http.ServeMux, store *sqlite.Store, views *template.Template) {
	showcase := func(w http.ResponseWriter, r *http.Request) {
		_, _, signedIn := currentAccount(store, r)
		w.Header().Set("Cache-Control", "private, no-store")
		shop, err := store.Shop(r.Context())
		if err != nil {
			http.Error(w, "Lokasi belum dapat dimuat.", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		views.ExecuteTemplate(w, "home-page", storefrontPage{Shop: shop, SignedIn: signedIn, Products: products})
	}
	mux.HandleFunc("GET /{$}", showcase)
	// The installed GTA health check expects 200 from this legacy URL.
	mux.HandleFunc("GET /checkout", showcase)
	for _, path := range []string{"/pesan", "/pesan/keranjang", "/pesan/checkout"} {
		mux.HandleFunc("GET "+path, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Cache-Control", "no-store")
			http.Redirect(w, r, "/", http.StatusSeeOther)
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
			http.Error(w, "Pemesanan online sudah ditutup.", http.StatusGone)
		})
	}
}
