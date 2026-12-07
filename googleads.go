// Package googleads is a Google Ads REST client for Laravel for Go: GAQL search (streamed),
// account info, campaigns, campaign/ad group/keyword performance, pause/enable campaigns and
// budget updates.
package googleads

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/httpclient"
)

// BaseURL is the Google Ads REST endpoint.
const BaseURL = "https://googleads.googleapis.com"

// Row is one GAQL result row, such as {"campaign": {"id": "1", "name": "..."}}.
type Row = map[string]any

// Config holds the package settings.
type Config struct {
	AccessToken     string // GOOGLE_ADS_ACCESS_TOKEN (OAuth)
	DeveloperToken  string // GOOGLE_ADS_DEVELOPER_TOKEN
	CustomerID      string // GOOGLE_ADS_CUSTOMER_ID, default account (dashes allowed)
	LoginCustomerID string // GOOGLE_ADS_LOGIN_CUSTOMER_ID, manager account
	// Version is GOOGLE_ADS_API_VERSION, default v19.
	Version string
	// Timeout is GOOGLE_ADS_TIMEOUT (seconds), default 8.
	Timeout time.Duration
}

// DefaultConfig is the config without env vars.
func DefaultConfig() Config { return Config{Version: "v19", Timeout: 8 * time.Second} }

// InvalidCustomerIDError is a customer id that isn't numeric (after removing dashes and a
// customers/ prefix).
type InvalidCustomerIDError struct{ ID string }

func (e *InvalidCustomerIDError) Error() string {
	return fmt.Sprintf("googleads: invalid customer id %q: expected a numeric id, optionally dashed or prefixed with customers/", e.ID)
}

// APIError is a non-2xx answer from Google Ads.
type APIError struct {
	Status int
	Body   string
}

func (e *APIError) Error() string {
	return fmt.Sprintf("googleads: HTTP %d: %s", e.Status, e.Body)
}

// NormalizeCustomerID turns 123-456-7890 or customers/1234567890 into 1234567890.
func NormalizeCustomerID(id string) (string, error) {
	id = strings.TrimPrefix(strings.ReplaceAll(id, "-", ""), "customers/")
	if id == "" || strings.Trim(id, "0123456789") != "" {
		return "", &InvalidCustomerIDError{ID: id}
	}
	return id, nil
}

// DateRange turns 7 into LAST_7_DAYS (0 = 30).
func DateRange(days int) string {
	if days <= 0 {
		days = 30
	}
	return fmt.Sprintf("LAST_%d_DAYS", days)
}

// Ads is the Google Ads client.
type Ads struct {
	configure []func(cfg *Config)
	config    Config
}

// New returns the package. configure runs after the env vars.
func New(configure ...func(cfg *Config)) *Ads {
	cfg := DefaultConfig()
	for _, c := range configure {
		c(&cfg)
	}
	return &Ads{configure: configure, config: cfg}
}

// WithConfig returns a client for cfg (for use without registering the package).
func WithConfig(cfg Config) *Ads { return &Ads{config: cfg} }

// Register reads GOOGLE_ADS_*.
func (a *Ads) Register(app *laravel.Registrar) error {
	env := app.Env()
	cfg := DefaultConfig()
	cfg.AccessToken = env.String("GOOGLE_ADS_ACCESS_TOKEN", "")
	cfg.DeveloperToken = env.String("GOOGLE_ADS_DEVELOPER_TOKEN", "")
	cfg.CustomerID = env.String("GOOGLE_ADS_CUSTOMER_ID", "")
	cfg.LoginCustomerID = env.String("GOOGLE_ADS_LOGIN_CUSTOMER_ID", "")
	cfg.Version = env.String("GOOGLE_ADS_API_VERSION", cfg.Version)
	cfg.Timeout = time.Duration(env.Int("GOOGLE_ADS_TIMEOUT", 8)) * time.Second
	for _, c := range a.configure {
		c(&cfg)
	}
	a.config = cfg
	app.Services(a)
	return nil
}

// From resolves the registered service.
func From(ctx context.Context) *Ads { return laravel.ServicesOf[*Ads](ctx) }

// customer is the given customer id ("" = the configured one), normalized.
func (a *Ads) customer(customerID string) (string, error) {
	if customerID == "" {
		customerID = a.config.CustomerID
	}
	return NormalizeCustomerID(customerID)
}

func (a *Ads) post(ctx context.Context, path string, body any, out any) error {
	client := httpclient.Timeout(a.config.Timeout).AcceptJSON().JSON(body)
	if a.config.AccessToken != "" {
		client = client.Token(a.config.AccessToken)
	}
	if a.config.DeveloperToken != "" {
		client = client.Header("developer-token", a.config.DeveloperToken)
	}
	if a.config.LoginCustomerID != "" {
		client = client.Header("login-customer-id", strings.ReplaceAll(a.config.LoginCustomerID, "-", ""))
	}
	res, err := client.Post(ctx, BaseURL+"/"+a.config.Version+path)
	if err != nil {
		return err
	}
	if res.Failed() {
		return &APIError{Status: res.Status, Body: string(res.Body)}
	}
	return json.Unmarshal(res.Body, out)
}

