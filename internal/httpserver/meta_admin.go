package httpserver

import (
	"context"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"html/template"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"example.com/go-web-app/internal/sqlite"
)

const metaAdminPath = "/admin/meta"

var metaTestCodePattern = regexp.MustCompile(`^[A-Za-z0-9_-]{4,64}$`)

type metaAdminEventRow struct {
	sqlite.MetaCAPIEvent
	Time string
}

type metaQualityEvent struct {
	EventName         string
	EMQScore          string
	CoveragePct       string
	EventIDServerPct  string
	EventIDBrowserPct string
	FBPServerPct      string
	FBPBrowserPct     string
}

type metaAdminPage struct {
	StorefrontActive     bool
	IndexingEnabled      bool
	MetaEventsFlag       bool
	TrustProxyIP         bool
	PixelID              string
	PixelValid           bool
	TokenConfigured      bool
	GraphVersion         string
	PublicOrigin         string
	PublicOriginHTTPS    bool
	DefaultTestCode      string
	PendingPurchaseCount int
	Stats                sqlite.MetaCAPIStats
	Events               []metaAdminEventRow
	QualityChecked       bool
	QualityError         string
	QualityEvents        []metaQualityEvent
	FormToken            string
	Message              string
	Invalid              bool
	SelectedEvent        string
	SubmittedTestCode    string
}

var metaAdminNotices = map[string]string{
	"test-sent":         "Test event sent to Meta Conversions API. Check Events Manager → Test Events and the delivery log below.",
	"test-failed":       "Meta Conversions API test event failed. Check the error detail in the delivery log below.",
	"purchases-retried": "Queued pending paid Purchase events for Meta Conversions API delivery. Check the delivery log below.",
	"purchases-none":    "No pending paid Purchase events needed retry.",
}

var metaAdminSupportedEvents = map[string]bool{
	"PageView":             true,
	"ViewContent":          true,
	"AddToCart":            true,
	"InitiateCheckout":     true,
	"AddPaymentInfo":       true,
	"Purchase":             true,
	"CompleteRegistration": true,
}

func metaFormToken(session string) string {
	return hex.EncodeToString(hash("narita:meta-admin:" + session))
}

func registerMetaAdmin(mux *http.ServeMux, store *sqlite.Store, views *template.Template, meta *metaEvents) {
	h := &metaAdminHTTP{store: store, views: views, meta: meta}
	mux.HandleFunc("GET "+metaAdminPath, h.adminPage)
	mux.HandleFunc("POST "+metaAdminPath+"/test-event", h.sendTestEvent)
	mux.HandleFunc("POST "+metaAdminPath+"/retry-purchases", h.retryPurchases)
}

type metaAdminHTTP struct {
	store           *sqlite.Store
	views           *template.Template
	meta            *metaEvents
	qualityEndpoint string
}

func (h *metaAdminHTTP) testClient(pixel, version string) (*http.Client, string) {
	if h.meta != nil && h.meta.client != nil && h.meta.endpoint != "" {
		return h.meta.client, h.meta.endpoint
	}
	client := &http.Client{Timeout: 4 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}}
	return client, "https://graph.facebook.com/" + version + "/" + pixel + "/events"
}

func (h *metaAdminHTTP) datasetQualityClient(pixel, version string) (*http.Client, string) {
	if h.qualityEndpoint != "" && h.meta != nil && h.meta.client != nil {
		return h.meta.client, h.qualityEndpoint
	}
	client := &http.Client{Timeout: 5 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}}
	if h.meta != nil && h.meta.client != nil {
		client = h.meta.client
	}
	endpoint := h.qualityEndpoint
	if endpoint == "" {
		q := url.Values{
			"dataset_id": {pixel},
			"fields":     {"web{event_name,event_match_quality,dedupe_key_feedback,event_coverage}"},
		}
		endpoint = "https://graph.facebook.com/" + version + "/dataset_quality?" + q.Encode()
	}
	return client, endpoint
}

func (h *metaAdminHTTP) requireAdminPost(w http.ResponseWriter, r *http.Request) bool {
	_, _, ok := currentAccount(h.store, r)
	if !ok {
		http.Error(w, "Sign in to continue.", http.StatusUnauthorized)
		return false
	}
	r.Body = http.MaxBytesReader(w, r.Body, 8192)
	if err := r.ParseForm(); err != nil {
		http.Error(w, "The form is invalid.", http.StatusBadRequest)
		return false
	}
	session := readCookieToken(r, sessionCookie)
	if r.Header.Get("Sec-Fetch-Site") == "same-site" ||
		subtle.ConstantTimeCompare([]byte(metaFormToken(session)), []byte(r.PostForm.Get("form_token"))) != 1 {
		http.Error(w, "Reopen Meta Conversions API and try again.", http.StatusForbidden)
		return false
	}
	return true
}

