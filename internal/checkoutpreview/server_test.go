package checkoutpreview

import (
	"example.com/go-web-app/internal/checkout"
	"example.com/go-web-app/internal/sqlite"
	"html"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

func TestVisitorLocation(t *testing.T) {
	store, err := sqlite.Open(filepath.Join(t.TempDir(), "store.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	handler := New(store, checkout.Config{})
	for _, tc := range []struct {
		path, target string
		full, code   bool
	}{
		{"/", "", true, false},
		{"/?lokasi=lengkap", "", true, true},
		{"/?lokasi=lengkap", "section#lokasi", false, true},
		{"/", "section#lokasi", false, false},
		{"/?lokasi=lengkap", "lokasi", false, true},
		{"/?lokasi=lengkap", "main#utama", true, true},
	} {
		req := httptest.NewRequest("GET", tc.path, nil)
		if tc.target != "" {
			req.Header.Set("HX-Request", "true")
			req.Header.Set("HX-Target", tc.target)
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)
		page := html.UnescapeString(w.Body.String())
		if w.Code != 200 || !strings.Contains(page, "Jl. Jend. Sudirman, Moro") || strings.Contains(page, "<!doctype html>") != tc.full || strings.Contains(page, "QP35+5VX") != tc.code {
			t.Fatalf("unexpected response for %+v: %s", tc, page)
		}
		if tc.full && (!strings.Contains(page, "Kerupuk Atom Narita") || !strings.Contains(page, "https://maps.app.goo.gl/XA1im9bhXS4HT4hD6?g_st=ic")) {
			t.Fatal("missing business identity or map link")
		}
	}
}
