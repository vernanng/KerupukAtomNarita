package whatsapp

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

type WebhookEventKind string

const (
	WebhookEventStatus           WebhookEventKind = "status"
	WebhookEventTemplateCategory WebhookEventKind = "template_category_update"
	WebhookEventTemplateStatus   WebhookEventKind = "message_template_status_update"
	WebhookEventOptOut           WebhookEventKind = "opt_out"
)

type WebhookEvent struct {
	Kind              WebhookEventKind
	ProviderMessageID string
	Status            string
	RecipientPhone    string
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
			ID   string `json:"id"`
			From string `json:"from"`
			Type string `json:"type"`
			Text struct {
				Body string `json:"body"`
			} `json:"text"`
		} `json:"messages"`
	}
	if err := json.Unmarshal(raw, &value); err != nil {
		return nil, err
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
		if m.Type != "text" || m.From == "" {
			continue
		}
		if kw, ok := isOptOutText(m.Text.Body); ok {
			events = append(events, WebhookEvent{
				Kind:              WebhookEventOptOut,
				ProviderMessageID: m.ID,
				RecipientPhone:    strings.TrimSpace(m.From),
				OptOutKeyword:     kw,
				Summary:           fmt.Sprintf("Inbound opt-out (%s) from %s", kw, strings.TrimSpace(m.From)),
			})
		}
	}
	return events, nil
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
