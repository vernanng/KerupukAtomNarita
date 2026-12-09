package httpserver

import (
	"errors"
	"fmt"
	"html/template"
	"log"
	"net/http"
	"net/url"
	"strconv"

	"example.com/go-web-app/internal/catalog"
	"example.com/go-web-app/internal/sqlite"
)

const (
	stockPath         = "/admin/stok"
	stockSavedPath    = stockPath + "?simpan=1"
	invalidStockForm  = "Formulir stok tidak lengkap. Isi ulang jumlah dan coba lagi."
	conflictStockForm = "Stok berubah sejak formulir dibuka. Perubahan Anda belum disimpan. Periksa jumlah terbaru di bawah sebelum mengisi dan menyimpan kembali."
)

type stockLine struct {
	Key, Name, Value, Error string
	Previous, Max           int64
}

func newStockLine(variant product, previous int64, value string) stockLine {
	// An expired reservation can return enough stock to exceed the usual
	// entry limit. Staff can keep or reduce that existing quantity.
	return stockLine{
		Key: variant.Key, Name: variant.Name, Previous: previous, Value: value,
		Max: max(previous, sqlite.MaxStockKg),
	}
}

func parseStockForm(form url.Values) ([]stockLine, []sqlite.StockEdit, string) {
	if len(form) != 2*len(products) {
		return nil, nil, invalidStockForm
	}
	lines := make([]stockLine, 0, len(products))
	var edits []sqlite.StockEdit
	var message string
	for _, variant := range products {
		desired, baseline := form[variant.Key], form["previous-"+variant.Key]
		if len(desired) != 1 || len(baseline) != 1 {
			return nil, nil, invalidStockForm
		}
		previous, err := strconv.ParseUint(baseline[0], 10, 63)
		if err != nil {
			return nil, nil, invalidStockForm
		}
		line := newStockLine(variant, int64(previous), desired[0])
		kg, err := strconv.ParseUint(line.Value, 10, 63)
		if err != nil || int64(kg) > line.Max {
			line.Error = fmt.Sprintf("Masukkan kilogram bulat antara 0 dan %d.", line.Max)
			message = "Periksa jumlah yang ditandai. Perubahan Anda belum disimpan."
		} else if kg != previous {
			edits = append(edits, sqlite.StockEdit{
				Variant: catalog.StorageKey(variant.Key), Previous: int64(previous), Desired: int64(kg),
			})
		}
		lines = append(lines, line)
	}
	return lines, edits, message
}

func registerStock(mux *http.ServeMux, store *sqlite.Store, views *template.Template) {
	render := func(w http.ResponseWriter, r *http.Request, status int, lines []stockLine, message string, saved bool) {
		if lines == nil {
			available, err := store.OnlineStock(r.Context())
			if err != nil {
				log.Printf("read online stock: %v", err)
				http.Error(w, "Stok tidak dapat dimuat.", http.StatusInternalServerError)
				return
			}
			for _, variant := range products {
				kg, ok := available[catalog.StorageKey(variant.Key)]
				if !ok {
					log.Printf("missing online stock for %s", variant.Key)
					http.Error(w, "Stok tidak dapat dimuat.", http.StatusInternalServerError)
					return
				}
				lines = append(lines, newStockLine(variant, kg, strconv.FormatInt(kg, 10)))
			}
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if status >= 400 {
			w.Header().Set("HX-Push-Url", "false")
		}
		w.WriteHeader(status)
		if err := views.ExecuteTemplate(w, "stock", struct {
			Lines []stockLine
			Error string
			Saved bool
		}{lines, message, saved}); err != nil {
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
			saved := query.Has("simpan")
			if err != nil || !hasOnlyFields(query, "lang", "simpan") ||
				(saved && (len(query["simpan"]) != 1 || query.Get("simpan") != "1")) {
				render(w, r, http.StatusBadRequest, nil, invalidVariant, false)
				return
			}
			render(w, r, http.StatusOK, nil, "", saved)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 4096)
		if err := r.ParseForm(); err != nil || r.URL.RawQuery != "" {
			render(w, r, http.StatusBadRequest, nil, invalidStockForm, false)
			return
		}
		lines, edits, message := parseStockForm(r.PostForm)
		if message != "" {
			render(w, r, http.StatusBadRequest, lines, message, false)
			return
		}
		if err := store.SaveStock(r.Context(), edits); err != nil {
			if errors.Is(err, sqlite.ErrStockChanged) {
				render(w, r, http.StatusConflict, nil, conflictStockForm, false)
				return
			}
			log.Printf("save online stock: %v", err)
			http.Error(w, "Stok belum bisa disimpan. Periksa jumlah terbaru sebelum mencoba lagi.", http.StatusInternalServerError)
			return
		}
		http.Redirect(w, r, stockSavedPath, http.StatusSeeOther)
	}
	mux.HandleFunc("GET "+stockPath, handle)
	mux.HandleFunc("POST "+stockPath, handle)
}
