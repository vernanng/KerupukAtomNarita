package httpserver

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/subtle"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"example.com/go-web-app/internal/sqlite"
	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"
)

const iosAppleIssuer = "https://appleid.apple.com"
const iosAppleRegistrationLifetime = 15 * time.Minute

var errIOSAppleCredential = errors.New("invalid Apple credential")

type iosAppleProvider struct {
	bundleID, teamID, keyID string
	signIn                  bool
	signingKey              *ecdsa.PrivateKey
	vault                   cipher.AEAD
	verifier                *oidc.IDTokenVerifier
	client                  *http.Client
	tokenURL, revokeURL     string
}

type iosAppleCredential struct {
	IdentityToken     string `json:"identity_token"`
	AuthorizationCode string `json:"authorization_code"`
	RawNonce          string `json:"raw_nonce"`
	SuggestedName     string `json:"suggested_name"`
}

func configuredIOSApple() (*iosAppleProvider, error) {
	enabled := os.Getenv("NARITA_APPLE_LOGIN_ENABLED")
	if enabled != "" && enabled != "true" && enabled != "false" {
		return nil, errors.New("NARITA_APPLE_LOGIN_ENABLED must be true or false")
	}
	path := os.Getenv("NARITA_APPLE_PRIVATE_KEY_PATH")
	if enabled != "true" && path == "" {
		return nil, nil
	}
	p := &iosAppleProvider{
		bundleID: strings.TrimSpace(os.Getenv("NARITA_APPLE_BUNDLE_ID")),
		teamID:   strings.TrimSpace(os.Getenv("NARITA_APPLE_TEAM_ID")),
		keyID:    strings.TrimSpace(os.Getenv("NARITA_APPLE_KEY_ID")),
		signIn:   enabled == "true",
		tokenURL: iosAppleIssuer + "/auth/token", revokeURL: iosAppleIssuer + "/auth/revoke",
		client: &http.Client{Timeout: 8 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		}},
	}
	if p.bundleID == "" || p.teamID == "" || p.keyID == "" {
		return nil, errors.New("Apple requires NARITA_APPLE_BUNDLE_ID, NARITA_APPLE_TEAM_ID and NARITA_APPLE_KEY_ID")
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, errors.New("could not open NARITA_APPLE_PRIVATE_KEY_PATH")
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0o077 != 0 || info.Size() > 4<<10 {
		return nil, errors.New("NARITA_APPLE_PRIVATE_KEY_PATH must be a private .p8 file with mode 0600")
	}
	keyPEM, err := io.ReadAll(io.LimitReader(file, 4<<10))
	if err != nil {
		return nil, errors.New("could not read Sign in with Apple private key")
	}
	block, _ := pem.Decode(keyPEM)
	if block == nil || block.Type != "PRIVATE KEY" {
		return nil, errors.New("Sign in with Apple requires a PKCS #8 PEM key")
	}
	parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	key, ok := parsed.(*ecdsa.PrivateKey)
	if err != nil || !ok || key.Curve != elliptic.P256() {
		return nil, errors.New("Sign in with Apple requires an EC P-256 key")
	}
	p.signingKey = key
	vaultKey, err := base64.StdEncoding.Strict().DecodeString(os.Getenv("NARITA_APPLE_TOKEN_KEY"))
	if err != nil || len(vaultKey) != 32 {
		return nil, errors.New("NARITA_APPLE_TOKEN_KEY must be a base64-encoded 32 byte key")
	}
	blockCipher, err := aes.NewCipher(vaultKey)
	if err != nil {
		return nil, err
	}
	p.vault, err = cipher.NewGCMWithRandomNonce(blockCipher)
	if err != nil {
		return nil, err
	}
	ctx := oidc.ClientContext(context.Background(), p.client)
	p.verifier = oidc.NewVerifier(iosAppleIssuer, oidc.NewRemoteKeySet(ctx, iosAppleIssuer+"/auth/keys"),
		&oidc.Config{ClientID: p.bundleID, SupportedSigningAlgs: []string{oidc.RS256}})
	return p, nil
}

