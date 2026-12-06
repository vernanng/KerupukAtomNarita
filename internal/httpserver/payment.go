package httpserver

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"strings"
)

const dokuLinkFailure = "Tautan pembayaran belum tersedia. Coba lagi dari pesanan ini."

func dokuLinkUnavailable(w http.ResponseWriter, r *http.Request, id int64) {
	if strings.Contains(r.Header.Get("Accept"), "text/html") {
		http.Redirect(w, r, fmt.Sprintf("/orders/%d?pembayaran=gagal", id), http.StatusSeeOther)
		return
	}
	http.Error(w, dokuLinkFailure, http.StatusBadGateway)
}

// The caller holds the SQLite write transaction throughout the availability check.
func reservePaidLines(ctx context.Context, tx *sql.Tx, id int64) (bool, error) {
	var count, available int
	err := tx.QueryRowContext(ctx, `SELECT COUNT(*),COUNT(CASE WHEN s.kg>=l.kg THEN 1 END) FROM order_lines l LEFT JOIN online_stock s ON s.variant=l.variant WHERE l.order_id=?`, id).Scan(&count, &available)
	if err != nil {
		return false, err
	}
	if count == 0 {
		return false, errors.New("order has no items")
	}
	if available != count {
		return false, nil
	}
	_, err = tx.ExecContext(ctx, `UPDATE online_stock SET kg=online_stock.kg-l.kg FROM order_lines l WHERE l.order_id=? AND online_stock.variant=l.variant`, id)
	return err == nil, err
}
