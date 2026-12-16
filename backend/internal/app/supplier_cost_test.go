package app

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"yingce/backend/internal/model"
	"yingce/backend/internal/repository"
)

func supplierCostFixture(seconds bool) ohlaoPlazaRow {
	row := ohlaoPlazaRow{ID: 31618, ChannelID: 3, ChannelName: "zenveo", SiteURL: "https://zenveo.vip", GroupName: "default", Category: "video", ModelName: "BBseadanco2.5-720", BillingMode: "tiered_expr", BillingKind: "per_second", BillingExpr: `tier("base", u("video_seconds") * 0.041095890411)`, PricingJSON: `{"group_ratio":1}`}
	schema := `{"video_seconds":{"type":"number","unit":"second"}}`
	if !seconds {
		row.ModelName = "活动2seadanco2.5-720"
		row.BillingKind = "per_request"
		row.BillingExpr = `tier("base", u("video_count") * 0.520547945205)`
		schema = `{"video_count":{"type":"number","unit":"count","unitLabel":{"zh":"条"}}}`
	}
	expr, _ := json.Marshal(row.BillingExpr)
	row.RawJSON = fmt.Sprintf(`{"billing_expr":%s,"billing_mode":"tiered_expr","billing_usage_schema":%s,"display_category":"video","enable_groups":["default"],"model_name":%q}`, expr, schema, row.ModelName)
	return row
}

func TestSupplierVideoCost(t *testing.T) {
	row := supplierCostFixture(true)
	if quote := supplierVideoCost(row, 1); quote.Amount != 300000 || quote.Mode != "per_second" {
		t.Fatal(quote)
	}
	row = supplierCostFixture(false)
	if quote := supplierVideoCost(row, 1); quote.Amount != 3800000 || quote.Mode != "fixed_request" {
		t.Fatal(quote)
	}
	if supplierVideoCost(row, 0).Amount != 0 || supplierVideoCost(row, 1.5).Amount != 5700000 {
		t.Fatal("group multiplier")
	}
	row.RawJSON = strings.Replace(row.RawJSON, `{"video_count":`, `{"resolution":{"enum":["480p","720p"]},"video_count":`, 1)
	if supplierVideoCost(row, 1).Amount != 3800000 {
		t.Fatal("non-billing resolution enum")
	}
	for _, change := range []func(*ohlaoPlazaRow){
		func(input *ohlaoPlazaRow) { input.BillingExpr += " + 1" },
		func(input *ohlaoPlazaRow) { input.RawJSON = strings.ReplaceAll(input.RawJSON, "条", "次") },
		func(input *ohlaoPlazaRow) { input.ModelName = "alias" },
		func(input *ohlaoPlazaRow) { input.ChannelName = "other" },
		func(input *ohlaoPlazaRow) { input.BillingKind = "token" },
		func(input *ohlaoPlazaRow) { input.ModelPrice = 1 },
		func(input *ohlaoPlazaRow) { input.RawJSON = "" },
	} {
		invalid := row
		change(&invalid)
		if supplierVideoCost(invalid, 1).Amount != 0 {
			t.Fatal(invalid)
		}
	}
}

func TestSupplierCostAdoption(t *testing.T) {
	row := supplierCostFixture(true)
	quote := supplierVideoCost(row, 1)
	line := supplierLine{Model: row.ModelName}
	tier := model.ChannelModelPriceTier{ID: "tier", ProviderModelKey: row.ModelName, Enabled: true, BillingMode: quote.Mode, UpdatedAt: time.Now(), CostPricing: model.CreditCostPricing{Configured: true, UnitPriceMicrocredits: quote.Amount}}
	item := model.ChannelModel{ID: "line", Capability: "video", BillingMode: quote.Mode, PriceTiers: []model.ChannelModelPriceTier{tier}}
	bindings := map[string]supplierCostBinding{}
	for _, test := range []struct {
		allow  string
		amount int64
		bound  bool
	}{
		{"", quote.Amount, false}, {"other", quote.Amount, false}, {"tier", 1, false}, {"tier", quote.Amount, true},
	} {
		t.Setenv("OHLAO_COST_ADOPT_TIER_IDS", test.allow)
		item.PriceTiers[0].CostPricing.UnitPriceMicrocredits = test.amount
		changed, err := syncSupplierCost(nil, bindings, "ops", line, item, time.Now(), quote)
		if changed || err != nil || (len(bindings) == 1) != test.bound {
			t.Fatal(test, err)
		}
	}
}

func TestSupplierCostSync(t *testing.T) {
	for _, enabled := range []bool{true, false} {
		t.Run(fmt.Sprintf("enabled=%t", enabled), func(t *testing.T) { testSupplierCostSync(t, enabled) })
	}
}

