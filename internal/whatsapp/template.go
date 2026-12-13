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
	validVersion    = regexp.MustCompile(`^v[0-9]+\.[0-9]+$`)
	validSender     = regexp.MustCompile(`^[0-9]+$`)
	validPhone      = regexp.MustCompile(`^[1-9][0-9]{7,14}$`)
	phoneFormatting = strings.NewReplacer(" ", "", "-", "", "(", "", ")", "")
	defaultHTTP     = &http.Client{
		Timeout:       10 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
)

type Config struct {
	AccessToken            string
	PhoneNumberID          string
	WABAID                 string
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
	marketingTestPhones    []string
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
		policy = "CLOUD_API_FALLBACK"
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
		WABAID:                 firstNonEmpty(strings.TrimSpace(os.Getenv("WHATSAPP_WABA_ID")), strings.TrimSpace(os.Getenv("WHATSAPP_MESSAGING_ID"))),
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
		marketingTestPhones:    strings.Split(os.Getenv("WHATSAPP_MARKETING_TEST_RECIPIENTS"), ","),
	}
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}

func (c Config) AllowsMarketingTestPhone(phone string) bool {
	for _, raw := range c.marketingTestPhones {
		if phone != "" && phone == NormalizeRecipientPhone(raw) {
			return true
		}
	}
	return false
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

// NormalizeRecipientPhone strips formatting and converts Indonesian local
// mobile numbers (08...) into E.164 digits without a leading '+' (62...).
func NormalizeRecipientPhone(raw string) string {
	s := phoneFormatting.Replace(strings.TrimSpace(raw))
	if strings.HasPrefix(s, "+") {
		s = s[1:]
	} else if strings.HasPrefix(s, "0") {
		s = "62" + s[1:]
	}
	if !validPhone.MatchString(s) {
		return ""
	}
	return s
}

type TemplateStatus struct {
	Name           string `json:"name"`
	Status         string `json:"status"`
	Category       string `json:"category"`
	Language       string `json:"language"`
	RejectedReason string `json:"rejected_reason"`
}

type HealthReport struct {
	PhoneID            string
	DisplayPhoneNumber string
	VerifiedName       string
	Status             string
	QualityRating      string
	Templates          []TemplateStatus
}

type APIError struct {
	HTTPStatus  int
	Code        int
	Subcode     int
	Message     string
	UserTitle   string
	UserMessage string
	Details     string
	FBTraceID   string
}

func (e *APIError) Error() string {
	var codePart string
	switch {
	case e.Code != 0 && e.Subcode != 0:
		codePart = fmt.Sprintf(" (code %d/%d)", e.Code, e.Subcode)
	case e.Code != 0:
		codePart = fmt.Sprintf(" (code %d)", e.Code)
	}
	base := fmt.Sprintf("WhatsApp returned HTTP %d%s", e.HTTPStatus, codePart)
	var parts []string
	if e.Message != "" {
		parts = append(parts, e.Message)
	}
	if e.Details != "" && e.Details != e.Message {
		parts = append(parts, e.Details)
	}
	if e.UserMessage != "" && e.UserMessage != e.Message && e.UserMessage != e.Details {
		parts = append(parts, e.UserMessage)
	}
	if len(parts) == 0 {
		return base
	}
	return base + ": " + strings.Join(parts, " — ")
}

type Client struct {
	cfg  Config
	http *http.Client
}

func NewClient(cfg Config) *Client {
	return &Client{cfg: cfg, http: defaultHTTP}
}

func (c *Client) doGraphJSON(ctx context.Context, method, targetURL string, body []byte, out any) (int, error) {
	var bodyReader io.Reader
	if body != nil {
		bodyReader = bytes.NewReader(body)
	}
	httpReq, err := http.NewRequestWithContext(ctx, method, targetURL, bodyReader)
	if err != nil {
		return 0, err
	}
	httpReq.Header.Set("Authorization", "Bearer "+c.cfg.AccessToken)
	if body != nil {
		httpReq.Header.Set("Content-Type", "application/json")
	}

	res, err := c.http.Do(httpReq)
	if err != nil {
		return 0, err
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, 262144))
	if err != nil {
		return res.StatusCode, err
	}

	if res.StatusCode/100 != 2 {
		return res.StatusCode, parseGraphAPIError(res.StatusCode, raw)
	}
	if out != nil {
		if err := json.Unmarshal(raw, out); err != nil {
			return res.StatusCode, err
		}
	}
	return res.StatusCode, nil
}

