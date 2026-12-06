package httpserver

import (
	"html/template"
	"log"
	"net/http"
	"net/url"
	"strconv"

	"example.com/go-web-app/internal/catalog"
	"example.com/go-web-app/internal/sqlite"
)

func registerStock(mux *http.ServeMux, store *sqlite.Store, views *template.Template) {
	type stockLine struct {
		Key, Name string
		Available int64
	}
	render := func(w http.ResponseWriter, r *http.Request, status int, message string) {
		lines := []stockLine{}
		for _, variant := range products {
			line := stockLine{Key: variant.Key, Name: variant.Name}
			if err := store.QueryRowContext(r.Context(), "SELECT kg FROM online_stock WHERE variant=?", catalog.StorageKey(line.Key)).Scan(&line.Available); err != nil {
				http.Error(w, "Stok tidak dapat dimuat.", http.StatusInternalServerError)
				return
			}
			lines = append(lines, line)
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if status >= 400 {
			w.Header().Set("HX-Push-Url", "false")
		}
		w.WriteHeader(status)
		if err := views.ExecuteTemplate(w, "stock", struct {
			Lines []stockLine
			Error string
		}{lines, message}); err != nil {
			log.Printf("stock template: %v", err)
		}
	}
	handle := func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "private, no-store")
		_, role, ok := currentAccount(store, r)
		if !ok || (role != "staff" && role != "owner") {
			http.Error(w, "Halaman ini untuk staf toko.", http.StatusForbidden)
			return
		}
		if r.Method == http.MethodGet || r.Method == http.MethodHead {
			query, err := url.ParseQuery(r.URL.RawQuery)
			if err != nil || !hasOnlyFields(query, "lang") {
				render(w, r, http.StatusBadRequest, invalidVariant)
				return
			}
			render(w, r, 200, "")
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 4096)
		if err := r.ParseForm(); err != nil || r.URL.RawQuery != "" || len(r.PostForm) != 3 ||
			len(r.PostForm["variant"]) != 1 || len(r.PostForm["kg"]) != 1 || len(r.PostForm["previous"]) != 1 {
			render(w, r, 400, "Data perubahan stok tidak lengkap.")
			return
		}
		kg, err := strconv.ParseUint(r.PostForm.Get("kg"), 10, 32)
		previous, e := strconv.ParseUint(r.PostForm.Get("previous"), 10, 63)
		if err != nil || e != nil {
			render(w, r, 400, "Masukkan kilogram bulat, minimal 0.")
			return
		}
		variant := catalog.StorageKey(r.PostForm.Get("variant"))
		if !catalog.ValidStorageKey(variant) {
			render(w, r, http.StatusBadRequest, invalidVariant)
			return
		}
		res, err := store.ExecContext(r.Context(), "UPDATE online_stock SET kg=? WHERE variant=? AND kg=?", kg, variant, previous)
		if err != nil {
			http.Error(w, "Stok tidak dapat disimpan.", 500)
			return
		}
		n, err := res.RowsAffected()
		if err != nil {
			http.Error(w, "Stok tidak dapat diperiksa.", 500)
			return
		}
		if n != 1 {
			render(w, r, http.StatusConflict, "Stok berubah atau varian tidak ditemukan. Periksa jumlah terbaru.")
			return
		}
		http.Redirect(w, r, "/staf/stok", http.StatusSeeOther)
	}
	mux.HandleFunc("GET /staf/stok", handle)
	mux.HandleFunc("POST /staf/stok", handle)
}
