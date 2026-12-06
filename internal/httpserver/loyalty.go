package httpserver

import (
	"context"
	"database/sql"
	"errors"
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
		canDelegate := role == "owner" && store.AdminEmail() == ""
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
			views.ExecuteTemplate(w, "staff-delivery", struct{ CanDelegate, Saved bool }{canDelegate, r.URL.Query().Get("saved") == "1"})
			return
		}
		if r.Method != http.MethodPost {
			w.Header().Set("Allow", "GET, HEAD, POST")
			http.Error(w, "Metode tidak tersedia.", 405)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 2048)
		if err := r.ParseForm(); err != nil {
			http.Error(w, "Formulir tidak valid.", 400)
			return
		}
		action := r.PostForm.Get("action")
		targetRole := "customer"
		if action != "approve" {
			if !canDelegate {
				http.Error(w, "Hanya pemilik yang dapat mengubah izin staf.", 403)
				return
			}
			if action != "grant" && action != "revoke" {
				http.Error(w, "Pilihan tidak valid.", 400)
				return
			}
			targetRole = "staff"
		}
		tx, err := store.BeginTx(r.Context(), nil)
		if err != nil {
			http.Error(w, "Perubahan belum disimpan.", 500)
			return
		}
		defer tx.Rollback()
		target, err := findAccount(r.Context(), tx, r.PostForm.Get("account_id"), r.PostForm.Get("phone"), targetRole)
		if errors.Is(err, sql.ErrNoRows) {
			http.Error(w, "Akun dengan peran tersebut belum ditemukan.", 404)
			return
		}
		if err != nil {
			http.Error(w, "Perubahan belum disimpan.", 500)
			return
		}
		switch action {
		case "approve":
			_, err = tx.ExecContext(r.Context(), `INSERT OR IGNORE INTO moro_delivery_eligibility
            SELECT ? WHERE EXISTS(SELECT 1 FROM account_access_roles a WHERE a.id=? AND (a.role='owner' OR
            (a.role='staff' AND EXISTS(SELECT 1 FROM moro_delivery_delegates d WHERE d.account_id=a.id))))`, target, actor)
		case "grant":
			_, err = tx.ExecContext(r.Context(), "INSERT OR IGNORE INTO moro_delivery_delegates VALUES(?)", target)
		case "revoke":
			_, err = tx.ExecContext(r.Context(), "DELETE FROM moro_delivery_delegates WHERE account_id=?", target)
		}
		if err != nil || tx.Commit() != nil {
			http.Error(w, "Perubahan belum disimpan.", 500)
			return
		}
		http.Redirect(w, r, "/staff/delivery?saved=1", http.StatusSeeOther)
	})
}
