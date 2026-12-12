package main

import (
	"crypto/tls"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestParsePublicTLS(t *testing.T) {
	cfg, err := parsePublicTLS("", "", "", "", "", "", "")
	if err != nil || cfg != nil {
		t.Fatalf("empty flags returned cfg=%v err=%v", cfg, err)
	}

	validCases := []struct {
		name      string
		rawHosts  string
		wantHosts []string
	}{
		{"single", "kerupukatomnarita.com", []string{"kerupukatomnarita.com"}},
		{"normalized-multi", " KerupukAtomNarita.com , www.kerupukatomnarita.com, kerupukatomnarita.com ", []string{"kerupukatomnarita.com", "www.kerupukatomnarita.com"}},
	}
	for _, tc := range validCases {
		t.Run(tc.name, func(t *testing.T) {
			cfg, err := parsePublicTLS("10.3.4.46:443", "10.3.4.46:80", tc.rawHosts, "/var/lib/narita/autocert", "ops@example.com", "", "")
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if !slices.Equal(cfg.Hosts, tc.wantHosts) {
				t.Fatalf("got hosts %v, want %v", cfg.Hosts, tc.wantHosts)
			}
		})
	}

	invalidCases := []struct {
		name      string
		httpsAddr string
		httpAddr  string
		hosts     string
		cache     string
		email     string
		cert, key string
	}{
		{"missing-http-addr", "10.3.4.46:443", "", "kerupukatomnarita.com", "/tmp/cache", "", "", ""},
		{"missing-cache", "10.3.4.46:443", "10.3.4.46:80", "kerupukatomnarita.com", "", "", "", ""},
		{"email-only", "", "", "", "", "ops@example.com", "", ""},
		{"conflict-manual-tls", "10.3.4.46:443", "10.3.4.46:80", "kerupukatomnarita.com", "/tmp/cache", "", "cert.pem", "key.pem"},
		{"bad-https-addr", "443", "10.3.4.46:80", "kerupukatomnarita.com", "/tmp/cache", "", "", ""},
		{"bad-http-addr", "10.3.4.46:443", "80", "kerupukatomnarita.com", "/tmp/cache", "", "", ""},
		{"ip-host", "10.3.4.46:443", "10.3.4.46:80", "43.160.230.245", "/tmp/cache", "", "", ""},
		{"localhost-tld", "10.3.4.46:443", "10.3.4.46:80", "app.localhost", "/tmp/cache", "", "", ""},
		{"single-label", "10.3.4.46:443", "10.3.4.46:80", "localhost", "/tmp/cache", "", "", ""},
		{"url-scheme", "10.3.4.46:443", "10.3.4.46:80", "https://kerupukatomnarita.com", "/tmp/cache", "", "", ""},
		{"empty-list", "10.3.4.46:443", "10.3.4.46:80", " , ", "/tmp/cache", "", "", ""},
	}
	for _, tc := range invalidCases {
		t.Run(tc.name, func(t *testing.T) {
			if cfg, err := parsePublicTLS(tc.httpsAddr, tc.httpAddr, tc.hosts, tc.cache, tc.email, tc.cert, tc.key); err == nil {
				t.Fatalf("expected error, got cfg=%+v", cfg)
			}
		})
	}
}

func TestHTTPSRedirectHandler(t *testing.T) {
	handler := httpsRedirectHandler([]string{"kerupukatomnarita.com", "www.kerupukatomnarita.com"})

	for _, tc := range []struct {
		host   string
		target string
		want   string
	}{
		{"kerupukatomnarita.com", "/produk/bulat?utm_source=meta", "https://kerupukatomnarita.com/produk/bulat?utm_source=meta"},
		{"KERUPUKATOMNARITA.COM:80", "/", "https://kerupukatomnarita.com/"},
		{"www.kerupukatomnarita.com", "/sitemap.xml", "https://www.kerupukatomnarita.com/sitemap.xml"},
	} {
		req := httptest.NewRequest(http.MethodGet, "http://"+tc.host+tc.target, nil)
		req.Host = tc.host
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)
		if w.Code != http.StatusPermanentRedirect || w.Header().Get("Location") != tc.want {
			t.Fatalf("host=%q target=%q -> code=%d loc=%q, want 308 %q", tc.host, tc.target, w.Code, w.Header().Get("Location"), tc.want)
		}
	}

	for _, badHost := range []string{"43.160.230.245", "evil.example", ""} {
		req := httptest.NewRequest(http.MethodGet, "http://placeholder/", nil)
		req.Host = badHost
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)
		if w.Code != http.StatusNotFound || w.Header().Get("Location") != "" {
			t.Fatalf("unexpected redirect for host=%q: code=%d loc=%q", badHost, w.Code, w.Header().Get("Location"))
		}
	}
}

func TestNewPublicTLSServers(t *testing.T) {
	cacheDir := filepath.Join(t.TempDir(), "autocert")
	cfg := &publicTLSConfig{
		HTTPSAddr: "127.0.0.1:0",
		HTTPAddr:  "127.0.0.1:0",
		Hosts:     []string{"kerupukatomnarita.com"},
		CacheDir:  cacheDir,
		Email:     "kerupukatomnarita@gmail.com",
	}
	httpsSrv, httpSrv, err := newPublicTLSServers(cfg, http.NewServeMux())
	if err != nil {
		t.Fatalf("newPublicTLSServers: %v", err)
	}
	info, err := os.Stat(cacheDir)
	if err != nil || info.Mode().Perm() != 0o700 {
		t.Fatalf("cacheDir mode=%v err=%v, want 0700", info.Mode().Perm(), err)
	}
	if httpsSrv.TLSConfig == nil || httpsSrv.TLSConfig.MinVersion != tls.VersionTLS12 {
		t.Fatalf("unexpected TLSConfig: %+v", httpsSrv.TLSConfig)
	}

	// Non-ACME request on HTTP server redirects 308.
	req := httptest.NewRequest(http.MethodGet, "http://kerupukatomnarita.com/produk/bulat", nil)
	req.Host = "kerupukatomnarita.com"
	w := httptest.NewRecorder()
	httpSrv.Handler.ServeHTTP(w, req)
	if w.Code != http.StatusPermanentRedirect || w.Header().Get("Location") != "https://kerupukatomnarita.com/produk/bulat" {
		t.Fatalf("HTTP server redirect code=%d loc=%q", w.Code, w.Header().Get("Location"))
	}

	// ACME challenge path is handled by autocert (404 when no pending token) instead of redirecting.
	acmeReq := httptest.NewRequest(http.MethodGet, "http://kerupukatomnarita.com/.well-known/acme-challenge/missing-token", nil)
	acmeReq.Host = "kerupukatomnarita.com"
	acmeW := httptest.NewRecorder()
	httpSrv.Handler.ServeHTTP(acmeW, acmeReq)
	if acmeW.Code != http.StatusNotFound || acmeW.Header().Get("Location") != "" {
		t.Fatalf("ACME challenge path returned code=%d loc=%q", acmeW.Code, acmeW.Header().Get("Location"))
	}
}
