package whatsapp

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

type WebhookEventKind string

const (
	WebhookEventStatus           WebhookEventKind = "status"
	WebhookEventInboundMessage   WebhookEventKind = "inbound_message"
	WebhookEventTemplateCategory WebhookEventKind = "template_category_update"
	WebhookEventTemplateStatus   WebhookEventKind = "message_template_status_update"
	WebhookEventOptOut           WebhookEventKind = "opt_out"
)

type WebhookEvent struct {
	Kind              WebhookEventKind
	PhoneNumberID     string
	ProviderMessageID string
	Status            string
	RecipientPhone    string
	ContactName       string
	MessageType       string
	MessageBody       string
	MediaID           string
	MediaFilename     string
	ReplyToProviderID string
	Timestamp         int64
	PricingCategory   string
	OriginType        string
	ErrorDetail       string

	TemplateName     string
	TemplateLanguage string
	PreviousCategory string
	NewCategory      string
	PendingCategory  string
	PendingChangeAt  int64
	TemplateEvent    string
	TemplateReason   string

	OptOutKeyword string
	Summary       string
}

func VerifyWebhookSignature(appSecret string, body []byte, signatureHeader string) bool {
	if appSecret == "" || !strings.HasPrefix(signatureHeader, "sha256=") {
		return false
	}
	gotHex := strings.TrimPrefix(signatureHeader, "sha256=")
	got, err := hex.DecodeString(gotHex)
	if err != nil || len(got) != sha256.Size {
		return false
	}
	mac := hmac.New(sha256.New, []byte(appSecret))
	mac.Write(body)
	return hmac.Equal(got, mac.Sum(nil))
}

func isOptOutText(body string) (string, bool) {
	cleaned := strings.ToUpper(strings.TrimSpace(body))
	cleaned = strings.Trim(cleaned, ".!?,")
	switch cleaned {
	case "STOP", "BERHENTI", "UNSUBSCRIBE", "STOP PROMO", "BATAL PROMO":
		return cleaned, true
	default:
		return "", false
	}
}

func ParseWebhook(body []byte) ([]WebhookEvent, error) {
	var envelope struct {
		Object string `json:"object"`
		Entry  []struct {
			ID      string `json:"id"`
			Changes []struct {
				Field string          `json:"field"`
				Value json.RawMessage `json:"value"`
			} `json:"changes"`
		} `json:"entry"`
	}
	if err := json.Unmarshal(body, &envelope); err != nil {
		return nil, err
	}
	if envelope.Object != "" && envelope.Object != "whatsapp_business_account" {
		return nil, errors.New("unexpected webhook object")
	}
	var events []WebhookEvent
	for _, entry := range envelope.Entry {
		for _, change := range entry.Changes {
			switch change.Field {
			case "messages":
				parsed, err := parseMessagesChange(change.Value)
				if err != nil {
					return nil, err
				}
				events = append(events, parsed...)
			case "template_category_update":
				parsed, err := parseTemplateCategoryChange(change.Value)
				if err != nil {
					return nil, err
				}
				if parsed != nil {
					events = append(events, *parsed)
				}
			case "message_template_status_update":
				parsed, err := parseTemplateStatusChange(change.Value)
				if err != nil {
					return nil, err
				}
				if parsed != nil {
					events = append(events, *parsed)
				}
			}
		}
	}
	return events, nil
}

