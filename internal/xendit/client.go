// Package xendit connects Narita to Xendit's hosted payment sessions.
package xendit

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

type Client struct {
	Key  string
	HTTP *http.Client
}

type Session struct {
	ID               string `json:"payment_session_id"`
	Reference        string `json:"reference_id"`
	PaymentID        string `json:"payment_id"`
	PaymentRequestID string `json:"payment_request_id"`
	URL              string `json:"payment_link_url"`
	Currency         string `json:"currency"`
	Status           string `json:"status"`
	Type             string `json:"session_type"`
	BusinessID       string `json:"business_id"`
	Amount           int64  `json:"amount"`
}

// Do sends JSON only to the fixed provider host. Credentials must never follow redirects.
func (c Client) do(ctx context.Context, method, path, version string, body, result any) error {
	if c.Key == "" {
		return errors.New("Xendit key missing")
	}
	var reader io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		reader = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, "https://api.xendit.co"+path, reader)
	if err != nil {
		return err
	}
	req.SetBasicAuth(c.Key, "")
	req.Header.Set("Content-Type", "application/json")
	if version != "" {
		req.Header.Set("api-version", version)
	}
	client := http.Client{Timeout: 12 * time.Second}
	if c.HTTP != nil {
		client = *c.HTTP
	}
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		return fmt.Errorf("Xendit HTTP %d", resp.StatusCode)
	}
	return json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(result)
}

func (c Client) CreateSession(ctx context.Context, ref string, amount int64, expiresAt time.Time, returnURL string) (Session, error) {
	body := map[string]any{"reference_id": ref, "session_type": "PAY", "mode": "PAYMENT_LINK", "capture_method": "AUTOMATIC", "currency": "IDR", "country": "ID", "amount": amount, "expires_at": expiresAt.UTC().Format(time.RFC3339), "success_return_url": returnURL, "cancel_return_url": returnURL}
	var session Session
	err := c.do(ctx, "POST", "/sessions", "", body, &session)
	if err != nil {
		return Session{}, err
	}
	u, err := url.Parse(session.URL)
	if err != nil || u.Scheme != "https" || u.User != nil || u.Host == "" || u.Port() != "" || !(u.Host == "xen.to" || strings.HasSuffix(u.Host, ".xen.to") || strings.HasSuffix(u.Host, ".xendit.co")) {
		return Session{}, errors.New("invalid hosted checkout URL")
	}
	if session.ID == "" || session.Reference != ref || session.Amount != amount || session.Currency != "IDR" || session.Type != "PAY" || session.Status != "ACTIVE" {
		return Session{}, errors.New("unexpected payment session")
	}
	return session, nil
}

// GetSession reads the provider's lifecycle state for a known local session.
func (c Client) GetSession(ctx context.Context, id string) (Session, error) {
	var s Session
	if !strings.HasPrefix(id, "ps-") || strings.ContainsAny(id, "/?#") {
		return s, errors.New("invalid session ID")
	}
	err := c.do(ctx, "GET", "/sessions/"+url.PathEscape(id), "", nil, &s)
	if err == nil && s.ID != id {
		err = errors.New("session mismatch")
	}
	return s, err
}
