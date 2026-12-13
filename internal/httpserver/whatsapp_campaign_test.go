package httpserver

import (
	"net/http"
	"net/url"
	"regexp"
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
	t.Setenv("WHATSAPP_MARKETING_PRODUCT_POLICY", "invalid")
	accessCode(t, owner.request(http.MethodPost, "/admin/whatsapp/campaigns", form), http.StatusBadRequest, "Product policy must be")
	t.Setenv("WHATSAPP_MARKETING_PRODUCT_POLICY", "STRICT")
	expectRedirect(t, owner.request(http.MethodPost, "/admin/whatsapp/campaigns", form), "/admin/whatsapp?notice=campaign-queued")
	var count int
	var phone string
	if err := store.QueryRow("SELECT COUNT(*), MAX(phone) FROM whatsapp_messages WHERE status='queued'").Scan(&count, &phone); err != nil || count != 1 || phone != "6281233334444" {
		t.Fatalf("queued test recipients=%d phone=%q err=%v", count, phone, err)
	}
}

func TestWhatsAppCampaignUnconfirmedDeliveryPagination(t *testing.T) {
	g := newMockGoogle(t, "https://mock-google.invalid/auth")
	store, browser := authFixtureWithOwner(t, g.googleProvider, fixtureOwner)
	owner := browser()
	expectRedirect(t, accessGoogle(owner, g, "signin", "owner-sub", fixtureOwner, "", true), "/admin")
	_, err := store.Exec(`INSERT INTO whatsapp_campaigns(id,template_name,template_language,target_mode)
		VALUES(1,'promo','id','opted_in');
		WITH RECURSIVE sample(n) AS (
			SELECT 1 UNION ALL SELECT n+1 FROM sample WHERE n<56
		)
		INSERT INTO whatsapp_messages(campaign_id,phone,template_name,template_language,template_category,api_endpoint,status,error_detail)
		SELECT 1,'6281200001111','promo','id','marketing','marketing_messages',
			CASE WHEN n=1 THEN 'queued' WHEN n<=26 THEN 'unknown' ELSE 'accepted' END,
			CASE WHEN n=1 THEN 'Earliest unconfirmed provider ID' ELSE '' END
		FROM sample ORDER BY n;`)
	if err != nil {
		t.Fatal(err)
	}
	campaigns, err := store.ListWhatsAppCampaigns(t.Context(), 1)
	if err != nil || len(campaigns) != 1 || campaigns[0].UnknownCount != 26 || campaigns[0].QueuedCount != 0 {
		t.Fatalf("legacy pending sends must be unconfirmed: %+v (%v)", campaigns, err)
	}
	recent := owner.request(http.MethodGet, "/admin/whatsapp", nil)
	accessCode(t, recent, http.StatusOK, "Unconfirmed campaign deliveries")
	if regexp.MustCompile("Earliest unconfirmed provider ID").Match(recent.Body.Bytes()) {
		t.Fatal("recent deliveries should exclude the oldest row")
	}
	filter := "/admin/whatsapp?messages=unconfirmed"
	unconfirmed := owner.request(http.MethodGet, filter, nil)
	accessCode(t, unconfirmed, http.StatusOK, "Older unconfirmed deliveries")
	next := regexp.MustCompile(`messages=unconfirmed&amp;before=(\d+)`).FindStringSubmatch(unconfirmed.Body.String())
	if len(next) != 2 {
		t.Fatal("missing cursor to older unconfirmed deliveries")
	}
	older := owner.request(http.MethodGet, filter+"&before="+next[1], nil)
	accessCode(t, older, http.StatusOK, "Earliest unconfirmed provider ID")
	accessCode(t, older, http.StatusOK, "Message #1</small>")
}
