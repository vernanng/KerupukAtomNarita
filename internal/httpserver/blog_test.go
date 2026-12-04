package httpserver

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"example.com/go-web-app/internal/sqlite"
)

func TestKerupukAtomBlogArticle(t *testing.T) {
	store, err := sqlite.Open(filepath.Join(t.TempDir(), "blog.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	handler, err := New(store, "")
	if err != nil {
		t.Fatal(err)
	}

	const article = "/blog/asal-usul-kerupuk-atom"
	const cart = "?bulat=2&lonjong=1"
	for _, tc := range []struct {
		path string
		code int
		want []string
	}{
		{"/blog" + cart, http.StatusOK, []string{
			`href="` + article + `?bulat=2&amp;lonjong=1"`, "Resep turun-temurun",
		}},
		{article, http.StatusOK, []string{
			`<html lang="id">`, `<h1>Dari mana asal kerupuk atom?</h1>`,
			`href="https://dinaspariwisata.natunakab.go.id/`, `href="https://www.bintankab.go.id/`,
			`href="https://webarchive.batam.go.id/`, `href="/blog">Kembali ke Blog Narita`,
		}},
		{article + cart, http.StatusOK, []string{
			`href="/blog?bulat=2&amp;lonjong=1">Kembali ke Blog Narita`,
			`href="/pesan?bulat=2&amp;lonjong=1"`,
		}},
		{"/blog/cerita-yang-tidak-ada", http.StatusNotFound, nil},
	} {
		t.Run(tc.path, func(t *testing.T) {
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, tc.path, nil))
			if response.Code != tc.code {
				t.Fatalf("GET %s returned %d; want %d", tc.path, response.Code, tc.code)
			}
			for _, want := range tc.want {
				if !strings.Contains(response.Body.String(), want) {
					t.Errorf("GET %s is missing %q", tc.path, want)
				}
			}
		})
	}
}
