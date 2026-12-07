package googleads_test

import (
	"encoding/json"
	"errors"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"

	googleads "github.com/jeffersongoncalves/laravel-go-google-ads"
)

func newApp(t *testing.T) (*googleads.Ads, *httpclienttest.Fake, *laraveltest.Client) {
	t.Helper()
	client := laraveltest.New(t, laravel.Options{Packages: []laravel.Package{googleads.New()}}, laraveltest.Env(map[string]string{
		"GOOGLE_ADS_ACCESS_TOKEN":      "tok",
		"GOOGLE_ADS_DEVELOPER_TOKEN":   "dev",
		"GOOGLE_ADS_CUSTOMER_ID":       "123-456-7890",
		"GOOGLE_ADS_LOGIN_CUSTOMER_ID": "999-000-1111",
	}))
	return googleads.From(client.Context()), httpclienttest.New(client), client
}

func TestHelpers(t *testing.T) {
	if id, err := googleads.NormalizeCustomerID("customers/123-456"); err != nil || id != "123456" {
		t.Errorf("Normalize = %q, %v", id, err)
	}
	var invalid *googleads.InvalidCustomerIDError
	if _, err := googleads.NormalizeCustomerID("abc"); !errors.As(err, &invalid) {
		t.Errorf("abc = %v", err)
	}
	if googleads.DateRange(0) != "LAST_30_DAYS" || googleads.DateRange(7) != "LAST_7_DAYS" {
		t.Error("DateRange")
	}
}

func TestSearchFlattensStreamChunksAndSendsHeaders(t *testing.T) {
	ads, fake, client := newApp(t)
	fake.Respond("*googleAds:searchStream", httpclienttest.JSON([]any{
		map[string]any{"results": []any{map[string]any{"campaign": map[string]any{"id": "1"}}}},
		map[string]any{"results": []any{map[string]any{"campaign": map[string]any{"id": "2"}}}},
	})).Respond("*campaignBudgets:mutate", httpclienttest.JSON(map[string]any{"results": []any{}}))
	ctx := client.Context()

	rows, err := ads.Campaigns(ctx, "")
	if err != nil || len(rows) != 2 {
		t.Fatalf("Campaigns = %v, %v", rows, err)
	}
	if _, err := ads.UpdateBudget(ctx, "55", 12.5, "111"); err != nil {
		t.Fatal(err)
	}

	sent := fake.Sent()
	if sent[0].URL != "https://googleads.googleapis.com/v19/customers/1234567890/googleAds:searchStream" ||
		sent[0].Header.Get("Authorization") != "Bearer tok" || sent[0].Header.Get("developer-token") != "dev" ||
		sent[0].Header.Get("login-customer-id") != "9990001111" {
		t.Errorf("search request = %s %v", sent[0].URL, sent[0].Header)
	}
	var budget struct {
		Operations []struct{ Update map[string]any } `json:"operations"`
	}
	if json.Unmarshal(sent[1].Body, &budget) != nil || budget.Operations[0].Update["amount_micros"] != "12500000" ||
		budget.Operations[0].Update["resourceName"] != "customers/111/campaignBudgets/55" ||
		sent[1].URL != "https://googleads.googleapis.com/v19/customers/111/campaignBudgets:mutate" {
		t.Errorf("budget = %s %s", sent[1].URL, sent[1].Body)
	}
}

func TestFailuresAreErrors(t *testing.T) {
	ads, fake, client := newApp(t)
	fake.Respond("*", httpclienttest.Status(401))
	ctx := client.Context()
	var api *googleads.APIError
	if _, err := ads.Campaigns(ctx, ""); !errors.As(err, &api) || api.Status != 401 {
		t.Errorf("Campaigns = %v", err)
	}
	if _, err := ads.PauseCampaign(ctx, "1", ""); !errors.As(err, &api) {
		t.Errorf("PauseCampaign = %v", err)
	}
	var invalid *googleads.InvalidCustomerIDError
	if _, err := googleads.WithConfig(googleads.DefaultConfig()).Campaigns(ctx, ""); !errors.As(err, &invalid) {
		t.Errorf("no customer id = %v", err)
	}
}
