package httpserver

import (
	"bytes"
	"compress/gzip"
	"context"
	"html/template"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"

	"go.laravel.com/routing"
	laravelweb "go.laravel.com/web"

	"example.com/go-web-app/internal/catalog"
	"example.com/go-web-app/internal/sqlite"
)

const storefrontProductGroup = "kerupuk-atom-narita-1-kg"

type product struct {
	Key, Name, Image, Alt, ShopifyVariant string
}

// Update a variant's image URL version when replacing its WebP.
var products = []product{
	{Key: catalog.Bulat, ShopifyVariant: "51578262388793", Name: "Bulat", Image: "varian-bulat.webp?v=3", Alt: "Kerupuk atom bulat berwarna keemasan"},
	{Key: catalog.WarnaWarniBulat, ShopifyVariant: "51578262421561", Name: "Warna Warni Bulat", Image: "varian-warna-warni-bulat.webp?v=3", Alt: "Kerupuk atom bulat berwarna krem, merah muda, hijau, dan kuning"},
	{Key: catalog.Panjang, ShopifyVariant: "51578262454329", Name: "Panjang", Image: "varian-panjang.webp?v=3", Alt: "Kerupuk atom panjang berwarna putih"},
	{Key: catalog.WarnaWarniPanjang, ShopifyVariant: "51578262487097", Name: "Warna Warni Panjang", Image: "varian-warna-warni-panjang.webp?v=3", Alt: "Kerupuk atom panjang berwarna putih, merah muda, hijau, dan kuning"},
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
	SignedIn, OnlineReady bool
	Products              []product
	Quick                 *quickOrderPage
}

func (storefrontPage) Price() int64 { return pricePerKg }

// The identity representation remains available to clients that decline gzip.
func acceptsStoreGzip(header string) bool {
	for _, coding := range strings.Split(header, ",") {
		name, weight, weighted := strings.Cut(strings.TrimSpace(coding), ";")
		if !strings.EqualFold(strings.TrimSpace(name), "gzip") {
			continue
		}
		if !weighted {
			return true
		}
		param, value, ok := strings.Cut(strings.TrimSpace(weight), "=")
		q, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
		return ok && strings.EqualFold(strings.TrimSpace(param), "q") && err == nil && q > 0 && q <= 1
	}
	return false
}

func registerStorefront(mux *http.ServeMux, store *sqlite.Store, views *template.Template, ready bool) error {
	// The shop address and catalog are release data. Only the navigation differs by session.
	shop, err := store.Shop(context.Background())
	if err != nil {
		return err
	}
	var pages [2]struct{ html, compressed bytes.Buffer }
	for i := range pages {
		if err := views.ExecuteTemplate(&pages[i].html, "home-page", storefrontPage{Shop: shop, SignedIn: i == 1, Products: products, OnlineReady: ready}); err != nil {
			return err
		}
		writer := gzip.NewWriter(&pages[i].compressed)
		if _, err := writer.Write(pages[i].html.Bytes()); err != nil {
			return err
		}
		if err := writer.Close(); err != nil {
			return err
		}
	}
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		_, _, signedIn := currentAccount(store, r)
		// A one-kilogram shortcut only preselects a line. Checkout still validates
		// the basket, fulfillment and buyer when the order is submitted.
		if r.URL.RawQuery != "" {
			for _, item := range products {
				if r.URL.RawQuery != item.Key+"=1" {
					continue
				}
				basket := readCart(r.URL.Query())
				checkout := shopperCheckout{store: store, views: views, ready: ready}
				if err := checkout.readStock(r, &basket); err != nil {
					http.Error(w, "Stok belum dapat dimuat.", http.StatusServiceUnavailable)
					return
				}
				page := checkoutPage{Cart: basket, SignedIn: signedIn}
				page.Quote.Total = basket.Total
				page.Quote.Method = "pickup"
				page.Quote.PaymentMethod = payAtPickup
				checkout.renderQuickOrder(w, r, http.StatusOK, quickOrderPage{checkoutPage: page})
				return
			}
		}
		page := &pages[0]
		if signedIn {
			page = &pages[1]
		}
		w.Header().Set("Cache-Control", "private, no-store")
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Add("Vary", "Accept-Encoding")
		if acceptsStoreGzip(r.Header.Get("Accept-Encoding")) {
			w.Header().Set("Content-Encoding", "gzip")
			w.Write(page.compressed.Bytes())
			return
		}
		w.Write(page.html.Bytes())
	})
	// Retain the landing URLs published by Shopify's Google channel.
	mux.HandleFunc("GET /products/"+storefrontProductGroup, func(w http.ResponseWriter, r *http.Request) {
		query := r.URL.Query()
		variant := query.Get("variant")
		query.Del("variant")
		destination := url.URL{Path: "/", Fragment: "produk", RawQuery: query.Encode()}
		if variant != "" {
			found := false
			for _, item := range products {
				if item.ShopifyVariant == variant {
					destination.Path = "/produk/" + item.Key
					destination.Fragment = ""
					found = true
					break
				}
			}
			if !found {
				pageNotFound(w)
				return
			}
		}
		http.Redirect(w, r, destination.String(), http.StatusMovedPermanently)
	})
	routes := routing.New()
	registerShopInformation(routes, store, views)
	for _, item := range products {
		routes.Handle("GET /produk/"+item.Key, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			stock, err := store.OnlineStock(r.Context())
			if err != nil {
				http.Error(w, "Stok belum dapat dimuat.", 503)
				return
			}
			kg := stock[catalog.StorageKey(item.Key)]
			_, _, signedIn := currentAccount(store, r)
			page := struct {
				product
				Price, Available int64
				SignedIn         bool
				Schema           any
			}{item, pricePerKg, kg, signedIn, nil}
			if os.Getenv("NARITA_SEARCH_INDEXING") == "true" {
				origin := os.Getenv("NARITA_PUBLIC_URL")
				availability := "OutOfStock"
				if kg > 0 {
					availability = "InStock"
				}
				page.Schema = map[string]any{
					"@context": "https://schema.org", "@type": "Product",
					"inProductGroupWithID": storefrontProductGroup,
					"name":                 "Kerupuk Atom Narita " + item.Name + " 1 kg",
					"image":                origin + "/static/" + item.Image, "sku": item.Key,
					"brand": map[string]string{"@type": "Brand", "name": "Narita"},
					"offers": map[string]any{
						"@type": "Offer", "url": origin + r.URL.Path, "priceCurrency": "IDR",
						"price": pricePerKg, "availability": "https://schema.org/" + availability,
					},
				}
			}
			w.Header().Set("Cache-Control", "private, no-store")
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			views.ExecuteTemplate(w, "variant-page", page)
		})).Name("produk." + item.Key)
	}
	dispatch, err := routes.Handler()
	if err != nil {
		return err
	}
	kernel := &laravelweb.Kernel{Handler: dispatch}
	for _, route := range routes.Routes() {
		mux.Handle("GET "+route.URI, kernel)
	}
	return nil
}
