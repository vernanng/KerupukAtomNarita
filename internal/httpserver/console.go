package httpserver

import (
	"context"
	"example.com/go-web-app/internal/sqlite"
)

type consoleBon struct {
	ID   int64
	Name string
}
type consoleView struct {
	Ready                                      bool
	Orders, Bon, Delivery, Today, Sales, Stock int64
	Requests                                   []consoleBon
}

func readConsole(ctx context.Context, s *sqlite.Store) (c consoleView) {
	tx, err := s.BeginTx(ctx, nil)
	if err != nil {
		return
	}
	defer tx.Rollback()
	err = tx.QueryRowContext(ctx, `SELECT
 (SELECT count(*) FROM orders o WHERE (status='late_paid' OR status='pickup_unpaid' OR (status='paid' AND payment_method='online')) AND NOT EXISTS(SELECT 1 FROM order_alerts a WHERE a.order_id=o.id AND a.kind IN ('pickup_ready','dispatched'))),
 (SELECT count(*) FROM bon_pickups WHERE state='requested'),
 (SELECT count(*) FROM orders o WHERE method='moro' AND status='paid' AND NOT EXISTS(SELECT 1 FROM order_alerts a WHERE a.order_id=o.id AND a.kind='dispatched')),
 count(*),coalesce(sum(CASE WHEN status='paid' THEN subtotal ELSE 0 END),0),(SELECT coalesce(sum(kg),0) FROM online_stock)
 FROM orders WHERE date(created_at,'unixepoch','+7 hours')=date('now','+7 hours')`).Scan(&c.Orders, &c.Bon, &c.Delivery, &c.Today, &c.Sales, &c.Stock)
	if err != nil {
		return
	}
	rows, err := tx.QueryContext(ctx, `SELECT p.id,coalesce(nullif(a.customer_name,''),'Account #'||a.id) FROM bon_pickups p JOIN accounts a ON a.id=p.account_id WHERE state='requested' ORDER BY p.created_at,p.id LIMIT 3`)
	if err != nil {
		return
	}
	defer rows.Close()
	for rows.Next() {
		var b consoleBon
		if rows.Scan(&b.ID, &b.Name) != nil {
			return
		}
		c.Requests = append(c.Requests, b)
	}
	c.Ready = rows.Err() == nil
	return
}
