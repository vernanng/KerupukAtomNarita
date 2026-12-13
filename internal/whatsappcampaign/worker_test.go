package whatsappcampaign

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"example.com/go-web-app/internal/sqlite"
	"example.com/go-web-app/internal/whatsapp"
)

func openCampaignStore(t *testing.T, path string) *sqlite.Store {
	t.Helper()
	store, err := sqlite.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	return store
}

func fixtureCampaign() sqlite.WhatsAppCampaign {
	return sqlite.WhatsAppCampaign{TemplateName: "promo", TemplateLanguage: "id", TargetMode: "opted_in"}
}

func mockCampaignClient(t *testing.T, h http.HandlerFunc) (whatsapp.Config, *whatsapp.Client) {
	t.Helper()
	server := httptest.NewServer(h)
	t.Cleanup(server.Close)
	t.Setenv("WHATSAPP_API_BASE_URL", server.URL)
	t.Setenv("WHATSAPP_ACCESS_TOKEN", "fixture-token")
	t.Setenv("WHATSAPP_PHONE_NUMBER_ID", "123456")
	cfg := whatsapp.ConfigFromEnv()
	return cfg, whatsapp.NewClient(cfg)
}

func TestCampaignQueueIncludesAllOptedInAndRollsBackInsertFailures(t *testing.T) {
	store := openCampaignStore(t, filepath.Join(t.TempDir(), "campaign.db"))
	ctx := t.Context()
	_, err := store.Exec(`WITH RECURSIVE sample(n) AS (
		SELECT 1 UNION ALL SELECT n+1 FROM sample WHERE n<502
	) INSERT INTO whatsapp_marketing_consents(phone,opted_in,source)
	SELECT printf('62800000%04d',n), n<502, 'admin' FROM sample;
	CREATE TRIGGER reject_audience BEFORE INSERT ON whatsapp_messages WHEN NEW.phone='628000000003'
	BEGIN SELECT RAISE(ABORT,'fixture insert failed'); END;`)
	if err != nil {
		t.Fatal(err)
	}
	campaign := fixtureCampaign()
	if err := store.QueueWhatsAppCampaign(ctx, campaign, "123456", ""); err == nil {
		t.Fatal("queue ignored the failed local message insert")
	}
	var campaigns, messages int
	if err := store.QueryRow("SELECT (SELECT COUNT(*) FROM whatsapp_campaigns),(SELECT COUNT(*) FROM whatsapp_messages)").Scan(&campaigns, &messages); err != nil || campaigns != 0 || messages != 0 {
		t.Fatalf("failed transaction left %d campaigns and %d messages, error %v", campaigns, messages, err)
	}
	if _, err := store.Exec("DROP TRIGGER reject_audience"); err != nil {
		t.Fatal(err)
	}
	if err := store.QueueWhatsAppCampaign(ctx, campaign, "123456", ""); err != nil {
		t.Fatal(err)
	}
	stats, err := store.ReadWhatsAppStats(ctx)
	if err != nil {
		t.Fatal(err)
	}
	rows, err := store.ListWhatsAppCampaigns(ctx, 1)
	if err != nil || len(rows) != 1 || stats.OptedInCount != 501 || rows[0].RecipientCount != stats.OptedInCount || rows[0].QueuedCount != 501 {
		t.Fatalf("audience counts disagree: %+v queued=%+v err=%v", stats, rows, err)
	}
}

