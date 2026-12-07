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
		err = tx.QueryRowContext(ctx, `SELECT b.due, EXISTS(SELECT 1 FROM bon_payment_attempts x
			WHERE x.pickup_id=b.id AND x.state IN ('creating','open'))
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
		err = tx.QueryRowContext(ctx, `SELECT total,status,expires_at,EXISTS(SELECT 1 FROM xendit_attempts x WHERE x.order_id=o.id AND x.payment_id IS NULL)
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
