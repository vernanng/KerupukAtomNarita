package httpserver

import (
	"crypto/subtle"
	"encoding/hex"
	"fmt"
	"html/template"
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

type metaAdminPage struct {
	StorefrontActive  bool
	IndexingEnabled   bool
	MetaEventsFlag    bool
	PixelID           string
	PixelValid        bool
	TokenConfigured   bool
	GraphVersion      string
	PublicOrigin      string
	PublicOriginHTTPS bool
	DefaultTestCode   string
	Stats             sqlite.MetaCAPIStats
	Events            []metaAdminEventRow
	FormToken         string
	Message           string
	Invalid           bool
	SelectedEvent     string
	SubmittedTestCode string
}

var metaAdminNotices = map[string]string{
	"test-sent":   "Test event sent to Meta Conversions API. Check Events Manager → Test Events and the delivery log below.",
	"test-failed": "Meta Conversions API test event failed. Check the error detail in the delivery log below.",
}

var metaAdminSupportedEvents = map[string]bool{
	"PageView":             true,
	"ViewContent":          true,
	"AddToCart":            true,
	"InitiateCheckout":     true,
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
}

type metaAdminHTTP struct {
	store *sqlite.Store
	views *template.Template
	meta  *metaEvents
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

func (h *metaAdminHTTP) adminPage(w http.ResponseWriter, r *http.Request) {
	noticeKey := r.URL.Query().Get("notice")
	h.render(w, r, http.StatusOK, metaAdminPage{
		Message: metaAdminNotices[noticeKey],
		Invalid: noticeKey == "test-failed",
	})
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
	case "Purchase":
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
