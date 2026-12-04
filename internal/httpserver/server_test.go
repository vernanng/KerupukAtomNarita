package httpserver

import (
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
	handler, err := New(store, "")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		path           string
		hx, full, code bool
	}{
		{"/", false, true, false}, {"/?lokasi=lengkap", false, true, true}, {"/?lokasi=lengkap", true, false, true}, {"/", true, false, false},
	} {
		req := httptest.NewRequest("GET", tc.path, nil)
		if tc.hx {
			req.Header.Set("HX-Request", "true")
			req.Header.Set("HX-Target", "lokasi")
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)
		page := html.UnescapeString(w.Body.String())
		if w.Code != 200 || !strings.Contains(page, "Jl. Jend. Sudirman, Moro") || strings.Contains(page, "<!doctype html>") != tc.full ||
			!strings.Contains(page, "QP35+5VX") || strings.Contains(page, "<details open>") != tc.code {
			t.Fatalf("unexpected response for %+v: %s", tc, page)
		}
		if tc.full && (!strings.Contains(page, "Kerupuk Atom Narita") || !strings.Contains(page, "https://maps.app.goo.gl/XA1im9bhXS4HT4hD6?g_st=ic")) {
			t.Fatal("missing business identity or map link")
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
	page := httptest.NewRecorder()
	handler.ServeHTTP(page, httptest.NewRequest("GET", "/", nil))
	if !strings.Contains(page.Body.String(), `href="/pesan"`) {
		t.Fatal("missing order link")
	}
	order := httptest.NewRecorder()
	handler.ServeHTTP(order, httptest.NewRequest("GET", "/pesan", nil))
	if order.Code != 200 || !strings.Contains(order.Body.String(), `src="/static/pesan-pack.jpg"`) ||
		!strings.Contains(order.Body.String(), `href="/pesan/keranjang" aria-label="Buka keranjang, 0 kg"`) {
		t.Fatal("missing packaging hero or empty cart link")
	}
	for _, tc := range []struct {
		path         string
		status       int
		want, absent string
	}{
		{"/checkout", 200, "Pilih varian", "Buka demo Xendit"},
		{"/pesan/keranjang?bulat=2&lonjong=1", 200, "Rp 240.000", "Buka demo Xendit"},
		{"/pesan/keranjang?bulat=2&lonjong=1", 200, `href="/checkout?bulat=2&amp;lonjong=1"`, "%26lonjong"},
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
