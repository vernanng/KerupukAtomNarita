package httpserver

import (
	"html/template"
	"net/http"

	"go.laravel.com/routing"

	"example.com/go-web-app/internal/sqlite"
)

const contactPagePath = "/policies/contact-information"

type shopInformation struct {
	Path        string
	Title       string
	Description string
}

var shopInformationPages = []shopInformation{
	{contactPagePath, "Hubungi Kami", "Alamat toko Kerupuk Atom Narita di Moro, nomor telepon, WhatsApp, dan email dukungan pelanggan."},
	{"/policies/shipping-policy", "Pengiriman dan pengambilan", "Pilihan pengambilan dan pengiriman Kerupuk Atom Narita serta biaya menurut tujuan dan berat pesanan."},
	{"/policies/refund-policy", "Pengembalian dan pengembalian dana", "Cara menghubungi Kerupuk Atom Narita untuk melaporkan masalah pesanan dan menanyakan pengembalian atau pengembalian dana."},
	{"/policies/privacy-policy", "Privasi belanja", "Cara Kerupuk Atom Narita memakai data pesanan, akun, cookie, dan pengukuran Google di toko ini."},
}

func registerShopInformation(routes *routing.Router, store *sqlite.Store, views *template.Template, publicOrigin string) {
	routes.Handle("GET /pages/contact", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, contactPagePath, http.StatusMovedPermanently)
	}))
	for _, info := range shopInformationPages {
		routes.Handle("GET "+info.Path, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _, signedIn := currentAccount(store, r)
			page := struct {
				shopInformation
				SignedIn                    bool
				Shop                        sqlite.Shop
				ContactEmail                string
				BlockKg                     int
				Batam, Karimun, TanjungBatu int64
				SEO                         seoMeta
			}{
				shopInformation: info,
				SignedIn:        signedIn,
				ContactEmail:    storeEmail,
				BlockKg:         shippingBlockKg,
				Batam:           batamShippingFee(shippingBlockKg),
				Karimun:         portShippingRate("karimun"),
				TanjungBatu:     portShippingRate("tanjung_batu"),
			}
			if info.Path == contactPagePath {
				shop, err := store.Shop(r.Context())
				if err != nil {
					http.Error(w, "Informasi toko belum tersedia.", http.StatusServiceUnavailable)
					return
				}
				page.Shop = shop
			}
			page.SEO = policySEO(publicOrigin, info, page.Shop)

			w.Header().Set("Cache-Control", "private, no-store")
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			views.ExecuteTemplate(w, "shop-information", page)
		}))
	}
}
