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
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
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

func (c Client) request(ctx context.Context, method, path, id string, body []byte) ([]byte, error) {
	if !c.Configured() {
		return nil, errResponse
	}
	r, err := http.NewRequestWithContext(ctx, method, c.APIOrigin()+path, bytes.NewReader(body))
	if err != nil {
		return nil, errResponse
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
		return nil, errResponse
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, (1<<20)+1))
	if err != nil || len(raw) > 1<<20 || resp.StatusCode != http.StatusOK ||
		resp.Header.Get("Client-Id") != c.Merchant || resp.Header.Get("Request-Id") != id {
		return nil, errResponse
	}
	stamp = resp.Header.Get("Response-Timestamp")
	if _, err := time.Parse(time.RFC3339Nano, stamp); err != nil {
		return nil, errResponse
	}
	var signedBody []byte
	if method == http.MethodPost {
		signedBody = raw
	}
	if !hmac.Equal([]byte(resp.Header.Get("Signature")), []byte(signature(c.Secret, c.Merchant, id, "Response-Timestamp", stamp, path, signedBody))) {
		return nil, errResponse
	}
	return raw, nil
}

func (c Client) Checkout(ctx context.Context, order Order, id, returnURL string, minutes int) (string, error) {
	type checkoutOrder struct {
		Order
		Callback     string `json:"callback_url"`
		Result       string `json:"callback_url_result"`
		AutoRedirect bool   `json:"auto_redirect"`
		Language     string `json:"language"`
	}
	type checkoutPayment struct {
		Minutes int    `json:"payment_due_date"`
		Type    string `json:"type"`
	}
	body, err := json.Marshal(struct {
		Order   checkoutOrder   `json:"order"`
		Payment checkoutPayment `json:"payment"`
	}{
		// Keep the retry and return controls on DOKU's result page.
		Order:   checkoutOrder{Order: order, Callback: returnURL, Result: returnURL, AutoRedirect: false, Language: "ID"},
		Payment: checkoutPayment{Minutes: minutes, Type: "SALE"},
	})
	if err != nil {
		return "", errResponse
	}
	raw, err := c.request(ctx, http.MethodPost, checkoutPath, id, body)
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
