package httpserver

import (
	"context"
	"encoding/json"
	"errors"
	"html/template"
	"net"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"example.com/go-web-app/internal/catalog"
	"example.com/go-web-app/internal/sqlite"
	"example.com/go-web-app/web"
)

type templateLayoutStyle struct {
	Path, Layouts string
	Active        bool
}

func rupiah(amount int64) string {
	digits := strconv.FormatInt(amount, 10)
	sign := ""
	if strings.HasPrefix(digits, "-") {
		sign, digits = "-", digits[1:]
	}
	for i := len(digits) - 3; i > 0; i -= 3 {
		digits = digits[:i] + "." + digits[i:]
	}
	return "Rp " + sign + digits
}

type navigationView struct {
	SignedIn      bool
	Section       string
	ActiveAdmin   string
	AccountHref   string
	ShopHref      string
	WholesaleForm string
	WholesaleHref string
}

func (n navigationView) WithWholesaleBasket(form, query string) navigationView {
	n.WholesaleForm = form
	n.WholesaleHref = wholesaleBasketPath(query)
	return n
}

func redirectPage(w http.ResponseWriter, r *http.Request, destination string) {
	if strings.Contains(destination, "#") {
		w.Header().Add("Vary", "HX-Request")
		if r.Header.Get("HX-Request") == "true" {
			// Fetch omits fragments from the final response URL. Keep the
			// fragment in the history entry so navigation can focus it.
			location, _ := json.Marshal(map[string]string{
				"path": destination, "push": destination,
				"target": "#narita-navigation", "select": "#narita-page",
				"swap": "innerHTML settle:0",
			})
			w.Header().Set("HX-Location", string(location))
			w.WriteHeader(http.StatusNoContent)
			return
		}
	}
	http.Redirect(w, r, destination, http.StatusSeeOther)
}

type Storefront struct {
	http.Handler
	analytics *storeAnalytics
}

func (s *Storefront) RunGooglePurchaseDelivery(ctx context.Context) {
	a := s.analytics
	if a == nil || a.endpoint == "" {
		return
	}
	a.sweepPurchases(ctx)
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			a.sweepPurchases(ctx)
		}
	}
}

func New(store *sqlite.Store) (*Storefront, error) {
	provider, err := configuredGoogle()
	if err != nil {
		return nil, err
	}
	facebook, err := configuredFacebook()
	if err != nil {
		return nil, err
	}
	ownerEmail := store.AdminEmail()
	if ownerEmail == "" {
		ownerEmail, err = configuredMailbox("NARITA_OWNER_EMAIL")
		if err != nil {
			return nil, err
		}
	}
	return newServerWithAuth(store, provider, facebook, ownerEmail)
}

func ConfiguredAdminEmail() (string, error) {
	return configuredMailbox("NARITA_ADMIN_EMAIL")
}

func configuredMailbox(key string) (string, error) {
	raw := os.Getenv(key)
	email := normalizedEmail(raw)
	if raw != "" && email == "" {
		return "", errors.New(key + " is invalid")
	}
	return email, nil
}

func newServer(store *sqlite.Store, provider *googleProvider, ownerEmail string) (http.Handler, error) {
	return newServerWithAuth(store, provider, nil, ownerEmail)
}

func newServerWithAuth(store *sqlite.Store, provider *googleProvider, facebook *facebookProvider, ownerEmail string) (*Storefront, error) {
	sandbox, err := configuredDoku(store)
	if err != nil {
		return nil, err
	}
	return serverWithAuthAndDoku(store, provider, facebook, ownerEmail, sandbox)
}

func serverWithDoku(store *sqlite.Store, provider *googleProvider, ownerEmail string, sandbox *dokuPayments) (http.Handler, error) {
	return serverWithAuthAndDoku(store, provider, nil, ownerEmail, sandbox)
}