func parseMessagesChange(raw json.RawMessage) ([]WebhookEvent, error) {
	var value struct {
		Metadata struct {
			PhoneNumberID string `json:"phone_number_id"`
		} `json:"metadata"`
		Contacts []struct {
			WaID    string `json:"wa_id"`
			Profile struct {
				Name string `json:"name"`
			} `json:"profile"`
		} `json:"contacts"`
		Statuses []struct {
			ID          string `json:"id"`
			Status      string `json:"status"`
			RecipientID string `json:"recipient_id"`
			Pricing     struct {
				Category string `json:"category"`
			} `json:"pricing"`
			Conversation struct {
				Origin struct {
					Type string `json:"type"`
				} `json:"origin"`
			} `json:"conversation"`
			Errors []struct {
				Code    int    `json:"code"`
				Title   string `json:"title"`
				Message string `json:"message"`
			} `json:"errors"`
		} `json:"statuses"`
		Messages []struct {
			ID        string `json:"id"`
			From      string `json:"from"`
			Timestamp string `json:"timestamp"`
			Type      string `json:"type"`
			Context   struct {
				ID string `json:"id"`
			} `json:"context"`
			Text struct {
				Body string `json:"body"`
			} `json:"text"`
			Image struct {
				ID      string `json:"id"`
				Caption string `json:"caption"`
			} `json:"image"`
			Video struct {
				ID      string `json:"id"`
				Caption string `json:"caption"`
			} `json:"video"`
			Document struct {
				ID       string `json:"id"`
				Filename string `json:"filename"`
				Caption  string `json:"caption"`
			} `json:"document"`
			Audio struct {
				ID string `json:"id"`
			} `json:"audio"`
			Sticker struct {
				ID string `json:"id"`
			} `json:"sticker"`
			Button struct {
				Text string `json:"text"`
			} `json:"button"`
			Interactive struct {
				Type        string `json:"type"`
				ButtonReply struct {
					Title string `json:"title"`
				} `json:"button_reply"`
				ListReply struct {
					Title string `json:"title"`
				} `json:"list_reply"`
			} `json:"interactive"`
			Location struct {
				Name      string  `json:"name"`
				Address   string  `json:"address"`
				Latitude  float64 `json:"latitude"`
				Longitude float64 `json:"longitude"`
			} `json:"location"`
			Reaction struct {
				Emoji     string `json:"emoji"`
				MessageID string `json:"message_id"`
			} `json:"reaction"`
		} `json:"messages"`
	}
	if err := json.Unmarshal(raw, &value); err != nil {
		return nil, err
	}
	contactNames := make(map[string]string, len(value.Contacts))
	for _, c := range value.Contacts {
		waID := strings.TrimSpace(c.WaID)
		name := strings.TrimSpace(c.Profile.Name)
		if waID != "" && name != "" {
			contactNames[waID] = name
		}
	}
	var events []WebhookEvent
	for _, s := range value.Statuses {
		status := strings.ToLower(strings.TrimSpace(s.Status))
		if s.ID == "" || status == "" {
			continue
		}
		var errDetail string
		if len(s.Errors) > 0 {
			e := s.Errors[0]
			detail := strings.TrimSpace(e.Title)
			if e.Message != "" {
				detail = strings.TrimSpace(e.Message)
			}
			if e.Code != 0 && detail != "" {
				errDetail = fmt.Sprintf("code %d: %s", e.Code, detail)
			} else if detail != "" {
				errDetail = detail
			} else if e.Code != 0 {
				errDetail = fmt.Sprintf("code %d", e.Code)
			}
		}
		summary := fmt.Sprintf("Message %s status: %s", s.ID, status)
		if s.Pricing.Category != "" {
			summary += " (" + s.Pricing.Category + ")"
		}
		if errDetail != "" {
			summary += " - " + errDetail
		}
		events = append(events, WebhookEvent{
			Kind:              WebhookEventStatus,
			PhoneNumberID:     strings.TrimSpace(value.Metadata.PhoneNumberID),
			ProviderMessageID: s.ID,
			Status:            status,
			RecipientPhone:    strings.TrimSpace(s.RecipientID),
			PricingCategory:   strings.TrimSpace(s.Pricing.Category),
			OriginType:        strings.TrimSpace(s.Conversation.Origin.Type),
			ErrorDetail:       errDetail,
			Summary:           summary,
		})
	}
	for _, m := range value.Messages {
		from := strings.TrimSpace(m.From)
		if from == "" {
			continue
		}
		msgType := strings.ToLower(strings.TrimSpace(m.Type))
		if msgType == "" {
			msgType = "unknown"
		}
		var body, mediaID, mediaFilename string
		switch msgType {
		case "text":
			body = strings.TrimSpace(m.Text.Body)
		case "button":
			body = strings.TrimSpace(m.Button.Text)
		case "interactive":
			body = firstNonEmpty(strings.TrimSpace(m.Interactive.ButtonReply.Title), strings.TrimSpace(m.Interactive.ListReply.Title))
			if body == "" {
				body = "[Interactive message]"
			}
		case "image":
			mediaID = strings.TrimSpace(m.Image.ID)
			body = formatMediaLabel("[Image]", "", m.Image.Caption)
		case "video":
			mediaID = strings.TrimSpace(m.Video.ID)
			body = formatMediaLabel("[Video]", "", m.Video.Caption)
		case "document":
			mediaID = strings.TrimSpace(m.Document.ID)
			mediaFilename = strings.TrimSpace(m.Document.Filename)
			body = formatMediaLabel("[Document]", mediaFilename, m.Document.Caption)
		case "audio":
			mediaID = strings.TrimSpace(m.Audio.ID)
			body = "[Audio message]"
		case "sticker":
			mediaID = strings.TrimSpace(m.Sticker.ID)
			body = "[Sticker]"
		case "location":
			loc := firstNonEmpty(joinNonEmpty(m.Location.Name, m.Location.Address, ", "))
			if loc == "" && (m.Location.Latitude != 0 || m.Location.Longitude != 0) {
				loc = fmt.Sprintf("%.5f, %.5f", m.Location.Latitude, m.Location.Longitude)
			}
			if loc != "" {
				body = "[Location: " + loc + "]"
			} else {
				body = "[Location]"
			}
		case "reaction":
			emoji := strings.TrimSpace(m.Reaction.Emoji)
			if emoji != "" {
				body = "[Reaction: " + emoji + "]"
			} else {
				body = "[Reaction removed]"
			}
		default:
			body = fmt.Sprintf("[%s message]", msgType)
		}
		var ts int64
		if parsed, err := strconv.ParseInt(strings.TrimSpace(m.Timestamp), 10, 64); err == nil && parsed > 0 {
			ts = parsed
		}
		events = append(events, WebhookEvent{
			Kind:              WebhookEventInboundMessage,
			PhoneNumberID:     strings.TrimSpace(value.Metadata.PhoneNumberID),
			ProviderMessageID: strings.TrimSpace(m.ID),
			RecipientPhone:    from,
			ContactName:       contactNames[from],
			MessageType:       msgType,
			MessageBody:       body,
			MediaID:           mediaID,
			MediaFilename:     mediaFilename,
			ReplyToProviderID: strings.TrimSpace(m.Context.ID),
			Timestamp:         ts,
			Summary:           fmt.Sprintf("Inbound %s from %s", msgType, from),
		})
		if msgType == "text" {
			if kw, ok := isOptOutText(m.Text.Body); ok {
				events = append(events, WebhookEvent{
					Kind:              WebhookEventOptOut,
					PhoneNumberID:     strings.TrimSpace(value.Metadata.PhoneNumberID),
					ProviderMessageID: strings.TrimSpace(m.ID),
					RecipientPhone:    from,
					OptOutKeyword:     kw,
					Summary:           fmt.Sprintf("Inbound opt-out (%s) from %s", kw, from),
				})
			}
		}
	}
	return events, nil
}

