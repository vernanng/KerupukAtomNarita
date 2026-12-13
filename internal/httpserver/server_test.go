package httpserver

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"example.com/go-web-app/internal/sqlite"
)

func TestBrowserResponsePolicy(t *testing.T) {
	store, err := sqlite.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	handler, err := New(store)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		url, ancestors, contentType string
	}{
		{"https://narita.example/", "'none'", "text/html"},
		{"https://narita.example/pesan", "'none'", "text/html"},
		{"https://narita.example:18478/masuk", "'none'", "text/html"},
		{"https://127.0.0.1.narita.example:18478/", "'none'", "text/html"},
		{"https://127.0.0.1:18478/", "https://127.0.0.1:*", "text/html"},
		{"http://127.0.0.1:18478/", "http://127.0.0.1:*", "text/html"},
		{"https://narita.example/static/htmx.min.js", "", "javascript"},
		{"https://narita.example/static/brand.css", "", "text/css"},
	} {
		t.Run(tc.url, func(t *testing.T) {
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, httptest.NewRequest("GET", tc.url, nil))
			header := w.Header()
			if w.Code != 200 || header.Get("X-Content-Type-Options") != "nosniff" || !strings.Contains(header.Get("Content-Type"), tc.contentType) {
				t.Fatalf("response status = %d, headers = %v", w.Code, header)
			}
			if tc.ancestors == "" {
				return
			}
			want := "script-src 'self'; object-src 'none'; base-uri 'none'; frame-ancestors " + tc.ancestors
			if header.Get("Content-Security-Policy") != want || header.Get("Referrer-Policy") != "strict-origin" {
				t.Fatalf("response headers = %v, want CSP %q and origin-only referrers", header, want)
			}
		})
	}
}

func TestFavicon(t *testing.T) {
	store, err := sqlite.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	handler, err := New(store)
	if err != nil {
		t.Fatal(err)
	}
	page := httptest.NewRecorder()
	handler.ServeHTTP(page, httptest.NewRequest("GET", "/", nil))
	for _, href := range []string{`href="/favicon.ico"`, `href="/static/narita-mark.svg?v=`} {
		if !strings.Contains(page.Body.String(), href) {
			t.Errorf("missing icon %s", href)
		}
	}
	icon := httptest.NewRecorder()
	handler.ServeHTTP(icon, httptest.NewRequest("GET", "/favicon.ico", nil))
	if icon.Code != 200 || icon.Header().Get("Content-Type") != "image/x-icon" ||
		!bytes.HasPrefix(icon.Body.Bytes(), []byte{0, 0, 1, 0, 3, 0}) {
		t.Fatalf("expected three-image ICO, got %d %v", icon.Code, icon.Header())
	}
}

