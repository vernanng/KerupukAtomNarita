package httpserver

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestHTMXFragments(t *testing.T) {
	store, browser := authFixture(t, nil)
	guest, customer, owner := browser(), browser(), browser()
	legacySession(t, store, customer, 2, "customer")
	legacySession(t, store, owner, 1, "staff")
	grantOwnerFixture(t, store, 1, owner.cookies[sessionCookie].Value)
	accessExec(t, store, "UPDATE online_stock SET kg=50")
	for _, tc := range []struct {
		name, path, account, id string
		b                       *authBrowser
	}{
		{"shop", "/pesan?bulat=1", "0", "konten-utama", guest},
		{"cart", "/pesan/keranjang?bulat=1", "2", "konten-utama", customer},
		{"stock", "/admin/stok?simpan=1", "", "konten-utama", owner},
		{"owner-orders", "/admin?view=pickup", "1", "owner-orders", owner},
		{"customer-orders", "/masuk?view=unpaid", "2", "customer-orders", customer},
	} {
		t.Run(tc.name, func(t *testing.T) {
			full := tc.b.request("GET", tc.path, nil)
			accessCode(t, full, 200, "<!doctype html>")
			req := httptest.NewRequest("GET", testOrigin+tc.path, nil)
			for _, cookie := range tc.b.cookies {
				req.AddCookie(cookie)
			}
			get := func() *httptest.ResponseRecorder {
				w := httptest.NewRecorder()
				tc.b.handler.ServeHTTP(w, req.Clone(req.Context()))
				return w
			}
			req.Header.Set("HX-Request", "true")
			accessCode(t, get(), 200, "<!doctype html>")
			req.Header.Set("Narita-Fragment", tc.name)
			req.Header.Set("Narita-Account", tc.account)
			part := get()
			accessCode(t, part, 200, `id="`+tc.id+`"`)
			if !strings.Contains(full.Body.String(), part.Body.String()) || part.Body.Len() >= full.Body.Len() ||
				!strings.Contains(part.Header().Get("Cache-Control"), "no-store") ||
				part.Header().Get("HX-Retarget") != "#"+tc.id || part.Header().Get("HX-Reselect") != "#"+tc.id ||
				!strings.HasPrefix(part.Header().Get("HX-Reswap"), "outerHTML") {
				t.Fatalf("invalid fragment (%d vs %d bytes)", part.Body.Len(), full.Body.Len())
			}
			req.Header.Set("HX-History-Restore-Request", "true")
			accessCode(t, get(), 200, "<!doctype html>")
			req.Header.Del("HX-History-Restore-Request")
			if tc.account != "" {
				req.Header.Set("Narita-Account", "999")
				accessCode(t, get(), 200, "<!doctype html>")
			}
			req.Header.Del("HX-Request")
			req.Header.Set("Narita-Account", tc.account)
			accessCode(t, get(), 200, "<!doctype html>")
		})
	}
	// A stale stock submission returns the latest baseline, never a success message.
	old := [4]string{"40", "40", "40", "40"}
	req := httptest.NewRequest("POST", testOrigin+stockPath, strings.NewReader(stockForm(old, [4]string{"41", "40", "40", "40"}).Encode()))
	req.Header.Set("Origin", testOrigin)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("HX-Request", "true")
	req.Header.Set("Narita-Fragment", "stock")
	req.AddCookie(owner.cookies[sessionCookie])
	w := httptest.NewRecorder()
	owner.handler.ServeHTTP(w, req)
	accessCode(t, w, http.StatusConflict, conflictStockForm)
	if w.Header().Get("HX-Push-Url") != "false" || w.Header().Get("HX-Retarget") != "#konten-utama" {
		t.Fatal("invalid conflict response")
	}
	var kg int
	if err := store.QueryRow("SELECT kg FROM online_stock WHERE variant='bulat'").Scan(&kg); err != nil || kg != 50 {
		t.Fatalf("stock %d, %v", kg, err)
	}
	denied := httptest.NewRecorder()
	req = httptest.NewRequest("GET", testOrigin+stockPath, nil)
	req.Header.Set("HX-Request", "true")
	req.Header.Set("Narita-Fragment", "stock")
	req.AddCookie(customer.cookies[sessionCookie])
	customer.handler.ServeHTTP(denied, req)
	accessCode(t, denied, http.StatusForbidden, "")
}