func (h *metaAdminHTTP) buildPage(r *http.Request, page metaAdminPage) metaAdminPage {
	pixel := strings.TrimSpace(os.Getenv("NARITA_META_PIXEL_ID"))
	token := strings.TrimSpace(os.Getenv("NARITA_META_ACCESS_TOKEN"))
	testCode := strings.TrimSpace(os.Getenv("NARITA_META_TEST_EVENT_CODE"))
	origin, err := canonicalGoogleOrigin(os.Getenv("NARITA_PUBLIC_URL"))
	session := readCookieToken(r, sessionCookie)

	page.StorefrontActive = h.meta != nil
	page.IndexingEnabled = os.Getenv("NARITA_SEARCH_INDEXING") == "true"
	page.MetaEventsFlag = os.Getenv("NARITA_META_EVENTS") == "true"
	page.TrustProxyIP = metaTrustProxyIP()
	page.PixelID = pixel
	page.PixelValid = metaPixelID.MatchString(pixel)
	page.TokenConfigured = token != ""
	page.GraphVersion = metaGraphVersion()
	if err == nil {
		page.PublicOrigin = origin.String()
		page.PublicOriginHTTPS = origin.Scheme == "https"
	} else {
		page.PublicOrigin = strings.TrimSpace(os.Getenv("NARITA_PUBLIC_URL"))
	}
	page.DefaultTestCode = testCode
	page.FormToken = metaFormToken(session)
	if page.SelectedEvent == "" {
		page.SelectedEvent = "PageView"
	}
	if page.SubmittedTestCode == "" {
		page.SubmittedTestCode = testCode
	}
	if h.store != nil {
		ctx := r.Context()
		page.Stats, _ = h.store.MetaCAPIStats(ctx)
		if pending, err := h.store.PendingMetaPurchaseOrders(ctx, 100); err == nil {
			page.PendingPurchaseCount = len(pending)
		}
		events, _ := h.store.ListMetaCAPIEvents(ctx, 25)
		for _, ev := range events {
			page.Events = append(page.Events, metaAdminEventRow{
				MetaCAPIEvent: ev,
				Time:          adminPaymentTime(ev.CreatedAt),
			})
		}
	}
	return page
}

func (h *metaAdminHTTP) render(w http.ResponseWriter, r *http.Request, status int, page metaAdminPage) {
	data := h.buildPage(r, page)
	data.Invalid = page.Invalid || status >= 400
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if data.Invalid {
		w.Header().Set("HX-Push-Url", "false")
	}
	w.WriteHeader(status)
	if err := h.views.ExecuteTemplate(w, "meta-admin", data); err != nil {
		log.Printf("meta admin template: %v", err)
	}
}

func formatMetaPercent(pct *float64) string {
	if pct == nil {
		return "—"
	}
	return fmt.Sprintf("%.1f%%", *pct)
}

func fetchMetaDatasetQuality(ctx context.Context, client *http.Client, endpoint, token string) ([]metaQualityEvent, string) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, "Invalid Dataset Quality API endpoint."
	}
	req.Header.Set("Authorization", "Bearer "+token)
	res, err := client.Do(req)
	if err != nil {
		return nil, "Could not reach Meta Dataset Quality API."
	}
	defer res.Body.Close()

	rawBody, _ := io.ReadAll(http.MaxBytesReader(nil, res.Body, 32<<10))
	var parsed struct {
		Web []struct {
			EventName         string `json:"event_name"`
			EventMatchQuality *struct {
				CompositeScore *float64 `json:"composite_score"`
			} `json:"event_match_quality"`
			EventCoverage *struct {
				Percentage *float64 `json:"percentage"`
			} `json:"event_coverage"`
			DedupeKeyFeedback []struct {
				DedupeKey string `json:"dedupe_key"`
				Browser   *struct {
					Percentage *float64 `json:"percentage"`
				} `json:"browser_events_with_dedupe_key"`
				Server *struct {
					Percentage *float64 `json:"percentage"`
				} `json:"server_events_with_dedupe_key"`
			} `json:"dedupe_key_feedback"`
		} `json:"web"`
		Error *struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(rawBody, &parsed); err != nil {
		return nil, "Could not parse Dataset Quality API response."
	}
	if res.StatusCode/100 != 2 {
		if parsed.Error != nil && parsed.Error.Message != "" {
			return nil, parsed.Error.Message
		}
		return nil, fmt.Sprintf("Dataset Quality API returned HTTP %d.", res.StatusCode)
	}
	rows := make([]metaQualityEvent, 0, len(parsed.Web))
	for _, item := range parsed.Web {
		row := metaQualityEvent{
			EventName:         item.EventName,
			EMQScore:          "—",
			CoveragePct:       "—",
			EventIDServerPct:  "—",
			EventIDBrowserPct: "—",
			FBPServerPct:      "—",
			FBPBrowserPct:     "—",
		}
		if item.EventMatchQuality != nil && item.EventMatchQuality.CompositeScore != nil {
			row.EMQScore = fmt.Sprintf("%.1f / 10", *item.EventMatchQuality.CompositeScore)
		}
		if item.EventCoverage != nil {
			row.CoveragePct = formatMetaPercent(item.EventCoverage.Percentage)
		}
		for _, fb := range item.DedupeKeyFeedback {
			var bPct, sPct *float64
			if fb.Browser != nil {
				bPct = fb.Browser.Percentage
			}
			if fb.Server != nil {
				sPct = fb.Server.Percentage
			}
			switch fb.DedupeKey {
			case "event_id":
				row.EventIDBrowserPct = formatMetaPercent(bPct)
				row.EventIDServerPct = formatMetaPercent(sPct)
			case "fbp":
				row.FBPBrowserPct = formatMetaPercent(bPct)
				row.FBPServerPct = formatMetaPercent(sPct)
			}
		}
		rows = append(rows, row)
	}
	return rows, ""
}

