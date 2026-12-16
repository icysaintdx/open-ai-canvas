package app

import (
	"errors"
	"testing"
	"time"

	"yingce/backend/internal/model"
)

func setCatalogModeForTest(t *testing.T, svc *Service, mode string) {
	t.Helper()
	if _, err := svc.UpdateModelCatalogDisplayMode(&model.User{ID: "admin", Role: model.UserRoleAdmin}, mode); err != nil {
		t.Fatal(err)
	}
}

func TestVideoPreviewIsSeparateFromBookableModels(t *testing.T) {
	svc, db, _, _ := creationTestService(t)
	setCatalogModeForTest(t, svc, ModelCatalogDisplayModeProduct)
	for _, code := range []string{"preview-video-flash", "private-draft"} {
		item := model.LogicalModel{ID: code, Code: code, Name: "Flash", OptionName: code, Capability: "video", Icon: "ByteDance"}
		if err := db.Create(&item).Error; err != nil {
			t.Fatal(err)
		}
		if err := db.Model(&item).Update("enabled", false).Error; err != nil {
			t.Fatal(err)
		}
	}
	catalog, err := svc.ModelCatalogForGuest()
	if err != nil || len(catalog.UnavailableVideoOptions) != 1 || catalog.UnavailableVideoOptions[0].OptionName != "preview-video-flash" || len(catalog.Models) != 0 {
		t.Fatalf("preview catalog: %+v, %v", catalog, err)
	}
	restricted := &userGroupAccess{group: &resolvedUserGroup{}}
	if options := svc.videoPreviewOptions(restricted, nil); len(options) != 0 {
		t.Fatalf("unexpected restricted preview: %+v", options)
	}
	filtered, err := svc.ModelCatalog(testGroupAccess(svc), &ModelRequestIntent{Capability: "video"})
	if err != nil || len(filtered.UnavailableVideoOptions) != 0 {
		t.Fatalf("intent returned previews: %+v, %v", filtered, err)
	}
}

func TestModelCatalogChannelIgnoresLegacyFrontendFlag(t *testing.T) {
	svc, db, _, _ := creationTestService(t)
	product := seedAgentLogicalImageModel(t, svc, db)
	catalog, err := svc.ModelCatalog(testGroupAccess(svc), nil)
	if err != nil {
		t.Fatal(err)
	}
	if catalog.DisplayMode != ModelCatalogDisplayModeChannel || len(catalog.Models) != 0 {
		t.Fatalf("legacy flag exposed products: %#v", catalog.Models)
	}
	var stale *ModelError
	if _, err := svc.QuoteCatalogProduct("user", product.ID, ModelRequestIntent{Capability: "image"}); !errors.As(err, &stale) || stale.ErrorCode != ErrCodeModelCatalogMismatch {
		t.Fatalf("expected stale product rejection, got %v", err)
	}
	var mismatch *ModelError
	if _, err := svc.CreateTask("user", CreateTaskRequest{
		Type: "canvas_image", LogicalModelID: product.ID, Prompt: "test",
		Input: map[string]any{"mode": "image", "prompt": "test", "config": map[string]any{}},
	}); !errors.As(err, &mismatch) || mismatch.ErrorCode != ErrCodeModelCatalogMismatch {
		t.Fatalf("expected channel mode mismatch, got %v", err)
	}
	for _, channel := range catalog.Channels {
		for _, item := range channel.Models {
			if item.ID == "agent-image-cm" && item.CoveredByLogicalModelID == "" {
				return
			}
		}
	}
	t.Fatal("channel mode hid the original SKU")
}

