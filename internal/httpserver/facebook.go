package httpserver

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"example.com/go-web-app/internal/sqlite"
	"golang.org/x/oauth2"
)

const (
	facebookCallback           = "/masuk/facebook/callback"
	facebookFlowCookie         = "narita_facebook_flow"
	facebookFlowLifetime       = 10 * time.Minute
	facebookCartCookie         = "narita_facebook_cart"
	facebookRegistrationCookie = "narita_facebook_registration"
	facebookGraphVersion       = "v26.0"
)

type facebookProvider struct {
	config    oauth2.Config
	client    *http.Client
	origin    *url.URL
	graphBase string
}

func configuredFacebook() (*facebookProvider, error) {
	switch os.Getenv("NARITA_FACEBOOK_LOGIN_ENABLED") {
	case "", "false":
		return nil, nil
	case "true":
	default:
		return nil, errors.New("NARITA_FACEBOOK_LOGIN_ENABLED must be true or false")
	}
	id, secret := os.Getenv("NARITA_FACEBOOK_APP_ID"), os.Getenv("NARITA_FACEBOOK_APP_SECRET")
	if strings.TrimSpace(id) == "" || strings.TrimSpace(secret) == "" {
		log.Print("Facebook sign-in disabled: app ID and app secret are both required")
		return nil, nil
	}
	origin, err := canonicalGoogleOrigin(os.Getenv("NARITA_PUBLIC_URL"))
	if err != nil {
		return nil, err
	}
	return newFacebookProvider(origin, id, secret, oauth2.Endpoint{
		AuthURL:   "https://www.facebook.com/" + facebookGraphVersion + "/dialog/oauth",
		TokenURL:  "https://graph.facebook.com/" + facebookGraphVersion + "/oauth/access_token",
		AuthStyle: oauth2.AuthStyleInParams,
	}, "https://graph.facebook.com/"+facebookGraphVersion), nil
}

func newFacebookProvider(origin *url.URL, id, secret string, endpoint oauth2.Endpoint, graphBase string) *facebookProvider {
	client := &http.Client{Timeout: 8 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}}
	redirect := origin.String() + facebookCallback
	if origin.Hostname() == "127.0.0.1" && origin.Scheme == "https" && origin.Port() != "" {
		redirect = previewGoogleOrigin + previewFacebookCallback
	}
	return &facebookProvider{
		origin:    origin,
		graphBase: strings.TrimRight(graphBase, "/"),
		client:    client,
		config: oauth2.Config{
			ClientID:     id,
			ClientSecret: secret,
			Endpoint:     endpoint,
			RedirectURL:  redirect,
			Scopes:       []string{"public_profile", "email"},
		},
	}
}

type facebookIdentity struct {
	subject, email, name string
}

func facebookAppSecretProof(accessToken, appSecret string) string {
	mac := hmac.New(sha256.New, []byte(appSecret))
	mac.Write([]byte(accessToken))
	return hex.EncodeToString(mac.Sum(nil))
}

