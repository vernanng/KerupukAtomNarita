package httpserver

import (
	"context"
	"database/sql"
	"errors"
	"net/url"

	"example.com/go-web-app/internal/catalog"
	"example.com/go-web-app/internal/sqlite"
)

type shortStock struct {
	Names []string
	Cart  cart
}

func (s *shortStock) Error() string { return "stock unavailable" }

func reserveQuote(ctx context.Context, store *sqlite.Store, account int64, key string, now int64) (int64, error) {
	tx, err := store.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	// Acquire the write lock before checking stock or looking up an idempotency key.
	if err = sqlite.ReleaseExpiredOrders(ctx, tx, now); err != nil {
		return 0, err
	}
	var order int64
	err = tx.QueryRowContext(ctx, "SELECT id FROM orders WHERE account_id=? AND request_key=?", account, key).Scan(&order)
	if err == nil {
		return order, tx.Commit()
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return 0, err
	}
	var qs, method, address string
	var contact sql.NullString
	var subtotal, fee, kg int64
	err = tx.QueryRowContext(ctx, `SELECT cart,method,address,subtotal,shipping_fee,total_kg,contact_phone
        FROM delivery_quotes WHERE account_id=? AND id=? AND created_at>=?`, account, key, now-int64(quoteLifetime.Seconds())).Scan(&qs, &method, &address, &subtotal, &fee, &kg, &contact)
	if err != nil {
		return 0, err
	}
	values, err := url.ParseQuery(qs)
	if err != nil {
		return 0, err
	}
	c := readCart(values)
	if c.Error != "" || c.Total != subtotal || c.Weight != kg {
		return 0, errors.New("quote invalid")
	}
	shortage := shortStock{Cart: c}
	for _, line := range c.Lines {
		if line.Kg == 0 {
			continue
		}
		result, err := tx.ExecContext(ctx, "UPDATE online_stock SET kg=kg-? WHERE variant=? AND kg>=?", line.Kg, catalog.StorageKey(line.Key), line.Kg)
		if err != nil {
			return 0, err
		}
		affected, err := result.RowsAffected()
		if err != nil {
			return 0, err
		}
		if affected == 0 {
			shortage.Names = append(shortage.Names, line.Name)
		}
	}
	if len(shortage.Names) > 0 {
		return 0, &shortage
	}
	result, err := tx.ExecContext(ctx, `INSERT INTO orders(account_id,method,address,subtotal,shipping_fee,total,total_kg,created_at,expires_at,request_key,contact_phone)
        VALUES(?,?,?,?,?,?,?,?,?,?,?)`, account, method, address, subtotal, fee, subtotal+fee, kg, now, now+900, key, contact)
	if err != nil {
		return 0, err
	}
	order, err = result.LastInsertId()
	if err != nil {
		return 0, err
	}
	for _, line := range c.Lines {
		if line.Kg > 0 {
			if _, err = tx.ExecContext(ctx, "INSERT INTO order_lines(order_id,variant,kg,unit_price) VALUES(?,?,?,?)", order, catalog.StorageKey(line.Key), line.Kg, pricePerKg); err != nil {
				return 0, err
			}
		}
	}
	return order, tx.Commit()
}
