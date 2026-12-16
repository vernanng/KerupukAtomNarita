package httpserver

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"mime"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"example.com/go-web-app/internal/sqlite"
	"example.com/go-web-app/internal/whatsapp"
)

const (
	whatsappServiceWindowSeconds = 24 * 60 * 60
	maxInboxMultipartBytes       = 12 << 20
)

type whatsappConversationView struct {
	sqlite.WhatsAppConversation
	DisplayName     string
	DisplayPhone    string
	LastTime        string
	WindowOpen      bool
	Selected        bool
	Initials        string
	ThreadHref      string
	ContactTagsList []string
}

type whatsappInboxMessageView struct {
	sqlite.WhatsAppInboxMessage
	Time           string
	Latest         bool
	SenderLabel    string
	ReplyPreview   string
	ReplyToSender  string
	ReplyToPreview string
	ReplyHref      string
}

type whatsappCustomerOrderView struct {
	sqlite.WhatsAppCustomerOrder
	Time     string
	StaffURL string
}

type whatsappContactView struct {
	sqlite.WhatsAppContact
	DisplayPhone     string
	Initials         string
	TagsList         []string
	ThreadHref       string
	VCardHref        string
	OpenThreadAction string
}

type whatsappInboxTemplateOption struct {
	Name     string
	Language string
	Category string
	Label    string
}

type whatsappInboxPage struct {
	SenderReady           bool
	WebhookReady          bool
	MaskedPhoneID         string
	Filter                string
	SearchQuery           string
	Limit                 int
	MessageLimit          int
	HasMore               bool
	HasOlderMessages      bool
	TotalConversations    int64
	UnreadTotal           int64
	SelectedPhone         string
	ActiveConversation    *whatsappConversationView
	Conversations         []whatsappConversationView
	Contacts              []whatsappContactView
	QuickReplies          []sqlite.WhatsAppQuickReply
	TemplateOptions       []whatsappInboxTemplateOption
	Messages              []whatsappInboxMessageView
	LatestMessageID       int64
	CustomerOrders        []whatsappCustomerOrderView
	WindowOpen            bool
	WindowExpiresAt       string
	VCardHref             string
	ReplyDraft            string
	ReplyToMessageID      string
	ReplyToSender         string
	ReplyToPreview        string
	ClearReplyHref        string
	TemplateDraftName     string
	TemplateDraftLanguage string
	TemplateDraftParam    string
	QuickTitleDraft       string
	QuickShortcutDraft    string
	QuickBodyDraft        string
	RefreshHref           string
	BackHref              string
	FilterAllHref         string
	FilterUnreadHref      string
	FilterPhonebookHref   string
	ClearSearchHref       string
	LoadMoreHref          string
	LoadOlderMessagesHref string
	FormToken             string
	Message               string
	Invalid               bool
}

var whatsappInboxNotices = map[string]string{
	"reply-sent":          "Reply sent via WhatsApp Cloud API.",
	"marked-read":         "Read receipt sent to WhatsApp.",
	"location-sent":       "Narita store location sent via WhatsApp Cloud API.",
	"template-sent":       "Approved template sent via WhatsApp Cloud API.",
	"contact-saved":       "Contact saved to Narita phonebook.",
	"contact-deleted":     "Contact removed from Narita phonebook.",
	"quick-reply-saved":   "Quick reply saved.",
	"quick-reply-deleted": "Quick reply removed.",
}

func formatDisplayPhone(phone string) string {
	phone = strings.TrimSpace(phone)
	if phone == "" {
		return ""
	}
	if strings.HasPrefix(phone, "+") {
		return phone
	}
	return "+" + phone
}

func conversationDisplayName(c sqlite.WhatsAppConversation) string {
	for _, candidate := range []string{c.ContactName, c.CustomerName, c.ProfileName} {
		if trimmed := strings.TrimSpace(candidate); trimmed != "" {
			return trimmed
		}
	}
	return formatDisplayPhone(c.Phone)
}

func conversationInitials(name string) string {
	fields := strings.Fields(strings.TrimSpace(name))
	if len(fields) == 0 {
		return "WA"
	}
	first := []rune(fields[0])
	if len(fields) == 1 {
		if len(first) >= 2 && first[0] != '+' {
			return strings.ToUpper(string(first[:2]))
		}
		return strings.ToUpper(string(first[:1]))
	}
	second := []rune(fields[1])
	return strings.ToUpper(string(first[:1]) + string(second[:1]))
}

func normalizeTags(raw string) (string, []string) {
	parts := strings.Split(raw, ",")
	seen := make(map[string]bool)
	var clean []string
	for _, part := range parts {
		tag := strings.Join(strings.Fields(strings.TrimSpace(part)), " ")
		if tag == "" {
			continue
		}
		key := strings.ToLower(tag)
		if seen[key] {
			continue
		}
		seen[key] = true
		clean = append(clean, tag)
		if len(clean) >= 8 {
			break
		}
	}
	return strings.Join(clean, ", "), clean
}

func truncateSnippet(s string, maxRunes int) string {
	cleaned := strings.Join(strings.Fields(strings.TrimSpace(s)), " ")
	if maxRunes <= 0 || cleaned == "" {
		return cleaned
	}
	runes := []rune(cleaned)
	if len(runes) <= maxRunes {
		return cleaned
	}
	return string(runes[:maxRunes-1]) + "…"
}

const (
	defaultInboxConversationLimit = 50
	maxInboxConversationLimit     = 500
	defaultInboxMessageLimit      = 100
	maxInboxMessageLimit          = 1000
)

func parseInboxLimit(raw string, def, maxVal int) int {
	n, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil || n <= def {
		return def
	}
	if n > maxVal {
		return maxVal
	}
	return n
}

func normalizeInboxFilter(raw string) string {
	switch strings.TrimSpace(raw) {
	case "unread":
		return "unread"
	case "phonebook":
		return "phonebook"
	default:
		return "all"
	}
}

func inboxURL(phone, filter, query string, limit, msgLimit int, notice string) string {
	q := url.Values{}
	if phone != "" {
		q.Set("phone", phone)
	}
	switch filter {
	case "unread", "phonebook":
		q.Set("filter", filter)
	}
	if trimmed := strings.TrimSpace(query); trimmed != "" {
		q.Set("q", trimmed)
	}
	if limit > defaultInboxConversationLimit {
		q.Set("limit", strconv.Itoa(limit))
	}
	if msgLimit > defaultInboxMessageLimit {
		q.Set("msg_limit", strconv.Itoa(msgLimit))
	}
	if notice != "" {
		q.Set("notice", notice)
	}
	encoded := q.Encode()
	if encoded == "" {
		return whatsappInboxPath
	}
	return whatsappInboxPath + "?" + encoded
}

func inboxURLWithReply(phone, filter, query string, limit, msgLimit int, replyTo string) string {
	base := inboxURL(phone, filter, query, limit, msgLimit, "")
	replyTo = strings.TrimSpace(replyTo)
	if replyTo == "" {
		return base
	}
	sep := "?"
	if strings.Contains(base, "?") {
		sep = "&"
	}
	return base + sep + "reply_to=" + url.QueryEscape(replyTo)
}

