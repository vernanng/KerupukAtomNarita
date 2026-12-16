package sqlite

import (
	"context"
	"database/sql"
	"errors"

	"example.com/go-web-app/internal/doku"
)

var (
	ErrDokuAmount          = errors.New("installment exceeds permitted amount")
	ErrDokuOrderNotPayable = errors.New("order is no longer payable")
	ErrDokuPending         = errors.New("payment already pending")
)

type DokuAttempt struct {
	Ref, RequestID, Currency, State, URL string
	Amount                               int64
	Minutes                              int
}

const dokuAttemptFields = `reference,request_id,currency,state,checkout_url,amount,checkout_minutes`

func scanDokuAttempt(row *sql.Row) (a DokuAttempt, err error) {
	err = row.Scan(&a.Ref, &a.RequestID, &a.Currency, &a.State, &a.URL, &a.Amount, &a.Minutes)
	return
}

// ClaimDokuAttempt commits a stable invoice and request ID before checkout creation.
func (s *Store) ClaimDokuAttempt(ctx context.Context, account sql.NullInt64, guest []byte, id, amount int64, installment bool, now int64) (DokuAttempt, error) {
	var a DokuAttempt
	tx, err := s.BeginTx(ctx, nil)
	if err != nil {
		return a, err
	}
	defer tx.Rollback()
	minutes := 60
	// An unresolved historical claim could still have collected funds.
	var priorPayment bool
	var orderID, pickupID any
	if installment {
		pickupID = id
		var due int64
		err = tx.QueryRowContext(ctx, `SELECT b.due, EXISTS(SELECT 1 FROM bon_payment_holds x
			WHERE x.pickup_id=b.id)
			FROM bon_balances b WHERE b.id=? AND b.account_id=?`, id, account).Scan(&due, &priorPayment)
		if err != nil {
			return a, err
		}
		if amount <= 0 || amount > due {
			return a, ErrDokuAmount
		}
		a, err = scanDokuAttempt(tx.QueryRowContext(ctx, `SELECT `+dokuAttemptFields+` FROM doku_attempts WHERE pickup_id=? AND state='pending'`, id))
	} else {
		orderID = id
		var status string
		var expires int64
		err = tx.QueryRowContext(ctx, `SELECT total,status,expires_at,EXISTS(SELECT 1 FROM order_payment_holds x WHERE x.order_id=o.id)
			FROM orders o WHERE id=? AND (account_id=? OR guest_browser_hash=?)`, id, account, guest).Scan(&amount, &status, &expires, &priorPayment)
		if err != nil {
			return a, err
		}
		if status != "pending" || expires <= now {
			return a, ErrDokuOrderNotPayable
		}
		minutes = int((expires - now + 59) / 60)
		a, err = scanDokuAttempt(tx.QueryRowContext(ctx, `SELECT `+dokuAttemptFields+` FROM doku_attempts WHERE order_id=?`, id))
	}
	if priorPayment {
		return a, ErrDokuPending
	}
	if errors.Is(err, sql.ErrNoRows) {
		ref, err := doku.NewReference()
		if err != nil {
			return a, err
		}
		request, err := doku.NewReference()
		if err != nil {
			return a, err
		}
		a = DokuAttempt{Ref: "N" + ref, RequestID: request, Amount: amount, Currency: "IDR", State: "pending", Minutes: minutes}
		if _, err = tx.ExecContext(ctx, `INSERT INTO doku_attempts(reference,request_id,order_id,pickup_id,amount,currency,checkout_minutes)
			VALUES(?,?,?,?,?,?,?)`, a.Ref, a.RequestID, orderID, pickupID, a.Amount, a.Currency, a.Minutes); err != nil {
			return a, err
		}
	} else if err != nil {
		return a, err
	}
	if a.Amount != amount || a.State != "pending" {
		return a, ErrDokuPending
	}
	if a.URL == "" {
		// Keep the invoice and request ID stable after uncertain network outcomes.
		res, err := tx.ExecContext(ctx, `UPDATE doku_attempts SET creating_at=? WHERE reference=?
			AND (creating_at IS NULL OR creating_at<=?)`, now, a.Ref, now-60)
		if err != nil {
			return a, err
		}
		count, err := res.RowsAffected()
		if err != nil {
			return a, err
		}
		if count != 1 {
			return a, ErrDokuPending
		}
	}
	return a, tx.Commit()
}

