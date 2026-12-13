package sqlite

import (
	"context"
	"database/sql"
	"errors"
)

var ErrNoCampaignRecipients = errors.New("no opted-in campaign recipients")

func (s *Store) QueueWhatsAppCampaign(ctx context.Context, c WhatsAppCampaign, senderID, testPhone string) error {
	if senderID == "" || (c.TargetMode == "test_phone" && testPhone == "") {
		return errors.New("missing campaign sender or test recipient")
	}
	tx, err := s.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	res, err := tx.ExecContext(ctx, `INSERT INTO whatsapp_campaigns(
		template_name,template_language,body_param,ttl_seconds,product_policy,target_mode,created_by,sender_phone_id)
		VALUES(?,?,?,?,?,?,NULLIF(?,0),?)`,
		c.TemplateName, c.TemplateLanguage, c.BodyParam, c.TTLSeconds, c.ProductPolicy, c.TargetMode, c.CreatedBy, senderID)
	if err != nil {
		return err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return err
	}
	res, err = tx.ExecContext(ctx, `INSERT INTO whatsapp_messages(
		campaign_id,phone,template_name,template_language,template_category,api_endpoint,status,ttl_seconds)
		SELECT ?, phone, ?, ?, 'marketing', 'marketing_messages', 'queued', ? FROM (
			SELECT phone FROM whatsapp_marketing_consents WHERE opted_in=1 AND ?='opted_in'
			UNION ALL
			SELECT ? WHERE ?='test_phone'
		) ORDER BY phone`, id, c.TemplateName, c.TemplateLanguage, c.TTLSeconds, c.TargetMode, testPhone, c.TargetMode)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrNoCampaignRecipients
	}
	if _, err := tx.ExecContext(ctx, "UPDATE whatsapp_campaigns SET recipient_count=? WHERE id=?", n, id); err != nil {
		return err
	}
	return tx.Commit()
}

// ClaimWhatsAppCampaignMessage moves a committed message out of the retryable
// queue before sending. A restart cannot know whether a claimed send reached Meta.
func (s *Store) ClaimWhatsAppCampaignMessage(ctx context.Context, senderID string) (WhatsAppCampaign, WhatsAppMessage, error) {
	var c WhatsAppCampaign
	var m WhatsAppMessage
	tx, err := s.BeginTx(ctx, nil)
	if err != nil {
		return c, m, err
	}
	defer tx.Rollback()
	err = tx.QueryRowContext(ctx, `UPDATE whatsapp_messages
		SET status='unknown', error_detail='Dispatch started. Check Meta before resending.', updated_at=unixepoch()
		WHERE id=(SELECT m.id FROM whatsapp_messages m JOIN whatsapp_campaigns c ON c.id=m.campaign_id
			WHERE m.campaign_id IS NOT NULL AND m.status='queued' AND c.sender_phone_id=? AND c.sender_phone_id<>''
			ORDER BY m.id LIMIT 1)
		RETURNING id,campaign_id,phone`, senderID).Scan(&m.ID, &m.CampaignID, &m.Phone)
	if errors.Is(err, sql.ErrNoRows) {
		return c, m, nil
	}
	if err != nil {
		return c, m, err
	}
	err = tx.QueryRowContext(ctx, `SELECT template_name,template_language,body_param,ttl_seconds,product_policy,target_mode
		FROM whatsapp_campaigns WHERE id=?`, m.CampaignID).
		Scan(&c.TemplateName, &c.TemplateLanguage, &c.BodyParam, &c.TTLSeconds, &c.ProductPolicy, &c.TargetMode)
	if err != nil {
		return c, m, err
	}
	return c, m, tx.Commit()
}
