package httpserver

import (
	"encoding/json"
	"html/template"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"example.com/go-web-app/internal/sqlite"
	"example.com/go-web-app/web"
)

const pricePerKg int64 = 80000

type cartLine struct {
	Key, Name string
	Kg        int64
}

type cart struct {
	Lines []cartLine
	Total int64
	Error string
}

type navigation struct {
	SignedIn                                bool
	HomeURL, ProductsURL, BlogURL, LoginURL string
}

func storefrontLanguage(query url.Values) string {
	if query.Get("lang") == "en" {
		return "en"
	}
	return "id"
}

func storefrontURL(path, lang string) string {
	if lang == "en" {
		return path + "?lang=en"
	}
	return path
}

func storefrontNavigation(signedIn bool, lang string) navigation {
	home := storefrontURL("/", lang)
	login := "/masuk"
	if lang == "en" {
		login += "?" + url.Values{"next": {home}}.Encode()
	}
	return navigation{
		SignedIn: signedIn, HomeURL: home, ProductsURL: home + "#produk",
		BlogURL: storefrontURL("/blog", lang), LoginURL: login,
	}
}

func pageNavigation(signedIn bool, next string) navigation {
	u, err := url.Parse(next)
	if err != nil {
		return storefrontNavigation(signedIn, "id")
	}
	return storefrontNavigation(signedIn, storefrontLanguage(u.Query()))
}

func readCart(query url.Values) cart {
	c := cart{Lines: make([]cartLine, len(products))}
	for i, product := range products {
		line := &c.Lines[i]
		line.Key, line.Name = product.Key, product.IDName
		if !query.Has(line.Key) {
			continue
		}
		kg, err := strconv.ParseUint(query.Get(line.Key), 10, 32)
		if query.Get(line.Key) == "" && len(query[line.Key]) == 1 {
			continue
		}
		if err != nil || len(query[line.Key]) != 1 {
			c.Error = "Masukkan jumlah kilogram bulat, minimal 0."
			continue
		}
		line.Kg = int64(kg)
		c.Total += line.Kg * pricePerKg
	}
	return c
}

func rupiah(amount int64) string {
	digits := strconv.FormatInt(amount, 10)
	for i := len(digits) - 3; i > 0; i -= 3 {
		digits = digits[:i] + "." + digits[i:]
	}
	return "Rp " + digits
}

func redirectPage(w http.ResponseWriter, r *http.Request, destination string) {
	if r.Header.Get("HX-Request") == "true" && strings.Contains(destination, "#") {
		// XHR follows a 303 but its response URL omits the destination fragment.
		// Give HTMX the full local destination for the follow-up GET.
		location, _ := json.Marshal(map[string]string{
			"path": destination, "target": "#narita-navigation",
			"select": "#narita-page", "swap": "innerHTML settle:0",
		})
		w.Header().Set("HX-Location", string(location))
		w.WriteHeader(http.StatusNoContent)
		return
	}
	http.Redirect(w, r, destination, http.StatusSeeOther)
}

func New(store *sqlite.Store) (http.Handler, error) {
	provider, err := configuredGoogle()
	if err != nil {
		return nil, err
	}
	return newServer(store, provider)
}

func newServer(store *sqlite.Store, provider *googleProvider) (http.Handler, error) {
	views := template.Must(template.New("").Funcs(template.FuncMap{
		"rupiah": rupiah, "pageNavigation": pageNavigation,
	}).ParseFS(web.Files, "templates/*.html"))
	mux := http.NewServeMux()
	registerBlog(mux, store, views)
	registerBon(mux, store, views)
	registerBuku(mux, store, views)
	paymentRoutes(mux, store, views)

	registerAuth(mux, store, views, provider)
	registerStock(mux, store, views)
	registerOrderHistory(mux, store, views)
	registerLoyalty(mux, store, views)
	mux.Handle("GET /static/", http.FileServerFS(web.Files))
	// Shared links to these former JPEGs still load the corresponding WebP.
	for _, name := range []string{
		"home-pack-labelled", "pesan-pack", "sample-bulat", "sample-lonjong", "sample-warna-warni-panjang",
	} {
		mux.HandleFunc("GET /static/"+name+".jpg", func(w http.ResponseWriter, r *http.Request) {
			http.ServeFileFS(w, r, web.Files, "static/"+name+".webp")
		})
	}
	registerStorefront(mux, store, views)
	registerStaffOrders(mux, store, views)
	return protectBrowserWrites(mux), nil
}
