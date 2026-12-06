package httpserver

import (
	"html/template"
	"net/http"
	"net/url"
	"slices"

	"example.com/go-web-app/internal/catalog"
	"example.com/go-web-app/internal/sqlite"
)

type product struct {
	Key, Name, Alt string
	Illustration   bool
}

var products = []product{
	{Key: "bulat", Name: "Bulat", Alt: "Kerupuk atom bulat berwarna keemasan"},
	{Key: catalog.Panjang, Name: "Panjang", Alt: "Kerupuk atom panjang berwarna keemasan"},
	{Key: "warna-warni-panjang", Name: "Warna Warni Panjang", Alt: "Kerupuk atom panjang berwarna putih, merah muda, hijau, dan kuning"},
	{Key: "warna-warna-bulat", Name: "Warna Warna Bulat", Alt: "Ilustrasi kerupuk atom bulat berwarna krem, merah muda, hijau, dan kuning", Illustration: true},
}

// productQuantities keeps duplicates visible to the existing quantity validation.
func productQuantities(values url.Values, slug string) []string {
	if slug == catalog.Panjang {
		return slices.Concat(values[slug], values[catalog.LegacyPanjang], values[catalog.MisspelledPanjang])
	}
	return values[slug]
}

func productName(key string) string {
	key = catalog.Slug(key)
	for _, p := range products {
		if p.Key == key {
			return p.Name
		}
	}
	return key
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
