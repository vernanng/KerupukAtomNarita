package sqlite

import (
	"context"
	"database/sql"
	"errors"
)

type GooglePurchaseLine struct {
	Variant             string
	Kg, UnitPrice       int64
	PackGrams, Quantity int64
}

type GooglePurchaseOrder struct {
	OrderID         int64
	Subtotal        int64
	ShippingFee     int64
	Total           int64
	Method          string
	PaymentMethod   string
	ClientID        string
	SessionID       int64
	PurchaseAttempt int
	Lines           []GooglePurchaseLine
}

type GoogleAnalyticsStats struct {
	TrackedOrders    int
	PurchasesSent    int
	PurchasesPending int
	PurchasesFailed  int
}

type GooglePurchaseLog struct {
	OrderID             int64
	Status              string
	PurchaseSentAt      int64
	AdsConversionSentAt int64
	CreatedAt           int64
}

func (s *Store) SaveQuoteGoogleAnalytics(ctx context.Context, quoteID, clientID string, sessionID int64) error {
	if quoteID == "" || clientID == "" {
		return nil
	}
	_, err := s.ExecContext(ctx, `INSERT INTO quote_google_analytics(quote_id, ga_client_id, ga_session_id)
		VALUES(?,?,?)
		ON CONFLICT(quote_id) DO UPDATE SET ga_client_id=excluded.ga_client_id, ga_session_id=excluded.ga_session_id`,
		quoteID, clientID, sessionID)
	return err
}

func (s *Store) AttachOrderGoogleAnalytics(ctx context.Context, orderID int64, quoteID string) error {
	if orderID <= 0 || quoteID == "" {
		return nil
	}
	_, err := s.ExecContext(ctx, `INSERT OR IGNORE INTO order_google_analytics(order_id, ga_client_id, ga_session_id)
		SELECT ?, ga_client_id, ga_session_id FROM quote_google_analytics WHERE quote_id=?`,
		orderID, quoteID)
	return err
}

const maxGooglePurchaseAttempts = 4

const dueGooglePurchase = `purchase_due_at<=? AND purchase_attempts<?
	AND ((last_status='' AND purchase_sent_at=0) OR last_status='failed:queue_full'
		OR (purchase_attempts>0 AND last_status IN ('sending','retry:network')))`

