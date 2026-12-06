package checkoutpreview

import (
	"example.com/go-web-app/internal/checkout"
	"example.com/go-web-app/internal/sqlite"
	"example.com/go-web-app/web"
	"example.com/go-web-app/web/preview"
	"html/template"
	"net/http"
)

func New(store *sqlite.Store, payments checkout.Config) http.Handler {
	views := template.Must(template.ParseFS(preview.Files, "templates/*.html"))
	mux := http.NewServeMux()
	checkout.Register(mux, store.DB, views, payments)
	mux.Handle("GET /static/htmx.min.js", http.FileServerFS(web.Files))
	mux.Handle("GET /static/", http.FileServerFS(preview.Files))
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		shop, err := store.Shop(r.Context())
		if err != nil {
			http.Error(w, "Could not load the store location.", http.StatusInternalServerError)
			return
		}
		view := struct {
			sqlite.Shop
			checkout.Offer
			Details bool
		}{shop, payments.Offer(), r.URL.Query().Get("lokasi") == "lengkap"}
		name := "page"
		// In an already-open preview tab, htmx 2 sends the ID alone.
		target := r.Header.Get("HX-Target")
		if r.Header.Get("HX-Request") == "true" && (target == "section#lokasi" || target == "lokasi") {
			name = "location"
		}
		w.Header().Set("Vary", "HX-Request, HX-Target")
		w.Header().Set("Content-Security-Policy", "script-src 'self'")
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		views.ExecuteTemplate(w, name, view)
	})
	return mux
}
