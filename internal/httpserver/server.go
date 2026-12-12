package httpserver

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"io/fs"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"

	"example.com/go-web-app/internal/buku"
	"example.com/go-web-app/internal/catalog"
	"example.com/go-web-app/internal/sqlite"
	"example.com/go-web-app/web"
)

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
	SignedIn    bool
	Section     string
	AccountHref string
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

func New(store *sqlite.Store) (http.Handler, error) {
	provider, err := configuredGoogle()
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
	return newServer(store, provider, ownerEmail)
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
	sandbox, err := configuredDoku(store)
	if err != nil {
		return nil, err
	}
	return serverWithDoku(store, provider, ownerEmail, sandbox)
}

func serverWithDoku(store *sqlite.Store, provider *googleProvider, ownerEmail string, sandbox *dokuPayments) (http.Handler, error) {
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
	views := template.Must(template.New("").Funcs(template.FuncMap{
		"dokuName": func() string {
			if sandbox != nil && sandbox.client.Production {
				return "DOKU"
			}
			return "DOKU Sandbox"
		},
		"googleEvents":   googleEventsEnabled,
		"rupiah":         rupiah,
		"wibPaymentTime": wibPaymentTime,
		"dokuOutcome":    dokuOutcome,
		"knownRupiah":    knownRupiah,
		"dokuEvidenceForm": func(token, reference string) map[string]string {
			return map[string]string{"Token": token, "Reference": reference}
		},
		"dokuPayoutView": func(token, batch string, payout buku.DokuPayout) any {
			return struct {
				Token  string
				Open   bool
				Payout buku.DokuPayout
			}{token, batch != "", payout}
		},
		"dokuPayoutPost": func(token, reference, kind string) map[string]string {
			return map[string]string{"Token": token, "Reference": reference, "Kind": kind}
		},
		"productName":        productName,
		"deliveryLabel":      deliveryLabel,
		"adminDeliveryLabel": adminDeliveryLabel,
		"adminPaymentTime":   adminPaymentTime,
		"navigation": func(signedIn bool, section string, destinations ...string) navigationView {
			account := "/masuk"
			if len(destinations) != 0 {
				account = destinations[0]
			}
			return navigationView{SignedIn: signedIn, Section: section, AccountHref: account}
		},
	}).ParseFS(web.Files, "templates/*.html"))
	mux := http.NewServeMux()
	searchHeaders, err := registerSearch(mux, sandbox != nil && !sandbox.client.Production)
	if err != nil {
		return nil, err
	}
	if err := registerBlog(mux, store, views); err != nil {
		return nil, err
	}
	registerBon(mux, store, views, sandbox)
	registerBuku(mux, store, views, sandbox != nil)
	registerResolution(mux, store, views, sandbox)
	if sandbox != nil {
		sandbox.register(mux, views)
	}

	includePending := sandbox != nil
	auth := registerAuth(mux, store, views, provider, ownerEmail, includePending)
	registerStock(mux, store, views)
	registerOrderHistory(mux, store, views, sandbox != nil && sandbox.ready)
	registerLoyalty(mux, views)
	// Embedded files have no modification time. Hash each once at startup so
	// net/http can answer conditional requests across restarts and releases.
	tags := make(map[string]string)
	if err := fs.WalkDir(web.Files, "static", func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		data, err := web.Files.ReadFile(path)
		if err == nil {
			tags[path] = fmt.Sprintf(`"%x"`, sha256.Sum256(data))
		}
		return err
	}); err != nil {
		return nil, err
	}
	serveAsset := func(w http.ResponseWriter, r *http.Request, path string) {
		if tag := tags[path]; tag != "" {
			w.Header().Set("ETag", tag)
			w.Header().Set("Cache-Control", "public, no-cache")
		}
		http.ServeFileFS(w, r, web.Files, path)
	}
	mux.Handle("GET /static/", localizeHTTPError(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		serveAsset(w, r, strings.TrimPrefix(r.URL.Path, "/"))
	})))
	// Shared links to these former JPEGs still load the corresponding WebP.
	for _, name := range []string{
		"home-pack-labelled", "pesan-pack", "sample-bulat", "sample-warna-warni-panjang",
	} {
		mux.HandleFunc("GET /static/"+name+".jpg", func(w http.ResponseWriter, r *http.Request) {
			serveAsset(w, r, "static/"+name+".webp")
		})
	}
	for _, prefix := range []string{"sample-", "varian-"} {
		// Preserve shared WebP URLs after correcting the variant's public slug.
		mux.HandleFunc("GET /static/"+prefix+catalog.StorageKey(catalog.WarnaWarniBulat)+".webp", func(w http.ResponseWriter, r *http.Request) {
			serveAsset(w, r, "static/"+prefix+catalog.WarnaWarniBulat+".webp")
		})
	}
	if err := registerStorefront(mux, store, views); err != nil {
		return nil, err
	}
	registerCheckout(mux, store, views, sandbox != nil && sandbox.ready, auth, registerAnalytics(mux))
	registerStaffOrders(mux, store, views, includePending)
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
		// Let ServeMux distinguish missing paths from unsupported methods and set Allow.
		if handler, pattern := mux.Handler(r); pattern == "" {
			localizeHTTPError(handler).ServeHTTP(w, r)
			return
		}
		mux.ServeHTTP(w, r)
	}))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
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
	}), nil
}
