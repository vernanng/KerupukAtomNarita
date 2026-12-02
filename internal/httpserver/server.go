package httpserver

import (
	"html/template"
	"net/http"
	"strings"
	"unicode/utf8"

	"example.com/go-web-app/internal/sqlite"
	"example.com/go-web-app/web"
)

func New(store *sqlite.Store) http.Handler {
	views := template.Must(template.ParseFS(web.Files, "templates/*.html"))
	mux := http.NewServeMux()
	mux.Handle("GET /static/", http.FileServerFS(web.Files))
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		notes, err := store.List(r.Context())
		if err != nil {
			http.Error(w, "Could not load notes", 500)
			return
		}
		views.ExecuteTemplate(w, "page", notes)
	})
	mux.HandleFunc("POST /notes", func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, 32<<10)
		if err := r.ParseForm(); err != nil {
			http.Error(w, "Invalid form", 400)
			return
		}
		body := strings.TrimSpace(r.PostForm.Get("body"))
		if body == "" || utf8.RuneCountInString(body) > 2000 || strings.ContainsRune(body, 0) {
			http.Error(w, "Enter a note of 1 to 2000 characters", 422)
			return
		}
		if err := store.Add(r.Context(), body); err != nil {
			http.Error(w, "Could not save note", 500)
			return
		}
		if r.Header.Get("HX-Request") == "true" {
			views.ExecuteTemplate(w, "note", body)
			return
		}
		http.Redirect(w, r, "/", http.StatusSeeOther)
	})
	return mux
}