func parseGraphAPIError(statusCode int, raw []byte) error {
	var errBody struct {
		Error struct {
			Message     string `json:"message"`
			Code        int    `json:"code"`
			Subcode     int    `json:"error_subcode"`
			UserTitle   string `json:"error_user_title"`
			UserMessage string `json:"error_user_msg"`
			FBTraceID   string `json:"fbtrace_id"`
			ErrorData   struct {
				Details string `json:"details"`
			} `json:"error_data"`
		} `json:"error"`
	}
	_ = json.Unmarshal(raw, &errBody)
	return &APIError{
		HTTPStatus:  statusCode,
		Code:        errBody.Error.Code,
		Subcode:     errBody.Error.Subcode,
		Message:     strings.TrimSpace(errBody.Error.Message),
		UserTitle:   strings.TrimSpace(errBody.Error.UserTitle),
		UserMessage: strings.TrimSpace(errBody.Error.UserMessage),
		Details:     strings.TrimSpace(errBody.Error.ErrorData.Details),
		FBTraceID:   strings.TrimSpace(errBody.Error.FBTraceID),
	}
}

// CheckHealth performs read-only Graph API requests to verify the WhatsApp sender
// token, phone number connection status, and optional WABA template approvals.
func (c *Client) CheckHealth(ctx context.Context) (HealthReport, error) {
	if !c.cfg.SenderConfigured() {
		return HealthReport{}, errors.New("WhatsApp template delivery is not configured")
	}
	var phoneRes struct {
		ID                 string `json:"id"`
		DisplayPhoneNumber string `json:"display_phone_number"`
		VerifiedName       string `json:"verified_name"`
		Status             string `json:"status"`
		QualityRating      string `json:"quality_rating"`
	}
	phoneURL := fmt.Sprintf("%s/%s/%s?fields=id,display_phone_number,verified_name,status,quality_rating",
		c.cfg.BaseURL, c.cfg.GraphVersion, c.cfg.PhoneNumberID)
	if _, err := c.doGraphJSON(ctx, http.MethodGet, phoneURL, nil, &phoneRes); err != nil {
		return HealthReport{}, err
	}
	report := HealthReport{
		PhoneID:            phoneRes.ID,
		DisplayPhoneNumber: phoneRes.DisplayPhoneNumber,
		VerifiedName:       phoneRes.VerifiedName,
		Status:             phoneRes.Status,
		QualityRating:      phoneRes.QualityRating,
	}
	if c.cfg.WABAID != "" {
		if !validSender.MatchString(c.cfg.WABAID) {
			return report, errors.New("WhatsApp WABA ID is invalid")
		}
		var tmplRes struct {
			Data []TemplateStatus `json:"data"`
		}
		tmplURL := fmt.Sprintf("%s/%s/%s/message_templates?fields=name,status,category,language,rejected_reason&limit=50",
			c.cfg.BaseURL, c.cfg.GraphVersion, c.cfg.WABAID)
		if _, err := c.doGraphJSON(ctx, http.MethodGet, tmplURL, nil, &tmplRes); err != nil {
			return report, err
		}
		report.Templates = tmplRes.Data
	}
	return report, nil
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
	phone := NormalizeRecipientPhone(req.To)
	if phone == "" {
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
	var receipt struct {
		Messages []struct {
			ID string `json:"id"`
		} `json:"messages"`
	}
	statusCode, err := c.doGraphJSON(ctx, http.MethodPost, targetURL, payload, &receipt)
	if err != nil {
		return SendResult{}, err
	}
	if len(receipt.Messages) == 0 || receipt.Messages[0].ID == "" {
		return SendResult{}, errors.New("WhatsApp omitted message ID")
	}
	return SendResult{
		MessageID:  receipt.Messages[0].ID,
		Endpoint:   endpoint,
		Category:   cat,
		HTTPStatus: statusCode,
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