type DokuOrderLine struct {
	Variant                            string
	Kg, PackGrams, Quantity, UnitPrice int64
}

type DokuOrderDetails struct {
	OrderID, AccountID                int64
	Method, Address, ShippingProvince string
	Subtotal, ShippingFee, Total      int64
	CustomerName, ContactPhone, Email string
	Lines                             []DokuOrderLine
}

type DokuBonDetails struct {
	PickupID, AccountID               int64
	CustomerName, ContactPhone, Email string
}

// DokuOrderDetails loads customer contact details and line items for an order
// without mutating order or attempt state.
func (s *Store) DokuOrderDetails(ctx context.Context, orderID int64) (DokuOrderDetails, error) {
	d := DokuOrderDetails{OrderID: orderID}
	err := s.QueryRowContext(ctx, `SELECT
		COALESCE(o.account_id, 0),
		o.method, o.address, o.shipping_province, o.subtotal, o.shipping_fee, o.total,
		COALESCE(NULLIF(TRIM(o.guest_name), ''), a.customer_name, ''),
		COALESCE(NULLIF(TRIM(o.contact_phone), ''), NULLIF(TRIM(rc.whatsapp), ''), a.phone, ''),
		COALESCE(ec.email, '')
		FROM orders o
		LEFT JOIN accounts a ON a.id=o.account_id
		LEFT JOIN registration_contacts rc ON rc.account_id=o.account_id
		LEFT JOIN email_credentials ec ON ec.account_id=o.account_id
		WHERE o.id=?`, orderID).
		Scan(&d.AccountID, &d.Method, &d.Address, &d.ShippingProvince, &d.Subtotal, &d.ShippingFee, &d.Total, &d.CustomerName, &d.ContactPhone, &d.Email)
	if err != nil {
		return DokuOrderDetails{}, err
	}
	rows, err := s.QueryContext(ctx, `SELECT variant, kg, pack_grams, quantity, unit_price FROM order_lines WHERE order_id=? ORDER BY variant, pack_grams`, orderID)
	if err != nil {
		return DokuOrderDetails{}, err
	}
	defer rows.Close()
	for rows.Next() {
		var line DokuOrderLine
		if err := rows.Scan(&line.Variant, &line.Kg, &line.PackGrams, &line.Quantity, &line.UnitPrice); err != nil {
			return DokuOrderDetails{}, err
		}
		if line.PackGrams <= 0 {
			line.PackGrams = 1000
		}
		if line.Quantity <= 0 {
			line.Quantity = line.Kg
		}
		d.Lines = append(d.Lines, line)
	}
	if err := rows.Err(); err != nil {
		return DokuOrderDetails{}, err
	}
	return d, nil
}

// DokuBonDetails loads customer contact details for a Bon installment pickup.
func (s *Store) DokuBonDetails(ctx context.Context, pickupID int64) (DokuBonDetails, error) {
	d := DokuBonDetails{PickupID: pickupID}
	err := s.QueryRowContext(ctx, `SELECT
		a.id, a.customer_name,
		COALESCE(NULLIF(TRIM(rc.whatsapp), ''), NULLIF(TRIM(a.phone), ''), NULLIF(TRIM((
			SELECT o.contact_phone FROM orders o
			WHERE o.account_id=a.id AND COALESCE(o.contact_phone,'')<>''
			ORDER BY o.id DESC LIMIT 1
		)), ''), ''),
		COALESCE(ec.email, '')
		FROM bon_pickups b
		JOIN accounts a ON a.id=b.account_id
		LEFT JOIN registration_contacts rc ON rc.account_id=a.id
		LEFT JOIN email_credentials ec ON ec.account_id=a.id
		WHERE b.id=?`, pickupID).
		Scan(&d.AccountID, &d.CustomerName, &d.ContactPhone, &d.Email)
	if err != nil {
		return DokuBonDetails{}, err
	}
	return d, nil
}
