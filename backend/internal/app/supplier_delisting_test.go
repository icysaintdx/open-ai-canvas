package app

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	_ "modernc.org/sqlite"
	"yingce/backend/internal/model"
	"yingce/backend/internal/repository"
)

func TestSupplierExactAliases(t *testing.T) {
	now := time.Now()
	for _, test := range []struct {
		name, local, upstream string
		ok                    bool
	}{
		{"zenveo", "https://www.v6k.top", "https://zenveo.vip", true},
		{"newtoken", "https://api.newtoken.club", "https://newtoken.club", true},
		{"other", "https://www.v6k.top", "https://zenveo.vip", false},
		{"zenveo", "https://api.newtoken.club", "https://newtoken.club", false},
		{"zenveo", "http://www.v6k.top", "https://zenveo.vip", false},
		{"zenveo", "https://www.v6k.top", "http://zenveo.vip", false},
		{"newtoken", "https://api.newtoken.club:8443", "https://newtoken.club", false},
		{"newtoken", "https://api.newtoken.club.evil.test", "https://newtoken.club", false},
		{"other", "https://example.org", "https://example.org", true},
	} {
		site := model.ChannelWebsite{Name: test.name, BaseURL: test.local}
		row := SupplierPlazaModel{channelID: 2, siteURL: test.upstream, ChannelName: test.name, GroupName: "A", ModelName: "M", fetchedAt: now.Format(time.RFC3339Nano)}
		snap := SupplierSnapshot{CapturedAt: now, Channels: []SupplierChannelSnapshot{{ExternalID: 2, Name: test.name, SiteURL: test.upstream, HealthLevel: "healthy"}}, ModelPlaza: []SupplierPlazaModel{row}}
		if (exactSupplierGroup(&snap, site, "A") != nil) != test.ok {
			t.Errorf("alias %+v", test)
		}
		if !test.ok {
			continue
		}
		if exactSupplierGroup(&snap, site, "a") != nil {
			t.Fatal("wrong group")
		}
		for _, stamp := range []string{"", now.Add(-3 * time.Hour).Format(time.RFC3339Nano), now.Add(time.Minute).Format(time.RFC3339Nano)} {
			snap.ModelPlaza[0].fetchedAt = stamp
			if exactSupplierGroup(&snap, site, "A") != nil {
				t.Fatal(stamp)
			}
		}
		snap.ModelPlaza = []SupplierPlazaModel{row, row}
		if exactSupplierGroup(&snap, site, "A") != nil {
			t.Fatal("duplicate")
		}
		snap.ModelPlaza = []SupplierPlazaModel{row}
		snap.Channels[0].HealthLevel = "warning"
		if exactSupplierGroup(&snap, site, "A") != nil {
			t.Fatal("unhealthy")
		}
	}
}

func TestSupplierIncompletePlaza(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		fmt.Fprint(writer, `{"data":{"total":2,"items":[{"ModelName":"other"}]}}`)
	}))
	defer server.Close()
	if _, err := fetchOHLaoModelPlaza(context.Background(), server.URL, "test"); err == nil {
		t.Fatal("accepted partial catalog")
	}
}

func TestSupplierDelisting(t *testing.T) {
	const source = "https://ops.test"
	t.Setenv("OHLAO_BASE_URL", source)
	db, err := gorm.Open(sqlite.Dialector{DriverName: "sqlite", DSN: ":memory:"}, &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	defer sqlDB.Close()
	site := model.ChannelWebsite{ID: "site", Scope: model.ChannelScopeSystem, Name: "newtoken", BaseURL: "https://api.newtoken.club"}
	channel := model.ModelChannel{ID: "channel", WebsiteID: site.ID, Name: "A", Enabled: true, BaseURL: site.BaseURL, Scope: model.ChannelScopeSystem}
	item := model.ChannelModel{ID: "line", ChannelID: channel.ID, ModelKey: "local", ProviderModelKey: "M", Enabled: true, PriceVersion: 9}
	tier := model.ChannelModelPriceTier{ID: "tier", ChannelModelID: item.ID, UnitPriceMicrocredits: 1234, Enabled: true}
	other := model.ChannelModel{ID: "other", ChannelID: channel.ID, ModelKey: "M", ProviderModelKey: "m", Enabled: true}
	if err := db.AutoMigrate(&model.SupplierSnapshot{}, &site, &channel, &item, &tier); err != nil {
		t.Fatal(err)
	}
	for _, entry := range []any{&site, &channel, &item, &other, &tier} {
		if err := db.Create(entry).Error; err != nil {
			t.Fatal(err)
		}
	}
	service := &Service{repo: repository.New(db)}
	ctx := context.Background()
	start := time.Now().UTC().Add(-time.Hour)
	step := 0
	sync := func(id string, minute int, present, enabled, rollback bool) {
		t.Helper()
		step++
		row := SupplierPlazaModel{channelID: 2, siteURL: "https://newtoken.club", ChannelName: site.Name, GroupName: "A", ModelName: "other", fetchedAt: start.Add(time.Duration(minute) * time.Minute).Format(time.RFC3339Nano)}
		target := row
		target.ModelName = "M"
		if !present {
			target.GroupName = "B"
		}
		snap := &SupplierSnapshot{CapturedAt: start.Add(30*time.Minute + time.Duration(step)*time.Second), Source: SupplierSourceOHLao, BaseURL: source, Channels: []SupplierChannelSnapshot{{ExternalID: 2, Name: site.Name, SiteURL: row.siteURL, HealthLevel: "healthy"}}, ModelPlaza: []SupplierPlazaModel{row, target}, ModelPlazaCount: 2}
		err := service.saveSupplierSync(ctx, id, snap)
		if (err != nil) != rollback {
			t.Fatalf("%s: %v", id, err)
		}
		got, err := service.repo.ChannelModelByID(channel.ID, item.ID)
		if err != nil || got.Enabled != enabled || got.PriceVersion != 9 || len(got.PriceTiers) != 1 || got.PriceTiers[0].UnitPriceMicrocredits != 1234 {
			t.Fatalf("%s: %+v %v", id, got, err)
		}
		if enabled && service.routeCatalogVersion != 0 {
			t.Fatal("premature invalidation")
		}
	}
	sync("seen", 1, true, true, false)
	sync("missing", 2, false, true, false)
	sync("repeat", 2, false, true, false)
	sync("recovered", 3, true, true, false)
	sync("again", 4, false, true, false)
	sync("seen", 5, false, true, true)
	sync("confirmed", 5, false, false, false)
	history, err := service.ListSupplierSnapshots(ctx, 10)
	if err != nil || len(history) != 6 || len(history[0].DelistingAlerts) != 1 || history[0].DelistingAlerts[0].ChannelModelID != item.ID || service.routeCatalogVersion != 1 {
		t.Fatalf("history %+v %v", history, err)
	}
	sync("returned", 6, true, false, false)
	remaining, err := service.repo.ChannelModelByID(channel.ID, other.ID)
	if err != nil || !remaining.Enabled {
		t.Fatal("changed unrelated model", err)
	}
}