func TestStorefrontImages(t *testing.T) {
	store, err := sqlite.Open(filepath.Join(t.TempDir(), "store.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	handler, err := New(store)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{
		"sample-bulat", "halal-mark",
		"varian-bulat", "varian-panjang", "varian-warna-warni-panjang", "varian-warna-warni-bulat",
	} {
		t.Run(name, func(t *testing.T) {
			path := "/static/" + name
			image := httptest.NewRecorder()
			handler.ServeHTTP(image, httptest.NewRequest("GET", path+".webp", nil))
			body := image.Body.Bytes()
			if image.Code != 200 || image.Header().Get("Content-Type") != "image/webp" ||
				len(body) < 12 || string(body[:4]) != "RIFF" || string(body[8:12]) != "WEBP" {
				t.Fatalf("%s.webp: expected WebP, got %d %v", path, image.Code, image.Header())
			}
			if strings.HasSuffix(name, "-warna-warni-bulat") {
				legacy := strings.Replace(path, "-warna-warni-bulat", "-warna-warna-bulat", 1)
				alias := httptest.NewRecorder()
				handler.ServeHTTP(alias, httptest.NewRequest("GET", legacy+".webp?v=2", nil))
				if alias.Code != 200 || alias.Header().Get("Content-Type") != "image/webp" ||
					!bytes.Equal(body, alias.Body.Bytes()) {
					t.Fatalf("%s.webp: expected the same WebP, got %d %v", legacy, alias.Code, alias.Header())
				}
				return
			}
		})
	}
	for _, path := range []string{
		"/static/missing.ico", "/static/missing.jpg", "/static/missing.webp", "/static/sample-panjang.jpg",
		"/static/sample-panjang.webp", "/static/sample-warna-warni-bulat.webp", "/static/sample-warna-warni-panjang.webp",
		"/static/home-pack-labelled.webp", "/static/home-pack-labelled-560.webp", "/static/pesan-pack.webp",
		"/static/home-pack-labelled.jpg", "/static/pesan-pack.jpg", "/static/sample-bulat.jpg", "/static/sample-warna-warni-panjang.jpg",
		"/static/sample-lonjong.jpg", "/static/sample-lonjong.webp",
		"/static/sample-longjong.jpg", "/static/sample-longjong.webp",
	} {
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		if w.Code != 404 {
			t.Errorf("%s: got %d, want 404", path, w.Code)
		}
	}
}

func TestVisitorLocation(t *testing.T) {
	store, err := sqlite.Open(filepath.Join(t.TempDir(), "store.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	handler, err := New(store)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		path string
		hx   bool
	}{
		{"/", false}, {"/?lokasi=lengkap", false}, {"/?lokasi=lengkap", true}, {"/", true},
	} {
		req := httptest.NewRequest("GET", tc.path, nil)
		if tc.hx {
			req.Header.Set("HX-Request", "true")
			req.Header.Set("HX-Target", "lokasi")
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)
		page := w.Body.String()
		if w.Code != 200 || !strings.Contains(page, "<!doctype html>") {
			t.Fatalf("unexpected response for %+v: %s", tc, page)
		}
		for _, want := range []string{
			`<address><strong>Kerupuk Atom Narita</strong><br>Jl. Jend. Sudirman<br>RT 004/RW 002, Kelurahan Moro Timur<br>Kecamatan Moro<br>Kabupaten Karimun, Kepulauan Riau 29663</address>`,
			`https://www.google.com/maps?q=QP35%2b5VX%20Moro%2C%20Karimun%2C%20Indonesia&amp;z=16&amp;output=embed`,
			`href="https://maps.app.goo.gl/XA1im9bhXS4HT4hD6?g_st=ic"`,
			`aria-label="Salin kode lokasi QP35&#43;5VX Moro"`,
			`<noscript><strong>QP35&#43;5VX Moro</strong></noscript>`,
			`<div class="copy-status" role="status"></div>`,
		} {
			if !strings.Contains(page, want) {
				t.Errorf("%+v: missing %q", tc, want)
			}
		}
	}
}

func TestStaticCacheValidation(t *testing.T) {
	_, browser := authFixture(t, nil)
	handler := browser().handler
	for _, path := range []string{"/static/htmx.min.js?v=4.0.2", "/static/fonts/inter-4.1.woff2", "/static/varian-bulat.webp?v=4", "/static/sample-bulat.webp"} {
		get := func(tag string) *httptest.ResponseRecorder {
			r := httptest.NewRequest("GET", path, nil)
			r.Header.Set("If-None-Match", tag)
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, r)
			return w
		}
		first := get("")
		tag := fmt.Sprintf(`"%x"`, sha256.Sum256(first.Body.Bytes()))
		if first.Code != 200 || first.Body.Len() == 0 || first.Header().Get("ETag") != tag || first.Header().Get("Cache-Control") != "public, no-cache" {
			t.Fatalf("%s missing full content or validator", path)
		}
		if retry := get(tag); retry.Code != 304 || retry.Body.Len() != 0 || retry.Header().Get("ETag") != tag {
			t.Errorf("%s repeat response %d, %d bytes", path, retry.Code, retry.Body.Len())
		}
		if stale := get(`"older-build"`); stale.Code != 200 || !bytes.Equal(first.Body.Bytes(), stale.Body.Bytes()) {
			t.Errorf("%s stale validator did not get the current file", path)
		}
	}
}

func TestVersionedCompressedAssets(t *testing.T) {
	_, browser := authFixture(t, nil)
	handler := browser().handler
	const originalPath = "/static/warisan.css"
	get := func(method, path, encoding, tag, byteRange string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, nil)
		r.Header.Set("Accept-Encoding", encoding)
		r.Header.Set("If-None-Match", tag)
		if byteRange != "" {
			r.Header.Set("Range", byteRange)
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		return w
	}
	original := get(http.MethodGet, originalPath, "gzip;q=0", "", "")
	tag := original.Header().Get("ETag")
	if original.Code != 200 || len(tag) != 66 || original.Header().Get("Content-Encoding") != "" {
		t.Fatalf("expected original CSS, got %d %v", original.Code, original.Header())
	}
	versionedPath := originalPath + "?v=" + tag[1:17]
	const immutable = "public, max-age=31536000, immutable"
	gzipped := get(http.MethodGet, versionedPath, "br, gzip", tag, "")
	length := strconv.Itoa(gzipped.Body.Len())
	if gzipped.Code != 200 || gzipped.Header().Get("ETag") == tag || gzipped.Header().Get("Cache-Control") != immutable ||
		gzipped.Header().Get("Vary") != "Accept-Encoding" || gzipped.Header().Get("Content-Encoding") != "gzip" ||
		gzipped.Header().Get("Content-Length") != length || !strings.Contains(gzipped.Header().Get("Content-Type"), "text/css") {
		t.Fatalf("incorrect gzip headers: %d %v", gzipped.Code, gzipped.Header())
	}
	reader, err := gzip.NewReader(gzipped.Body)
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	uncompressed, err := io.ReadAll(reader)
	if err != nil || !bytes.Equal(uncompressed, original.Body.Bytes()) {
		t.Fatal("gzip response changed asset bytes")
	}
	retry := get(http.MethodGet, versionedPath, "gzip", gzipped.Header().Get("ETag"), "")
	if retry.Code != 304 || retry.Body.Len() != 0 || retry.Header().Get("Cache-Control") != immutable {
		t.Fatalf("gzip validator returned %d %v", retry.Code, retry.Header())
	}
	head := get(http.MethodHead, versionedPath, "gzip", "", "")
	if head.Code != 200 || head.Body.Len() != 0 || head.Header().Get("Content-Length") != length {
		t.Fatalf("HEAD returned %d %v", head.Code, head.Header())
	}
	partial := get(http.MethodGet, versionedPath, "gzip", "", "bytes=0-4")
	if partial.Code != 206 || partial.Header().Get("Content-Encoding") != "" || !bytes.Equal(partial.Body.Bytes(), original.Body.Bytes()[:5]) {
		t.Fatalf("byte range returned %d %v", partial.Code, partial.Header())
	}
	if unknown := get(http.MethodGet, originalPath+"?v=older-version", "gzip", "", ""); unknown.Header().Get("Cache-Control") != "public, no-cache" {
		t.Fatalf("old version unexpectedly cached: %v", unknown.Header())
	}
}