func (p *facebookProvider) identity(ctx context.Context, code string) (facebookIdentity, error) {
	ctx, cancel := context.WithTimeout(context.WithValue(ctx, oauth2.HTTPClient, p.client), 12*time.Second)
	defer cancel()
	grant, err := p.config.Exchange(ctx, code)
	if err != nil || grant.AccessToken == "" {
		if err == nil {
			err = errors.New("missing Facebook access token")
		}
		return facebookIdentity{}, err
	}

	debugURL := p.graphBase + "/debug_token?input_token=" + url.QueryEscape(grant.AccessToken)
	debugReq, err := http.NewRequestWithContext(ctx, http.MethodGet, debugURL, nil)
	if err != nil {
		return facebookIdentity{}, err
	}
	debugReq.Header.Set("Authorization", "Bearer "+p.config.ClientID+"|"+p.config.ClientSecret)
	debugRes, err := p.client.Do(debugReq)
	if err != nil {
		return facebookIdentity{}, err
	}
	defer debugRes.Body.Close()
	if debugRes.StatusCode != http.StatusOK {
		return facebookIdentity{}, errors.New("Facebook token verification failed")
	}
	var debugBody struct {
		Data struct {
			AppID     string `json:"app_id"`
			IsValid   bool   `json:"is_valid"`
			UserID    string `json:"user_id"`
			ExpiresAt int64  `json:"expires_at"`
		} `json:"data"`
	}
	if err := json.NewDecoder(io.LimitReader(debugRes.Body, 65536)).Decode(&debugBody); err != nil {
		return facebookIdentity{}, err
	}
	uid := debugBody.Data.UserID
	if !debugBody.Data.IsValid ||
		subtle.ConstantTimeCompare([]byte(debugBody.Data.AppID), []byte(p.config.ClientID)) != 1 ||
		uid == "" || len(uid) > 255 ||
		strings.IndexFunc(uid, func(r rune) bool { return r <= ' ' || r >= 127 }) >= 0 ||
		(debugBody.Data.ExpiresAt != 0 && debugBody.Data.ExpiresAt <= time.Now().Unix()) {
		return facebookIdentity{}, errors.New("invalid Facebook token metadata")
	}

	proof := facebookAppSecretProof(grant.AccessToken, p.config.ClientSecret)
	meURL := p.graphBase + "/me?fields=id,name,email&appsecret_proof=" + url.QueryEscape(proof)
	meReq, err := http.NewRequestWithContext(ctx, http.MethodGet, meURL, nil)
	if err != nil {
		return facebookIdentity{}, err
	}
	meReq.Header.Set("Authorization", "Bearer "+grant.AccessToken)
	meRes, err := p.client.Do(meReq)
	if err != nil {
		return facebookIdentity{}, err
	}
	defer meRes.Body.Close()
	if meRes.StatusCode != http.StatusOK {
		return facebookIdentity{}, errors.New("Facebook profile request failed")
	}
	var profile struct {
		ID    string `json:"id"`
		Name  string `json:"name"`
		Email string `json:"email"`
	}
	if err := json.NewDecoder(io.LimitReader(meRes.Body, 65536)).Decode(&profile); err != nil {
		return facebookIdentity{}, err
	}
	if profile.ID != uid {
		return facebookIdentity{}, errors.New("Facebook profile subject mismatch")
	}
	return facebookIdentity{
		subject: profile.ID,
		email:   normalizedEmail(profile.Email),
		name:    sqlite.CustomerName(profile.Name),
	}, nil
}