func loadServerViews(assets staticAssets, sandbox *dokuPayments, meta *metaEvents, googleCfg googleConfig) *template.Template {
	return template.Must(template.New("").Funcs(template.FuncMap{
		"layoutStyle": func(filename, layouts, activeLayout string) templateLayoutStyle {
			return templateLayoutStyle{
				Path:    "static/" + filename,
				Layouts: layouts,
				Active:  slices.Contains(strings.Fields(layouts), activeLayout),
			}
		},
		"staticAsset":      assets.url,
		"storeNumberField": storeNumberField,
		"dokuName": func() string {
			if sandbox != nil && sandbox.client.Production {
				return "DOKU"
			}
			return "DOKU Sandbox"
		},
		"metaEvents":             func() bool { return meta != nil },
		"googleEvents":           googleEventsEnabled,
		"googleSiteVerification": func() string { return googleCfg.SiteVerificationMeta },
		"rupiah":                 rupiah,
		"wibPaymentTime":         wibPaymentTime,
		"productName":            productName,
		"productSlug":            catalog.Slug,
		"formatGramsID":          catalog.FormatGramsID,
		"formatGramsEN":          catalog.FormatGramsEN,
		"formatLineQty":          catalog.FormatLineQty,
		"billableKg":             catalog.BillableKg,
		"cartLineFor":            func(c cart, varietyKey string, packGrams int64) cartLine { return c.LineFor(varietyKey, packGrams) },
		"deliveryLabel":          deliveryLabel,
		"adminDeliveryLabel":     adminDeliveryLabel,
		"kantorPosRegions":       kantorPosRegionGroups,
		"kantorPosProvinceName":  kantorPosProvinceName,
		"kantorPosMinRate":       kantorPosMinRatePerKg,
		"adminPaymentTime":       adminPaymentTime,
		"navigation": func(signedIn bool, section string, destinations ...string) navigationView {
			if section == "console" {
				active := ""
				if len(destinations) != 0 {
					active = destinations[0]
				}
				return navigationView{SignedIn: signedIn, Section: section, ActiveAdmin: active}
			}
			account := "/masuk"
			if len(destinations) != 0 && destinations[0] != "" && destinations[0] != "/" {
				account += "?next=" + url.QueryEscape(localNext(destinations[0]))
			}
			shop := "/pesan"
			if len(destinations) > 1 {
				shop = destinations[1]
			}
			return navigationView{SignedIn: signedIn, Section: section, AccountHref: account, ShopHref: shop}
		},
	}).ParseFS(web.Files, "templates/*.html"))
}

