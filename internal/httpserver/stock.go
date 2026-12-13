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
	invalidStockForm  = "The stock form is incomplete. Enter the quantities and try again."
	conflictStockForm = "Stock changed while this form was open. Your changes were not saved. Check the latest quantities below before trying again."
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
			line.Error = fmt.Sprintf("Enter a whole number of kilograms between 0 and %d.", line.Max)
			message = "Check the highlighted quantities. Your changes were not saved."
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
	render := func(w http.ResponseWriter, r *http.Request, isOwner bool, status int, lines []stockLine, message string, saved bool) {
		if lines == nil {
			available, err := store.OnlineStock(r.Context())
			if err != nil {
				log.Printf("read online stock: %v", err)
				http.Error(w, "Could not load stock.", http.StatusInternalServerError)
				return
			}
			for _, variant := range products {
				kg, ok := available[catalog.StorageKey(variant.Key)]
				if !ok {
					log.Printf("missing online stock for %s", variant.Key)
					http.Error(w, "Could not load stock.", http.StatusInternalServerError)
					return
				}
				lines = append(lines, newStockLine(variant, kg, strconv.FormatInt(kg, 10)))
			}
		}
		var totalKg int64
		for _, line := range lines {
			if kg, err := strconv.ParseInt(line.Value, 10, 64); err == nil && kg >= 0 {
				totalKg += kg
			} else {
				totalKg += line.Previous
			}
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if status >= 400 {
			w.Header().Set("HX-Push-Url", "false")
		}
		view := "stock"
		if wantsFragment(r, "stock", 0) {
			fragmentTarget(w, "konten-utama")
			view = "stock-panel"
		}
		w.WriteHeader(status)
		if err := views.ExecuteTemplate(w, view, struct {
			Lines   []stockLine
			TotalKg int64
			Error   string
			Saved   bool
			IsOwner bool
		}{lines, totalKg, message, saved, isOwner}); err != nil {
			log.Printf("stock template: %v", err)
		}
	}
	handle := func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "private, no-store")
		_, role, ok := currentAccount(store, r)
		if !ok || (role != "staff" && role != "owner") {
			http.Error(w, "Verified owner access is required.", http.StatusForbidden)
			return
		}
		isOwner := role == "owner"
		if r.Method == http.MethodGet || r.Method == http.MethodHead {
			query, err := url.ParseQuery(r.URL.RawQuery)
			saved := query.Has("simpan")
			if err != nil || !hasOnlyFields(query, "lang", "simpan") ||
				(saved && (len(query["simpan"]) != 1 || query.Get("simpan") != "1")) {
				render(w, r, isOwner, http.StatusBadRequest, nil, invalidVariant, false)
				return
			}
			render(w, r, isOwner, http.StatusOK, nil, "", saved)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 4096)
		if err := r.ParseForm(); err != nil || r.URL.RawQuery != "" {
			render(w, r, isOwner, http.StatusBadRequest, nil, invalidStockForm, false)
			return
		}
		lines, edits, message := parseStockForm(r.PostForm)
		if message != "" {
			render(w, r, isOwner, http.StatusBadRequest, lines, message, false)
			return
		}
		if err := store.SaveStock(r.Context(), edits); err != nil {
			if errors.Is(err, sqlite.ErrStockChanged) {
				render(w, r, isOwner, http.StatusConflict, nil, conflictStockForm, false)
				return
			}
			log.Printf("save online stock: %v", err)
			http.Error(w, "Could not save stock. Check the latest quantities before trying again.", http.StatusInternalServerError)
			return
		}
		http.Redirect(w, r, stockSavedPath, http.StatusSeeOther)
	}
	mux.HandleFunc("GET "+stockPath, handle)
	mux.HandleFunc("POST "+stockPath, handle)
}
