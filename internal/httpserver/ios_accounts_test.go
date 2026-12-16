package httpserver

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"example.com/go-web-app/internal/sqlite"
	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"
	"golang.org/x/oauth2"
)

func iosAccountFixture(t *testing.T) (*sqlite.Store, *http.ServeMux, *iosAccountsHTTP) {
	t.Helper()
	t.Setenv("NARITA_APPLE_LOGIN_ENABLED", "")
	t.Setenv("NARITA_APPLE_PRIVATE_KEY_PATH", "")
	store := fixtureStore(t)
	mux := http.NewServeMux()
	api, err := registerIOSAccounts(mux, &authHTTP{store: store, passwordWork: make(chan struct{}, 4)})
	if err != nil {
		t.Fatal(err)
	}
	return store, mux, api
}

func iosAccountRequest(t *testing.T, mux http.Handler, method, path, bearer string, body any, cookies ...*http.Cookie) *httptest.ResponseRecorder {
	t.Helper()
	data, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(method, "https://narita.example.test"+path, strings.NewReader(string(data)))
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	for _, cookie := range cookies {
		req.AddCookie(cookie)
	}
	res := httptest.NewRecorder()
	mux.ServeHTTP(res, req)
	return res
}

func iosAccountDecode[T any](t *testing.T, res *httptest.ResponseRecorder, status int) (out T) {
	t.Helper()
	if res.Code != status {
		t.Fatalf("HTTP %d, want %d, body %s", res.Code, status, res.Body.String())
	}
	if err := json.Unmarshal(res.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestIOSAccountEmailProfileConsentAndDeletion(t *testing.T) {
	store, mux, _ := iosAccountFixture(t)
	request := func(method, route, bearer string, body any) *httptest.ResponseRecorder {
		t.Helper()
		return iosAccountRequest(t, mux, method, "/api/v1"+route, bearer, body)
	}
	email := map[string]string{"email": " shopper@example.test ", "password": samplePassword}
	signup := map[string]string{"email": email["email"], "password": samplePassword, "customer_name": "Rika", "whatsapp": "08123456789"}
	first := iosAccountDecode[iosSessionResponse](t, request("POST", "/auth/email/register", "", signup), 200)
	if !validIOSHex(first.Token) || first.Account.Role != "customer" || first.Account.WhatsApp != "+628123456789" ||
		first.Account.Name != "Rika" || strings.Join(first.Account.Providers, ",") != "email" {
		t.Fatal("unexpected registered profile", first.Account)
	}
	accessCode(t, request("POST", "/auth/email/register", "", signup), 409, "email_linked")
	accessCode(t, request("POST", "/auth/email/login", "", map[string]string{"email": email["email"], "password": "incorrect"}), 401, "invalid_credentials")
	second := iosAccountDecode[iosSessionResponse](t, request("POST", "/auth/email/login", "", email), 200)
	if second.Account.ID != first.Account.ID || second.Token == first.Token {
		t.Fatal("login did not reuse account with a new session")
	}
	cookie := &http.Cookie{Name: sessionCookie, Value: first.Token}
	accessCode(t, iosAccountRequest(t, mux, "GET", "/api/v1/account", "", nil, cookie), 401, "unauthorized")
	promos := iosAccountDecode[iosAccountView](t, request("PATCH", "/account/whatsapp-consent", first.Token,
		map[string]bool{"whatsapp_opt_in": true}), 200)
	if !promos.OptedIn {
		t.Fatal("opt-in missing")
	}
	update := iosAccountDecode[iosAccountView](t, request("PATCH", "/account", first.Token,
		map[string]string{"customer_name": "Rika Baru", "whatsapp": "08123456780"}), 200)
	if update.Name != "Rika Baru" || update.WhatsApp != "+628123456780" || update.OptedIn {
		t.Fatal("updated profile or consent incorrect", update)
	}
	var oldOptIn bool
	if err := store.QueryRow("SELECT opted_in FROM whatsapp_marketing_consents WHERE phone='628123456789'").Scan(&oldOptIn); err != nil || oldOptIn {
		t.Fatal("prior number remained opted in", err)
	}
	accessCode(t, request("POST", "/auth/logout", second.Token, nil), 204, "")
	accessCode(t, request("GET", "/account", second.Token, nil), 401, "unauthorized")
	accessExec(t, store, `INSERT INTO orders(account_id,method,address,subtotal,shipping_fee,total,total_kg,created_at,expires_at,status,request_key,payment_method)
		VALUES(?,'pickup','',80000,0,80000,1,unixepoch(),0,'pickup_unpaid','ios-test','at_pickup')`, first.Account.ID)
	accessCode(t, request("DELETE", "/account", first.Token, nil), 409, "orders_open")
	accessExec(t, store, "UPDATE orders SET status='cancelled' WHERE account_id=?", first.Account.ID)
	accessExec(t, store, "INSERT INTO bon_pickups(account_id,request_key,source,state,kg,total) VALUES(?,'ios','counter','requested',1,80000)", first.Account.ID)
	accessExec(t, store, `INSERT INTO accounts(id,role) VALUES(99,'customer');
		INSERT INTO owner_access(id,email,subject,account_id) VALUES(1,'owner@example.test','test-owner',99);
		INSERT INTO bon_pickup_approvals(pickup_id,owner_id) VALUES(1,99);
		UPDATE bon_pickups SET state='reserved',approved_by=99 WHERE id=1`)
	accessCode(t, request("DELETE", "/account", first.Token, nil), 409, "orders_open")
	accessExec(t, store, "UPDATE bon_pickups SET state='cancelled' WHERE account_id=?", first.Account.ID)
	accessExec(t, store, `UPDATE orders SET status='expired',payment_method='online' WHERE request_key='ios-test';
		INSERT INTO doku_attempts(reference,request_id,order_id,amount,currency)
		SELECT 'ios-ref','ios-id',id,total,'IDR' FROM orders WHERE request_key='ios-test'`)
	accessCode(t, request("DELETE", "/account", first.Token, nil), 409, "orders_open")
	accessExec(t, store, "UPDATE doku_attempts SET state='expired' WHERE reference='ios-ref'")
	accessCode(t, request("DELETE", "/account", first.Token, nil), 204, "")
	accessCode(t, request("GET", "/account", first.Token, nil), 401, "unauthorized")
	accessCode(t, request("POST", "/auth/email/login", "", email), 401, "invalid_credentials")
	var name string
	var orders, credentials, contacts, consents, sessions int
	if err := store.QueryRow(`SELECT customer_name,(SELECT count(*) FROM orders),(SELECT count(*) FROM email_credentials),
		(SELECT count(*) FROM registration_contacts),(SELECT count(*) FROM whatsapp_marketing_consents),(SELECT count(*) FROM sessions)
		FROM accounts WHERE id=?`, first.Account.ID).Scan(&name, &orders, &credentials, &contacts, &consents, &sessions); err != nil ||
		name != "" || orders != 1 || credentials+contacts+consents+sessions != 0 {
		t.Fatal("deletion failed to anonymize account and retain order", err)
	}
}

type appleFixture struct {
	signer                  jose.Signer
	claims                  map[string]any
	exchangeToken           string
	failRevoke              bool
	tokenCalls, revokeCalls int
}

func installAppleFixture(t *testing.T, api *iosAccountsHTTP) *appleFixture {
	t.Helper()
	apple := &iosAppleProvider{bundleID: "com.narita.test", teamID: "test-team", keyID: "test-id", signIn: true,
		tokenURL: iosAppleIssuer + "/auth/token", revokeURL: iosAppleIssuer + "/auth/revoke"}
	signingKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	apple.signingKey = signingKey
	c, err := aes.NewCipher(make([]byte, 32))
	if err != nil {
		t.Fatal(err)
	}
	apple.vault, err = cipher.NewGCMWithRandomNonce(c)
	if err != nil {
		t.Fatal(err)
	}
	verificationKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	keyID := "apple-test-rsa"
	signer, err := jose.NewSigner(jose.SigningKey{Algorithm: jose.RS256, Key: verificationKey},
		new(jose.SignerOptions).WithHeader("kid", keyID))
	if err != nil {
		t.Fatal(err)
	}
	claims := map[string]any{
		"iss": iosAppleIssuer, "aud": apple.bundleID, "sub": "apple-stable-subject", "nonce": iosAppleNonce(fixtureNonce),
		"exp": time.Now().Add(time.Minute).Unix(), "iat": time.Now().Unix(),
		"email": "relay@privaterelay.appleid.com", "email_verified": "true", "is_private_email": true,
	}
	f := &appleFixture{signer: signer, claims: claims}
	apple.client = &http.Client{Transport: testTransport(func(req *http.Request) (*http.Response, error) {
		response := func(status int, body any) (*http.Response, error) {
			payload, err := json.Marshal(body)
			return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(string(payload)))}, err
		}
		if strings.HasSuffix(req.URL.Path, "/keys") {
			return response(200, jose.JSONWebKeySet{Keys: []jose.JSONWebKey{
				{Key: &verificationKey.PublicKey, KeyID: keyID, Algorithm: "RS256"},
			}})
		}
		if err := req.ParseForm(); err != nil {
			return nil, err
		}
		parsed, err := jwt.ParseSigned(req.PostForm.Get("client_secret"), []jose.SignatureAlgorithm{jose.ES256})
		if err != nil {
			return nil, err
		}
		var claims jwt.Claims
		if err = parsed.Claims(&signingKey.PublicKey, &claims); err != nil {
			return nil, err
		}
		if err = claims.Validate(jwt.Expected{Issuer: apple.teamID, Subject: apple.bundleID, AnyAudience: jwt.Audience{iosAppleIssuer}}); err != nil {
			return nil, err
		}
		switch req.URL.String() {
		case apple.tokenURL:
			f.tokenCalls++
			if req.PostForm.Get("grant_type") != "authorization_code" || req.PostForm.Get("code") != "fixture-grant" ||
				req.PostForm.Get("client_id") != apple.bundleID {
				return response(400, map[string]string{"error": "invalid_grant"})
			}
			return response(200, map[string]string{"id_token": f.exchangeToken, "refresh_token": "fixture-refresh"})
		case apple.revokeURL:
			f.revokeCalls++
			if req.PostForm.Get("token") != "fixture-refresh" || req.PostForm.Get("token_type_hint") != "refresh_token" {
				return nil, errors.New("unexpected revocation token")
			}
			if f.failRevoke {
				return response(503, nil)
			}
			return response(200, nil)
		default:
			return nil, errors.New("unexpected Apple endpoint")
		}
	})}
	jwks := oidc.NewRemoteKeySet(oidc.ClientContext(t.Context(), apple.client), iosAppleIssuer+"/auth/keys")
	apple.verifier = oidc.NewVerifier(iosAppleIssuer, jwks, &oidc.Config{ClientID: apple.bundleID})
	api.apple = apple
	return f
}

