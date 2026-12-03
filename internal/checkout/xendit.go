// Package checkout handles the local store's test-mode Xendit payments.
package checkout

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
	"strconv"
	"strings"
	"time"
)

type Config struct {
	product, key, origin string
	price                int64
	client               *http.Client
}

func FromEnv() (Config, error) {
	c := Config{product: strings.TrimSpace(os.Getenv("NARITA_PRODUCT_NAME")), key: os.Getenv("XENDIT_TEST_SECRET_KEY"), origin: strings.TrimRight(os.Getenv("NARITA_CHECKOUT_ORIGIN"), "/"), client: &http.Client{Timeout: 12 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
	if c.product == "" {
		c.product = "Kerupuk Atom Narita 1 kg"
	}
	c.price = 80000
	if c.key != "" && !strings.HasPrefix(c.key, "xnd_development_") {
		return Config{}, errors.New("XENDIT_TEST_SECRET_KEY must be a development secret")
	}
	if raw := os.Getenv("NARITA_PRICE_IDR"); raw != "" {
		n, err := strconv.ParseInt(raw, 10, 32)
		if err != nil || n <= 0 {
			return Config{}, errors.New("NARITA_PRICE_IDR must be a positive integer")
		}
		c.price = n
	}
	if c.origin != "" {
		u, err := url.Parse(c.origin)
		if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.Path != "" || u.RawQuery != "" || u.Fragment != "" {
			return Config{}, errors.New("NARITA_CHECKOUT_ORIGIN must be an HTTPS origin")
		}
	}
	return c, nil
}

func (c Config) enabled() bool {
	return c.price > 0 && c.key != "" && c.origin != "" && c.product != ""
}

type session struct {
	ID       string `json:"payment_session_id"`
	Ref      string `json:"reference_id"`
	Amount   int64  `json:"amount"`
	Currency string `json:"currency"`
	Type     string `json:"session_type"`
	Status   string `json:"status"`
	Link     string `json:"payment_link_url"`
}

func (c Config) call(ctx context.Context, method, path string, payload any) (session, error) {
	var result session
	var body bytes.Buffer
	if payload != nil {
		if err := json.NewEncoder(&body).Encode(payload); err != nil {
			return result, err
		}
	}
	req, err := http.NewRequestWithContext(ctx, method, "https://api.xendit.co/sessions"+path, &body)
	if err != nil {
		return result, err
	}
	req.SetBasicAuth(c.key, "")
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.client.Do(req)
	if err != nil {
		return result, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return result, fmt.Errorf("Xendit HTTP %d", resp.StatusCode)
	}
	err = json.NewDecoder(io.LimitReader(resp.Body, 128<<10)).Decode(&result)
	return result, err
}

func (s session) matches(ref string, amount int64) bool {
	return s.Ref == ref && s.Amount == amount && s.Type == "PAY" && s.Currency == "IDR" && s.ID != ""
}

func validTestLink(link string) bool {
	u, e := url.Parse(link)
	return e == nil && u.Scheme == "https" && u.User == nil && (u.Host == "dev.xen.to" || u.Host == "checkout-staging.xendit.co")
}

func (c Config) create(ctx context.Context, ref string) (session, error) {
	returnURL := c.origin + "/checkout/" + ref
	req := map[string]any{
		"reference_id": ref, "mode": "PAYMENT_LINK", "session_type": "PAY", "capture_method": "AUTOMATIC", "country": "ID", "currency": "IDR", "amount": c.price, "description": c.product, "locale": "id",
		"customer":           map[string]any{"type": "INDIVIDUAL", "reference_id": ref, "individual_detail": map[string]string{"given_names": "Pembeli Uji"}},
		"success_return_url": returnURL, "cancel_return_url": returnURL,
	}
	return c.call(ctx, http.MethodPost, "", req)
}

// Offer contains the public product details, independent of payment availability.
type Offer struct {
	Product string
	Price   int64
}

func (c Config) Offer() Offer { return Offer{c.product, c.price} }

func (o Offer) PriceLabel() string {
	digits := strconv.FormatInt(o.Price, 10)
	for i := len(digits) - 3; i > 0; i -= 3 {
		digits = digits[:i] + "." + digits[i:]
	}
	return "Rp" + digits
}
