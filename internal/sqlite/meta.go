package sqlite

import (
	"context"
	"database/sql"
	"time"
)

// MetaOrderAttribution stores consented browser measurement context on an
// order so paid Purchase events can deduplicate and match reliably.
type MetaOrderAttribution struct {
	OrderID         int64
	FBP             string
	FBC             string
	ClientUserAgent string
	ClientIPAddress string
	PurchaseSentAt  int64
	CreatedAt       int64
}

// MetaOrderLine describes one paid order line used for Meta Purchase custom data.
type MetaOrderLine struct {
	Variant             string
	Kg, UnitPrice       int64
	PackGrams, Quantity int64
}

// MetaCAPIEvent records one Meta Conversions API dispatch result for diagnostics.
type MetaCAPIEvent struct {
	ID             int64
	EventName      string
	EventID        string
	OrderID        int64
	SourceURL      string
	TestEventCode  string
	Status         string
	HTTPStatus     int
	EventsReceived int
	FBTraceID      string
	ErrorDetail    string
	CreatedAt      int64
}

// MetaCAPIStats summarizes recorded Meta Conversions API dispatches.
type MetaCAPIStats struct {
	TotalEvents   int64
	SentCount     int64
	FailedCount   int64
	PurchaseCount int64
}

func truncateMetaError(detail string) string {
	const maxLen = 400
	if len(detail) <= maxLen {
		return detail
	}
	cut := 0
	for i := range detail {
		if i > maxLen {
			break
		}
		cut = i
	}
	return detail[:cut]
}

// SaveMetaOrderAttribution records consented browser measurement identifiers
// for an order once, preserving the original checkout attribution.
func (s *Store) SaveMetaOrderAttribution(ctx context.Context, orderID int64, fbp, fbc, userAgent, clientIP string) error {
	if orderID <= 0 || (fbp == "" && fbc == "") {
		return nil
	}
	_, err := s.ExecContext(ctx, `INSERT OR IGNORE INTO meta_order_attribution(order_id,fbp,fbc,client_user_agent,client_ip_address)
		VALUES(?,?,?,?,?)`, orderID, fbp, fbc, userAgent, clientIP)
	return err
}

