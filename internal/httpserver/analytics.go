package httpserver

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"example.com/go-web-app/internal/catalog"
	"example.com/go-web-app/internal/sqlite"
)

// These public destinations are shared with the Narita Shopify storefront.
const measurementID = defaultMeasurementID
const adsPageView = defaultAdsID + "/" + defaultAdsPageViewLabel
const adsViewItem = defaultAdsID + "/" + defaultAdsViewItemLabel
const merchantTag = defaultMerchantTag

// Allow Google destinations only inside the opt-in measurement document.
const storeAnalyticsCSP = "default-src 'none'; " +
	"script-src 'self' https://www.googletagmanager.com https://www.googleadservices.com https://www.google.com; " +
	"connect-src https://*.google-analytics.com https://*.analytics.google.com https://www.googletagmanager.com https://*.googleadservices.com https://*.doubleclick.net https://pagead2.googlesyndication.com https://www.google.com https://www.google.co.id https://*.merchant-center-analytics.goog; " +
	"img-src https://*.google-analytics.com https://www.googletagmanager.com https://*.googleadservices.com https://*.doubleclick.net https://pagead2.googlesyndication.com https://www.google.com https://www.google.co.id https://*.merchant-center-analytics.goog; " +
	"frame-src https://www.googletagmanager.com; frame-ancestors 'self'"

type storeAnalytics struct {
	endpoint      string
	debugEndpoint string
	client        *http.Client
	slots         chan struct{}
	config        googleConfig
	store         *sqlite.Store
}

func registerAnalytics(mux *http.ServeMux) *storeAnalytics {
	cfg, err := loadGoogleConfig()
	if err != nil {
		cfg = mustDefaultGoogleConfig()
	}
	a := registerAnalyticsWithConfig(mux, nil, cfg)
	if cfg.GA4APISecret == "" {
		return nil
	}
	return a
}

func registerAnalyticsWithConfig(mux *http.ServeMux, store *sqlite.Store, cfg googleConfig) *storeAnalytics {
	if !googleEventsEnabled() {
		return nil
	}
	var attrs strings.Builder
	attrs.WriteString(`<!doctype html><html lang="id"`)
	attrs.WriteString(` data-stream="` + html.EscapeString(cfg.MeasurementID) + `"`)
	attrs.WriteString(` data-ads="` + html.EscapeString(cfg.AdsPageViewTarget()) + `"`)
	attrs.WriteString(` data-ads-view-item="` + html.EscapeString(cfg.AdsViewItemTarget()) + `"`)
	if target := cfg.AdsPurchaseTarget(); target != "" {
		attrs.WriteString(` data-ads-purchase="` + html.EscapeString(target) + `"`)
	}
	attrs.WriteString(` data-merchant="` + html.EscapeString(cfg.MerchantTagID) + `"`)
	attrs.WriteString(`><title>Statistik toko</title><script src="/static/store-events.js" defer></script></html>`)
	tagDoc := []byte(attrs.String())

	mux.HandleFunc("GET /statistik/toko", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "private, no-store")
		if !analyticsConsent(r) {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Content-Security-Policy", storeAnalyticsCSP)
		w.Write(tagDoc)
	})
	client := &http.Client{
		Timeout: 3 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	a := &storeAnalytics{
		client: client,
		slots:  make(chan struct{}, 8),
		config: cfg,
		store:  store,
	}
	if cfg.GA4APISecret != "" {
		query := url.Values{"measurement_id": {cfg.MeasurementID}, "api_secret": {cfg.GA4APISecret}}
		a.endpoint = "https://www.google-analytics.com/mp/collect?" + query.Encode()
		a.debugEndpoint = "https://www.google-analytics.com/debug/mp/collect?" + query.Encode()
	}
	return a
}

func analyticsConsent(r *http.Request) bool {
	c, err := r.Cookie("narita_statistik")
	return err == nil && (c.Value == "auto" || c.Value == "yes")
}

