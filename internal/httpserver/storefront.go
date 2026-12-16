package httpserver

import (
	"bytes"
	"compress/gzip"
	"context"
	"fmt"
	"html/template"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"go.laravel.com/routing"
	laravelweb "go.laravel.com/web"

	"example.com/go-web-app/internal/catalog"
	"example.com/go-web-app/internal/sqlite"
)

const (
	storefrontProductGroup       = "kerupuk-atom-narita-1-kg"
	pricePerKg             int64 = 120000
	pricePer500g           int64 = 60000
)

var shopifyMerchantItemID = regexp.MustCompile(`^shopify_[A-Za-z]{2}_[0-9]+_([0-9]+)$`)

func productByMerchantID(raw string) (product, int64, bool) {
	id := strings.TrimSpace(raw)
	packGrams := catalog.Pack1Kg
	if trimmed, has500g := strings.CutSuffix(id, catalog.Pack500gSuffix); has500g {
		packGrams = catalog.Pack500g
		id = trimmed
	}
	if m := shopifyMerchantItemID.FindStringSubmatch(id); len(m) == 2 {
		id = m[1]
	}
	slug := catalog.Slug(id)
	for _, item := range products {
		if item.ShopifyVariant == id || item.Key == slug {
			return item, packGrams, true
		}
	}
	return product{}, 0, false
}

type product struct {
	Key, Name, Image, Alt, ShopifyVariant, Color string
	description, Shape, FeedImage                string
}

func (p product) Description() string {
	return fmt.Sprintf("%s, tersedia dalam kemasan 500 g (%s) dan 1 kg (%s).", p.description,
		rupiah(p.PackPrice(catalog.Pack500g)), rupiah(p.PackPrice(catalog.Pack1Kg)))
}

func (p product) Pack500gKey() string { return catalog.PackKey(p.Key, catalog.Pack500g) }
func (p product) PackID(packGrams int64) string {
	if packGrams == catalog.Pack500g {
		return p.Pack500gKey()
	}
	return p.ShopifyVariant
}
func (p product) PackPrice(packGrams int64) int64 {
	if packGrams == catalog.Pack500g {
		return pricePer500g
	}
	return pricePerKg
}
func (p product) PackLabel(packGrams int64) string {
	if packGrams == catalog.Pack500g {
		return "500 g"
	}
	return "1 kg"
}
func (p product) PackTitle(packGrams int64) string {
	return "Kerupuk Atom Narita " + p.Name + " " + p.PackLabel(packGrams)
}

// Update a variant's image URL version when replacing its WebP.
var products = []product{
	{
		Key:            catalog.Bulat,
		Color:          "Keemasan",
		ShopifyVariant: "51578262388793",
		Name:           "Bulat",
		Shape:          "Bulat",
		Image:          "varian-bulat.webp?v=4",
		FeedImage:      "varian-bulat.jpg",
		Alt:            "Kerupuk Atom Narita Bulat dalam kemasan 500 g",
		description:    "Kerupuk Atom Narita varian Bulat dari Pulau Moro, Kabupaten Karimun, Kepulauan Riau. Berbahan ikan tenggiri asli, warna keemasan, berlabel halal",
	},
	{
		Key:            catalog.WarnaWarniBulat,
		Color:          "Krem, merah muda, hijau, dan kuning",
		ShopifyVariant: "51578262421561",
		Name:           "Warna Warni Bulat",
		Shape:          "Bulat",
		Image:          "varian-warna-warni-bulat.webp?v=4",
		FeedImage:      "varian-warna-warni-bulat.jpg",
		Alt:            "Kerupuk Atom Narita Warna Warni Bulat dalam kemasan 500 g",
		description:    "Kerupuk Atom Narita varian Warna Warni Bulat dari Pulau Moro, Kabupaten Karimun, Kepulauan Riau. Berbahan ikan tenggiri asli, warna krem, merah muda, hijau, dan kuning, berlabel halal",
	},
	{
		Key:            catalog.Panjang,
		Color:          "Putih",
		ShopifyVariant: "51578262454329",
		Name:           "Panjang",
		Shape:          "Panjang",
		Image:          "varian-panjang.webp?v=4",
		FeedImage:      "varian-panjang.jpg",
		Alt:            "Kerupuk Atom Narita Panjang dalam kemasan 500 g",
		description:    "Kerupuk Atom Narita varian Panjang dari Pulau Moro, Kabupaten Karimun, Kepulauan Riau. Berbahan ikan tenggiri asli, bentuk memanjang warna putih, berlabel halal",
	},
	{
		Key:            catalog.WarnaWarniPanjang,
		Color:          "Putih, merah muda, hijau, dan kuning",
		ShopifyVariant: "51578262487097",
		Name:           "Warna Warni Panjang",
		Shape:          "Panjang",
		Image:          "varian-warna-warni-panjang.webp?v=4",
		FeedImage:      "varian-warna-warni-panjang.jpg",
		Alt:            "Kerupuk Atom Narita Warna Warni Panjang dalam kemasan 500 g",
		description:    "Kerupuk Atom Narita varian Warna Warni Panjang dari Pulau Moro, Kabupaten Karimun, Kepulauan Riau. Berbahan ikan tenggiri asli, bentuk memanjang warna-warni, berlabel halal",
	},
}

