package httpserver

import (
	"context"
	"example.com/go-web-app/internal/sqlite"
)

type consoleView struct {
	Ready                                 bool
	Orders, Delivery, Today, Sales, Stock int64
}

func readConsole(ctx context.Context, s *sqlite.Store, includePending bool) (c consoleView) {
	err := s.QueryRowContext(ctx, `SELECT
 (SELECT count(*) FROM orders o WHERE EXISTS(SELECT 1 FROM order_lines l WHERE l.order_id=o.id)
    AND (`+actionableOrder+`)),
 (SELECT count(*) FROM orders o WHERE method='moro' AND status='paid' AND NOT EXISTS(SELECT 1 FROM order_alerts a WHERE a.order_id=o.id AND a.kind='dispatched')),
 count(*),coalesce(sum(CASE WHEN status='paid' THEN subtotal ELSE 0 END),0),(SELECT coalesce(sum(kg),0) FROM online_stock)
 FROM orders WHERE date(created_at,'unixepoch','+7 hours')=date('now','+7 hours')`, includePending).Scan(&c.Orders, &c.Delivery, &c.Today, &c.Sales, &c.Stock)
	c.Ready = err == nil
	return
}
