![Laravel Go Google Ads](banners/laravel-go-google-ads.png)

# Laravel Go Google Ads

[![Release](https://img.shields.io/github/v/release/jeffersongoncalves/laravel-go-google-ads?style=flat-square)](https://github.com/jeffersongoncalves/laravel-go-google-ads/releases)
[![Tests](https://img.shields.io/github/actions/workflow/status/jeffersongoncalves/laravel-go-google-ads/tests.yml?branch=main&label=tests&style=flat-square)](https://github.com/jeffersongoncalves/laravel-go-google-ads/actions/workflows/tests.yml)
[![License](https://img.shields.io/github/license/jeffersongoncalves/laravel-go-google-ads?style=flat-square)](LICENSE.md)

Google Ads REST client for [Laravel for Go](https://go.laravel.com): GAQL search (streamed), account info, campaigns, campaign / ad group / keyword performance, pause / enable campaigns and budget updates.

Go port of [jeffersongoncalves/laravel-google-ads](https://github.com/jeffersongoncalves/laravel-google-ads). The PHP package returns empty results on failure; this one returns `*googleads.APIError` (status + body), `*googleads.InvalidCustomerIDError` or the transport error.

> Laravel for Go is in beta (0.x). This module follows it and may break with it until 1.0.

## Installation

```bash
go get github.com/jeffersongoncalves/laravel-go-google-ads
```

```go
import googleads "github.com/jeffersongoncalves/laravel-go-google-ads"

laravel.Options{
	Packages: []laravel.Package{googleads.New()},
}
```

## Configuration

| Env | Default | Meaning |
|---|---|---|
| `GOOGLE_ADS_ACCESS_TOKEN` | | OAuth access token |
| `GOOGLE_ADS_DEVELOPER_TOKEN` | | Developer token |
| `GOOGLE_ADS_CUSTOMER_ID` | | Default account (dashes allowed) |
| `GOOGLE_ADS_LOGIN_CUSTOMER_ID` | | Manager account |
| `GOOGLE_ADS_API_VERSION` | `v19` | |
| `GOOGLE_ADS_TIMEOUT` | `8` | Seconds |

## Usage

Every method takes a customer id last; `""` uses `GOOGLE_ADS_CUSTOMER_ID`.

```go
ads := googleads.From(r)

rows, err := ads.Search(r, "SELECT campaign.id, campaign.name FROM campaign", "")
info, err := ads.AccountInfo(r, "")
campaigns, err := ads.Campaigns(r, "123-456-7890")
perf, err := ads.CampaignsPerformance(r, 7, "")      // LAST_7_DAYS (0 = 30)
groups, err := ads.AdGroupsPerformance(r, 30, 10, "") // limit 0 = all
keywords, err := ads.KeywordsPerformance(r, 30, 20, "")

ads.PauseCampaign(r, "111", "")
ads.EnableCampaign(r, "111", "")
ads.UpdateBudget(r, "555", 12.5, "") // sent as 12500000 micros
```

Rows are `map[string]any` in the API's shape (`row["campaign"].(map[string]any)["name"]`).

## Testing

```bash
go test ./...
```

## License

The MIT License (MIT). See [LICENSE](LICENSE.md).
