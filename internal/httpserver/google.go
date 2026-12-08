package httpserver

import (
	"context"
	"crypto/subtle"
	"database/sql"
	"errors"
	"log"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"example.com/go-web-app/internal/sqlite"
	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"
)

const googleCallback = "/masuk/google/callback"
const googleFlowCookie = "narita_google_flow"
const googleFlowLifetime = 10 * time.Minute
const checkoutGooglePath = "/masuk/google/checkout"
const checkoutGoogleCookie = "narita_checkout_google_form"
const googleCartCookie = "narita_google_cart"
const googleRegistrationCookie = "narita_google_registration"

type googleProvider struct {
	config   oauth2.Config
	verifier *oidc.IDTokenVerifier
	client   *http.Client
	origin   *url.URL
	issuer   string
}

func configuredGoogle() (*googleProvider, error) {
	switch os.Getenv("NARITA_GOOGLE_LOGIN_ENABLED") {
	case "", "false":
		return nil, nil
	case "true":
	default:
		return nil, errors.New("NARITA_GOOGLE_LOGIN_ENABLED must be true or false")
	}
	id, secret := os.Getenv("NARITA_GOOGLE_CLIENT_ID"), os.Getenv("NARITA_GOOGLE_CLIENT_SECRET")
	if strings.TrimSpace(id) == "" || strings.TrimSpace(secret) == "" {
		log.Print("Google sign-in disabled: web client ID and secret are both required")
		return nil, nil
	}
	origin, err := canonicalGoogleOrigin(os.Getenv("NARITA_PUBLIC_URL"))
	if err != nil {
		return nil, err
	}
	return newGoogleProvider(origin, id, secret, oauth2.Endpoint{AuthURL: "https://accounts.google.com/o/oauth2/v2/auth", TokenURL: "https://oauth2.googleapis.com/token", AuthStyle: oauth2.AuthStyleInParams}, "https://accounts.google.com",
		"https://www.googleapis.com/oauth2/v3/certs"), nil
}

func canonicalGoogleOrigin(raw string) (*url.URL, error) {
	u, err := url.Parse(raw)
	if err == nil && u.Hostname() != "" && u.User == nil && u.Path == "" && !strings.ContainsAny(raw, "?#") {
		host := u.Hostname()
		local := host == "localhost" || host == "127.0.0.1" || host == "::1"
		if (local && u.Scheme == "http") || u.Scheme == "https" {
			return u, nil
		}
	}
	return nil, errors.New("NARITA_PUBLIC_URL must be a canonical HTTPS origin or an approved HTTP localhost origin")
}

func newGoogleProvider(origin *url.URL, id, secret string, endpoint oauth2.Endpoint, issuer, jwks string) *googleProvider {
	client := &http.Client{Timeout: 8 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}}
	ctx := oidc.ClientContext(context.Background(), client)
	keys := oidc.NewRemoteKeySet(ctx, jwks)
	redirect := origin.String() + googleCallback
	if origin.Hostname() == "127.0.0.1" && origin.Scheme == "https" && origin.Port() != "" {
		redirect = previewGoogleOrigin + previewGoogleCallback
	}
	return &googleProvider{
		origin: origin, issuer: issuer, client: client,
		config: oauth2.Config{
			ClientID: id, ClientSecret: secret, Endpoint: endpoint,
			RedirectURL: redirect, Scopes: []string{oidc.ScopeOpenID, "email"},
		},
		verifier: oidc.NewVerifier(issuer, keys, &oidc.Config{ClientID: id}),
	}
}

type googleIdentity struct {
	subject, verifiedEmail, authoritativeEmail string
}

func (p *googleProvider) identity(ctx context.Context, code, verifier, nonce string) (googleIdentity, error) {
	ctx, cancel := context.WithTimeout(oidc.ClientContext(ctx, p.client), 12*time.Second)
	defer cancel()
	grant, err := p.config.Exchange(ctx, code, oauth2.VerifierOption(verifier))
	if err != nil {
		return googleIdentity{}, err
	}
	raw, _ := grant.Extra("id_token").(string)
	id, err := p.verifier.Verify(ctx, raw)
	if err != nil {
		return googleIdentity{}, err
	}
	var claims struct {
		AuthorizedParty string `json:"azp"`
		Email           string `json:"email"`
		EmailVerified   bool   `json:"email_verified"`
		HostedDomain    string `json:"hd"`
	}
	if err = id.Claims(&claims); err != nil {
		return googleIdentity{}, err
	}
	// When present azp identifies the client that received the grant.
	if (len(id.Audience) > 1 || claims.AuthorizedParty != "") && claims.AuthorizedParty != p.config.ClientID {
		return googleIdentity{}, errors.New("unexpected authorized party")
	}
	if id.Subject == "" || len(id.Subject) > 255 || strings.IndexFunc(id.Subject, func(r rune) bool { return r <= ' ' || r >= 127 }) >= 0 ||
		subtle.ConstantTimeCompare([]byte(nonce), []byte(id.Nonce)) != 1 {
		return googleIdentity{}, errors.New("invalid Google subject or nonce")
	}
	identity := googleIdentity{subject: id.Subject}
	email := normalizedEmail(claims.Email)
	_, domain, _ := strings.Cut(email, "@")
	// Google is authoritative for Gmail and for a verified Workspace mailbox
	// at the hosted domain. A verified third-party address alone is insufficient.
	if claims.EmailVerified {
		identity.verifiedEmail = email
		if domain == "gmail.com" || strings.EqualFold(domain, claims.HostedDomain) {
			identity.authoritativeEmail = email
		}
	}
	return identity, nil
}

