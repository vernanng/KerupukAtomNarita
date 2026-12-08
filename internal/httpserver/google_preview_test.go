package httpserver

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestPreviewGoogleRoundTrip(t *testing.T) {
	const origin = "https://127.0.0.1:18497"
	g := newMockGoogle(t, "https://accounts.example.test/auth")
	g.origin, _ = url.Parse(origin)
	g.config.RedirectURL = previewGoogleOrigin + previewGoogleCallback
	_, browser := authFixture(t, g.googleProvider)
	handler := browser().handler
	cookies := map[string]*http.Cookie{}
	visit := func(method, path string, form url.Values) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, origin+path, strings.NewReader(form.Encode()))
		if method == "POST" {
			r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			r.Header.Set("Origin", origin)
		}
		for _, c := range cookies {
			r.AddCookie(c)
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		for _, c := range w.Result().Cookies() {
			cookies[c.Name] = c
		}
		return w
	}
	visit("GET", "/masuk", nil)
	token := cookies[formCookie+"_18497"]
	if token == nil {
		t.Fatal("missing port-specific form cookie")
	}
	start := visit("POST", "/masuk/google", url.Values{"form_token": {token.Value}, "intent": {"signin"}, "next": {"/pesan"}})
	dest, err := start.Result().Location()
	if err != nil || dest.Query().Get("redirect_uri") != previewGoogleOrigin+previewGoogleCallback {
		t.Fatal("wrong authorization redirect")
	}
	g.approve(dest.Query(), "preview-shopper")
	relay := func(state string) *httptest.ResponseRecorder {
		req := httptest.NewRequest("GET", previewGoogleOrigin+previewGoogleCallback+"?"+url.Values{"state": {state}, "code": {"fixture-code"}}.Encode(), nil)
		w := httptest.NewRecorder()
		g.previewCallback(w, req)
		return w
	}
	state := dest.Query().Get("state")
	if bad := relay(strings.Replace(state, "18497.", "18498.", 1)); bad.Code != 400 {
		t.Fatal("modified port accepted")
	}
	ret, err := relay(state).Result().Location()
	if err != nil || ret.Scheme+"://"+ret.Host != origin {
		t.Fatal("callback did not return to originating preview")
	}
	response := visit("GET", ret.RequestURI(), nil)
	if g.exchanges != 1 || !strings.HasPrefix(response.Header().Get("Location"), "/masuk/google/nama") {
		t.Fatal("preview token exchange or registration failed", response.Code)
	}
	visit("GET", ret.RequestURI(), nil)
	if g.exchanges != 1 {
		t.Fatal("callback reused")
	}
}
