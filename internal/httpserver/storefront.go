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
	mux.HandleFunc("POST /bon", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		http.Error(w, "Pemesanan bon online ditutup.", http.StatusGone)
	})
}
