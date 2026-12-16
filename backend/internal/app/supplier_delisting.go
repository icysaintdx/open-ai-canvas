package app

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/url"
	"os"
	"strings"
	"time"

	"yingce/backend/internal/model"
	"yingce/backend/internal/repository"
)

const supplierFreshness = 2 * time.Hour

type SupplierDelistingAlert struct {
	ChannelModelID string    `json:"channelModelId"`
	Site           string    `json:"site"`
	Group          string    `json:"group"`
	Model          string    `json:"model"`
	FirstMissingAt time.Time `json:"firstMissingAt"`
	ConfirmedAt    time.Time `json:"confirmedAt"`
}

type supplierLine struct {
	ExternalID                                    uint
	Site, URL, WebsiteID, ChannelID, Group, Model string
	WebsiteVersion, ChannelVersion, ModelVersion  int64
}

type supplierObservation struct {
	Line      supplierLine
	FetchedAt time.Time
	Missing   bool
}

type supplierCatalog struct {
	SupplierSnapshot
	Observations map[string]supplierObservation `json:"observations,omitempty"`
	Costs        map[string]supplierCostBinding `json:"costs,omitempty"`
}

func (s *Service) saveSupplierSync(ctx context.Context, id string, snapshot *SupplierSnapshot) error {
	const key = "ohlao_catalog"
	costsChanged := false
	err := s.repo.WithContext(ctx).Transaction(func(repo *repository.Repository) error {
		record, err := repo.LockSupplierCatalog(key)
		if err != nil {
			return err
		}
		var previous supplierCatalog
		if record != nil {
			if !snapshot.CapturedAt.After(record.CapturedAt) {
				return repository.ErrTaskStateConflict
			}
			if err := json.Unmarshal([]byte(record.PayloadJSON), &previous); err != nil {
				return err
			}
			carrySupplierBaseline(snapshot, &previous.SupplierSnapshot)
		}
		if previous.BaseURL != snapshot.BaseURL {
			previous.Observations = nil
		}
		if previous.Costs == nil {
			previous.Costs = make(map[string]supplierCostBinding)
		}
		observations, err := reconcileSupplierLines(repo, snapshot, previous, &costsChanged)
		if err != nil {
			return err
		}
		full, err := json.Marshal(supplierCatalog{SupplierSnapshot: *snapshot, Observations: observations, Costs: previous.Costs})
		if err != nil {
			return err
		}
		compact := *snapshot
		compact.ModelPlaza, compact.PreviousModelPlaza = nil, nil
		payload, err := json.Marshal(compact)
		if err != nil {
			return err
		}
		return repo.SaveSupplierCatalog(
			&model.SupplierSnapshot{ID: id, Source: SupplierSourceOHLao, CapturedAt: snapshot.CapturedAt, ChannelCount: snapshot.ChannelCount, PayloadJSON: string(payload)},
			&model.SupplierSnapshot{ID: key, Source: key, CapturedAt: snapshot.CapturedAt, PayloadJSON: string(full)},
		)
	})
	if err == nil && (costsChanged || len(snapshot.DelistingAlerts) > 0) {
		s.invalidateRouteCatalog()
		for _, alert := range snapshot.DelistingAlerts {
			slog.Warn("OPS 确认上游模型下架，已停用线路", "alert", alert)
		}
	}
	return err
}

type supplierGroup struct {
	externalID uint
	fetched    time.Time
	models     map[string]bool
	costs      map[string]supplierCostQuote
}

func exactSupplierGroup(snapshot *SupplierSnapshot, website model.ChannelWebsite, group string) *supplierGroup {
	address := strings.TrimSuffix(model.CanonicalWebsiteURL(website.BaseURL), "/")
	parsed, err := url.Parse(address)
	if err != nil || parsed.Host == "" || parsed.User != nil || parsed.Scheme != "https" || parsed.Port() != "" || parsed.RawQuery != "" || parsed.Fragment != "" || website.Name == "" || group == "" {
		return nil
	}
	switch {
	case website.Name == "zenveo" && address == "https://www.v6k.top":
		address = "https://zenveo.vip"
	case website.Name == "newtoken" && address == "https://api.newtoken.club":
		address = "https://newtoken.club"
	}
	result := &supplierGroup{models: map[string]bool{}, costs: map[string]supplierCostQuote{}}
	for _, site := range snapshot.Channels {
		siteAddress := strings.TrimSuffix(model.CanonicalWebsiteURL(site.SiteURL), "/")
		if site.Name != website.Name && siteAddress != address {
			continue
		}
		if result.externalID != 0 || site.ExternalID == 0 || site.Name != website.Name || siteAddress != address || site.HealthLevel != "healthy" || site.LastError != "" {
			return nil
		}
		result.externalID = site.ExternalID
	}
	if result.externalID == 0 {
		return nil
	}
	for _, row := range snapshot.ModelPlaza {
		if row.channelID != result.externalID && row.ChannelName != website.Name {
			continue
		}
		if row.channelID != result.externalID || row.ChannelName != website.Name || strings.TrimSuffix(model.CanonicalWebsiteURL(row.siteURL), "/") != address || row.GroupName == "" || row.ModelName == "" {
			return nil
		}
		fetched, err := time.Parse(time.RFC3339Nano, row.fetchedAt)
		if err != nil || fetched.After(snapshot.CapturedAt) || snapshot.CapturedAt.Sub(fetched) > supplierFreshness || (!result.fetched.IsZero() && !result.fetched.Equal(fetched)) {
			return nil
		}
		result.fetched = fetched
		if row.GroupName == group {
			if result.models[row.ModelName] {
				return nil
			}
			result.models[row.ModelName] = true
			if row.cost.Amount > 0 || row.cost.ByResolution != nil {
				result.costs[row.ModelName] = row.cost
			}
		}
	}
	if len(result.models) == 0 && (result.fetched.IsZero() || !managedVideoGroup(website.Name, group)) {
		return nil
	}
	return result
}

