package httpserver

import (
	"context"

	"example.com/go-web-app/internal/catalog"
	"example.com/go-web-app/internal/sqlite"
)

type consoleOrder struct {
	ID, Total           int64
	Method, Status, URL string
}

type consoleView struct {
	Orders      []consoleOrder
	OrdersReady bool
	Stock       []prepLine
}

func readConsole(ctx context.Context, s *sqlite.Store, includePending bool) (c consoleView) {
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
	rows, err := s.QueryContext(ctx, `SELECT o.id,o.total,o.method,o.status FROM orders o
 WHERE EXISTS(SELECT 1 FROM order_lines l WHERE l.order_id=o.id)
 AND (`+actionableOrder+`) ORDER BY o.id LIMIT 5`, includePending)
	if err != nil {
		return
	}
	defer rows.Close()
	for rows.Next() {
		var order consoleOrder
		if err := rows.Scan(&order.ID, &order.Total, &order.Method, &order.Status); err != nil {
			return
		}
		order.URL = staffOrderURL(order.ID)
		c.Orders = append(c.Orders, order)
	}
	c.OrdersReady = rows.Err() == nil
	return
}