func (p *iosAppleProvider) clientSecret(now time.Time) (string, error) {
	opts := new(jose.SignerOptions).WithType("JWT").WithHeader("kid", p.keyID)
	signer, err := jose.NewSigner(jose.SigningKey{Algorithm: jose.ES256, Key: p.signingKey}, opts)
	if err != nil {
		return "", err
	}
	return jwt.Signed(signer).Claims(jwt.Claims{
		Issuer: p.teamID, Subject: p.bundleID, Audience: jwt.Audience{iosAppleIssuer},
		IssuedAt: jwt.NewNumericDate(now), Expiry: jwt.NewNumericDate(now.Add(5 * time.Minute)),
	}).Serialize()
}

func (p *iosAppleProvider) post(ctx context.Context, endpoint string, fields url.Values) (*http.Response, error) {
	secret, err := p.clientSecret(time.Now())
	if err != nil {
		return nil, err
	}
	fields.Set("client_id", p.bundleID)
	fields.Set("client_secret", secret)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(fields.Encode()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	return p.client.Do(req)
}

func iosAppleNonce(raw string) string {
	if !validIOSHex(raw) {
		decoded, err := base64.RawURLEncoding.Strict().DecodeString(raw)
		if err != nil || len(decoded) != 32 {
			return ""
		}
	}
	return hex.EncodeToString(hash(raw))
}

func (p *iosAppleProvider) verifiedIdentity(ctx context.Context, rawToken, nonce string) (sqlite.IOSAppleIdentity, error) {
	id, err := p.verifier.Verify(ctx, rawToken)
	now := time.Now()
	if err != nil || len(id.Audience) != 1 || id.IssuedAt.Before(now.Add(-10*time.Minute)) ||
		id.IssuedAt.After(now.Add(time.Minute)) || id.Subject == "" || len(id.Subject) > 255 ||
		strings.IndexFunc(id.Subject, func(r rune) bool { return r <= ' ' || r >= 127 }) >= 0 ||
		(nonce != "" && subtle.ConstantTimeCompare([]byte(id.Nonce), []byte(nonce)) != 1) {
		return sqlite.IOSAppleIdentity{}, errIOSAppleCredential
	}
	var claims struct {
		Email          string          `json:"email"`
		EmailVerified  json.RawMessage `json:"email_verified"`
		IsPrivateEmail json.RawMessage `json:"is_private_email"`
	}
	if err = id.Claims(&claims); err != nil {
		return sqlite.IOSAppleIdentity{}, errIOSAppleCredential
	}
	identity := sqlite.IOSAppleIdentity{Subject: id.Subject}
	if appleClaimTrue(claims.EmailVerified) {
		identity.Email = normalizedEmail(claims.Email)
		identity.PrivateEmail = identity.Email != "" &&
			(appleClaimTrue(claims.IsPrivateEmail) || strings.HasSuffix(identity.Email, "@privaterelay.appleid.com"))
	}
	return identity, nil
}

func appleClaimTrue(flag json.RawMessage) bool {
	return string(flag) == "true" || string(flag) == `"true"`
}

func (p *iosAppleProvider) identity(ctx context.Context, input iosAppleCredential) (sqlite.IOSAppleIdentity, error) {
	nonce := iosAppleNonce(input.RawNonce)
	if nonce == "" || input.IdentityToken == "" || len(input.IdentityToken) > 12<<10 ||
		input.AuthorizationCode == "" || len(input.AuthorizationCode) > 4096 {
		return sqlite.IOSAppleIdentity{}, errIOSAppleCredential
	}
	identity, err := p.verifiedIdentity(ctx, input.IdentityToken, nonce)
	if err != nil {
		return sqlite.IOSAppleIdentity{}, err
	}
	response, err := p.post(ctx, p.tokenURL, url.Values{
		"grant_type": {"authorization_code"}, "code": {input.AuthorizationCode},
	})
	if err != nil {
		return sqlite.IOSAppleIdentity{}, err
	}
	defer response.Body.Close()
	var grant struct {
		RefreshToken  string `json:"refresh_token"`
		IdentityToken string `json:"id_token"`
		Error         string `json:"error"`
	}
	err = json.NewDecoder(io.LimitReader(response.Body, 32<<10)).Decode(&grant)
	if response.StatusCode == http.StatusBadRequest && grant.Error == "invalid_grant" {
		return sqlite.IOSAppleIdentity{}, errIOSAppleCredential
	}
	if err != nil || response.StatusCode != http.StatusOK || grant.RefreshToken == "" {
		return sqlite.IOSAppleIdentity{}, errors.New("Apple token exchange unavailable")
	}
	// Bind the stored revocation token to the subject proven by the app.
	exchanged, err := p.verifiedIdentity(ctx, grant.IdentityToken, "")
	if err != nil || exchanged.Subject != identity.Subject {
		return sqlite.IOSAppleIdentity{}, errIOSAppleCredential
	}
	identity.SuggestedName = sqlite.CustomerName(input.SuggestedName)
	identity.EncryptedRefreshToken = p.vault.Seal(nil, nil, []byte(grant.RefreshToken), []byte(identity.Subject))
	return identity, nil
}

func (p *iosAppleProvider) revoke(ctx context.Context, subject string, encrypted []byte) error {
	refreshToken, err := p.vault.Open(nil, nil, encrypted, []byte(subject))
	if err != nil {
		return err
	}
	response, err := p.post(ctx, p.revokeURL, url.Values{
		"token": {string(refreshToken)}, "token_type_hint": {"refresh_token"},
	})
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return errors.New("Apple token revocation unavailable")
	}
	return nil
}

