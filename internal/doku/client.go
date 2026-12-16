// Package doku implements the Non-SNAP DOKU Checkout protocol.
package doku

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"net/mail"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
)

const (
	sandboxOrigin    = "https://api-sandbox.doku.com"
	NotificationPath = "/webhooks/doku"
	checkoutPath     = "/checkout/v1/payment"
)

var referencePattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,128}$`)

func ValidReference(s string) bool { return referencePattern.MatchString(s) }

type Client struct {
	Production       bool
	Merchant, Secret string
	Transport        http.RoundTripper
}

func (c Client) APIOrigin() string {
	if c.Production {
		return "https://api.doku.com"
	}
	return sandboxOrigin
}

func (c Client) Configured() bool { return ValidReference(c.Merchant) && c.Secret != "" }

func NewReference() (string, error) {
	var b [14]byte
	_, err := rand.Read(b[:])
	return hex.EncodeToString(b[:]), err
}

func signature(secret, client, id, timeHeader, timestamp, path string, body []byte) string {
	parts := []string{"Client-Id:" + client, "Request-Id:" + id, timeHeader + ":" + timestamp, "Request-Target:" + path}
	if body != nil {
		digest := sha256.Sum256(body)
		parts = append(parts, "Digest:"+base64.StdEncoding.EncodeToString(digest[:]))
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(strings.Join(parts, "\n")))
	return "HMACSHA256=" + base64.StdEncoding.EncodeToString(mac.Sum(nil))
}

func (c Client) VerifyNotification(h http.Header, body []byte) bool {
	id, timestamp := h.Get("Request-Id"), h.Get("Request-Timestamp")
	_, err := time.Parse(time.RFC3339Nano, timestamp)
	return c.Configured() && h.Get("Client-Id") == c.Merchant && ValidReference(id) && err == nil &&
		hmac.Equal([]byte(h.Get("Signature")), []byte(signature(c.Secret, c.Merchant, id, "Request-Timestamp", timestamp, NotificationPath, body)))
}

type Amount int64

func (a *Amount) UnmarshalJSON(raw []byte) error {
	s := string(raw)
	if strings.HasPrefix(s, "\"") {
		if err := json.Unmarshal(raw, &s); err != nil {
			return err
		}
	}
	n, err := strconv.ParseInt(strings.TrimSuffix(s, ".00"), 10, 64)
	if err != nil || n < 1 || n > 999999999999 {
		return errors.New("invalid DOKU amount")
	}
	*a = Amount(n)
	return nil
}

type Order struct {
	Reference string `json:"invoice_number"`
	Amount    Amount `json:"amount"`
	Currency  string `json:"currency"`
}

type LineItem struct {
	ID       string `json:"id,omitempty"`
	Name     string `json:"name"`
	Price    Amount `json:"price"`
	Quantity int64  `json:"quantity"`
	SKU      string `json:"sku,omitempty"`
	Category string `json:"category,omitempty"`
}

type Customer struct {
	ID      string `json:"id,omitempty"`
	Name    string `json:"name,omitempty"`
	Email   string `json:"email,omitempty"`
	Phone   string `json:"phone,omitempty"`
	Address string `json:"address,omitempty"`
	Country string `json:"country,omitempty"`
}

type CheckoutDetails struct {
	LineItems []LineItem
	Customer  *Customer
}

type Event struct {
	Order       Order `json:"order"`
	Transaction struct {
		Status          string `json:"status"`
		Type            string `json:"type"`
		OriginalRequest string `json:"original_request_id"`
		Date            string `json:"date"`
	} `json:"transaction"`
	Service struct {
		ID string `json:"id"`
	} `json:"service"`
	Channel struct {
		ID string `json:"id"`
	} `json:"channel"`
}

var errResponse = errors.New("DOKU response could not be verified")
var errInvalidSignature = errors.New("DOKU reported invalid_signature")

func (c Client) request(ctx context.Context, method, path, id string, body []byte) ([]byte, error) {
	raw, _, err := c.requestWithStatus(ctx, method, path, id, body)
	return raw, err
}

func (c Client) requestWithStatus(ctx context.Context, method, path, id string, body []byte) ([]byte, int, error) {
	if !c.Configured() {
		return nil, 0, errResponse
	}
	r, err := http.NewRequestWithContext(ctx, method, c.APIOrigin()+path, bytes.NewReader(body))
	if err != nil {
		return nil, 0, errResponse
	}
	stamp := time.Now().UTC().Format(time.RFC3339)
	r.Header.Set("Client-Id", c.Merchant)
	r.Header.Set("Request-Id", id)
	r.Header.Set("Request-Timestamp", stamp)
	r.Header.Set("Signature", signature(c.Secret, c.Merchant, id, "Request-Timestamp", stamp, path, body))
	if body != nil {
		r.Header.Set("Content-Type", "application/json")
	}
	client := http.Client{Timeout: 10 * time.Second, Transport: c.Transport,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(r)
	if err != nil {
		return nil, 0, errResponse
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, (1<<20)+1))
	if err == nil && len(raw) <= 1<<20 && resp.StatusCode == http.StatusBadRequest {
		// An unsigned rejection can suppress a retry, never authorize a payment.
		var rejection struct {
			Error struct{ Code string }
		}
		if json.Unmarshal(raw, &rejection) == nil && rejection.Error.Code == "invalid_signature" {
			log.Print(errInvalidSignature)
			return nil, resp.StatusCode, errInvalidSignature
		}
	}
	if err != nil || len(raw) > 1<<20 || resp.StatusCode != http.StatusOK ||
		resp.Header.Get("Client-Id") != c.Merchant || resp.Header.Get("Request-Id") != id {
		return nil, resp.StatusCode, errResponse
	}
	stamp = resp.Header.Get("Response-Timestamp")
	if _, err := time.Parse(time.RFC3339Nano, stamp); err != nil {
		return nil, resp.StatusCode, errResponse
	}
	var signedBody []byte
	if method == http.MethodPost {
		signedBody = raw
	}
	if !hmac.Equal([]byte(resp.Header.Get("Signature")), []byte(signature(c.Secret, c.Merchant, id, "Response-Timestamp", stamp, path, signedBody))) {
		return nil, resp.StatusCode, errResponse
	}
	return raw, resp.StatusCode, nil
}

var (
	dokuPhonePattern = regexp.MustCompile(`^[1-9][0-9]{7,15}$`)
	dokuPhoneStrip   = strings.NewReplacer(" ", "", "-", "", "(", "", ")", "")
)

func truncateRunes(s string, max int) string {
	if max <= 0 {
		return s
	}
	count := 0
	for i := range s {
		if count == max {
			return s[:i]
		}
		count++
	}
	return s
}

func sanitizeSingleLine(s string, max int) string {
	cleaned := strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, strings.ToValidUTF8(s, ""))
	collapsed := strings.Join(strings.Fields(cleaned), " ")
	return strings.TrimSpace(truncateRunes(collapsed, max))
}

func sanitizeLineItems(amount Amount, items []LineItem) []LineItem {
	if len(items) == 0 || amount < 1 || amount > 999999999999 {
		return nil
	}
	out := make([]LineItem, 0, len(items))
	var sum int64
	for _, item := range items {
		name := sanitizeSingleLine(item.Name, 255)
		if name == "" || item.Price < 1 || item.Price > 999999999999 || item.Quantity < 1 || item.Quantity > 9999 {
			return nil
		}
		lineTotal := int64(item.Price) * item.Quantity
		if lineTotal > int64(amount)-sum {
			return nil
		}
		sum += lineTotal
		out = append(out, LineItem{
			ID:       sanitizeSingleLine(item.ID, 50),
			Name:     name,
			Price:    item.Price,
			Quantity: item.Quantity,
			SKU:      sanitizeSingleLine(item.SKU, 64),
			Category: sanitizeSingleLine(item.Category, 64),
		})
	}
	if sum != int64(amount) {
		return nil
	}
	return out
}

func sanitizeEmail(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || len([]rune(trimmed)) > 128 {
		return ""
	}
	for _, r := range trimmed {
		if unicode.IsSpace(r) || unicode.IsControl(r) {
			return ""
		}
	}
	parsed, err := mail.ParseAddress(trimmed)
	if err != nil || parsed.Address != trimmed {
		return ""
	}
	_, domain, ok := strings.Cut(trimmed, "@")
	if !ok || !strings.Contains(domain, ".") {
		return ""
	}
	return trimmed
}

func sanitizePhone(raw string) string {
	s := dokuPhoneStrip.Replace(strings.TrimSpace(raw))
	s = strings.TrimPrefix(s, "+")
	if !dokuPhonePattern.MatchString(s) {
		return ""
	}
	return s
}

func sanitizeAddress(raw string, max int) string {
	normalized := strings.NewReplacer("\r\n", "\n", "\r", "\n").Replace(raw)
	parts := strings.Split(normalized, "\n")
	lines := make([]string, 0, len(parts))
	for _, part := range parts {
		if line := sanitizeSingleLine(part, 0); line != "" {
			lines = append(lines, line)
		}
	}
	return strings.TrimSpace(truncateRunes(strings.Join(lines, ", "), max))
}

func sanitizeCountryCode(raw string) string {
	code := strings.ToUpper(strings.TrimSpace(raw))
	if len(code) != 2 || code[0] < 'A' || code[0] > 'Z' || code[1] < 'A' || code[1] > 'Z' {
		return ""
	}
	return code
}

func sanitizeCustomer(c *Customer) *Customer {
	if c == nil {
		return nil
	}
	name := sanitizeSingleLine(c.Name, 70)
	email := sanitizeEmail(c.Email)
	phone := sanitizePhone(c.Phone)
	address := sanitizeAddress(c.Address, 255)
	if email == "" && phone == "" {
		return nil
	}
	return &Customer{
		ID:      sanitizeSingleLine(c.ID, 50),
		Name:    name,
		Email:   email,
		Phone:   phone,
		Address: address,
		Country: sanitizeCountryCode(c.Country),
	}
}

func (c Client) Checkout(ctx context.Context, order Order, id, returnURL string, minutes int, details CheckoutDetails) (string, error) {
	type checkoutOrder struct {
		Order
		Callback     string     `json:"callback_url"`
		Result       string     `json:"callback_url_result"`
		AutoRedirect bool       `json:"auto_redirect"`
		Language     string     `json:"language"`
		LineItems    []LineItem `json:"line_items,omitempty"`
	}
	type checkoutPayment struct {
		Minutes int    `json:"payment_due_date"`
		Type    string `json:"type"`
	}
	type checkoutRequest struct {
		Order    checkoutOrder   `json:"order"`
		Payment  checkoutPayment `json:"payment"`
		Customer *Customer       `json:"customer,omitempty"`
	}
	lineItems := sanitizeLineItems(order.Amount, details.LineItems)
	customer := sanitizeCustomer(details.Customer)
	marshalCheckout := func(items []LineItem, cust *Customer) ([]byte, error) {
		return json.Marshal(checkoutRequest{
			// Keep the retry and return controls on DOKU's result page.
			Order: checkoutOrder{
				Order:        order,
				Callback:     returnURL,
				Result:       returnURL,
				AutoRedirect: false,
				Language:     "ID",
				LineItems:    items,
			},
			Payment:  checkoutPayment{Minutes: minutes, Type: "SALE"},
			Customer: cust,
		})
	}
	body, err := marshalCheckout(lineItems, customer)
	if err != nil {
		return "", errResponse
	}
	raw, status, err := c.requestWithStatus(ctx, http.MethodPost, checkoutPath, id, body)
	if err == errResponse && status == http.StatusBadRequest && (len(lineItems) > 0 || customer != nil) {
		log.Printf("doku checkout %s rejected enriched payload with HTTP 400; retrying minimal payload", order.Reference)
		body, err = marshalCheckout(nil, nil)
		if err != nil {
			return "", errResponse
		}
		raw, _, err = c.requestWithStatus(ctx, http.MethodPost, checkoutPath, id, body)
	}
	if err != nil {
		return "", err
	}
	var result struct {
		Response struct {
			Order   Order `json:"order"`
			Payment struct {
				URL string `json:"url"`
			} `json:"payment"`
		} `json:"response"`
	}
	if json.Unmarshal(raw, &result) != nil || result.Response.Order != order || !c.CheckoutURL(result.Response.Payment.URL) {
		return "", errResponse
	}
	return result.Response.Payment.URL, nil
}

func (c Client) CheckoutURL(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.User != nil || strings.ContainsAny(raw, "?#") {
		return false
	}
	path := u.EscapedPath()
	if c.Production {
		if u.Host == "checkout.doku.com" {
			return checkoutToken(path, "/checkout-link-v2/")
		}
		return u.Host == "jokul.doku.com" && (checkoutToken(path, "/checkout/link/") || checkoutToken(path, "/checkout-link-v2/"))
	}
	return (u.Host == "sandbox.doku.com" || u.Host == "staging.doku.com") && checkoutToken(path, "/checkout-link-v2/")
}

func checkoutToken(path, prefix string) bool {
	token, ok := strings.CutPrefix(path, prefix)
	return ok && ValidReference(token)
}

func (c Client) Status(ctx context.Context, reference, id string) (Event, error) {
	var event Event
	if !ValidReference(reference) {
		return event, errResponse
	}
	raw, err := c.request(ctx, http.MethodGet, "/orders/v1/status/"+reference, id, nil)
	if err != nil {
		return event, err
	}
	if json.Unmarshal(raw, &event) != nil || event.Order.Reference != reference {
		return Event{}, errResponse
	}
	return event, nil
}
