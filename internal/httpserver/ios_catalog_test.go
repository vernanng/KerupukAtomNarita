package httpserver

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
)

func TestIOSCatalog(t *testing.T) {
	store, _ := staffFixture(t)
	t.Setenv("NARITA_APPLE_TEAM_ID", "A123456789")
	t.Setenv("NARITA_APPLE_BUNDLE_ID", "com.example.test")
	mux := http.NewServeMux()
	registerIOSCatalog(mux, store, false, func(*http.Request) []string { return []string{"email"} })
	get := func(path string, status int) string {
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		if w.Code != status || !json.Valid(w.Body.Bytes()) {
			t.Fatalf("%s: %d %s", path, w.Code, w.Body.String())
		}
		return w.Body.String()
	}
	const associationPath = "/.well-known/apple-app-site-association"
	var association struct {
		AppLinks struct {
			Details []struct {
				AppIDs     []string
				Components []map[string]string
			}
		}
		WebCredentials struct{ Apps []string }
	}
	appIDs := []string{"A123456789.com.example.test"}
	if err := json.Unmarshal([]byte(get(associationPath, 200)), &association); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(association.WebCredentials.Apps, appIDs) ||
		len(association.AppLinks.Details) != 1 ||
		!slices.Equal(association.AppLinks.Details[0].AppIDs, appIDs) {
		t.Fatalf("unexpected association: %+v", association)
	}
	components := association.AppLinks.Details[0].Components
	if len(components) != 3 || components[0]["/"] != "/orders/*/terima-kasih/*" ||
		components[1]["/"] != "/produk/*" || components[2]["/"] != "/orders/*" {
		t.Fatalf("unexpected universal links: %+v", components)
	}

	for _, setting := range []string{"NARITA_APPLE_TEAM_ID", "NARITA_APPLE_BUNDLE_ID"} {
		t.Run("missing "+setting, func(t *testing.T) {
			t.Setenv(setting, "")
			mux := http.NewServeMux()
			registerIOSCatalog(mux, store, false, nil)
			w := httptest.NewRecorder()
			mux.ServeHTTP(w, httptest.NewRequest(http.MethodGet, associationPath, nil))
			if w.Code != http.StatusNotFound {
				t.Fatalf("unexpected status: %d", w.Code)
			}
		})
	}

	for path, part := range map[string]string{"/api/v1/bootstrap": `"email":true`, "/api/v1/blog": "markdown"} {
		if !strings.Contains(get(path, 200), part) {
			t.Error(path)
		}
	}
	accessExec(t, store, "UPDATE online_stock SET grams=CASE WHEN variant='warna-warna-bulat' THEN 500 ELSE 0 END")
	raw := get("/api/v1/products", 200)
	var items []map[string]any
	if err := json.Unmarshal([]byte(raw), &items); err != nil || len(items) != 2*len(products) {
		t.Fatal(raw)
	}
	for _, item := range items {
		if len(item) != 12 || item["in_stock"] != (item["cart_key"] == "warna-warni-bulat-500g") || item["price_per_kg"] != float64(pricePerKg) {
			t.Fatal(item)
		}
	}
	accessExec(t, store, "ALTER TABLE online_stock RENAME TO hidden_stock")
	get("/api/v1/products", 503)
}