func (h *whatsappHTTP) toConversationView(c sqlite.WhatsAppConversation, selectedPhone, filter, query string, limit int, now int64) whatsappConversationView {
	displayName := conversationDisplayName(c)
	_, tagsList := normalizeTags(c.ContactTags)
	return whatsappConversationView{
		WhatsAppConversation: c,
		DisplayName:          displayName,
		DisplayPhone:         formatDisplayPhone(c.Phone),
		LastTime:             formatWhatsAppTimestamp(c.LastMessageAt),
		WindowOpen:           c.LastInboundAt > 0 && now-c.LastInboundAt < whatsappServiceWindowSeconds,
		Selected:             c.Phone == selectedPhone,
		Initials:             conversationInitials(displayName),
		ThreadHref:           inboxURL(c.Phone, filter, query, limit, defaultInboxMessageLimit, ""),
		ContactTagsList:      tagsList,
	}
}

func (h *whatsappHTTP) listInboxTemplateOptions(ctx context.Context, cfg whatsapp.Config) ([]whatsappInboxTemplateOption, error) {
	stored, err := h.store.ListWhatsAppTemplates(ctx)
	if err != nil {
		return nil, err
	}
	optionsMap := make(map[string]whatsappInboxTemplateOption)
	addOpt := func(name, lang, cat, roleHint string) {
		name = strings.TrimSpace(name)
		if name == "" {
			return
		}
		if lang == "" {
			lang = cfg.OrderLanguage
		}
		if lang == "" {
			lang = "id"
		}
		normCat, ok := whatsapp.NormalizeCategory(cat)
		if !ok {
			normCat = whatsapp.CategoryUtility
		}
		label := fmt.Sprintf("%s (%s · %s)", name, lang, string(normCat))
		if roleHint != "" {
			label = fmt.Sprintf("%s — %s (%s · %s)", name, roleHint, lang, string(normCat))
		}
		optionsMap[name] = whatsappInboxTemplateOption{
			Name:     name,
			Language: lang,
			Category: string(normCat),
			Label:    label,
		}
	}
	for _, t := range stored {
		addOpt(t.Name, t.Language, t.Category, "")
	}
	addEnvRole := func(name, role string, cat whatsapp.Category) {
		name = strings.TrimSpace(name)
		if name == "" {
			return
		}
		if existing, ok := optionsMap[name]; ok {
			addOpt(name, existing.Language, existing.Category, role)
			return
		}
		addOpt(name, cfg.OrderLanguage, string(cat), role)
	}
	addEnvRole(cfg.PaidTemplate, "Order paid", whatsapp.CategoryUtility)
	addEnvRole(cfg.PickupTemplate, "Pickup ready", whatsapp.CategoryUtility)
	addEnvRole(cfg.DispatchTemplate, "Order dispatched", whatsapp.CategoryUtility)
	addEnvRole(cfg.MarketingTemplate, "Marketing promo", whatsapp.CategoryMarketing)

	options := make([]whatsappInboxTemplateOption, 0, len(optionsMap))
	for _, opt := range optionsMap {
		options = append(options, opt)
	}
	sort.Slice(options, func(i, j int) bool {
		return options[i].Name < options[j].Name
	})
	return options, nil
}