func (a *iosAccountsHTTP) appleSession(w http.ResponseWriter, r *http.Request) {
	if a.apple == nil || !a.apple.signIn {
		iosAuthUnavailable(w)
		return
	}
	link := r.URL.Path == "/api/v1/account/identities/apple"
	var account int64
	var role string
	if link {
		var ok bool
		account, role, ok = iosAccount(a.store, r)
		if !ok {
			iosAuthRequired(w)
			return
		}
		if role != "customer" {
			iosAccountStoreError(w, sqlite.ErrIOSAccountProtected)
			return
		}
	}
	var in iosAppleCredential
	if !decodeIOSAccount(w, r, &in) {
		return
	}
	identity, err := a.apple.identity(r.Context(), in)
	if err != nil {
		if errors.Is(err, errIOSAppleCredential) {
			iosAccountError(w, http.StatusUnauthorized, "invalid_apple_credential", "Sign in with Apple tidak berhasil. Silakan coba lagi.")
			return
		}
		iosAuthUnavailable(w)
		return
	}
	now := time.Now()
	if link {
		if err = a.store.LinkIOSAppleIdentity(r.Context(), hash(iosBearer(r)), identity, now.Unix()); err != nil {
			iosAccountStoreError(w, err)
			return
		}
		view, err := a.profile(r, account, role)
		if err != nil {
			iosAuthUnavailable(w)
			return
		}
		writeIOSAccountJSON(w, http.StatusOK, view)
		return
	}
	if identity.Email != "" && identity.Email == a.ownerEmail {
		iosAccountStoreError(w, sqlite.ErrEmailInUse)
		return
	}
	session, err := token()
	if err != nil {
		iosAuthUnavailable(w)
		return
	}
	register, name, err := a.store.StartIOSAppleSession(r.Context(), identity, hash(session), now.Unix(),
		now.Add(sessionLifetime).Unix(), now.Add(iosAppleRegistrationLifetime).Unix())
	if err != nil {
		iosAccountStoreError(w, err)
		return
	}
	if register {
		writeIOSAccountJSON(w, http.StatusAccepted, iosRegistrationResponse{true, session, name, "apple"})
		return
	}
	a.sessionResponse(w, r, session)
}

func (a *iosAccountsHTTP) deleteAccount(w http.ResponseWriter, r *http.Request, session []byte, now int64) {
	profile, err := a.store.PrepareIOSDeletion(r.Context(), session, now)
	if err != nil {
		iosAccountStoreError(w, err)
		return
	}
	if profile.AppleSubject != "" {
		if a.apple == nil || a.apple.revoke(r.Context(), profile.AppleSubject, profile.EncryptedAppleToken) != nil {
			iosAuthUnavailable(w)
			return
		}
	}
	// Recheck the identity and open orders after the remote revocation call.
	if err := a.store.CommitIOSDeletion(r.Context(), session, time.Now().Unix(), profile); err != nil {
		iosAccountStoreError(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusNoContent)
}
