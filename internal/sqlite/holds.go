package sqlite

import (
	"context"
	"database/sql"
)

// ReleaseExpiredOrders returns inventory and retires the corresponding holds in the caller's transaction.
func ReleaseExpiredOrders(ctx context.Context, tx *sql.Tx, now int64) error {
	_, err := tx.ExecContext(ctx, `WITH released AS (
        SELECT l.variant, SUM(l.kg) AS kg FROM order_lines l JOIN orders o ON o.id=l.order_id
        WHERE o.status='pending' AND o.expires_at<=? GROUP BY l.variant
    ) UPDATE online_stock SET kg=online_stock.kg+released.kg FROM released
      WHERE online_stock.variant=released.variant`, now)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, "UPDATE orders SET status='expired' WHERE status='pending' AND expires_at<=?", now)
	return err
}

func (s *Store) ExpireOrders(ctx context.Context, now int64) error {
	tx, err := s.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = ReleaseExpiredOrders(ctx, tx, now); err != nil {
		return err
	}
	return tx.Commit()
}