func (h *whatsappHTTP) buildInboxPage(r *http.Request, page whatsappInboxPage) (whatsappInboxPage, error) {
	cfg := whatsapp.ConfigFromEnv()
	session := readCookieToken(r, sessionCookie)
	now := time.Now().Unix()
	page.Filter = normalizeInboxFilter(page.Filter)
	page.SearchQuery = strings.TrimSpace(page.SearchQuery)
	if page.Limit <= defaultInboxConversationLimit {
		page.Limit = defaultInboxConversationLimit
	} else if page.Limit > maxInboxConversationLimit {
		page.Limit = maxInboxConversationLimit
	}
	if page.MessageLimit <= defaultInboxMessageLimit {
		page.MessageLimit = defaultInboxMessageLimit
	} else if page.MessageLimit > maxInboxMessageLimit {
		page.MessageLimit = maxInboxMessageLimit
	}
	page.SenderReady = cfg.SenderConfigured()
	page.WebhookReady = cfg.WebhookConfigured()
	page.MaskedPhoneID = cfg.MaskedPhoneNumberID()
	page.FormToken = whatsappFormToken(session)
	page.BackHref = inboxURL("", page.Filter, page.SearchQuery, page.Limit, defaultInboxMessageLimit, "")
	page.FilterAllHref = inboxURL("", "all", page.SearchQuery, page.Limit, defaultInboxMessageLimit, "")
	page.FilterUnreadHref = inboxURL("", "unread", page.SearchQuery, page.Limit, defaultInboxMessageLimit, "")
	page.FilterPhonebookHref = inboxURL("", "phonebook", page.SearchQuery, page.Limit, defaultInboxMessageLimit, "")
	page.ClearSearchHref = inboxURL("", page.Filter, "", page.Limit, defaultInboxMessageLimit, "")

	ctx := r.Context()
	stats, err := h.store.ReadWhatsAppStats(ctx)
	if err != nil {
		return page, err
	}
	page.TotalConversations = stats.ConversationCount
	page.UnreadTotal = stats.UnreadMessagesCount

	quickReplies, err := h.store.ListWhatsAppQuickReplies(ctx)
	if err != nil {
		return page, err
	}
	page.QuickReplies = quickReplies

	templateOpts, err := h.listInboxTemplateOptions(ctx, cfg)
	if err != nil {
		return page, err
	}
	page.TemplateOptions = templateOpts
	if page.TemplateDraftLanguage == "" {
		if page.TemplateDraftName != "" {
			for _, opt := range templateOpts {
				if opt.Name == page.TemplateDraftName {
					page.TemplateDraftLanguage = opt.Language
					break
				}
			}
		}
		if page.TemplateDraftLanguage == "" && len(templateOpts) > 0 {
			page.TemplateDraftLanguage = templateOpts[0].Language
		}
		if page.TemplateDraftLanguage == "" {
			page.TemplateDraftLanguage = cfg.OrderLanguage
		}
		if page.TemplateDraftLanguage == "" {
			page.TemplateDraftLanguage = "id"
		}
	}

	if page.Filter == "phonebook" {
		contacts, err := h.store.ListWhatsAppContacts(ctx, page.SearchQuery, 200)
		if err != nil {
			return page, err
		}
		for _, c := range contacts {
			_, tagsList := normalizeTags(c.Tags)
			name := strings.TrimSpace(c.DisplayName)
			if name == "" {
				name = formatDisplayPhone(c.Phone)
			}
			page.Contacts = append(page.Contacts, whatsappContactView{
				WhatsAppContact: c,
				DisplayPhone:    formatDisplayPhone(c.Phone),
				Initials:        conversationInitials(name),
				TagsList:        tagsList,
				ThreadHref:      inboxURL(c.Phone, "all", "", page.Limit, defaultInboxMessageLimit, ""),
				VCardHref:       whatsappInboxPath + "/contact/vcard?phone=" + url.QueryEscape(c.Phone),
			})
		}
	}

	convs, hasMore, err := h.store.ListWhatsAppConversations(ctx, page.Filter == "unread", page.SearchQuery, page.Limit)
	if err != nil {
		return page, err
	}
	page.HasMore = hasMore && page.Limit < maxInboxConversationLimit
	if page.HasMore {
		nextLimit := page.Limit + defaultInboxConversationLimit
		if nextLimit > maxInboxConversationLimit {
			nextLimit = maxInboxConversationLimit
		}
		page.LoadMoreHref = inboxURL(page.SelectedPhone, page.Filter, page.SearchQuery, nextLimit, page.MessageLimit, "")
	}
	for _, c := range convs {
		page.Conversations = append(page.Conversations, h.toConversationView(c, page.SelectedPhone, page.Filter, page.SearchQuery, page.Limit, now))
	}

	if page.SelectedPhone != "" {
		conv, found, err := h.store.GetWhatsAppConversation(ctx, page.SelectedPhone)
		if err != nil {
			return page, err
		}
		if found {
			view := h.toConversationView(conv, page.SelectedPhone, page.Filter, page.SearchQuery, page.Limit, now)
			page.ActiveConversation = &view
			page.WindowOpen = view.WindowOpen
			if conv.LastInboundAt > 0 {
				page.WindowExpiresAt = formatWhatsAppTimestamp(conv.LastInboundAt + whatsappServiceWindowSeconds)
			}
			page.VCardHref = whatsappInboxPath + "/contact/vcard?phone=" + url.QueryEscape(conv.Phone)
			page.ClearReplyHref = inboxURL(page.SelectedPhone, page.Filter, page.SearchQuery, page.Limit, page.MessageLimit, "")

			msgs, hasOlder, err := h.store.ListWhatsAppInboxMessages(ctx, page.SelectedPhone, page.MessageLimit)
			if err != nil {
				return page, err
			}
			page.HasOlderMessages = hasOlder && page.MessageLimit < maxInboxMessageLimit
			if page.HasOlderMessages {
				nextMsgLimit := page.MessageLimit + defaultInboxMessageLimit
				if nextMsgLimit > maxInboxMessageLimit {
					nextMsgLimit = maxInboxMessageLimit
				}
				page.LoadOlderMessagesHref = inboxURL(page.SelectedPhone, page.Filter, page.SearchQuery, page.Limit, nextMsgLimit, "")
			}

			msgIndex := make(map[string]whatsappInboxMessageView, len(msgs))
			for i, m := range msgs {
				if m.ID > page.LatestMessageID {
					page.LatestMessageID = m.ID
				}
				senderLabel := view.DisplayName
				if m.Direction == "outbound" {
					senderLabel = "You"
				}
				mv := whatsappInboxMessageView{
					WhatsAppInboxMessage: m,
					Time:                 formatWhatsAppTimestamp(m.CreatedAt),
					Latest:               i == len(msgs)-1,
					SenderLabel:          senderLabel,
					ReplyPreview:         truncateSnippet(m.Body, 110),
					ReplyHref:            inboxURLWithReply(page.SelectedPhone, page.Filter, page.SearchQuery, page.Limit, page.MessageLimit, m.ProviderMessageID),
				}
				if m.ProviderMessageID != "" {
					msgIndex[m.ProviderMessageID] = mv
				}
				page.Messages = append(page.Messages, mv)
			}
			for i := range page.Messages {
				replyID := page.Messages[i].ReplyToProviderID
				if replyID == "" {
					continue
				}
				if orig, ok := msgIndex[replyID]; ok {
					page.Messages[i].ReplyToSender = orig.SenderLabel
					page.Messages[i].ReplyToPreview = orig.ReplyPreview
				} else {
					page.Messages[i].ReplyToSender = "Previous message"
					page.Messages[i].ReplyToPreview = "Referenced message"
				}
			}

			if page.ReplyToMessageID != "" {
				if target, ok := msgIndex[page.ReplyToMessageID]; ok {
					page.ReplyToSender = target.SenderLabel
					page.ReplyToPreview = target.ReplyPreview
				} else if exists, err := h.store.WhatsAppInboxMessageExistsForPhone(ctx, page.SelectedPhone, page.ReplyToMessageID); err == nil && exists {
					page.ReplyToSender = "Previous message"
					page.ReplyToPreview = "Referenced message in thread"
				} else {
					page.ReplyToMessageID = ""
				}
			}

			orders, err := h.store.ListOrdersForWhatsAppPhone(ctx, page.SelectedPhone, 5)
			if err != nil {
				return page, err
			}
			for _, o := range orders {
				var staffURL string
				if o.StaffSupported {
					staffURL = staffOrderURL(o.ID)
				}
				page.CustomerOrders = append(page.CustomerOrders, whatsappCustomerOrderView{
					WhatsAppCustomerOrder: o,
					Time:                  formatWhatsAppTimestamp(o.CreatedAt),
					StaffURL:              staffURL,
				})
			}
		} else {
			page.SelectedPhone = ""
			page.ReplyToMessageID = ""
			if page.Message == "" {
				page.Message = "No WhatsApp conversation found for that phone number yet."
			}
		}
	}
	page.RefreshHref = inboxURL(page.SelectedPhone, page.Filter, page.SearchQuery, page.Limit, page.MessageLimit, "")
	return page, nil
}

func (h *whatsappHTTP) renderInbox(w http.ResponseWriter, r *http.Request, status int, page whatsappInboxPage) {
	data, err := h.buildInboxPage(r, page)
	if err != nil {
		log.Printf("whatsapp inbox load: %v", err)
		http.Error(w, "WhatsApp inbox is temporarily unavailable.", http.StatusInternalServerError)
		return
	}
	data.Invalid = status >= 400
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if data.Invalid {
		w.Header().Set("HX-Push-Url", "false")
	}
	w.WriteHeader(status)
	if err := h.views.ExecuteTemplate(w, "whatsapp-inbox", data); err != nil {
		log.Printf("whatsapp inbox template: %v", err)
	}
}

func (h *whatsappHTTP) inboxPage(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	filter := normalizeInboxFilter(q.Get("filter"))
	searchQuery := strings.TrimSpace(q.Get("q"))
	limit := parseInboxLimit(q.Get("limit"), defaultInboxConversationLimit, maxInboxConversationLimit)
	msgLimit := parseInboxLimit(q.Get("msg_limit"), defaultInboxMessageLimit, maxInboxMessageLimit)
	rawPhone := strings.TrimSpace(q.Get("phone"))
	phone := normalizedPhone(rawPhone)
	noticeKey := q.Get("notice")

	page := whatsappInboxPage{
		Filter:           filter,
		SearchQuery:      searchQuery,
		Limit:            limit,
		MessageLimit:     msgLimit,
		SelectedPhone:    phone,
		ReplyToMessageID: strings.TrimSpace(q.Get("reply_to")),
		Message:          whatsappInboxNotices[noticeKey],
	}
	if rawPhone != "" && phone == "" {
		page.Message = "Enter a valid WhatsApp phone number."
	}
	if phone != "" && r.Header.Get("X-Narita-Poll") != "1" && noticeKey == "" {
		_, found, err := h.store.GetWhatsAppConversation(r.Context(), phone)
		if err != nil {
			log.Printf("whatsapp inbox check conversation: %v", err)
			http.Error(w, "WhatsApp inbox is temporarily unavailable.", http.StatusInternalServerError)
			return
		}
		if found {
			if _, err := h.store.MarkWhatsAppConversationRead(r.Context(), phone); err != nil {
				log.Printf("whatsapp inbox clear unread: %v", err)
			}
		}
	}
	h.renderInbox(w, r, http.StatusOK, page)
}

