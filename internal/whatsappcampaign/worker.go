// Package whatsappcampaign delivers marketing campaigns persisted in SQLite.
package whatsappcampaign

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"time"

	"example.com/go-web-app/internal/sqlite"
	"example.com/go-web-app/internal/whatsapp"
)

func Run(ctx context.Context, store *sqlite.Store) {
	tick := time.NewTicker(3 * time.Second)
	defer tick.Stop()
	for ctx.Err() == nil {
		cfg := whatsapp.ConfigFromEnv()
		if cfg.SenderConfigured() && cfg.MarketingEnabled {
			client := whatsapp.NewClient(cfg)
			for i := 0; i < 16 && ctx.Err() == nil; i++ {
				worked, err := DeliverNext(ctx, store, cfg, client)
				if err != nil {
					log.Printf("WhatsApp campaign: %v", err)
				}
				if err != nil || !worked {
					break
				}
			}
		}
		select {
		case <-ctx.Done():
		case <-tick.C:
		}
	}
}

func DeliverNext(ctx context.Context, store *sqlite.Store, cfg whatsapp.Config, client *whatsapp.Client) (bool, error) {
	c, m, err := store.ClaimWhatsAppCampaignMessage(ctx, cfg.PhoneNumberID)
	if err != nil || m.ID == 0 {
		return false, err
	}
	req := whatsapp.TemplateRequest{
		To: m.Phone, Template: c.TemplateName, Language: c.TemplateLanguage,
		Category: whatsapp.CategoryMarketing, TTLSeconds: c.TTLSeconds, ProductPolicy: c.ProductPolicy,
	}
	if c.BodyParam != "" {
		req.Components = []map[string]any{{
			"type":       "body",
			"parameters": []map[string]string{{"type": "text", "text": c.BodyParam}},
		}}
	}

	var status, detail, providerID string
	sendCtx, cancelSend := context.WithTimeout(ctx, 20*time.Second)
	defer cancelSend()
	if c.TargetMode == "test_phone" {
		if !cfg.AllowsMarketingTestPhone(m.Phone) {
			detail = "Test number is no longer authorized. No send attempted."
		} else if optedOut, consentErr := store.IsWhatsAppOptedOut(sendCtx, m.Phone); consentErr != nil {
			detail = "Consent could not be checked. No send attempted."
		} else if optedOut {
			detail = "Recipient opted out before dispatch. No send attempted."
		}
	} else {
		optedIn, consentErr := store.IsWhatsAppOptedIn(sendCtx, m.Phone)
		switch {
		case consentErr != nil:
			detail = "Consent could not be checked. No send attempted."
		case !optedIn:
			detail = "Recipient opted out before dispatch. No send attempted."
		}
	}
	if detail != "" {
		status = "failed"
	} else {
		res, sendErr := client.SendTemplate(sendCtx, req)
		providerID = res.MessageID
		switch {
		case sendErr == nil:
			status = "accepted"
		default:
			status, detail = "unknown", "WhatsApp did not confirm delivery. Check Meta before resending."
			var apiErr *whatsapp.APIError
			if errors.As(sendErr, &apiErr) && apiErr.HTTPStatus >= 400 && apiErr.HTTPStatus < 500 && apiErr.HTTPStatus != http.StatusRequestTimeout {
				status, detail = "failed", apiErr.Error()
			}
		}
	}
	cancelSend()

	saveCtx, cancelSave := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancelSave()
	if err := store.UpdateWhatsAppMessageOutcome(saveCtx, m.ID, providerID, status, detail); err != nil {
		reconcile := fmt.Sprintf("Could not record the %s outcome. Check Meta before resending.", status)
		if providerID != "" {
			reconcile += " Provider message ID: " + providerID
		}
		_, saveErr := store.ExecContext(saveCtx, `UPDATE whatsapp_messages SET error_detail=?,updated_at=unixepoch()
			WHERE id=? AND status='unknown' AND provider_message_id IS NULL`, reconcile, m.ID)
		return true, fmt.Errorf("save outcome for local message %d (provider ID %q): %w", m.ID, providerID, errors.Join(err, saveErr))
	}
	return true, nil
}
