package httpserver

import (
	"bytes"
	"encoding/json"
	"log"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"time"
)

// These public destinations are shared with the Narita Shopify storefront.
const measurementID = "G-WFMQGQ7MTS"
const adsPageView = "AW-18162754374/ZXQcCOCewskdEMbG1tRD"
const adsViewItem = "AW-18162754374/u6KPCOOewskdEMbG1tRD"
const merchantTag = "MC-EHZ6ZQGRFJ"

// Allow Google destinations only inside the opt-in measurement document.
const storeAnalyticsCSP = "default-src 'none'; " +
	"script-src 'self' https://www.googletagmanager.com https://www.googleadservices.com https://www.google.com; " +
	"connect-src https://*.google-analytics.com https://*.analytics.google.com https://www.googletagmanager.com https://*.googleadservices.com https://*.doubleclick.net https://pagead2.googlesyndication.com https://www.google.com https://www.google.co.id https://*.merchant-center-analytics.goog; " +
	"img-src https://*.google-analytics.com https://www.googletagmanager.com https://*.googleadservices.com https://*.doubleclick.net https://pagead2.googlesyndication.com https://www.google.com https://www.google.co.id https://*.merchant-center-analytics.goog; " +
	"frame-src https://www.googletagmanager.com; frame-ancestors 'self'"

type storeAnalytics struct {
	endpoint string
	client   *http.Client
	slots    chan struct{}
}

func registerAnalytics(mux *http.ServeMux) *storeAnalytics {
	if !googleEventsEnabled() {
		return nil
	}
	mux.HandleFunc("GET /statistik/toko", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "private, no-store")
		if !analyticsConsent(r) {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Content-Security-Policy", storeAnalyticsCSP)
		w.Write([]byte(`<!doctype html><html lang="id" data-stream="` + measurementID + `" data-ads="` + adsPageView + `" data-ads-view-item="` + adsViewItem + `" data-merchant="` + merchantTag + `"><title>Statistik toko</title><script src="/static/store-events.js" defer></script></html>`))
	})
	secret := os.Getenv("NARITA_GA4_API_SECRET")
	if secret == "" {
		return nil
	}
	query := url.Values{"measurement_id": {measurementID}, "api_secret": {secret}}
	return &storeAnalytics{
		endpoint: "https://www.google-analytics.com/mp/collect?" + query.Encode(),
		client: &http.Client{
			Timeout: 3 * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
		slots: make(chan struct{}, 8),
	}
}

func analyticsConsent(r *http.Request) bool {
	c, err := r.Cookie("narita_statistik")
	return err == nil && c.Value == "yes"
}

var analyticsID = regexp.MustCompile(`^[0-9]{1,20}\.[0-9]{1,20}$`)

func (a *storeAnalytics) viewCart(r *http.Request, c cart) {
	if r.Method == http.MethodGet {
		a.sendBasketEvent(r, c, "view_cart")
	}
}

func (a *storeAnalytics) sendBasketEvent(r *http.Request, c cart, event string) {
	if a == nil || !analyticsConsent(r) || c.Weight == 0 || c.Error != "" {
		return
	}
	cookie, err := r.Cookie("narita_ga_client")
	if err != nil || !analyticsID.MatchString(cookie.Value) {
		return
	}
	items := []map[string]any{}
	for _, line := range c.Lines {
		if line.Kg > 0 {
			items = append(items, map[string]any{"item_id": line.ShopifyVariant, "item_name": line.Name, "price": pricePerKg, "quantity": line.Kg})
		}
	}
	params := map[string]any{"currency": "IDR", "value": c.Total, "items": items, "engagement_time_msec": 1}
	if session, err := r.Cookie("narita_ga_session"); err == nil {
		if id, err := strconv.ParseUint(session.Value, 10, 53); err == nil && id > 0 {
			params["session_id"] = id
		}
	}
	payload, _ := json.Marshal(map[string]any{
		"client_id": cookie.Value,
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

func googleEventsEnabled() bool {
	return os.Getenv("NARITA_GOOGLE_EVENTS") == "true" && os.Getenv("NARITA_SEARCH_INDEXING") == "true"
}