func TestModelCatalogProductRoutesWithoutLegacyFrontendFlag(t *testing.T) {
	svc, db, _, _ := creationTestService(t)
	product := seedAgentLogicalImageModel(t, svc, db)
	if err := db.Model(&model.SystemSetting{}).Where("key = ?", featureAvailabilitySettingKey).Update("value_json", `{"frontendModelsEnabled":false}`).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&model.SystemSetting{Key: ModelCatalogDisplayModeKey, ValueJSON: `{"mode":"product"}`}).Error; err != nil {
		t.Fatal(err)
	}
	catalog, err := svc.ModelCatalog(testGroupAccess(svc), nil)
	if err != nil {
		t.Fatal(err)
	}
	if catalog.DisplayMode != ModelCatalogDisplayModeProduct || len(catalog.Models) != 1 || catalog.Models[0].ID != product.ID || !catalog.Models[0].Available {
		t.Fatalf("missing available product: %#v", catalog.Models)
	}
	quote, err := svc.QuoteChannelModel("user", ChannelModelQuoteRequest{ChannelID: "channel", ModelKey: "text-test", Intent: ModelRequestIntent{Capability: "text"}})
	if err != nil || quote == nil || quote.AmountMicrocredits != 100 {
		t.Fatalf("uncovered channel quote: %#v, %v", quote, err)
	}
	options := map[string]any{"imageResolution": "1k", "quality": "medium"}
	intent := ModelRequestIntent{Capability: "image", Options: options}
	var mismatch *ModelError
	if _, err := svc.QuoteChannelModel("user", ChannelModelQuoteRequest{ChannelID: "agent-image-channel", ModelKey: "gpt-image-2.5-sunburst", Intent: intent}); !errors.As(err, &mismatch) || mismatch.ErrorCode != ErrCodeModelCatalogMismatch {
		t.Fatalf("expected covered SKU mismatch, got %v", err)
	}
	quote, err = svc.QuoteCatalogProduct("user", product.ID, intent)
	if err != nil || quote == nil || quote.AmountMicrocredits != 100 {
		t.Fatalf("product quote: %#v, %v", quote, err)
	}
	task, err := svc.CreateTask("user", CreateTaskRequest{
		Type: "canvas_image", LogicalModelID: product.ID, Prompt: "test",
		Input: map[string]any{"mode": "image", "prompt": "test", "config": map[string]any{}, "capabilityOptions": options},
	})
	if err != nil {
		t.Fatal(err)
	}
	if task.LogicalModelID != product.ID || task.RouteID != "" || task.ChannelModelID != "" {
		t.Fatal("unexpected public task routing fields")
	}
	var stored model.Task
	if err := db.First(&stored, "id = ?", task.ID).Error; err != nil {
		t.Fatal(err)
	}
	if stored.LogicalModelID != product.ID || stored.RouteID != "agent-sunburst-route" || stored.ChannelModelID != "agent-image-cm" {
		t.Fatalf("unexpected route: %s/%s/%s", stored.LogicalModelID, stored.RouteID, stored.ChannelModelID)
	}
}

func TestModelCatalogUnavailableProductKeepsDirectQuote(t *testing.T) {
	svc, db, _, _ := creationTestService(t)
	seedAgentLogicalImageModel(t, svc, db)
	if err := db.Create(&model.SystemSetting{Key: ModelCatalogDisplayModeKey, ValueJSON: `{"mode":"product"}`}).Error; err != nil {
		t.Fatal(err)
	}
	svc.routeHealthMu.Lock()
	svc.routeHealthBlocked = map[string]time.Time{"route:agent-sunburst-route": time.Now().Add(time.Minute)}
	svc.routeHealthMu.Unlock()
	catalog, err := svc.ModelCatalog(testGroupAccess(svc), nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(catalog.Models) != 1 || catalog.Models[0].Available {
		t.Fatalf("expected unavailable product: %#v", catalog.Models)
	}
	for _, channel := range catalog.Channels {
		for _, item := range channel.Models {
			if item.CoveredByLogicalModelID != "" {
				t.Fatalf("unavailable product claimed %s", item.ID)
			}
		}
	}
	intent := ModelRequestIntent{Capability: "image", Options: map[string]any{"imageResolution": "1k", "quality": "medium"}}
	quote, err := svc.QuoteChannelModel("user", ChannelModelQuoteRequest{ChannelID: "agent-image-channel", ModelKey: "gpt-image-2.5-sunburst", Intent: intent})
	if err != nil || quote == nil || quote.AmountMicrocredits != 100 {
		t.Fatalf("unavailable product blocked direct quote: %#v, %v", quote, err)
	}
}
