package httpserver

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"log"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"example.com/go-web-app/internal/catalog"
	"example.com/go-web-app/internal/sqlite"
)

const (
	metaConsentCookie       = "narita_meta_consent"
	metaLifetime            = 90 * 24 * time.Hour
	metaDefaultGraphVersion = "v27.0"
)

var (
	metaPixelID     = regexp.MustCompile(`^[0-9]{10,25}$`)
	metaBrowserID   = regexp.MustCompile(`^fb\.1\.[0-9]{13}\.[0-9]{1,20}$`)
	metaClick       = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,300}$`)
	metaClickCookie = regexp.MustCompile(`^fb\.1\.[0-9]{13}\.[a-zA-Z0-9_-]{1,300}$`)
	metaGraphVer    = regexp.MustCompile(`^v[0-9]+\.[0-9]+$`)
)

type metaEvents struct {
	store                                    *sqlite.Store
	graphVersion                             string
	pixel, token, origin, endpoint, testCode string
	client                                   *http.Client
	slots                                    chan struct{}
	pendingMu                                sync.Mutex
	pending                                  map[string]pendingPixel
}

type metaContentItem struct {
	ID        string `json:"id"`
	Quantity  int64  `json:"quantity"`
	ItemPrice int64  `json:"item_price"`
}

type metaDispatchResult struct {
	Status         string
	HTTPStatus     int
	EventsReceived int
	FBTraceID      string
	ErrorDetail    string
}

func metaGraphVersion() string {
	ver := strings.TrimSpace(os.Getenv("NARITA_META_GRAPH_VERSION"))
	if metaGraphVer.MatchString(ver) {
		return ver
	}
	return metaDefaultGraphVersion
}

func configuredMeta(store *sqlite.Store) *metaEvents {
	pixel := strings.TrimSpace(os.Getenv("NARITA_META_PIXEL_ID"))
	origin, err := canonicalGoogleOrigin(os.Getenv("NARITA_PUBLIC_URL"))
	if os.Getenv("NARITA_META_EVENTS") != "true" || os.Getenv("NARITA_SEARCH_INDEXING") != "true" ||
		!metaPixelID.MatchString(pixel) || err != nil || origin.Scheme != "https" {
		return nil
	}
	version := metaGraphVersion()
	return &metaEvents{
		store:        store,
		graphVersion: version,
		pixel:        pixel,
		token:        strings.TrimSpace(os.Getenv("NARITA_META_ACCESS_TOKEN")),
		origin:       origin.String(),
		endpoint:     "https://graph.facebook.com/" + version + "/" + pixel + "/events",
		testCode:     strings.TrimSpace(os.Getenv("NARITA_META_TEST_EVENT_CODE")),
		client: &http.Client{Timeout: 3 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		}},
		slots: make(chan struct{}, 8),
	}
}

func metaConsent(r *http.Request) bool {
	cookie, err := r.Cookie(metaConsentCookie)
	return err == nil && (cookie.Value == "auto" || cookie.Value == "yes")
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

func parsePublicIP(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	var addr netip.Addr
	if ap, err := netip.ParseAddrPort(raw); err == nil {
		addr = ap.Addr()
	} else if parsed, err := netip.ParseAddr(raw); err == nil {
		addr = parsed
	} else {
		return ""
	}
	addr = addr.Unmap()
	if !addr.IsValid() || addr.IsUnspecified() || addr.IsLoopback() || addr.IsPrivate() || addr.IsLinkLocalUnicast() || addr.IsMulticast() {
		return ""
	}
	return addr.String()
}

func metaTrustProxyIP() bool {
	return os.Getenv("NARITA_TRUST_PROXY_IP") == "true"
}

func metaClientIP(r *http.Request) string {
	if metaTrustProxyIP() {
		for _, header := range []string{"CF-Connecting-IP", "X-Real-IP"} {
			if ip := parsePublicIP(r.Header.Get(header)); ip != "" {
				return ip
			}
		}
		if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
			for _, part := range strings.Split(xff, ",") {
				if ip := parsePublicIP(part); ip != "" {
					return ip
				}
			}
		}
	}
	return parsePublicIP(r.RemoteAddr)
}

func metaExternalIDForBuyer(accountID int64, guestHash []byte) string {
	if accountID > 0 {
		return fmt.Sprintf("%x", sha256.Sum256([]byte(fmt.Sprintf("narita:meta:acct:%d", accountID))))
	}
	if len(guestHash) > 0 {
		return fmt.Sprintf("%x", sha256.Sum256([]byte(fmt.Sprintf("narita:meta:guest:%x", guestHash))))
	}
	return ""
}

func (m *metaEvents) requestExternalID(r *http.Request) string {
	if m != nil && m.store != nil {
		buyer, _ := requestBuyer(m.store, r)
		if extID := metaExternalIDForBuyer(buyer.account, buyer.guest); extID != "" {
			return extID
		}
	}
	if guest := readCookieToken(r, guestCheckoutCookie); guest != "" {
		return metaExternalIDForBuyer(0, hash(guest))
	}
	return ""
}

func metaCookiesFromRequest(r *http.Request) (fbp, fbc string) {
	for _, cookie := range r.CookiesNamed("narita_meta_fbp") {
		if metaBrowserID.MatchString(cookie.Value) {
			fbp = cookie.Value
			break
		}
	}
	if cookie, err := r.Cookie("narita_meta_fbc"); err == nil && metaClickCookie.MatchString(cookie.Value) {
		fbc = cookie.Value
	}
	return fbp, fbc
}

// Consent can be granted before the first PageView frame has finished.
func ensureMetaBrowser(w http.ResponseWriter, r *http.Request) string {
	fbp, _ := metaCookiesFromRequest(r)
	if fbp == "" {
		id, err := checkoutKey()
		if err != nil {
			return ""
		}
		number, _ := strconv.ParseUint(id[:16], 16, 64)
		fbp = fmt.Sprintf("fb.1.%d.%d", time.Now().UnixMilli(), number)
		writeMetaCookie(w, "narita_meta_fbp", fbp)
		r.AddCookie(&http.Cookie{Name: "narita_meta_fbp", Value: fbp})
	}
	return fbp
}

func (m *metaEvents) event(w http.ResponseWriter, r *http.Request, name, id, path string, created time.Time) metaEvent {
	user := map[string]string{"client_user_agent": r.UserAgent()}
	if ip := metaClientIP(r); ip != "" {
		user["client_ip_address"] = ip
	}
	if extID := m.requestExternalID(r); extID != "" {
		user["external_id"] = extID
	}
	user["fbp"] = ensureMetaBrowser(w, r)
	_, fbc := metaCookiesFromRequest(r)
	if fbc != "" {
		user["fbc"] = fbc
	}
	return metaEvent{name, created.Unix(), id, "website", m.origin + path, user, nil}
}

func metaCheckoutID(key string) string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte("narita:meta:checkout:"+key)))
}

func metaPaymentInfoID(orderID int64) string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte(fmt.Sprintf("narita:meta:payment_info:%d", orderID))))
}

func metaPurchaseID(orderID int64) string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte(fmt.Sprintf("narita:meta:purchase:%d", orderID))))
}

func metaProductByStorageKey(variant string) (product, bool) {
	for _, item := range products {
		if catalog.StorageKey(item.Key) == variant {
			return item, true
		}
	}
	return product{}, false
}

func metaBasketData(basket cart) map[string]any {
	ids := make([]string, 0, len(basket.Lines))
	contents := make([]metaContentItem, 0, len(basket.Lines))
	var numItems int64
	for _, line := range basket.Lines {
		if line.Qty > 0 {
			itemID := line.PackID(line.PackGrams)
			ids = append(ids, itemID)
			contents = append(contents, metaContentItem{
				ID:        itemID,
				Quantity:  line.Qty,
				ItemPrice: line.UnitPrice,
			})
			numItems += line.Qty
		}
	}
	return map[string]any{
		"currency":     "IDR",
		"value":        basket.Total,
		"content_ids":  ids,
		"contents":     contents,
		"content_type": "product",
		"num_items":    numItems,
	}
}

func metaOrderCustomData(orderID, total, totalKg int64, lines []sqlite.MetaOrderLine) map[string]any {
	ids := make([]string, 0, len(lines))
	contents := make([]metaContentItem, 0, len(lines))
	var numItems int64
	for _, line := range lines {
		packGrams := line.PackGrams
		if packGrams == 0 {
			packGrams = catalog.Pack1Kg
		}
		qty := line.Quantity
		if qty == 0 {
			qty = line.Kg
		}
		if qty <= 0 {
			continue
		}
		itemID := line.Variant
		if p, ok := metaProductByStorageKey(line.Variant); ok {
			itemID = p.PackID(packGrams)
		}
		unitPrice := line.UnitPrice
		if unitPrice <= 0 {
			if packGrams == catalog.Pack500g {
				unitPrice = pricePer500g
			} else {
				unitPrice = pricePerKg
			}
		}
		ids = append(ids, itemID)
		contents = append(contents, metaContentItem{
			ID:        itemID,
			Quantity:  qty,
			ItemPrice: unitPrice,
		})
		numItems += qty
	}
	if numItems == 0 {
		numItems = totalKg
	}
	return map[string]any{
		"currency":     "IDR",
		"value":        total,
		"order_id":     strconv.FormatInt(orderID, 10),
		"content_ids":  ids,
		"contents":     contents,
		"content_type": "product",
		"num_items":    numItems,
	}
}

const metaPendingPrefix = "narita_meta_pending_"

type pendingPixel struct {
	event metaEvent
	timer *time.Timer
}

// Redirects cannot render a Pixel. Each tab can leave its own opaque reference
// for the next consented frame, including after a trip to DOKU.
func (m *metaEvents) deferPixel(w http.ResponseWriter, event metaEvent) {
	key, err := checkoutKey()
	if err != nil {
		return
	}
	event.User = map[string]string{"fbp": event.User["fbp"], "fbc": event.User["fbc"], "external_id": event.User["external_id"]}
	m.pendingMu.Lock()
	defer m.pendingMu.Unlock()
	if len(m.pending) >= 4096 {
		log.Print("Meta browser event queue full")
		return
	}
	if m.pending == nil {
		m.pending = make(map[string]pendingPixel)
	}
	const lifetime = 30 * time.Minute
	timer := time.AfterFunc(lifetime, func() {
		m.pendingMu.Lock()
		delete(m.pending, key)
		m.pendingMu.Unlock()
	})
	m.pending[key] = pendingPixel{event, timer}
	http.SetCookie(w, &http.Cookie{Name: metaPendingPrefix + key, Value: "1", Path: "/", Secure: true, SameSite: http.SameSiteLaxMode, MaxAge: int(lifetime.Seconds())})
}

func (m *metaEvents) pendingPixels(w http.ResponseWriter, r *http.Request) {
	var events []metaEvent
	for _, c := range r.Cookies() {
		key, ok := strings.CutPrefix(c.Name, metaPendingPrefix)
		if !ok || len(key) != 32 {
			continue
		}
		http.SetCookie(w, &http.Cookie{Name: c.Name, Path: "/", Secure: true, SameSite: http.SameSiteLaxMode, MaxAge: -1})
		m.pendingMu.Lock()
		pixel, found := m.pending[key]
		delete(m.pending, key)
		m.pendingMu.Unlock()
		if found && pixel.timer.Stop() {
			events = append(events, pixel.event)
		}
	}
	if len(events) == 0 {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	m.renderPixels(w, events)
}

func (m *metaEvents) addToCart(w http.ResponseWriter, r *http.Request, added cart) {
	if m == nil || !metaConsent(r) || added.Error != "" || added.WeightGrams <= 0 {
		return
	}
	id, err := checkoutKey()
	if err != nil {
		return
	}
	event := m.event(w, r, "AddToCart", id, "/pesan/keranjang", time.Now())
	event.Data = metaBasketData(added)
	m.deferPixel(w, event)
	m.send(event)
}

func (m *metaEvents) beginCheckout(w http.ResponseWriter, r *http.Request, key string, basket cart, path string) {
	if m == nil || !metaConsent(r) || basket.Error != "" || basket.WeightGrams <= 0 {
		return
	}
	if path == "" {
		path = "/"
	}
	event := m.event(w, r, "InitiateCheckout", metaCheckoutID(key), path, time.Now())
	event.Data = metaBasketData(basket)
	m.deferPixel(w, event)
	m.send(event)
}

func (m *metaEvents) completeRegistration(w http.ResponseWriter, r *http.Request) {
	if m == nil || !metaConsent(r) {
		return
	}
	id, err := checkoutKey()
	if err != nil {
		return
	}
	event := m.event(w, r, "CompleteRegistration", id, "/masuk", time.Now())
	event.Data = map[string]any{
		"content_name": "Akun Narita",
		"status":       true,
	}
	m.deferPixel(w, event)
	m.send(event)
}

func (m *metaEvents) addPaymentInfo(w http.ResponseWriter, r *http.Request, orderID int64) {
	if m == nil || m.store == nil || orderID <= 0 || !metaConsent(r) {
		return
	}
	total, totalKg, lines, err := m.store.OrderForMetaEvent(r.Context(), orderID)
	if err != nil || len(lines) == 0 {
		return
	}
	event := m.event(w, r, "AddPaymentInfo", metaPaymentInfoID(orderID), fmt.Sprintf("/orders/%d", orderID), time.Now())
	event.Data = metaOrderCustomData(orderID, total, totalKg, lines)
	m.deferPixel(w, event)
	m.sendWithOrder(event, orderID, 0)
}

const metaRevokePrefix = "narita_meta_revoke_"
const metaRevokePath = "/statistik/meta/revoke"

// This cookie permits only withdrawal of an unsent event, even after logout.
func (m *metaEvents) revokeProof(name string) string {
	mac := hmac.New(sha256.New, []byte(m.token))
	mac.Write([]byte(name))
	return fmt.Sprintf("%x", mac.Sum(nil))
}

func (m *metaEvents) recordOrderAttribution(w http.ResponseWriter, r *http.Request, orderID int64) {
	if m == nil || m.store == nil || orderID <= 0 || !metaConsent(r) {
		return
	}
	fbp := ensureMetaBrowser(w, r)
	_, fbc := metaCookiesFromRequest(r)
	if fbp == "" && fbc == "" {
		return
	}
	if err := m.store.SaveMetaOrderAttribution(r.Context(), orderID, fbp, fbc, r.UserAgent(), metaClientIP(r)); err != nil {
		log.Printf("meta order attribution save: %v", err)
		return
	}
	if m.token != "" {
		name := metaRevokePrefix + strconv.FormatInt(orderID, 10)
		http.SetCookie(w, &http.Cookie{Name: name, Value: m.revokeProof(name), Path: metaRevokePath, HttpOnly: true, Secure: true, SameSite: http.SameSiteStrictMode, MaxAge: int(metaLifetime.Seconds())})
	}
}

func (m *metaEvents) recordPaidOrder(ctx context.Context, orderID int64) {
	if m == nil || m.store == nil || orderID <= 0 {
		return
	}
	claimedAt := time.Now().Unix()
	attr, total, totalKg, accountID, guestHash, lines, claimed, err := m.store.ClaimMetaOrderPurchase(ctx, orderID, claimedAt)
	if err != nil {
		log.Printf("meta purchase claim: %v", err)
		return
	}
	if !claimed {
		return
	}
	if m.token == "" || (attr.FBP == "" && attr.FBC == "") {
		_ = m.store.ReleaseMetaOrderPurchaseClaim(context.Background(), orderID, claimedAt)
		return
	}
	user := map[string]string{}
	if attr.ClientUserAgent != "" {
		user["client_user_agent"] = attr.ClientUserAgent
	}
	if attr.ClientIPAddress != "" {
		user["client_ip_address"] = attr.ClientIPAddress
	}
	if extID := metaExternalIDForBuyer(accountID, guestHash); extID != "" {
		user["external_id"] = extID
	}
	if attr.FBP != "" {
		user["fbp"] = attr.FBP
	}
	if attr.FBC != "" {
		user["fbc"] = attr.FBC
	}
	event := metaEvent{
		Name:   "Purchase",
		Time:   time.Now().Unix(),
		ID:     metaPurchaseID(orderID),
		Source: "website",
		URL:    fmt.Sprintf("%s/orders/%d", m.origin, orderID),
		User:   user,
		Data:   metaOrderCustomData(orderID, total, totalKg, lines),
	}
	m.sendWithOrder(event, orderID, claimedAt)
}

func (m *metaEvents) recordPaidDokuReference(ctx context.Context, ref string) {
	if m == nil || m.store == nil || ref == "" {
		return
	}
	orderID, err := m.store.PaidOrderForDokuReference(ctx, ref)
	if err != nil {
		log.Printf("meta doku paid lookup: %v", err)
		return
	}
	if orderID > 0 {
		m.recordPaidOrder(ctx, orderID)
	}
}

func dispatchMetaEvent(ctx context.Context, client *http.Client, endpoint, token, testCode string, event metaEvent) metaDispatchResult {
	payload, err := json.Marshal(struct {
		Data     []metaEvent `json:"data"`
		TestCode string      `json:"test_event_code,omitempty"`
	}{[]metaEvent{event}, testCode})
	if err != nil {
		return metaDispatchResult{Status: "failed", ErrorDetail: "Failed to encode Meta event payload"}
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(payload))
	if err != nil {
		return metaDispatchResult{Status: "failed", ErrorDetail: "Invalid Meta Conversions API endpoint"}
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Authorization", "Bearer "+token)

	res, err := client.Do(request)
	if err != nil {
		return metaDispatchResult{Status: "failed", ErrorDetail: "Meta event delivery failed"}
	}
	defer res.Body.Close()

	rawBody, _ := io.ReadAll(http.MaxBytesReader(nil, res.Body, 8<<10))
	var parsed struct {
		EventsReceived int    `json:"events_received"`
		FBTraceID      string `json:"fbtrace_id"`
		Error          *struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	_ = json.Unmarshal(rawBody, &parsed)

	result := metaDispatchResult{
		HTTPStatus:     res.StatusCode,
		EventsReceived: parsed.EventsReceived,
		FBTraceID:      parsed.FBTraceID,
	}
	if res.StatusCode/100 == 2 && parsed.EventsReceived >= 1 {
		result.Status = "sent"
		return result
	}
	result.Status = "failed"
	if parsed.Error != nil && parsed.Error.Message != "" {
		result.ErrorDetail = parsed.Error.Message
	} else if res.StatusCode/100 != 2 {
		result.ErrorDetail = fmt.Sprintf("HTTP %d", res.StatusCode)
	} else {
		result.ErrorDetail = "Meta event receipt could not be confirmed"
	}
	return result
}

func (m *metaEvents) send(event metaEvent) {
	m.sendWithOrder(event, 0, 0)
}

func (m *metaEvents) sendWithOrder(event metaEvent, orderID, purchaseClaimedAt int64) {
	releaseClaim := func() {
		if orderID > 0 && purchaseClaimedAt > 0 && m != nil && m.store != nil {
			_ = m.store.ReleaseMetaOrderPurchaseClaim(context.Background(), orderID, purchaseClaimedAt)
		}
	}
	if m == nil || m.token == "" || (event.User["fbp"] == "" && event.User["fbc"] == "") {
		releaseClaim()
		return
	}
	select {
	case m.slots <- struct{}{}:
	default:
		releaseClaim()
		return
	}
	go func() {
		defer func() { <-m.slots }()
		ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
		defer cancel()
		result := dispatchMetaEvent(ctx, m.client, m.endpoint, m.token, m.testCode, event)
		if result.Status != "sent" {
			if result.HTTPStatus == 0 || result.HTTPStatus == http.StatusTooManyRequests || result.HTTPStatus >= 500 {
				releaseClaim()
			}
			if result.HTTPStatus > 0 {
				log.Printf("Meta %s rejected: HTTP %d", event.Name, result.HTTPStatus)
			} else {
				log.Printf("Meta %s delivery failed", event.Name)
			}
		}
		if m.store != nil {
			recordCtx, recordCancel := context.WithTimeout(context.Background(), 2*time.Second)
			_ = m.store.RecordMetaCAPIEvent(recordCtx, sqlite.MetaCAPIEvent{
				EventName:      event.Name,
				EventID:        event.ID,
				OrderID:        orderID,
				SourceURL:      event.URL,
				TestEventCode:  m.testCode,
				Status:         result.Status,
				HTTPStatus:     result.HTTPStatus,
				EventsReceived: result.EventsReceived,
				FBTraceID:      result.FBTraceID,
				ErrorDetail:    result.ErrorDetail,
			})
			recordCancel()
		}
	}()
}

func metaPublicPageAllowed(path string) (product, int64, bool) {
	for _, item := range products {
		if path == "/produk/"+item.Key {
			return item, catalog.Pack1Kg, true
		}
		if path == "/produk/"+item.Pack500gKey() {
			return item, catalog.Pack500g, true
		}
	}
	for _, info := range shopInformationPages {
		if path == info.Path {
			return product{}, 0, true
		}
	}
	if path == "/" || path == "/pesan" || path == "/blog" {
		return product{}, 0, true
	}
	return product{}, 0, false
}

func (m *metaEvents) register(mux *http.ServeMux, store *sqlite.Store) {
	if m == nil {
		return
	}
	mux.HandleFunc("POST "+metaRevokePath, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Sec-Fetch-Site") != "same-origin" || store == nil {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		// Older orders predate the signed withdrawal cookie. Require both
		// the original measurement ID and the buyer session for those.
		r.Body = http.MaxBytesReader(w, r.Body, 256)
		if fbp := r.PostFormValue("fbp"); metaBrowserID.MatchString(fbp) {
			buyer, _ := requestBuyer(store, r)
			if buyer.valid() {
				_, err := store.ExecContext(r.Context(), `DELETE FROM meta_order_attribution
					WHERE purchase_sent_at=0 AND fbp=? AND order_id IN
					(SELECT id FROM orders WHERE account_id=? OR guest_browser_hash=?)`, fbp, buyer.accountValue(), buyer.guest)
				if err != nil {
					log.Printf("meta opt-out: %v", err)
					w.WriteHeader(http.StatusServiceUnavailable)
					return
				}
			}
		}
		for _, cookie := range r.Cookies() {
			raw, ok := strings.CutPrefix(cookie.Name, metaRevokePrefix)
			if !ok || m.token == "" || !hmac.Equal([]byte(cookie.Value), []byte(m.revokeProof(cookie.Name))) {
				continue
			}
			_, err := store.ExecContext(r.Context(), `DELETE FROM meta_order_attribution WHERE purchase_sent_at=0 AND order_id=?`, raw)
			if err != nil {
				log.Printf("meta opt-out: %v", err)
				w.WriteHeader(http.StatusServiceUnavailable)
				return
			}
			http.SetCookie(w, &http.Cookie{Name: cookie.Name, Path: metaRevokePath, HttpOnly: true, Secure: true, SameSite: http.SameSiteStrictMode, MaxAge: -1})
		}
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("GET /statistik/meta", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "private, no-store")
		// The helper is frame-only. Direct visits, speculative requests, or
		// requests from another origin do not represent a consented page view.
		if r.Method != http.MethodGet || !metaConsent(r) || r.Header.Get("Sec-Fetch-Site") != "same-origin" || r.Header.Get("Sec-Fetch-Dest") != "iframe" {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		if r.URL.Query().Has("pending") {
			m.pendingPixels(w, r)
			return
		}
		if rawOrderID := r.URL.Query().Get("purchase"); rawOrderID != "" {
			m.purchasePixel(w, r, store, rawOrderID)
			return
		}
		path := r.URL.Query().Get("page")
		matched, packGrams, allowed := metaPublicPageAllowed(path)
		if !allowed {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		id, err := checkoutKey()
		if err != nil {
			authUnavailable(w)
			return
		}
		now := time.Now()
		event := m.event(w, r, "PageView", id, path, now)
		if click := r.URL.Query().Get("click"); metaClick.MatchString(click) {
			fbc := fmt.Sprintf("fb.1.%d.%s", now.UnixMilli(), click)
			writeMetaCookie(w, "narita_meta_fbc", fbc)
			event.User["fbc"] = fbc
		}
		events := []metaEvent{event}
		if matched.Key != "" {
			packID := matched.PackID(packGrams)
			packPrice := matched.PackPrice(packGrams)
			content := event
			content.Name = "ViewContent"
			content.Data = map[string]any{
				"content_ids":      []string{packID},
				"contents":         []metaContentItem{{ID: packID, Quantity: 1, ItemPrice: packPrice}},
				"content_name":     matched.Name + " " + matched.PackLabel(packGrams),
				"content_category": "Kerupuk Atom",
				"content_type":     "product",
				"currency":         "IDR",
				"value":            packPrice,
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

func (m *metaEvents) purchasePixel(w http.ResponseWriter, r *http.Request, store *sqlite.Store, rawOrderID string) {
	buyer, _ := requestBuyer(store, r)
	orderID, err := strconv.ParseInt(rawOrderID, 10, 64)
	if store == nil || !buyer.valid() || err != nil || orderID <= 0 {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	var total, totalKg int64
	err = store.QueryRowContext(r.Context(), `SELECT total,total_kg FROM orders
		WHERE id=? AND status='paid' AND (account_id=? OR guest_browser_hash=?)`,
		orderID, buyer.accountValue(), buyer.guest).Scan(&total, &totalKg)
	if err != nil {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	attributed, err := store.HasMetaOrderAttribution(r.Context(), orderID)
	if err != nil || !attributed {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	_, _, lines, err := store.OrderForMetaEvent(r.Context(), orderID)
	if err != nil || len(lines) == 0 {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	event := m.event(w, r, "Purchase", metaPurchaseID(orderID), fmt.Sprintf("/orders/%d", orderID), time.Now())
	event.Data = metaOrderCustomData(orderID, total, totalKg, lines)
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
		if extID := event.User["external_id"]; extID != "" {
			qs.Set("ud[external_id]", extID)
		}
		for name, value := range event.Data {
			switch v := value.(type) {
			case []string, []metaContentItem:
				encoded, _ := json.Marshal(v)
				value = string(encoded)
			}
			qs.Set("cd["+name+"]", fmt.Sprint(value))
		}
		fmt.Fprintf(w, `<img src="%s" width="1" height="1" alt="">`, html.EscapeString("https://www.facebook.com/tr?"+qs.Encode()))
	}
}
