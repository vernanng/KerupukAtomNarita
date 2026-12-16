package httpserver

import (
	"errors"
	"fmt"
	"html/template"
	"log"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"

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
	PreviousValue           string
	PreviousLabel           string
	Status                  string
	MaxKgLabel              string
	PreviousGrams, MaxGrams int64
}

func stockStatus(grams int64) string {
	if grams == 0 {
		return "sold-out"
	}
	if grams <= 5000 {
		return "low-stock"
	}
	return "in-stock"
}

func newStockLine(variant product, previousGrams int64, value string) stockLine {
	// An expired reservation can return enough stock to exceed the usual
	// entry limit. Staff can keep or reduce that existing quantity.
	maxGrams := max(previousGrams, sqlite.MaxStockGrams)
	return stockLine{
		Key:           variant.Key,
		Name:          variant.Name,
		Value:         value,
		PreviousValue: catalog.FormatKgDecimalEN(previousGrams),
		PreviousLabel: fmt.Sprintf("%s (%d × 500 g)", catalog.FormatGramsEN(previousGrams), previousGrams/500),
		Status:        stockStatus(previousGrams),
		MaxKgLabel:    catalog.FormatKgDecimalEN(maxGrams),
		PreviousGrams: previousGrams,
		MaxGrams:      maxGrams,
	}
}

// parseStockGrams parses non-negative half-kilogram stock values (e.g. "10", "9.5", "0.5").
func parseStockGrams(raw string) (int64, bool) {
	if raw == "" {
		return 0, false
	}
	wholeStr, fracStr, hasDot := strings.Cut(raw, ".")
	if !hasDot && strings.Contains(raw, ",") {
		wholeStr, fracStr, hasDot = strings.Cut(raw, ",")
	}
	if wholeStr == "" {
		return 0, false
	}
	for i := 0; i < len(wholeStr); i++ {
		if wholeStr[i] < '0' || wholeStr[i] > '9' {
			return 0, false
		}
	}
	whole, err := strconv.ParseUint(wholeStr, 10, 63)
	if err != nil {
		return 0, false
	}
	var fracGrams int64
	if hasDot {
		switch fracStr {
		case "0":
		case "5":
			fracGrams = 500
		default:
			return 0, false
		}
	}
	// The form enforces each row’s entry cap against its previous balance.
	// Leave room for all rows in the displayed total, including returned stock.
	if whole > uint64((math.MaxInt64/int64(len(products))-fracGrams)/1000) {
		return 0, false
	}
	return int64(whole)*1000 + fracGrams, true
}

func parseStockForm(form url.Values) ([]stockLine, []sqlite.StockGramsEdit, string) {
	if len(form) != 2*len(products) {
		return nil, nil, invalidStockForm
	}
	lines := make([]stockLine, 0, len(products))
	var edits []sqlite.StockGramsEdit
	var message string
	for _, variant := range products {
		desired, baseline := form[variant.Key], form["previous-"+variant.Key]
		if len(desired) != 1 || len(baseline) != 1 {
			return nil, nil, invalidStockForm
		}
		previousGrams, ok := parseStockGrams(baseline[0])
		if !ok {
			return nil, nil, invalidStockForm
		}
		line := newStockLine(variant, previousGrams, desired[0])
		grams, ok := parseStockGrams(line.Value)
		if !ok || grams > line.MaxGrams {
			line.Error = fmt.Sprintf("Enter kilograms in 0.5 kg steps between 0 and %s (for example 10 or 10.5).", line.MaxKgLabel)
			message = "Check the highlighted quantities. Your changes were not saved."
		} else if grams != previousGrams {
			edits = append(edits, sqlite.StockGramsEdit{
				Variant: catalog.StorageKey(variant.Key), PreviousGrams: previousGrams, DesiredGrams: grams,
			})
		}
		lines = append(lines, line)
	}
	return lines, edits, message
}

func registerStock(mux *http.ServeMux, store *sqlite.Store, views *template.Template) {
	render := func(w http.ResponseWriter, r *http.Request, isOwner bool, status int, lines []stockLine, message string, saved bool) {
		if lines == nil {
			available, err := store.OnlineStockGrams(r.Context())
			if err != nil {
				log.Printf("read online stock: %v", err)
				http.Error(w, "Could not load stock.", http.StatusInternalServerError)
				return
			}
			for _, variant := range products {
				grams, ok := available[catalog.StorageKey(variant.Key)]
				if !ok {
					log.Printf("missing online stock for %s", variant.Key)
					http.Error(w, "Could not load stock.", http.StatusInternalServerError)
					return
				}
				lines = append(lines, newStockLine(variant, grams, catalog.FormatKgDecimalEN(grams)))
			}
		}
		var totalGrams int64
		for _, line := range lines {
			if grams, ok := parseStockGrams(line.Value); ok && line.Error == "" {
				totalGrams += grams
			} else {
				totalGrams += line.PreviousGrams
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
			Lines      []stockLine
			TotalGrams int64
			TotalLabel string
			Error      string
			Saved      bool
			IsOwner    bool
		}{lines, totalGrams, catalog.FormatKgDecimalEN(totalGrams), message, saved, isOwner}); err != nil {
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
		if err := store.SaveStockGrams(r.Context(), edits); err != nil {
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
