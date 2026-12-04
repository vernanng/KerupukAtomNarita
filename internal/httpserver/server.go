package httpserver

import (
	"example.com/go-web-app/internal/sqlite"
	"example.com/go-web-app/web"
	"fmt"
	"html/template"
	"math"
	"net/http"
	"net/url"
	"strconv"
)

const pricePerKg int64 = 80000

type cartLine struct {
	Key, Name  string
	Kg, Amount int64
}

type cart struct {
	Lines []cartLine
	Total int64
	Query string
	Error string
}

type pickerLine struct {
	cartLine
	Add, Remove string
}

func (c cart) pickerLines(path string) []pickerLine {
	lines := make([]pickerLine, 0, len(c.Lines))
	for _, item := range c.Lines {
		line := pickerLine{cartLine: item}
		if item.Kg < math.MaxUint32 {
			line.Add = c.quantityURL(path, item.Key, item.Kg+1)
		}
		if item.Kg > 0 {
			line.Remove = c.quantityURL(path, item.Key, item.Kg-1)
		}
		lines = append(lines, line)
	}
	return lines
}

func (c cart) quantityURL(path, key string, kg int64) string {
	query, _ := url.ParseQuery(c.Query)
	if kg == 0 {
		query.Del(key)
	} else {
		query.Set(key, strconv.FormatInt(kg, 10))
	}
	query.Set("changed", key)
	return path + "?" + query.Encode() + "#order"
}

func (c cart) orderURL(path string) string {
	if c.Query == "" {
		return path
	}
	return path + "?" + c.Query
}

type navigation struct {
	SignedIn                             bool
	HomeURL, OrderURL, BlogURL, LoginURL string
}

func (c cart) navigation(signedIn bool, returnURL string) navigation {
	loginURL := "/masuk"
	if c.Query != "" {
		loginURL += "?" + url.Values{"next": {returnURL}}.Encode()
	}
	return navigation{
		SignedIn: signedIn, HomeURL: c.orderURL("/"), OrderURL: c.orderURL("/pesan"),
		BlogURL: c.orderURL("/blog"), LoginURL: loginURL,
	}
}

func pageNavigation(signedIn bool, next string) navigation {
	u, _ := url.ParseRequestURI(next)
	if u == nil {
		return cart{}.navigation(signedIn, "")
	}
	return readCart(u.Query()).navigation(signedIn, next)
}

func readCart(query url.Values) cart {
	c := cart{Lines: []cartLine{
		{Key: "bulat", Name: "Bulat"},
		{Key: "lonjong", Name: "Panjang"},
		{Key: "warna-warni-panjang", Name: "Warna Warni Panjang"},
	}}
	selected := url.Values{}
	for i := range c.Lines {
		line := &c.Lines[i]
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
		line.Amount = line.Kg * pricePerKg
		c.Total += line.Amount
		if kg > 0 {
			selected.Set(line.Key, strconv.FormatUint(kg, 10))
		}
	}
	c.Query = selected.Encode()
	return c
}

func rupiah(amount int64) string {
	digits := strconv.FormatInt(amount, 10)
	for i := len(digits) - 3; i > 0; i -= 3 {
		digits = digits[:i] + "." + digits[i:]
	}
	return "Rp " + digits
}