func testSupplierCostSync(t *testing.T, enabled bool) {
	const source = "https://ops.test"
	t.Setenv("OHLAO_BASE_URL", source)
	t.Setenv("OHLAO_COST_ADOPT_TIER_IDS", "other, tier")
	db, err := gorm.Open(sqlite.Dialector{DriverName: "sqlite", DSN: ":memory:"}, &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	defer sqlDB.Close()
	row := supplierCostFixture(true)
	site := model.ChannelWebsite{ID: "site", Scope: model.ChannelScopeSystem, Name: row.ChannelName, BaseURL: "https://www.v6k.top"}
	channel := model.ModelChannel{ID: "channel", Scope: site.Scope, WebsiteID: site.ID, BaseURL: site.BaseURL, Name: row.GroupName, Enabled: true}
	item := model.ChannelModel{ID: "line", ChannelID: channel.ID, ModelKey: "local", ProviderModelKey: row.ModelName, Capability: "video", BillingMode: "per_second", Enabled: true, PriceVersion: 8}
	tier := model.ChannelModelPriceTier{ID: "tier", ChannelModelID: item.ID, ProviderModelKey: item.ProviderModelKey, BillingMode: item.BillingMode, Enabled: true, UnitPriceMicrocredits: 999999, PriceVersion: 7}
	item.Enabled, tier.Enabled = enabled, enabled
	if err := db.AutoMigrate(&model.SupplierSnapshot{}, &site, &channel, &item, &tier); err != nil {
		t.Fatal(err)
	}
	for _, entry := range []any{&site, &channel, &item, &tier} {
		if err := db.Create(entry).Error; err != nil {
			t.Fatal(err)
		}
	}
	service := &Service{repo: repository.New(db)}
	start := time.Now().UTC().Add(-time.Hour)
	ctx := context.Background()
	step := 0
	sync := func(id string, minute int, ratio float64, want int64, rollback bool) {
		t.Helper()
		step++
		plaza := SupplierPlazaModel{channelID: row.ChannelID, siteURL: row.SiteURL, ChannelName: site.Name, GroupName: channel.Name, ModelName: item.ProviderModelKey, fetchedAt: start.Add(time.Duration(minute) * time.Minute).Format(time.RFC3339Nano), cost: supplierVideoCost(row, ratio)}
		snap := &SupplierSnapshot{Source: SupplierSourceOHLao, BaseURL: source, CapturedAt: start.Add(30*time.Minute + time.Duration(step)*time.Second), Channels: []SupplierChannelSnapshot{{ExternalID: row.ChannelID, SiteURL: row.SiteURL, Name: site.Name, HealthLevel: "healthy"}}, ModelPlazaCount: 1, ModelPlaza: []SupplierPlazaModel{plaza}}
		err := service.saveSupplierSync(ctx, id, snap)
		if (err != nil) != rollback {
			t.Fatalf("%s: %v", id, err)
		}
		got, err := service.repo.ChannelModelByID(channel.ID, item.ID)
		if err != nil || got.Enabled != enabled || got.PriceVersion != 8 || len(got.PriceTiers) != 1 {
			t.Fatal(id, err)
		}
		saved := got.PriceTiers[0]
		if !saved.CostPricing.Configured || saved.CostPricing.UnitPriceMicrocredits != want || saved.PriceVersion != 7 || saved.UnitPriceMicrocredits != 999999 || saved.Enabled != enabled {
			t.Fatalf("%s: %+v", id, saved)
		}
	}
	sync("initial", 1, 1, 300000, false)
	row.ID++
	sync("replay", 1, 2, 300000, false)
	t.Setenv("OHLAO_COST_ADOPT_TIER_IDS", "")
	sync("revoked", 2, 2, 300000, false)
	t.Setenv("OHLAO_COST_ADOPT_TIER_IDS", "tier")
	sync("initial", 2, 2, 300000, true)
	sync("update", 2, 2, 600000, false)
	record, err := service.repo.LatestSupplierSnapshot("ohlao_catalog")
	var catalog supplierCatalog
	if err != nil || record == nil || json.Unmarshal([]byte(record.PayloadJSON), &catalog) != nil || catalog.Costs[tier.ID].Quote.RowID != row.ID || len(catalog.Costs) != 1 || (len(catalog.Observations) == 1) != enabled {
		t.Fatal("unexpected cost binding or delisting observation", err)
	}
	if err := db.Model(&tier).Update("cost_unit_price_microcredits", 123).Error; err != nil {
		t.Fatal(err)
	}
	sync("manual", 3, 3, 123, false)
	if service.routeCatalogVersion != 2 {
		t.Fatal(service.routeCatalogVersion)
	}
}
