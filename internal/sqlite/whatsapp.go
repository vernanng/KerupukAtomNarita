package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"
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
	QueuedCount      int64
	UnknownCount     int64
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
	OptedInCount        int64
	TotalMessages       int64
	DeliveredCount      int64
	FailedCount         int64
	ConversationCount   int64
	UnreadMessagesCount int64
}

type WhatsAppConversation struct {
	Phone                 string
	ProfileName           string
	CustomerName          string
	ContactName           string
	ContactTags           string
	ContactNotes          string
	SavedInPhonebook      bool
	AccountID             int64
	OptedIn               bool
	LastMessagePreview    string
	LastMessageDirection  string
	LastMessageAt         int64
	LastInboundAt         int64
	LastInboundProviderID string
	UnreadCount           int64
	UpdatedAt             int64
}

type WhatsAppInboxMessage struct {
	ID                int64
	Phone             string
	ProviderMessageID string
	ReplyToProviderID string
	Direction         string
	MessageType       string
	Body              string
	MediaID           string
	MediaFilename     string
	Status            string
	ErrorDetail       string
	SentBy            int64
	CreatedAt         int64
	UpdatedAt         int64
}

type WhatsAppContact struct {
	Phone           string
	DisplayName     string
	Tags            string
	Notes           string
	OptedIn         bool
	HasConversation bool
	CreatedAt       int64
	UpdatedAt       int64
}

type WhatsAppQuickReply struct {
	ID        int64
	Title     string
	Shortcut  string
	Body      string
	CreatedAt int64
	UpdatedAt int64
}

