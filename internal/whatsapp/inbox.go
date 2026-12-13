package whatsapp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	MaxTextBodyRunes      = 4096
	MaxMediaDownloadBytes = 10 << 20
)

var validMediaID = regexp.MustCompile(`^[a-zA-Z0-9._-]{1,128}$`)

type TextRequest struct {
	To         string
	Body       string
	PreviewURL bool
}

type MediaFile struct {
	ContentType string
	Data        []byte
}

// SendText sends a free-form WhatsApp text message inside an open 24-hour
// customer service window through Cloud API /{version}/{phone_number_id}/messages.
func (c *Client) SendText(ctx context.Context, req TextRequest) (SendResult, error) {
	if !c.cfg.SenderConfigured() {
		return SendResult{}, errors.New("WhatsApp message delivery is not configured")
	}
	phone := NormalizeRecipientPhone(req.To)
	if phone == "" {
		return SendResult{}, errors.New("WhatsApp recipient phone is invalid")
	}
	bodyText := strings.TrimSpace(req.Body)
	if bodyText == "" {
		return SendResult{}, errors.New("WhatsApp message body is required")
	}
	if utf8.RuneCountInString(bodyText) > MaxTextBodyRunes {
		return SendResult{}, fmt.Errorf("WhatsApp message body exceeds %d characters", MaxTextBodyRunes)
	}

	payload, err := json.Marshal(map[string]any{
		"messaging_product": "whatsapp",
		"recipient_type":    "individual",
		"to":                phone,
		"type":              "text",
		"text": map[string]any{
			"preview_url": req.PreviewURL,
			"body":        bodyText,
		},
	})
	if err != nil {
		return SendResult{}, err
	}
	targetURL := fmt.Sprintf("%s/%s/%s/%s", c.cfg.BaseURL, c.cfg.GraphVersion, c.cfg.PhoneNumberID, EndpointMessages)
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
		Endpoint:   EndpointMessages,
		Category:   CategoryService,
		HTTPStatus: statusCode,
	}, nil
}

// MarkRead sends a read receipt for an inbound WhatsApp message ID.
func (c *Client) MarkRead(ctx context.Context, messageID string) error {
	if !c.cfg.SenderConfigured() {
		return errors.New("WhatsApp message delivery is not configured")
	}
	messageID = strings.TrimSpace(messageID)
	if messageID == "" {
		return errors.New("WhatsApp message ID is required")
	}
	payload, err := json.Marshal(map[string]any{
		"messaging_product": "whatsapp",
		"status":            "read",
		"message_id":        messageID,
	})
	if err != nil {
		return err
	}
	targetURL := fmt.Sprintf("%s/%s/%s/%s", c.cfg.BaseURL, c.cfg.GraphVersion, c.cfg.PhoneNumberID, EndpointMessages)
	_, err = c.doGraphJSON(ctx, http.MethodPost, targetURL, payload, nil)
	return err
}

func IsValidMediaID(mediaID string) bool {
	return validMediaID.MatchString(strings.TrimSpace(mediaID))
}

func isLoopbackHost(host string) bool {
	return host == "127.0.0.1" || host == "localhost" || host == "::1"
}

func isAllowedMetaMediaHost(host string) bool {
	host = strings.ToLower(strings.TrimSuffix(host, "."))
	for _, domain := range []string{"fbsbx.com", "facebook.com", "fbcdn.net", "whatsapp.net"} {
		if host == domain || strings.HasSuffix(host, "."+domain) {
			return true
		}
	}
	return false
}

func validateMediaDownloadURL(rawURL, baseURL string) error {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || u.Host == "" || u.User != nil {
		return errors.New("WhatsApp media download URL is invalid")
	}
	base, err := url.Parse(strings.TrimSpace(baseURL))
	if err != nil {
		return errors.New("WhatsApp API base URL is invalid")
	}
	host := u.Hostname()
	if isLoopbackHost(base.Hostname()) {
		if (u.Scheme == "http" || u.Scheme == "https") && isLoopbackHost(host) {
			return nil
		}
		return errors.New("WhatsApp preview media URL must stay on loopback")
	}
	if u.Scheme != "https" || !isAllowedMetaMediaHost(host) || net.ParseIP(host) != nil {
		return errors.New("WhatsApp media download URL host is not trusted")
	}
	return nil
}

// DownloadMedia fetches inbound media metadata from Meta Graph API and streams
// the attachment bytes up to MaxMediaDownloadBytes without sending fees.
func (c *Client) DownloadMedia(ctx context.Context, mediaID string) (MediaFile, error) {
	if !c.cfg.SenderConfigured() {
		return MediaFile{}, errors.New("WhatsApp media download is not configured")
	}
	mediaID = strings.TrimSpace(mediaID)
	if !validMediaID.MatchString(mediaID) {
		return MediaFile{}, errors.New("WhatsApp media ID is invalid")
	}

	metaURL := fmt.Sprintf("%s/%s/%s", c.cfg.BaseURL, c.cfg.GraphVersion, url.PathEscape(mediaID))
	var meta struct {
		URL      string `json:"url"`
		MimeType string `json:"mime_type"`
	}
	if _, err := c.doGraphJSON(ctx, http.MethodGet, metaURL, nil, &meta); err != nil {
		return MediaFile{}, err
	}
	if err := validateMediaDownloadURL(meta.URL, c.cfg.BaseURL); err != nil {
		return MediaFile{}, err
	}

	mediaClient := &http.Client{
		Timeout: 20 * time.Second,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 3 {
				return errors.New("too many media redirects")
			}
			if err := validateMediaDownloadURL(req.URL.String(), c.cfg.BaseURL); err != nil {
				return err
			}
			req.Header.Set("Authorization", "Bearer "+c.cfg.AccessToken)
			return nil
		},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, meta.URL, nil)
	if err != nil {
		return MediaFile{}, err
	}
	req.Header.Set("Authorization", "Bearer "+c.cfg.AccessToken)

	res, err := mediaClient.Do(req)
	if err != nil {
		return MediaFile{}, err
	}
	defer res.Body.Close()

	if res.StatusCode/100 != 2 {
		return MediaFile{}, fmt.Errorf("WhatsApp media download returned HTTP %d", res.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, MaxMediaDownloadBytes+1))
	if err != nil {
		return MediaFile{}, err
	}
	if len(data) > MaxMediaDownloadBytes {
		return MediaFile{}, fmt.Errorf("WhatsApp media exceeds %d MB limit", MaxMediaDownloadBytes>>20)
	}

	contentType := strings.TrimSpace(meta.MimeType)
	if contentType == "" {
		contentType = strings.TrimSpace(res.Header.Get("Content-Type"))
	}
	if contentType == "" {
		contentType = "application/octet-stream"
	}
	return MediaFile{
		ContentType: contentType,
		Data:        data,
	}, nil
}