// DueGooglePurchases finds paid purchases left waiting by a restart or a full delivery pool.
func (s *Store) DueGooglePurchases(ctx context.Context, now int64, limit int) ([]int64, error) {
	if _, err := s.ExecContext(ctx, `UPDATE order_google_analytics SET last_status='failed:unconfirmed'
		WHERE last_status='sending' AND ((purchase_due_at<=? AND purchase_attempts>=?)
			OR (purchase_attempts=0 AND purchase_sent_at<=?-60))`, now, maxGooglePurchaseAttempts, now); err != nil {
		return nil, err
	}
	rows, err := s.QueryContext(ctx, `SELECT order_id FROM order_google_analytics
		JOIN orders ON orders.id=order_id AND orders.status='paid'
		WHERE `+dueGooglePurchase+` ORDER BY purchase_due_at,order_id LIMIT ?`, now, maxGooglePurchaseAttempts, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// ClaimOrderGooglePurchase leases a paid purchase to one sender. An interrupted
// send can be retried after the lease using the same saved client and order IDs.
func (s *Store) ClaimOrderGooglePurchase(ctx context.Context, orderID, now int64) (*GooglePurchaseOrder, error) {
	if orderID <= 0 {
		return nil, nil
	}
	tx, err := s.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	order := GooglePurchaseOrder{OrderID: orderID}
	// Keep the claim marker nonzero for older binaries. The lease exceeds the HTTP timeout.
	err = tx.QueryRowContext(ctx, `UPDATE order_google_analytics
		SET purchase_attempts=purchase_attempts+1, purchase_sent_at=?, purchase_due_at=?+60, last_status='sending'
		WHERE order_id=? AND EXISTS(SELECT 1 FROM orders WHERE id=? AND status='paid') AND `+dueGooglePurchase+`
		RETURNING ga_client_id, ga_session_id, purchase_attempts`, now, now, orderID, orderID, now, maxGooglePurchaseAttempts).
		Scan(&order.ClientID, &order.SessionID, &order.PurchaseAttempt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if err := tx.QueryRowContext(ctx, `SELECT subtotal, shipping_fee, total, method, payment_method FROM orders WHERE id=?`, orderID).
		Scan(&order.Subtotal, &order.ShippingFee, &order.Total, &order.Method, &order.PaymentMethod); err != nil {
		return nil, err
	}
	order.Lines, err = loadGoogleOrderLines(ctx, tx, orderID)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return &order, nil
}

type googleOrderLineQueryer interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

func loadGoogleOrderLines(ctx context.Context, q googleOrderLineQueryer, orderID int64) ([]GooglePurchaseLine, error) {
	rows, err := q.QueryContext(ctx, `SELECT variant, kg, pack_grams, quantity, unit_price FROM order_lines WHERE order_id=? ORDER BY variant, pack_grams`, orderID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var lines []GooglePurchaseLine
	for rows.Next() {
		var line GooglePurchaseLine
		if err := rows.Scan(&line.Variant, &line.Kg, &line.PackGrams, &line.Quantity, &line.UnitPrice); err != nil {
			return nil, err
		}
		lines = append(lines, line)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return lines, nil
}

// OrderForGooglePaymentInfo returns non-PII order totals, shipping/payment method, and lines for GA4 add_payment_info.
func (s *Store) OrderForGooglePaymentInfo(ctx context.Context, orderID int64) (*GooglePurchaseOrder, error) {
	if orderID <= 0 {
		return nil, nil
	}
	order := GooglePurchaseOrder{OrderID: orderID}
	err := s.QueryRowContext(ctx, `SELECT subtotal, shipping_fee, total, method, payment_method FROM orders WHERE id=?`, orderID).
		Scan(&order.Subtotal, &order.ShippingFee, &order.Total, &order.Method, &order.PaymentMethod)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	lines, err := loadGoogleOrderLines(ctx, s, orderID)
	if err != nil {
		return nil, err
	}
	if len(lines) == 0 {
		return nil, nil
	}
	order.Lines = lines
	return &order, nil
}

func (s *Store) RecordOrderGooglePurchaseStatus(ctx context.Context, orderID int64, attempt int, status string, now int64) error {
	var due int64
	if status == "failed:network" && attempt < maxGooglePurchaseAttempts {
		status = "retry:network"
		due = now + (15 << (attempt - 1))
	}
	_, err := s.ExecContext(ctx, `UPDATE order_google_analytics SET last_status=?,purchase_due_at=?,
		purchase_sent_at=CASE WHEN ?='sent' THEN ? ELSE purchase_sent_at END
		WHERE order_id=? AND purchase_attempts=? AND last_status='sending'`, status, due, status, now, orderID, attempt)
	return err
}

func (s *Store) ClaimOrderGoogleAdsPurchase(ctx context.Context, orderID int64) (bool, error) {
	if orderID <= 0 {
		return false, nil
	}
	res, err := s.ExecContext(ctx, `UPDATE order_google_analytics
		SET ads_conversion_sent_at=unixepoch()
		WHERE order_id=? AND ads_conversion_sent_at=0
		AND EXISTS(SELECT 1 FROM orders WHERE id=? AND status='paid')`, orderID, orderID)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	return n == 1, nil
}

func (s *Store) OrderIDForDokuReference(ctx context.Context, ref string) (int64, error) {
	if ref == "" {
		return 0, nil
	}
	var orderID int64
	err := s.QueryRowContext(ctx, `SELECT COALESCE(order_id, 0) FROM doku_attempts WHERE reference=?`, ref).Scan(&orderID)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	return orderID, err
}

func (s *Store) GoogleAnalyticsOverview(ctx context.Context) (GoogleAnalyticsStats, []GooglePurchaseLog, error) {
	var stats GoogleAnalyticsStats
	if err := s.QueryRowContext(ctx, `SELECT
		COUNT(*),
		COALESCE(SUM(CASE WHEN last_status = 'sent' THEN 1 ELSE 0 END), 0),
		COALESCE(SUM(CASE WHEN last_status IN ('', 'sending', 'retry:network', 'failed:queue_full') THEN 1 ELSE 0 END), 0),
		COALESCE(SUM(CASE WHEN last_status LIKE 'failed%' AND last_status<>'failed:queue_full' THEN 1 ELSE 0 END), 0)
		FROM order_google_analytics`).
		Scan(&stats.TrackedOrders, &stats.PurchasesSent, &stats.PurchasesPending, &stats.PurchasesFailed); err != nil {
		return stats, nil, err
	}

	rows, err := s.QueryContext(ctx, `SELECT order_id, last_status, CASE WHEN last_status='sent' THEN purchase_sent_at ELSE 0 END, ads_conversion_sent_at, created_at
		FROM order_google_analytics
		ORDER BY created_at DESC, order_id DESC
		LIMIT 10`)
	if err != nil {
		return stats, nil, err
	}
	defer rows.Close()

	var logs []GooglePurchaseLog
	for rows.Next() {
		var row GooglePurchaseLog
		if err := rows.Scan(&row.OrderID, &row.Status, &row.PurchaseSentAt, &row.AdsConversionSentAt, &row.CreatedAt); err != nil {
			return stats, nil, err
		}
		logs = append(logs, row)
	}
	return stats, logs, rows.Err()
}