func New(store *sqlite.Store, testLink string) (http.Handler, error) {
	if testLink != "" {
		u, err := url.Parse(testLink)
		if err != nil || u.Scheme != "https" || u.User != nil || (u.Host != "checkout-staging.xendit.co" && u.Host != "dev.xen.to") || len(u.Path) < 2 {
			return nil, fmt.Errorf("XENDIT_TEST_PAYMENT_LINK must be a Xendit test-mode HTTPS payment link")
		}
	}
	views := template.Must(template.New("").Funcs(template.FuncMap{
		"rupiah": rupiah, "pageNavigation": pageNavigation,
	}).ParseFS(web.Files, "templates/*.html"))
	mux := http.NewServeMux()
	const originsArticlePath = "/blog/asal-usul-kerupuk-atom"
	showBlog := func(w http.ResponseWriter, r *http.Request) {
		_, _, signedIn := currentAccount(store, r)
		basket := readCart(r.URL.Query())
		w.Header().Set("Cache-Control", "private, no-store")
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		views.ExecuteTemplate(w, "blog", struct {
			navigation
			ArticleURL  string
			ShowArticle bool
		}{
			navigation:  basket.navigation(signedIn, basket.orderURL(r.URL.Path)),
			ArticleURL:  basket.orderURL(originsArticlePath),
			ShowArticle: r.URL.Path == originsArticlePath,
		})
	}
	mux.HandleFunc("GET /blog", showBlog)
	mux.HandleFunc("GET "+originsArticlePath, showBlog)
	registerBon(mux, store, views)
	paymentRoutes(mux, store, views)

	registerAuth(mux, store, views, sendLoginCode)
	registerStock(mux, store, views)
	mux.HandleFunc("GET /pesan/checkout", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		if testLink == "" {
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			fmt.Fprint(w, "Tautan pembayaran uji coba belum tersedia.")
			return
		}
		if r.Header.Get("HX-Request") == "true" {
			w.Header().Set("HX-Redirect", testLink)
			w.WriteHeader(http.StatusOK)
			return
		}
		http.Redirect(w, r, testLink, http.StatusSeeOther)
	})
	registerDelivery(mux, store, views)
	registerReservations(mux, store, views)
	registerLoyalty(mux, store, views)
	mux.Handle("GET /static/", http.FileServerFS(web.Files))
	renderPage := func(w http.ResponseWriter, r *http.Request) {
		shop, err := store.Shop(r.Context())
		if err != nil {
			http.Error(w, "Lokasi belum dapat dimuat.", http.StatusInternalServerError)
			return
		}
		step := r.URL.Path
		if step == "/checkout" && r.URL.RawQuery == "" {
			step = "/pesan"
		}
		query, queryErr := url.ParseQuery(r.URL.RawQuery)
		basket := readCart(query)
		status := http.StatusOK
		if step == "/" && queryErr != nil {
			basket.Error = "Masukkan jumlah kilogram bulat, minimal 0."
		}
		if basket.Error != "" {
			status = http.StatusBadRequest
			if step != "/" {
				step = "/pesan"
			}
		} else if (step == "/pesan/keranjang" || step == "/checkout") && basket.kilograms() == 0 {
			basket.Error = "Pilih minimal 1 kg untuk melihat keranjang."
			status = http.StatusBadRequest
			if step == "/checkout" {
				step = "/pesan"
			}
		}
		account, _, signedIn := currentAccount(store, r)
		var delivery deliveryOptions
		if step == "/checkout" {
			delivery, err = optionsFor(r.Context(), store, account, basket.kilograms())
			if err != nil {
				http.Error(w, "Pilihan pengiriman belum tersedia.", 500)
				return
			}
		}
		view := struct {
			Delivery                        deliveryOptions
			Cart                            cart
			Navigation                      navigation
			Step, Changed                   string
			PickerURL, CartURL, CheckoutURL string
			Price, Weight                   int64
			Lines                           []pickerLine
			sqlite.Shop
			Details, Review bool
		}{
			Delivery: delivery, Cart: basket, Navigation: basket.navigation(signedIn, basket.orderURL(step)),
			Step: step, Price: pricePerKg,
			Shop: shop, Details: query.Get("lokasi") == "lengkap",
			PickerURL: basket.orderURL("/pesan") + "#order",
			CartURL:   basket.orderURL("/pesan/keranjang"), CheckoutURL: basket.orderURL("/checkout"),
			Weight: basket.kilograms(), Changed: query.Get("changed"),
		}
		w.Header().Set("Cache-Control", "private, no-store")
		var name string
		switch step {
		case "/pesan":
			view.Lines = basket.pickerLines(step)
			name = "pesan-page"
		case "/pesan/keranjang":
			name = "pesan-page"
		case "/checkout":
			name = "checkout-page"
		case "/":
			name = "home-page"
			view.Review = query.Get("review") == "1"
			view.Lines = basket.pickerLines(step)
			view.PickerURL = basket.orderURL("/") + "#order"
			reviewQuery, _ := url.ParseQuery(basket.Query)
			reviewQuery.Set("review", "1")
			view.CartURL = "/?" + reviewQuery.Encode()
			if r.Header.Get("HX-Target") == "lokasi" && r.Header.Get("HX-Request") == "true" {
				name = "home-location"
			}
		}
		w.Header().Set("Vary", "HX-Request, HX-Target")
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(status)
		views.ExecuteTemplate(w, name, view)
	}
	mux.HandleFunc("GET /{$}", renderPage)
	mux.HandleFunc("GET /pesan", renderPage)
	mux.HandleFunc("GET /pesan/keranjang", renderPage)
	mux.HandleFunc("GET /checkout", renderPage)
	registerStaffOrders(mux, store, views)
	return protectBrowserWrites(mux), nil
}
