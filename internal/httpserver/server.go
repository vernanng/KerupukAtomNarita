package httpserver

import (
	"example.com/go-web-app/internal/sqlite"
	"example.com/go-web-app/web"
	"fmt"
	"html/template"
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

func readCart(query url.Values) cart {
	c := cart{Lines: []cartLine{
		{Key: "bulat", Name: "Bulat"},
		{Key: "lonjong", Name: "Lonjong"},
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
	views := template.Must(template.New("").Funcs(template.FuncMap{"rupiah": rupiah}).ParseFS(web.Files, "templates/*.html"))
	mux := http.NewServeMux()
	registerBon(mux, store, views)
	paymentRoutes(mux, store)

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
		var basket cart
		status := http.StatusOK
		if step != "/" {
			basket = readCart(r.URL.Query())
			if step != "/pesan" && basket.Total == 0 && basket.Error == "" {
				basket.Error = "Pilih minimal 1 kg untuk melihat keranjang."
			}
			if basket.Error != "" {
				step = "/pesan"
				status = http.StatusBadRequest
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
			Delivery deliveryOptions
			Cart     cart
			Step     string
			Price    int64
			sqlite.Shop
			Details       bool
			OrderPage     bool
			CheckoutReady bool
			SignedIn      bool
		}{Delivery: delivery, Shop: shop, Details: r.URL.Query().Get("lokasi") == "lengkap", Cart: basket, Step: step, Price: pricePerKg, OrderPage: step != "/", CheckoutReady: testLink != ""}
		view.SignedIn = signedIn
		w.Header().Set("Cache-Control", "private, no-store")
		name := "page"
		if !view.OrderPage && r.Header.Get("HX-Target") == "lokasi" && r.Header.Get("HX-Request") == "true" {
			name = "location"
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
	return protectBrowserWrites(mux), nil
}