type WhatsAppCustomerOrder struct {
	ID             int64
	Status         string
	Method         string
	Total          int64
	TotalKg        int64
	CreatedAt      int64
	StaffSupported bool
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

func (s *Store) ListWhatsAppConsents(ctx context.Context, limit int) ([]WhatsAppConsent, error) {
	if limit <= 0 {
		limit = 100
	}
	rows, err := s.QueryContext(ctx, `SELECT phone,COALESCE(account_id,0),customer_name,opted_in=1,source,updated_at
		FROM whatsapp_marketing_consents ORDER BY updated_at DESC, phone ASC LIMIT ?`, limit)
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

func (s *Store) IsWhatsAppOptedIn(ctx context.Context, phone string) (bool, error) {
	var optedIn bool
	err := s.QueryRowContext(ctx, "SELECT opted_in=1 FROM whatsapp_marketing_consents WHERE phone=?", strings.TrimSpace(phone)).Scan(&optedIn)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return optedIn, err
}

func (s *Store) IsWhatsAppOptedOut(ctx context.Context, phone string) (bool, error) {
	var optedOut bool
	err := s.QueryRowContext(ctx, `SELECT EXISTS(
		SELECT 1 FROM whatsapp_marketing_consents WHERE phone=? AND opted_in=0
	)`, phone).Scan(&optedOut)
	return optedOut, err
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

func consumePendingWhatsAppStatus(ctx context.Context, tx *sql.Tx, providerMessageID, status, errorDetail string) (string, string, string, error) {
	finalStatus := status
	finalPricing := ""
	finalError := errorDetail
	if providerMessageID == "" {
		return finalStatus, finalPricing, finalError, nil
	}
	var pendingStatus, pendingPricing, pendingErr string
	err := tx.QueryRowContext(ctx, `SELECT status,pricing_category,error_detail FROM whatsapp_pending_statuses WHERE provider_message_id=?`, providerMessageID).
		Scan(&pendingStatus, &pendingPricing, &pendingErr)
	if errors.Is(err, sql.ErrNoRows) {
		return finalStatus, finalPricing, finalError, nil
	}
	if err != nil {
		return finalStatus, finalPricing, finalError, err
	}
	if statusRank(pendingStatus) >= statusRank(finalStatus) {
		finalStatus = pendingStatus
	}
	finalPricing = pendingPricing
	if pendingErr != "" {
		finalError = pendingErr
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM whatsapp_pending_statuses WHERE provider_message_id=?`, providerMessageID); err != nil {
		return finalStatus, finalPricing, finalError, err
	}
	return finalStatus, finalPricing, finalError, nil
}

const MaxWhatsAppQuickReplies = 100

var ErrQuickReplyLimit = errors.New("quick reply limit reached")

func applyMessageOutcomeTx(ctx context.Context, tx *sql.Tx, id int64, providerID sql.NullString, finalStatus, finalPricing, finalError string) error {
	if _, err := tx.ExecContext(ctx, `UPDATE whatsapp_messages
		SET provider_message_id=COALESCE(?,provider_message_id),
			status=?,
			pricing_category=CASE WHEN ?<>'' THEN ? ELSE pricing_category END,
			error_detail=?,
			updated_at=unixepoch()
		WHERE id=?`, providerID, finalStatus, finalPricing, finalPricing, finalError, id); err != nil {
		return err
	}
	var orderID sql.NullInt64
	var alertKind string
	if err := tx.QueryRowContext(ctx, `SELECT order_id,order_alert_kind FROM whatsapp_messages WHERE id=?`, id).Scan(&orderID, &alertKind); err == nil && orderID.Valid && alertKind != "" {
		switch finalStatus {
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
	return nil
}

func (s *Store) UpdateWhatsAppMessageOutcome(ctx context.Context, id int64, providerMessageID, status, errorDetail string) error {
	tx, err := s.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	finalStatus, finalPricing, finalError, err := consumePendingWhatsAppStatus(ctx, tx, providerMessageID, status, errorDetail)
	if err != nil {
		return err
	}
	var providerID sql.NullString
	if providerMessageID != "" {
		providerID = sql.NullString{String: providerMessageID, Valid: true}
	}
	if err := applyMessageOutcomeTx(ctx, tx, id, providerID, finalStatus, finalPricing, finalError); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) UpdateWhatsAppTemplateAndInboxOutcome(ctx context.Context, msgLogID, inboxMsgID int64, providerMessageID, status, errorDetail string) error {
	tx, err := s.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	finalStatus, finalPricing, finalError, err := consumePendingWhatsAppStatus(ctx, tx, providerMessageID, status, errorDetail)
	if err != nil {
		return err
	}
	var providerID sql.NullString
	if providerMessageID != "" {
		providerID = sql.NullString{String: providerMessageID, Valid: true}
	}
	if msgLogID > 0 {
		if err := applyMessageOutcomeTx(ctx, tx, msgLogID, providerID, finalStatus, finalPricing, finalError); err != nil {
			return err
		}
	}
	if inboxMsgID > 0 {
		if _, err := tx.ExecContext(ctx, `UPDATE whatsapp_inbox_messages
			SET provider_message_id=COALESCE(?,provider_message_id),
				status=?,
				error_detail=?,
				updated_at=unixepoch()
			WHERE id=?`, providerID, finalStatus, finalError, inboxMsgID); err != nil {
			return err
		}
	}
	return tx.Commit()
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

	var matched bool
	var msgID int64
	var currentStatus, alertKind string
	var orderID sql.NullInt64
	err = tx.QueryRowContext(ctx, `SELECT id,status,order_id,order_alert_kind FROM whatsapp_messages WHERE provider_message_id=?`, providerMessageID).
		Scan(&msgID, &currentStatus, &orderID, &alertKind)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if err == nil {
		matched = true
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
	}

	var inboxID int64
	var inboxStatus string
	err = tx.QueryRowContext(ctx, `SELECT id,status FROM whatsapp_inbox_messages WHERE provider_message_id=?`, providerMessageID).
		Scan(&inboxID, &inboxStatus)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if err == nil {
		matched = true
		nextStatus := inboxStatus
		if statusRank(status) >= statusRank(inboxStatus) && statusRank(status) > 0 {
			nextStatus = status
		}
		if _, err := tx.ExecContext(ctx, `UPDATE whatsapp_inbox_messages
			SET status=?,
				error_detail=CASE WHEN ?<>'' THEN ? ELSE error_detail END,
				updated_at=unixepoch()
			WHERE id=?`, nextStatus, errorDetail, errorDetail, inboxID); err != nil {
			return err
		}
	}

	if !matched && statusRank(status) >= statusRank("sent") {
		var curPending, curPricing, curErr string
		err = tx.QueryRowContext(ctx, `SELECT status,pricing_category,error_detail FROM whatsapp_pending_statuses WHERE provider_message_id=?`, providerMessageID).
			Scan(&curPending, &curPricing, &curErr)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		nextStatus := status
		nextPricing := pricingCategory
		nextErr := errorDetail
		if err == nil {
			if statusRank(curPending) > statusRank(status) {
				nextStatus = curPending
			}
			if nextPricing == "" {
				nextPricing = curPricing
			}
			if nextErr == "" {
				nextErr = curErr
			}
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM whatsapp_pending_statuses WHERE updated_at < unixepoch() - 604800`); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO whatsapp_pending_statuses(provider_message_id,status,pricing_category,error_detail,updated_at)
			VALUES(?,?,?,?,unixepoch())
			ON CONFLICT(provider_message_id) DO UPDATE SET
				status=excluded.status,
				pricing_category=excluded.pricing_category,
				error_detail=excluded.error_detail,
				updated_at=unixepoch()`,
			providerMessageID, nextStatus, nextPricing, nextErr); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *Store) ListWhatsAppCampaigns(ctx context.Context, limit int) ([]WhatsAppCampaign, error) {
	if limit <= 0 {
		limit = 15
	}
	rows, err := s.QueryContext(ctx, `WITH recent AS (
		SELECT * FROM whatsapp_campaigns ORDER BY id DESC LIMIT ?
	)
	SELECT c.id,c.template_name,c.template_language,c.body_param,c.ttl_seconds,c.product_policy,c.target_mode,
		COALESCE(c.created_by,0),c.recipient_count,
		CASE WHEN c.sender_phone_id='' THEN c.accepted_count ELSE COUNT(m.provider_message_id) END,
		CASE WHEN c.sender_phone_id='' THEN c.failed_count ELSE COUNT(CASE WHEN m.status='failed' AND m.provider_message_id IS NULL THEN 1 END) END,
		COUNT(CASE WHEN m.status='queued' AND c.sender_phone_id<>'' THEN 1 END),
		COUNT(CASE WHEN m.status='unknown' OR (m.status='queued' AND c.sender_phone_id='') THEN 1 END),c.created_at
	FROM recent c LEFT JOIN whatsapp_messages m ON m.campaign_id=c.id
	GROUP BY c.id ORDER BY c.id DESC`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []WhatsAppCampaign
	for rows.Next() {
		var c WhatsAppCampaign
		if err := rows.Scan(&c.ID, &c.TemplateName, &c.TemplateLanguage, &c.BodyParam, &c.TTLSeconds, &c.ProductPolicy, &c.TargetMode,
			&c.CreatedBy, &c.RecipientCount, &c.AcceptedCount, &c.FailedCount, &c.QueuedCount, &c.UnknownCount, &c.CreatedAt); err != nil {
			return nil, err
		}
		list = append(list, c)
	}
	return list, rows.Err()
}

func (s *Store) ListWhatsAppMessages(ctx context.Context, limit int, unconfirmed bool, beforeID int64) ([]WhatsAppMessage, error) {
	if limit <= 0 {
		limit = 25
	}
	// A legacy queued send may already have reached Meta before its outcome was saved.
	rows, err := s.QueryContext(ctx, `WITH deliveries AS (
        SELECT m.*,CASE WHEN m.status='queued' AND c.sender_phone_id='' THEN 'unknown' ELSE m.status END AS delivery_status
        FROM whatsapp_messages m LEFT JOIN whatsapp_campaigns c ON c.id=m.campaign_id
    )
    SELECT id,COALESCE(provider_message_id,''),COALESCE(order_id,0),order_alert_kind,
        COALESCE(campaign_id,0),phone,template_name,template_language,template_category,api_endpoint,delivery_status,
        ttl_seconds,pricing_category,error_detail,created_at,updated_at
        FROM deliveries
        WHERE (NOT ? OR (campaign_id IS NOT NULL AND delivery_status='unknown')) AND (?=0 OR id<?)
        ORDER BY id DESC LIMIT ?`, unconfirmed, beforeID, beforeID, limit)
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

// ApplyWhatsAppStop commits the receipt with the opt-out. Older opt_out log
// entries could outlive failed writes, so only committed receipts count.
func (s *Store) ApplyWhatsAppStop(ctx context.Context, phone, messageID, summary string) error {
	if messageID == "" {
		return errors.New("missing WhatsApp STOP message ID")
	}
	tx, err := s.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	result, err := tx.ExecContext(ctx, `INSERT INTO whatsapp_webhook_events(event_kind,provider_message_id,summary)
        SELECT 'opt_out_applied',?,? WHERE NOT EXISTS (
            SELECT 1 FROM whatsapp_webhook_events WHERE event_kind='opt_out_applied' AND provider_message_id=?
        )`, messageID, summary, messageID)
	if err != nil {
		return err
	}
	if n, err := result.RowsAffected(); err != nil || n == 0 {
		return err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO whatsapp_marketing_consents(phone,opted_in,source)
        VALUES(?,0,'webhook_stop') ON CONFLICT(phone) DO UPDATE SET
        opted_in=0,source=excluded.source,updated_at=unixepoch()`, phone); err != nil {
		return err
	}
	return tx.Commit()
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
		(SELECT COUNT(*) FROM whatsapp_messages WHERE status IN ('failed','unknown')),
		(SELECT COUNT(*) FROM whatsapp_conversations),
		(SELECT COALESCE(SUM(unread_count),0) FROM whatsapp_conversations)`).
		Scan(&stats.OptedInCount, &stats.TotalMessages, &stats.DeliveredCount, &stats.FailedCount,
			&stats.ConversationCount, &stats.UnreadMessagesCount)
	return stats, err
}

func truncatePreview(s string, maxRunes int) string {
	cleaned := strings.Join(strings.Fields(s), " ")
	if maxRunes <= 0 || cleaned == "" {
		return cleaned
	}
	runes := []rune(cleaned)
	if len(runes) <= maxRunes {
		return cleaned
	}
	return string(runes[:maxRunes-1]) + "…"
}

// RecordInboundWhatsAppMessage persists an inbound webhook message and updates
// the conversation summary, ignoring duplicate retries by provider_message_id.
func (s *Store) RecordInboundWhatsAppMessage(ctx context.Context, phone, profileName, providerMessageID, messageType, body, mediaID string, sentAt int64) (bool, error) {
	return s.RecordInboundWhatsAppMessageWithMeta(ctx, phone, profileName, providerMessageID, messageType, body, mediaID, "", "", sentAt)
}

// RecordInboundWhatsAppMessageWithMeta persists an inbound webhook message along
// with optional attachment filename and quoted reply message ID.
func (s *Store) RecordInboundWhatsAppMessageWithMeta(ctx context.Context, phone, profileName, providerMessageID, messageType, body, mediaID, mediaFilename, replyToProviderID string, sentAt int64) (bool, error) {
	phone = strings.TrimSpace(phone)
	profileName = strings.TrimSpace(profileName)
	providerMessageID = strings.TrimSpace(providerMessageID)
	messageType = strings.TrimSpace(messageType)
	if messageType == "" {
		messageType = "text"
	}
	body = strings.TrimSpace(body)
	if body == "" {
		body = "[" + messageType + "]"
	}
	mediaID = strings.TrimSpace(mediaID)
	mediaFilename = strings.TrimSpace(mediaFilename)
	replyToProviderID = strings.TrimSpace(replyToProviderID)
	now := time.Now().Unix()
	msgTime := now
	var inboundAt int64
	if sentAt > 0 {
		clamped := sentAt
		if clamped > now {
			clamped = now
		}
		msgTime = clamped
		if messageType != "system" && messageType != "unsupported" && messageType != "unknown" {
			inboundAt = clamped
		}
	}
	preview := truncatePreview(body, 140)

	tx, err := s.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()

	if providerMessageID != "" {
		var exists int
		err := tx.QueryRowContext(ctx, `SELECT 1 FROM whatsapp_inbox_messages WHERE provider_message_id=?`, providerMessageID).Scan(&exists)
		if err == nil {
			if err := tx.Commit(); err != nil {
				return false, err
			}
			return false, nil
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return false, err
		}
	}

	if _, err := tx.ExecContext(ctx, `INSERT INTO whatsapp_conversations(
		phone,profile_name,last_message_preview,last_message_direction,last_message_at,last_inbound_at,last_inbound_provider_id,unread_count,updated_at)
		VALUES(?,?,?,'inbound',?,?,?,1,unixepoch())
		ON CONFLICT(phone) DO UPDATE SET
			profile_name=CASE WHEN excluded.profile_name<>'' THEN excluded.profile_name ELSE whatsapp_conversations.profile_name END,
			last_message_preview=CASE WHEN excluded.last_message_at>=whatsapp_conversations.last_message_at THEN excluded.last_message_preview ELSE whatsapp_conversations.last_message_preview END,
			last_message_direction=CASE WHEN excluded.last_message_at>=whatsapp_conversations.last_message_at THEN 'inbound' ELSE whatsapp_conversations.last_message_direction END,
			last_message_at=MAX(whatsapp_conversations.last_message_at, excluded.last_message_at),
			last_inbound_provider_id=CASE WHEN excluded.last_inbound_at>0 AND excluded.last_inbound_at>=whatsapp_conversations.last_inbound_at AND excluded.last_inbound_provider_id<>'' THEN excluded.last_inbound_provider_id ELSE whatsapp_conversations.last_inbound_provider_id END,
			last_inbound_at=MAX(whatsapp_conversations.last_inbound_at, excluded.last_inbound_at),
			unread_count=whatsapp_conversations.unread_count+1,
			updated_at=unixepoch()`,
		phone, profileName, preview, msgTime, inboundAt, providerMessageID); err != nil {
		return false, err
	}

	var providerID sql.NullString
	if providerMessageID != "" {
		providerID = sql.NullString{String: providerMessageID, Valid: true}
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO whatsapp_inbox_messages(
		phone,provider_message_id,reply_to_provider_id,direction,message_type,body,media_id,media_filename,status,created_at,updated_at)
		VALUES(?,?,?,'inbound',?,?,?,?,'received',?,unixepoch())`,
		phone, providerID, replyToProviderID, messageType, body, mediaID, mediaFilename, msgTime); err != nil {
		return false, err
	}

	if err := tx.Commit(); err != nil {
		return false, err
	}
	return true, nil
}

func (s *Store) CreateOutboundWhatsAppInboxMessage(ctx context.Context, phone, body string, sentBy int64) (int64, error) {
	return s.CreateOutboundWhatsAppInboxMessageWithMeta(ctx, phone, "text", body, "", "", "", sentBy)
}

func (s *Store) CreateOutboundWhatsAppInboxMessageWithMeta(ctx context.Context, phone, messageType, body, mediaID, mediaFilename, replyToProviderID string, sentBy int64) (int64, error) {
	phone = strings.TrimSpace(phone)
	messageType = strings.TrimSpace(messageType)
	if messageType == "" {
		messageType = "text"
	}
	body = strings.TrimSpace(body)
	mediaID = strings.TrimSpace(mediaID)
	mediaFilename = strings.TrimSpace(mediaFilename)
	replyToProviderID = strings.TrimSpace(replyToProviderID)
	preview := truncatePreview(body, 140)
	if preview == "" {
		preview = "[" + messageType + "]"
	}
	now := time.Now().Unix()

	tx, err := s.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()

	if _, err := tx.ExecContext(ctx, `INSERT INTO whatsapp_conversations(
		phone,last_message_preview,last_message_direction,last_message_at,unread_count,updated_at)
		VALUES(?,?,'outbound',?,0,unixepoch())
		ON CONFLICT(phone) DO UPDATE SET
			last_message_preview=excluded.last_message_preview,
			last_message_direction='outbound',
			last_message_at=MAX(whatsapp_conversations.last_message_at, excluded.last_message_at),
			updated_at=unixepoch()`,
		phone, preview, now); err != nil {
		return 0, err
	}

	var staffID sql.NullInt64
	if sentBy > 0 {
		staffID = sql.NullInt64{Int64: sentBy, Valid: true}
	}
	res, err := tx.ExecContext(ctx, `INSERT INTO whatsapp_inbox_messages(
		phone,reply_to_provider_id,direction,message_type,body,media_id,media_filename,status,sent_by,created_at,updated_at)
		VALUES(?,?,'outbound',?,?,?,?,'queued',?,?,unixepoch())`,
		phone, replyToProviderID, messageType, body, mediaID, mediaFilename, staffID, now)
	if err != nil {
		return 0, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return id, nil
}

func (s *Store) UpdateWhatsAppInboxMessageOutcome(ctx context.Context, id int64, providerMessageID, status, errorDetail string) error {
	tx, err := s.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	finalStatus, _, finalError, err := consumePendingWhatsAppStatus(ctx, tx, providerMessageID, status, errorDetail)
	if err != nil {
		return err
	}
	var providerID sql.NullString
	if providerMessageID != "" {
		providerID = sql.NullString{String: providerMessageID, Valid: true}
	}

	if _, err := tx.ExecContext(ctx, `UPDATE whatsapp_inbox_messages
		SET provider_message_id=COALESCE(?,provider_message_id),
			status=?,
			error_detail=?,
			updated_at=unixepoch()
		WHERE id=?`, providerID, finalStatus, finalError, id); err != nil {
		return err
	}
	return tx.Commit()
}

const conversationSelectColumns = `c.phone, c.profile_name,
	COALESCE(
		NULLIF((SELECT a.customer_name FROM accounts a WHERE a.phone=c.phone ORDER BY a.id DESC LIMIT 1),''),
		NULLIF((SELECT a.customer_name FROM registration_contacts rc JOIN accounts a ON a.id=rc.account_id WHERE rc.whatsapp='+'||c.phone ORDER BY a.id DESC LIMIT 1),''),
		NULLIF((SELECT mc.customer_name FROM whatsapp_marketing_consents mc WHERE mc.phone=c.phone),''),
		NULLIF((SELECT o.guest_name FROM orders o WHERE o.contact_phone=c.phone AND COALESCE(o.guest_name,'')<>'' ORDER BY o.id DESC LIMIT 1),''),
		''
	) AS customer_name,
	COALESCE(wc.display_name, '') AS contact_name,
	COALESCE(wc.tags, '') AS contact_tags,
	COALESCE(wc.notes, '') AS contact_notes,
	(wc.phone IS NOT NULL) AS saved_in_phonebook,
	COALESCE(
		(SELECT a.id FROM accounts a WHERE a.phone=c.phone ORDER BY a.id DESC LIMIT 1),
		(SELECT rc.account_id FROM registration_contacts rc WHERE rc.whatsapp='+'||c.phone ORDER BY rc.account_id DESC LIMIT 1),
		(SELECT mc.account_id FROM whatsapp_marketing_consents mc WHERE mc.phone=c.phone AND mc.account_id IS NOT NULL),
		(SELECT o.account_id FROM orders o WHERE o.contact_phone=c.phone AND o.account_id IS NOT NULL ORDER BY o.id DESC LIMIT 1),
		0
	) AS account_id,
	COALESCE((SELECT mc.opted_in=1 FROM whatsapp_marketing_consents mc WHERE mc.phone=c.phone),0) AS opted_in,
	c.last_message_preview, c.last_message_direction, c.last_message_at, c.last_inbound_at, c.last_inbound_provider_id, c.unread_count, c.updated_at`

func scanConversation(scan func(dest ...any) error) (WhatsAppConversation, error) {
	var c WhatsAppConversation
	err := scan(&c.Phone, &c.ProfileName, &c.CustomerName,
		&c.ContactName, &c.ContactTags, &c.ContactNotes, &c.SavedInPhonebook,
		&c.AccountID, &c.OptedIn,
		&c.LastMessagePreview, &c.LastMessageDirection, &c.LastMessageAt, &c.LastInboundAt, &c.LastInboundProviderID,
		&c.UnreadCount, &c.UpdatedAt)
	return c, err
}

func escapeLikePattern(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return r.Replace(s)
}

func normalizePhoneSearchDigits(q string) string {
	s := strings.NewReplacer(" ", "", "-", "", "(", "", ")", "").Replace(strings.TrimSpace(q))
	s = strings.TrimPrefix(s, "+")
	if strings.HasPrefix(s, "0") && len(s) > 1 {
		s = "62" + s[1:]
	}
	if s == "" {
		return ""
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return ""
		}
	}
	return s
}

func (s *Store) ListWhatsAppConversations(ctx context.Context, onlyUnread bool, query string, limit int) ([]WhatsAppConversation, bool, error) {
	if limit <= 0 {
		limit = 50
	}
	var clauses []string
	var args []any
	if onlyUnread {
		clauses = append(clauses, "c.unread_count>0")
	}
	if q := strings.TrimSpace(query); q != "" {
		like := "%" + escapeLikePattern(strings.ToLower(q)) + "%"
		phoneClause := `LOWER(c.phone) LIKE ? ESCAPE '\'`
		phoneArgs := []any{like}
		if digits := normalizePhoneSearchDigits(q); digits != "" && digits != strings.ToLower(q) {
			phoneClause = `(LOWER(c.phone) LIKE ? ESCAPE '\' OR c.phone LIKE ? ESCAPE '\')`
			phoneArgs = append(phoneArgs, "%"+escapeLikePattern(digits)+"%")
		}
		clauses = append(clauses, `(`+phoneClause+`
			OR LOWER(c.profile_name) LIKE ? ESCAPE '\'
			OR LOWER(c.last_message_preview) LIKE ? ESCAPE '\'
			OR LOWER(COALESCE(wc.display_name,'')) LIKE ? ESCAPE '\'
			OR LOWER(COALESCE(wc.tags,'')) LIKE ? ESCAPE '\'
			OR LOWER(COALESCE(wc.notes,'')) LIKE ? ESCAPE '\'
			OR LOWER(COALESCE((SELECT a.customer_name FROM accounts a WHERE a.phone=c.phone ORDER BY a.id DESC LIMIT 1),'')) LIKE ? ESCAPE '\'
			OR LOWER(COALESCE((SELECT a.customer_name FROM registration_contacts rc JOIN accounts a ON a.id=rc.account_id WHERE rc.whatsapp='+'||c.phone ORDER BY a.id DESC LIMIT 1),'')) LIKE ? ESCAPE '\'
			OR LOWER(COALESCE((SELECT mc.customer_name FROM whatsapp_marketing_consents mc WHERE mc.phone=c.phone),'')) LIKE ? ESCAPE '\'
			OR LOWER(COALESCE((SELECT o.guest_name FROM orders o WHERE o.contact_phone=c.phone AND COALESCE(o.guest_name,'')<>'' ORDER BY o.id DESC LIMIT 1),'')) LIKE ? ESCAPE '\'
		)`)
		args = append(args, phoneArgs...)
		for i := 0; i < 9; i++ {
			args = append(args, like)
		}
	}
	where := ""
	if len(clauses) > 0 {
		where = "WHERE " + strings.Join(clauses, " AND ") + " "
	}
	args = append(args, limit+1)
	rows, err := s.QueryContext(ctx, `SELECT `+conversationSelectColumns+`
		FROM whatsapp_conversations c
		LEFT JOIN whatsapp_contacts wc ON wc.phone=c.phone `+where+`ORDER BY c.last_message_at DESC, c.phone ASC LIMIT ?`, args...)
	if err != nil {
		return nil, false, err
	}
	defer rows.Close()
	var list []WhatsAppConversation
	for rows.Next() {
		c, err := scanConversation(rows.Scan)
		if err != nil {
			return nil, false, err
		}
		list = append(list, c)
	}
	if err := rows.Err(); err != nil {
		return nil, false, err
	}
	hasMore := len(list) > limit
	if hasMore {
		list = list[:limit]
	}
	return list, hasMore, nil
}

func (s *Store) GetWhatsAppConversation(ctx context.Context, phone string) (WhatsAppConversation, bool, error) {
	c, err := scanConversation(s.QueryRowContext(ctx, `SELECT `+conversationSelectColumns+`
		FROM whatsapp_conversations c
		LEFT JOIN whatsapp_contacts wc ON wc.phone=c.phone
		WHERE c.phone=?`, strings.TrimSpace(phone)).Scan)
	if errors.Is(err, sql.ErrNoRows) {
		return WhatsAppConversation{}, false, nil
	}
	if err != nil {
		return WhatsAppConversation{}, false, err
	}
	return c, true, nil
}

func (s *Store) MarkWhatsAppConversationRead(ctx context.Context, phone string) (string, error) {
	phone = strings.TrimSpace(phone)
	if phone == "" {
		return "", nil
	}
	var lastInboundID string
	err := s.QueryRowContext(ctx, `UPDATE whatsapp_conversations
		SET unread_count=0, updated_at=unixepoch()
		WHERE phone=?
		RETURNING last_inbound_provider_id`, phone).Scan(&lastInboundID)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return lastInboundID, err
}

func (s *Store) LatestInboundProviderIDUpTo(ctx context.Context, phone string, maxSeenID int64) (string, error) {
	phone = strings.TrimSpace(phone)
	if phone == "" || maxSeenID <= 0 {
		return "", nil
	}
	var providerID string
	err := s.QueryRowContext(ctx, `SELECT COALESCE(provider_message_id,'')
		FROM whatsapp_inbox_messages
		WHERE phone=? AND direction='inbound' AND COALESCE(provider_message_id,'')<>'' AND id<=?
		ORDER BY id DESC LIMIT 1`, phone, maxSeenID).Scan(&providerID)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return providerID, err
}

func (s *Store) MarkWhatsAppConversationReadUpTo(ctx context.Context, phone string, maxSeenID int64) error {
	phone = strings.TrimSpace(phone)
	if phone == "" || maxSeenID <= 0 {
		return nil
	}
	_, err := s.ExecContext(ctx, `UPDATE whatsapp_conversations
		SET unread_count=0, updated_at=unixepoch()
		WHERE phone=?
			AND (SELECT COALESCE(MAX(id),0) FROM whatsapp_inbox_messages WHERE phone=? AND direction='inbound')<=?`,
		phone, phone, maxSeenID)
	return err
}

func (s *Store) ListWhatsAppInboxMessages(ctx context.Context, phone string, limit int) ([]WhatsAppInboxMessage, bool, error) {
	if limit <= 0 {
		limit = 100
	}
	rows, err := s.QueryContext(ctx, `SELECT id,phone,provider_message_id,reply_to_provider_id,direction,message_type,body,media_id,media_filename,status,error_detail,sent_by,created_at,updated_at
		FROM (
			SELECT id,phone,COALESCE(provider_message_id,'') AS provider_message_id,reply_to_provider_id,direction,message_type,body,media_id,media_filename,status,error_detail,COALESCE(sent_by,0) AS sent_by,created_at,updated_at
			FROM whatsapp_inbox_messages
			WHERE phone=?
			ORDER BY created_at DESC, id DESC
			LIMIT ?
		) ORDER BY created_at ASC, id ASC`, strings.TrimSpace(phone), limit+1)
	if err != nil {
		return nil, false, err
	}
	defer rows.Close()
	var list []WhatsAppInboxMessage
	for rows.Next() {
		var m WhatsAppInboxMessage
		if err := rows.Scan(&m.ID, &m.Phone, &m.ProviderMessageID, &m.ReplyToProviderID, &m.Direction, &m.MessageType,
			&m.Body, &m.MediaID, &m.MediaFilename, &m.Status, &m.ErrorDetail, &m.SentBy, &m.CreatedAt, &m.UpdatedAt); err != nil {
			return nil, false, err
		}
		list = append(list, m)
	}
	if err := rows.Err(); err != nil {
		return nil, false, err
	}
	hasOlder := len(list) > limit
	if hasOlder {
		list = list[len(list)-limit:]
	}
	return list, hasOlder, nil
}

func (s *Store) ListOrdersForWhatsAppPhone(ctx context.Context, phone string, limit int) ([]WhatsAppCustomerOrder, error) {
	if limit <= 0 {
		limit = 5
	}
	phone = strings.TrimSpace(phone)
	if phone == "" {
		return nil, nil
	}
	rows, err := s.QueryContext(ctx, `SELECT o.id,o.status,o.method,o.total,o.total_kg,o.created_at,
		(EXISTS(SELECT 1 FROM order_lines l WHERE l.order_id=o.id)
		 AND (o.status IN ('late_paid','pickup_unpaid','paid')
		      OR (o.status='cancelled' AND o.payment_method='at_pickup'))) AS staff_supported
		FROM orders o
		WHERE o.contact_phone=?
			OR o.account_id IN (
				SELECT id FROM accounts WHERE phone=?
				UNION
				SELECT account_id FROM registration_contacts WHERE whatsapp='+'||?
			)
		ORDER BY o.id DESC
		LIMIT ?`, phone, phone, phone, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []WhatsAppCustomerOrder
	for rows.Next() {
		var o WhatsAppCustomerOrder
		if err := rows.Scan(&o.ID, &o.Status, &o.Method, &o.Total, &o.TotalKg, &o.CreatedAt, &o.StaffSupported); err != nil {
			return nil, err
		}
		list = append(list, o)
	}
	return list, rows.Err()
}

func (s *Store) WhatsAppInboxMediaExists(ctx context.Context, mediaID string) (bool, error) {
	mediaID = strings.TrimSpace(mediaID)
	if mediaID == "" {
		return false, nil
	}
	var exists bool
	err := s.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM whatsapp_inbox_messages WHERE media_id=?)`, mediaID).Scan(&exists)
	return exists, err
}

func (s *Store) WhatsAppInboxMessageExistsForPhone(ctx context.Context, phone, providerMessageID string) (bool, error) {
	phone = strings.TrimSpace(phone)
	providerMessageID = strings.TrimSpace(providerMessageID)
	if phone == "" || providerMessageID == "" {
		return false, nil
	}
	var exists bool
	err := s.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM whatsapp_inbox_messages WHERE phone=? AND provider_message_id=?)`, phone, providerMessageID).Scan(&exists)
	return exists, err
}

