package httpserver

import (
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"html/template"
	"io"
	"log"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"example.com/go-web-app/internal/sqlite"
	"example.com/go-web-app/internal/whatsapp"
)

const (
	whatsappAdminPath = "/admin/whatsapp"
	whatsappInboxPath = "/admin/whatsapp/inbox"
)

var validTemplateName = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,128}$`)

type whatsappTemplateRow struct {
	Name             string
	Language         string
	Category         string
	Endpoint         string
	Source           string
	ReclassifiedFrom string
	PendingCategory  string
	PendingWhen      string
	ConfiguredFor    string
}

type whatsappTimeRow struct {
	Time string
}

type whatsappMessageRow struct {
	sqlite.WhatsAppMessage
	Time string
}

type whatsappCampaignRow struct {
	sqlite.WhatsAppCampaign
	Time string
}

type whatsappEventRow struct {
	sqlite.WhatsAppWebhookEvent
	Time string
}

type whatsappConsentRow struct {
	sqlite.WhatsAppConsent
	Time string
}

type whatsappAdminPage struct {
	Config            whatsapp.Config
	SenderReady       bool
	WebhookReady      bool
	MaskedPhoneID     string
	PolicyDisplay     string
	SharingDisplay    string
	Stats             sqlite.WhatsAppStats
	Templates         []whatsappTemplateRow
	Consents          []whatsappConsentRow
	Campaigns         []whatsappCampaignRow
	Messages          []whatsappMessageRow
	Events            []whatsappEventRow
	Health            *whatsapp.HealthReport
	FormToken         string
	Message           string
	Invalid           bool
	CampaignTemplate  string
	CampaignLanguage  string
	CampaignBodyParam string
	CampaignTTL       string
	CampaignPolicy    string
	CampaignTarget    string
	CampaignTestPhone string
}

var whatsappAdminNotices = map[string]string{
	"template-saved":   "Template routing category saved.",
	"consent-updated":  "WhatsApp marketing preference updated.",
	"campaign-sent":    "Marketing campaign sent via /marketing_messages.",
	"campaign-partial": "Marketing campaign finished with some failed deliveries. Check the delivery log.",
	"campaign-failed":  "Marketing campaign failed for all recipients. Check the delivery log.",
}

func whatsappFormToken(session string) string {
	return hex.EncodeToString(hash("narita:whatsapp-admin:" + session))
}

func registerWhatsApp(mux *http.ServeMux, store *sqlite.Store, views *template.Template) {
	h := &whatsappHTTP{store: store, views: views}
	mux.HandleFunc("GET /webhooks/whatsapp", h.verifyWebhook)
	mux.HandleFunc("POST /webhooks/whatsapp", h.receiveWebhook)
	mux.HandleFunc("GET "+whatsappAdminPath, h.adminPage)
	mux.HandleFunc("GET "+whatsappInboxPath, h.inboxPage)
	mux.HandleFunc("GET "+whatsappInboxPath+"/media/{mediaID}", h.inboxMedia)
	mux.HandleFunc("GET "+whatsappInboxPath+"/contact/vcard", h.downloadContactVCard)
	mux.HandleFunc("POST "+whatsappInboxPath+"/reply", h.replyInbox)
	mux.HandleFunc("POST "+whatsappInboxPath+"/location", h.sendInboxLocation)
	mux.HandleFunc("POST "+whatsappInboxPath+"/template", h.sendInboxTemplate)
	mux.HandleFunc("POST "+whatsappInboxPath+"/contact", h.saveInboxContact)
	mux.HandleFunc("POST "+whatsappInboxPath+"/quick-replies", h.manageQuickReplies)
	mux.HandleFunc("POST "+whatsappInboxPath+"/read", h.markInboxRead)
	mux.HandleFunc("POST "+whatsappAdminPath+"/check", h.checkConnection)
	mux.HandleFunc("POST "+whatsappAdminPath+"/templates", h.saveTemplate)
	mux.HandleFunc("POST "+whatsappAdminPath+"/campaigns", h.sendCampaign)
	mux.HandleFunc("POST "+whatsappAdminPath+"/consents", h.saveConsent)
}

type whatsappHTTP struct {
	store *sqlite.Store
	views *template.Template
}

func (h *whatsappHTTP) verifyWebhook(w http.ResponseWriter, r *http.Request) {
	cfg := whatsapp.ConfigFromEnv()
	q := r.URL.Query()
	mode := q.Get("hub.mode")
	tokenValue := q.Get("hub.verify_token")
	challenge := q.Get("hub.challenge")
	if cfg.WebhookVerifyToken == "" || mode != "subscribe" ||
		subtle.ConstantTimeCompare([]byte(cfg.WebhookVerifyToken), []byte(tokenValue)) != 1 {
		http.Error(w, "Webhook verification failed.", http.StatusForbidden)
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = io.WriteString(w, challenge)
}

func (h *whatsappHTTP) receiveWebhook(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	r.Body = http.MaxBytesReader(w, r.Body, 256*1024)
	raw, err := io.ReadAll(r.Body)
	if err != nil {
		http.Error(w, "Webhook body is invalid.", http.StatusBadRequest)
		return
	}
	cfg := whatsapp.ConfigFromEnv()
	if !whatsapp.VerifyWebhookSignature(cfg.AppSecret, raw, r.Header.Get("X-Hub-Signature-256")) {
		http.Error(w, "Webhook signature verification failed.", http.StatusForbidden)
		return
	}
	events, err := whatsapp.ParseWebhook(raw)
	if err != nil {
		http.Error(w, "Invalid webhook JSON.", http.StatusBadRequest)
		return
	}
	ctx := r.Context()
	for _, ev := range events {
		if (ev.Kind == whatsapp.WebhookEventInboundMessage || ev.Kind == whatsapp.WebhookEventOptOut) &&
			(cfg.PhoneNumberID == "" || ev.PhoneNumberID != cfg.PhoneNumberID) {
			continue
		}
		switch ev.Kind {
		case whatsapp.WebhookEventStatus:
			if ev.PhoneNumberID != "" && (cfg.PhoneNumberID == "" || ev.PhoneNumberID != cfg.PhoneNumberID) {
				continue
			}
			if err := h.store.ApplyWhatsAppStatusWebhook(ctx, ev.ProviderMessageID, ev.Status, ev.PricingCategory, ev.ErrorDetail); err != nil {
				log.Printf("whatsapp webhook status: %v", err)
			}
			_ = h.store.RecordWhatsAppWebhookEvent(ctx, string(ev.Kind), ev.ProviderMessageID, "", ev.Summary)
		case whatsapp.WebhookEventTemplateCategory:
			if err := h.store.RecordTemplateCategoryUpdate(ctx, ev.TemplateName, ev.TemplateLanguage, ev.PreviousCategory, ev.NewCategory, ev.PendingCategory, ev.PendingChangeAt); err != nil {
				log.Printf("whatsapp webhook category: %v", err)
			}
			_ = h.store.RecordWhatsAppWebhookEvent(ctx, string(ev.Kind), "", ev.TemplateName, ev.Summary)
		case whatsapp.WebhookEventTemplateStatus:
			_ = h.store.RecordWhatsAppWebhookEvent(ctx, string(ev.Kind), "", ev.TemplateName, ev.Summary)
		case whatsapp.WebhookEventInboundMessage:
			if phone := normalizedPhone(ev.RecipientPhone); phone != "" {
				inserted, err := h.store.RecordInboundWhatsAppMessageWithMeta(ctx, phone, ev.ContactName, ev.ProviderMessageID, ev.MessageType, ev.MessageBody, ev.MediaID, ev.MediaFilename, ev.ReplyToProviderID, ev.Timestamp)
				if err != nil {
					log.Printf("whatsapp webhook inbound: %v", err)
					http.Error(w, "Could not store inbound message.", http.StatusInternalServerError)
					return
				}
				if inserted {
					_ = h.store.RecordWhatsAppWebhookEvent(ctx, string(ev.Kind), ev.ProviderMessageID, "", ev.Summary)
				}
			}
		case whatsapp.WebhookEventOptOut:
			if phone := normalizedPhone(ev.RecipientPhone); phone != "" {
				if err := h.store.UpsertWhatsAppConsent(ctx, phone, 0, "", false, "webhook_stop"); err != nil {
					log.Printf("whatsapp webhook opt-out: %v", err)
					http.Error(w, "Could not save opt-out.", http.StatusInternalServerError)
					return
				}
			}
			_ = h.store.RecordWhatsAppWebhookEvent(ctx, string(ev.Kind), ev.ProviderMessageID, "", ev.Summary)
		}
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]bool{"ok": true})
}

func (h *whatsappHTTP) verifyAdminWhatsAppCSRF(w http.ResponseWriter, r *http.Request) bool {
	session := readCookieToken(r, sessionCookie)
	if r.Header.Get("Sec-Fetch-Site") == "same-site" ||
		subtle.ConstantTimeCompare([]byte(whatsappFormToken(session)), []byte(r.PostForm.Get("form_token"))) != 1 {
		http.Error(w, "Reopen WhatsApp API and try again.", http.StatusForbidden)
		return false
	}
	return true
}

func (h *whatsappHTTP) requireAdminPost(w http.ResponseWriter, r *http.Request) (int64, bool) {
	actor, _, ok := currentAccount(h.store, r)
	if !ok {
		http.Error(w, "Sign in to continue.", http.StatusUnauthorized)
		return 0, false
	}
	r.Body = http.MaxBytesReader(w, r.Body, 64*1024)
	if err := r.ParseForm(); err != nil {
		http.Error(w, "The form is invalid.", http.StatusBadRequest)
		return 0, false
	}
	if !h.verifyAdminWhatsAppCSRF(w, r) {
		return 0, false
	}
	return actor, true
}

func formatWhatsAppTimestamp(unixSeconds int64) string {
	if unixSeconds <= 0 {
		return ""
	}
	return adminPaymentTime(unixSeconds)
}

func (h *whatsappHTTP) buildAdminPage(r *http.Request, page whatsappAdminPage) whatsappAdminPage {
	cfg := whatsapp.ConfigFromEnv()
	session := readCookieToken(r, sessionCookie)
	page.Config = cfg
	page.SenderReady = cfg.SenderConfigured()
	page.WebhookReady = cfg.WebhookConfigured()
	page.MaskedPhoneID = cfg.MaskedPhoneNumberID()
	page.PolicyDisplay = cfg.MarketingProductPolicy
	if page.PolicyDisplay == "" {
		page.PolicyDisplay = "default"
	}
	page.SharingDisplay = "account default"
	if cfg.MessageActivitySharing != nil {
		if *cfg.MessageActivitySharing {
			page.SharingDisplay = "enabled (true)"
		} else {
			page.SharingDisplay = "disabled (false)"
		}
	}
	page.FormToken = whatsappFormToken(session)
	if page.CampaignTemplate == "" {
		page.CampaignTemplate = cfg.MarketingTemplate
	}
	if page.CampaignLanguage == "" {
		page.CampaignLanguage = cfg.OrderLanguage
	}
	if page.CampaignPolicy == "" {
		page.CampaignPolicy = cfg.MarketingProductPolicy
	}
	if page.CampaignTarget == "" {
		page.CampaignTarget = "opted_in"
	}

	ctx := r.Context()
	page.Stats, _ = h.store.ReadWhatsAppStats(ctx)

	storedTemplates, _ := h.store.ListWhatsAppTemplates(ctx)
	byName := make(map[string]sqlite.WhatsAppTemplate, len(storedTemplates))
	for _, t := range storedTemplates {
		byName[t.Name] = t
	}
	envRoles := map[string]struct {
		role     string
		fallback whatsapp.Category
	}{}
	addRole := func(name, role string, fallback whatsapp.Category) {
		if name == "" {
			return
		}
		if cur, ok := envRoles[name]; ok {
			envRoles[name] = struct {
				role     string
				fallback whatsapp.Category
			}{cur.role + ", " + role, cur.fallback}
			return
		}
		envRoles[name] = struct {
			role     string
			fallback whatsapp.Category
		}{role, fallback}
	}
	addRole(cfg.PaidTemplate, "Order paid (staff)", whatsapp.CategoryUtility)
	addRole(cfg.PickupTemplate, "Pickup ready", whatsapp.CategoryUtility)
	addRole(cfg.DispatchTemplate, "Order dispatched", whatsapp.CategoryUtility)
	addRole(cfg.MarketingTemplate, "Marketing promo", whatsapp.CategoryMarketing)

	seen := make(map[string]bool)
	for _, t := range storedTemplates {
		seen[t.Name] = true
		cat, ok := whatsapp.NormalizeCategory(t.Category)
		if !ok {
			cat = whatsapp.CategoryUtility
		}
		page.Templates = append(page.Templates, whatsappTemplateRow{
			Name:             t.Name,
			Language:         t.Language,
			Category:         string(cat),
			Endpoint:         "/" + string(whatsapp.RouteEndpoint(cat)),
			Source:           t.Source,
			ReclassifiedFrom: t.ReclassifiedFrom,
			PendingCategory:  t.PendingCategory,
			PendingWhen:      formatWhatsAppTimestamp(t.PendingChangeAt),
			ConfiguredFor:    envRoles[t.Name].role,
		})
	}
	for name, info := range envRoles {
		if seen[name] {
			continue
		}
		page.Templates = append(page.Templates, whatsappTemplateRow{
			Name:          name,
			Language:      cfg.OrderLanguage,
			Category:      string(info.fallback),
			Endpoint:      "/" + string(whatsapp.RouteEndpoint(info.fallback)),
			Source:        "env",
			ConfiguredFor: info.role,
		})
	}

	consents, _ := h.store.ListWhatsAppConsents(ctx, 50)
	for _, c := range consents {
		page.Consents = append(page.Consents, whatsappConsentRow{
			WhatsAppConsent: c,
			Time:            formatWhatsAppTimestamp(c.UpdatedAt),
		})
	}
	campaigns, _ := h.store.ListWhatsAppCampaigns(ctx, 10)
	for _, c := range campaigns {
		page.Campaigns = append(page.Campaigns, whatsappCampaignRow{
			WhatsAppCampaign: c,
			Time:             formatWhatsAppTimestamp(c.CreatedAt),
		})
	}
	messages, _ := h.store.ListWhatsAppMessages(ctx, 25)
	for _, m := range messages {
		page.Messages = append(page.Messages, whatsappMessageRow{
			WhatsAppMessage: m,
			Time:            formatWhatsAppTimestamp(m.UpdatedAt),
		})
	}
	events, _ := h.store.ListWhatsAppWebhookEvents(ctx, 15)
	for _, e := range events {
		page.Events = append(page.Events, whatsappEventRow{
			WhatsAppWebhookEvent: e,
			Time:                 formatWhatsAppTimestamp(e.ReceivedAt),
		})
	}
	return page
}

func (h *whatsappHTTP) renderAdmin(w http.ResponseWriter, r *http.Request, status int, page whatsappAdminPage) {
	data := h.buildAdminPage(r, page)
	data.Invalid = status >= 400
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if data.Invalid {
		w.Header().Set("HX-Push-Url", "false")
	}
	w.WriteHeader(status)
	if err := h.views.ExecuteTemplate(w, "whatsapp-admin", data); err != nil {
		log.Printf("whatsapp admin template: %v", err)
	}
}

func (h *whatsappHTTP) adminPage(w http.ResponseWriter, r *http.Request) {
	noticeKey := r.URL.Query().Get("notice")
	h.renderAdmin(w, r, http.StatusOK, whatsappAdminPage{
		Message: whatsappAdminNotices[noticeKey],
	})
}

func (h *whatsappHTTP) checkConnection(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.requireAdminPost(w, r); !ok {
		return
	}
	cfg := whatsapp.ConfigFromEnv()
	if !cfg.SenderConfigured() {
		h.renderAdmin(w, r, http.StatusServiceUnavailable, whatsappAdminPage{
			Message: "WhatsApp Cloud API credentials (WHATSAPP_ACCESS_TOKEN and WHATSAPP_PHONE_NUMBER_ID) are not configured.",
		})
		return
	}
	report, err := whatsapp.NewClient(cfg).CheckHealth(r.Context())
	if err != nil {
		page := whatsappAdminPage{
			Message: err.Error(),
		}
		if report.PhoneID != "" {
			page.Health = &report
		}
		h.renderAdmin(w, r, http.StatusBadGateway, page)
		return
	}
	summary := fmt.Sprintf("Meta Graph API connected (%s, status: %s).", report.DisplayPhoneNumber, report.Status)
	if report.DisplayPhoneNumber == "" {
		summary = fmt.Sprintf("Meta Graph API connected (Phone ID %s, status: %s).", report.PhoneID, report.Status)
	}
	if len(report.Templates) > 0 {
		var approved, pending, rejected int
		for _, t := range report.Templates {
			switch strings.ToUpper(t.Status) {
			case "APPROVED":
				approved++
			case "REJECTED":
				rejected++
			default:
				pending++
			}
		}
		summary += fmt.Sprintf(" Templates: %d approved, %d pending, %d rejected.", approved, pending, rejected)
	} else if cfg.WABAID == "" {
		summary += " Set WHATSAPP_WABA_ID to also inspect template approval status."
	}
	h.renderAdmin(w, r, http.StatusOK, whatsappAdminPage{
		Health:  &report,
		Message: summary,
	})
}

func (h *whatsappHTTP) saveTemplate(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.requireAdminPost(w, r); !ok {
		return
	}
	name := strings.TrimSpace(r.PostForm.Get("name"))
	lang := strings.TrimSpace(r.PostForm.Get("language"))
	if lang == "" {
		lang = whatsapp.ConfigFromEnv().OrderLanguage
	}
	cat, catOK := whatsapp.NormalizeCategory(r.PostForm.Get("category"))
	if !validTemplateName.MatchString(name) || !catOK || len(lang) > 20 {
		h.renderAdmin(w, r, http.StatusBadRequest, whatsappAdminPage{
			Message: "Enter a valid template name (letters, digits, underscores, hyphens), language code, and category.",
		})
		return
	}
	if err := h.store.UpsertWhatsAppTemplate(r.Context(), name, lang, string(cat), "manual"); err != nil {
		http.Error(w, "Could not save template routing.", http.StatusInternalServerError)
		return
	}
	redirectPage(w, r, whatsappAdminPath+"?notice=template-saved")
}

func (h *whatsappHTTP) saveConsent(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.requireAdminPost(w, r); !ok {
		return
	}
	phone := normalizedPhone(r.PostForm.Get("phone"))
	action := r.PostForm.Get("action")
	name := strings.TrimSpace(r.PostForm.Get("customer_name"))
	if phone == "" || (action != "opt_in" && action != "opt_out") {
		h.renderAdmin(w, r, http.StatusBadRequest, whatsappAdminPage{
			Message: "Enter a valid WhatsApp number and action.",
		})
		return
	}
	if err := h.store.UpsertWhatsAppConsent(r.Context(), phone, 0, name, action == "opt_in", "admin"); err != nil {
		http.Error(w, "Could not update consent.", http.StatusInternalServerError)
		return
	}
	redirectPage(w, r, whatsappAdminPath+"?notice=consent-updated")
}

func (h *whatsappHTTP) sendCampaign(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.requireAdminPost(w, r)
	if !ok {
		return
	}
	cfg := whatsapp.ConfigFromEnv()
	tmpl := strings.TrimSpace(r.PostForm.Get("template_name"))
	lang := strings.TrimSpace(r.PostForm.Get("template_language"))
	if lang == "" {
		lang = cfg.OrderLanguage
	}
	bodyParam := strings.TrimSpace(r.PostForm.Get("body_param"))
	rawTTL := strings.TrimSpace(r.PostForm.Get("ttl_seconds"))
	policy := strings.ToUpper(strings.TrimSpace(r.PostForm.Get("product_policy")))
	targetMode := r.PostForm.Get("target_mode")
	testPhoneRaw := strings.TrimSpace(r.PostForm.Get("test_phone"))

	page := whatsappAdminPage{
		CampaignTemplate:  tmpl,
		CampaignLanguage:  lang,
		CampaignBodyParam: bodyParam,
		CampaignTTL:       rawTTL,
		CampaignPolicy:    policy,
		CampaignTarget:    targetMode,
		CampaignTestPhone: testPhoneRaw,
	}

	fail := func(status int, msg string) {
		page.Message = msg
		h.renderAdmin(w, r, status, page)
	}

	if !validTemplateName.MatchString(tmpl) || len(lang) > 20 {
		fail(http.StatusBadRequest, "Enter a valid approved marketing template name and language code.")
		return
	}
	if policy != "" && policy != "STRICT" && policy != "CLOUD_API_FALLBACK" {
		fail(http.StatusBadRequest, "Product policy must be STRICT or CLOUD_API_FALLBACK.")
		return
	}
	var ttl int64
	if rawTTL != "" {
		parsed, err := strconv.ParseInt(rawTTL, 10, 64)
		if err != nil || parsed < whatsapp.MinMarketingTTL || parsed > whatsapp.MaxMarketingTTL {
			fail(http.StatusBadRequest, fmt.Sprintf("Marketing TTL must be between %d and %d seconds.", whatsapp.MinMarketingTTL, whatsapp.MaxMarketingTTL))
			return
		}
		ttl = parsed
	}
	if targetMode != "opted_in" && targetMode != "test_phone" {
		fail(http.StatusBadRequest, "Choose either opted-in recipients or a single test phone.")
		return
	}
	if !cfg.SenderConfigured() {
		fail(http.StatusServiceUnavailable, "WhatsApp Cloud API credentials (WHATSAPP_ACCESS_TOKEN and WHATSAPP_PHONE_NUMBER_ID) are not configured.")
		return
	}
	if !cfg.MarketingEnabled {
		fail(http.StatusServiceUnavailable, "WhatsApp Marketing Messages API is disabled (WHATSAPP_MARKETING_API_ENABLED=false).")
		return
	}

	ctx := r.Context()
	var recipients []string
	if targetMode == "test_phone" {
		phone := normalizedPhone(testPhoneRaw)
		if phone == "" {
			fail(http.StatusBadRequest, "Enter a valid test recipient WhatsApp number.")
			return
		}
		recipients = []string{phone}
	} else {
		consents, err := h.store.ListOptedInWhatsAppConsents(ctx)
		if err != nil {
			http.Error(w, "Could not load opted-in recipients.", http.StatusInternalServerError)
			return
		}
		for _, c := range consents {
			recipients = append(recipients, c.Phone)
		}
		if len(recipients) == 0 {
			fail(http.StatusBadRequest, "There are no opted-in WhatsApp recipients yet.")
			return
		}
	}

	if existingCat, err := h.store.TemplateCategory(ctx, tmpl, ""); err == nil && existingCat == "" {
		_ = h.store.UpsertWhatsAppTemplate(ctx, tmpl, lang, string(whatsapp.CategoryMarketing), "manual")
	}

	effectivePolicy := policy
	if effectivePolicy == "" {
		effectivePolicy = cfg.MarketingProductPolicy
	}
	campaignID, err := h.store.CreateWhatsAppCampaign(ctx, sqlite.WhatsAppCampaign{
		TemplateName:     tmpl,
		TemplateLanguage: lang,
		BodyParam:        bodyParam,
		TTLSeconds:       ttl,
		ProductPolicy:    effectivePolicy,
		TargetMode:       targetMode,
		CreatedBy:        actor,
		RecipientCount:   int64(len(recipients)),
	})
	if err != nil {
		http.Error(w, "Could not record campaign.", http.StatusInternalServerError)
		return
	}

	var components []map[string]any
	if bodyParam != "" {
		components = []map[string]any{{
			"type":       "body",
			"parameters": []map[string]string{{"type": "text", "text": bodyParam}},
		}}
	}

	client := whatsapp.NewClient(cfg)
	var acceptedCount, failedCount int64
	for _, phone := range recipients {
		msgID, _ := h.store.CreateWhatsAppMessage(ctx, sqlite.WhatsAppMessage{
			CampaignID:       campaignID,
			Phone:            phone,
			TemplateName:     tmpl,
			TemplateLanguage: lang,
			TemplateCategory: string(whatsapp.CategoryMarketing),
			APIEndpoint:      string(whatsapp.EndpointMarketingMessages),
			Status:           "queued",
			TTLSeconds:       ttl,
		})
		res, sendErr := client.SendTemplate(ctx, whatsapp.TemplateRequest{
			To:            phone,
			Template:      tmpl,
			Language:      lang,
			Category:      whatsapp.CategoryMarketing,
			Components:    components,
			TTLSeconds:    ttl,
			ProductPolicy: effectivePolicy,
		})
		if sendErr != nil {
			failedCount++
			if msgID > 0 {
				_ = h.store.UpdateWhatsAppMessageOutcome(ctx, msgID, "", "failed", sendErr.Error())
			}
			continue
		}
		acceptedCount++
		if msgID > 0 {
			_ = h.store.UpdateWhatsAppMessageOutcome(ctx, msgID, res.MessageID, "accepted", "")
		}
	}
	_ = h.store.FinishWhatsAppCampaign(ctx, campaignID, acceptedCount, failedCount)

	notice := "campaign-sent"
	if acceptedCount == 0 {
		notice = "campaign-failed"
	} else if failedCount > 0 {
		notice = "campaign-partial"
	}
	redirectPage(w, r, whatsappAdminPath+"?notice="+url.QueryEscape(notice))
}
