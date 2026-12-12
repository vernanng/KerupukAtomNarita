package httpserver

import (
	"crypto/subtle"
	"encoding/hex"
	"html/template"
	"log"
	"net/http"
	"strings"

	"example.com/go-web-app/internal/catalog"
	"example.com/go-web-app/internal/sqlite"
)

const googleAdminPath = "/admin/google"

type googleVariantStatus struct {
	Name           string
	Key            string
	ShopifyVariant string
	AvailableKg    int64
}

type googlePurchaseLogRow struct {
	OrderID           int64
	Status            string
	PurchaseSentTime  string
	AdsConversionTime string
	CreatedTime       string
}

type googleAdminPage struct {
	PublicOrigin        string
	IndexingEnabled     bool
	GoogleEventsEnabled bool
	APISecretSet        bool
	SiteMetaSet         bool
	SiteFileName        string
	MeasurementID       string
	AdsID               string
	AdsPageViewTarget   string
	AdsViewItemTarget   string
	AdsPurchaseTarget   string
	MerchantTagID       string
	BusinessPlaceID     string
	StoreCode           string
	OAuthEnabled        bool
	OAuthClientMasked   string
	OAuthSecretSet      bool
	AdminEmail          string
	ExpectedOrigin      string
	ExpectedCallbackURI string
	PreviewCallbackURI  string
	Shop                sqlite.Shop
	GeoLat              float64
	GeoLng              float64
	FullPlusCode        string
	InStockCount        int
	TotalVariants       int
	Variants            []googleVariantStatus
	GAStats             sqlite.GoogleAnalyticsStats
	PurchaseLogs        []googlePurchaseLogRow
	FormToken           string
	Message             string
	Invalid             bool
}

var googleAdminNotices = map[string]string{
	"mp-valid": "GA4 Measurement Protocol debug payload validated cleanly (0 validation errors).",
}

func googleAdminFormToken(session string) string {
	return hex.EncodeToString(hash("narita:google-admin:" + session))
}

func maskGoogleClientID(id string) string {
	id = strings.TrimSpace(id)
	if id == "" {
		return ""
	}
	if len(id) <= 18 {
		return id[:min(4, len(id))] + "…"
	}
	return id[:8] + "…" + id[len(id)-12:]
}

func registerGoogleAdmin(
	mux *http.ServeMux,
	store *sqlite.Store,
	views *template.Template,
	cfg googleConfig,
	publicOrigin string,
	provider *googleProvider,
	oauthClientID string,
	oauthSecretSet bool,
	ownerEmail string,
	analytics *storeAnalytics,
) {
	h := &googleAdminHTTP{
		store:          store,
		views:          views,
		cfg:            cfg,
		publicOrigin:   publicOrigin,
		provider:       provider,
		oauthClientID:  oauthClientID,
		oauthSecretSet: oauthSecretSet,
		ownerEmail:     ownerEmail,
		analytics:      analytics,
	}
	mux.HandleFunc("GET "+googleAdminPath, h.adminPage)
	mux.HandleFunc("POST "+googleAdminPath+"/validate-mp", h.validateMP)
}

type googleAdminHTTP struct {
	store          *sqlite.Store
	views          *template.Template
	cfg            googleConfig
	publicOrigin   string
	provider       *googleProvider
	oauthClientID  string
	oauthSecretSet bool
	ownerEmail     string
	analytics      *storeAnalytics
}