// Search runs a GAQL query and returns the rows of every streamed chunk.
func (a *Ads) Search(ctx context.Context, query, customerID string) ([]Row, error) {
	customer, err := a.customer(customerID)
	if err != nil {
		return nil, err
	}
	var chunks []struct{ Results []Row }
	if err := a.post(ctx, "/customers/"+customer+"/googleAds:searchStream", map[string]string{"query": query}, &chunks); err != nil {
		return nil, err
	}
	rows := []Row{}
	for _, chunk := range chunks {
		rows = append(rows, chunk.Results...)
	}
	return rows, nil
}

// AccountInfo returns customer.id and customer.descriptive_name, or nil.
func (a *Ads) AccountInfo(ctx context.Context, customerID string) (Row, error) {
	rows, err := a.Search(ctx, "SELECT customer.id, customer.descriptive_name FROM customer", customerID)
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	return rows[0], nil
}

// Campaigns lists id, name, status and budget of every campaign.
func (a *Ads) Campaigns(ctx context.Context, customerID string) ([]Row, error) {
	return a.Search(ctx, "SELECT campaign.id, campaign.name, campaign.status, campaign_budget.amount_micros FROM campaign ORDER BY campaign.id", customerID)
}

// CampaignsPerformance returns impressions, clicks, cost and conversions per campaign for the
// last days (0 = 30).
func (a *Ads) CampaignsPerformance(ctx context.Context, days int, customerID string) ([]Row, error) {
	return a.Search(ctx, "SELECT campaign.name, metrics.impressions, metrics.clicks, metrics.cost_micros, metrics.conversions FROM campaign WHERE segments.date DURING "+DateRange(days), customerID)
}

// AdGroupsPerformance returns impressions, clicks and conversions per ad group (limit 0 = all).
func (a *Ads) AdGroupsPerformance(ctx context.Context, days, limit int, customerID string) ([]Row, error) {
	query := "SELECT ad_group.name, metrics.impressions, metrics.clicks, metrics.conversions FROM ad_group WHERE segments.date DURING " + DateRange(days)
	if limit > 0 {
		query += " LIMIT " + strconv.Itoa(limit)
	}
	return a.Search(ctx, query, customerID)
}

// KeywordsPerformance returns the top keywords by clicks.
func (a *Ads) KeywordsPerformance(ctx context.Context, days, limit int, customerID string) ([]Row, error) {
	return a.Search(ctx, fmt.Sprintf("SELECT ad_group_criterion.keyword.text, metrics.impressions, metrics.clicks, metrics.average_cpc FROM keyword_view WHERE segments.date DURING %s ORDER BY metrics.clicks DESC LIMIT %d", DateRange(days), limit), customerID)
}

// PauseCampaign sets a campaign's status to PAUSED.
func (a *Ads) PauseCampaign(ctx context.Context, campaignID, customerID string) (Row, error) {
	return a.campaignStatus(ctx, campaignID, "PAUSED", customerID)
}

// EnableCampaign sets a campaign's status to ENABLED.
func (a *Ads) EnableCampaign(ctx context.Context, campaignID, customerID string) (Row, error) {
	return a.campaignStatus(ctx, campaignID, "ENABLED", customerID)
}

func (a *Ads) mutate(ctx context.Context, customer, resource string, update map[string]any, mask string) (Row, error) {
	update["resourceName"] = "customers/" + customer + "/" + resource
	var result Row
	err := a.post(ctx, "/customers/"+customer+"/"+strings.Split(resource, "/")[0]+":mutate",
		map[string]any{"operations": []any{map[string]any{"update": update, "updateMask": mask}}}, &result)
	return result, err
}

func (a *Ads) campaignStatus(ctx context.Context, campaignID, status, customerID string) (Row, error) {
	customer, err := a.customer(customerID)
	if err != nil {
		return nil, err
	}
	return a.mutate(ctx, customer, "campaigns/"+campaignID, map[string]any{"status": status}, "status")
}

// UpdateBudget sets a campaign budget to amount (account currency; sent as micros).
func (a *Ads) UpdateBudget(ctx context.Context, budgetID string, amount float64, customerID string) (Row, error) {
	customer, err := a.customer(customerID)
	if err != nil {
		return nil, err
	}
	micros := strconv.FormatInt(int64(math.Round(amount*1_000_000)), 10)
	return a.mutate(ctx, customer, "campaignBudgets/"+budgetID, map[string]any{"amount_micros": micros}, "amount_micros")
}