var analyticsID = regexp.MustCompile(`^[0-9]{1,20}\.[0-9]{1,20}$`)

func readAnalyticsIdentity(r *http.Request) (clientID string, sessionID int64, ok bool) {
	if !analyticsConsent(r) {
		return "", 0, false
	}
	cookie, err := r.Cookie("narita_ga_client")
	if err != nil || !analyticsID.MatchString(cookie.Value) {
		return "", 0, false
	}
	if session, err := r.Cookie("narita_ga_session"); err == nil {
		if id, err := strconv.ParseUint(session.Value, 10, 53); err == nil && id > 0 {
			sessionID = int64(id)
		}
	}
	return cookie.Value, sessionID, true
}

func (a *storeAnalytics) saveQuoteAttribution(ctx context.Context, r *http.Request, quoteID string) {
	if a == nil || a.store == nil || quoteID == "" {
		return
	}
	clientID, sessionID, ok := readAnalyticsIdentity(r)
	if !ok {
		return
	}
	if err := a.store.SaveQuoteGoogleAnalytics(ctx, quoteID, clientID, sessionID); err != nil {
		log.Printf("save quote Google Analytics attribution: %v", err)
	}
}

func (a *storeAnalytics) attachOrderAttribution(ctx context.Context, orderID int64, quoteID string) {
	if a == nil || a.store == nil || orderID <= 0 || quoteID == "" {
		return
	}
	if err := a.store.AttachOrderGoogleAnalytics(ctx, orderID, quoteID); err != nil {
		log.Printf("attach order Google Analytics attribution: %v", err)
	}
}

func (a *storeAnalytics) viewCart(r *http.Request, c cart) {
	if r.Method == http.MethodGet {
		a.sendBasketEvent(r, c, "view_cart")
	}
}

func (a *storeAnalytics) addToCart(r *http.Request, c cart) {
	a.sendBasketEvent(r, c, "add_to_cart")
}

func (a *storeAnalytics) sendBasketEvent(r *http.Request, c cart, event string) {
	if a == nil || a.endpoint == "" || c.WeightGrams == 0 || c.Error != "" {
		return
	}
	clientID, sessionID, ok := readAnalyticsIdentity(r)
	if !ok {
		return
	}
	items := []map[string]any{}
	for _, line := range c.Lines {
		if line.Qty > 0 {
			items = append(items, map[string]any{
				"item_id":   line.PackID(line.PackGrams),
				"item_name": line.Name + " " + line.PackLabel(),
				"price":     line.UnitPrice,
				"quantity":  line.Qty,
			})
		}
	}
	params := map[string]any{"currency": "IDR", "value": c.Total, "items": items, "engagement_time_msec": 1}
	if sessionID > 0 {
		params["session_id"] = sessionID
	}
	payload, _ := json.Marshal(map[string]any{
		"client_id": clientID,
		"consent":   map[string]string{"ad_user_data": "DENIED", "ad_personalization": "DENIED"},
		"events":    []any{map[string]any{"name": event, "params": params}}})
	select {
	case a.slots <- struct{}{}:
	default:
		return
	}
	go func() {
		defer func() { <-a.slots }()
		response, err := a.client.Post(a.endpoint, "application/json", bytes.NewReader(payload))
		if err != nil {
			log.Print("Google Analytics basket event delivery failed")
			return
		}
		response.Body.Close()
		if response.StatusCode/100 != 2 {
			log.Print("Google Analytics basket event rejected: ", response.StatusCode)
		}
	}()
}

func productByStorageKey(variant string) (product, bool) {
	slug := catalog.Slug(variant)
	for _, item := range products {
		if item.Key == slug {
			return item, true
		}
	}
	return product{}, false
}

