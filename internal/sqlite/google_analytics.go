package sqlite

import (
	"context"
	"database/sql"
	"errors"
)

type GooglePurchaseLine struct {
	Variant   string
	Kg        int64
	UnitPrice int64
}

type GooglePurchaseOrder struct {
	OrderID     int64
	Subtotal    int64
	ShippingFee int64
	Total       int64
	ClientID    string
	SessionID   int64
	Lines       []GooglePurchaseLine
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

// ClaimOrderGooglePurchase atomically claims a consented, paid order for a single GA4 purchase delivery.
func (s *Store) ClaimOrderGooglePurchase(ctx context.Context, orderID int64) (*GooglePurchaseOrder, error) {
	if orderID <= 0 {
		return nil, nil
	}
	tx, err := s.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	var status string
	var order GooglePurchaseOrder
	order.OrderID = orderID
	err = tx.QueryRowContext(ctx, `SELECT status, subtotal, shipping_fee, total FROM orders WHERE id=?`, orderID).
		Scan(&status, &order.Subtotal, &order.ShippingFee, &order.Total)
	if errors.Is(err, sql.ErrNoRows) || status != "paid" {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	res, err := tx.ExecContext(ctx, `UPDATE order_google_analytics
		SET purchase_sent_at=unixepoch(), last_status='sending'
		WHERE order_id=? AND purchase_sent_at=0`, orderID)
	if err != nil {
		return nil, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return nil, err
	}
	if n == 0 {
		return nil, nil
	}

	if err := tx.QueryRowContext(ctx, `SELECT ga_client_id, ga_session_id FROM order_google_analytics WHERE order_id=?`, orderID).
		Scan(&order.ClientID, &order.SessionID); err != nil {
		return nil, err
	}

	rows, err := tx.QueryContext(ctx, `SELECT variant, kg, unit_price FROM order_lines WHERE order_id=? ORDER BY variant`, orderID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var line GooglePurchaseLine
		if err := rows.Scan(&line.Variant, &line.Kg, &line.UnitPrice); err != nil {
			return nil, err
		}
		order.Lines = append(order.Lines, line)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()

	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return &order, nil
}

func (s *Store) RecordOrderGooglePurchaseStatus(ctx context.Context, orderID int64, status string) error {
	if orderID <= 0 {
		return nil
	}
	_, err := s.ExecContext(ctx, `UPDATE order_google_analytics SET last_status=? WHERE order_id=?`, status, orderID)
	return err
}

func (s *Store) OrderGoogleAdsPurchaseReady(ctx context.Context, orderID int64) (bool, error) {
	if orderID <= 0 {
		return false, nil
	}
	var ready bool
	err := s.QueryRowContext(ctx, `SELECT EXISTS(
		SELECT 1 FROM order_google_analytics g
		JOIN orders o ON o.id = g.order_id
		WHERE g.order_id=? AND o.status='paid' AND g.ads_conversion_sent_at=0
	)`, orderID).Scan(&ready)
	return ready, err
}

func (s *Store) MarkOrderGoogleAdsConversionSent(ctx context.Context, orderID int64) error {
	if orderID <= 0 {
		return nil
	}
	_, err := s.ExecContext(ctx, `UPDATE order_google_analytics SET ads_conversion_sent_at=unixepoch()
		WHERE order_id=? AND ads_conversion_sent_at=0`, orderID)
	return err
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
		COALESCE(SUM(CASE WHEN purchase_sent_at = 0 OR last_status = 'sending' THEN 1 ELSE 0 END), 0),
		COALESCE(SUM(CASE WHEN last_status LIKE 'failed%' THEN 1 ELSE 0 END), 0)
		FROM order_google_analytics`).
		Scan(&stats.TrackedOrders, &stats.PurchasesSent, &stats.PurchasesPending, &stats.PurchasesFailed); err != nil {
		return stats, nil, err
	}

	rows, err := s.QueryContext(ctx, `SELECT order_id, last_status, purchase_sent_at, ads_conversion_sent_at, created_at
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