func (h *metaAdminHTTP) adminPage(w http.ResponseWriter, r *http.Request) {
	noticeKey := r.URL.Query().Get("notice")
	page := metaAdminPage{
		Message: metaAdminNotices[noticeKey],
		Invalid: noticeKey == "test-failed",
	}
	if r.URL.Query().Get("quality") == "1" {
		page.QualityChecked = true
		pixel := strings.TrimSpace(os.Getenv("NARITA_META_PIXEL_ID"))
		token := strings.TrimSpace(os.Getenv("NARITA_META_ACCESS_TOKEN"))
		if !metaPixelID.MatchString(pixel) || token == "" {
			page.QualityError = "Configure NARITA_META_PIXEL_ID and NARITA_META_ACCESS_TOKEN before checking Dataset Quality."
		} else {
			client, endpoint := h.datasetQualityClient(pixel, metaGraphVersion())
			page.QualityEvents, page.QualityError = fetchMetaDatasetQuality(r.Context(), client, endpoint, token)
		}
	}
	h.render(w, r, http.StatusOK, page)
}

func buildAdminTestEvent(r *http.Request, eventName, sourceOrigin string) (metaEvent, error) {
	id, err := checkoutKey()
	if err != nil {
		return metaEvent{}, err
	}
	now := time.Now()
	fbp, fbc := metaCookiesFromRequest(r)
	if fbp == "" {
		number, _ := strconv.ParseUint(id[:16], 16, 64)
		fbp = fmt.Sprintf("fb.1.%d.%d", now.UnixMilli(), number)
	}
	user := map[string]string{
		"client_user_agent": r.UserAgent(),
		"fbp":               fbp,
	}
	if fbc != "" {
		user["fbc"] = fbc
	}
	if ip := metaClientIP(r); ip != "" {
		user["client_ip_address"] = ip
	}
	ev := metaEvent{
		Name:   eventName,
		Time:   now.Unix(),
		ID:     "admin-test-" + id[:16],
		Source: "website",
		URL:    sourceOrigin + "/",
		User:   user,
	}
	sample := products[0]
	sampleContent := []metaContentItem{{ID: sample.ShopifyVariant, Quantity: 1, ItemPrice: pricePerKg}}
	switch eventName {
	case "ViewContent":
		ev.URL = sourceOrigin + "/produk/" + sample.Key
		ev.Data = map[string]any{
			"content_ids":      []string{sample.ShopifyVariant},
			"contents":         sampleContent,
			"content_name":     sample.Name,
			"content_category": "Kerupuk Atom",
			"content_type":     "product",
			"currency":         "IDR",
			"value":            pricePerKg,
		}
	case "AddToCart":
		ev.URL = sourceOrigin + "/pesan/keranjang"
		ev.Data = map[string]any{
			"currency":     "IDR",
			"value":        pricePerKg,
			"content_ids":  []string{sample.ShopifyVariant},
			"contents":     sampleContent,
			"content_type": "product",
			"num_items":    int64(1),
		}
	case "InitiateCheckout":
		ev.URL = sourceOrigin + "/pesan/checkout"
		ev.Data = map[string]any{
			"currency":     "IDR",
			"value":        pricePerKg,
			"content_ids":  []string{sample.ShopifyVariant},
			"contents":     sampleContent,
			"content_type": "product",
			"num_items":    int64(1),
		}
	case "AddPaymentInfo", "Purchase":
		ev.URL = sourceOrigin + "/orders/0"
		ev.Data = map[string]any{
			"currency":     "IDR",
			"value":        pricePerKg,
			"order_id":     "test-" + id[:8],
			"content_ids":  []string{sample.ShopifyVariant},
			"contents":     sampleContent,
			"content_type": "product",
			"num_items":    int64(1),
		}
	case "CompleteRegistration":
		ev.URL = sourceOrigin + "/masuk"
		ev.Data = map[string]any{
			"content_name": "Akun Narita",
			"status":       true,
		}
	}
	return ev, nil
}