func isDefinitiveAPIRejection(err error) bool {
	var apiErr *whatsapp.APIError
	if !errors.As(err, &apiErr) {
		return false
	}
	return apiErr.HTTPStatus >= 400 && apiErr.HTTPStatus < 500 &&
		apiErr.HTTPStatus != http.StatusRequestTimeout &&
		apiErr.HTTPStatus != http.StatusTooManyRequests
}

func (h *whatsappHTTP) requireAdminInboxPost(w http.ResponseWriter, r *http.Request) (int64, bool) {
	actor, _, ok := currentAccount(h.store, r)
	if !ok {
		http.Error(w, "Sign in to continue.", http.StatusUnauthorized)
		return 0, false
	}
	ct := strings.ToLower(strings.TrimSpace(r.Header.Get("Content-Type")))
	if strings.HasPrefix(ct, "multipart/form-data") {
		r.Body = http.MaxBytesReader(w, r.Body, maxInboxMultipartBytes)
		if err := r.ParseMultipartForm(maxInboxMultipartBytes); err != nil {
			http.Error(w, "The uploaded form exceeds the size limit or is invalid.", http.StatusBadRequest)
			return 0, false
		}
	} else {
		r.Body = http.MaxBytesReader(w, r.Body, 64*1024)
		if err := r.ParseForm(); err != nil {
			http.Error(w, "The form is invalid.", http.StatusBadRequest)
			return 0, false
		}
	}
	if !h.verifyAdminWhatsAppCSRF(w, r) {
		return 0, false
	}
	return actor, true
}

func detectAllowedUploadContentType(data []byte) (contentType, mediaType string, maxBytes int, ok bool) {
	if len(data) == 0 {
		return "", "", 0, false
	}
	detected := http.DetectContentType(data)
	baseType, _, err := mime.ParseMediaType(detected)
	if err != nil {
		baseType = strings.ToLower(strings.TrimSpace(detected))
	}
	baseType = strings.ToLower(baseType)
	if baseType == "application/octet-stream" || baseType == "text/plain" {
		if bytes.HasPrefix(data, []byte("%PDF-")) {
			baseType = "application/pdf"
		}
	}
	mediaType, maxBytes, ok = whatsapp.AllowedUploadMediaLimit(baseType)
	return baseType, mediaType, maxBytes, ok
}

func (h *whatsappHTTP) ackSeenOnSend(ctx context.Context, client *whatsapp.Client, phone string, seenMsgID int64) {
	if seenMsgID <= 0 {
		return
	}
	if err := h.store.MarkWhatsAppConversationReadUpTo(ctx, phone, seenMsgID); err != nil {
		log.Printf("whatsapp inbox ack on send: %v", err)
	}
	if markID, err := h.store.LatestInboundProviderIDUpTo(ctx, phone, seenMsgID); err != nil {
		log.Printf("whatsapp lookup mark-read id: %v", err)
	} else if markID != "" {
		if err := client.MarkRead(ctx, markID); err != nil {
			log.Printf("whatsapp mark read after send: %v", err)
		}
	}
}

func (h *whatsappHTTP) persistInboxSendOutcome(ctx context.Context, client *whatsapp.Client, phone string, msgID, seenMsgID int64, res whatsapp.SendResult, sendErr error, fail func(int, string, bool)) bool {
	persistCtx, cancelPersist := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancelPersist()

	if sendErr != nil {
		if isDefinitiveAPIRejection(sendErr) {
			if err := h.store.UpdateWhatsAppInboxMessageOutcome(persistCtx, msgID, "", "failed", sendErr.Error()); err != nil {
				log.Printf("whatsapp inbox save failed outcome: %v", err)
			}
			fail(http.StatusBadGateway, sendErr.Error(), true)
			return false
		}
		if err := h.store.UpdateWhatsAppInboxMessageOutcome(persistCtx, msgID, "", "unknown", sendErr.Error()); err != nil {
			log.Printf("whatsapp inbox save unknown outcome: %v", err)
		}
		fail(http.StatusBadGateway, "Delivery outcome is uncertain ("+sendErr.Error()+"). Check the message status below before retrying to avoid duplicate messages.", false)
		return false
	}
	if err := h.store.UpdateWhatsAppInboxMessageOutcome(persistCtx, msgID, res.MessageID, "accepted", ""); err != nil {
		log.Printf("whatsapp inbox save accepted outcome (message %s): %v", res.MessageID, err)
		fail(http.StatusInternalServerError, "Message was accepted by WhatsApp (ID "+res.MessageID+"), but saving its delivery record failed. Refresh the thread before retrying.", false)
		return false
	}
	h.ackSeenOnSend(persistCtx, client, phone, seenMsgID)
	return true
}

func (h *whatsappHTTP) validateInboxReplyTarget(ctx context.Context, phone, replyTo string) (string, bool, error) {
	replyTo = strings.TrimSpace(replyTo)
	if replyTo == "" {
		return "", true, nil
	}
	ok, err := h.store.WhatsAppInboxMessageExistsForPhone(ctx, phone, replyTo)
	return replyTo, ok, err
}

