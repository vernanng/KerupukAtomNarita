package bon

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

type Attempt struct {
	Reference, SessionID, URL, State string
	PickupID, Amount                 int64
	CreatedAt                        int64
}

const attemptQuery = `SELECT reference,COALESCE(session_id,''),checkout_url,state,pickup_id,amount,created_at FROM bon_payment_attempts`

func scanAttempt(r scanner) (a Attempt, err error) {
	err = r.Scan(&a.Reference, &a.SessionID, &a.URL, &a.State, &a.PickupID, &a.Amount, &a.CreatedAt)
	return
}
func (s Store) ActiveAttempt(ctx context.Context, id int64) (Attempt, error) {
	return scanAttempt(s.DB.QueryRowContext(ctx, attemptQuery+" WHERE pickup_id=? AND state IN ('creating','open')", id))
}

// Claim the amount before contacting the provider, so manual receipts cannot
// consume money already covered by a live payment link.
func (s Store) StartAttempt(ctx context.Context, account, id, amount int64, ref string) (Attempt, error) {
	var a Attempt
	err := s.write(ctx, func(c *sql.Conn) error {
		var due int64
		if err := c.QueryRowContext(ctx, "SELECT due FROM bon_balances WHERE id=? AND account_id=?", id, account).Scan(&due); err != nil {
			return err
		}
		if amount <= 0 || amount > due {
			return ErrAmount
		}
		prior, err := scanAttempt(c.QueryRowContext(ctx, attemptQuery+" WHERE pickup_id=? AND state IN ('creating','open')", id))
		switch {
		case err == nil && prior.State == "open":
			if prior.Amount != amount {
				return ErrPending
			}
			a = prior
			return nil
		case err == nil && prior.CreatedAt > time.Now().Add(-time.Minute).Unix():
			return ErrPending
		case err == nil:
			// No URL is ever shown before publishing the session ID. An
			// abandoned creation claim can safely be superseded.
			if _, err = c.ExecContext(ctx, `UPDATE bon_payment_attempts SET state='failed' WHERE reference=? AND state='creating'`, prior.Reference); err != nil {
				return err
			}
		case !errors.Is(err, sql.ErrNoRows):
			return err
		}
		_, err = c.ExecContext(ctx, "INSERT INTO bon_payment_attempts(reference,pickup_id,amount,state) VALUES(?,?,?,'creating')", ref, id, amount)
		a = Attempt{Reference: ref, PickupID: id, Amount: amount, State: "creating"}
		return err
	})
	return a, err
}
func (s Store) PublishAttempt(ctx context.Context, ref, sessionID, checkoutURL string) error {
	if ref == "" || sessionID == "" || checkoutURL == "" {
		return ErrInvalid
	}
	res, err := s.DB.ExecContext(ctx, "UPDATE bon_payment_attempts SET session_id=?,checkout_url=?,state='open' WHERE reference=? AND state='creating'", sessionID, checkoutURL, ref)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return ErrState
	}
	return nil
}
func (s Store) ExpireAttempt(ctx context.Context, ref, sessionID string) error {
	_, err := s.DB.ExecContext(ctx, "UPDATE bon_payment_attempts SET state='expired' WHERE reference=? AND session_id=? AND state='open'", ref, sessionID)
	return err
}
func (s Store) ConfirmAttempt(ctx context.Context, ref, sessionID, paymentID string, amount int64) error {
	if ref == "" || sessionID == "" || paymentID == "" || amount <= 0 {
		return ErrInvalid
	}
	return s.write(ctx, func(c *sql.Conn) error {
		a, err := scanAttempt(c.QueryRowContext(ctx, attemptQuery+" WHERE reference=?", ref))
		if err != nil {
			return err
		}
		if a.SessionID != sessionID || a.Amount != amount {
			return ErrInvalid
		}
		if a.State == "paid" {
			var same bool
			err = c.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM bon_payment_attempts WHERE reference=? AND payment_id=?)`, ref, paymentID).Scan(&same)
			if err != nil {
				return err
			}
			if !same {
				return ErrInvalid
			}
			return nil
		}
		if a.State != "open" {
			return ErrState
		}
		var due int64
		if err = c.QueryRowContext(ctx, "SELECT due FROM bon_balances WHERE id=?", a.PickupID).Scan(&due); err != nil {
			return err
		}
		if amount > due {
			return ErrAmount
		}
		if _, err = c.ExecContext(ctx, "INSERT INTO bon_receipts(pickup_id,amount,channel,reference) VALUES(?,?,'xendit',?)", a.PickupID, amount, paymentID); err != nil {
			return err
		}
		_, err = c.ExecContext(ctx, "UPDATE bon_payment_attempts SET state='paid',payment_id=? WHERE reference=?", paymentID, ref)
		return err
	})
}
