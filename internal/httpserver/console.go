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
	CustomerLabel, Fulfillment string
}

type consoleView struct {
	Orders          []consoleOrder
	OrdersReady     bool
	Stock           []prepLine
	TotalActionable int
	PickupCount     int
	ShippingCount   int
	FilteredTotal   int
	TotalStockKg    int64
	TotalStockGrams int64
	LowStockCount   int
	SoldOutCount    int
}

func (c consoleView) TotalStockLabel() string {
	return catalog.FormatGramsEN(c.TotalStockGrams)
}

func readConsole(ctx context.Context, s *sqlite.Store, includePending bool) consoleView {
	return readConsoleFor(ctx, s, includePending, "")
}

func formatConsoleCustomerLabel(guestName string, accountID int64, customerName string) string {
	if accountID > 0 {
		label := fmt.Sprintf("Account #%d", accountID)
		if customerName != "" {
			label += " · " + customerName
		}
		if guestName != "" && guestName != customerName {
			label += " · Recipient: " + guestName
		}
		return label
	}
	if guestName != "" {
		return "Guest · " + guestName
	}
	return "Guest"
}

func readConsoleFor(ctx context.Context, s *sqlite.Store, includePending bool, filter string) (c consoleView) {
	// Stock and orders can each remain useful when the other read fails.
	if available, err := s.OnlineStockGrams(ctx); err == nil {
		for _, variant := range products {
			grams, ok := available[catalog.StorageKey(variant.Key)]
			if !ok {
				c.Stock = nil
				c.TotalStockKg = 0
				c.TotalStockGrams = 0
				c.LowStockCount = 0
				c.SoldOutCount = 0
				break
			}
			c.Stock = append(c.Stock, prepLine{Variant: variant.Key, Kg: grams / 1000, Grams: grams})
			c.TotalStockGrams += grams
			c.TotalStockKg = c.TotalStockGrams / 1000
			if grams == 0 {
				c.SoldOutCount++
			} else if grams <= 5000 {
				c.LowStockCount++
			}
		}
	}

	if err := s.QueryRowContext(ctx, `SELECT
 COUNT(*),
 COALESCE(SUM(CASE WHEN o.method='pickup' THEN 1 ELSE 0 END), 0),
 COALESCE(SUM(CASE WHEN o.method<>'pickup' THEN 1 ELSE 0 END), 0)
 FROM orders o
 WHERE EXISTS(SELECT 1 FROM order_lines l WHERE l.order_id=o.id)
 AND (`+actionableOrder+`)`, includePending).Scan(&c.TotalActionable, &c.PickupCount, &c.ShippingCount); err != nil {
		c.TotalActionable, c.PickupCount, c.ShippingCount = 0, 0, 0
		return
	}
	switch filter {
	case "pickup":
		c.FilteredTotal = c.PickupCount
	case "shipping":
		c.FilteredTotal = c.ShippingCount
	default:
		c.FilteredTotal = c.TotalActionable
	}

	// Limit orders before joining lines so an order always has a complete item summary.
	rows, err := s.QueryContext(ctx, `WITH queue AS (
 SELECT o.id,o.total,o.method,o.status,COALESCE(o.guest_name,'') AS guest_name,COALESCE(o.account_id,0) AS account_id
 FROM orders o
 WHERE EXISTS(SELECT 1 FROM order_lines l WHERE l.order_id=o.id)
 AND (`+actionableOrder+`)
 AND CASE ? WHEN 'pickup' THEN o.method='pickup' WHEN 'shipping' THEN o.method<>'pickup' ELSE 1 END
 ORDER BY o.id LIMIT 5
 )
 SELECT q.id,q.total,q.method,q.status,q.guest_name,q.account_id,COALESCE(a.customer_name,''),COALESCE(f.kind,''),l.variant,l.pack_grams,l.quantity
 FROM queue q
 LEFT JOIN accounts a ON a.id=q.account_id
 LEFT JOIN order_alerts f ON f.order_id=q.id AND f.kind='pickup_ready'
 JOIN order_lines l ON l.order_id=q.id
 ORDER BY q.id,l.variant,l.pack_grams`, includePending, filter)
	if err != nil {
		return
	}
	defer rows.Close()

	var orders []consoleOrder
	for rows.Next() {
		var order consoleOrder
		var line prepLine
		var guestName, customerName string
		var accountID int64
		if err := rows.Scan(&order.ID, &order.Total, &order.Method, &order.Status, &guestName, &accountID, &customerName, &order.Fulfillment, &line.Variant, &line.PackGrams, &line.Quantity); err != nil {
			return
		}
		item := fmt.Sprintf("%s %s", productName(line.Variant), catalog.FormatLineQty(line.PackGrams, line.Quantity))
		if len(orders) > 0 && orders[len(orders)-1].ID == order.ID {
			orders[len(orders)-1].Items += " · " + item
			continue
		}
		order.Items = item
		order.URL = staffOrderURL(order.ID)
		order.CustomerLabel = formatConsoleCustomerLabel(guestName, accountID, customerName)
		orders = append(orders, order)
	}
	if rows.Err() == nil {
		c.Orders = orders
		c.OrdersReady = true
	}
	return
}
