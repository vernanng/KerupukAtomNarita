package httpserver

import (
	"bytes"
	"errors"
	"html/template"
	"log"
	"net/http"
	"net/url"
	"time"

	"example.com/go-web-app/internal/buku"
	"example.com/go-web-app/internal/sqlite"
)

const bukuPath = "/staf/buku"

type bukuLink struct {
	ID, Label, URL string
}

type bukuPage struct {
	ID, From, Through, Today string
	Message, Error, OpenForm string
	Links                    []bukuLink
	buku.Report
	Forms  []buku.EntryForm
	Values url.Values
}

func bukuURL(report string, p buku.Period) string {
	return bukuPath + "/" + report + "?" + url.Values{"dari": {p.From()}, "sampai": {p.Through()}}.Encode()
}

func registerBuku(mux *http.ServeMux, store *sqlite.Store, views *template.Template) {
	handler := func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		actor, role, ok := currentAccount(store, r)
		if !ok {
			if r.Method == http.MethodGet || r.Method == http.MethodHead {
				http.Redirect(w, r, "/masuk?next="+url.QueryEscape(r.URL.RequestURI()), http.StatusSeeOther)
			} else {
				http.Error(w, "Masuk sebagai staf untuk mencatat bukti.", http.StatusUnauthorized)
			}
			return
		}
		if role != "staff" && role != "owner" {
			http.Error(w, "Akses staf diperlukan.", http.StatusForbidden)
			return
		}
		id := r.PathValue("report")
		if id == "" {
			id = "bon"
		}
		if buku.Title(id) == "" {
			http.NotFound(w, r)
			return
		}
		now := time.Now()
		data := bukuPage{ID: id, Today: now.In(buku.WIB).Format(buku.Date), Forms: buku.Forms(id)}
		query := r.URL.Query()
		data.From, data.Through = query.Get("dari"), query.Get("sampai")
		if r.Method == http.MethodPost {
			r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
			if err := r.ParseForm(); err != nil {
				http.Error(w, "Formulir bukti tidak valid.", http.StatusBadRequest)
				return
			}
			data.Values = r.PostForm
			data.OpenForm = r.PathValue("form")
			data.From, data.Through = r.PostForm.Get("dari"), r.PostForm.Get("sampai")
		}
		period, err := buku.ParsePeriod(data.From, data.Through, now)
		status := http.StatusOK
		if err != nil {
			status, data.Error = http.StatusBadRequest, err.Error()
			// Keep the submitted dates visible so staff can correct the range.
			period, _ = buku.ParsePeriod("", "", now)
			data.Forms = nil
			data.Title = buku.Title(id)
		} else {
			data.From, data.Through = period.From(), period.Through()
			if r.Method == http.MethodPost {
				err = buku.Record(r.Context(), store.DB, actor, id, data.OpenForm, r.PostForm, data.Today)
				switch {
				case err == nil:
					http.Redirect(w, r, bukuURL(id, period)+"&tersimpan=1", http.StatusSeeOther)
					return
				case errors.Is(err, buku.ErrConflict):
					status, data.Error = http.StatusConflict, err.Error()
				case errors.Is(err, buku.ErrInvalid):
					status, data.Error = http.StatusBadRequest, err.Error()
				default:
					log.Printf("buku write: %v", err)
					http.Error(w, "Bukti belum dapat disimpan.", http.StatusInternalServerError)
					return
				}
			} else if query.Get("tersimpan") == "1" {
				data.Message = "Bukti disimpan. Gunakan filter tanggal untuk melihatnya jika berada di luar periode ini."
			}
			data.Report, err = buku.Read(r.Context(), store.DB, id, period)
			if err != nil {
				log.Printf("buku report: %v", err)
				http.Error(w, "Laporan belum dapat dibuka.", http.StatusInternalServerError)
				return
			}
		}
		for _, report := range []string{"bon", "kas", "xendit", "hpp"} {
			data.Links = append(data.Links, bukuLink{report, buku.Title(report), bukuURL(report, period)})
		}
		var rendered bytes.Buffer
		if err := views.ExecuteTemplate(&rendered, "buku", data); err != nil {
			log.Printf("buku template: %v", err)
			http.Error(w, "Laporan belum dapat dibuka.", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(status)
		_, _ = rendered.WriteTo(w)
	}
	mux.HandleFunc("GET "+bukuPath, handler)
	mux.HandleFunc("GET "+bukuPath+"/{report}", handler)
	mux.HandleFunc("POST "+bukuPath+"/{report}/{form}", handler)
}