func (h *whatsappHTTP) replyInbox(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.requireAdminInboxPost(w, r)
	if !ok {
		return
	}
	phone := normalizedPhone(r.PostForm.Get("phone"))
	rawBody := r.PostForm.Get("body")
	body := strings.TrimSpace(rawBody)
	replyToRaw := strings.TrimSpace(r.PostForm.Get("reply_to"))
	filter := normalizeInboxFilter(r.PostForm.Get("filter"))
	searchQuery := strings.TrimSpace(r.PostForm.Get("q"))
	limit := parseInboxLimit(r.PostForm.Get("limit"), defaultInboxConversationLimit, maxInboxConversationLimit)
	msgLimit := parseInboxLimit(r.PostForm.Get("msg_limit"), defaultInboxMessageLimit, maxInboxMessageLimit)
	seenMsgID, _ := strconv.ParseInt(strings.TrimSpace(r.PostForm.Get("seen_msg_id")), 10, 64)

	page := whatsappInboxPage{
		Filter:           filter,
		SearchQuery:      searchQuery,
		Limit:            limit,
		MessageLimit:     msgLimit,
		SelectedPhone:    phone,
		ReplyDraft:       rawBody,
		ReplyToMessageID: replyToRaw,
	}
	fail := func(status int, msg string, keepDraft bool) {
		if !keepDraft {
			page.ReplyDraft = ""
		}
		page.Message = msg
		h.renderInbox(w, r, status, page)
	}

	if phone == "" {
		fail(http.StatusBadRequest, "Select a valid customer conversation to reply.", true)
		return
	}

	var attachmentBytes []byte
	var attachmentName string
	var hasAttachment bool
	if r.MultipartForm != nil {
		if files := r.MultipartForm.File["attachment"]; len(files) > 0 {
			fh := files[0]
			if fh.Size == 0 && fh.Filename == "" {
				// Empty file input submitted alongside text.
			} else {
				hasAttachment = true
				attachmentName = strings.TrimSpace(fh.Filename)
				f, err := fh.Open()
				if err != nil {
					fail(http.StatusBadRequest, "Could not read uploaded attachment.", true)
					return
				}
				data, readErr := io.ReadAll(io.LimitReader(f, whatsapp.MaxDocumentUploadBytes+1))
				_ = f.Close()
				if readErr != nil {
					fail(http.StatusBadRequest, "Could not read uploaded attachment.", true)
					return
				}
				attachmentBytes = data
			}
		}
	}

	var detectedContentType, detectedMediaType string
	if hasAttachment {
		var maxBytes int
		var allowed bool
		detectedContentType, detectedMediaType, maxBytes, allowed = detectAllowedUploadContentType(attachmentBytes)
		if !allowed {
			fail(http.StatusBadRequest, "Only JPEG or PNG images (max 5 MB) and PDF documents (max 10 MB) are allowed.", true)
			return
		}
		if len(attachmentBytes) > maxBytes {
			fail(http.StatusBadRequest, fmt.Sprintf("Uploaded %s exceeds the %d MB limit.", detectedMediaType, maxBytes>>20), true)
			return
		}
		if utf8.RuneCountInString(body) > whatsapp.MaxCaptionRunes {
			fail(http.StatusBadRequest, "Attachment caption must be 1024 characters or fewer.", true)
			return
		}
	} else if body == "" || utf8.RuneCountInString(body) > whatsapp.MaxTextBodyRunes {
		fail(http.StatusBadRequest, "Enter a reply between 1 and 4096 characters, or attach an image or PDF.", true)
		return
	}

	cfg := whatsapp.ConfigFromEnv()
	if !cfg.SenderConfigured() {
		fail(http.StatusServiceUnavailable, "WhatsApp Cloud API credentials (WHATSAPP_ACCESS_TOKEN and WHATSAPP_PHONE_NUMBER_ID) are not configured.", true)
		return
	}

	ctx := r.Context()
	replyTo, replyValid, err := h.validateInboxReplyTarget(ctx, phone, replyToRaw)
	if err != nil {
		http.Error(w, "Could not verify replied message.", http.StatusInternalServerError)
		return
	}
	if !replyValid {
		fail(http.StatusBadRequest, "Quoted message was not found in this conversation.", true)
		return
	}

	conv, found, err := h.store.GetWhatsAppConversation(ctx, phone)
	if err != nil {
		http.Error(w, "Could not load conversation.", http.StatusInternalServerError)
		return
	}
	now := time.Now().Unix()
	if !found || conv.LastInboundAt <= 0 || now-conv.LastInboundAt < 0 || now-conv.LastInboundAt >= whatsappServiceWindowSeconds {
		fail(http.StatusBadRequest, "Meta's 24-hour customer service window is closed because no inbound message was received in the last 24 hours. A free-form reply cannot be sent until the customer sends a new message (send an approved template below to invite a reply).", true)
		return
	}

	client := whatsapp.NewClient(cfg)
	if hasAttachment {
		mediaID, uploadErr := client.UploadMedia(ctx, attachmentName, detectedContentType, attachmentBytes)
		if uploadErr != nil {
			fail(http.StatusBadGateway, "Could not upload attachment to WhatsApp: "+uploadErr.Error(), true)
			return
		}
		prefix := "[Image]"
		if detectedMediaType == "document" {
			prefix = "[Document]"
			if attachmentName != "" {
				prefix = "[Document: " + attachmentName + "]"
			}
		}
		storedBody := prefix
		if body != "" {
			storedBody = prefix + " " + body
		}
		msgID, err := h.store.CreateOutboundWhatsAppInboxMessageWithMeta(ctx, phone, detectedMediaType, storedBody, mediaID, attachmentName, replyTo, actor)
		if err != nil {
			http.Error(w, "Could not save attachment reply.", http.StatusInternalServerError)
			return
		}
		res, sendErr := client.SendMedia(ctx, whatsapp.MediaSendRequest{
			To:               phone,
			MediaType:        detectedMediaType,
			MediaID:          mediaID,
			Caption:          body,
			Filename:         attachmentName,
			ReplyToMessageID: replyTo,
		})
		if !h.persistInboxSendOutcome(ctx, client, phone, msgID, seenMsgID, res, sendErr, fail) {
			return
		}
		redirectPage(w, r, inboxURL(phone, filter, searchQuery, limit, msgLimit, "reply-sent"))
		return
	}

	msgID, err := h.store.CreateOutboundWhatsAppInboxMessageWithMeta(ctx, phone, "text", body, "", "", replyTo, actor)
	if err != nil {
		http.Error(w, "Could not save reply.", http.StatusInternalServerError)
		return
	}
	res, sendErr := client.SendText(ctx, whatsapp.TextRequest{
		To:               phone,
		Body:             body,
		ReplyToMessageID: replyTo,
	})
	if !h.persistInboxSendOutcome(ctx, client, phone, msgID, seenMsgID, res, sendErr, fail) {
		return
	}
	redirectPage(w, r, inboxURL(phone, filter, searchQuery, limit, msgLimit, "reply-sent"))
}

func (h *whatsappHTTP) sendInboxLocation(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.requireAdminPost(w, r)
	if !ok {
		return
	}
	phone := normalizedPhone(r.PostForm.Get("phone"))
	replyToRaw := strings.TrimSpace(r.PostForm.Get("reply_to"))
	filter := normalizeInboxFilter(r.PostForm.Get("filter"))
	searchQuery := strings.TrimSpace(r.PostForm.Get("q"))
	limit := parseInboxLimit(r.PostForm.Get("limit"), defaultInboxConversationLimit, maxInboxConversationLimit)
	msgLimit := parseInboxLimit(r.PostForm.Get("msg_limit"), defaultInboxMessageLimit, maxInboxMessageLimit)
	seenMsgID, _ := strconv.ParseInt(strings.TrimSpace(r.PostForm.Get("seen_msg_id")), 10, 64)

	page := whatsappInboxPage{
		Filter:           filter,
		SearchQuery:      searchQuery,
		Limit:            limit,
		MessageLimit:     msgLimit,
		SelectedPhone:    phone,
		ReplyToMessageID: replyToRaw,
	}
	fail := func(status int, msg string, _ bool) {
		page.Message = msg
		h.renderInbox(w, r, status, page)
	}
	if phone == "" {
		fail(http.StatusBadRequest, "Select a valid customer conversation.", false)
		return
	}
	cfg := whatsapp.ConfigFromEnv()
	if !cfg.SenderConfigured() {
		fail(http.StatusServiceUnavailable, "WhatsApp Cloud API credentials (WHATSAPP_ACCESS_TOKEN and WHATSAPP_PHONE_NUMBER_ID) are not configured.", false)
		return
	}
	ctx := r.Context()
	replyTo, replyValid, err := h.validateInboxReplyTarget(ctx, phone, replyToRaw)
	if err != nil {
		http.Error(w, "Could not verify replied message.", http.StatusInternalServerError)
		return
	}
	if !replyValid {
		fail(http.StatusBadRequest, "Quoted message was not found in this conversation.", false)
		return
	}
	conv, found, err := h.store.GetWhatsAppConversation(ctx, phone)
	if err != nil {
		http.Error(w, "Could not load conversation.", http.StatusInternalServerError)
		return
	}
	now := time.Now().Unix()
	if !found || conv.LastInboundAt <= 0 || now-conv.LastInboundAt < 0 || now-conv.LastInboundAt >= whatsappServiceWindowSeconds {
		fail(http.StatusBadRequest, "Meta's 24-hour customer service window is closed because no inbound message was received in the last 24 hours. Send an approved template below to invite a reply.", false)
		return
	}
	shop, err := h.store.Shop(ctx)
	if err != nil {
		http.Error(w, "Could not load Narita store location.", http.StatusInternalServerError)
		return
	}
	address := strings.Trim(strings.Join([]string{strings.TrimSpace(shop.Street), strings.TrimSpace(shop.Area)}, ", "), ", ")
	storedBody := fmt.Sprintf("[Location: %s — %s]", shop.Name, address)
	msgID, err := h.store.CreateOutboundWhatsAppInboxMessageWithMeta(ctx, phone, "location", storedBody, "", "", replyTo, actor)
	if err != nil {
		http.Error(w, "Could not save store location message.", http.StatusInternalServerError)
		return
	}
	client := whatsapp.NewClient(cfg)
	res, sendErr := client.SendLocation(ctx, whatsapp.LocationRequest{
		To:               phone,
		Latitude:         shopGeoLatitude,
		Longitude:        shopGeoLongitude,
		Name:             shop.Name,
		Address:          address,
		ReplyToMessageID: replyTo,
	})
	if !h.persistInboxSendOutcome(ctx, client, phone, msgID, seenMsgID, res, sendErr, fail) {
		return
	}
	redirectPage(w, r, inboxURL(phone, filter, searchQuery, limit, msgLimit, "location-sent"))
}