func (a *authHTTP) startGoogle(w http.ResponseWriter, r *http.Request) {
	checkout := r.URL.Path == checkoutGooglePath
	binding := formCookie
	if checkout {
		binding = checkoutGoogleCookie
	}
	if !readBoundAuthForm(w, r, binding) {
		return
	}
	next := localNext(r.PostForm.Get("next"))
	intent := r.PostForm.Get("intent")
	if checkout {
		intent = "register"
		next = googleCheckoutDestination(next)
		if next == "" {
			loginRedirect(w, r, "/pesan", "unavailable")
			return
		}
	}
	if !a.googleAvailable(r) {
		loginRedirect(w, r, next, "google-unavailable")
		return
	}
	if origin := r.Header.Get("Origin"); origin != "" && origin != a.google.origin.String() {
		http.Error(w, "Permintaan lintas situs ditolak.", http.StatusForbidden)
		return
	}
	switch intent {
	case "signin", "register", "link", "recover":
	default:
		http.Error(w, "Pilihan masuk tidak tersedia.", http.StatusBadRequest)
		return
	}
	_, _, signedIn := currentAccount(a.store, r)
	if (intent == "link") != signedIn {
		loginRedirect(w, r, next, "session")
		return
	}

	state, err := token()
	if err != nil {
		authUnavailable(w)
		return
	}
	if a.google.config.RedirectURL == previewGoogleOrigin+previewGoogleCallback {
		state = previewState(a.google.config.ClientSecret, a.google.origin.Port(), state)
	}
	browser, err := token()
	if err != nil {
		authUnavailable(w)
		return
	}
	nonce, err := token()
	if err != nil {
		authUnavailable(w)
		return
	}
	verifier := oauth2.GenerateVerifier()
	var sessionHash []byte
	if signedIn {
		sessionHash = hash(readCookieToken(r, sessionCookie))
	}
	now := time.Now()
	flow := sqlite.GoogleLoginFlow{
		StateHash: hash(state), BrowserHash: hash(browser), SessionHash: sessionHash,
		Verifier: verifier, Nonce: nonce, Intent: intent, NextURL: next, ExpiresAt: now.Add(googleFlowLifetime).Unix(),
	}
	if err := a.store.ReplaceGoogleLoginFlow(r.Context(), hash(readCookieToken(r, googleFlowCookie)), now.Unix(), flow); err != nil {
		authUnavailable(w)
		return
	}
	writeAuthCookie(w, r, googleFlowCookie, browser, int(googleFlowLifetime.Seconds()))
	writeAuthCookie(w, r, googleRegistrationCookie, "", -1)
	if cart := googleCheckoutDestination(next); cart != "" {
		writeAuthCookie(w, r, googleCartCookie, cart, int(recoveryLifetime.Seconds()))
	} else {
		writeAuthCookie(w, r, googleCartCookie, "", -1)
	}
	http.Redirect(w, r, a.google.config.AuthCodeURL(state, oauth2.S256ChallengeOption(verifier), oidc.Nonce(nonce),
		oauth2.SetAuthURLParam("prompt", "select_account")), http.StatusSeeOther)
}

