package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"strings"
)

type WhatsAppTemplate struct {
	Name             string
	Language         string
	Category         string
	Source           string
	ReclassifiedFrom string
	PendingCategory  string
	PendingChangeAt  int64
	UpdatedAt        int64
}

type WhatsAppConsent struct {
	Phone        string
	AccountID    int64
	CustomerName string
	OptedIn      bool
	Source       string
	UpdatedAt    int64
}

type WhatsAppCampaign struct {
	ID               int64
	TemplateName     string
	TemplateLanguage string
	BodyParam        string
	TTLSeconds       int64
	ProductPolicy    string
	TargetMode       string
	CreatedBy        int64
	RecipientCount   int64
	AcceptedCount    int64
	FailedCount      int64
	CreatedAt        int64
}

type WhatsAppMessage struct {
	ID                int64
	ProviderMessageID string
	OrderID           int64
	OrderAlertKind    string
	CampaignID        int64
	Phone             string
	TemplateName      string
	TemplateLanguage  string
	TemplateCategory  string
	APIEndpoint       string
	Status            string
	TTLSeconds        int64
	PricingCategory   string
	ErrorDetail       string
	CreatedAt         int64
	UpdatedAt         int64
}

type WhatsAppWebhookEvent struct {
	ID                int64
	EventKind         string
	ProviderMessageID string
	TemplateName      string
	Summary           string
	ReceivedAt        int64
}

type WhatsAppStats struct {
	OptedInCount   int64
	TotalMessages  int64
	DeliveredCount int64
	FailedCount    int64
}

func (s *Store) UpsertWhatsAppTemplate(ctx context.Context, name, language, category, source string) error {
	name = strings.TrimSpace(name)
	language = strings.TrimSpace(language)
	if language == "" {
		language = "id"
	}
	if source == "" {
		source = "manual"
	}
	_, err := s.ExecContext(ctx, `INSERT INTO whatsapp_templates(name,language,category,source,updated_at)
		VALUES(?,?,?,?,unixepoch())
		ON CONFLICT(name) DO UPDATE SET
			language=excluded.language,
			category=excluded.category,
			source=excluded.source,
			reclassified_from=CASE
				WHEN whatsapp_templates.category<>excluded.category THEN whatsapp_templates.category
				ELSE whatsapp_templates.reclassified_from
			END,
			pending_category=CASE WHEN whatsapp_templates.pending_category=excluded.category THEN '' ELSE whatsapp_templates.pending_category END,
			pending_change_at=CASE WHEN whatsapp_templates.pending_category=excluded.category THEN 0 ELSE whatsapp_templates.pending_change_at END,
			updated_at=unixepoch()`,
		name, language, category, source)
	return err
}

// RecordTemplateCategoryUpdate applies completed Meta category changes or records
// a scheduled 24-hour warning without switching the active route early.
func (s *Store) RecordTemplateCategoryUpdate(ctx context.Context, name, language, previousCategory, newCategory, pendingCategory string, pendingAt int64) error {
	name = strings.TrimSpace(name)
	language = strings.TrimSpace(language)
	if language == "" {
		language = "id"
	}
	if previousCategory != "" && newCategory != "" {
		_, err := s.ExecContext(ctx, `INSERT INTO whatsapp_templates(name,language,category,source,reclassified_from,pending_category,pending_change_at,updated_at)
			VALUES(?,?,?,'webhook',?,'',0,unixepoch())
			ON CONFLICT(name) DO UPDATE SET
				language=CASE WHEN excluded.language<>'' THEN excluded.language ELSE whatsapp_templates.language END,
				category=excluded.category,
				source='webhook',
				reclassified_from=excluded.reclassified_from,
				pending_category='',
				pending_change_at=0,
				updated_at=unixepoch()`,
			name, language, newCategory, previousCategory)
		return err
	}
	if pendingCategory != "" {
		active := newCategory
		if active == "" {
			active = "utility"
		}
		_, err := s.ExecContext(ctx, `INSERT INTO whatsapp_templates(name,language,category,source,pending_category,pending_change_at,updated_at)
			VALUES(?,?,?,'webhook',?,?,unixepoch())
			ON CONFLICT(name) DO UPDATE SET
				language=CASE WHEN excluded.language<>'' THEN excluded.language ELSE whatsapp_templates.language END,
				category=CASE WHEN ?<>'' THEN ? ELSE whatsapp_templates.category END,
				pending_category=excluded.pending_category,
				pending_change_at=excluded.pending_change_at,
				updated_at=unixepoch()`,
			name, language, active, pendingCategory, pendingAt, newCategory, newCategory)
		return err
	}
	return nil
}

