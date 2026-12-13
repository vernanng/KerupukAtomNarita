package httpserver

import (
	"net/http"
	"net/url"
	"testing"
)

func TestWhatsAppCampaignTestRecipientAuthorization(t *testing.T) {
	t.Setenv("WHATSAPP_ACCESS_TOKEN", "fixture-token")
	t.Setenv("WHATSAPP_PHONE_NUMBER_ID", "123456")
	t.Setenv("WHATSAPP_MARKETING_TEST_RECIPIENTS", "invalid, +62 812-3333-4444")
	g := newMockGoogle(t, "https://mock-google.invalid/auth")
	store, browser := authFixtureWithOwner(t, g.googleProvider, fixtureOwner)
	owner := browser()
	expectRedirect(t, accessGoogle(owner, g, "signin", "owner-sub", fixtureOwner, "", true), "/admin")
	form := url.Values{
		"form_token":    {whatsappFormToken(owner.cookies[sessionCookie].Value)},
		"template_name": {"promo"}, "target_mode": {"test_phone"}, "test_phone": {"081200001111"},
	}
	accessCode(t, owner.request(http.MethodPost, "/admin/whatsapp/campaigns", form), http.StatusBadRequest, "Enter a valid test number listed")
	form.Set("test_phone", "081233334444")
	expectRedirect(t, owner.request(http.MethodPost, "/admin/whatsapp/campaigns", form), "/admin/whatsapp?notice=campaign-queued")
	var count int
	var phone string
	if err := store.QueryRow("SELECT COUNT(*), MAX(phone) FROM whatsapp_messages WHERE status='queued'").Scan(&count, &phone); err != nil || count != 1 || phone != "6281233334444" {
		t.Fatalf("queued test recipients=%d phone=%q err=%v", count, phone, err)
	}
}
