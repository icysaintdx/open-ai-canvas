package app

import (
	"encoding/json"
	"fmt"
	"maps"
	"strings"
)

func applyISaintPricing(item *SupplierPlazaModel, row ohlaoPlazaRow) {
	if itemNameKey(item.ChannelName) != "isaint" {
		return
	}
	var raw struct {
		Group struct {
			Rate float64 `json:"rate_multiplier"`
		} `json:"group"`
	}
	var official struct {
		Input  float64 `json:"input_price"`
		Output float64 `json:"output_price"`
	}
	_ = json.Unmarshal([]byte(row.RawJSON), &raw)
	item.GroupRatio = raw.Group.Rate
	if strings.EqualFold(item.BillingMode, "per_request") {
		if item.PerRequestPrice > 0 {
			item.DirectPrice = fmt.Sprintf("$%.4f / 请求", item.PerRequestPrice)
		}
		return
	}
	if !strings.EqualFold(item.BillingMode, "token") {
		return
	}
	item.InputPrice, item.OutputPrice = 0, 0
	item.DirectPrice = "官方价或分组倍率缺失"
	if raw.Group.Rate <= 0 || json.Unmarshal([]byte(row.OfficialJSON), &official) != nil || official.Input <= 0 || official.Output <= 0 {
		return
	}
	item.InputPrice = official.Input * raw.Group.Rate
	item.OutputPrice = official.Output * raw.Group.Rate
	item.DirectPrice = fmt.Sprintf("输入 $%.4f / 输出 $%.4f 每百万（官方价 × %g）", item.InputPrice*1e6, item.OutputPrice*1e6, raw.Group.Rate)
}

func carrySupplierBaseline(current, previous *SupplierSnapshot) {
	if previous == nil || previous.BaseURL != current.BaseURL {
		return
	}
	base, stamp := previous.ModelPlaza, previous.ModelPlazaSyncedAt
	if len(base) == 0 || maps.Equal(catalogCounts(base), catalogCounts(current.ModelPlaza)) {
		base, stamp = previous.PreviousModelPlaza, previous.PreviousModelPlazaSyncedAt
	}
	current.PreviousModelPlaza = base
	current.PreviousModelPlazaSyncedAt = stamp
}

func catalogCounts(rows []SupplierPlazaModel) map[SupplierPlazaModel]int {
	counts := make(map[SupplierPlazaModel]int, len(rows))
	for _, row := range rows {
		row.channelID, row.siteURL, row.fetchedAt = 0, "", ""
		row.cost = supplierCostQuote{}
		counts[row]++
	}
	return counts
}