func (a *authHTTP) callbackGoogle(w http.ResponseWriter, r *http.Request) {
	if !a.googleAvailable(r) {
		loginRedirect(w, r, a.googleResumeNext(r), "google-unavailable")
		return
	}
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", "GET")
		http.Error(w, "Metode permintaan tidak diizinkan.", http.StatusMethodNotAllowed)
		return
	}
	query, err := url.ParseQuery(r.URL.RawQuery)
	browser := readCookieToken(r, googleFlowCookie)
	state := query.Get("state")
	validState := len(state) == 64
	if a.google.config.RedirectURL == previewGoogleOrigin+previewGoogleCallback {
		validState = (validState && a.google.origin.String() == previewGoogleOrigin) || previewReturn(a.google.config.ClientSecret, state) == a.google.origin.String()+googleCallback
	}
	if err != nil || len(query["state"]) != 1 || !validState || browser == "" {
		loginRedirect(w, r, a.googleResumeNext(r), "expired")
		return
	}
	ctx := r.Context()
	now := time.Now()
	var verifier, nonce, intent, next string
	var linkedSession []byte
	err = a.store.QueryRowContext(ctx, `DELETE FROM google_login_flows
		WHERE state_hash=? AND browser_hash=? AND expires_at>?
		RETURNING verifier,nonce,intent,next_url,session_hash`, hash(query.Get("state")), hash(browser), now.Unix()).
		Scan(&verifier, &nonce, &intent, &next, &linkedSession)
	if errors.Is(err, sql.ErrNoRows) {
		loginRedirect(w, r, a.googleResumeNext(r), "expired")
		return
	}
	if err != nil {
		loginRedirect(w, r, "/", "unavailable")
		return
	}
	next = localNext(next)
	writeAuthCookie(w, r, googleFlowCookie, "", -1)
	if query.Get("error") == "access_denied" {
		loginRedirect(w, r, next, "canceled")
		return
	}
	code := query.Get("code")
	issuer := query["iss"]
	if len(query["error"]) != 0 || len(query["code"]) != 1 || code == "" || len(code) > 4096 ||
		(len(issuer) != 0 && (len(issuer) != 1 || issuer[0] != a.google.issuer)) {
		loginRedirect(w, r, next, "unavailable")
		return
	}
	_, _, signedIn := currentAccount(a.store, r)
	if (intent == "link") != signedIn || (signedIn && subtle.ConstantTimeCompare(linkedSession, hash(readCookieToken(r, sessionCookie))) != 1) {
		loginRedirect(w, r, next, "session")
		return
	}

	identity, err := a.google.identity(ctx, code, verifier, nonce)
	if err != nil {
		loginRedirect(w, r, next, "unavailable")
		return
	}
	now = time.Now()
	switch intent {
	case "link":
		err = a.store.LinkGoogleAccount(ctx, identity.subject, linkedSession, now.Unix())
	case "recover":
		err = a.requestRecovery(w, r, "google", identity.subject, nil, now)
	default:
		var session string
		session, err = token()
		if err == nil {
			err = a.store.FinishGoogleLogin(ctx, identity.subject, identity.verifiedEmail, identity.authoritativeEmail, a.ownerEmail,
				intent == "signin", hash(session), now.Unix(), now.Add(sessionLifetime).Unix())
		}
		if err == nil {
			writeCookie(w, r, sessionCookie, session, int(sessionLifetime.Seconds()))
			writeAuthCookie(w, r, googleCartCookie, "", -1)
			http.Redirect(w, r, next, http.StatusSeeOther)
			return
		}
		if errors.Is(err, sqlite.ErrCustomerNameRequired) {
			if err = a.store.StartGoogleRegistration(ctx, hash(session), identity.subject, identity.verifiedEmail, next,
				now.Unix(), now.Add(googleFlowLifetime).Unix()); err == nil {
				writeAuthCookie(w, r, googleRegistrationCookie, session, int(googleFlowLifetime.Seconds()))
				http.Redirect(w, r, "/masuk/google/nama", http.StatusSeeOther)
				return
			}
		}
	}
	switch {
	case errors.Is(err, sqlite.ErrEmailInUse):
		loginRedirect(w, r, next, "email-linked")
	case errors.Is(err, sqlite.ErrGoogleAccountLinked):
		loginRedirect(w, r, next, "conflict")
	case errors.Is(err, sqlite.ErrAccessConflict):
		loginRedirect(w, r, next, "access-conflict")
	case errors.Is(err, sqlite.ErrAccountRecoveryDenied):
		loginRedirect(w, r, next, "recovery-conflict")
	case errors.Is(err, sqlite.ErrLinkSession):
		loginRedirect(w, r, next, "session")
	case err != nil:
		loginRedirect(w, r, next, "unavailable")
	case intent == "link":
		loginRedirect(w, r, next, "linked")
	default:
		loginRedirect(w, r, next, "")
	}
}

func (a *authHTTP) googleAvailable(r *http.Request) bool {
	return a.google != nil && r.Host == a.google.origin.Host
}

// A bad state can recover the browser's local destination without consuming the
// flow, exchanging a code, or considering an untrusted callback query's next.
func (a *authHTTP) googleResumeNext(r *http.Request) string {
	var next string
	if browser := readCookieToken(r, googleFlowCookie); browser != "" {
		_ = a.store.QueryRowContext(r.Context(), `SELECT next_url FROM google_login_flows WHERE browser_hash=?`, hash(browser)).Scan(&next)
	}
	if next == "" {
		// The cart carries quantities only. It cannot authorize a callback or
		// select any destination other than the local checkout.
		if saved, err := r.Cookie(cookieName(r, googleCartCookie)); err == nil {
			next = googleCheckoutDestination(saved.Value)
		}
	}
	return localNext(next)
}

func googleCheckoutDestination(next string) string {
	u, err := url.Parse(localNext(next))
	if err != nil || u.Path != "/pesan/checkout" || u.Fragment != "" {
		return ""
	}
	values, err := url.ParseQuery(u.RawQuery)
	basket := readCart(values)
	if err != nil || basket.Error != "" || basket.Weight == 0 {
		return ""
	}
	return basket.link("/pesan/checkout")
}
