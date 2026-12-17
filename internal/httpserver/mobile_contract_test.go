package httpserver

import (
	"bytes"
	"encoding/json"
	"net/url"
	"os"
	"reflect"
	"strings"
	"testing"
)

func mobileJSON(t *testing.T, data []byte) any {
	t.Helper()
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber() // Native integer fields must stay integers.
	var value any
	if err := decoder.Decode(&value); err != nil {
		t.Fatal(err)
	}
	if !json.Valid(data) {
		t.Fatal("unexpected data after mobile JSON")
	}
	return value
}

func mobileObject(t *testing.T, name string, value any) map[string]any {
	t.Helper()
	row, ok := value.(map[string]any)
	if !ok {
		t.Fatalf("%s: expected an object, got %T", name, value)
	}
	return row
}

// Compare the wire keys directly. Decoding into the handler's own response
// type would let a changed JSON tag pass while breaking a native decoder.
func checkMobileContract(t *testing.T, name string, got any) {
	t.Helper()
	data, err := os.ReadFile("../../testdata/mobile/" + name + ".json")
	if err != nil {
		t.Fatal(err)
	}
	want := mobileJSON(t, data)
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%s differs from the shared mobile response fixture\ngot  %v\nwant %v", name, got, want)
	}
}

func TestMobileContracts(t *testing.T) {
	store, mux, accounts := iosAccountFixture(t)
	// Exercise platform-specific discovery without contacting OAuth providers.
	t.Setenv("NARITA_ANDROID_OAUTH_ENABLED", "true")
	t.Setenv("NARITA_IOS_OAUTH_ENABLED", "")
	origin := &url.URL{Scheme: "https", Host: "narita.example.test"}
	accounts.google = &googleProvider{origin: origin}
	accounts.facebook = &facebookProvider{origin: origin}
	registerIOSCatalog(mux, store, false, accounts.providers)
	registerMobileAPI(mux, store, false, false)
	registerIOSOrders(mux, store, nil, nil)
	accessExec(t, store, `UPDATE shop SET name='Test Shop',street='Test Street',area='Moro',
		plus_code='Q5X3+2F',maps_url='https://maps.example.test/'`)
	accessExec(t, store, "UPDATE online_stock SET grams=500 WHERE variant='bulat'")
	request := func(method, path, bearer string, body any, status int) any {
		t.Helper()
		res := iosAccountRequest(t, mux, method, "/api/v1/"+path, bearer, body)
		if res.Code != status || !strings.HasPrefix(res.Header().Get("Content-Type"), "application/json") {
			t.Fatalf("%s %s: expected JSON status %d, got %d", method, path, status, res.Code)
		}
		return mobileJSON(t, res.Body.Bytes())
	}
	get := func(path string) any { return request("GET", path, "", nil, 200) }

	for name, path := range map[string]string{"bootstrap": "bootstrap", "bootstrap-android": "bootstrap?platform=android"} {
		bootstrap := mobileObject(t, name, get(path))
		if phone, ok := bootstrap["whatsapp"].(string); !ok || phone == "" {
			t.Fatal("missing support number")
		}
		bootstrap["whatsapp"] = "628123456789"
		checkMobileContract(t, name, bootstrap)
	}
	checkMobileContract(t, "shipping", get("shipping/quote?province=dki_jakarta&grams=1500"))

	// Sample the same variant in both catalog formats. Ignore marketing copy
	// and asset version changes, but require the actual fields to be present.
	bulat := func(value any, key, image string) []any {
		t.Helper()
		items, ok := value.([]any)
		if !ok {
			t.Fatalf("expected a catalog array, got %T", value)
		}
		var packs []any
		for _, item := range items {
			row := mobileObject(t, "catalog item", item)
			if row[key] != "bulat" {
				continue
			}
			if description, ok := row["description"].(string); !ok || description == "" {
				t.Fatal("missing product description")
			}
			row["description"] = "Bulat"
			path, _ := row[image].(string)
			row[image], _, _ = strings.Cut(path, "?")
			packs = append(packs, row)
		}
		return packs
	}
	checkMobileContract(t, "products", bulat(get("products"), "slug", "image"))
	storefront := mobileObject(t, "storefront", get("storefront"))
	storefront["variants"] = bulat(storefront["variants"], "key", "imagePath")
	checkMobileContract(t, "storefront", storefront)

	credentials := map[string]string{"email": "rika@example.test", "password": samplePassword}
	signup := map[string]string{"email": credentials["email"], "password": samplePassword,
		"customer_name": "Rika", "whatsapp": "08123456789"}
	var bearer string
	for _, action := range []string{"register", "login"} {
		body := credentials
		if action == "register" {
			body = signup
		}
		session := mobileObject(t, action, request("POST", "auth/email/"+action, "", body, 200))
		bearer, _ = session["session_token"].(string)
		if !validIOSHex(bearer) {
			t.Fatalf("invalid %s session token", action)
		}
		session["session_token"] = strings.Repeat("a", 64)
		checkMobileContract(t, "session", session)
	}
	checkMobileContract(t, "account", request("GET", "account", bearer, nil, 200))

	accessExec(t, store, "UPDATE online_stock SET kg=1,grams=1500 WHERE variant='bulat'")
	input := map[string]any{
		"delivery_method": "moro_pickup", "recipient_name": "Rika", "whatsapp": "08123456789",
		"items": []map[string]any{
			{"variant": "bulat", "quantity": 1, "pack_grams": 500},
			{"variant": "bulat", "quantity": 1, "pack_grams": 1000},
		},
	}
	quote := mobileObject(t, "quote", request("POST", "checkout/quotes", bearer, input, 201))
	if key, _ := quote["quote_key"].(string); !iosOrderToken(key, 16) {
		t.Fatal("invalid quote key")
	}
	quote["quote_key"] = strings.Repeat("b", 32)
	checkMobileContract(t, "quote", quote)
}
