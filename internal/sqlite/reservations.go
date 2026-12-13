package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

type ReservationRequest struct {
	Key           string
	AccountID     sql.NullInt64
	GuestHash     []byte
	Now           int64
	OldestQuote   int64
	PaymentMethod string
}

type ReservationQuote struct {
	Cart, Method, ShippingProvince, ContactPhone, PaymentMethod string
	Subtotal, ShippingFee, Kg                                   int64
}

var ErrReservationPaymentMethod = errors.New("payment method unavailable for delivery")

type ReservationLine struct {
	Variant       string
	Kg, UnitPrice int64
}

type StockShortage struct {
	Variants []string
}

func (s *StockShortage) Error() string { return "stock unavailable" }

// ReserveQuote validates an unreserved quote inside the transaction. The
// validator uses the supplied fields to return stock lines and the normalized
// contact phone. It must not query the store while the transaction is open.
func (s *Store) ReserveQuote(ctx context.Context, request ReservationRequest, validate func(ReservationQuote) ([]ReservationLine, string, error)) (int64, error) {
	tx, err := s.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	// Acquire the write lock before checking stock or looking up an idempotency key.
	if err = ReleaseExpiredOrders(ctx, tx, request.Now); err != nil {
		return 0, err
	}
	var order int64
	err = tx.QueryRowContext(ctx, "SELECT id FROM orders WHERE request_key=? AND (account_id=? OR guest_browser_hash=?)", request.Key, request.AccountID, request.GuestHash).Scan(&order)
	if err == nil {
		return order, tx.Commit()
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return 0, err
	}
	var q ReservationQuote
	var address string
	var contact, guestName sql.NullString
	var account sql.NullInt64
	var guestHash []byte
	err = tx.QueryRowContext(ctx, `SELECT account_id,guest_browser_hash,guest_name,cart,method,address,shipping_province,subtotal,shipping_fee,total_kg,contact_phone,payment_method
        FROM delivery_quotes WHERE id=? AND (account_id=? OR guest_browser_hash=?) AND created_at>=?`, request.Key, request.AccountID, request.GuestHash, request.OldestQuote).
		Scan(&account, &guestHash, &guestName, &q.Cart, &q.Method, &address, &q.ShippingProvince, &q.Subtotal, &q.ShippingFee, &q.Kg, &contact, &q.PaymentMethod)
	if err != nil {
		return 0, err
	}
	if request.PaymentMethod != "" {
		switch request.PaymentMethod {
		case "at_pickup":
			if q.Method != "pickup" {
				return 0, ErrReservationPaymentMethod
			}
		case "online":
		default:
			return 0, ErrReservationPaymentMethod
		}
		q.PaymentMethod = request.PaymentMethod
	}
	q.ContactPhone = contact.String
	lines, phone, err := validate(q)
	if err != nil {
		return 0, err
	}
	var shortage StockShortage
	for _, line := range lines {
		result, err := tx.ExecContext(ctx, "UPDATE online_stock SET kg=kg-? WHERE variant=? AND kg>=?", line.Kg, line.Variant, line.Kg)
		if err != nil {
			return 0, err
		}
		affected, err := result.RowsAffected()
		if err != nil {
			return 0, err
		}
		if affected == 0 {
			shortage.Variants = append(shortage.Variants, line.Variant)
		}
	}
	if len(shortage.Variants) > 0 {
		return 0, &shortage
	}
	expires, status := request.Now+900, "pending"
	if q.PaymentMethod == "at_pickup" {
		expires, status = 0, "pickup_unpaid"
	}
	result, err := tx.ExecContext(ctx, `INSERT INTO orders(account_id,method,address,shipping_province,subtotal,shipping_fee,total,total_kg,created_at,expires_at,request_key,contact_phone,guest_browser_hash,guest_name,payment_method,status)
        VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`, account, q.Method, address, q.ShippingProvince, q.Subtotal, q.ShippingFee, q.Subtotal+q.ShippingFee, q.Kg, request.Now, expires, request.Key, phone, guestHash, guestName, q.PaymentMethod, status)
	if err != nil {
		return 0, err
	}
	order, err = result.LastInsertId()
	if err != nil {
		return 0, err
	}
	for _, line := range lines {
		if _, err = tx.ExecContext(ctx, "INSERT INTO order_lines(order_id,variant,kg,unit_price) VALUES(?,?,?,?)", order, line.Variant, line.Kg, line.UnitPrice); err != nil {
			return 0, err
		}
	}
	owner := fmt.Sprintf("g%x", guestHash)
	if account.Valid {
		owner = fmt.Sprintf("a%d", account.Int64)
	}
	if _, err = tx.ExecContext(ctx, "DELETE FROM saved_carts WHERE owner=? AND cart=?", owner, q.Cart); err != nil {
		return 0, err
	}
	return order, tx.Commit()
}
