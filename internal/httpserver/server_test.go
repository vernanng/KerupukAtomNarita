package httpserver

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"

	"example.com/go-web-app/internal/sqlite"
)

func TestSaveAndReopen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "notes.db")
	open := func() *sqlite.Store {
		store, err := sqlite.Open(path)
		if err != nil {
			t.Fatal(err)
		}
		return store
	}
	store := open()
	handler := New(store)
	post := func(body string, hx bool) *httptest.ResponseRecorder {
		req := httptest.NewRequest("POST", "/notes", strings.NewReader(url.Values{"body": {body}}.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		if hx {
			req.Header.Set("HX-Request", "true")
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)
		return w
	}
	if w := post("<idea>", true); w.Code != 200 || strings.TrimSpace(w.Body.String()) != "<li>&lt;idea&gt;</li>" {
		t.Fatal(w)
	}
	if w := post("Second", false); w.Code != http.StatusSeeOther || w.Header().Get("Location") != "/" {
		t.Fatal(w)
	}
	if w := post("  ", true); w.Code != 422 {
		t.Fatal(w)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	store = open()
	defer store.Close()
	handler = New(store)
	for path, want := range map[string]string{"/": "<li>Second</li><li>&lt;idea&gt;</li>", "/static/htmx.min.js": "2.0.4", "/static/site.css": ".empty"} {
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		if w.Code != 200 || !strings.Contains(w.Body.String(), want) {
			t.Errorf("GET %s returned %d or missing expected content", path, w.Code)
		}
	}
}