func (h *metaAdminHTTP) sendTestEvent(w http.ResponseWriter, r *http.Request) {
	if !h.requireAdminPost(w, r) {
		return
	}
	eventName := strings.TrimSpace(r.PostForm.Get("event_name"))
	testCode := strings.TrimSpace(r.PostForm.Get("test_event_code"))
	page := metaAdminPage{
		SelectedEvent:     eventName,
		SubmittedTestCode: testCode,
	}
	if !metaAdminSupportedEvents[eventName] {
		page.Message = "Select a valid standard Meta Conversions API event."
		h.render(w, r, http.StatusBadRequest, page)
		return
	}
	if !metaTestCodePattern.MatchString(testCode) {
		page.Message = "Enter a valid Test Event Code (for example TEST12345) from Meta Events Manager so test events do not mix with live attribution."
		h.render(w, r, http.StatusBadRequest, page)
		return
	}
	pixel := strings.TrimSpace(os.Getenv("NARITA_META_PIXEL_ID"))
	token := strings.TrimSpace(os.Getenv("NARITA_META_ACCESS_TOKEN"))
	if !metaPixelID.MatchString(pixel) || token == "" {
		page.Message = "Configure NARITA_META_PIXEL_ID and NARITA_META_ACCESS_TOKEN in the server environment before sending a test event."
		h.render(w, r, http.StatusBadRequest, page)
		return
	}
	sourceOrigin := "https://kerupukatomnarita.com"
	if origin, err := canonicalGoogleOrigin(os.Getenv("NARITA_PUBLIC_URL")); err == nil && origin.Scheme == "https" {
		sourceOrigin = origin.String()
	}
	ev, err := buildAdminTestEvent(r, eventName, sourceOrigin)
	if err != nil {
		http.Error(w, "Could not prepare test event.", http.StatusInternalServerError)
		return
	}
	version := metaGraphVersion()
	client, endpoint := h.testClient(pixel, version)
	result := dispatchMetaEvent(r.Context(), client, endpoint, token, testCode, ev)
	if h.store != nil {
		_ = h.store.RecordMetaCAPIEvent(r.Context(), sqlite.MetaCAPIEvent{
			EventName:      ev.Name,
			EventID:        ev.ID,
			SourceURL:      ev.URL,
			TestEventCode:  testCode,
			Status:         result.Status,
			HTTPStatus:     result.HTTPStatus,
			EventsReceived: result.EventsReceived,
			FBTraceID:      result.FBTraceID,
			ErrorDetail:    result.ErrorDetail,
		})
	}
	notice := "test-sent"
	if result.Status != "sent" {
		notice = "test-failed"
	}
	redirectPage(w, r, metaAdminPath+"?notice="+url.QueryEscape(notice))
}

func (h *metaAdminHTTP) retryPurchases(w http.ResponseWriter, r *http.Request) {
	if !h.requireAdminPost(w, r) {
		return
	}
	if h.meta == nil || h.meta.token == "" {
		h.render(w, r, http.StatusBadRequest, metaAdminPage{
			Message: "Storefront Meta Conversions API must be active with NARITA_META_ACCESS_TOKEN configured to retry paid Purchase events.",
		})
		return
	}
	limit := cap(h.meta.slots)
	if limit <= 0 {
		limit = 8
	}
	ids, err := h.store.PendingMetaPurchaseOrders(r.Context(), limit)
	if err != nil {
		http.Error(w, "Could not read pending Purchase attributions.", http.StatusInternalServerError)
		return
	}
	if len(ids) == 0 {
		redirectPage(w, r, metaAdminPath+"?notice=purchases-none")
		return
	}
	for _, orderID := range ids {
		h.meta.recordPaidOrder(r.Context(), orderID)
	}
	redirectPage(w, r, metaAdminPath+"?notice=purchases-retried")
}
