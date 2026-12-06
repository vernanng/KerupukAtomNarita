package httpserver

import (
	"context"
	"html/template"
	"net/http"

	"example.com/go-web-app/internal/sqlite"
)

func canManageDelivery(ctx context.Context, store *sqlite.Store, actor int64, role string) (bool, error) {
	if role == "owner" {
		return true, nil
	}
	if role != "staff" {
		return false, nil
	}
	var delegated bool
	err := store.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM moro_delivery_delegates WHERE account_id=?)", actor).Scan(&delegated)
	return delegated, err
}

func registerLoyalty(mux *http.ServeMux, store *sqlite.Store, views *template.Template) {
	mux.HandleFunc("/staff/delivery", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		actor, role, ok := currentAccount(store, r)
		allowed, err := canManageDelivery(r.Context(), store, actor, role)
		if err != nil {
			http.Error(w, "Izin belum tersedia.", 500)
			return
		}
		if !ok || !allowed {
			http.Error(w, "Akses terbatas.", 403)
			return
		}
		if r.Method == http.MethodGet || r.Method == http.MethodHead {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			views.ExecuteTemplate(w, "staff-delivery", nil)
			return
		}
		if r.Method != http.MethodPost {
			w.Header().Set("Allow", "GET, HEAD, POST")
			http.Error(w, "Metode tidak tersedia.", 405)
			return
		}
		http.Error(w, "Antar gratis di Moro sekarang mengikuti berat pesanan. Persetujuan akun sudah ditutup.", http.StatusGone)
	})
}
