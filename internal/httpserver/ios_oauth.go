package httpserver

import (
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"errors"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"time"

	"example.com/go-web-app/internal/sqlite"
	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"
)

const iosOAuthPath = "/api/v1/auth/oauth/"
const iosOAuthLifetime = 10 * time.Minute
const iosOAuthExchangeLifetime = time.Minute

var iosOAuthVerifier = regexp.MustCompile(`^[a-zA-Z0-9._~-]{43,128}$`)

func (a *iosAccountsHTTP) iosOAuthEnabled() bool {
	return a.apple != nil && a.apple.signIn && os.Getenv("NARITA_IOS_OAUTH_ENABLED") == "true"
}

func (a *iosAccountsHTTP) oauthConfig(r *http.Request, provider string) (config oauth2.Config, enabled bool) {
	if !a.iosOAuthEnabled() && os.Getenv("NARITA_ANDROID_OAUTH_ENABLED") != "true" {
		return config, false
	}
	var origin *url.URL
	switch provider {
	case "google":
		if !a.googleAvailable(r) {
			return config, false
		}
		config, origin = a.google.config, a.google.origin
	case "facebook":
		if !a.facebookAvailable(r) {
			return config, false
		}
		config, origin = a.facebook.config, a.facebook.origin
	default:
		return config, false
	}
	if origin.Scheme != "https" {
		return config, false
	}
	config.RedirectURL = origin.String() + iosOAuthPath + provider + "/callback"
	return config, true
}

func (a *iosAccountsHTTP) oauthStart(w http.ResponseWriter, r *http.Request) {
	provider := r.PathValue("provider")
	config, enabled := a.oauthConfig(r, provider)
	if !enabled {
		iosAuthUnavailable(w)
		return
	}
	appState, challenge := r.URL.Query().Get("state"), r.URL.Query().Get("code_challenge")
	decodedChallenge, err := base64.RawURLEncoding.Strict().DecodeString(challenge)
	if !validIOSHex(appState) || err != nil || len(decodedChallenge) != sha256.Size {
		iosAccountError(w, http.StatusBadRequest, "invalid_oauth", "Permintaan masuk tidak valid.")
		return
	}
	state, err := token()
	if err != nil {
		iosAuthUnavailable(w)
		return
	}
	browser, err := token()
	if err != nil {
		iosAuthUnavailable(w)
		return
	}
	nonce, err := token()
	if err != nil {
		iosAuthUnavailable(w)
		return
	}
	verifier := oauth2.GenerateVerifier()
	now := time.Now()
	if _, err = a.store.ExecContext(r.Context(), "DELETE FROM ios_oauth_flows WHERE expires_at<=?", now.Unix()); err != nil {
		iosAuthUnavailable(w)
		return
	}
	_, err = a.store.ExecContext(r.Context(), `INSERT INTO ios_oauth_flows
		(state_hash,app_state,challenge,browser_hash,provider,nonce,verifier,expires_at)
		VALUES(?,?,?,?,?,?,?,?)`, hash(state), appState, challenge, hash(browser), provider, nonce, verifier,
		now.Add(iosOAuthLifetime).Unix())
	if err != nil {
		iosAuthUnavailable(w)
		return
	}
	var options []oauth2.AuthCodeOption
	if provider == "google" {
		options = append(options, oauth2.S256ChallengeOption(verifier), oidc.Nonce(nonce),
			oauth2.SetAuthURLParam("prompt", "select_account"))
	}
	writeCookieAt(w, r, "narita_ios_oauth_"+provider, browser, iosOAuthPath, int(iosOAuthLifetime.Seconds()))
	w.Header().Set("Cache-Control", "no-store")
	http.Redirect(w, r, config.AuthCodeURL(state, options...), http.StatusSeeOther)
}

func (a *iosAccountsHTTP) oauthCallback(w http.ResponseWriter, r *http.Request) {
	provider := r.PathValue("provider")
	config, enabled := a.oauthConfig(r, provider)
	if !enabled {
		iosAuthUnavailable(w)
		return
	}
	query, err := url.ParseQuery(r.URL.RawQuery)
	cookie := "narita_ios_oauth_" + provider
	browser := readCookieToken(r, cookie)
	if err != nil || len(query["state"]) != 1 || !validIOSHex(query.Get("state")) || !validIOSHex(browser) {
		iosAuthRequired(w)
		return
	}
	ctx := r.Context()
	now := time.Now()
	var appState, challenge, nonce, verifier string
	err = a.store.QueryRowContext(ctx, `DELETE FROM ios_oauth_flows
		WHERE state_hash=? AND browser_hash=? AND provider=? AND expires_at>?
		RETURNING app_state,challenge,nonce,verifier`, hash(query.Get("state")), hash(browser), provider, now.Unix()).
		Scan(&appState, &challenge, &nonce, &verifier)
	if err != nil {
		iosAccountStoreError(w, err)
		return
	}
	writeCookieAt(w, r, cookie, "", iosOAuthPath, -1)
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	redirect := func(key, value string) {
		target := url.URL{Scheme: "narita", Host: "auth", Path: "/callback", RawQuery: url.Values{"state": {appState}, key: {value}}.Encode()}
		http.Redirect(w, r, target.String(), http.StatusSeeOther)
	}
	code := query.Get("code")
	if query.Get("error") == "access_denied" {
		redirect("error", "canceled")
		return
	}
	if len(query["error"]) != 0 || len(query["code"]) != 1 || code == "" || len(code) > 4096 ||
		(provider == "google" && len(query["iss"]) != 0 && (len(query["iss"]) != 1 || query.Get("iss") != a.google.issuer)) {
		redirect("error", "unavailable")
		return
	}

	var subject, email, name string
	switch provider {
	case "google":
		google := *a.google
		google.config = config
		var identity googleIdentity
		identity, err = google.identity(ctx, code, verifier, nonce)
		subject, email = identity.subject, identity.verifiedEmail
	case "facebook":
		facebook := *a.facebook
		facebook.config = config
		var identity facebookIdentity
		identity, err = facebook.identity(ctx, code)
		subject, email, name = identity.subject, identity.email, identity.name
	}
	if err != nil {
		redirect("error", "unavailable")
		return
	}
	exchange, err := token()
	if err != nil {
		redirect("error", "unavailable")
		return
	}
	now = time.Now()
	if _, err = a.store.ExecContext(ctx, "DELETE FROM ios_oauth_exchanges WHERE expires_at<=?", now.Unix()); err != nil {
		redirect("error", "unavailable")
		return
	}
	if _, err = a.store.ExecContext(ctx, `INSERT INTO ios_oauth_exchanges
		(code_hash,challenge,provider,subject,email,suggested_name,expires_at) VALUES(?,?,?,?,?,?,?)`,
		hash(exchange), challenge, provider, subject, email, name, now.Add(iosOAuthExchangeLifetime).Unix()); err != nil {
		redirect("error", "unavailable")
		return
	}
	redirect("code", exchange)
}

