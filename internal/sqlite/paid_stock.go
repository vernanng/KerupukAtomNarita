package sqlite

import (
	"context"
	"database/sql"
	"errors"
)

// AllocateLatePaidStock completes an order whose customer chose to wait. It
// returns false without saving changes if the order is ineligible or stock is short.
func (s *Store) AllocateLatePaidStock(ctx context.Context, id, now int64) (bool, error) {
	tx, err := s.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	if err = ReleaseExpiredOrders(ctx, tx, now); err != nil {
		return false, err
	}
	result, err := tx.ExecContext(ctx, `UPDATE orders SET status='paid' WHERE id=? AND status='late_paid'
		AND EXISTS(SELECT 1 FROM payment_resolutions WHERE order_id=orders.id AND choice='wait')`, id)
	if err != nil {
		return false, err
	}
	n, err := result.RowsAffected()
	if err != nil || n != 1 {
		return false, err
	}
	reserved, err := ReservePaidLines(ctx, tx, id)
	if err != nil || !reserved {
		return false, err
	}
	err = tx.Commit()
	return err == nil, err
}

// ReservePaidLines checks and deducts all order lines in the caller's SQLite
// write transaction. If any line is short it returns false without deducting stock.
func ReservePaidLines(ctx context.Context, tx *sql.Tx, id int64) (bool, error) {
	var count, available int
	err := tx.QueryRowContext(ctx, `WITH needed AS (
		SELECT variant, SUM(quantity * pack_grams) AS grams FROM order_lines WHERE order_id=? GROUP BY variant
	) SELECT COUNT(*), COUNT(CASE WHEN s.grams>=n.grams THEN 1 END)
	FROM needed n LEFT JOIN online_stock s ON s.variant=n.variant`, id).Scan(&count, &available)
	if err != nil {
		return false, err
	}
	if count == 0 {
		return false, errors.New("order has no items")
	}
	if available != count {
		return false, nil
	}
	_, err = tx.ExecContext(ctx, `WITH needed AS (
		SELECT variant, SUM(quantity * pack_grams) AS grams FROM order_lines WHERE order_id=? GROUP BY variant
	) UPDATE online_stock SET grams=online_stock.grams-needed.grams, kg=(online_stock.grams-needed.grams)/1000
	FROM needed WHERE online_stock.variant=needed.variant`, id)
	return err == nil, err
}
