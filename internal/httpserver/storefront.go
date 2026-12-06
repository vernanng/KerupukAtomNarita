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
	Key, Name, Image, Alt string
	Illustration          bool
}

// Update a variant's image URL version when replacing its WebP.
var products = []product{
	{Key: catalog.Bulat, Name: "Bulat", Image: "varian-bulat.webp?v=2", Alt: "Kerupuk atom bulat berwarna keemasan"},
	{Key: catalog.Panjang, Name: "Panjang", Image: "varian-panjang.webp?v=2", Alt: "Kerupuk atom panjang berwarna putih"},
	{Key: catalog.WarnaWarniPanjang, Name: "Warna Warni Panjang", Image: "varian-warna-warni-panjang.webp?v=2", Alt: "Kerupuk atom panjang berwarna putih, merah muda, hijau, dan kuning"},
	{Key: catalog.WarnaWarniBulat, Name: "Warna Warni Bulat", Image: "varian-warna-warni-bulat.webp?v=2", Alt: "Ilustrasi kerupuk atom bulat berwarna krem, merah muda, hijau, dan kuning", Illustration: true},
}

func (p product) LegacyKey() string {
	if key := catalog.StorageKey(p.Key); key != p.Key {
		return key
	}
	return ""
}

func quantityValues(values url.Values, p product) []string {
	entries := values[p.Key]
	if key := p.LegacyKey(); key != "" {
		// Supplying both spellings is the same as supplying a quantity twice.
		return slices.Concat(entries, values[key])
	}
	return entries
}

func validQuantityFields(values url.Values, controls ...string) bool {
	for key := range values {
		if !catalog.ValidStorageKey(catalog.StorageKey(key)) && !slices.Contains(controls, key) {
			return false
		}
	}
	return true
}

func hasOnlyFields(values url.Values, controls ...string) bool {
	for key := range values {
		if !slices.Contains(controls, key) {
			return false
		}
	}
	return true
}

func productName(key string) string {
	slug := catalog.Slug(key)
	for _, p := range products {
		if p.Key == slug {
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