const fixtureNonce = "1111111111111111111111111111111111111111111111111111111111111111"

func TestIOSAppleSimulator(t *testing.T) {
	if os.Getenv("NARITA_TEST_APPLE_SIMULATOR") != "1" {
		t.Skip("manual loopback server for AppleMockTests")
	}
	store, mux, api := iosAccountFixture(t)
	f := installAppleFixture(t, api)
	if _, err := store.Exec("UPDATE online_stock SET kg=25"); err != nil {
		t.Fatal(err)
	}
	registerIOSCatalog(mux, store, false, func(*http.Request) []string { return []string{"email"} })
	registerIOSOrders(mux, store, nil, nil)
	mux.HandleFunc("POST /debug/apple", func(w http.ResponseWriter, r *http.Request) {
		now := time.Now()
		f.claims["iat"], f.claims["exp"] = now.Unix(), now.Add(time.Minute).Unix()
		signed, err := jwt.Signed(f.signer).Claims(f.claims).Serialize()
		if err != nil {
			iosAuthUnavailable(w)
			return
		}
		f.exchangeToken = signed
		data, err := json.Marshal(iosAppleCredential{IdentityToken: signed, RawNonce: fixtureNonce, AuthorizationCode: "fixture-grant", SuggestedName: "Sari"})
		if err != nil {
			iosAuthUnavailable(w)
			return
		}
		r.Body = io.NopCloser(bytes.NewReader(data))
		api.appleSession(w, r)
	})
	// The signed provider fixture holds mutable exchange and revocation state.
	var mu sync.Mutex
	server := &http.Server{Addr: "127.0.0.1:28638", ReadTimeout: 5 * time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		mux.ServeHTTP(w, r)
	})}
	t.Fatal(server.ListenAndServe())
}