func buildGoogleOrderItems(lines []sqlite.GooglePurchaseLine) []map[string]any {
	items := make([]map[string]any, 0, len(lines))
	for _, line := range lines {
		packGrams := line.PackGrams
		if packGrams == 0 {
			packGrams = catalog.Pack1Kg
		}
		qty := line.Quantity
		if qty == 0 {
			qty = line.Kg
		}
		itemID := line.Variant
		itemName := productName(line.Variant)
		if p, ok := productByStorageKey(line.Variant); ok {
			itemID = p.PackID(packGrams)
			itemName = p.Name + " " + p.PackLabel(packGrams)
		}
		items = append(items, map[string]any{
			"item_id":   itemID,
			"item_name": itemName,
			"price":     line.UnitPrice,
			"quantity":  qty,
		})
	}
	return items
}

func buildAddPaymentInfoPayload(order *sqlite.GooglePurchaseOrder, clientID string, sessionID int64) []byte {
	params := map[string]any{
		"currency":             "IDR",
		"value":                order.Subtotal,
		"payment_type":         "online",
		"engagement_time_msec": 1,
		"items":                buildGoogleOrderItems(order.Lines),
	}
	if order.Method != "" {
		params["shipping_tier"] = order.Method
	}
	if sessionID > 0 {
		params["session_id"] = sessionID
	}
	payload, _ := json.Marshal(map[string]any{
		"client_id": clientID,
		"consent":   map[string]string{"ad_user_data": "DENIED", "ad_personalization": "DENIED"},
		"events":    []any{map[string]any{"name": "add_payment_info", "params": params}},
	})
	return payload
}

func buildPurchasePayload(order *sqlite.GooglePurchaseOrder) []byte {
	params := map[string]any{
		"transaction_id":       fmt.Sprintf("NARITA-%d", order.OrderID),
		"currency":             "IDR",
		"value":                order.Subtotal,
		"shipping":             order.ShippingFee,
		"engagement_time_msec": 1,
		"items":                buildGoogleOrderItems(order.Lines),
	}
	if order.Method != "" {
		params["shipping_tier"] = order.Method
	}
	if order.PaymentMethod != "" {
		params["payment_type"] = order.PaymentMethod
	}
	if order.SessionID > 0 {
		params["session_id"] = order.SessionID
	}
	payload, _ := json.Marshal(map[string]any{
		"client_id": order.ClientID,
		"consent":   map[string]string{"ad_user_data": "DENIED", "ad_personalization": "DENIED"},
		"events":    []any{map[string]any{"name": "purchase", "params": params}},
	})
	return payload
}

func (a *storeAnalytics) sendAddPaymentInfo(ctx context.Context, r *http.Request, orderID int64) {
	if a == nil || a.store == nil || a.endpoint == "" || orderID <= 0 {
		return
	}
	clientID, sessionID, ok := readAnalyticsIdentity(r)
	if !ok {
		return
	}
	order, err := a.store.OrderForGooglePaymentInfo(ctx, orderID)
	if err != nil {
		log.Printf("load Google Analytics add_payment_info for order %d: %v", orderID, err)
		return
	}
	if order == nil {
		return
	}
	payload := buildAddPaymentInfoPayload(order, clientID, sessionID)
	select {
	case a.slots <- struct{}{}:
	default:
		return
	}
	go func() {
		defer func() { <-a.slots }()
		response, err := a.client.Post(a.endpoint, "application/json", bytes.NewReader(payload))
		if err != nil {
			log.Printf("Google Analytics add_payment_info delivery failed for order %d", orderID)
			return
		}
		response.Body.Close()
		if response.StatusCode/100 != 2 {
			log.Printf("Google Analytics add_payment_info rejected for order %d: %d", orderID, response.StatusCode)
		}
	}()
}

func (a *storeAnalytics) sendPurchaseForOrder(ctx context.Context, orderID int64) {
	if a == nil || a.store == nil || a.endpoint == "" || orderID <= 0 {
		return
	}
	select {
	case a.slots <- struct{}{}:
	default:
		// The sweep will find this order as soon as capacity is available.
		return
	}
	order, err := a.store.ClaimOrderGooglePurchase(ctx, orderID, time.Now().Unix())
	if err != nil || order == nil {
		<-a.slots
		if err != nil {
			log.Printf("claim Google Analytics purchase for order %d: %v", orderID, err)
		}
		return
	}
	go func() {
		defer func() { <-a.slots }()
		a.deliverPurchasePayload(order.OrderID, order.PurchaseAttempt, buildPurchasePayload(order))
	}()
}