func (a *iosAccountsHTTP) oauthExchange(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Code     string `json:"code"`
		Verifier string `json:"code_verifier"`
	}
	if !decodeIOSAccount(w, r, &in) {
		return
	}
	if !validIOSHex(in.Code) || !iosOAuthVerifier.MatchString(in.Verifier) {
		iosAuthRequired(w)
		return
	}
	now := time.Now()
	ctx := r.Context()
	challenge := base64.RawURLEncoding.EncodeToString(hash(in.Verifier))
	var provider, subject, email, name string
	err := a.store.QueryRowContext(ctx, `DELETE FROM ios_oauth_exchanges
		WHERE code_hash=? AND challenge=? AND expires_at>?
		RETURNING provider,subject,email,suggested_name`, hash(in.Code), challenge, now.Unix()).
		Scan(&provider, &subject, &email, &name)
	if err != nil {
		iosAccountStoreError(w, err)
		return
	}
	if _, enabled := a.oauthConfig(r, provider); !enabled {
		iosAuthUnavailable(w)
		return
	}
	session, err := token()
	if err != nil {
		iosAuthUnavailable(w)
		return
	}
	digest, expires := hash(session), now.Add(sessionLifetime).Unix()
	// Mobile social sign-in never enrolls or elevates managed access.
	switch provider {
	case "google":
		err = a.store.FinishGoogleLogin(ctx, subject, email, "", a.ownerEmail, false, digest, now.Unix(), expires)
	case "facebook":
		err = a.store.FinishFacebookLogin(ctx, subject, email, digest, now.Unix(), expires)
	}
	if errors.Is(err, sqlite.ErrCustomerNameRequired) {
		if email != "" && email == a.ownerEmail {
			iosAccountStoreError(w, sqlite.ErrEmailInUse)
			return
		}
		expires = now.Add(iosOAuthLifetime).Unix()
		switch provider {
		case "google":
			err = a.store.StartGoogleRegistration(ctx, digest, subject, email, "/", now.Unix(), expires)
		case "facebook":
			err = a.store.StartFacebookRegistration(ctx, digest, subject, email, name, "/", now.Unix(), expires)
		}
		if err == nil {
			writeIOSAccountJSON(w, http.StatusAccepted, iosRegistrationResponse{true, session, name, provider})
			return
		}
	}
	if err != nil {
		iosAccountStoreError(w, err)
		return
	}
	a.sessionResponse(w, r, session)
}

func (a *iosAccountsHTTP) completeRegistration(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Provider string `json:"provider"`
		Ticket   string `json:"registration_ticket"`
		Name     string `json:"customer_name"`
		Phone    string `json:"whatsapp"`
	}
	if !decodeIOSAccount(w, r, &in) {
		return
	}
	name, phone := sqlite.CustomerName(in.Name), normalizedRegistrationPhone(in.Phone)
	if !validIOSHex(in.Ticket) {
		iosAuthRequired(w)
		return
	}
	if name == "" || phone == "" {
		iosAccountError(w, http.StatusBadRequest, "invalid_profile", "Masukkan nama dan nomor WhatsApp Indonesia yang valid.")
		return
	}
	provider := in.Provider
	if r.URL.Path == "/api/v1/auth/apple/complete" {
		provider = "apple"
		if a.apple == nil || !a.apple.signIn {
			iosAuthUnavailable(w)
			return
		}
	} else if _, enabled := a.oauthConfig(r, provider); !enabled {
		iosAuthUnavailable(w)
		return
	}
	now := time.Now()
	session, err := token()
	if err != nil {
		iosAuthUnavailable(w)
		return
	}
	ctx := r.Context()
	ticket, digest, expires := hash(in.Ticket), hash(session), now.Add(sessionLifetime).Unix()
	switch provider {
	case "apple":
		err = a.store.CompleteIOSAppleRegistration(ctx, ticket, digest, name, phone, now.Unix(), expires)
	case "google":
		_, err = a.store.CompleteGoogleRegistration(ctx, ticket, digest, name, phone, now.Unix(), expires)
	case "facebook":
		_, err = a.store.CompleteFacebookRegistration(ctx, ticket, digest, name, phone, now.Unix(), expires)
	default:
		err = sql.ErrNoRows
	}
	if err != nil {
		iosAccountStoreError(w, err)
		return
	}
	a.sessionResponse(w, r, session)
}
