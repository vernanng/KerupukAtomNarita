// Package orderalerts delivers WhatsApp notifications independently of order processing.
package orderalerts

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"os"
	"strconv"
	"time"

	"example.com/go-web-app/internal/sqlite"
	"example.com/go-web-app/internal/whatsapp"
)

type destination struct{ phone, template, language, kind string }
type sender func(context.Context, destination, int64) error

func sendOrderWhatsApp(store *sqlite.Store) sender {
	return func(ctx context.Context, d destination, id int64) error {
		catStr, err := store.TemplateCategory(ctx, d.template, string(whatsapp.CategoryUtility))
		if err != nil {
			catStr = string(whatsapp.CategoryUtility)
		}
		cat, ok := whatsapp.NormalizeCategory(catStr)
		if !ok {
			cat = whatsapp.CategoryUtility
		}
		endpoint := whatsapp.RouteEndpoint(cat)
		msgID, logErr := store.CreateWhatsAppMessage(ctx, sqlite.WhatsAppMessage{
			OrderID:          id,
			OrderAlertKind:   d.kind,
			Phone:            d.phone,
			TemplateName:     d.template,
			TemplateLanguage: d.language,
			TemplateCategory: string(cat),
			APIEndpoint:      string(endpoint),
			Status:           "queued",
		})

		params := []map[string]string{{"type": "text", "text": strconv.FormatInt(id, 10)}}
		client := whatsapp.NewClient(whatsapp.ConfigFromEnv())
		res, sendErr := client.SendTemplate(ctx, whatsapp.TemplateRequest{
			To:         d.phone,
			Template:   d.template,
			Language:   d.language,
			Category:   cat,
			Components: []map[string]any{{"type": "body", "parameters": params}},
		})
		if logErr == nil && msgID > 0 {
			if sendErr != nil {
				_ = store.UpdateWhatsAppMessageOutcome(ctx, msgID, "", "unknown", sendErr.Error())
			} else {
				_ = store.UpdateWhatsAppMessageOutcome(ctx, msgID, res.MessageID, "accepted", "")
			}
		}
		return sendErr
	}
}

func target(kind, customer string) destination {
	lang := os.Getenv("WHATSAPP_ORDER_LANGUAGE")
	if lang == "" {
		lang = "id"
	}
	if kind == "paid" {
		return destination{whatsapp.NormalizeRecipientPhone(os.Getenv("NARITA_STAFF_WHATSAPP")), os.Getenv("WHATSAPP_PAID_TEMPLATE"), lang, kind}
	}
	if kind == "pickup_ready" {
		return destination{whatsapp.NormalizeRecipientPhone(customer), os.Getenv("WHATSAPP_PICKUP_TEMPLATE"), lang, kind}
	}
	if kind == "dispatched" {
		return destination{whatsapp.NormalizeRecipientPhone(customer), os.Getenv("WHATSAPP_DISPATCH_TEMPLATE"), lang, kind}
	}
	return destination{}
}

// Deliver one alert. A transport failure may follow provider acceptance; leave
// that outcome for staff to reconcile rather than sending a duplicate.
func deliver(ctx context.Context, store *sqlite.Store, send sender) (bool, error) {
	var id int64
	var kind, phone string
	err := store.QueryRowContext(ctx, `SELECT q.order_id,q.kind,COALESCE(NULLIF(o.contact_phone,''),a.phone,'') FROM order_alerts q
 JOIN orders o ON o.id=q.order_id LEFT JOIN accounts a ON a.id=o.account_id
 WHERE q.state='pending' AND ((q.kind='paid' AND ?) OR
 ((q.kind='pickup_ready' AND ? AND NOT EXISTS(
     SELECT 1 FROM order_pickup_collections c WHERE c.order_id=q.order_id
 ) OR q.kind='dispatched' AND ?)
  AND COALESCE(NULLIF(o.contact_phone,''),a.phone,'')<>''))
 ORDER BY q.order_id,q.kind LIMIT 1`, whatsapp.NormalizeRecipientPhone(os.Getenv("NARITA_STAFF_WHATSAPP")) != "" && os.Getenv("WHATSAPP_PAID_TEMPLATE") != "",
		os.Getenv("WHATSAPP_PICKUP_TEMPLATE") != "", os.Getenv("WHATSAPP_DISPATCH_TEMPLATE") != "").Scan(&id, &kind, &phone)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	d := target(kind, phone)
	if d.phone == "" && d.template != "" && (kind == "pickup_ready" || kind == "dispatched") {
		if _, err := store.ExecContext(ctx, "UPDATE order_alerts SET state='unknown' WHERE order_id=? AND kind=? AND state='pending'", id, kind); err != nil {
			return false, err
		}
		return true, fmt.Errorf("invalid WhatsApp destination for order %d (%s)", id, kind)
	}
	if d.phone == "" || d.template == "" {
		return false, fmt.Errorf("missing WhatsApp destination or template for %s", kind)
	}
	res, err := store.ExecContext(ctx, `UPDATE order_alerts SET state='sending',claimed_at=unixepoch()
		WHERE order_id=? AND kind=? AND state='pending' AND (kind<>'pickup_ready' OR NOT EXISTS(
			SELECT 1 FROM order_pickup_collections c WHERE c.order_id=order_alerts.order_id
		))`, id, kind)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	if err != nil || n == 0 {
		return false, err
	}
	sendCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
	err = send(sendCtx, d, id)
	cancel()
	state := "sent"
	if err != nil {
		state = "unknown"
	}
	_, saveErr := store.ExecContext(ctx, "UPDATE order_alerts SET state=? WHERE order_id=? AND kind=? AND state='sending'", state, id, kind)
	if saveErr != nil {
		return false, saveErr
	}
	if err != nil {
		return true, fmt.Errorf("delivery unconfirmed for order %d (%s)", id, kind)
	}
	return true, nil
}

func Run(ctx context.Context, store *sqlite.Store) {
	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()
	for {
		// An interrupted worker could have handed the request to WhatsApp.
		_, err := store.ExecContext(ctx, "UPDATE order_alerts SET state='unknown' WHERE state='sending' AND claimed_at<unixepoch()-300")
		if err != nil {
			log.Printf("order alerts: %v", err)
		} else if os.Getenv("WHATSAPP_ACCESS_TOKEN") != "" && os.Getenv("WHATSAPP_PHONE_NUMBER_ID") != "" {
			send := sendOrderWhatsApp(store)
			for i := 0; i < 16; i++ {
				worked, err := deliver(ctx, store, send)
				if err != nil {
					log.Printf("order alerts: %v", err)
				}
				if !worked {
					break
				}
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