func (a *storeAnalytics) sweepPurchases(ctx context.Context) {
	capacity := cap(a.slots) - len(a.slots)
	if capacity == 0 {
		return
	}
	ids, err := a.store.DueGooglePurchases(ctx, time.Now().Unix(), capacity)
	if err != nil {
		log.Printf("find due Google Analytics purchases: %v", err)
		return
	}
	for _, id := range ids {
		a.sendPurchaseForOrder(ctx, id)
	}
}

func (a *storeAnalytics) deliverPurchasePayload(orderID int64, attempt int, payload []byte) {
	response, err := a.client.Post(a.endpoint, "application/json", bytes.NewReader(payload))
	status := "sent"
	if err != nil {
		log.Printf("Google Analytics purchase event delivery failed for order %d", orderID)
		status = "failed:network"
	} else {
		response.Body.Close()
		if response.StatusCode/100 != 2 {
			log.Printf("Google Analytics purchase event rejected for order %d: %d", orderID, response.StatusCode)
			status = fmt.Sprintf("failed:http_%d", response.StatusCode)
		}
	}
	if err := a.store.RecordOrderGooglePurchaseStatus(context.Background(), orderID, attempt, status, time.Now().Unix()); err != nil {
		log.Printf("record Google Analytics purchase status for order %d: %v", orderID, err)
	}
}

func (a *storeAnalytics) validateDebugPayload(ctx context.Context) (valid bool, messages []string, err error) {
	if a == nil || a.debugEndpoint == "" {
		return false, nil, fmt.Errorf("NARITA_GA4_API_SECRET is not configured")
	}
	sample := &sqlite.GooglePurchaseOrder{
		OrderID:   0,
		Subtotal:  pricePerKg,
		ClientID:  "555.1234567890",
		SessionID: 1,
		Lines: []sqlite.GooglePurchaseLine{{
			Variant:   products[0].Key,
			Kg:        1,
			PackGrams: catalog.Pack1Kg,
			Quantity:  1,
			UnitPrice: pricePerKg,
		}},
	}
	payload := buildPurchasePayload(sample)
	payload = bytes.Replace(payload, []byte(`"NARITA-0"`), []byte(`"NARITA-DIAGNOSTIC"`), 1)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, a.debugEndpoint, bytes.NewReader(payload))
	if err != nil {
		return false, nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := a.client.Do(req)
	if err != nil {
		var urlErr *url.Error
		if errors.As(err, &urlErr) && urlErr.Err != nil {
			return false, nil, urlErr.Err
		}
		return false, nil, errors.New("request failed")
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
	if err != nil {
		return false, nil, err
	}
	if resp.StatusCode/100 != 2 {
		return false, nil, fmt.Errorf("HTTP %d from Google debug endpoint", resp.StatusCode)
	}
	var decoded struct {
		ValidationMessages []struct {
			Description string `json:"description"`
			FieldPath   string `json:"fieldPath"`
		} `json:"validationMessages"`
	}
	if err := json.Unmarshal(body, &decoded); err != nil {
		return false, nil, err
	}
	if len(decoded.ValidationMessages) == 0 {
		return true, nil, nil
	}
	for _, msg := range decoded.ValidationMessages {
		text := strings.TrimSpace(msg.Description)
		if msg.FieldPath != "" && text != "" {
			text = msg.FieldPath + ": " + text
		} else if text == "" {
			text = msg.FieldPath
		}
		if text != "" {
			messages = append(messages, text)
		}
	}
	return false, messages, nil
}

func googleEventsEnabled() bool {
	return os.Getenv("NARITA_GOOGLE_EVENTS") == "true" && os.Getenv("NARITA_SEARCH_INDEXING") == "true"
}