func (s *Store) EnsureWhatsAppConversation(ctx context.Context, phone string) error {
	phone = strings.TrimSpace(phone)
	if phone == "" {
		return nil
	}
	_, err := s.ExecContext(ctx, `INSERT OR IGNORE INTO whatsapp_conversations(
		phone,last_message_direction,last_message_at,unread_count,updated_at)
		VALUES(?,'outbound',0,0,unixepoch())`, phone)
	return err
}

func (s *Store) UpsertWhatsAppContact(ctx context.Context, phone, displayName, tags, notes string) error {
	phone = strings.TrimSpace(phone)
	displayName = strings.TrimSpace(displayName)
	tags = strings.TrimSpace(tags)
	notes = strings.TrimSpace(notes)
	_, err := s.ExecContext(ctx, `INSERT INTO whatsapp_contacts(phone,display_name,tags,notes,created_at,updated_at)
		VALUES(?,?,?,?,unixepoch(),unixepoch())
		ON CONFLICT(phone) DO UPDATE SET
			display_name=excluded.display_name,
			tags=excluded.tags,
			notes=excluded.notes,
			updated_at=unixepoch()`,
		phone, displayName, tags, notes)
	return err
}

func (s *Store) DeleteWhatsAppContact(ctx context.Context, phone string) error {
	_, err := s.ExecContext(ctx, `DELETE FROM whatsapp_contacts WHERE phone=?`, strings.TrimSpace(phone))
	return err
}

