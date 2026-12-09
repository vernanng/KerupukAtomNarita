package httpserver

import (
	"html/template"
	"net/http"
)

func registerLoyalty(mux *http.ServeMux, views *template.Template) {
	mux.HandleFunc("/admin/delivery", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		if r.Method == http.MethodGet || r.Method == http.MethodHead {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			views.ExecuteTemplate(w, "staff-delivery", nil)
			return
		}
		if r.Method != http.MethodPost {
			w.Header().Set("Allow", "GET, HEAD, POST")
			http.Error(w, "Metode tidak tersedia.", 405)
			return
		}
		http.Error(w, "Pengantaran di Kecamatan Moro sudah dihentikan untuk pesanan baru.", http.StatusGone)
	})
}
