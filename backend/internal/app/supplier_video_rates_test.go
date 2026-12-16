package app

import (
	"testing"
	"time"
	"yingce/backend/internal/model"
)

func TestSupplierTokenSeconds(t *testing.T) {
	row := ohlaoPlazaRow{ID: 1, ChannelName: "newtoken", SiteURL: "https://newtoken.club", GroupName: "sd-官转4.1折无480p-私", ModelName: "doubao-seedance-2-5-260628", ModelRatio: 35, Category: "video", BillingKind: "token", RawJSON: `{"model_name":"doubao-seedance-2-5-260628","model_ratio":35,"completion_ratio":1,"enable_groups":["sd-官转4.1折无480p-私"],"doubao_video_output_pricing":[{"resolution":"720p","with_video_configured":true,"without_video_configured":true,"with_video_ratio":0.6,"without_video_ratio":1}]}`}
	quote := supplierVideoCost(row, 0.41)
	if quote.Amount != 619920 || quote.Output != 28700000 || quote.Reference != 17220000 || supplierVideoCost(row, 0.35).Amount != 529200 {
		t.Fatal(quote)
	}
	tier := model.ChannelModelPriceTier{ProviderModelKey: row.ModelName, BillingMode: "per_second", CostPricing: quote.pricing()}
	order := model.BillingOrder{Status: model.BillingStatusSettled, Capability: "video", Quantity: 5}
	estimate := estimateTaskBillingTokens(map[string]any{"config": map[string]any{"videoSeconds": 5, "vquality": "720p", "size": "16:9"}, "referenceVideos": []any{map[string]any{"durationMs": 2000}}}, "video")
	snapshotCreditCost(&order, &tier, 5, estimate)
	amount, err := billingCreditCost(order)
	if err != nil || amount == nil || *amount != 2603664 || order.Quantity != 5 {
		t.Fatal(amount, err, order.CostVideoFormulaTokens)
	}
	order.UsageAvailable = true
	order.OutputTokens = 100000
	amount, err = billingCreditCost(order)
	if err != nil || amount == nil || *amount != 1722000 {
		t.Fatal(amount, err)
	}
	row.ChannelName = "isaint"
	if supplierVideoCost(row, 0.41).Amount != 0 {
		t.Fatal("unrelated site")
	}
}

func TestSupplierSplitRates(t *testing.T) {
	expr := `u("resolution") == "720p" ? tier("720p", u("video_seconds") * 0.02602739726) : tier("1080p", u("video_seconds") * 0.031506849315)`
	levels := []string{"720p", "1080p"}
	amounts := supplierResolutionAmounts(expr, levels, 1)
	if amounts["720p"] != 190000 || amounts["1080p"] != 230000 || supplierResolutionAmounts(expr+" + 1", levels, 1) != nil {
		t.Fatal(amounts)
	}
}

func TestSupplierGroupRemoval(t *testing.T) {
	now := time.Now()
	site := model.ChannelWebsite{Name: "newtoken", BaseURL: "https://api.newtoken.club"}
	snapshot := SupplierSnapshot{CapturedAt: now, Channels: []SupplierChannelSnapshot{{Name: site.Name, SiteURL: "https://newtoken.club", ExternalID: 1, HealthLevel: "healthy"}}}
	const group = "sd-官转3.5折无480p"
	if exactSupplierGroup(&snapshot, site, group) != nil {
		t.Fatal("empty site")
	}
	snapshot.ModelPlaza = []SupplierPlazaModel{{ChannelName: site.Name, channelID: 1, siteURL: "https://newtoken.club", GroupName: "other", ModelName: "M", fetchedAt: now.Format(time.RFC3339Nano)}}
	if result := exactSupplierGroup(&snapshot, site, group); result == nil || len(result.models) != 0 {
		t.Fatal("missing group")
	}
}