func (h *whatsappHTTP) resolveInboxTemplateCategory(ctx context.Context, cfg whatsapp.Config, name string) (whatsapp.Category, bool, error) {
	storedCat, err := h.store.TemplateCategory(ctx, name, "")
	if err != nil {
		return "", false, err
	}
	if cat, ok := whatsapp.NormalizeCategory(storedCat); ok {
		return cat, true, nil
	}
	switch {
	case name != "" && name == cfg.MarketingTemplate:
		return whatsapp.CategoryMarketing, true, nil
	case name != "" && (name == cfg.PaidTemplate || name == cfg.PickupTemplate || name == cfg.DispatchTemplate):
		return whatsapp.CategoryUtility, true, nil
	default:
		return "", false, nil
	}
}

func (h *whatsappHTTP) sendInboxTemplate(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.requireAdminPost(w, r)
	if !ok {
		return
	}
	cfg := whatsapp.ConfigFromEnv()
	phone := normalizedPhone(r.PostForm.Get("phone"))
	tmpl := strings.TrimSpace(r.PostForm.Get("template_name"))
	lang := strings.TrimSpace(r.PostForm.Get("template_language"))
	if lang == "" {
		lang = cfg.OrderLanguage
		if lang == "" {
			lang = "id"
		}
	}
	bodyParam := strings.TrimSpace(r.PostForm.Get("body_param"))
	filter := normalizeInboxFilter(r.PostForm.Get("filter"))
	searchQuery := strings.TrimSpace(r.PostForm.Get("q"))
	limit := parseInboxLimit(r.PostForm.Get("limit"), defaultInboxConversationLimit, maxInboxConversationLimit)
	msgLimit := parseInboxLimit(r.PostForm.Get("msg_limit"), defaultInboxMessageLimit, maxInboxMessageLimit)

	page := whatsappInboxPage{
		Filter:                filter,
		SearchQuery:           searchQuery,
		Limit:                 limit,
		MessageLimit:          msgLimit,
		SelectedPhone:         phone,
		TemplateDraftName:     tmpl,
		TemplateDraftLanguage: lang,
		TemplateDraftParam:    bodyParam,
	}
	fail := func(status int, msg string) {
		page.Message = msg
		h.renderInbox(w, r, status, page)
	}
	if phone == "" {
		fail(http.StatusBadRequest, "Select a valid customer conversation.")
		return
	}
	if !validTemplateName.MatchString(tmpl) || len(lang) > 20 {
		fail(http.StatusBadRequest, "Choose a valid approved template name and language code.")
		return
	}
	if utf8.RuneCountInString(bodyParam) > 500 {
		fail(http.StatusBadRequest, "Template parameter must be 500 characters or fewer.")
		return
	}
	if !cfg.SenderConfigured() {
		fail(http.StatusServiceUnavailable, "WhatsApp Cloud API credentials (WHATSAPP_ACCESS_TOKEN and WHATSAPP_PHONE_NUMBER_ID) are not configured.")
		return
	}

	ctx := r.Context()
	cat, catKnown, err := h.resolveInboxTemplateCategory(ctx, cfg, tmpl)
	if err != nil {
		http.Error(w, "Could not verify template routing category.", http.StatusInternalServerError)
		return
	}
	if !catKnown {
		fail(http.StatusBadRequest, "Save this template's category under API & Campaigns before sending it from the inbox.")
		return
	}
	if cat == whatsapp.CategoryMarketing {
		if !cfg.MarketingEnabled {
			fail(http.StatusServiceUnavailable, "WhatsApp Marketing Messages API is disabled (WHATSAPP_MARKETING_API_ENABLED=false).")
			return
		}
		optedIn, err := h.store.IsWhatsAppOptedIn(ctx, phone)
		if err != nil {
			http.Error(w, "Could not verify marketing consent.", http.StatusInternalServerError)
			return
		}
		if !optedIn {
			fail(http.StatusBadRequest, "Marketing templates can only be sent to contacts who opted in to Narita promos.")
			return
		}
	}

	if err := h.store.EnsureWhatsAppConversation(ctx, phone); err != nil {
		http.Error(w, "Could not open conversation.", http.StatusInternalServerError)
		return
	}

	storedBody := "[Template: " + tmpl + "]"
	if bodyParam != "" {
		storedBody += " " + bodyParam
	}
	inboxMsgID, err := h.store.CreateOutboundWhatsAppInboxMessageWithMeta(ctx, phone, "template", storedBody, "", "", "", actor)
	if err != nil {
		http.Error(w, "Could not record template message.", http.StatusInternalServerError)
		return
	}
	logMsgID, _ := h.store.CreateWhatsAppMessage(ctx, sqlite.WhatsAppMessage{
		Phone:            phone,
		TemplateName:     tmpl,
		TemplateLanguage: lang,
		TemplateCategory: string(cat),
		APIEndpoint:      string(whatsapp.RouteEndpoint(cat)),
		Status:           "queued",
	})

	var components []map[string]any
	if bodyParam != "" {
		components = []map[string]any{{
			"type":       "body",
			"parameters": []map[string]string{{"type": "text", "text": bodyParam}},
		}}
	}

	res, sendErr := whatsapp.NewClient(cfg).SendTemplate(ctx, whatsapp.TemplateRequest{
		To:            phone,
		Template:      tmpl,
		Language:      lang,
		Category:      cat,
		Components:    components,
		ProductPolicy: cfg.MarketingProductPolicy,
	})
	persistCtx, cancelPersist := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancelPersist()

	if sendErr != nil {
		status := "unknown"
		if isDefinitiveAPIRejection(sendErr) {
			status = "failed"
		}
		if err := h.store.UpdateWhatsAppTemplateAndInboxOutcome(persistCtx, logMsgID, inboxMsgID, "", status, sendErr.Error()); err != nil {
			log.Printf("whatsapp inbox template save error: %v", err)
		}
		fail(http.StatusBadGateway, sendErr.Error())
		return
	}
	if err := h.store.UpdateWhatsAppTemplateAndInboxOutcome(persistCtx, logMsgID, inboxMsgID, res.MessageID, "accepted", ""); err != nil {
		log.Printf("whatsapp inbox template accepted save error (message %s): %v", res.MessageID, err)
		fail(http.StatusInternalServerError, "Template was accepted by WhatsApp (ID "+res.MessageID+"), but saving its delivery record failed. Refresh before retrying.")
		return
	}
	redirectPage(w, r, inboxURL(phone, filter, searchQuery, limit, msgLimit, "template-sent"))
}