func (p product) LegacyKey() string {
	if key := catalog.StorageKey(p.Key); key != p.Key {
		return key
	}
	return ""
}

func quantityValues(values url.Values, p product, packGrams int64) []string {
	entries := values[catalog.PackKey(p.Key, packGrams)]
	if key := p.LegacyKey(); key != "" {
		// Supplying both spellings is the same as supplying a quantity twice.
		return slices.Concat(entries, values[catalog.PackKey(key, packGrams)])
	}
	return entries
}

func validQuantityFields(values url.Values, controls ...string) bool {
	for key := range values {
		if !catalog.ValidCartKey(key) && !slices.Contains(controls, key) {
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
	SEO                   seoMeta
}

func (p storefrontPage) ReturnPath() string {
	if p.Quick == nil {
		return "/"
	}
	if p.Quick.EditPath != "" {
		return p.Quick.EditPath
	}
	if p.Quick.Review {
		return "/pesan/cepat/" + p.Quick.Quote.ID + "#quick-order"
	}
	if p.Quick.Cart.WeightGrams > 0 {
		return "/?lanjut=1&" + p.Quick.Cart.Query + "#quick-order"
	}
	return "/#produk"
}

func (storefrontPage) Price() int64     { return pricePerKg }
func (storefrontPage) Price500g() int64 { return pricePer500g }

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

func registerStorefront(mux *http.ServeMux, store *sqlite.Store, views *template.Template, ready bool, publicOrigin string) error {
	// The shop address and catalog are release data. Only the navigation differs by session.
	shop, err := store.Shop(context.Background())
	if err != nil {
		return err
	}
	seo := homeSEO(publicOrigin, shop)
	var pages [2]struct{ html, compressed bytes.Buffer }
	for i := range pages {
		if err := views.ExecuteTemplate(&pages[i].html, "home-page", storefrontPage{Shop: shop, SignedIn: i == 1, Products: products, OnlineReady: ready, SEO: seo}); err != nil {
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
		// Only accept a product shortcut or an explicit quantity-only return from sign-in.
		if r.URL.RawQuery != "" {
			values, err := url.ParseQuery(r.URL.RawQuery)
			basket := readCart(values, "lanjut")
			resume := len(values["lanjut"]) == 1 && values.Get("lanjut") == "1"
			shortcut := len(values) == 1 && basket.SinglePackShortcut() && r.URL.RawQuery == basket.Query
			if err == nil && basket.Error == "" && basket.WeightGrams > 0 && (resume || shortcut) {
				checkout := shopperCheckout{store: store, views: views, ready: ready, publicOrigin: publicOrigin}
				if err := checkout.readStock(r, &basket); err != nil {
					http.Error(w, "Stok belum dapat dimuat.", http.StatusServiceUnavailable)
					return
				}
				page := checkoutPage{Cart: basket, SignedIn: signedIn}
				page.Quote = checkout.initialQuickQuote(basket)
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
	// Support Shopify-style /cart/{variant}:{qty} checkout links from Merchant Center.
	mux.HandleFunc("GET /cart", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "private, no-store")
		http.Redirect(w, r, "/pesan/keranjang", http.StatusFound)
	})
	mux.HandleFunc("GET /cart/{items}", func(w http.ResponseWriter, r *http.Request) {
		rawItems := strings.Split(r.PathValue("items"), ",")
		if len(rawItems) == 0 || len(rawItems) > 16 {
			pageNotFound(w)
			return
		}
		quantities := make(map[string]int64, len(products)*2)
		for _, entry := range rawItems {
			rawID, rawQty, ok := strings.Cut(entry, ":")
			if !ok || rawID == "" || rawQty == "" {
				pageNotFound(w)
				return
			}
			item, packGrams, found := productByMerchantID(rawID)
			if !found {
				pageNotFound(w)
				return
			}
			qty, err := strconv.ParseUint(rawQty, 10, 64)
			if err != nil || qty < 1 || qty > 1000 {
				pageNotFound(w)
				return
			}
			cartKey := catalog.PackKey(item.Key, packGrams)
			quantities[cartKey] = min(quantities[cartKey]+int64(qty), 1000)
		}
		values := url.Values{}
		for _, item := range products {
			for _, packGrams := range []int64{catalog.Pack500g, catalog.Pack1Kg} {
				cartKey := catalog.PackKey(item.Key, packGrams)
				if qty := quantities[cartKey]; qty > 0 {
					values.Set(cartKey, strconv.FormatInt(qty, 10))
				}
			}
		}
		if len(values) == 0 {
			pageNotFound(w)
			return
		}
		w.Header().Set("Cache-Control", "private, no-store")
		http.Redirect(w, r, "/pesan/checkout?"+values.Encode(), http.StatusFound)
	})
	routes := routing.New()
	registerShopInformation(routes, store, views, publicOrigin)
	routes.Handle("GET /produk/"+catalog.StorageKey(catalog.WarnaWarniBulat), http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		destination := url.URL{Path: "/produk/" + catalog.WarnaWarniBulat, RawQuery: r.URL.RawQuery}
		http.Redirect(w, r, destination.String(), http.StatusMovedPermanently)
	}))
	routes.Handle("GET /produk/"+catalog.PackKey(catalog.StorageKey(catalog.WarnaWarniBulat), catalog.Pack500g), http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		destination := url.URL{Path: "/produk/" + catalog.PackKey(catalog.WarnaWarniBulat, catalog.Pack500g), RawQuery: r.URL.RawQuery}
		http.Redirect(w, r, destination.String(), http.StatusMovedPermanently)
	}))
	for _, item := range products {
		otherProducts := make([]product, 0, len(products)-1)
		for _, other := range products {
			if other.Key != item.Key {
				otherProducts = append(otherProducts, other)
			}
		}
		for _, packGrams := range []int64{catalog.Pack1Kg, catalog.Pack500g} {
			packKey := catalog.PackKey(item.Key, packGrams)
			otherPackGrams := catalog.Pack500g
			if packGrams == catalog.Pack500g {
				otherPackGrams = catalog.Pack1Kg
			}
			otherSizeURL := "/produk/" + catalog.PackKey(item.Key, otherPackGrams)
			routeName := "produk." + packKey
			routes.Handle("GET /produk/"+packKey, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				stock, err := store.OnlineStockGrams(r.Context())
				if err != nil {
					http.Error(w, "Stok belum dapat dimuat.", 503)
					return
				}
				grams := stock[catalog.StorageKey(item.Key)]
				_, _, signedIn := currentAccount(store, r)
				page := struct {
					product
					PackGrams          int64
					PackKey            string
					PackLabel          string
					PackID             string
					Price              int64
					OtherSizePrice     int64
					OtherSizeLabel     string
					OtherSizeURL       string
					AvailableGrams     int64
					Available          bool
					OtherSizeAvailable bool
					SignedIn           bool
					OtherProducts      []product
					SEO                seoMeta
				}{
					product:            item,
					PackGrams:          packGrams,
					PackKey:            packKey,
					PackLabel:          item.PackLabel(packGrams),
					PackID:             item.PackID(packGrams),
					Price:              item.PackPrice(packGrams),
					OtherSizePrice:     item.PackPrice(otherPackGrams),
					OtherSizeLabel:     item.PackLabel(otherPackGrams),
					OtherSizeURL:       otherSizeURL,
					AvailableGrams:     grams,
					Available:          grams >= packGrams,
					OtherSizeAvailable: grams >= otherPackGrams,
					SignedIn:           signedIn,
					OtherProducts:      otherProducts,
					SEO:                variantSEO(publicOrigin, item, packGrams, grams),
				}
				w.Header().Set("Cache-Control", "private, no-store")
				w.Header().Set("Content-Type", "text/html; charset=utf-8")
				views.ExecuteTemplate(w, "variant-page", page)
			})).Name(routeName)
		}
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
