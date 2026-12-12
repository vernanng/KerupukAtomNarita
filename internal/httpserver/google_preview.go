package httpserver

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"log"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"syscall"
	"time"
)

const previewGoogleOrigin = "https://127.0.0.1:3000"
const previewGoogleCallback = "//masuk/google/callback"
const previewFacebookCallback = "/masuk/facebook/callback"

// Every preview uses the same registered Google redirect. Authenticate the
// originating port before forwarding an authorization code to that listener.
func previewState(secret, port, state string) string {
	payload := port + "." + state
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte("narita-preview-google:" + payload))
	return payload + "." + hex.EncodeToString(mac.Sum(nil))
}

func previewReturn(secret, state string) string {
	parts := strings.Split(state, ".")
	if secret == "" || len(parts) != 3 || len(parts[1]) != 64 {
		return ""
	}
	port, err := strconv.Atoi(parts[0])
	if err != nil || port < 1 || port > 65535 || strconv.Itoa(port) != parts[0] || !hmac.Equal([]byte(state), []byte(previewState(secret, parts[0], parts[1]))) {
		return ""
	}
	return "https://127.0.0.1:" + parts[0] + googleCallback
}

func (p *googleProvider) previewCallback(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	q, err := url.ParseQuery(r.URL.RawQuery)
	to := previewReturn(p.config.ClientSecret, q.Get("state"))
	// Older port-3000 flows carried a plain nonce. Only return those locally.
	if !strings.Contains(q.Get("state"), ".") {
		to = googleCallback
	}
	if err != nil || r.Method != http.MethodGet || r.Host != "127.0.0.1:3000" || len(q["state"]) != 1 || to == "" {
		http.Error(w, "Permintaan masuk tidak valid.", http.StatusBadRequest)
		return
	}
	http.Redirect(w, r, to+"?"+q.Encode(), http.StatusSeeOther)
}

// Secondary previews share Google's fixed callback port. If its current owner
// stops, a remaining preview takes over without moving any storefront database.
func ServePreviewGoogleCallbacks(secret, cert, key string) {
	ServePreviewOAuthCallbacks(secret, "", cert, key)
}

func previewFacebookState(secret, port, state string) string {
	payload := port + "." + state
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte("narita-preview-facebook:" + payload))
	return payload + "." + hex.EncodeToString(mac.Sum(nil))
}

func previewFacebookReturn(secret, state string) string {
	parts := strings.Split(state, ".")
	if secret == "" || len(parts) != 3 || len(parts[1]) != 64 {
		return ""
	}
	port, err := strconv.Atoi(parts[0])
	if err != nil || port < 1 || port > 65535 || port == 3000 || strconv.Itoa(port) != parts[0] || !hmac.Equal([]byte(state), []byte(previewFacebookState(secret, parts[0], parts[1]))) {
		return ""
	}
	return "https://127.0.0.1:" + parts[0] + facebookCallback
}

func (p *facebookProvider) previewCallback(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	q, err := url.ParseQuery(r.URL.RawQuery)
	to := previewFacebookReturn(p.config.ClientSecret, q.Get("state"))
	if err != nil || r.Method != http.MethodGet || r.Host != "127.0.0.1:3000" || len(q["state"]) != 1 || to == "" {
		http.Error(w, "Permintaan masuk tidak valid.", http.StatusBadRequest)
		return
	}
	http.Redirect(w, r, to+"?"+q.Encode(), http.StatusSeeOther)
}

// ServePreviewOAuthCallbacks shares the local port-3000 callback listener across
// Google and Facebook previews on the MacBook.
func ServePreviewOAuthCallbacks(googleSecret, facebookSecret, cert, key string) {
	if googleSecret == "" && facebookSecret == "" {
		return
	}
	g := &googleProvider{}
	g.config.ClientSecret = googleSecret
	f := &facebookProvider{}
	f.config.ClientSecret = facebookSecret
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == previewGoogleCallback && googleSecret != "":
			g.previewCallback(w, r)
		case r.URL.Path == previewFacebookCallback && facebookSecret != "":
			f.previewCallback(w, r)
		default:
			http.NotFound(w, r)
		}
	})
	server := http.Server{Addr: "127.0.0.1:3000", Handler: handler, ReadHeaderTimeout: 5 * time.Second}
	for {
		err := server.ListenAndServeTLS(cert, key)
		if !errors.Is(err, syscall.EADDRINUSE) {
			log.Printf("OAuth preview callback listener: %v", err)
			return
		}
		time.Sleep(time.Second)
	}
}
