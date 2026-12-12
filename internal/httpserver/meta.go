package httpserver

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"html"
	"log"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"time"

	"example.com/go-web-app/internal/sqlite"
)

const metaConsentCookie = "narita_meta_consent"
const metaLifetime = 90 * 24 * time.Hour

var (
	metaPixelID     = regexp.MustCompile(`^[0-9]{10,25}$`)
	metaBrowserID   = regexp.MustCompile(`^fb\.1\.[0-9]{13}\.[0-9]{1,20}$`)
	metaClick       = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,300}$`)
	metaClickCookie = regexp.MustCompile(`^fb\.1\.[0-9]{13}\.[a-zA-Z0-9_-]{1,300}$`)
)

type metaEvents struct {
	pixel, token, origin, endpoint, testCode string
	client                                   *http.Client
	slots                                    chan struct{}
}

func configuredMeta() *metaEvents {
	pixel := os.Getenv("NARITA_META_PIXEL_ID")
	origin, err := canonicalGoogleOrigin(os.Getenv("NARITA_PUBLIC_URL"))
	if os.Getenv("NARITA_META_EVENTS") != "true" || os.Getenv("NARITA_SEARCH_INDEXING") != "true" ||
		!metaPixelID.MatchString(pixel) || err != nil || origin.Scheme != "https" {
		return nil
	}
	return &metaEvents{
		pixel: pixel, token: os.Getenv("NARITA_META_ACCESS_TOKEN"), origin: origin.String(),
		endpoint: "https://graph.facebook.com/v26.0/" + pixel + "/events",
		testCode: os.Getenv("NARITA_META_TEST_EVENT_CODE"),
		client: &http.Client{Timeout: 3 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		}},
		slots: make(chan struct{}, 8),
	}
}

func metaConsent(r *http.Request) bool {
	cookie, err := r.Cookie(metaConsentCookie)
	return err == nil && cookie.Value == "yes"
}

type metaEvent struct {
	Name   string            `json:"event_name"`
	Time   int64             `json:"event_time"`
	ID     string            `json:"event_id"`
	Source string            `json:"action_source"`
	URL    string            `json:"event_source_url"`
	User   map[string]string `json:"user_data"`
	Data   map[string]any    `json:"custom_data,omitempty"`
}

func (m *metaEvents) event(r *http.Request, name, id, path string, created time.Time) metaEvent {
	user := map[string]string{"client_user_agent": r.UserAgent()}
	for _, field := range []struct {
		key     string
		pattern *regexp.Regexp
	}{{"fbp", metaBrowserID}, {"fbc", metaClickCookie}} {
		if cookie, err := r.Cookie("narita_meta_" + field.key); err == nil && field.pattern.MatchString(cookie.Value) {
			user[field.key] = cookie.Value
		}
	}
	return metaEvent{name, created.Unix(), id, "website", m.origin + path, user, nil}
}

func metaCheckoutID(key string) string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte("narita:meta:checkout:"+key)))
}

func (m *metaEvents) beginCheckout(r *http.Request, key string, basket cart) {
	if m == nil || !metaConsent(r) {
		return
	}
	event := m.event(r, "InitiateCheckout", metaCheckoutID(key), "/", time.Now())
	event.Data = metaBasketData(basket)
	m.send(event)
}

func metaBasketData(basket cart) map[string]any {
	ids := make([]string, 0, len(basket.Lines))
	for _, line := range basket.Lines {
		if line.Kg > 0 {
			ids = append(ids, line.ShopifyVariant)
		}
	}
	return map[string]any{"currency": "IDR", "value": basket.Total, "content_ids": ids, "content_type": "product", "num_items": basket.Weight}
}

func (m *metaEvents) send(event metaEvent) {
	if m.token == "" || event.User["fbp"] == "" && event.User["fbc"] == "" {
		return
	}
	payload, err := json.Marshal(struct {
		Data     []metaEvent `json:"data"`
		TestCode string      `json:"test_event_code,omitempty"`
	}{[]metaEvent{event}, m.testCode})
	if err != nil {
		return
	}
	select {
	case m.slots <- struct{}{}:
	default:
		return
	}
	go func() {
		defer func() { <-m.slots }()
		request, err := http.NewRequest(http.MethodPost, m.endpoint, bytes.NewReader(payload))
		if err != nil {
			return
		}
		request.Header.Set("Content-Type", "application/json")
		request.Header.Set("Authorization", "Bearer "+m.token)
		res, err := m.client.Do(request)
		if err != nil {
			log.Print("Meta event delivery failed")
			return
		}
		defer res.Body.Close()
		if res.StatusCode/100 != 2 {
			log.Printf("Meta event rejected: HTTP %d", res.StatusCode)
			return
		}
		var response struct {
			Received int `json:"events_received"`
		}
		if json.NewDecoder(http.MaxBytesReader(nil, res.Body, 8<<10)).Decode(&response) != nil || response.Received != 1 {
			log.Print("Meta event receipt could not be confirmed")
		}
	}()
}

func (m *metaEvents) register(mux *http.ServeMux, store *sqlite.Store) {
	if m == nil {
		return
	}
	mux.HandleFunc("GET /statistik/meta", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "private, no-store")
		// The helper is frame-only. Direct visits, speculative requests, or
		// requests from another origin do not represent a consented page view.
		if r.Method != http.MethodGet || !metaConsent(r) || r.Header.Get("Sec-Fetch-Site") != "same-origin" || r.Header.Get("Sec-Fetch-Dest") != "iframe" {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		if key := r.URL.Query().Get("checkout"); key != "" {
			m.checkoutPixel(w, r, store, key)
			return
		}
		path := r.URL.Query().Get("page")
		var matched product
		for _, item := range products {
			if path == "/produk/"+item.Key {
				matched = item
				break
			}
		}
		if path != "/" && matched.Key == "" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		id, err := checkoutKey()
		if err != nil {
			authUnavailable(w)
			return
		}
		now := time.Now()
		event := m.event(r, "PageView", id, path, now)
		if event.User["fbp"] == "" {
			number, _ := strconv.ParseUint(id[:16], 16, 64)
			fbp := fmt.Sprintf("fb.1.%d.%d", now.UnixMilli(), number)
			writeMetaCookie(w, "narita_meta_fbp", fbp)
			event.User["fbp"] = fbp
		}
		if click := r.URL.Query().Get("click"); metaClick.MatchString(click) {
			fbc := fmt.Sprintf("fb.1.%d.%s", now.UnixMilli(), click)
			writeMetaCookie(w, "narita_meta_fbc", fbc)
			event.User["fbc"] = fbc
		}
		events := []metaEvent{event}
		if matched.Key != "" {
			content := event
			content.Name = "ViewContent"
			content.Data = map[string]any{
				"content_ids":      []string{matched.ShopifyVariant},
				"content_name":     matched.Name,
				"content_category": "Kerupuk Atom",
				"content_type":     "product",
				"currency":         "IDR",
				"value":            pricePerKg,
			}
			events = append(events, content)
		}
		for _, item := range events {
			m.send(item)
		}
		m.renderPixels(w, events)
	})
}

func writeMetaCookie(w http.ResponseWriter, name, value string) {
	http.SetCookie(w, &http.Cookie{Name: name, Value: value, Path: "/", Secure: true, SameSite: http.SameSiteLaxMode, MaxAge: int(metaLifetime.Seconds())})
}

func (m *metaEvents) checkoutPixel(w http.ResponseWriter, r *http.Request, store *sqlite.Store, key string) {
	buyer, _ := requestBuyer(store, r)
	if !buyer.valid() || len(key) != 32 {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	var query string
	var timestamp int64
	err := store.QueryRowContext(r.Context(), `SELECT cart,created_at FROM delivery_quotes
		WHERE id=? AND (account_id=? OR guest_browser_hash=?) AND created_at>=?`,
		key, buyer.accountValue(), buyer.guest, time.Now().Add(-10*time.Minute).Unix()).Scan(&query, &timestamp)
	values, parseErr := url.ParseQuery(query)
	basket := readCart(values)
	if err != nil || parseErr != nil || basket.Error != "" || basket.Weight <= 0 {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	event := m.event(r, "InitiateCheckout", metaCheckoutID(key), "/", time.Unix(timestamp, 0))
	event.Data = metaBasketData(basket)
	m.renderPixels(w, []metaEvent{event})
}

func (m *metaEvents) renderPixels(w http.ResponseWriter, events []metaEvent) {
	// Render beacons in a same-origin helper without a vendor script. The
	// browser and Conversions API both use the canonical public page URL.
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; img-src https://www.facebook.com; frame-ancestors 'self'")
	w.Header().Set("Referrer-Policy", "no-referrer")
	fmt.Fprint(w, `<!doctype html><html lang="id"><title>Statistik Meta</title>`)
	for _, event := range events {
		qs := url.Values{"id": {m.pixel}, "ev": {event.Name}, "eid": {event.ID}, "dl": {event.URL}, "noscript": {"1"}}
		for _, name := range []string{"fbp", "fbc"} {
			if value := event.User[name]; value != "" {
				qs.Set(name, value)
			}
		}
		for name, value := range event.Data {
			if ids, ok := value.([]string); ok {
				encoded, _ := json.Marshal(ids)
				value = string(encoded)
			}
			qs.Set("cd["+name+"]", fmt.Sprint(value))
		}
		fmt.Fprintf(w, `<img src="%s" width="1" height="1" alt="">`, html.EscapeString("https://www.facebook.com/tr?"+qs.Encode()))
	}
}