func (h *googleAdminHTTP) buildPage(r *http.Request, message string, invalid bool) googleAdminPage {
	session := readCookieToken(r, sessionCookie)
	page := googleAdminPage{
		PublicOrigin:        h.publicOrigin,
		IndexingEnabled:     h.publicOrigin != "",
		GoogleEventsEnabled: googleEventsEnabled(),
		APISecretSet:        h.cfg.GA4APISecret != "",
		SiteMetaSet:         h.cfg.SiteVerificationMeta != "",
		SiteFileName:        h.cfg.SiteVerificationFile,
		MeasurementID:       h.cfg.MeasurementID,
		AdsID:               h.cfg.AdsID,
		AdsPageViewTarget:   h.cfg.AdsPageViewTarget(),
		AdsViewItemTarget:   h.cfg.AdsViewItemTarget(),
		AdsPurchaseTarget:   h.cfg.AdsPurchaseTarget(),
		MerchantTagID:       h.cfg.MerchantTagID,
		BusinessPlaceID:     h.cfg.BusinessPlaceID,
		StoreCode:           h.cfg.StoreCode,
		OAuthEnabled:        h.provider != nil,
		OAuthClientMasked:   maskGoogleClientID(h.oauthClientID),
		OAuthSecretSet:      h.oauthSecretSet,
		AdminEmail:          h.ownerEmail,
		PreviewCallbackURI:  previewGoogleOrigin + previewGoogleCallback,
		GeoLat:              shopGeoLatitude,
		GeoLng:              shopGeoLongitude,
		FullPlusCode:        shopFullPlusCode,
		TotalVariants:       len(products),
		FormToken:           googleAdminFormToken(session),
		Message:             message,
		Invalid:             invalid,
	}
	if h.provider != nil {
		page.ExpectedOrigin = h.provider.origin.String()
		page.ExpectedCallbackURI = h.provider.config.RedirectURL
	} else if h.publicOrigin != "" {
		page.ExpectedOrigin = h.publicOrigin
		page.ExpectedCallbackURI = h.publicOrigin + googleCallback
	}
	ctx := r.Context()
	if shop, err := h.store.Shop(ctx); err == nil {
		page.Shop = shop
	}
	if stock, err := h.store.OnlineStock(ctx); err == nil {
		for _, item := range products {
			kg := max(stock[catalog.StorageKey(item.Key)], 0)
			if kg > 0 {
				page.InStockCount++
			}
			page.Variants = append(page.Variants, googleVariantStatus{
				Name:           item.Name,
				Key:            item.Key,
				ShopifyVariant: item.ShopifyVariant,
				AvailableKg:    kg,
			})
		}
	}
	if stats, logs, err := h.store.GoogleAnalyticsOverview(ctx); err == nil {
		page.GAStats = stats
		for _, entry := range logs {
			status := entry.Status
			if status == "" {
				status = "pending"
			}
			page.PurchaseLogs = append(page.PurchaseLogs, googlePurchaseLogRow{
				OrderID:           entry.OrderID,
				Status:            status,
				PurchaseSentTime:  formatGoogleTimestamp(entry.PurchaseSentAt),
				AdsConversionTime: formatGoogleTimestamp(entry.AdsConversionSentAt),
				CreatedTime:       formatGoogleTimestamp(entry.CreatedAt),
			})
		}
	}
	return page
}

func formatGoogleTimestamp(unixSeconds int64) string {
	if unixSeconds <= 0 {
		return ""
	}
	return adminPaymentTime(unixSeconds)
}

func (h *googleAdminHTTP) renderAdmin(w http.ResponseWriter, r *http.Request, status int, message string, invalid bool) {
	data := h.buildPage(r, message, invalid || status >= 400)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if data.Invalid {
		w.Header().Set("HX-Push-Url", "false")
	}
	w.WriteHeader(status)
	if err := h.views.ExecuteTemplate(w, "google-admin", data); err != nil {
		log.Printf("google admin template: %v", err)
	}
}

func (h *googleAdminHTTP) adminPage(w http.ResponseWriter, r *http.Request) {
	notice := googleAdminNotices[r.URL.Query().Get("notice")]
	h.renderAdmin(w, r, http.StatusOK, notice, false)
}

func (h *googleAdminHTTP) validateMP(w http.ResponseWriter, r *http.Request) {
	if _, _, ok := currentAccount(h.store, r); !ok {
		http.Error(w, "Sign in to continue.", http.StatusUnauthorized)
		return
	}
	if owner, err := verifiedOwner(h.store, r); err != nil || !owner {
		http.Error(w, "Verified owner access is required.", http.StatusForbidden)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 4096)
	if err := r.ParseForm(); err != nil {
		http.Error(w, "The form is invalid.", http.StatusBadRequest)
		return
	}
	session := readCookieToken(r, sessionCookie)
	if r.Header.Get("Sec-Fetch-Site") == "same-site" ||
		subtle.ConstantTimeCompare([]byte(googleAdminFormToken(session)), []byte(r.PostForm.Get("form_token"))) != 1 {
		http.Error(w, "Reopen Google Products and try again.", http.StatusForbidden)
		return
	}
	if h.analytics == nil || h.analytics.debugEndpoint == "" {
		h.renderAdmin(w, r, http.StatusBadRequest, "Configure NARITA_GA4_API_SECRET and enable NARITA_GOOGLE_EVENTS and NARITA_SEARCH_INDEXING to run Measurement Protocol validation.", true)
		return
	}
	valid, messages, err := h.analytics.validateDebugPayload(r.Context())
	if err != nil {
		h.renderAdmin(w, r, http.StatusBadGateway, "Could not reach Google's /debug/mp/collect endpoint: "+err.Error(), true)
		return
	}
	if !valid {
		detail := "unknown validation error"
		if len(messages) > 0 {
			detail = strings.Join(messages, "; ")
		}
		h.renderAdmin(w, r, http.StatusBadRequest, "GA4 Measurement Protocol debug endpoint reported issues: "+detail, true)
		return
	}
	redirectPage(w, r, googleAdminPath+"?notice=mp-valid")
}
