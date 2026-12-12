// Package whatsapp sends approved WhatsApp Business templates through Meta's
// Cloud API (/messages) and Marketing Messages API (/marketing_messages).
package whatsapp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"
	"time"
)

type Category string

const (
	CategoryUtility        Category = "utility"
	CategoryMarketing      Category = "marketing"
	CategoryAuthentication Category = "authentication"
	CategoryService        Category = "service"
)

type Endpoint string

const (
	EndpointMessages          Endpoint = "messages"
	EndpointMarketingMessages Endpoint = "marketing_messages"
)

const (
	DefaultGraphVersion = "v27.0"
	DefaultGraphBaseURL = "https://graph.facebook.com"
	MinMarketingTTL     = 43200
	MaxMarketingTTL     = 2592000
)

var (
	validVersion = regexp.MustCompile(`^v[0-9]+\.[0-9]+$`)
	validSender  = regexp.MustCompile(`^[0-9]+$`)
	validPhone   = regexp.MustCompile(`^[1-9][0-9]{7,14}$`)
	defaultHTTP  = &http.Client{
		Timeout:       10 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
)

type Config struct {
	AccessToken            string
	PhoneNumberID          string
	GraphVersion           string
	BaseURL                string
	OrderLanguage          string
	MarketingEnabled       bool
	MarketingProductPolicy string
	MessageActivitySharing *bool
	WebhookVerifyToken     string
	AppSecret              string
	PaidTemplate           string
	PickupTemplate         string
	DispatchTemplate       string
	MarketingTemplate      string
}

func ConfigFromEnv() Config {
	version := strings.TrimSpace(os.Getenv("WHATSAPP_GRAPH_VERSION"))
	if version == "" {
		version = DefaultGraphVersion
	}
	baseURL := strings.TrimRight(strings.TrimSpace(os.Getenv("WHATSAPP_API_BASE_URL")), "/")
	if baseURL == "" {
		baseURL = DefaultGraphBaseURL
	}
	lang := strings.TrimSpace(os.Getenv("WHATSAPP_ORDER_LANGUAGE"))
	if lang == "" {
		lang = "id"
	}
	marketingEnabled := strings.ToLower(strings.TrimSpace(os.Getenv("WHATSAPP_MARKETING_API_ENABLED"))) != "false"
	policy := strings.ToUpper(strings.TrimSpace(os.Getenv("WHATSAPP_MARKETING_PRODUCT_POLICY")))
	if policy == "" {
		policy = "STRICT"
	}
	var activitySharing *bool
	switch strings.ToLower(strings.TrimSpace(os.Getenv("WHATSAPP_MESSAGE_ACTIVITY_SHARING"))) {
	case "true":
		v := true
		activitySharing = &v
	case "false":
		v := false
		activitySharing = &v
	}
	return Config{
		AccessToken:            strings.TrimSpace(os.Getenv("WHATSAPP_ACCESS_TOKEN")),
		PhoneNumberID:          strings.TrimSpace(os.Getenv("WHATSAPP_PHONE_NUMBER_ID")),
		GraphVersion:           version,
		BaseURL:                baseURL,
		OrderLanguage:          lang,
		MarketingEnabled:       marketingEnabled,
		MarketingProductPolicy: policy,
		MessageActivitySharing: activitySharing,
		WebhookVerifyToken:     strings.TrimSpace(os.Getenv("WHATSAPP_WEBHOOK_VERIFY_TOKEN")),
		AppSecret:              strings.TrimSpace(os.Getenv("WHATSAPP_APP_SECRET")),
		PaidTemplate:           strings.TrimSpace(os.Getenv("WHATSAPP_PAID_TEMPLATE")),
		PickupTemplate:         strings.TrimSpace(os.Getenv("WHATSAPP_PICKUP_TEMPLATE")),
		DispatchTemplate:       strings.TrimSpace(os.Getenv("WHATSAPP_DISPATCH_TEMPLATE")),
		MarketingTemplate:      strings.TrimSpace(os.Getenv("WHATSAPP_MARKETING_TEMPLATE")),
	}
}

func (c Config) SenderConfigured() bool {
	return c.AccessToken != "" && validSender.MatchString(c.PhoneNumberID) && validVersion.MatchString(c.GraphVersion) && validateBaseURL(c.BaseURL) == nil
}

func (c Config) WebhookConfigured() bool {
	return c.WebhookVerifyToken != "" && c.AppSecret != ""
}

func (c Config) MaskedPhoneNumberID() string {
	n := len(c.PhoneNumberID)
	if n == 0 {
		return ""
	}
	if n <= 4 {
		return c.PhoneNumberID
	}
	return strings.Repeat("*", n-4) + c.PhoneNumberID[n-4:]
}

func NormalizeCategory(raw string) (Category, bool) {
	switch Category(strings.ToLower(strings.TrimSpace(raw))) {
	case CategoryUtility:
		return CategoryUtility, true
	case CategoryMarketing:
		return CategoryMarketing, true
	case CategoryAuthentication:
		return CategoryAuthentication, true
	case CategoryService:
		return CategoryService, true
	default:
		return "", false
	}
}

// RouteEndpoint sends marketing templates to /marketing_messages and
// utility, authentication, or service templates to /messages.
func RouteEndpoint(category Category) Endpoint {
	if category == CategoryMarketing {
		return EndpointMarketingMessages
	}
	return EndpointMessages
}

func validateBaseURL(raw string) error {
	if raw == "" {
		return errors.New("WhatsApp API base URL is empty")
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Path != "" && u.Path != "/") {
		return errors.New("WhatsApp API base URL is invalid")
	}
	if strings.EqualFold(raw, DefaultGraphBaseURL) {
		return nil
	}
	host := u.Hostname()
	if (u.Scheme == "http" || u.Scheme == "https") && (host == "127.0.0.1" || host == "localhost" || host == "::1") {
		return nil
	}
	return errors.New("WhatsApp API base URL must be graph.facebook.com or a loopback preview")
}

type TemplateRequest struct {
	To                     string
	Template               string
	Language               string
	Category               Category
	Components             []map[string]any
	TTLSeconds             int64
	ProductPolicy          string
	MessageActivitySharing *bool
}

type SendResult struct {
	MessageID  string
	Endpoint   Endpoint
	Category   Category
	HTTPStatus int
}

type APIError struct {
	HTTPStatus int
	Code       int
	Subcode    int
	Message    string
}

func (e *APIError) Error() string {
	if e.Message != "" {
		if e.Code != 0 {
			return fmt.Sprintf("WhatsApp returned HTTP %d (code %d): %s", e.HTTPStatus, e.Code, e.Message)
		}
		return fmt.Sprintf("WhatsApp returned HTTP %d: %s", e.HTTPStatus, e.Message)
	}
	return fmt.Sprintf("WhatsApp returned HTTP %d", e.HTTPStatus)
}

type Client struct {
	cfg  Config
	http *http.Client
}

func NewClient(cfg Config) *Client {
	return &Client{cfg: cfg, http: defaultHTTP}
}

func (c *Client) SendTemplate(ctx context.Context, req TemplateRequest) (SendResult, error) {
	if !c.cfg.SenderConfigured() {
		return SendResult{}, errors.New("WhatsApp template delivery is not configured")
	}
	cat := req.Category
	if cat == "" {
		cat = CategoryUtility
	}
	if _, ok := NormalizeCategory(string(cat)); !ok {
		return SendResult{}, fmt.Errorf("unsupported WhatsApp template category %q", cat)
	}
	phone := strings.TrimSpace(req.To)
	if !validPhone.MatchString(phone) {
		return SendResult{}, errors.New("WhatsApp recipient phone is invalid")
	}
	tmplName := strings.TrimSpace(req.Template)
	lang := strings.TrimSpace(req.Language)
	if tmplName == "" || lang == "" {
		return SendResult{}, errors.New("WhatsApp template name and language are required")
	}

	endpoint := RouteEndpoint(cat)
	if endpoint == EndpointMarketingMessages && !c.cfg.MarketingEnabled {
		return SendResult{}, errors.New("WhatsApp Marketing Messages API is disabled")
	}

	t := map[string]any{
		"name":     tmplName,
		"language": map[string]string{"code": lang},
	}
	if len(req.Components) > 0 {
		t["components"] = req.Components
	}

	body := map[string]any{
		"messaging_product": "whatsapp",
		"recipient_type":    "individual",
		"to":                phone,
		"type":              "template",
		"template":          t,
	}

	if endpoint == EndpointMarketingMessages {
		policy := strings.ToUpper(strings.TrimSpace(req.ProductPolicy))
		if policy == "" {
			policy = c.cfg.MarketingProductPolicy
		}
		if policy != "" && policy != "STRICT" && policy != "CLOUD_API_FALLBACK" {
			return SendResult{}, fmt.Errorf("unsupported WhatsApp marketing product_policy %q", policy)
		}
		if policy != "" {
			body["product_policy"] = policy
		}
		sharing := req.MessageActivitySharing
		if sharing == nil {
			sharing = c.cfg.MessageActivitySharing
		}
		if sharing != nil {
			body["message_activity_sharing"] = *sharing
		}
		if req.TTLSeconds != 0 {
			if req.TTLSeconds < MinMarketingTTL || req.TTLSeconds > MaxMarketingTTL {
				return SendResult{}, fmt.Errorf("WhatsApp marketing TTL must be between %d and %d seconds", MinMarketingTTL, MaxMarketingTTL)
			}
			body["ttl"] = req.TTLSeconds
		}
	}

	payload, err := json.Marshal(body)
	if err != nil {
		return SendResult{}, err
	}
	targetURL := fmt.Sprintf("%s/%s/%s/%s", c.cfg.BaseURL, c.cfg.GraphVersion, c.cfg.PhoneNumberID, endpoint)
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, targetURL, bytes.NewReader(payload))
	if err != nil {
		return SendResult{}, err
	}
	httpReq.Header.Set("Authorization", "Bearer "+c.cfg.AccessToken)
	httpReq.Header.Set("Content-Type", "application/json")

	res, err := c.http.Do(httpReq)
	if err != nil {
		return SendResult{}, err
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, 65536))
	if err != nil {
		return SendResult{}, err
	}

	if res.StatusCode/100 != 2 {
		var errBody struct {
			Error struct {
				Message string `json:"message"`
				Code    int    `json:"code"`
				Subcode int    `json:"error_subcode"`
			} `json:"error"`
		}
		_ = json.Unmarshal(raw, &errBody)
		return SendResult{}, &APIError{
			HTTPStatus: res.StatusCode,
			Code:       errBody.Error.Code,
			Subcode:    errBody.Error.Subcode,
			Message:    strings.TrimSpace(errBody.Error.Message),
		}
	}

	var receipt struct {
		Messages []struct {
			ID string `json:"id"`
		} `json:"messages"`
	}
	if err := json.Unmarshal(raw, &receipt); err != nil {
		return SendResult{}, err
	}
	if len(receipt.Messages) == 0 || receipt.Messages[0].ID == "" {
		return SendResult{}, errors.New("WhatsApp omitted message ID")
	}
	return SendResult{
		MessageID:  receipt.Messages[0].ID,
		Endpoint:   endpoint,
		Category:   cat,
		HTTPStatus: res.StatusCode,
	}, nil
}

// SendTemplate preserves the utility template signature used by existing callers.
func SendTemplate(ctx context.Context, phone, template, language string, components []map[string]any) error {
	_, err := NewClient(ConfigFromEnv()).SendTemplate(ctx, TemplateRequest{
		To:         phone,
		Template:   template,
		Language:   language,
		Category:   CategoryUtility,
		Components: components,
	})
	return err
}
