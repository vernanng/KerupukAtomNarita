package httpserver

import (
	"bytes"
	"example.com/go-web-app/internal/sqlite"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

func TestStorefrontImages(t *testing.T) {
	store, err := sqlite.Open(filepath.Join(t.TempDir(), "store.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	handler, err := New(store, "")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{
		"home-pack-labelled", "pesan-pack", "sample-bulat", "sample-lonjong", "sample-warna-warni-panjang", "halal-mark",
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
			if name == "halal-mark" {
				return
			}
			alias := httptest.NewRecorder()
			handler.ServeHTTP(alias, httptest.NewRequest("GET", path+".jpg", nil))
			if alias.Code != 200 || alias.Header().Get("Content-Type") != "image/webp" ||
				!bytes.Equal(body, alias.Body.Bytes()) {
				t.Fatalf("%s.jpg: expected the same WebP, got %d %v", path, alias.Code, alias.Header())
			}
		})
	}
	for _, path := range []string{"/static/missing.jpg", "/static/missing.webp"} {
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
	handler, err := New(store, "")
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
		if w.Code != 200 || strings.Contains(page, "<!doctype html>") == tc.hx || strings.Contains(page, "Lihat kode lokasi") {
			t.Fatalf("unexpected response for %+v: %s", tc, page)
		}
		for _, want := range []string{
			`<address><strong>Kerupuk Atom Narita</strong><br>Jl. Jend. Sudirman<br>RT 004/RW 002, Kelurahan Moro Timur<br>Kecamatan Moro<br>Kabupaten Karimun, Kepulauan Riau 29663</address>`,
			`https://www.google.com/maps?q=QP35%2b5VX%20Moro%2C%20Karimun%2C%20Indonesia&amp;z=16&amp;output=embed`,
			`href="https://maps.app.goo.gl/XA1im9bhXS4HT4hD6?g_st=ic"`,
			`aria-label="Salin kode lokasi QP35&#43;5VX Moro" hidden`,
			`<noscript><strong>QP35&#43;5VX Moro</strong></noscript>`,
			`<div class="copy-status" role="status"></div>`,
		} {
			if !strings.Contains(page, want) {
				t.Errorf("%+v: missing %q", tc, want)
			}
		}
	}
}

func TestPesanTestCheckout(t *testing.T) {
	const link = "https://checkout-staging.xendit.co/sessions/ps-test"
	store, err := sqlite.Open(filepath.Join(t.TempDir(), "store.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	handler, err := New(store, link)
	if err != nil {
		t.Fatal(err)
	}
	order := httptest.NewRecorder()
	handler.ServeHTTP(order, httptest.NewRequest("GET", "/pesan", nil))
	if order.Code != 200 || !strings.Contains(order.Body.String(), `src="/static/pesan-pack.webp"`) ||
		!strings.Contains(order.Body.String(), `href="/pesan/keranjang" aria-label="Buka keranjang, 0 kg"`) ||
		!strings.Contains(order.Body.String(), `class="logo" href="/" aria-label="Narita, beranda"`) {
		t.Fatal("missing packaging hero, empty cart link, or homepage logo link")
	}
	for _, tc := range []struct {
		path         string
		status       int
		want, absent string
	}{
		{"/checkout", 200, "Pilih varian", "Buka demo Xendit"},
		{"/pesan/keranjang?bulat=2&lonjong=1", 200, "Rp 240.000", "Buka demo Xendit"},
		{"/pesan/keranjang?bulat=2&lonjong=1", 200, `href="/checkout?bulat=2&amp;lonjong=1"`, `href="/checkout?bulat=2%26lonjong`},
		{"/pesan/keranjang?bulat=2&lonjong=1", 200, `href="/pesan?bulat=2&amp;lonjong=1#order"`, "method=\"post\""},
		{"/pesan?bulat=2&lonjong=1", 200, `aria-label="Buka keranjang, 3 kg"`, "Lanjut Pembayaran"},
		{"/pesan?bulat=2&lonjong=1", 200, `href="/pesan?bulat=3&amp;changed=bulat&amp;lonjong=1#order"`, "Rp 320.000"},
		{"/pesan?bulat=2&lonjong=1", 200, `href="/pesan?bulat=2&amp;changed=lonjong#order"`, "lonjong=0"},
		{"/pesan?bulat=4294967295", 200, `href="/pesan?bulat=4294967294&amp;changed=bulat#order"`, `id="add-bulat"`},
		{"/pesan?bulat=-1&lonjong=1", 400, `href="/pesan/keranjang?lonjong=1" aria-label="Buka keranjang, 1 kg"`, "bulat=-1"},
		{"/pesan/keranjang?bulat=1.5&lonjong=1", 400, "kilogram bulat", "Lanjut Pembayaran"},
		{"/checkout?bulat=2&lonjong=1&total=1", 200, "Rp 240.000", "Rp 1.000"},
		{"/checkout?warna-warni-panjang=1", 200, "Rp 80.000", "/pesan/checkout"},
		{"/pesan/keranjang?bulat=0", 400, "Pilih minimal", "Lanjut Pembayaran"},
		{"/checkout?lonjong=-1", 400, "kilogram bulat", "Buka demo Xendit"},
		{"/checkout?bulat=1.5", 400, "kilogram bulat", "Buka demo Xendit"},
		{"/checkout?bulat=1&bulat=2", 400, "kilogram bulat", "Buka demo Xendit"},
		{"/checkout?bulat=4294967296", 400, "kilogram bulat", "Buka demo Xendit"},
	} {
		result := httptest.NewRecorder()
		handler.ServeHTTP(result, httptest.NewRequest("GET", tc.path, nil))
		body := result.Body.String()
		if result.Code != tc.status || !strings.Contains(body, tc.want) || strings.Contains(body, tc.absent) {
			t.Fatalf("%s: got %d %s", tc.path, result.Code, body)
		}
	}
	req := httptest.NewRequest("GET", "/pesan/checkout", nil)
	req.Header.Set("HX-Request", "true")
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)
	if w.Code != 200 || w.Header().Get("HX-Redirect") != link {
		t.Fatalf("checkout handoff: %d %v", w.Code, w.Header())
	}
	for _, invalid := range []string{"https://checkout.xendit.co/sessions/ps-live", "https://dev.xen.to.example.org/test", "http://dev.xen.to/test"} {
		if _, err := New(nil, invalid); err == nil {
			t.Fatalf("accepted invalid test link %q", invalid)
		}
	}
}