func (a *authHTTP) startFacebook(w http.ResponseWriter, r *http.Request) {
	if !readBoundAuthForm(w, r, formCookie) {
		return
	}
	next := localNext(r.PostForm.Get("next"))
	intent := r.PostForm.Get("intent")
	if !a.facebookAvailable(r) {
		loginRedirect(w, r, next, "facebook-unavailable")
		return
	}
	if origin := r.Header.Get("Origin"); origin != "" && origin != a.facebook.origin.String() {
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
	if a.facebook.config.RedirectURL == previewGoogleOrigin+previewFacebookCallback && a.facebook.origin.String() != previewGoogleOrigin {
		state = previewFacebookState(a.facebook.config.ClientSecret, a.facebook.origin.Port(), state)
	}
	browser, err := token()
	if err != nil {
		authUnavailable(w)
		return
	}
	var sessionHash []byte
	if signedIn {
		sessionHash = hash(readCookieToken(r, sessionCookie))
	}
	now := time.Now()
	flow := sqlite.FacebookLoginFlow{
		StateHash:   hash(state),
		BrowserHash: hash(browser),
		SessionHash: sessionHash,
		Intent:      intent,
		NextURL:     next,
		ExpiresAt:   now.Add(facebookFlowLifetime).Unix(),
	}
	if err := a.store.ReplaceFacebookLoginFlow(r.Context(), hash(readCookieToken(r, facebookFlowCookie)), now.Unix(), flow); err != nil {
		authUnavailable(w)
		return
	}
	writeAuthCookie(w, r, facebookFlowCookie, browser, int(facebookFlowLifetime.Seconds()))
	writeAuthCookie(w, r, facebookRegistrationCookie, "", -1)
	if cart := googleCheckoutDestination(next); cart != "" {
		writeAuthCookie(w, r, facebookCartCookie, cart, int(recoveryLifetime.Seconds()))
	} else {
		writeAuthCookie(w, r, facebookCartCookie, "", -1)
	}
	http.Redirect(w, r, a.facebook.config.AuthCodeURL(state), http.StatusSeeOther)
}

func (a *authHTTP) callbackFacebook(w http.ResponseWriter, r *http.Request) {
	if !a.facebookAvailable(r) {
		loginRedirect(w, r, a.facebookResumeNext(r), "facebook-unavailable")
		return
	}
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", "GET")
		http.Error(w, "Metode permintaan tidak diizinkan.", http.StatusMethodNotAllowed)
		return
	}
	query, err := url.ParseQuery(r.URL.RawQuery)
	browser := readCookieToken(r, facebookFlowCookie)
	state := query.Get("state")
	validState := len(state) == 64
	if a.facebook.config.RedirectURL == previewGoogleOrigin+previewFacebookCallback && a.facebook.origin.String() != previewGoogleOrigin {
		validState = previewFacebookReturn(a.facebook.config.ClientSecret, state) == a.facebook.origin.String()+facebookCallback
	}
	if err != nil || len(query["state"]) != 1 || !validState || browser == "" {
		loginRedirect(w, r, a.facebookResumeNext(r), "expired")
		return
	}
	ctx := r.Context()
	now := time.Now()
	var intent, next string
	var linkedSession []byte
	err = a.store.QueryRowContext(ctx, `DELETE FROM facebook_login_flows
		WHERE state_hash=? AND browser_hash=? AND expires_at>?
		RETURNING intent,next_url,session_hash`, hash(state), hash(browser), now.Unix()).
		Scan(&intent, &next, &linkedSession)
	if errors.Is(err, sql.ErrNoRows) {
		loginRedirect(w, r, a.facebookResumeNext(r), "expired")
		return
	}
	if err != nil {
		loginRedirect(w, r, "/", "unavailable")
		return
	}
	next = localNext(next)
	writeAuthCookie(w, r, facebookFlowCookie, "", -1)
	if query.Get("error") == "access_denied" {
		loginRedirect(w, r, next, "facebook-canceled")
		return
	}
	code := query.Get("code")
	if len(query["error"]) != 0 || len(query["code"]) != 1 || code == "" || len(code) > 4096 {
		loginRedirect(w, r, next, "unavailable")
		return
	}
	_, _, signedIn := currentAccount(a.store, r)
	if (intent == "link") != signedIn || (signedIn && subtle.ConstantTimeCompare(linkedSession, hash(readCookieToken(r, sessionCookie))) != 1) {
		loginRedirect(w, r, next, "session")
		return
	}

	identity, err := a.facebook.identity(ctx, code)
	if err != nil {
		loginRedirect(w, r, next, "unavailable")
		return
	}
	now = time.Now()
	switch intent {
	case "link":
		err = a.store.LinkFacebookAccount(ctx, identity.subject, linkedSession, now.Unix())
	case "recover":
		err = a.requestRecovery(w, r, "facebook", identity.subject, nil, now)
	default:
		var session string
		session, err = token()
		if err == nil {
			err = a.store.FinishFacebookLogin(ctx, identity.subject, identity.email, hash(session), now.Unix(), now.Add(sessionLifetime).Unix())
		}
		if err == nil {
			writeAuthCookie(w, r, facebookCartCookie, "", -1)
			a.finishSocialSignIn(w, r, session, next)
			return
		}
		if errors.Is(err, sqlite.ErrCustomerNameRequired) {
			if err = a.store.StartFacebookRegistration(ctx, hash(session), identity.subject, identity.email, identity.name, next,
				now.Unix(), now.Add(facebookFlowLifetime).Unix()); err == nil {
				writeAuthCookie(w, r, facebookRegistrationCookie, session, int(facebookFlowLifetime.Seconds()))
				http.Redirect(w, r, "/masuk/facebook/nama", http.StatusSeeOther)
				return
			}
		}
	}
	switch {
	case errors.Is(err, sqlite.ErrEmailInUse):
		loginRedirect(w, r, next, "facebook-email-linked")
	case errors.Is(err, sqlite.ErrFacebookAccountLinked):
		loginRedirect(w, r, next, "conflict")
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

func (a *authHTTP) facebookAvailable(r *http.Request) bool {
	return a.facebook != nil && r.Host == a.facebook.origin.Host
}

func (a *authHTTP) facebookResumeNext(r *http.Request) string {
	var next string
	if browser := readCookieToken(r, facebookFlowCookie); browser != "" {
		_ = a.store.QueryRowContext(r.Context(), `SELECT next_url FROM facebook_login_flows WHERE browser_hash=?`, hash(browser)).Scan(&next)
	}
	if next == "" {
		if saved, err := r.Cookie(cookieName(r, facebookCartCookie)); err == nil {
			next = googleCheckoutDestination(saved.Value)
		}
	}
	return localNext(next)
}

func (a *authHTTP) alternateFacebookLogin(next, mode string) string {
	if a.facebook == nil {
		return ""
	}
	query := url.Values{"next": {next}}
	if mode == "register" || mode == "recover" {
		query.Set("mode", mode)
	}
	loginURL := *a.facebook.origin
	loginURL.Path = "/masuk"
	loginURL.RawQuery = query.Encode()
	return loginURL.String()
}