func TestCampaignRestartsWithConsentAndUnconfirmedOutcomeChecks(t *testing.T) {
	path := filepath.Join(t.TempDir(), "campaign.db")
	ctx := t.Context()
	store := openCampaignStore(t, path)
	for _, phone := range []string{"6281200001111", "6281200002222", "6281200003333", "6281200004444"} {
		if err := store.UpsertWhatsAppConsent(ctx, phone, 0, "", true, "admin"); err != nil {
			t.Fatal(err)
		}
	}
	// Earlier servers could leave queued rows. Never dispatch them on upgrade.
	if _, err := store.Exec(`INSERT INTO whatsapp_campaigns(id,template_name,template_language,target_mode) VALUES(10,'legacy','id','opted_in');
		INSERT INTO whatsapp_messages(campaign_id,phone,template_name,template_language,template_category,api_endpoint,status)
		VALUES(10,'6281200000000','legacy','id','marketing','marketing_messages','queued');`); err != nil {
		t.Fatal(err)
	}
	if err := store.QueueWhatsAppCampaign(ctx, fixtureCampaign(), "123456", ""); err != nil {
		t.Fatal(err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	store = openCampaignStore(t, path)
	firstWorkerStore := store
	var calls atomic.Int32
	cfg, client := mockCampaignClient(t, func(w http.ResponseWriter, r *http.Request) {
		var body struct{ To string }
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
		}
		switch n := calls.Add(1); n {
		case 1:
			if body.To != "6281200001111" {
				t.Errorf("first send went to %s", body.To)
			}
			if err := firstWorkerStore.UpsertWhatsAppConsent(ctx, "6281200002222", 0, "", false, "webhook_stop"); err != nil {
				t.Error(err)
			}
			if _, err := firstWorkerStore.Exec(`CREATE TRIGGER reject_outcome BEFORE UPDATE OF provider_message_id ON whatsapp_messages
				WHEN NEW.provider_message_id='accepted-before-save' BEGIN SELECT RAISE(ABORT,'fixture outcome failed'); END`); err != nil {
				t.Error(err)
			}
			_, _ = io.WriteString(w, `{"messages":[{"id":"accepted-before-save"}]}`)
		default:
			if n != 2 || body.To != "6281200003333" {
				t.Errorf("unexpected provider call %d to %s", n, body.To)
			}
			w.WriteHeader(http.StatusBadGateway)
		}
	})
	if worked, err := DeliverNext(ctx, store, cfg, client); !worked || err == nil {
		t.Fatalf("failed outcome was not surfaced: %v, %v", worked, err)
	}
	var reconciliation string
	if err := store.QueryRow("SELECT error_detail FROM whatsapp_messages WHERE phone='6281200001111'").Scan(&reconciliation); err != nil || !strings.Contains(reconciliation, "accepted-before-save") {
		t.Fatalf("missing provider ID for reconciliation: %q, %v", reconciliation, err)
	}

	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	store = openCampaignStore(t, path)
	for range 2 {
		if worked, err := DeliverNext(ctx, store, cfg, client); !worked || err != nil {
			t.Fatalf("resume queued delivery: %v, %v", worked, err)
		}
	}
	if _, err := store.Exec("ALTER TABLE whatsapp_marketing_consents RENAME TO fixture_unreadable_consents"); err != nil {
		t.Fatal(err)
	}
	if worked, err := DeliverNext(ctx, store, cfg, client); !worked || err != nil {
		t.Fatalf("skip unreadable consent: %v, %v", worked, err)
	}
	if worked, err := DeliverNext(ctx, store, cfg, client); worked || err != nil || calls.Load() != 2 {
		t.Fatalf("worker resent a claim or dispatched legacy work: worked=%v calls=%d err=%v", worked, calls.Load(), err)
	}
	rows, err := store.ListWhatsAppCampaigns(ctx, 1)
	if err != nil || len(rows) != 1 || rows[0].FailedCount != 2 || rows[0].UnknownCount != 2 || rows[0].QueuedCount != 0 {
		t.Fatalf("unexpected resumed campaign summary: %+v err=%v", rows, err)
	}
}

func TestCampaignChecksTestAudienceBeforeEachSend(t *testing.T) {
	store := openCampaignStore(t, filepath.Join(t.TempDir(), "campaign.db"))
	c := fixtureCampaign()
	c.TargetMode = "test_phone"
	const allowed, stopped, revoked = "6281233334444", "6281233335555", "6281233336666"
	t.Setenv("WHATSAPP_MARKETING_TEST_RECIPIENTS", allowed+","+stopped+","+revoked)
	var calls atomic.Int32
	cfg, client := mockCampaignClient(t, func(w http.ResponseWriter, r *http.Request) {
		var body struct{ To string }
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.To != allowed {
			t.Errorf("test send to %q, err=%v", body.To, err)
		}
		calls.Add(1)
		_, _ = io.WriteString(w, `{"messages":[{"id":"authorized-test"}]}`)
	})
	for _, phone := range []string{allowed, stopped, revoked, allowed} {
		if err := store.QueueWhatsAppCampaign(t.Context(), c, cfg.PhoneNumberID, phone); err != nil {
			t.Fatal(err)
		}
	}
	otherSender := cfg
	otherSender.PhoneNumberID = "654321"
	if worked, err := DeliverNext(t.Context(), store, otherSender, client); worked || err != nil {
		t.Fatalf("worker claimed another sender's message: %v, %v", worked, err)
	}
	if err := store.UpsertWhatsAppConsent(t.Context(), stopped, 0, "", false, "webhook_stop"); err != nil {
		t.Fatal(err)
	}
	t.Setenv("WHATSAPP_MARKETING_TEST_RECIPIENTS", allowed+","+stopped)
	cfg = whatsapp.ConfigFromEnv()
	for range 3 {
		if worked, err := DeliverNext(t.Context(), store, cfg, client); !worked || err != nil {
			t.Fatalf("dispatch or skip test send: %v, %v", worked, err)
		}
	}
	if _, err := store.Exec("ALTER TABLE whatsapp_marketing_consents RENAME TO fixture_unreadable_consents"); err != nil {
		t.Fatal(err)
	}
	if worked, err := DeliverNext(t.Context(), store, cfg, client); !worked || err != nil {
		t.Fatalf("skip unreadable test consent: %v, %v", worked, err)
	}
	var failed int
	if err := store.QueryRow("SELECT COUNT(*) FROM whatsapp_messages WHERE status='failed'").Scan(&failed); err != nil || failed != 3 || calls.Load() != 1 {
		t.Fatalf("test send failures=%d provider calls=%d err=%v", failed, calls.Load(), err)
	}
}