func reconcileSupplierLines(repo *repository.Repository, snapshot *SupplierSnapshot, previous supplierCatalog, costsChanged *bool) (map[string]supplierObservation, error) {
	trusted := strings.TrimRight(strings.TrimSpace(os.Getenv("OHLAO_BASE_URL")), "/")
	if trusted == "" || trusted != snapshot.BaseURL || len(snapshot.ModelPlaza) == 0 || snapshot.ModelPlazaCount != len(snapshot.ModelPlaza) {
		return nil, nil
	}
	sites, err := repo.ChannelWebsites()
	if err != nil {
		return nil, err
	}
	websites := map[string]model.ChannelWebsite{}
	for _, site := range sites {
		websites[site.ID] = site
	}
	channels, err := repo.SystemChannels(false)
	if err != nil {
		return nil, err
	}
	next := map[string]supplierObservation{}
	for _, channel := range channels {
		website, ok := websites[channel.WebsiteID]
		if !ok || model.CanonicalWebsiteURL(channel.BaseURL) != model.CanonicalWebsiteURL(website.BaseURL) {
			continue
		}
		group := exactSupplierGroup(snapshot, website, channel.Name)
		if group == nil {
			continue
		}
		items, err := repo.ChannelModels(channel.ID, len(group.costs) > 0)
		if err != nil {
			return nil, err
		}
		for _, item := range items {
			if !singleSupplierKey(item) {
				continue
			}
			line := supplierLine{
				ExternalID: group.externalID, Site: website.Name, URL: website.BaseURL, WebsiteID: website.ID,
				ChannelID: channel.ID, Group: channel.Name, Model: item.ProviderModelKey,
				WebsiteVersion: website.UpdatedAt.UnixNano(), ChannelVersion: channel.UpdatedAt.UnixNano(), ModelVersion: item.UpdatedAt.UnixNano(),
			}
			old := previous.Observations[item.ID]
			missing := !group.models[line.Model]
			if old.Line == line && group.fetched.Before(old.FetchedAt) {
				continue
			}
			if quote, ok := group.costs[line.Model]; ok {
				changed, err := syncSupplierCost(repo, previous.Costs, snapshot.BaseURL, line, item, group.fetched, quote)
				if err != nil {
					return nil, err
				}
				*costsChanged = *costsChanged || changed
			}
			if !item.Enabled {
				continue
			}
			if missing && (old.Line != line || snapshot.CapturedAt.Sub(old.FetchedAt) > supplierFreshness) {
				continue
			}
			if missing && group.fetched.Equal(old.FetchedAt) && !old.Missing {
				continue
			}
			if !missing || !old.Missing || group.fetched.Equal(old.FetchedAt) {
				next[item.ID] = supplierObservation{line, group.fetched, missing}
				continue
			}
			if err := lockSupplierLine(repo, line, item.ID, true); err != nil {
				return nil, err
			}
			if err := repo.SetChannelModelEnabled(line.ChannelID, item.ID, false); err != nil {
				return nil, err
			}
			snapshot.DelistingAlerts = append(snapshot.DelistingAlerts, SupplierDelistingAlert{item.ID, line.Site, line.Group, line.Model, old.FetchedAt, group.fetched})
		}
	}
	return next, nil
}

func singleSupplierKey(item model.ChannelModel) bool {
	if strings.TrimSpace(item.ProviderModelKey) == "" {
		return false
	}
	for _, tier := range item.PriceTiers {
		if tier.ProviderModelKey != "" && tier.ProviderModelKey != item.ProviderModelKey {
			return false
		}
	}
	return true
}

func lockSupplierLine(repo *repository.Repository, line supplierLine, id string, enabled bool) error {
	site, err := repo.LockChannelWebsite(line.WebsiteID)
	if err != nil {
		return err
	}
	if err := repo.LockSystemChannelConfiguration([]string{line.ChannelID}); err != nil {
		return err
	}
	channel, err := repo.SystemChannel(line.ChannelID)
	if err != nil {
		return err
	}
	item, err := repo.ChannelModelByID(line.ChannelID, id)
	if err != nil {
		return err
	}
	if site.UpdatedAt.UnixNano() != line.WebsiteVersion || channel.UpdatedAt.UnixNano() != line.ChannelVersion || item.UpdatedAt.UnixNano() != line.ModelVersion || !channel.Enabled || item.Enabled != enabled || !singleSupplierKey(*item) || item.ProviderModelKey != line.Model {
		return repository.ErrTaskStateConflict
	}
	return nil
}
