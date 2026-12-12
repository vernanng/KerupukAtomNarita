package httpserver

import (
	"bytes"
	"encoding/json"
	"log"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"time"
)

// These public destinations are shared with the Narita Shopify storefront.
const measurementID = "G-WFMQGQ7MTS"
const adsPageView = "AW-18162754374/ZXQcCOCewskdEMbG1tRD"
const merchantTag = "MC-EHZ6ZQGRFJ"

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
		if !analyticsConsent(r) {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "private, no-store")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'self' https://www.googletagmanager.com; connect-src https://*.google-analytics.com https://*.analytics.google.com https://*.googletagmanager.com https://*.googleadservices.com https://*.doubleclick.net https://www.google.com; img-src https://*.google-analytics.com https://*.googleadservices.com https://*.doubleclick.net https://www.google.com; frame-ancestors 'self'")
		w.Write([]byte(`<!doctype html><html lang="id" data-stream="` + measurementID + `" data-ads="` + adsPageView + `" data-merchant="` + merchantTag + `"><title>Statistik toko</title><script src="/static/store-events.js" defer></script></html>`))
	})
	secret := os.Getenv("NARITA_GA4_API_SECRET")
	if secret == "" {
		return nil
	}
	query := url.Values{"measurement_id": {measurementID}, "api_secret": {secret}}
	return &storeAnalytics{"https://www.google-analytics.com/mp/collect?" + query.Encode(), &http.Client{Timeout: 3 * time.Second}, make(chan struct{}, 8)}
}

func analyticsConsent(r *http.Request) bool {
	c, err := r.Cookie("narita_statistik")
	return err == nil && c.Value == "yes"
}

var analyticsID = regexp.MustCompile(`^[0-9]{1,20}\.[0-9]{1,20}$`)

func (a *storeAnalytics) viewCart(r *http.Request, c cart) {
	if a == nil || r.Method != http.MethodGet || !analyticsConsent(r) || c.Weight == 0 || c.Error != "" {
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
	params := map[string]any{"currency": "IDR", "value": c.Total, "items": items}
	payload, _ := json.Marshal(map[string]any{"client_id": cookie.Value, "events": []any{map[string]any{"name": "view_cart", "params": params}}})
	select {
	case a.slots <- struct{}{}:
	default:
		return
	}
	go func() {
		defer func() { <-a.slots }()
		response, err := a.client.Post(a.endpoint, "application/json", bytes.NewReader(payload))
		if err != nil {
			log.Print("Google Analytics cart event delivery failed")
			return
		}
		response.Body.Close()
		if response.StatusCode/100 != 2 {
			log.Print("Google Analytics cart event rejected: ", response.StatusCode)
		}
	}()
}

func googleEventsEnabled() bool {
	return os.Getenv("NARITA_GOOGLE_EVENTS") == "true" && os.Getenv("NARITA_SEARCH_INDEXING") == "true"
}
