package main

import (
	"crypto/tls"
	"errors"
	"net"
	"net/http"
	"os"
	"slices"
	"strings"
	"time"

	"golang.org/x/crypto/acme/autocert"
)

type publicTLSConfig struct {
	HTTPSAddr string
	HTTPAddr  string
	Hosts     []string
	CacheDir  string
	Email     string
}

func parsePublicTLS(httpsAddr, httpAddr, rawHosts, cacheDir, email, tlsCert, tlsKey string) (*publicTLSConfig, error) {
	httpsAddr = strings.TrimSpace(httpsAddr)
	httpAddr = strings.TrimSpace(httpAddr)
	rawHosts = strings.TrimSpace(rawHosts)
	cacheDir = strings.TrimSpace(cacheDir)
	email = strings.TrimSpace(email)

	if httpsAddr == "" && httpAddr == "" && rawHosts == "" && cacheDir == "" && email == "" {
		return nil, nil
	}
	if tlsCert != "" || tlsKey != "" {
		return nil, errors.New("manual TLS flags (-tls-cert/-tls-key) cannot be combined with automatic ACME HTTPS flags")
	}
	if httpsAddr == "" || httpAddr == "" || rawHosts == "" || cacheDir == "" {
		return nil, errors.New("automatic ACME HTTPS requires -https-addr, -http-addr, -acme-hosts, and -acme-cache")
	}
	if _, _, err := net.SplitHostPort(httpsAddr); err != nil {
		return nil, errors.New("invalid -https-addr: " + err.Error())
	}
	if _, _, err := net.SplitHostPort(httpAddr); err != nil {
		return nil, errors.New("invalid -http-addr: " + err.Error())
	}

	var hosts []string
	for _, raw := range strings.Split(rawHosts, ",") {
		host := strings.ToLower(strings.TrimSpace(raw))
		if host == "" {
			continue
		}
		if !validACMEHost(host) {
			return nil, errors.New("invalid -acme-hosts entry: " + host)
		}
		if !slices.Contains(hosts, host) {
			hosts = append(hosts, host)
		}
	}
	if len(hosts) == 0 {
		return nil, errors.New("-acme-hosts must include at least one public domain")
	}

	return &publicTLSConfig{
		HTTPSAddr: httpsAddr,
		HTTPAddr:  httpAddr,
		Hosts:     hosts,
		CacheDir:  cacheDir,
		Email:     email,
	}, nil
}

func validACMEHost(host string) bool {
	if host == "" || strings.ContainsAny(host, ":/\\?#@ \t\r\n") {
		return false
	}
	if strings.HasPrefix(host, ".") || strings.HasSuffix(host, ".") || !strings.Contains(host, ".") {
		return false
	}
	if net.ParseIP(host) != nil || strings.HasSuffix(host, ".localhost") {
		return false
	}
	return true
}

func httpsRedirectHandler(hosts []string) http.Handler {
	allowed := make(map[string]struct{}, len(hosts))
	for _, host := range hosts {
		allowed[host] = struct{}{}
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host := strings.ToLower(strings.TrimSpace(r.Host))
		if splitHost, _, err := net.SplitHostPort(host); err == nil {
			host = splitHost
		}
		if _, ok := allowed[host]; !ok {
			http.NotFound(w, r)
			return
		}
		http.Redirect(w, r, "https://"+host+r.URL.RequestURI(), http.StatusPermanentRedirect)
	})
}

func newPublicTLSServers(cfg *publicTLSConfig, handler http.Handler) (httpsServer, httpServer *http.Server, err error) {
	if err := os.MkdirAll(cfg.CacheDir, 0o700); err != nil {
		return nil, nil, err
	}
	if err := os.Chmod(cfg.CacheDir, 0o700); err != nil {
		return nil, nil, err
	}
	manager := &autocert.Manager{
		Prompt:     autocert.AcceptTOS,
		HostPolicy: autocert.HostWhitelist(cfg.Hosts...),
		Cache:      autocert.DirCache(cfg.CacheDir),
		Email:      cfg.Email,
	}
	acmeHTTP := manager.HTTPHandler(httpsRedirectHandler(cfg.Hosts))
	tlsCfg := manager.TLSConfig()
	tlsCfg.MinVersion = tls.VersionTLS12

	httpsServer = &http.Server{
		Addr:              cfg.HTTPSAddr,
		Handler:           handler,
		TLSConfig:         tlsCfg,
		ReadHeaderTimeout: 5 * time.Second,
		IdleTimeout:       120 * time.Second,
	}
	httpServer = &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           acmeHTTP,
		ReadHeaderTimeout: 5 * time.Second,
		IdleTimeout:       30 * time.Second,
	}
	return httpsServer, httpServer, nil
}