func (s *Store) GetWhatsAppContact(ctx context.Context, phone string) (WhatsAppContact, bool, error) {
	var c WhatsAppContact
	err := s.QueryRowContext(ctx, `SELECT wc.phone, wc.display_name, wc.tags, wc.notes,
		COALESCE((SELECT mc.opted_in=1 FROM whatsapp_marketing_consents mc WHERE mc.phone=wc.phone),0),
		EXISTS(SELECT 1 FROM whatsapp_conversations conv WHERE conv.phone=wc.phone),
		wc.created_at, wc.updated_at
		FROM whatsapp_contacts wc WHERE wc.phone=?`, strings.TrimSpace(phone)).
		Scan(&c.Phone, &c.DisplayName, &c.Tags, &c.Notes, &c.OptedIn, &c.HasConversation, &c.CreatedAt, &c.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return WhatsAppContact{}, false, nil
	}
	if err != nil {
		return WhatsAppContact{}, false, err
	}
	return c, true, nil
}

func (s *Store) ListWhatsAppContacts(ctx context.Context, query string, limit int) ([]WhatsAppContact, error) {
	if limit <= 0 {
		limit = 200
	}
	where := ""
	var args []any
	if q := strings.TrimSpace(query); q != "" {
		like := "%" + escapeLikePattern(strings.ToLower(q)) + "%"
		phoneClause := `LOWER(wc.phone) LIKE ? ESCAPE '\'`
		phoneArgs := []any{like}
		if digits := normalizePhoneSearchDigits(q); digits != "" && digits != strings.ToLower(q) {
			phoneClause = `(LOWER(wc.phone) LIKE ? ESCAPE '\' OR wc.phone LIKE ? ESCAPE '\')`
			phoneArgs = append(phoneArgs, "%"+escapeLikePattern(digits)+"%")
		}
		where = `WHERE (` + phoneClause + `
			OR LOWER(wc.display_name) LIKE ? ESCAPE '\'
			OR LOWER(wc.tags) LIKE ? ESCAPE '\'
			OR LOWER(wc.notes) LIKE ? ESCAPE '\') `
		args = append(args, phoneArgs...)
		args = append(args, like, like, like)
	}
	args = append(args, limit)
	rows, err := s.QueryContext(ctx, `SELECT wc.phone, wc.display_name, wc.tags, wc.notes,
		COALESCE((SELECT mc.opted_in=1 FROM whatsapp_marketing_consents mc WHERE mc.phone=wc.phone),0),
		EXISTS(SELECT 1 FROM whatsapp_conversations conv WHERE conv.phone=wc.phone),
		wc.created_at, wc.updated_at
		FROM whatsapp_contacts wc `+where+`ORDER BY wc.display_name COLLATE NOCASE ASC, wc.phone ASC LIMIT ?`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []WhatsAppContact
	for rows.Next() {
		var c WhatsAppContact
		if err := rows.Scan(&c.Phone, &c.DisplayName, &c.Tags, &c.Notes, &c.OptedIn, &c.HasConversation, &c.CreatedAt, &c.UpdatedAt); err != nil {
			return nil, err
		}
		list = append(list, c)
	}
	return list, rows.Err()
}

func (s *Store) ListWhatsAppQuickReplies(ctx context.Context) ([]WhatsAppQuickReply, error) {
	rows, err := s.QueryContext(ctx, `SELECT id,title,shortcut,body,created_at,updated_at
		FROM whatsapp_quick_replies ORDER BY title COLLATE NOCASE ASC, id ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []WhatsAppQuickReply
	for rows.Next() {
		var q WhatsAppQuickReply
		if err := rows.Scan(&q.ID, &q.Title, &q.Shortcut, &q.Body, &q.CreatedAt, &q.UpdatedAt); err != nil {
			return nil, err
		}
		list = append(list, q)
	}
	return list, rows.Err()
}

func (s *Store) CreateWhatsAppQuickReply(ctx context.Context, title, shortcut, body string) (int64, error) {
	tx, err := s.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()

	var count int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM whatsapp_quick_replies`).Scan(&count); err != nil {
		return 0, err
	}
	if count >= MaxWhatsAppQuickReplies {
		return 0, ErrQuickReplyLimit
	}
	res, err := tx.ExecContext(ctx, `INSERT INTO whatsapp_quick_replies(title,shortcut,body,created_at,updated_at)
		VALUES(?,?,?,unixepoch(),unixepoch())`,
		strings.TrimSpace(title), strings.TrimSpace(shortcut), strings.TrimSpace(body))
	if err != nil {
		return 0, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return id, nil
}

func (s *Store) DeleteWhatsAppQuickReply(ctx context.Context, id int64) error {
	_, err := s.ExecContext(ctx, `DELETE FROM whatsapp_quick_replies WHERE id=?`, id)
	return err
}
