package httpserver

import (
	"fmt"
	"log"
	"mime"
	"net/http"
	"net/url"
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
	Time string
}

type whatsappInboxPage struct {
	SenderReady        bool
	WebhookReady       bool
	MaskedPhoneID      string
	Filter             string
	TotalConversations int64
	UnreadTotal        int64
	SelectedPhone      string
	ActiveConversation *whatsappConversationView
	Conversations      []whatsappConversationView
	Messages           []whatsappInboxMessageView
	CustomerOrders     []whatsappCustomerOrderView
	WindowOpen         bool
	WindowExpiresAt    string
	ReplyDraft         string
	RefreshHref        string
	BackHref           string
	FormToken          string
	Message            string
	Invalid            bool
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

func inboxURL(phone, filter, notice string) string {
	q := url.Values{}
	if phone != "" {
		q.Set("phone", phone)
	}
	if filter == "unread" {
		q.Set("filter", "unread")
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

func (h *whatsappHTTP) toConversationView(c sqlite.WhatsAppConversation, selectedPhone, filter string, now int64) whatsappConversationView {
	displayName := conversationDisplayName(c)
	return whatsappConversationView{
		WhatsAppConversation: c,
		DisplayName:          displayName,
		DisplayPhone:         formatDisplayPhone(c.Phone),
		LastTime:             formatWhatsAppTimestamp(c.LastMessageAt),
		WindowOpen:           c.LastInboundAt > 0 && now-c.LastInboundAt < whatsappServiceWindowSeconds,
		Selected:             c.Phone == selectedPhone,
		Initials:             conversationInitials(displayName),
		ThreadHref:           inboxURL(c.Phone, filter, ""),
	}
}

func (h *whatsappHTTP) buildInboxPage(r *http.Request, page whatsappInboxPage) whatsappInboxPage {
	cfg := whatsapp.ConfigFromEnv()
	session := readCookieToken(r, sessionCookie)
	now := time.Now().Unix()
	if page.Filter != "unread" {
		page.Filter = "all"
	}
	page.SenderReady = cfg.SenderConfigured()
	page.WebhookReady = cfg.WebhookConfigured()
	page.MaskedPhoneID = cfg.MaskedPhoneNumberID()
	page.FormToken = whatsappFormToken(session)
	page.BackHref = inboxURL("", page.Filter, "")

	ctx := r.Context()
	stats, _ := h.store.ReadWhatsAppStats(ctx)
	page.TotalConversations = stats.ConversationCount
	page.UnreadTotal = stats.UnreadMessagesCount

	convs, _ := h.store.ListWhatsAppConversations(ctx, page.Filter == "unread", 50)
	for _, c := range convs {
		page.Conversations = append(page.Conversations, h.toConversationView(c, page.SelectedPhone, page.Filter, now))
	}

	if page.SelectedPhone != "" {
		conv, found, err := h.store.GetWhatsAppConversation(ctx, page.SelectedPhone)
		if err == nil && found {
			view := h.toConversationView(conv, page.SelectedPhone, page.Filter, now)
			page.ActiveConversation = &view
			page.WindowOpen = view.WindowOpen
			if conv.LastInboundAt > 0 {
				page.WindowExpiresAt = formatWhatsAppTimestamp(conv.LastInboundAt + whatsappServiceWindowSeconds)
			}
			msgs, _ := h.store.ListWhatsAppInboxMessages(ctx, page.SelectedPhone, 100)
			for i, m := range msgs {
				page.Messages = append(page.Messages, whatsappInboxMessageView{
					WhatsAppInboxMessage: m,
					Time:                 formatWhatsAppTimestamp(m.CreatedAt),
					Latest:               i == len(msgs)-1,
				})
			}
			orders, _ := h.store.ListOrdersForWhatsAppPhone(ctx, page.SelectedPhone, 5)
			for _, o := range orders {
				page.CustomerOrders = append(page.CustomerOrders, whatsappCustomerOrderView{
					WhatsAppCustomerOrder: o,
					Time:                  formatWhatsAppTimestamp(o.CreatedAt),
				})
			}
		} else if err == nil && !found {
			page.SelectedPhone = ""
			if page.Message == "" {
				page.Message = "No WhatsApp conversation found for that phone number yet."
			}
		}
	}
	page.RefreshHref = inboxURL(page.SelectedPhone, page.Filter, "")
	return page
}

func (h *whatsappHTTP) renderInbox(w http.ResponseWriter, r *http.Request, status int, page whatsappInboxPage) {
	data := h.buildInboxPage(r, page)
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
	rawPhone := strings.TrimSpace(q.Get("phone"))
	phone := normalizedPhone(rawPhone)
	noticeKey := q.Get("notice")

	page := whatsappInboxPage{
		Filter:        filter,
		SelectedPhone: phone,
		Message:       whatsappInboxNotices[noticeKey],
	}
	if rawPhone != "" && phone == "" {
		page.Message = "Enter a valid WhatsApp phone number."
	}
	if phone != "" {
		if _, found, err := h.store.GetWhatsAppConversation(r.Context(), phone); err == nil && found {
			if _, err := h.store.MarkWhatsAppConversationRead(r.Context(), phone); err != nil {
				log.Printf("whatsapp inbox clear unread: %v", err)
			}
		}
	}
	h.renderInbox(w, r, http.StatusOK, page)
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

	page := whatsappInboxPage{
		Filter:        filter,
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
	if !found || conv.LastInboundAt <= 0 || time.Now().Unix()-conv.LastInboundAt >= whatsappServiceWindowSeconds {
		fail(http.StatusBadRequest, "Meta's 24-hour customer service window is closed for this contact. Send an approved template from API & Campaigns to reopen the conversation.")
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
	if sendErr != nil {
		_ = h.store.UpdateWhatsAppInboxMessageOutcome(ctx, msgID, "", "failed", sendErr.Error())
		fail(http.StatusBadGateway, sendErr.Error())
		return
	}
	_ = h.store.UpdateWhatsAppInboxMessageOutcome(ctx, msgID, res.MessageID, "accepted", "")
	if conv.LastInboundProviderID != "" {
		if err := client.MarkRead(ctx, conv.LastInboundProviderID); err != nil {
			log.Printf("whatsapp mark read after reply: %v", err)
		}
	}
	redirectPage(w, r, inboxURL(phone, filter, "reply-sent"))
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
	if phone == "" {
		h.renderInbox(w, r, http.StatusBadRequest, whatsappInboxPage{
			Filter:  filter,
			Message: "Select a valid customer conversation.",
		})
		return
	}

	ctx := r.Context()
	lastInboundID, err := h.store.MarkWhatsAppConversationRead(ctx, phone)
	if err != nil {
		http.Error(w, "Could not mark conversation as read.", http.StatusInternalServerError)
		return
	}
	cfg := whatsapp.ConfigFromEnv()
	if cfg.SenderConfigured() && lastInboundID != "" {
		if err := whatsapp.NewClient(cfg).MarkRead(ctx, lastInboundID); err != nil {
			h.renderInbox(w, r, http.StatusBadGateway, whatsappInboxPage{
				Filter:        filter,
				SelectedPhone: phone,
				Message:       err.Error(),
			})
			return
		}
	}
	redirectPage(w, r, inboxURL(phone, filter, "marked-read"))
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

	w.Header().Set("Cache-Control", "private, max-age=300")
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
