package httpserver

import (
	"context"
	"database/sql"
	"errors"

	"example.com/go-web-app/internal/sqlite"
)

type paymentDetails struct {
	Provider, Reference, Status, Channel string
	Amount, Time                         int64
}

const dokuDetailFields = `'DOKU Sandbox',a.reference,a.state,COALESCE(d.channel,''),a.amount,COALESCE(d.happened_at,0)`

func orderPaymentDetails(ctx context.Context, store *sqlite.Store, id int64) (paymentDetails, error) {
	var p paymentDetails
	err := store.QueryRowContext(ctx, `SELECT `+dokuDetailFields+` FROM doku_attempts a
		LEFT JOIN doku_activity d ON d.reference=a.reference AND d.kind=CASE WHEN a.state='refunded' THEN 'refund' ELSE 'payment' END
		WHERE a.order_id=?
		UNION ALL SELECT 'Xendit',x.reference,CASE WHEN o.status='refunded' THEN 'refunded' WHEN x.payment_id IS NOT NULL THEN 'paid' ELSE 'pending' END,
		'',o.total,0 FROM xendit_attempts x JOIN orders o ON o.id=x.order_id WHERE x.order_id=? AND (x.session_id IS NOT NULL OR x.payment_id IS NOT NULL) LIMIT 1`, id, id).
		Scan(&p.Provider, &p.Reference, &p.Status, &p.Channel, &p.Amount, &p.Time)
	if errors.Is(err, sql.ErrNoRows) {
		err = nil
	}
	return p, err
}

func bonDokuDetails(ctx context.Context, store *sqlite.Store, id int64) ([]paymentDetails, paymentDetails, error) {
	rows, err := store.QueryContext(ctx, `SELECT `+dokuDetailFields+` FROM doku_attempts a
		LEFT JOIN doku_activity d ON d.reference=a.reference AND d.kind='payment'
		WHERE a.pickup_id=? ORDER BY a.created_at DESC,a.reference`, id)
	if err != nil {
		return nil, paymentDetails{}, err
	}
	defer rows.Close()
	var details []paymentDetails
	var pending paymentDetails
	for rows.Next() {
		var p paymentDetails
		if err = rows.Scan(&p.Provider, &p.Reference, &p.Status, &p.Channel, &p.Amount, &p.Time); err != nil {
			return nil, pending, err
		}
		details = append(details, p)
		if p.Status == "pending" {
			pending = p
		}
	}
	return details, pending, rows.Err()
}