// HasMetaOrderAttribution reports whether an order has consented Meta attribution.
func (s *Store) HasMetaOrderAttribution(ctx context.Context, orderID int64) (bool, error) {
	if orderID <= 0 {
		return false, nil
	}
	var exists bool
	err := s.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM meta_order_attribution WHERE order_id=?)`, orderID).Scan(&exists)
	return exists, err
}

// ClaimMetaOrderPurchase atomically claims a paid, consented order for a
// single Purchase Conversions API dispatch and loads its totals, owner keys,
// and lines.
func (s *Store) ClaimMetaOrderPurchase(ctx context.Context, orderID, sentAt int64) (attr MetaOrderAttribution, total, totalKg, accountID int64, guestHash []byte, lines []MetaOrderLine, claimed bool, err error) {
	if orderID <= 0 {
		return attr, 0, 0, 0, nil, nil, false, nil
	}
	if sentAt <= 0 {
		sentAt = time.Now().Unix()
	}
	tx, err := s.BeginTx(ctx, nil)
	if err != nil {
		return attr, 0, 0, 0, nil, nil, false, err
	}
	defer tx.Rollback()

	res, err := tx.ExecContext(ctx, `UPDATE meta_order_attribution
		SET purchase_sent_at=?
		WHERE order_id=? AND purchase_sent_at=0
		  AND EXISTS(SELECT 1 FROM orders WHERE id=? AND status='paid')`,
		sentAt, orderID, orderID)
	if err != nil {
		return attr, 0, 0, 0, nil, nil, false, err
	}
	n, err := res.RowsAffected()
	if err != nil || n == 0 {
		return attr, 0, 0, 0, nil, nil, false, err
	}

	err = tx.QueryRowContext(ctx, `SELECT order_id,fbp,fbc,client_user_agent,client_ip_address,purchase_sent_at,created_at
		FROM meta_order_attribution WHERE order_id=?`, orderID).
		Scan(&attr.OrderID, &attr.FBP, &attr.FBC, &attr.ClientUserAgent, &attr.ClientIPAddress, &attr.PurchaseSentAt, &attr.CreatedAt)
	if err != nil {
		return attr, 0, 0, 0, nil, nil, false, err
	}
	err = tx.QueryRowContext(ctx, `SELECT total,total_kg,COALESCE(account_id,0),guest_browser_hash FROM orders WHERE id=?`, orderID).
		Scan(&total, &totalKg, &accountID, &guestHash)
	if err != nil {
		return attr, 0, 0, 0, nil, nil, false, err
	}
	lines, err = loadMetaOrderLines(ctx, tx, orderID)
	if err != nil {
		return attr, 0, 0, 0, nil, nil, false, err
	}
	if err := tx.Commit(); err != nil {
		return attr, 0, 0, 0, nil, nil, false, err
	}
	return attr, total, totalKg, accountID, guestHash, lines, true, nil
}

type metaLineQuerier interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}

func loadMetaOrderLines(ctx context.Context, q metaLineQuerier, orderID int64) ([]MetaOrderLine, error) {
	rows, err := q.QueryContext(ctx, `SELECT variant,kg,pack_grams,quantity,unit_price FROM order_lines WHERE order_id=? ORDER BY variant,pack_grams`, orderID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var lines []MetaOrderLine
	for rows.Next() {
		var line MetaOrderLine
		if err := rows.Scan(&line.Variant, &line.Kg, &line.PackGrams, &line.Quantity, &line.UnitPrice); err != nil {
			return nil, err
		}
		lines = append(lines, line)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	return lines, nil
}

// OrderForMetaEvent loads order totals and item lines for Meta event payloads.
func (s *Store) OrderForMetaEvent(ctx context.Context, orderID int64) (total, totalKg int64, lines []MetaOrderLine, err error) {
	if orderID <= 0 {
		return 0, 0, nil, sql.ErrNoRows
	}
	err = s.QueryRowContext(ctx, `SELECT total,total_kg FROM orders WHERE id=?`, orderID).Scan(&total, &totalKg)
	if err != nil {
		return 0, 0, nil, err
	}
	lines, err = loadMetaOrderLines(ctx, s, orderID)
	return total, totalKg, lines, err
}

// ReleaseMetaOrderPurchaseClaim resets purchase_sent_at to 0 when a transient
// dispatch failure allows a later retry.
func (s *Store) ReleaseMetaOrderPurchaseClaim(ctx context.Context, orderID, claimedAt int64) error {
	if orderID <= 0 || claimedAt <= 0 {
		return nil
	}
	_, err := s.ExecContext(ctx, `UPDATE meta_order_attribution SET purchase_sent_at=0 WHERE order_id=? AND purchase_sent_at=?`, orderID, claimedAt)
	return err
}

// PendingMetaPurchaseOrders returns paid order IDs that have consented Meta
// attribution awaiting a successful Purchase dispatch.
func (s *Store) PendingMetaPurchaseOrders(ctx context.Context, limit int) ([]int64, error) {
	if limit <= 0 {
		limit = 20
	}
	rows, err := s.QueryContext(ctx, `SELECT a.order_id
		FROM meta_order_attribution a
		JOIN orders o ON o.id=a.order_id
		WHERE a.purchase_sent_at=0 AND o.status='paid'
		ORDER BY a.order_id ASC LIMIT ?`, limit)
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

// PaidOrderForDokuReference returns the paid order ID for a DOKU reference, or
// 0 when the reference is for an unpaid order or a Bon installment.
func (s *Store) PaidOrderForDokuReference(ctx context.Context, ref string) (int64, error) {
	if ref == "" {
		return 0, nil
	}
	var orderID int64
	err := s.QueryRowContext(ctx, `SELECT o.id
		FROM doku_attempts a
		JOIN orders o ON o.id=a.order_id
		WHERE a.reference=? AND o.status='paid'`, ref).Scan(&orderID)
	if err == sql.ErrNoRows {
		return 0, nil
	}
	return orderID, err
}

// RecordMetaCAPIEvent persists one Meta Conversions API dispatch result.
func (s *Store) RecordMetaCAPIEvent(ctx context.Context, ev MetaCAPIEvent) error {
	var orderID any
	if ev.OrderID > 0 {
		orderID = ev.OrderID
	}
	_, err := s.ExecContext(ctx, `INSERT INTO meta_capi_events
		(event_name,event_id,order_id,source_url,test_event_code,status,http_status,events_received,fbtrace_id,error_detail)
		VALUES(?,?,?,?,?,?,?,?,?,?)`,
		ev.EventName, ev.EventID, orderID, ev.SourceURL, ev.TestEventCode,
		ev.Status, ev.HTTPStatus, ev.EventsReceived, ev.FBTraceID, truncateMetaError(ev.ErrorDetail))
	return err
}

// ListMetaCAPIEvents returns the newest Meta Conversions API dispatch rows.
func (s *Store) ListMetaCAPIEvents(ctx context.Context, limit int) ([]MetaCAPIEvent, error) {
	if limit <= 0 {
		limit = 25
	}
	rows, err := s.QueryContext(ctx, `SELECT id,event_name,event_id,COALESCE(order_id,0),source_url,test_event_code,status,http_status,events_received,fbtrace_id,error_detail,created_at
		FROM meta_capi_events ORDER BY created_at DESC, id DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var events []MetaCAPIEvent
	for rows.Next() {
		var ev MetaCAPIEvent
		if err := rows.Scan(&ev.ID, &ev.EventName, &ev.EventID, &ev.OrderID, &ev.SourceURL, &ev.TestEventCode,
			&ev.Status, &ev.HTTPStatus, &ev.EventsReceived, &ev.FBTraceID, &ev.ErrorDetail, &ev.CreatedAt); err != nil {
			return nil, err
		}
		events = append(events, ev)
	}
	return events, rows.Err()
}

// MetaCAPIStats summarizes recorded Meta Conversions API deliveries.
func (s *Store) MetaCAPIStats(ctx context.Context) (MetaCAPIStats, error) {
	var stats MetaCAPIStats
	err := s.QueryRowContext(ctx, `SELECT
		COUNT(*),
		COALESCE(SUM(CASE WHEN status='sent' THEN 1 ELSE 0 END), 0),
		COALESCE(SUM(CASE WHEN status='failed' THEN 1 ELSE 0 END), 0),
		COALESCE(SUM(CASE WHEN event_name='Purchase' AND status='sent' THEN 1 ELSE 0 END), 0)
		FROM meta_capi_events`).Scan(&stats.TotalEvents, &stats.SentCount, &stats.FailedCount, &stats.PurchaseCount)
	return stats, err
}
