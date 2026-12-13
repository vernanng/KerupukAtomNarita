package httpserver

import (
	"context"
	"errors"
	"fmt"
	"log"
	"mime"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"example.com/go-web-app/internal/sqlite"
	"example.com/go-web-app/internal/whatsapp"
)

const whatsappServiceWindowSeconds = 24 * 60 * 60

type whatsappConversationView struct {
	sqlite.WhatsAppConversation
	DisplayName  string
	DisplayPhone string
	LastTime     string
	WindowOpen   bool
	Selected     bool
	Initials     string
	ThreadHref   string
}

type whatsappInboxMessageView struct {
	sqlite.WhatsAppInboxMessage
	Time   string
	Latest bool
}

type whatsappCustomerOrderView struct {
	sqlite.WhatsAppCustomerOrder
	Time     string
	StaffURL string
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
	Messages              []whatsappInboxMessageView
	LatestMessageID       int64
	CustomerOrders        []whatsappCustomerOrderView
	WindowOpen            bool
	WindowExpiresAt       string
	ReplyDraft            string
	RefreshHref           string
	BackHref              string
	FilterAllHref         string
	FilterUnreadHref      string
	ClearSearchHref       string
	LoadMoreHref          string
	LoadOlderMessagesHref string
	FormToken             string
	Message               string
	Invalid               bool
}

