package app

import (
	"encoding/json"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

func managedVideoGroup(site, group string) bool {
	return site == "zenveo" && group == "default" || site == "newtoken" && (group == "sd-官转3.5折无480p" || group == "sd-官转4.1折无480p-私")
}

var seedanceKey = regexp.MustCompile(`^doubao-seedance-(2-0(-fast|-mini)?|2-5(-flash)?)-[0-9]{6}$`)

func newTokenVideoCost(row ohlaoPlazaRow, ratio float64) supplierCostQuote {
	if row.ID == 0 || row.SiteURL != "https://newtoken.club" || !managedVideoGroup(row.ChannelName, row.GroupName) || !seedanceKey.MatchString(row.ModelName) || row.Category != "video" || row.BillingKind != "token" || row.BillingMode != "" || row.BillingExpr != "" || row.ModelPrice != 0 || row.PerRequestPrice != 0 || row.InputPrice != 0 || row.OutputPrice != 0 || row.ModelRatio <= 0 || ratio <= 0 || ratio > 1 {
		return supplierCostQuote{}
	}
	var raw struct {
		Name       string   `json:"model_name"`
		Groups     []string `json:"enable_groups"`
		Model      float64  `json:"model_ratio"`
		Completion float64  `json:"completion_ratio"`
		Price      float64  `json:"model_price"`
		Mode       string   `json:"billing_mode"`
		Expr       string   `json:"billing_expr"`
		Rates      []struct {
			Resolution string  `json:"resolution"`
			With       float64 `json:"with_video_ratio"`
			Without    float64 `json:"without_video_ratio"`
			HasWith    bool    `json:"with_video_configured"`
			HasWithout bool    `json:"without_video_configured"`
		} `json:"doubao_video_output_pricing"`
	}
	if json.Unmarshal([]byte(row.RawJSON), &raw) != nil || raw.Name != row.ModelName || !slices.Contains(raw.Groups, row.GroupName) || raw.Model != row.ModelRatio || raw.Completion != 1 || raw.Price != 0 || raw.Mode != "" || raw.Expr != "" {
		return supplierCostQuote{}
	}
	var quote supplierCostQuote
	for _, rate := range raw.Rates {
		if rate.Resolution != "720p" {
			continue
		}
		if quote.Amount != 0 || !rate.HasWith || !rate.HasWithout {
			return supplierCostQuote{}
		}
		base := row.ModelRatio * 2 * ratio * 1_000_000
		output, reference := math.Round(base*rate.Without), math.Round(base*rate.With)
		if output < 1 || reference < 1 || output > 1e12 || reference > 1e12 {
			return supplierCostQuote{}
		}
		usage, err := estimateArkVideoTokenUsage(map[string]any{"config": map[string]any{"videoSeconds": 1, "size": "16:9", "vquality": rate.Resolution, "providerModelKey": row.ModelName}})
		if err != nil {
			return supplierCostQuote{}
		}
		quote = supplierCostQuote{RowID: row.ID, Mode: "per_second", Expression: "video_tokens:720p", GroupRatio: ratio, Amount: int64(math.Round(output * float64(usage.FormulaTokens) / 1e6)), Output: int64(output), Reference: int64(reference)}
	}
	return quote
}

func supplierResolutionAmounts(expr string, resolutions []string, ratio float64) map[string]int64 {
	branches := strings.Split(expr, " : ")
	if len(branches) != len(resolutions) || len(branches) < 2 {
		return nil
	}
	amounts := map[string]int64{}
	for index, branch := range branches {
		resolution := resolutions[index]
		if !slices.Contains([]string{"480p", "720p", "1080p"}, resolution) || amounts[resolution] != 0 {
			return nil
		}
		prefix := `tier("` + resolution + `", u("video_seconds") * `
		if index < len(branches)-1 {
			prefix = `u("resolution") == "` + resolution + `" ? ` + prefix
		}
		value, ok := strings.CutPrefix(branch, prefix)
		if !ok || !strings.HasSuffix(value, ")") {
			return nil
		}
		coefficient, err := strconv.ParseFloat(strings.TrimSuffix(value, ")"), 64)
		amount := math.Round(coefficient * ohlaoCNYPerUSD * ratio * 1e6)
		if err != nil || math.IsNaN(amount) || amount < 1 || amount > 1e12 {
			return nil
		}
		amounts[resolution] = int64(amount)
	}
	return amounts
}