func serverWithAuthAndDoku(store *sqlite.Store, provider *googleProvider, facebook *facebookProvider, ownerEmail string, sandbox *dokuPayments) (*Storefront, error) {
	if sandbox != nil {
		mode := "sandbox"
		if sandbox.client.Production {
			mode = "production"
		}
		var bound string
		err := store.QueryRow(`INSERT INTO doku_environment(id,mode) VALUES(1,?) ON CONFLICT(id) DO UPDATE SET mode=doku_environment.mode RETURNING mode`, mode).Scan(&bound)
		if err != nil {
			return nil, err
		}
		if bound != mode {
			return nil, errors.New("this SQLite database belongs to another DOKU environment")
		}
	}
	googleCfg, err := loadGoogleConfig()
	if err != nil {
		return nil, err
	}
	assets, err := embeddedAssets()
	if err != nil {
		return nil, err
	}
	journal, err := loadJournal()
	if err != nil {
		return nil, err
	}
	meta := configuredMeta(store)
	views := loadServerViews(assets, sandbox, meta, googleCfg)
	mux := http.NewServeMux()
	meta.register(mux, store)
	searchSandbox := sandbox != nil && !sandbox.client.Production
	publicOrigin, err := publicSearchOrigin(searchSandbox)
	if err != nil {
		return nil, err
	}
	searchHeaders, err := registerSearchWithConfig(mux, searchSandbox, googleCfg)
	if err != nil {
		return nil, err
	}
	if shop, err := store.Shop(context.Background()); err != nil {
		return nil, err
	} else {
		registerCatalogFeeds(mux, store, shop, publicOrigin, googleCfg)
	}
	analytics := registerAnalyticsWithConfig(mux, store, googleCfg)
	registerBlog(mux, store, views, journal, publicOrigin)
	registerBon(mux, store, views, sandbox)
	registerResolution(mux, store, views, sandbox, analytics)
	if sandbox != nil {
		sandbox.analytics = analytics
		sandbox.meta = meta
		sandbox.register(mux, views)
	}

	includePending := sandbox != nil
	auth := registerAuth(mux, store, views, provider, facebook, ownerEmail, includePending, meta)
	registerStock(mux, store, views)
	registerWhatsApp(mux, store, views)
	registerMetaAdmin(mux, store, views, meta)
	registerGoogleAdmin(mux, store, views, googleCfg, publicOrigin, provider, os.Getenv("NARITA_GOOGLE_CLIENT_ID"), strings.TrimSpace(os.Getenv("NARITA_GOOGLE_CLIENT_SECRET")) != "", ownerEmail, analytics)
	registerOrderHistory(mux, store, views, sandbox != nil && sandbox.ready, analytics, meta)
	registerLoyalty(mux, views)
	mux.HandleFunc("GET /favicon.ico", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/x-icon")
		assets.serve(w, r, "static/favicon.ico")
	})
	mux.Handle("GET /static/", localizeHTTPError(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assets.serve(w, r, strings.TrimPrefix(r.URL.Path, "/"))
	})))
	// Preserve the shared WebP URL after correcting the variant's public slug.
	mux.HandleFunc("GET /static/varian-"+catalog.StorageKey(catalog.WarnaWarniBulat)+".webp", func(w http.ResponseWriter, r *http.Request) {
		assets.serve(w, r, "static/varian-"+catalog.WarnaWarniBulat+".webp")
	})
	ready := sandbox != nil && sandbox.ready
	if err := registerStorefront(mux, store, views, ready, publicOrigin); err != nil {
		return nil, err
	}
	registerCheckout(mux, store, views, ready, auth, analytics, sandbox, meta, publicOrigin)
	registerStaffOrders(mux, store, views, includePending, analytics, meta)
	registerMobileAPI(mux, store, ready, includePending)
	iosAuth, err := registerIOSAccounts(mux, auth)
	if err != nil {
		return nil, err
	}
	registerIOSCatalog(mux, store, ready, iosAuth.providers)
	registerIOSOrders(mux, store, sandbox, analytics)
	protected := protectBrowserWrites(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := r.URL.Path
		if path == "/staff" || path == "/staf" || strings.HasPrefix(path, "/staff/") || strings.HasPrefix(path, "/staf/") {
			pageNotFound(w)
			return
		}
		if strings.HasPrefix(path, adminPath+"/") {
			w.Header().Set("Cache-Control", "no-store")
			owner, err := verifiedOwner(store, r)
			if err != nil {
				authUnavailable(w)
				return
			}
			if !owner {
				if _, _, signedIn := currentAccount(store, r); signedIn {
					http.Error(w, "Verified owner access is required.", http.StatusForbidden)
				} else if r.Method == http.MethodGet || r.Method == http.MethodHead {
					loginRedirect(w, r, r.URL.RequestURI(), "")
				} else {
					http.Error(w, "Sign in to continue.", http.StatusUnauthorized)
				}
				return
			}
			w.Header().Set("Content-Language", "en")
		}
		if r.URL.Path == previewGoogleCallback && provider != nil && provider.origin.String() == previewGoogleOrigin {
			provider.previewCallback(w, r)
			return
		}
		if r.URL.Path == previewFacebookCallback && facebook != nil && facebook.origin.String() == previewGoogleOrigin && strings.Contains(r.URL.Query().Get("state"), ".") {
			facebook.previewCallback(w, r)
			return
		}
		// Let ServeMux distinguish missing paths from unsupported methods and set Allow.
		if handler, pattern := mux.Handler(r); pattern == "" {
			localizeHTTPError(handler).ServeHTTP(w, r)
			return
		}
		mux.ServeHTTP(w, r)
	}))
	return &Storefront{analytics: analytics, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		searchHeaders(w, r)
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if !strings.HasPrefix(r.URL.Path, "/webhooks/") && !strings.HasPrefix(r.URL.Path, "/static/") {
			ancestors := "'none'"
			if host, _, err := net.SplitHostPort(r.Host); err == nil && host == "127.0.0.1" {
				// The loopback preview toolbar frames the storefront from a different port.
				ancestors = "http://127.0.0.1:*"
				if r.TLS != nil {
					ancestors = "https://127.0.0.1:*"
				}
			}
			w.Header().Set("Content-Language", "id")
			w.Header().Set("Content-Security-Policy", "script-src 'self'; object-src 'none'; base-uri 'none'; frame-ancestors "+ancestors)
			w.Header().Set("Referrer-Policy", "strict-origin")
		}
		protected.ServeHTTP(w, r)
	})}, nil
}