func (h *whatsappHTTP) saveInboxContact(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.requireAdminPost(w, r); !ok {
		return
	}
	phone := normalizedPhone(r.PostForm.Get("phone"))
	action := strings.TrimSpace(r.PostForm.Get("action"))
	displayName := strings.TrimSpace(r.PostForm.Get("display_name"))
	rawTags := strings.TrimSpace(r.PostForm.Get("tags"))
	notes := strings.TrimSpace(r.PostForm.Get("notes"))
	openThread := r.PostForm.Get("open_thread") == "1"
	filter := normalizeInboxFilter(r.PostForm.Get("filter"))
	searchQuery := strings.TrimSpace(r.PostForm.Get("q"))
	limit := parseInboxLimit(r.PostForm.Get("limit"), defaultInboxConversationLimit, maxInboxConversationLimit)
	msgLimit := parseInboxLimit(r.PostForm.Get("msg_limit"), defaultInboxMessageLimit, maxInboxMessageLimit)

	page := whatsappInboxPage{
		Filter:        filter,
		SearchQuery:   searchQuery,
		Limit:         limit,
		MessageLimit:  msgLimit,
		SelectedPhone: phone,
	}
	if filter == "phonebook" && !openThread {
		page.SelectedPhone = ""
	}
	fail := func(status int, msg string) {
		page.Message = msg
		h.renderInbox(w, r, status, page)
	}

	if phone == "" {
		fail(http.StatusBadRequest, "Enter a valid WhatsApp phone number (for example 0812... or +62812...).")
		return
	}
	ctx := r.Context()
	if action == "open" {
		if err := h.store.EnsureWhatsAppConversation(ctx, phone); err != nil {
			http.Error(w, "Could not open contact thread.", http.StatusInternalServerError)
			return
		}
		redirectPage(w, r, inboxURL(phone, "all", searchQuery, limit, msgLimit, ""))
		return
	}
	if action == "delete" {
		if err := h.store.DeleteWhatsAppContact(ctx, phone); err != nil {
			http.Error(w, "Could not delete phonebook contact.", http.StatusInternalServerError)
			return
		}
		targetPhone := phone
		if filter == "phonebook" {
			targetPhone = ""
		}
		redirectPage(w, r, inboxURL(targetPhone, filter, searchQuery, limit, msgLimit, "contact-deleted"))
		return
	}

	if displayName == "" || utf8.RuneCountInString(displayName) > 100 {
		fail(http.StatusBadRequest, "Enter a contact name between 1 and 100 characters.")
		return
	}
	normTags, _ := normalizeTags(rawTags)
	if utf8.RuneCountInString(normTags) > 120 {
		fail(http.StatusBadRequest, "Keep phonebook tags under 120 characters.")
		return
	}
	if utf8.RuneCountInString(notes) > 500 {
		fail(http.StatusBadRequest, "Keep phonebook notes under 500 characters.")
		return
	}
	if err := h.store.UpsertWhatsAppContact(ctx, phone, displayName, normTags, notes); err != nil {
		http.Error(w, "Could not save phonebook contact.", http.StatusInternalServerError)
		return
	}
	if openThread {
		if err := h.store.EnsureWhatsAppConversation(ctx, phone); err != nil {
			http.Error(w, "Could not open contact thread.", http.StatusInternalServerError)
			return
		}
		redirectPage(w, r, inboxURL(phone, "all", searchQuery, limit, msgLimit, "contact-saved"))
		return
	}
	redirectPage(w, r, inboxURL(page.SelectedPhone, filter, searchQuery, limit, msgLimit, "contact-saved"))
}

func escapeVCardValue(s string) string {
	s = strings.Map(func(r rune) rune {
		if r == '\r' {
			return -1
		}
		if r < 0x20 && r != '\n' {
			return -1
		}
		return r
	}, s)
	r := strings.NewReplacer(`\`, `\\`, `;`, `\;`, `,`, `\,`, "\n", `\n`)
	return r.Replace(strings.TrimSpace(s))
}

func (h *whatsappHTTP) downloadContactVCard(w http.ResponseWriter, r *http.Request) {
	phone := normalizedPhone(r.URL.Query().Get("phone"))
	if phone == "" {
		http.Error(w, "Valid WhatsApp phone number is required.", http.StatusBadRequest)
		return
	}
	ctx := r.Context()
	var displayName, notes, tags string
	if contact, found, err := h.store.GetWhatsAppContact(ctx, phone); err == nil && found {
		displayName = contact.DisplayName
		notes = contact.Notes
		tags = contact.Tags
	}
	if displayName == "" {
		if conv, found, err := h.store.GetWhatsAppConversation(ctx, phone); err == nil && found {
			displayName = conversationDisplayName(conv)
			if notes == "" {
				notes = conv.ContactNotes
			}
			if tags == "" {
				tags = conv.ContactTags
			}
		}
	}
	if displayName == "" {
		displayName = formatDisplayPhone(phone)
	}
	noteLines := strings.TrimSpace(notes)
	if tags != "" {
		if noteLines != "" {
			noteLines += "\n"
		}
		noteLines += "Tags: " + tags
	}

	var b strings.Builder
	b.WriteString("BEGIN:VCARD\r\n")
	b.WriteString("VERSION:3.0\r\n")
	b.WriteString("FN:")
	b.WriteString(escapeVCardValue(displayName))
	b.WriteString("\r\n")
	b.WriteString("N:;")
	b.WriteString(escapeVCardValue(displayName))
	b.WriteString(";;;\r\n")
	b.WriteString("TEL;TYPE=CELL,VOICE:+")
	b.WriteString(phone)
	b.WriteString("\r\n")
	if noteLines != "" {
		b.WriteString("NOTE:")
		b.WriteString(escapeVCardValue(noteLines))
		b.WriteString("\r\n")
	}
	b.WriteString("END:VCARD\r\n")

	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Type", "text/vcard; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="narita-%s.vcf"`, phone))
	w.WriteHeader(http.StatusOK)
	_, _ = io.WriteString(w, b.String())
}