func TestIOSAppleSignInAndRevocation(t *testing.T) {
	store, mux, api := iosAccountFixture(t)
	f := installAppleFixture(t, api)
	claims, apple := f.claims, api.apple
	createJWT := func() string {
		t.Helper()
		token, err := jwt.Signed(f.signer).Claims(claims).Serialize()
		if err != nil {
			t.Fatal(err)
		}
		return token
	}
	sessionPath := "/api/v1/auth/apple"
	credential := iosAppleCredential{IdentityToken: createJWT(), RawNonce: fixtureNonce, AuthorizationCode: "fixture-grant", SuggestedName: " Sari "}
	bad := credential
	bad.RawNonce = strings.Repeat("2", 64)
	accessCode(t, iosAccountRequest(t, mux, "POST", sessionPath, "", bad), 401, "invalid_apple_credential")
	claims["aud"] = "incorrect"
	bad = credential
	bad.IdentityToken = createJWT()
	accessCode(t, iosAccountRequest(t, mux, "POST", sessionPath, "", bad), 401, "invalid_apple_credential")
	claims["aud"] = apple.bundleID
	claims["exp"] = time.Now().Add(-time.Minute).Unix()
	bad.IdentityToken = createJWT()
	accessCode(t, iosAccountRequest(t, mux, "POST", sessionPath, "", bad), 401, "invalid_apple_credential")
	if f.tokenCalls != 0 {
		t.Fatal("invalid ID tokens reached Apple's token endpoint")
	}
	claims["exp"] = time.Now().Add(time.Minute).Unix()
	claims["email_verified"] = true
	claims["is_private_email"] = "true"
	f.exchangeToken = createJWT()
	first := iosAccountDecode[iosRegistrationResponse](t, iosAccountRequest(t, mux, "POST", sessionPath, "", credential), 202)
	if !first.NeedsRegistration || first.SuggestedName != "Sari" || first.Provider != "apple" {
		t.Fatal("unexpected Apple registration response")
	}
	credential.SuggestedName = ""
	retry := iosAccountDecode[iosRegistrationResponse](t, iosAccountRequest(t, mux, "POST", sessionPath, "", credential), 202)
	if retry.SuggestedName != first.SuggestedName || retry.Ticket == first.Ticket {
		t.Fatal("retry did not retain first name and replace previous ticket")
	}
	complete := map[string]string{"registration_ticket": first.Ticket, "customer_name": "Sari", "whatsapp": "08123456789"}
	accessCode(t, iosAccountRequest(t, mux, "POST", sessionPath+"/complete", "", complete), 401, "unauthorized")
	complete["registration_ticket"] = retry.Ticket
	result := iosAccountDecode[iosSessionResponse](t, iosAccountRequest(t, mux, "POST", sessionPath+"/complete", "", complete), 200)
	accessCode(t, iosAccountRequest(t, mux, "POST", sessionPath+"/complete", "", complete), 401, "unauthorized")
	again := iosAccountDecode[iosSessionResponse](t, iosAccountRequest(t, mux, "POST", sessionPath, "", credential), 200)
	if result.Account.ID != again.Account.ID || strings.Join(again.Account.Providers, ",") != "apple" {
		t.Fatal("Apple login did not reuse the linked account")
	}
	var sealed []byte
	var private bool
	if err := store.QueryRow("SELECT encrypted_refresh_token,is_private_email FROM apple_identities WHERE account_id=?",
		result.Account.ID).Scan(&sealed, &private); err != nil || !private || strings.Contains(string(sealed), "fixture-refresh") {
		t.Fatal("Apple credential was not encrypted or relay metadata was missing", err)
	}
	f.failRevoke = true
	accessCode(t, iosAccountRequest(t, mux, "DELETE", "/api/v1/account", again.Token, nil), 503, "unavailable")
	accessCode(t, iosAccountRequest(t, mux, "GET", "/api/v1/account", again.Token, nil), 200, "Sari")
	f.failRevoke = false
	accessCode(t, iosAccountRequest(t, mux, "DELETE", "/api/v1/account", again.Token, nil), 204, "")
	accessCode(t, iosAccountRequest(t, mux, "GET", "/api/v1/account", result.Token, nil), 401, "unauthorized")
	if f.revokeCalls != 2 {
		t.Fatal("account deletion did not retry Apple revocation")
	}
	email := map[string]string{
		"email": "relay@privaterelay.appleid.com", "password": samplePassword,
		"customer_name": "Akun lama", "whatsapp": "08123456789",
	}
	existing := iosAccountDecode[iosSessionResponse](t, iosAccountRequest(t, mux, "POST", "/api/v1/auth/email/register", "", email), 200)
	accessCode(t, iosAccountRequest(t, mux, "POST", sessionPath, "", credential), 409, "email_linked")
	linked := iosAccountDecode[iosAccountView](t,
		iosAccountRequest(t, mux, "POST", "/api/v1/account/identities/apple", existing.Token, credential), 200)
	if linked.ID != existing.Account.ID || strings.Join(linked.Providers, ",") != "email,apple" {
		t.Fatal("signed-in account did not retain both credentials")
	}
}

