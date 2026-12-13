package whatsapp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"mime/multipart"
	"net"
	"net/http"
	"net/textproto"
	"net/url"
	"path/filepath"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	MaxTextBodyRunes       = 4096
	MaxCaptionRunes        = 1024
	MaxMediaDownloadBytes  = 10 << 20
	MaxImageUploadBytes    = 5 << 20
	MaxDocumentUploadBytes = 10 << 20
)

var validMediaID = regexp.MustCompile(`^[a-zA-Z0-9._-]{1,128}$`)

type TextRequest struct {
	To               string
	Body             string
	PreviewURL       bool
	ReplyToMessageID string
}

type MediaSendRequest struct {
	To               string
	MediaType        string
	MediaID          string
	Caption          string
	Filename         string
	ReplyToMessageID string
}

type LocationRequest struct {
	To               string
	Latitude         float64
	Longitude        float64
	Name             string
	Address          string
	ReplyToMessageID string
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

	body := map[string]any{
		"messaging_product": "whatsapp",
		"recipient_type":    "individual",
		"to":                phone,
		"type":              "text",
		"text": map[string]any{
			"preview_url": req.PreviewURL,
			"body":        bodyText,
		},
	}
	if replyTo := strings.TrimSpace(req.ReplyToMessageID); replyTo != "" {
		body["context"] = map[string]string{"message_id": replyTo}
	}
	payload, err := json.Marshal(body)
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

func AllowedUploadMediaLimit(contentType string) (mediaType string, maxBytes int, ok bool) {
	switch strings.ToLower(strings.TrimSpace(contentType)) {
	case "image/jpeg", "image/png", "image/webp":
		return "image", MaxImageUploadBytes, true
	case "application/pdf":
		return "document", MaxDocumentUploadBytes, true
	default:
		return "", 0, false
	}
}

func sanitizeUploadFilename(name, contentType string) string {
	base := strings.TrimSpace(filepath.Base(strings.ReplaceAll(name, "\\", "/")))
	base = strings.Map(func(r rune) rune {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '.', r == '-', r == '_':
			return r
		case r == ' ':
			return '_'
		default:
			return -1
		}
	}, base)
	if base == "" || base == "." || base == ".." {
		switch strings.ToLower(strings.TrimSpace(contentType)) {
		case "image/jpeg":
			return "attachment.jpg"
		case "image/png":
			return "attachment.png"
		case "image/webp":
			return "attachment.webp"
		case "application/pdf":
			return "document.pdf"
		default:
			return "attachment.bin"
		}
	}
	return base
}

// UploadMedia uploads an approved image or PDF document to Cloud API /{version}/{phone_number_id}/media
// and returns the Meta media ID for sending.
func (c *Client) UploadMedia(ctx context.Context, filename, contentType string, data []byte) (string, error) {
	if !c.cfg.SenderConfigured() {
		return "", errors.New("WhatsApp message delivery is not configured")
	}
	_, maxBytes, ok := AllowedUploadMediaLimit(contentType)
	if !ok {
		return "", errors.New("Only JPEG, PNG, WebP images and PDF documents can be uploaded")
	}
	if len(data) == 0 {
		return "", errors.New("Uploaded attachment is empty")
	}
	if len(data) > maxBytes {
		return "", fmt.Errorf("Uploaded %s exceeds the %d MB limit", strings.TrimSpace(contentType), maxBytes>>20)
	}

	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	if err := mw.WriteField("messaging_product", "whatsapp"); err != nil {
		return "", err
	}
	if err := mw.WriteField("type", contentType); err != nil {
		return "", err
	}
	safeName := sanitizeUploadFilename(filename, contentType)
	partHeader := make(textproto.MIMEHeader)
	partHeader.Set("Content-Disposition", fmt.Sprintf(`form-data; name="file"; filename="%s"`, safeName))
	partHeader.Set("Content-Type", contentType)
	part, err := mw.CreatePart(partHeader)
	if err != nil {
		return "", err
	}
	if _, err := part.Write(data); err != nil {
		return "", err
	}
	if err := mw.Close(); err != nil {
		return "", err
	}

	targetURL := fmt.Sprintf("%s/%s/%s/media", c.cfg.BaseURL, c.cfg.GraphVersion, c.cfg.PhoneNumberID)
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, targetURL, &buf)
	if err != nil {
		return "", err
	}
	httpReq.Header.Set("Authorization", "Bearer "+c.cfg.AccessToken)
	httpReq.Header.Set("Content-Type", mw.FormDataContentType())

	uploadClient := &http.Client{
		Timeout:       30 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	res, err := uploadClient.Do(httpReq)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, 262144))
	if err != nil {
		return "", err
	}
	if res.StatusCode/100 != 2 {
		return "", parseGraphAPIError(res.StatusCode, raw)
	}
	var uploaded struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(raw, &uploaded); err != nil {
		return "", err
	}
	uploaded.ID = strings.TrimSpace(uploaded.ID)
	if !validMediaID.MatchString(uploaded.ID) {
		return "", errors.New("WhatsApp omitted a valid uploaded media ID")
	}
	return uploaded.ID, nil
}

