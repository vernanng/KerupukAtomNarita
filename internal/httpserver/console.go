package httpserver

import (
	"context"
	"fmt"

	"example.com/go-web-app/internal/catalog"
	"example.com/go-web-app/internal/sqlite"
)

type consoleOrder struct {
	ID, Total                  int64
	Method, Status, URL, Items string
}

type consoleView struct {
	Orders      []consoleOrder
	OrdersReady bool
	Stock       []prepLine
}

func readConsole(ctx context.Context, s *sqlite.Store, includePending bool) consoleView {
	return readConsoleFor(ctx, s, includePending, "")
}

func readConsoleFor(ctx context.Context, s *sqlite.Store, includePending bool, filter string) (c consoleView) {
	// Stock and orders can each remain useful when the other read fails.
	if available, err := s.OnlineStock(ctx); err == nil {
		for _, variant := range products {
			kg, ok := available[catalog.StorageKey(variant.Key)]
			if !ok {
				c.Stock = nil
				break
			}
			c.Stock = append(c.Stock, prepLine{Variant: variant.Key, Kg: kg})
		}
	}

	// Limit orders before joining lines so an order always has a complete item summary.
	rows, err := s.QueryContext(ctx, `WITH queue AS (
 SELECT o.id,o.total,o.method,o.status FROM orders o
 WHERE EXISTS(SELECT 1 FROM order_lines l WHERE l.order_id=o.id)
 AND (`+actionableOrder+`)
 AND CASE ? WHEN 'pickup' THEN o.method='pickup' WHEN 'shipping' THEN o.method<>'pickup' ELSE 1 END
 ORDER BY o.id LIMIT 5
 )
 SELECT q.id,q.total,q.method,q.status,l.variant,l.kg
 FROM queue q JOIN order_lines l ON l.order_id=q.id
 ORDER BY q.id,l.variant`, includePending, filter)
	if err != nil {
		return
	}
	defer rows.Close()

	var orders []consoleOrder
	for rows.Next() {
		var order consoleOrder
		var line prepLine
		if err := rows.Scan(&order.ID, &order.Total, &order.Method, &order.Status, &line.Variant, &line.Kg); err != nil {
			return
		}
		item := fmt.Sprintf("%s %d kg", productName(line.Variant), line.Kg)
		if len(orders) > 0 && orders[len(orders)-1].ID == order.ID {
			orders[len(orders)-1].Items += " · " + item
			continue
		}
		order.Items = item
		order.URL = staffOrderURL(order.ID)
		orders = append(orders, order)
	}
	if rows.Err() == nil {
		c.Orders = orders
		c.OrdersReady = true
	}
	return
}