func TestAndroidOAuthDiscoveryWithoutApple(t *testing.T) {
	store, mux, api := iosAccountFixture(t)
	registerIOSCatalog(mux, store, false, api.providers)
	google := newMockGoogle(t, "https://mock-google.invalid/authorize")
	google.origin, _ = url.Parse("https://narita.example.test")
	api.google = google.googleProvider
	req := httptest.NewRequest("GET", "https://narita.example.test/api/v1/bootstrap?platform=android", nil)
	t.Setenv("NARITA_ANDROID_OAUTH_ENABLED", "")
	if _, ok := api.oauthConfig(req, "google"); ok {
		t.Fatal("unexpected provider before enablement")
	}
	t.Setenv("NARITA_ANDROID_OAUTH_ENABLED", "true")
	var config struct{ Google, Facebook bool }
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, req)
	if err := json.Unmarshal(response.Body.Bytes(), &config); err != nil || !config.Google || config.Facebook {
		t.Fatal(response.Body.String(), err)
	}
	req.URL.RawQuery = ""
	if got := strings.Join(api.providers(req), ","); got != "email" {
		t.Fatal("Android setting changed iOS discovery", got)
	}
}

func TestIOSGoogleOAuthCodeRequiresVerifierAndBrowser(t *testing.T) {
	_, mux, api := iosAccountFixture(t)
	t.Setenv("NARITA_IOS_OAUTH_ENABLED", "true")
	api.apple = &iosAppleProvider{signIn: true}
	google := newMockGoogle(t, "https://mock-google.invalid/authorize")
	google.origin, _ = url.Parse("https://narita.example.test")
	path := iosOAuthPath + "google"
	google.config.RedirectURL = google.origin.String() + path + "/callback"
	api.google = google.googleProvider
	appState, appVerifier := strings.Repeat("e", 64), oauth2.GenerateVerifier()
	startQuery := url.Values{"state": {appState}, "code_challenge": {oauth2.S256ChallengeFromVerifier(appVerifier)}}
	start := iosAccountRequest(t, mux, "GET", path+"/start?"+startQuery.Encode(), "", nil)
	cookies := start.Result().Cookies()
	target, err := url.Parse(start.Header().Get("Location"))
	if err != nil || start.Code != 303 || len(cookies) != 1 || !cookies[0].Secure || !cookies[0].HttpOnly || target.Host != "mock-google.invalid" {
		t.Fatal("OAuth start did not bind an authorization flow", start.Code, err)
	}
	google.approve(target.Query(), "ios-google-subject")
	callback := path + "/callback?" + url.Values{"state": {target.Query().Get("state")}, "code": {"fixture-code"}}.Encode()
	accessCode(t, iosAccountRequest(t, mux, "GET", callback, "", nil), 401, "unauthorized")
	done := iosAccountRequest(t, mux, "GET", callback, "", nil, cookies[0])
	reply, err := url.Parse(done.Header().Get("Location"))
	if err != nil || done.Code != 303 || reply.Scheme != "narita" || reply.Host != "auth" || reply.Path != "/callback" ||
		reply.Query().Get("state") != appState || !validIOSHex(reply.Query().Get("code")) {
		t.Fatalf("OAuth callback = %d %s (%v)", done.Code, reply, err)
	}
	accessCode(t, iosAccountRequest(t, mux, "GET", callback, "", nil, cookies[0]), 401, "unauthorized")
	exchange := map[string]string{"code": reply.Query().Get("code"), "code_verifier": oauth2.GenerateVerifier()}
	accessCode(t, iosAccountRequest(t, mux, "POST", iosOAuthPath+"exchange", "", exchange), 401, "unauthorized")
	exchange["code_verifier"] = appVerifier
	registration := iosAccountDecode[iosRegistrationResponse](t, iosAccountRequest(t, mux, "POST", iosOAuthPath+"exchange", "", exchange), 202)
	if registration.Provider != "google" || !registration.NeedsRegistration || !validIOSHex(registration.Ticket) {
		t.Fatal("OAuth exchange did not request customer registration")
	}
	accessCode(t, iosAccountRequest(t, mux, "POST", iosOAuthPath+"exchange", "", exchange), 401, "unauthorized")
	complete := map[string]string{"provider": "google", "registration_ticket": registration.Ticket, "customer_name": "Tono", "whatsapp": "08123456789"}
	signedIn := iosAccountDecode[iosSessionResponse](t, iosAccountRequest(t, mux, "POST", iosOAuthPath+"complete", "", complete), 200)
	if strings.Join(signedIn.Account.Providers, ",") != "google" || signedIn.Account.Role != "customer" || google.exchanges != 1 {
		t.Fatalf("unexpected OAuth result: %+v", signedIn.Account)
	}
}

