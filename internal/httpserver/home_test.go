package httpserver

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"example.com/go-web-app/internal/sqlite"
)

func TestHomepageCartAndCheckout(t *testing.T) {
	store, err := sqlite.Open(filepath.Join(t.TempDir(), "home.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	session := strings.Repeat("a", 64)
	if _, err := store.Exec(`INSERT INTO accounts(id,phone) VALUES (1,'62811111111');
		UPDATE online_stock SET kg=20`); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Exec("INSERT INTO sessions(token_hash,account_id,expires_at) VALUES (?,1,unixepoch()+3600)", hash(session)); err != nil {
		t.Fatal(err)
	}
	handler, err := New(store, "")
	if err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		path   string
		status int
		want   []string
		absent string
	}{
		{"/", 200, []string{`href="/?review=1"`, `sample-lonjong.webp`, `21410025678310823`, `class="wrap" id="top"`,
			`class="hero-address"><strong>Kerupuk Atom Narita</strong><br>Jl. Jend. Sudirman, RT 004/RW 002, Kelurahan Moro Timur<br>Kecamatan Moro, Kabupaten Karimun, Kepulauan Riau 29663`}, `Lanjut Pembayaran`},
		{"/?bulat=2&lonjong=1", 200, []string{`href="/?bulat=2&amp;lonjong=1&amp;review=1"`, `Buka keranjang, 3 kg`, "Rp 160.000", "Rp 240.000",
			`href="/?bulat=3&amp;changed=bulat&amp;lonjong=1#order"`, `href="/?bulat=2&amp;changed=lonjong#order"`,
			`class="logo" href="#top" aria-label="Narita, kembali ke atas"`}, `>Lonjong<`},
		{"/?bulat=2&lonjong=1&review=1", 200, []string{`href="/checkout?bulat=2&amp;lonjong=1"`, "Panjang", "Rp 240.000"}, `id="order"`},
		{"/?review=1", 200, []string{"Keranjang masih kosong", `href="/#order" data-return-to-picker>Pilih varian`}, "Lanjut Pembayaran"},
		{"/?bulat=-1&lonjong=1", 400, []string{"kilogram bulat", "Buka keranjang, 1 kg", "Rp 80.000"}, `id="home-receipt"`},
		{"/?bulat=1&bulat=2&lonjong=1&review=1", 400, []string{"kilogram bulat", `href="/?lonjong=1#order" data-return-to-picker>Pilih varian`}, "Lanjut Pembayaran"},
		{"/?bulat=%zz&lonjong=1", 400, []string{"kilogram bulat", "Buka keranjang, 1 kg"}, `id="home-receipt"`},
		{"/?bulat=4294967295", 200, []string{`id="minus-bulat"`}, `id="add-bulat"`},
		{"/checkout?bulat=2&lonjong=1", 200, []string{"Panjang", "Rp 240.000", "Masuk untuk memesan"}, `name="method"`},
	} {
		t.Run(tc.path, func(t *testing.T) {
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, tc.path, nil))
			body := w.Body.String()
			if w.Code != tc.status || strings.Contains(body, tc.absent) {
				t.Fatalf("unexpected page (HTTP %d): %s", w.Code, body)
			}
			for _, want := range tc.want {
				if !strings.Contains(body, want) {
					t.Errorf("missing %q", want)
				}
			}
		})
	}

	signedIn := func(method, path, form string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, strings.NewReader(form))
		r.AddCookie(&http.Cookie{Name: sessionCookie, Value: session})
		if method == http.MethodPost {
			r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		return w
	}
	for _, sessionToken := range []string{"", session} {
		request := httptest.NewRequest(http.MethodGet, "/", nil)
		if sessionToken != "" {
			request.AddCookie(&http.Cookie{Name: sessionCookie, Value: sessionToken})
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, request)
		_, footer, found := strings.Cut(w.Body.String(), `<footer id="alamat">`)
		footer, _, closed := strings.Cut(footer, `</footer>`)
		if w.Code != http.StatusOK || !found || !closed {
			t.Fatalf("missing homepage footer (signed in: %t, HTTP %d)", sessionToken != "", w.Code)
		}
		for _, removed := range []string{"<nav", `href="/pesan"`, `href="/masuk"`, `href="/orders"`} {
			if strings.Contains(footer, removed) {
				t.Errorf("homepage footer contains %q (signed in: %t)", removed, sessionToken != "")
			}
		}
	}
	w := signedIn(http.MethodGet, "/checkout?bulat=2&lonjong=1", "")
	if w.Code != 200 || !strings.Contains(w.Body.String(), `action="/checkout/quotes"`) ||
		!strings.Contains(w.Body.String(), `name="bulat" value="2"`) || !strings.Contains(w.Body.String(), `name="lonjong" value="1"`) {
		t.Fatalf("signed-in checkout lost quantities: %s", w.Body.String())
	}

	var orders, quotes, stock int
	if err := store.QueryRow(`SELECT (SELECT count(*) FROM orders), (SELECT count(*) FROM delivery_quotes),
		(SELECT sum(kg) FROM online_stock)`).Scan(&orders, &quotes, &stock); err != nil || orders != 0 || quotes != 0 || stock != 60 {
		t.Fatalf("cart GETs changed the store: orders=%d quotes=%d stock=%d err=%v", orders, quotes, stock, err)
	}
	w = signedIn(http.MethodPost, "/checkout/quotes", "bulat=2&lonjong=1&method=pickup")
	if w.Code != http.StatusSeeOther {
		t.Fatalf("pickup quote: HTTP %d %s", w.Code, w.Body.String())
	}
	var cart string
	var kg, subtotal, shipping int
	if err := store.QueryRow("SELECT cart,total_kg,subtotal,shipping_fee FROM delivery_quotes").
		Scan(&cart, &kg, &subtotal, &shipping); err != nil || cart != "bulat=2&lonjong=1" || kg != 3 ||
		subtotal != (2+1)*80_000 || shipping != 0 {
		t.Fatalf("persisted quote: cart=%q kg=%d subtotal=%d shipping=%d err=%v", cart, kg, subtotal, shipping, err)
	}
}
