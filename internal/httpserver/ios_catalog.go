package httpserver

import (
	"net/http"
	"os"
	"slices"
	"strings"

	"example.com/go-web-app/internal/catalog"
	"example.com/go-web-app/internal/sqlite"
	"example.com/go-web-app/web"
)

func registerIOSCatalog(mux *http.ServeMux, store *sqlite.Store, ready bool, providers func(*http.Request) []string) {
	mux.HandleFunc("GET /api/v1/bootstrap", func(w http.ResponseWriter, r *http.Request) {
		enabled := providers(r)
		writeJSON(w, 200, "id", map[string]any{
			"apple": slices.Contains(enabled, "apple"), "email": slices.Contains(enabled, "email"),
			"google": slices.Contains(enabled, "google"), "facebook": slices.Contains(enabled, "facebook"),
			"doku_ready": ready, "whatsapp": strings.TrimPrefix(storePhoneE164, "+"), "minimum_ios": "26.0",
			"delivery": "Ambil di Moro atau kirim sesuai tujuan dan berat pesanan.",
		})
	})
	mux.HandleFunc("GET /api/v1/products", func(w http.ResponseWriter, r *http.Request) {
		stock, err := store.OnlineStockGrams(r.Context())
		if err != nil {
			writeJSON(w, 503, "id", map[string]any{"error": map[string]string{"code": "stock_unavailable", "message": "Stok belum dapat dimuat."}})
			return
		}
		items := make([]map[string]any, 0, 2*len(products))
		for _, p := range products {
			for _, grams := range []int64{catalog.Pack1Kg, catalog.Pack500g} {
				items = append(items, map[string]any{
					"slug": p.Key, "name": p.Name, "description": p.Description(), "image": "/static/" + p.Image,
					"color": p.Color, "shape": p.Shape, "price_per_kg": pricePerKg, "pack_grams": grams,
					"cart_key": catalog.PackKey(p.Key, grams), "pack_label": p.PackLabel(grams),
					"price_per_pack": p.PackPrice(grams), "in_stock": stock[catalog.StorageKey(p.Key)] >= grams,
				})
			}
		}
		writeJSON(w, 200, "id", items)
	})
	mux.HandleFunc("GET /api/v1/blog", func(w http.ResponseWriter, r *http.Request) {
		stories := make([]map[string]string, 0, len(blogArticles))
		for _, article := range blogArticles {
			// loadJournal validates these embedded posts at startup.
			source, _ := web.Files.ReadFile("posts/" + article.slug + ".md")
			stories = append(stories, map[string]string{"slug": article.slug, "title": article.title, "summary": article.summary, "image": "/" + article.image, "markdown": string(source)})
		}
		writeJSON(w, 200, "id", stories)
	})
	team, bundle := os.Getenv("NARITA_APPLE_TEAM_ID"), os.Getenv("NARITA_APPLE_BUNDLE_ID")
	mux.HandleFunc("GET /.well-known/apple-app-site-association", func(w http.ResponseWriter, r *http.Request) {
		if team == "" || bundle == "" {
			http.NotFound(w, r)
			return
		}
		appID := team + "." + bundle
		writeJSON(w, 200, "id", map[string]any{
			"applinks": map[string]any{"details": []any{map[string]any{
				"appIDs":     []string{appID},
				"components": []map[string]string{{"/": "/orders/*/terima-kasih/*"}, {"/": "/produk/*"}, {"/": "/orders/*"}},
			}}},
			"webcredentials": map[string]any{"apps": []string{appID}},
		})
	})
}