// SendMedia sends an uploaded image or document attachment inside an open 24-hour customer service window.
func (c *Client) SendMedia(ctx context.Context, req MediaSendRequest) (SendResult, error) {
	if !c.cfg.SenderConfigured() {
		return SendResult{}, errors.New("WhatsApp message delivery is not configured")
	}
	phone := NormalizeRecipientPhone(req.To)
	if phone == "" {
		return SendResult{}, errors.New("WhatsApp recipient phone is invalid")
	}
	mediaType := strings.ToLower(strings.TrimSpace(req.MediaType))
	if mediaType != "image" && mediaType != "document" {
		return SendResult{}, errors.New("WhatsApp media type must be image or document")
	}
	mediaID := strings.TrimSpace(req.MediaID)
	if !validMediaID.MatchString(mediaID) {
		return SendResult{}, errors.New("WhatsApp media ID is invalid")
	}
	caption := strings.TrimSpace(req.Caption)
	if utf8.RuneCountInString(caption) > MaxCaptionRunes {
		return SendResult{}, fmt.Errorf("WhatsApp media caption exceeds %d characters", MaxCaptionRunes)
	}

	mediaObj := map[string]any{"id": mediaID}
	if caption != "" {
		mediaObj["caption"] = caption
	}
	if mediaType == "document" && strings.TrimSpace(req.Filename) != "" {
		mediaObj["filename"] = strings.TrimSpace(req.Filename)
	}

	body := map[string]any{
		"messaging_product": "whatsapp",
		"recipient_type":    "individual",
		"to":                phone,
		"type":              mediaType,
		mediaType:           mediaObj,
	}
	if replyTo := strings.TrimSpace(req.ReplyToMessageID); replyTo != "" {
		body["context"] = map[string]string{"message_id": replyTo}
	}
	payload, err := json.Marshal(body)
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

// SendLocation sends a WhatsApp location pin inside an open 24-hour customer service window.
func (c *Client) SendLocation(ctx context.Context, req LocationRequest) (SendResult, error) {
	if !c.cfg.SenderConfigured() {
		return SendResult{}, errors.New("WhatsApp message delivery is not configured")
	}
	phone := NormalizeRecipientPhone(req.To)
	if phone == "" {
		return SendResult{}, errors.New("WhatsApp recipient phone is invalid")
	}
	if math.IsNaN(req.Latitude) || math.IsInf(req.Latitude, 0) || req.Latitude < -90 || req.Latitude > 90 ||
		math.IsNaN(req.Longitude) || math.IsInf(req.Longitude, 0) || req.Longitude < -180 || req.Longitude > 180 {
		return SendResult{}, errors.New("WhatsApp location coordinates are invalid")
	}
	name := strings.TrimSpace(req.Name)
	address := strings.TrimSpace(req.Address)
	if name == "" || address == "" {
		return SendResult{}, errors.New("WhatsApp location name and address are required")
	}

	body := map[string]any{
		"messaging_product": "whatsapp",
		"recipient_type":    "individual",
		"to":                phone,
		"type":              "location",
		"location": map[string]any{
			"latitude":  req.Latitude,
			"longitude": req.Longitude,
			"name":      name,
			"address":   address,
		},
	}
	if replyTo := strings.TrimSpace(req.ReplyToMessageID); replyTo != "" {
		body["context"] = map[string]string{"message_id": replyTo}
	}
	payload, err := json.Marshal(body)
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
