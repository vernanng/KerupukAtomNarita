package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"example.com/go-web-app/internal/doku"
)

// RecordDokuEvent records verified provider evidence and its reconciliation
// effects in the same SQLite transaction.
func (s *Store) RecordDokuEvent(ctx context.Context, event doku.Event, source, requestID, digest string) error {
	tx, err := s.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var priorDigest, priorRef, priorOutcome string
	err = tx.QueryRowContext(ctx, `SELECT digest,reference,outcome FROM doku_events WHERE source=? AND request_id=? ORDER BY id LIMIT 1`, source, requestID).Scan(&priorDigest, &priorRef, &priorOutcome)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	outcome := "request_conflict"
	retry := err == nil && priorDigest == digest && priorOutcome == "refund_unconfirmed"
	if err == nil && priorDigest == digest && !retry {
		return nil
	}
	if priorDigest == "" || retry {
		outcome, err = applyDokuEvent(ctx, tx, event, source)
		if err != nil {
			return err
		}
	}
	ref := event.Order.Reference
	if outcome == "request_conflict" {
		ref = priorRef
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO doku_events(source,request_id,digest,reference,provider_reference,status,currency,amount,outcome)
		VALUES(?,?,?,?,?,?,?,?,?) ON CONFLICT(source,request_id,digest) DO UPDATE SET outcome=excluded.outcome`, source, requestID, digest, ref, event.Transaction.OriginalRequest, event.Transaction.Status, event.Order.Currency, int64(event.Order.Amount), outcome); err != nil {
		return err
	}
	return tx.Commit()
}

func applyDokuEvent(ctx context.Context, tx *sql.Tx, event doku.Event, source string) (string, error) {
	ref := event.Order.Reference
	var requestID, currencyExpected, state, checkoutURL string
	var production bool
	var order, pickup, amount int64
	err := tx.QueryRowContext(ctx, `SELECT request_id,currency,state,checkout_url,COALESCE(order_id,0),COALESCE(pickup_id,0),amount,EXISTS(SELECT 1 FROM doku_environment WHERE mode='production')
		FROM doku_attempts WHERE reference=?`, ref).Scan(&requestID, &currencyExpected, &state, &checkoutURL, &order, &pickup, &amount, &production)
	if errors.Is(err, sql.ErrNoRows) {
		return "unmatched", nil
	}
	if err != nil {
		return "", err
	}
	currency := event.Order.Currency
	// The Indonesian DOKU VA inquiry can omit currency on terminal statuses.
	// The saved link came from a signed Checkout response that confirmed IDR.
	if currency == "" && source == "status" &&
		(event.Transaction.Status == "SUCCESS" || event.Transaction.Status == "EXPIRED") &&
		event.Service.ID == "VIRTUAL_ACCOUNT" && event.Channel.ID == "VIRTUAL_ACCOUNT_DOKU" &&
		currencyExpected == "IDR" && (doku.Client{Production: production}).CheckoutURL(checkoutURL) {
		currency = currencyExpected
	}
	if currency == "" {
		return "currency_unconfirmed", nil
	}
	if currency != currencyExpected {
		return "currency_mismatch", nil
	}
	if int64(event.Order.Amount) != amount {
		return "amount_mismatch", nil
	}
	t := event.Transaction
	isRefund := t.Status == "REFUNDED"
	if isRefund && t.Type != "FULL_REFUND" {
		return "refund_unconfirmed", nil
	}
	if !doku.ValidReference(t.OriginalRequest) || (!isRefund && t.OriginalRequest != requestID) {
		return "reference_mismatch", nil
	}
	switch t.Status {
	case "EXPIRED":
		if source == "status" {
			_, err = tx.ExecContext(ctx, `UPDATE doku_attempts SET state='expired' WHERE reference=? AND state='pending'`, ref)
		}
		return "observed", err
	case "PENDING", "FAILED", "REDIRECT", "TIMEOUT":
		return "observed", nil
	case "SUCCESS":
		// Checkout receives a variety of channel payloads. An explicit non-
		// capture transaction type (such as authorization) is not a receipt.
		switch t.Type {
		case "", "PAYMENT", "SALE", "CAPTURE", "PAY":
		default:
			return "unsupported_activity", nil
		}
	case "REFUNDED":
	default:
		return "unsupported_activity", nil
	}
	if !doku.ValidReference(event.Channel.ID) {
		return "channel_missing", nil
	}
	happened, err := time.Parse(time.RFC3339Nano, t.Date)
	if err != nil {
		return "time_missing", nil
	}
	kind := "payment"
	if isRefund {
		kind = "refund"
	}
	var receiptRef, receiptChannel string
	err = tx.QueryRowContext(ctx, `SELECT provider_reference,channel FROM doku_activity WHERE reference=? AND kind=?`, ref, kind).Scan(&receiptRef, &receiptChannel)
	if err == nil {
		if receiptRef != t.OriginalRequest || receiptChannel != event.Channel.ID {
			return "reference_mismatch", nil
		}
		return "duplicate", nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return "", err
	}
	if isRefund {
		var eligible bool
		err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM payment_resolutions r JOIN orders o ON o.id=r.order_id
			JOIN doku_activity a ON a.reference=? AND a.kind='payment'
			WHERE r.order_id=? AND r.choice='refund' AND o.status='late_paid' AND a.channel=? AND a.happened_at<=?)`, ref, order, event.Channel.ID, happened.Unix()).Scan(&eligible)
		if err != nil {
			return "", err
		}
		if !eligible || state != "paid" || t.OriginalRequest == requestID {
			return "refund_unconfirmed", nil
		}
	} else if pickup != 0 {
		var due, reserved int64
		err = tx.QueryRowContext(ctx, `SELECT due,COALESCE((SELECT SUM(amount) FROM doku_attempts
			WHERE pickup_id=b.id AND reference<>? AND state='pending'),0) FROM bon_balances b WHERE b.id=?`, ref, pickup).Scan(&due, &reserved)
		if err != nil {
			return "", err
		}
		if amount > due-reserved {
			return "balance_mismatch", nil
		}
	} else {
		if err = ReleaseExpiredOrders(ctx, tx, time.Now().Unix()); err != nil {
			return "", err
		}
		var status string
		if err = tx.QueryRowContext(ctx, `SELECT status FROM orders WHERE id=? AND total=?`, order, amount).Scan(&status); err != nil {
			return "", err
		}
		if status != "expired" && status != "pending" {
			return "state_mismatch", nil
		}
	}
	res, err := tx.ExecContext(ctx, `INSERT INTO doku_activity(reference,kind,provider_reference,amount,channel,happened_at,source)
		VALUES(?,?,?,?,?,?,?) ON CONFLICT(provider_reference) DO NOTHING`, ref, kind, t.OriginalRequest, amount, event.Channel.ID, happened.Unix(), source)
	if err != nil {
		return "", err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return "", err
	}
	if n == 0 {
		return "reference_mismatch", nil
	}
	next := "paid"
	switch {
	case isRefund:
		next = "refunded"
		if _, err = tx.ExecContext(ctx, `UPDATE payment_resolutions SET refund_state='SUCCEEDED',provider_reference=? WHERE order_id=?`, t.OriginalRequest, order); err != nil {
			return "", err
		}
		_, err = tx.ExecContext(ctx, `UPDATE orders SET status='refunded' WHERE id=?`, order)
	case pickup != 0:
		_, err = tx.ExecContext(ctx, `INSERT INTO bon_receipts(pickup_id,amount,channel,reference,created_at) VALUES(?,?,'doku',?,?)`, pickup, amount, ref, happened.Unix())
	default:
		orderStatus := "paid"
		var expired bool
		if err = tx.QueryRowContext(ctx, `SELECT status='expired' FROM orders WHERE id=?`, order).Scan(&expired); err != nil {
			return "", err
		}
		if expired {
			secured, err := ReservePaidLines(ctx, tx, order)
			if err != nil {
				return "", err
			}
			if !secured {
				orderStatus = "late_paid"
			}
		}
		_, err = tx.ExecContext(ctx, `UPDATE orders SET status=? WHERE id=?`, orderStatus, order)
	}
	if err != nil {
		return "", err
	}
	_, err = tx.ExecContext(ctx, `UPDATE doku_attempts SET state=? WHERE reference=?`, next, ref)
	return "verified", err
}