func (h *whatsappHTTP) manageQuickReplies(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.requireAdminPost(w, r); !ok {
		return
	}
	action := strings.TrimSpace(r.PostForm.Get("action"))
	phone := normalizedPhone(r.PostForm.Get("phone"))
	filter := normalizeInboxFilter(r.PostForm.Get("filter"))
	searchQuery := strings.TrimSpace(r.PostForm.Get("q"))
	limit := parseInboxLimit(r.PostForm.Get("limit"), defaultInboxConversationLimit, maxInboxConversationLimit)
	msgLimit := parseInboxLimit(r.PostForm.Get("msg_limit"), defaultInboxMessageLimit, maxInboxMessageLimit)

	page := whatsappInboxPage{
		Filter:        filter,
		SearchQuery:   searchQuery,
		Limit:         limit,
		MessageLimit:  msgLimit,
		SelectedPhone: phone,
	}
	fail := func(status int, msg string) {
		page.Message = msg
		h.renderInbox(w, r, status, page)
	}
	ctx := r.Context()
	if action == "delete" {
		id, err := strconv.ParseInt(strings.TrimSpace(r.PostForm.Get("id")), 10, 64)
		if err != nil || id <= 0 {
			fail(http.StatusBadRequest, "Select a valid quick reply to remove.")
			return
		}
		if err := h.store.DeleteWhatsAppQuickReply(ctx, id); err != nil {
			http.Error(w, "Could not delete quick reply.", http.StatusInternalServerError)
			return
		}
		redirectPage(w, r, inboxURL(phone, filter, searchQuery, limit, msgLimit, "quick-reply-deleted"))
		return
	}

	title := strings.TrimSpace(r.PostForm.Get("title"))
	shortcut := strings.TrimSpace(r.PostForm.Get("shortcut"))
	body := strings.TrimSpace(r.PostForm.Get("body"))
	page.QuickTitleDraft = title
	page.QuickShortcutDraft = shortcut
	page.QuickBodyDraft = body

	if title == "" || utf8.RuneCountInString(title) > 60 {
		fail(http.StatusBadRequest, "Enter a quick reply title between 1 and 60 characters.")
		return
	}
	if utf8.RuneCountInString(shortcut) > 24 {
		fail(http.StatusBadRequest, "Quick reply shortcut must be 24 characters or fewer.")
		return
	}
	if body == "" || utf8.RuneCountInString(body) > 2000 {
		fail(http.StatusBadRequest, "Enter quick reply text between 1 and 2000 characters.")
		return
	}
	if _, err := h.store.CreateWhatsAppQuickReply(ctx, title, shortcut, body); err != nil {
		if errors.Is(err, sqlite.ErrQuickReplyLimit) {
			fail(http.StatusBadRequest, fmt.Sprintf("Remove an unused quick reply before adding more (limit %d).", sqlite.MaxWhatsAppQuickReplies))
			return
		}
		http.Error(w, "Could not save quick reply.", http.StatusInternalServerError)
		return
	}
	redirectPage(w, r, inboxURL(phone, filter, searchQuery, limit, msgLimit, "quick-reply-saved"))
}

func (h *whatsappHTTP) markInboxRead(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.requireAdminPost(w, r); !ok {
		return
	}
	phone := normalizedPhone(r.PostForm.Get("phone"))
	filter := normalizeInboxFilter(r.PostForm.Get("filter"))
	searchQuery := strings.TrimSpace(r.PostForm.Get("q"))
	limit := parseInboxLimit(r.PostForm.Get("limit"), defaultInboxConversationLimit, maxInboxConversationLimit)
	msgLimit := parseInboxLimit(r.PostForm.Get("msg_limit"), defaultInboxMessageLimit, maxInboxMessageLimit)
	if phone == "" {
		h.renderInbox(w, r, http.StatusBadRequest, whatsappInboxPage{
			Filter:       filter,
			SearchQuery:  searchQuery,
			Limit:        limit,
			MessageLimit: msgLimit,
			Message:      "Select a valid customer conversation.",
		})
		return
	}

	ctx := r.Context()
	seenMsgID, seenErr := strconv.ParseInt(strings.TrimSpace(r.PostForm.Get("seen_msg_id")), 10, 64)
	if r.PostForm.Get("local_only") == "1" {
		if seenErr != nil || seenMsgID <= 0 {
			http.Error(w, "Invalid seen message ID.", http.StatusBadRequest)
			return
		}
		if err := h.store.MarkWhatsAppConversationReadUpTo(ctx, phone, seenMsgID); err != nil {
			http.Error(w, "Could not acknowledge unread messages.", http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusNoContent)
		return
	}

	var lastInboundID string
	var err error
	if seenErr == nil && seenMsgID > 0 {
		if err := h.store.MarkWhatsAppConversationReadUpTo(ctx, phone, seenMsgID); err != nil {
			http.Error(w, "Could not mark conversation as read.", http.StatusInternalServerError)
			return
		}
		lastInboundID, err = h.store.LatestInboundProviderIDUpTo(ctx, phone, seenMsgID)
	} else {
		lastInboundID, err = h.store.MarkWhatsAppConversationRead(ctx, phone)
	}
	if err != nil {
		http.Error(w, "Could not mark conversation as read.", http.StatusInternalServerError)
		return
	}
	cfg := whatsapp.ConfigFromEnv()
	if cfg.SenderConfigured() && lastInboundID != "" {
		if err := whatsapp.NewClient(cfg).MarkRead(ctx, lastInboundID); err != nil {
			h.renderInbox(w, r, http.StatusBadGateway, whatsappInboxPage{
				Filter:        filter,
				SearchQuery:   searchQuery,
				Limit:         limit,
				MessageLimit:  msgLimit,
				SelectedPhone: phone,
				Message:       err.Error(),
			})
			return
		}
	}
	redirectPage(w, r, inboxURL(phone, filter, searchQuery, limit, msgLimit, "marked-read"))
}

var safeInlineMediaTypes = map[string]bool{
	"image/jpeg":      true,
	"image/png":       true,
	"image/webp":      true,
	"image/gif":       true,
	"audio/ogg":       true,
	"audio/mpeg":      true,
	"audio/mp4":       true,
	"audio/aac":       true,
	"video/mp4":       true,
	"application/pdf": true,
}

func (h *whatsappHTTP) inboxMedia(w http.ResponseWriter, r *http.Request) {
	mediaID := strings.TrimSpace(r.PathValue("mediaID"))
	if !whatsapp.IsValidMediaID(mediaID) {
		http.NotFound(w, r)
		return
	}
	exists, err := h.store.WhatsAppInboxMediaExists(r.Context(), mediaID)
	if err != nil {
		http.Error(w, "Could not verify media.", http.StatusInternalServerError)
		return
	}
	if !exists {
		http.NotFound(w, r)
		return
	}
	cfg := whatsapp.ConfigFromEnv()
	if !cfg.SenderConfigured() {
		http.Error(w, "WhatsApp Cloud API credentials are not configured.", http.StatusServiceUnavailable)
		return
	}
	file, err := whatsapp.NewClient(cfg).DownloadMedia(r.Context(), mediaID)
	if err != nil {
		http.Error(w, "Could not fetch media from WhatsApp.", http.StatusBadGateway)
		return
	}

	baseType, _, parseErr := mime.ParseMediaType(file.ContentType)
	if parseErr != nil {
		baseType = "application/octet-stream"
	}
	baseType = strings.ToLower(baseType)
	forceDownload := r.URL.Query().Get("download") == "1"
	inlineSafe := safeInlineMediaTypes[baseType]

	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; sandbox")
	if forceDownload || !inlineSafe {
		serveType := baseType
		if !inlineSafe {
			serveType = "application/octet-stream"
		}
		w.Header().Set("Content-Type", serveType)
		w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="whatsapp-media-%s"`, mediaID))
	} else {
		w.Header().Set("Content-Type", baseType)
		w.Header().Set("Content-Disposition", "inline")
	}
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(file.Data)
}