func (s *Store) TemplateCategory(ctx context.Context, name, fallback string) (string, error) {
	var category string
	err := s.QueryRowContext(ctx, "SELECT category FROM whatsapp_templates WHERE name=?", strings.TrimSpace(name)).Scan(&category)
	if errors.Is(err, sql.ErrNoRows) {
		return fallback, nil
	}
	if err != nil {
		return fallback, err
	}
	return category, nil
}

func (s *Store) ListWhatsAppTemplates(ctx context.Context) ([]WhatsAppTemplate, error) {
	rows, err := s.QueryContext(ctx, `SELECT name,language,category,source,reclassified_from,pending_category,pending_change_at,updated_at
		FROM whatsapp_templates ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []WhatsAppTemplate
	for rows.Next() {
		var t WhatsAppTemplate
		if err := rows.Scan(&t.Name, &t.Language, &t.Category, &t.Source, &t.ReclassifiedFrom, &t.PendingCategory, &t.PendingChangeAt, &t.UpdatedAt); err != nil {
			return nil, err
		}
		list = append(list, t)
	}
	return list, rows.Err()
}

func (s *Store) UpsertWhatsAppConsent(ctx context.Context, phone string, accountID int64, customerName string, optedIn bool, source string) error {
	var acct sql.NullInt64
	if accountID > 0 {
		acct = sql.NullInt64{Int64: accountID, Valid: true}
	}
	optVal := 0
	if optedIn {
		optVal = 1
	}
	_, err := s.ExecContext(ctx, `INSERT INTO whatsapp_marketing_consents(phone,account_id,customer_name,opted_in,source,updated_at)
		VALUES(?,?,?,?,?,unixepoch())
		ON CONFLICT(phone) DO UPDATE SET
			account_id=COALESCE(excluded.account_id, whatsapp_marketing_consents.account_id),
			customer_name=CASE WHEN excluded.customer_name<>'' THEN excluded.customer_name ELSE whatsapp_marketing_consents.customer_name END,
			opted_in=excluded.opted_in,
			source=excluded.source,
			updated_at=unixepoch()`,
		phone, acct, strings.TrimSpace(customerName), optVal, source)
	return err
}

func (s *Store) SetQuoteWhatsAppOptIn(ctx context.Context, quoteID string, optedIn bool) error {
	val := 0
	if optedIn {
		val = 1
	}
	_, err := s.ExecContext(ctx, `INSERT INTO quote_whatsapp_consents(quote_id,opted_in) VALUES(?,?)
		ON CONFLICT(quote_id) DO UPDATE SET opted_in=excluded.opted_in`, quoteID, val)
	return err
}

func (s *Store) QuoteWhatsAppOptIn(ctx context.Context, quoteID string) (bool, error) {
	var optedIn bool
	err := s.QueryRowContext(ctx, "SELECT opted_in=1 FROM quote_whatsapp_consents WHERE quote_id=?", quoteID).Scan(&optedIn)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return optedIn, err
}

func (s *Store) AccountWhatsAppConsent(ctx context.Context, accountID int64) (phone string, optedIn bool, err error) {
	var acctPhone string
	err = s.QueryRowContext(ctx, `SELECT phone,opted_in=1 FROM whatsapp_marketing_consents
		WHERE account_id=? ORDER BY updated_at DESC LIMIT 1`, accountID).Scan(&phone, &optedIn)
	if err == nil {
		return phone, optedIn, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return "", false, err
	}
	err = s.QueryRowContext(ctx, `SELECT COALESCE(
		NULLIF((SELECT whatsapp FROM registration_contacts WHERE account_id=?),''),
		NULLIF((SELECT phone FROM accounts WHERE id=?),''),
		NULLIF((SELECT contact_phone FROM orders WHERE account_id=? AND COALESCE(contact_phone,'')<>'' ORDER BY id DESC LIMIT 1),''),
		'')`, accountID, accountID, accountID).Scan(&acctPhone)
	if err != nil {
		return "", false, err
	}
	if acctPhone == "" {
		return "", false, nil
	}
	err = s.QueryRowContext(ctx, `SELECT opted_in=1 FROM whatsapp_marketing_consents WHERE phone=?`, acctPhone).Scan(&optedIn)
	if errors.Is(err, sql.ErrNoRows) {
		return acctPhone, false, nil
	}
	if err != nil {
		return "", false, err
	}
	return acctPhone, optedIn, nil
}

func (s *Store) ListOptedInWhatsAppConsents(ctx context.Context) ([]WhatsAppConsent, error) {
	return s.listWhatsAppConsents(ctx, true, 500)
}

func (s *Store) ListWhatsAppConsents(ctx context.Context, limit int) ([]WhatsAppConsent, error) {
	return s.listWhatsAppConsents(ctx, false, limit)
}

func (s *Store) listWhatsAppConsents(ctx context.Context, onlyOptedIn bool, limit int) ([]WhatsAppConsent, error) {
	if limit <= 0 {
		limit = 100
	}
	where := ""
	if onlyOptedIn {
		where = "WHERE opted_in=1 "
	}
	rows, err := s.QueryContext(ctx, `SELECT phone,COALESCE(account_id,0),customer_name,opted_in=1,source,updated_at
		FROM whatsapp_marketing_consents `+where+`ORDER BY updated_at DESC, phone ASC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []WhatsAppConsent
	for rows.Next() {
		var c WhatsAppConsent
		if err := rows.Scan(&c.Phone, &c.AccountID, &c.CustomerName, &c.OptedIn, &c.Source, &c.UpdatedAt); err != nil {
			return nil, err
		}
		list = append(list, c)
	}
	return list, rows.Err()
}

func (s *Store) CountOptedInWhatsAppConsents(ctx context.Context) (int64, error) {
	var count int64
	err := s.QueryRowContext(ctx, "SELECT COUNT(*) FROM whatsapp_marketing_consents WHERE opted_in=1").Scan(&count)
	return count, err
}

func (s *Store) CreateWhatsAppMessage(ctx context.Context, m WhatsAppMessage) (int64, error) {
	var orderID, campaignID sql.NullInt64
	var providerID sql.NullString
	if m.OrderID > 0 {
		orderID = sql.NullInt64{Int64: m.OrderID, Valid: true}
	}
	if m.CampaignID > 0 {
		campaignID = sql.NullInt64{Int64: m.CampaignID, Valid: true}
	}
	if m.ProviderMessageID != "" {
		providerID = sql.NullString{String: m.ProviderMessageID, Valid: true}
	}
	res, err := s.ExecContext(ctx, `INSERT INTO whatsapp_messages(
		provider_message_id,order_id,order_alert_kind,campaign_id,phone,template_name,template_language,
		template_category,api_endpoint,status,ttl_seconds,pricing_category,error_detail,created_at,updated_at)
		VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,unixepoch(),unixepoch())`,
		providerID, orderID, m.OrderAlertKind, campaignID, m.Phone, m.TemplateName, m.TemplateLanguage,
		m.TemplateCategory, m.APIEndpoint, m.Status, m.TTLSeconds, m.PricingCategory, m.ErrorDetail)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (s *Store) UpdateWhatsAppMessageOutcome(ctx context.Context, id int64, providerMessageID, status, errorDetail string) error {
	var providerID sql.NullString
	if providerMessageID != "" {
		providerID = sql.NullString{String: providerMessageID, Valid: true}
	}
	_, err := s.ExecContext(ctx, `UPDATE whatsapp_messages
		SET provider_message_id=COALESCE(?,provider_message_id),
			status=?,
			error_detail=?,
			updated_at=unixepoch()
		WHERE id=?`, providerID, status, errorDetail, id)
	return err
}

func statusRank(status string) int {
	switch status {
	case "queued":
		return 1
	case "accepted":
		return 2
	case "sent":
		return 3
	case "delivered":
		return 4
	case "read":
		return 5
	case "failed":
		return 6
	default:
		return 0
	}
}

func (s *Store) ApplyWhatsAppStatusWebhook(ctx context.Context, providerMessageID, status, pricingCategory, errorDetail string) error {
	if providerMessageID == "" {
		return nil
	}
	tx, err := s.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var msgID int64
	var currentStatus, alertKind string
	var orderID sql.NullInt64
	err = tx.QueryRowContext(ctx, `SELECT id,status,order_id,order_alert_kind FROM whatsapp_messages WHERE provider_message_id=?`, providerMessageID).
		Scan(&msgID, &currentStatus, &orderID, &alertKind)
	if errors.Is(err, sql.ErrNoRows) {
		return tx.Commit()
	}
	if err != nil {
		return err
	}

	nextStatus := currentStatus
	if statusRank(status) >= statusRank(currentStatus) && statusRank(status) > 0 {
		nextStatus = status
	}
	_, err = tx.ExecContext(ctx, `UPDATE whatsapp_messages
		SET status=?,
			pricing_category=CASE WHEN ?<>'' THEN ? ELSE pricing_category END,
			error_detail=CASE WHEN ?<>'' THEN ? ELSE error_detail END,
			updated_at=unixepoch()
		WHERE id=?`, nextStatus, pricingCategory, pricingCategory, errorDetail, errorDetail, msgID)
	if err != nil {
		return err
	}

	if orderID.Valid && alertKind != "" {
		switch status {
		case "sent", "delivered", "read":
			if _, err := tx.ExecContext(ctx, "UPDATE order_alerts SET state='sent' WHERE order_id=? AND kind=?", orderID.Int64, alertKind); err != nil {
				return err
			}
		case "failed":
			if _, err := tx.ExecContext(ctx, "UPDATE order_alerts SET state='unknown' WHERE order_id=? AND kind=?", orderID.Int64, alertKind); err != nil {
				return err
			}
		}
	}
	return tx.Commit()
}

func (s *Store) CreateWhatsAppCampaign(ctx context.Context, c WhatsAppCampaign) (int64, error) {
	var createdBy sql.NullInt64
	if c.CreatedBy > 0 {
		createdBy = sql.NullInt64{Int64: c.CreatedBy, Valid: true}
	}
	res, err := s.ExecContext(ctx, `INSERT INTO whatsapp_campaigns(
		template_name,template_language,body_param,ttl_seconds,product_policy,target_mode,created_by,recipient_count,created_at)
		VALUES(?,?,?,?,?,?,?,?,unixepoch())`,
		c.TemplateName, c.TemplateLanguage, c.BodyParam, c.TTLSeconds, c.ProductPolicy, c.TargetMode, createdBy, c.RecipientCount)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (s *Store) FinishWhatsAppCampaign(ctx context.Context, id, acceptedCount, failedCount int64) error {
	_, err := s.ExecContext(ctx, `UPDATE whatsapp_campaigns SET accepted_count=?, failed_count=? WHERE id=?`,
		acceptedCount, failedCount, id)
	return err
}

func (s *Store) ListWhatsAppCampaigns(ctx context.Context, limit int) ([]WhatsAppCampaign, error) {
	if limit <= 0 {
		limit = 15
	}
	rows, err := s.QueryContext(ctx, `SELECT id,template_name,template_language,body_param,ttl_seconds,product_policy,target_mode,
		COALESCE(created_by,0),recipient_count,accepted_count,failed_count,created_at
		FROM whatsapp_campaigns ORDER BY id DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []WhatsAppCampaign
	for rows.Next() {
		var c WhatsAppCampaign
		if err := rows.Scan(&c.ID, &c.TemplateName, &c.TemplateLanguage, &c.BodyParam, &c.TTLSeconds, &c.ProductPolicy, &c.TargetMode,
			&c.CreatedBy, &c.RecipientCount, &c.AcceptedCount, &c.FailedCount, &c.CreatedAt); err != nil {
			return nil, err
		}
		list = append(list, c)
	}
	return list, rows.Err()
}

func (s *Store) ListWhatsAppMessages(ctx context.Context, limit int) ([]WhatsAppMessage, error) {
	if limit <= 0 {
		limit = 25
	}
	rows, err := s.QueryContext(ctx, `SELECT id,COALESCE(provider_message_id,''),COALESCE(order_id,0),order_alert_kind,
		COALESCE(campaign_id,0),phone,template_name,template_language,template_category,api_endpoint,status,
		ttl_seconds,pricing_category,error_detail,created_at,updated_at
		FROM whatsapp_messages ORDER BY id DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []WhatsAppMessage
	for rows.Next() {
		var m WhatsAppMessage
		if err := rows.Scan(&m.ID, &m.ProviderMessageID, &m.OrderID, &m.OrderAlertKind, &m.CampaignID, &m.Phone,
			&m.TemplateName, &m.TemplateLanguage, &m.TemplateCategory, &m.APIEndpoint, &m.Status,
			&m.TTLSeconds, &m.PricingCategory, &m.ErrorDetail, &m.CreatedAt, &m.UpdatedAt); err != nil {
			return nil, err
		}
		list = append(list, m)
	}
	return list, rows.Err()
}

func (s *Store) RecordWhatsAppWebhookEvent(ctx context.Context, kind, providerMessageID, templateName, summary string) error {
	_, err := s.ExecContext(ctx, `INSERT INTO whatsapp_webhook_events(event_kind,provider_message_id,template_name,summary,received_at)
		VALUES(?,?,?,?,unixepoch())`, kind, providerMessageID, templateName, summary)
	return err
}

func (s *Store) ListWhatsAppWebhookEvents(ctx context.Context, limit int) ([]WhatsAppWebhookEvent, error) {
	if limit <= 0 {
		limit = 15
	}
	rows, err := s.QueryContext(ctx, `SELECT id,event_kind,provider_message_id,template_name,summary,received_at
		FROM whatsapp_webhook_events ORDER BY id DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []WhatsAppWebhookEvent
	for rows.Next() {
		var e WhatsAppWebhookEvent
		if err := rows.Scan(&e.ID, &e.EventKind, &e.ProviderMessageID, &e.TemplateName, &e.Summary, &e.ReceivedAt); err != nil {
			return nil, err
		}
		list = append(list, e)
	}
	return list, rows.Err()
}

func (s *Store) ReadWhatsAppStats(ctx context.Context) (WhatsAppStats, error) {
	var stats WhatsAppStats
	err := s.QueryRowContext(ctx, `SELECT
		(SELECT COUNT(*) FROM whatsapp_marketing_consents WHERE opted_in=1),
		(SELECT COUNT(*) FROM whatsapp_messages),
		(SELECT COUNT(*) FROM whatsapp_messages WHERE status IN ('delivered','read')),
		(SELECT COUNT(*) FROM whatsapp_messages WHERE status IN ('failed','unknown'))`).
		Scan(&stats.OptedInCount, &stats.TotalMessages, &stats.DeliveredCount, &stats.FailedCount)
	return stats, err
}
