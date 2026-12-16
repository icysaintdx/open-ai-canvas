package app

import (
	"encoding/json"
	"math"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"yingce/backend/internal/model"
	"yingce/backend/internal/repository"
)

var supplierVideoExpr = regexp.MustCompile(`^tier\("base",\s*u\("(video_seconds|video_count)"\)\s*\*\s*([0-9]+(?:\.[0-9]+)?)\)$`)

type supplierCostQuote struct {
	RowID            uint
	Mode, Expression string
	GroupRatio       float64
	Amount           int64
}

type supplierCostBinding struct {
	Source, ModelID string
	Line            supplierLine
	Quote           supplierCostQuote
	FetchedAt       time.Time
	TierVersion     int64
}

func supplierVideoCost(row ohlaoPlazaRow, ratio float64) supplierCostQuote {
	if row.ID == 0 || row.ChannelName != "zenveo" || row.SiteURL != "https://zenveo.vip" || row.GroupName != "default" || row.Category != "video" || row.BillingMode != "tiered_expr" || ratio <= 0 || row.ModelPrice != 0 || row.PerRequestPrice != 0 || row.InputPrice != 0 || row.OutputPrice != 0 {
		return supplierCostQuote{}
	}
	parts := supplierVideoExpr.FindStringSubmatch(row.BillingExpr)
	if parts == nil {
		return supplierCostQuote{}
	}
	var raw struct {
		Name      string   `json:"model_name"`
		Mode      string   `json:"billing_mode"`
		Expr      string   `json:"billing_expr"`
		Category  string   `json:"display_category"`
		Groups    []string `json:"enable_groups"`
		Alternate any      `json:"doubao_video_output_pricing"`
		Schema    map[string]struct {
			Enum  []string `json:"enum"`
			Type  string   `json:"type"`
			Unit  string   `json:"unit"`
			Label struct {
				Zh string `json:"zh"`
			} `json:"unitLabel"`
		} `json:"billing_usage_schema"`
	}
	if json.Unmarshal([]byte(row.RawJSON), &raw) != nil || raw.Name != row.ModelName || raw.Name != strings.TrimSpace(raw.Name) || raw.Mode != row.BillingMode || raw.Expr != row.BillingExpr || raw.Category != row.Category || !slices.Contains(raw.Groups, row.GroupName) || raw.Alternate != nil {
		return supplierCostQuote{}
	}
	if resolution, ok := raw.Schema["resolution"]; ok && len(resolution.Enum) > 0 && resolution.Type == "" && resolution.Unit == "" {
		delete(raw.Schema, "resolution")
	}
	if len(raw.Schema) != 1 {
		return supplierCostQuote{}
	}
	usage := raw.Schema[parts[1]]
	if usage.Type != "number" {
		return supplierCostQuote{}
	}
	var mode string
	switch {
	case parts[1] == "video_seconds" && row.BillingKind == "per_second" && usage.Unit == "second" && (usage.Label.Zh == "" || usage.Label.Zh == "秒"):
		mode = "per_second"
	case parts[1] == "video_count" && row.BillingKind == "per_request" && usage.Unit == "count" && usage.Label.Zh == "条":
		mode = "fixed_request"
	default:
		return supplierCostQuote{}
	}
	coefficient, err := strconv.ParseFloat(parts[2], 64)
	amount := math.Round(coefficient * ohlaoCNYPerUSD * ratio * 1_000_000)
	if err != nil || math.IsNaN(amount) || amount < 1 || amount > 1_000_000_000_000 {
		return supplierCostQuote{}
	}
	return supplierCostQuote{row.ID, mode, row.BillingExpr, ratio, int64(amount)}
}

func syncSupplierCost(repo *repository.Repository, bindings map[string]supplierCostBinding, source string, line supplierLine, item model.ChannelModel, fetched time.Time, quote supplierCostQuote) (bool, error) {
	if item.Capability != "video" || item.ReferenceVideoBilling || item.BillingMode != quote.Mode || len(item.PriceTiers) != 1 {
		return false, nil
	}
	tier := item.PriceTiers[0]
	if tier.ID == "" || tier.BillingMode != quote.Mode || tier.VideoSeconds != 0 || tier.ProviderModelKey != line.Model || tier.UpdatedAt.IsZero() {
		return false, nil
	}
	current := tier.CostPricing
	allowed := strings.Split(os.Getenv("OHLAO_COST_ADOPT_TIER_IDS"), ",")
	if !slices.ContainsFunc(allowed, func(id string) bool { return strings.TrimSpace(id) == tier.ID }) {
		return false, nil
	}
	binding, tracked := bindings[tier.ID]
	version := tier.UpdatedAt.UnixMicro()
	if tracked {
		expected := model.CreditCostPricing{Configured: true, UnitPriceMicrocredits: binding.Quote.Amount}
		if binding.Source != source || binding.Line != line || binding.ModelID != item.ID || binding.TierVersion != version || current != expected || !fetched.After(binding.FetchedAt) {
			return false, nil
		}
	} else if current != (model.CreditCostPricing{}) {
		if current != (model.CreditCostPricing{Configured: true, UnitPriceMicrocredits: quote.Amount}) {
			return false, nil
		}
	}
	changed := current.UnitPriceMicrocredits != quote.Amount
	if changed {
		if err := lockSupplierLine(repo, line, item.ID, item.Enabled); err != nil {
			return false, err
		}
		stamp := time.Now().UTC().Truncate(time.Microsecond)
		if err := repo.UpdateSupplierTierCost(tier, quote.Amount, stamp); err != nil {
			return false, err
		}
		version = stamp.UnixMicro()
	}
	bindings[tier.ID] = supplierCostBinding{source, item.ID, line, quote, fetched, version}
	return changed, nil
}