func TestIOSPasswordRecovery(t *testing.T) {
	store, mux, _ := iosAccountFixture(t)
	const email = "recovery@example.test"
	const replacement = "a new long password"
	post := func(action, address, password string) *httptest.ResponseRecorder {
		body := map[string]string{"email": address, "password": password}
		if action == "register" {
			body["customer_name"], body["whatsapp"] = "Rika", "08123456789"
		}
		return iosAccountRequest(t, mux, "POST", "/api/v1/auth/email/"+action, "", body)
	}
	first := iosAccountDecode[iosSessionResponse](t, post("register", email, samplePassword), 200)
	id := first.Account.ID
	accessCode(t, post("recover", email, "short"), 400, "invalid_credentials")
	request := func(address string) string {
		t.Helper()
		res := post("recover", address, replacement)
		body := iosAccountDecode[map[string]string](t, res, 202)
		if res.Header().Get("Cache-Control") != "no-store" || len(body) != 1 || len(body["reference"]) != 24 {
			t.Fatal("unexpected recovery receipt")
		}
		return body["reference"]
	}
	now := time.Now().Unix()
	deny := func(ref string, account, when int64) {
		t.Helper()
		if !errors.Is(store.ApprovePasswordReset(t.Context(), ref, account, when), sqlite.ErrAccountRecoveryDenied) {
			t.Fatal("expected denial")
		}
	}
	deny(request("missing@example.test"), id, now)
	other := request(email)
	ref := request(" RECOVERY@example.test ")
	deny(ref, id+1, now)
	deny(ref, id, now+86460)
	accessCode(t, post("login", email, replacement), 401, "invalid_credentials")
	second := iosAccountDecode[iosSessionResponse](t, post("login", email, samplePassword), 200)
	if _, err := store.Exec("INSERT INTO exclusive_admin_access(email,subject,account_id) VALUES(?,?,?)", email, "owner", id); err != nil {
		t.Fatal(err)
	}
	deny(ref, id, now)
	privileged := request(email)
	if _, err := store.Exec("DELETE FROM exclusive_admin_access"); err != nil {
		t.Fatal(err)
	}
	deny(privileged, id, now)
	if err := store.ApprovePasswordReset(t.Context(), ref, id, now); err != nil {
		t.Fatal(err)
	}
	deny(ref, id, now)
	deny(other, id, now)
	for _, session := range []string{first.Token, second.Token} {
		accessCode(t, iosAccountRequest(t, mux, "GET", "/api/v1/account", session, nil), 401, "unauthorized")
	}
	accessCode(t, post("login", email, samplePassword), 401, "invalid_credentials")
	if iosAccountDecode[iosSessionResponse](t, post("login", email, replacement), 200).Account.ID != id {
		t.Fatal("account changed")
	}
	accessCode(t, post("recover", email, replacement), 429, "rate_limited")
}