func formatMediaLabel(prefix, filename, caption string) string {
	filename = strings.TrimSpace(filename)
	caption = strings.TrimSpace(caption)
	label := prefix
	if filename != "" {
		label = strings.TrimSuffix(prefix, "]") + ": " + filename + "]"
	}
	if caption != "" {
		return label + " " + caption
	}
	return label
}

func joinNonEmpty(a, b, sep string) string {
	a = strings.TrimSpace(a)
	b = strings.TrimSpace(b)
	switch {
	case a != "" && b != "":
		return a + sep + b
	case a != "":
		return a
	default:
		return b
	}
}

func parseTemplateCategoryChange(raw json.RawMessage) (*WebhookEvent, error) {
	var value struct {
		Name             string `json:"message_template_name"`
		Language         string `json:"message_template_language"`
		PreviousCategory string `json:"previous_category"`
		NewCategory      string `json:"new_category"`
		CorrectCategory  string `json:"correct_category"`
		UpdateTimestamp  int64  `json:"category_update_timestamp"`
	}
	if err := json.Unmarshal(raw, &value); err != nil {
		return nil, err
	}
	if strings.TrimSpace(value.Name) == "" {
		return nil, nil
	}
	prev, _ := NormalizeCategory(value.PreviousCategory)
	newCat, _ := NormalizeCategory(value.NewCategory)
	pendingCat, _ := NormalizeCategory(value.CorrectCategory)

	summary := fmt.Sprintf("Template %s category update", value.Name)
	if prev != "" && newCat != "" {
		summary = fmt.Sprintf("Template %s reclassified from %s to %s", value.Name, prev, newCat)
	} else if pendingCat != "" {
		summary = fmt.Sprintf("Template %s scheduled for %s at %d", value.Name, pendingCat, value.UpdateTimestamp)
	}
	return &WebhookEvent{
		Kind:             WebhookEventTemplateCategory,
		TemplateName:     strings.TrimSpace(value.Name),
		TemplateLanguage: strings.TrimSpace(value.Language),
		PreviousCategory: string(prev),
		NewCategory:      string(newCat),
		PendingCategory:  string(pendingCat),
		PendingChangeAt:  value.UpdateTimestamp,
		Summary:          summary,
	}, nil
}

func parseTemplateStatusChange(raw json.RawMessage) (*WebhookEvent, error) {
	var value struct {
		Name     string `json:"message_template_name"`
		Language string `json:"message_template_language"`
		Event    string `json:"event"`
		Reason   string `json:"reason"`
	}
	if err := json.Unmarshal(raw, &value); err != nil {
		return nil, err
	}
	if strings.TrimSpace(value.Name) == "" {
		return nil, nil
	}
	summary := fmt.Sprintf("Template %s status: %s", value.Name, value.Event)
	if value.Reason != "" && value.Reason != "NONE" {
		summary += " (" + value.Reason + ")"
	}
	return &WebhookEvent{
		Kind:             WebhookEventTemplateStatus,
		TemplateName:     strings.TrimSpace(value.Name),
		TemplateLanguage: strings.TrimSpace(value.Language),
		TemplateEvent:    strings.TrimSpace(value.Event),
		TemplateReason:   strings.TrimSpace(value.Reason),
		Summary:          summary,
	}, nil
}