var whatsappInboxNotices = map[string]string{
	"reply-sent":  "Reply sent via WhatsApp Cloud API.",
	"marked-read": "Read receipt sent to WhatsApp.",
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
	for _, candidate := range []string{c.CustomerName, c.ProfileName} {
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

func inboxURL(phone, filter, query string, limit, msgLimit int, notice string) string {
	q := url.Values{}
	if phone != "" {
		q.Set("phone", phone)
	}
	if filter == "unread" {
		q.Set("filter", "unread")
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

func (h *whatsappHTTP) toConversationView(c sqlite.WhatsAppConversation, selectedPhone, filter, query string, limit int, now int64) whatsappConversationView {
	displayName := conversationDisplayName(c)
	return whatsappConversationView{
		WhatsAppConversation: c,
		DisplayName:          displayName,
		DisplayPhone:         formatDisplayPhone(c.Phone),
		LastTime:             formatWhatsAppTimestamp(c.LastMessageAt),
		WindowOpen:           c.LastInboundAt > 0 && now-c.LastInboundAt < whatsappServiceWindowSeconds,
		Selected:             c.Phone == selectedPhone,
		Initials:             conversationInitials(displayName),
		ThreadHref:           inboxURL(c.Phone, filter, query, limit, defaultInboxMessageLimit, ""),
	}
}

func (h *whatsappHTTP) buildInboxPage(r *http.Request, page whatsappInboxPage) (whatsappInboxPage, error) {
	cfg := whatsapp.ConfigFromEnv()
	session := readCookieToken(r, sessionCookie)
	now := time.Now().Unix()
	if page.Filter != "unread" {
		page.Filter = "all"
	}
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
	page.ClearSearchHref = inboxURL("", page.Filter, "", page.Limit, defaultInboxMessageLimit, "")

	ctx := r.Context()
	stats, err := h.store.ReadWhatsAppStats(ctx)
	if err != nil {
		return page, err
	}
	page.TotalConversations = stats.ConversationCount
	page.UnreadTotal = stats.UnreadMessagesCount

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
			for i, m := range msgs {
				if m.ID > page.LatestMessageID {
					page.LatestMessageID = m.ID
				}
				page.Messages = append(page.Messages, whatsappInboxMessageView{
					WhatsAppInboxMessage: m,
					Time:                 formatWhatsAppTimestamp(m.CreatedAt),
					Latest:               i == len(msgs)-1,
				})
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
	filter := "all"
	if strings.TrimSpace(q.Get("filter")) == "unread" {
		filter = "unread"
	}
	searchQuery := strings.TrimSpace(q.Get("q"))
	limit := parseInboxLimit(q.Get("limit"), defaultInboxConversationLimit, maxInboxConversationLimit)
	msgLimit := parseInboxLimit(q.Get("msg_limit"), defaultInboxMessageLimit, maxInboxMessageLimit)
	rawPhone := strings.TrimSpace(q.Get("phone"))
	phone := normalizedPhone(rawPhone)
	noticeKey := q.Get("notice")

	page := whatsappInboxPage{
		Filter:        filter,
		SearchQuery:   searchQuery,
		Limit:         limit,
		MessageLimit:  msgLimit,
		SelectedPhone: phone,
		Message:       whatsappInboxNotices[noticeKey],
	}
	if rawPhone != "" && phone == "" {
		page.Message = "Enter a valid WhatsApp phone number."
	}
	if phone != "" && r.Header.Get("X-Narita-Poll") != "1" && noticeKey != "reply-sent" && noticeKey != "marked-read" {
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

func (h *whatsappHTTP) replyInbox(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.requireAdminPost(w, r)
	if !ok {
		return
	}
	phone := normalizedPhone(r.PostForm.Get("phone"))
	rawBody := r.PostForm.Get("body")
	body := strings.TrimSpace(rawBody)
	filter := "all"
	if strings.TrimSpace(r.PostForm.Get("filter")) == "unread" {
		filter = "unread"
	}
	searchQuery := strings.TrimSpace(r.PostForm.Get("q"))
	limit := parseInboxLimit(r.PostForm.Get("limit"), defaultInboxConversationLimit, maxInboxConversationLimit)
	msgLimit := parseInboxLimit(r.PostForm.Get("msg_limit"), defaultInboxMessageLimit, maxInboxMessageLimit)
	seenMsgID, _ := strconv.ParseInt(strings.TrimSpace(r.PostForm.Get("seen_msg_id")), 10, 64)

	page := whatsappInboxPage{
		Filter:        filter,
		SearchQuery:   searchQuery,
		Limit:         limit,
		MessageLimit:  msgLimit,
		SelectedPhone: phone,
		ReplyDraft:    rawBody,
	}
	fail := func(status int, msg string) {
		page.Message = msg
		h.renderInbox(w, r, status, page)
	}

	if phone == "" {
		fail(http.StatusBadRequest, "Select a valid customer conversation to reply.")
		return
	}
	if body == "" || utf8.RuneCountInString(body) > whatsapp.MaxTextBodyRunes {
		fail(http.StatusBadRequest, "Enter a reply between 1 and 4096 characters.")
		return
	}
	cfg := whatsapp.ConfigFromEnv()
	if !cfg.SenderConfigured() {
		fail(http.StatusServiceUnavailable, "WhatsApp Cloud API credentials (WHATSAPP_ACCESS_TOKEN and WHATSAPP_PHONE_NUMBER_ID) are not configured.")
		return
	}

	ctx := r.Context()
	conv, found, err := h.store.GetWhatsAppConversation(ctx, phone)
	if err != nil {
		http.Error(w, "Could not load conversation.", http.StatusInternalServerError)
		return
	}
	now := time.Now().Unix()
	if !found || conv.LastInboundAt <= 0 || now-conv.LastInboundAt < 0 || now-conv.LastInboundAt >= whatsappServiceWindowSeconds {
		fail(http.StatusBadRequest, "Meta's 24-hour customer service window is closed because no inbound message was received in the last 24 hours. A free-form reply cannot be sent until the customer sends a new message (you can send an approved template from API & Campaigns to invite a reply).")
		return
	}

	msgID, err := h.store.CreateOutboundWhatsAppInboxMessage(ctx, phone, body, actor)
	if err != nil {
		http.Error(w, "Could not save reply.", http.StatusInternalServerError)
		return
	}

	client := whatsapp.NewClient(cfg)
	res, sendErr := client.SendText(ctx, whatsapp.TextRequest{
		To:   phone,
		Body: body,
	})
	persistCtx, cancelPersist := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancelPersist()

	if sendErr != nil {
		if isDefinitiveAPIRejection(sendErr) {
			if err := h.store.UpdateWhatsAppInboxMessageOutcome(persistCtx, msgID, "", "failed", sendErr.Error()); err != nil {
				log.Printf("whatsapp inbox save failed outcome: %v", err)
			}
			fail(http.StatusBadGateway, sendErr.Error())
			return
		}
		if err := h.store.UpdateWhatsAppInboxMessageOutcome(persistCtx, msgID, "", "unknown", sendErr.Error()); err != nil {
			log.Printf("whatsapp inbox save unknown outcome: %v", err)
		}
		page.ReplyDraft = ""
		fail(http.StatusBadGateway, "Delivery outcome is uncertain ("+sendErr.Error()+"). Check the message status below before retrying to avoid duplicate messages.")
		return
	}
	if err := h.store.UpdateWhatsAppInboxMessageOutcome(persistCtx, msgID, res.MessageID, "accepted", ""); err != nil {
		log.Printf("whatsapp inbox save accepted outcome (message %s): %v", res.MessageID, err)
		page.ReplyDraft = ""
		fail(http.StatusInternalServerError, "Reply was accepted by WhatsApp (ID "+res.MessageID+"), but saving its delivery record failed. Refresh the thread before retrying.")
		return
	}
	if seenMsgID > 0 {
		if err := h.store.MarkWhatsAppConversationReadUpTo(persistCtx, phone, seenMsgID); err != nil {
			log.Printf("whatsapp inbox ack on reply: %v", err)
		}
		if markID, err := h.store.LatestInboundProviderIDUpTo(persistCtx, phone, seenMsgID); err != nil {
			log.Printf("whatsapp lookup mark-read id: %v", err)
		} else if markID != "" {
			if err := client.MarkRead(persistCtx, markID); err != nil {
				log.Printf("whatsapp mark read after reply: %v", err)
			}
		}
	}
	redirectPage(w, r, inboxURL(phone, filter, searchQuery, limit, msgLimit, "reply-sent"))
}

func (h *whatsappHTTP) markInboxRead(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.requireAdminPost(w, r); !ok {
		return
	}
	phone := normalizedPhone(r.PostForm.Get("phone"))
	filter := "all"
	if strings.TrimSpace(r.PostForm.Get("filter")) == "unread" {
		filter = "unread"
	}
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
