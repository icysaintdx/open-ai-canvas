// 自动聚合：把各渠道里“同一个模型”的渠道 SKU 归并成一个前台模型商品（逻辑模型），
// 新建的商品默认停用等待管理员确认；后续同步只追加新线路，不改人工设置过的优先级/权重。

package app

import (
	"log/slog"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"yingce/backend/internal/model"
)

type AggregateResult struct {
	Created     int      `json:"created"`
	RoutesAdded int      `json:"routesAdded"`
	Unchanged   int      `json:"unchanged"`
	CreatedIDs  []string `json:"createdIds"`
	UpdatedIDs  []string `json:"updatedIds"`
}

var (
	aggregateCallNumberPattern = regexp.MustCompile(`[（(]\s*\d+\s*号\s*[)）]`)
	aggregateBillingWords      = regexp.MustCompile(`按条|按秒|按张|按次`)
	// 上游常把输入容量写进名字（-9图/3视/3音 或 ·50图/10视/10音），它是渠道参数而不是模型身份。
	aggregateCapacitySegment = regexp.MustCompile(`[-_·\s]*\d+\s*图\s*/\s*\d+\s*视\s*/\s*\d+\s*音`)
	aggregateNonAlnum        = regexp.MustCompile(`[^a-z0-9.]+`)
	aggregateCodeTail        = regexp.MustCompile(`^-+|-+$`)
)

// aggregateKeyOf 是“能力 × 计费方式 × 归一化官方模型名”的分组键。
// 计费方式进键：按条和按秒是两种售卖方式，落到前台就是两个商品项，价格单位不同不能混。
// 归一化只去掉渠道专属噪声（调用序号、输入容量段、按条/按秒字样、大小写与空白）；
// 满血/特惠/官转/管转等质量档保留在键里（前台以标签展示），避免把价差几倍的线路合并成一个价。
func aggregateKeyOf(capability, billingMode, modelKey, displayName string) string {
	name := strings.TrimSpace(displayName)
	if aggregatePlaceholderName(name) {
		name = strings.TrimSpace(modelKey)
	}
	name = aggregateCallNumberPattern.ReplaceAllString(name, "")
	name = aggregateCapacitySegment.ReplaceAllString(name, "")
	name = aggregateBillingWords.ReplaceAllString(name, "")
	name = strings.ToLower(name)
	name = strings.Join(strings.Fields(name), "")
	return normalizeCapability(capability) + "|" + normalizeAggregateBilling(billingMode) + "|" + name
}

// normalizeAggregateBilling 把渠道计费方式收敛成稳定的售卖方式标识。
func normalizeAggregateBilling(billingMode string) string {
	switch strings.ToLower(strings.TrimSpace(billingMode)) {
	case "per_second":
		return "per-second"
	case "token":
		return "per-token"
	case "image_usage":
		return "per-image"
	case "fixed_request", "per_request", "":
		return "per-request"
	default:
		return strings.ToLower(strings.TrimSpace(billingMode))
	}
}

// aggregateBillingModeOf 取组内渠道 SKU 的计费方式作为商品计费；同组已按计费方式分组，理论上一致。
func aggregateBillingModeOf(members []model.ChannelModel) string {
	for _, member := range members {
		switch strings.ToLower(strings.TrimSpace(member.BillingMode)) {
		case "per_second":
			return "per_second"
		case "token":
			return "token"
		case "image_usage":
			return "image_usage"
		}
	}
	return "fixed_request"
}

// aggregateDisplayNameOf 生成前台一眼能认的官方模型名：去掉序号、输入容量段与按条/按秒字样。
func aggregateDisplayNameOf(modelKey, displayName string) string {
	name := strings.TrimSpace(displayName)
	if aggregatePlaceholderName(name) {
		name = strings.TrimSpace(modelKey)
	}
	name = aggregateCallNumberPattern.ReplaceAllString(name, "")
	name = aggregateCapacitySegment.ReplaceAllString(name, "")
	name = aggregateBillingWords.ReplaceAllString(name, "")
	name = strings.TrimSpace(strings.Trim(strings.Join(strings.Fields(name), " "), "-·_"))
	if name == "" {
		name = strings.TrimSpace(modelKey)
	}
	return name
}

// aggregatePlaceholderName 判断渠道里的占位展示名（未分类/其他/默认等）。
// 这类名字把不同模型写成同一个词，不能当作聚合键或商品名，必须回落到模型键。
func aggregatePlaceholderName(name string) bool {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "", "未分类", "未命名", "其他", "其它", "默认", "未知",
		"unclassified", "uncategorized", "other", "others", "default", "unknown", "unnamed":
		return true
	}
	return false
}

func aggregateCodeOf(modelKey, displayName string) string {
	name := strings.TrimSpace(modelKey)
	if name == "" {
		name = strings.TrimSpace(displayName)
	}
	code := aggregateNonAlnum.ReplaceAllString(strings.ToLower(name), "-")
	code = aggregateCodeTail.ReplaceAllString(code, "")
	if code == "" || len(code) < 2 {
		code = "model"
	}
	if len(code) > 70 {
		code = code[:70]
	}
	return "auto-" + code
}

// intersectCapabilitySpecs 取各线路能力合同的交集作为创作端可选范围：
// 参数只能选每条线路都支持的值；输入数量取各线路的并集（取第一段连续区间）。
func intersectCapabilitySpecs(specs []CapabilitySpec) CapabilitySpec {
	result := specs[0]
	result.Operations = nil
	result.Inputs = map[string]InputConstraint{}
	result.Options = map[string]OptionConstraint{}
	if region := specs[0].Region; region != "" {
		same := true
		for _, spec := range specs[1:] {
			if spec.Region != region {
				same = false
				break
			}
		}
		if same {
			result.Region = region
		} else {
			result.Region = ""
		}
	}
	// 生成方式：任一线路不限则不限；否则取交集
	unrestricted := false
	for _, spec := range specs {
		if len(spec.Operations) == 0 {
			unrestricted = true
			break
		}
	}
	if !unrestricted {
		for _, operation := range specs[0].Operations {
			inAll := true
			for _, spec := range specs[1:] {
				if !containsCapabilityString(spec.Operations, operation) {
					inAll = false
					break
				}
			}
			if inAll {
				result.Operations = append(result.Operations, operation)
			}
		}
	}
	// 输入数量：并集的第一段连续区间
	names := map[string]bool{}
	for _, spec := range specs {
		for name := range spec.Inputs {
			names[name] = true
		}
	}
	for name := range names {
		type span struct{ min, max int }
		spans := make([]span, 0, len(specs))
		for _, spec := range specs {
			if constraint, ok := spec.Inputs[name]; ok {
				spans = append(spans, span{constraint.Min, constraint.Max})
			}
		}
		if len(spans) == 0 {
			continue
		}
		sort.Slice(spans, func(i, j int) bool { return spans[i].min < spans[j].min })
		mergedMin, mergedMax := spans[0].min, spans[0].max
		for _, item := range spans[1:] {
			if item.min <= mergedMax+1 {
				if item.max > mergedMax {
					mergedMax = item.max
				}
				continue
			}
			break
		}
		result.Inputs[name] = InputConstraint{Min: mergedMin, Max: mergedMax}
	}
	// 参数：交集
	optionNames := map[string]bool{}
	for _, spec := range specs {
		for name := range spec.Options {
			optionNames[name] = true
		}
	}
	for name := range optionNames {
		constraints := make([]OptionConstraint, 0, len(specs))
		for _, spec := range specs {
			if constraint, ok := spec.Options[name]; ok {
				constraints = append(constraints, constraint)
			}
		}
		if len(constraints) != len(specs) {
			continue
		}
		intersected, ok := intersectOptionConstraints(constraints)
		if ok {
			result.Options[name] = intersected
		}
	}
	return result
}

func intersectOptionConstraints(constraints []OptionConstraint) (OptionConstraint, bool) {
	wildcard := false
	allEnumerated := true
	for _, constraint := range constraints {
		if isWildcardOptionConstraint(constraint) {
			wildcard = true
		}
		if len(constraint.Values) == 0 {
			allEnumerated = false
		}
	}
	if wildcard {
		for _, constraint := range constraints {
			if !isWildcardOptionConstraint(constraint) {
				return constraint, true
			}
		}
		return OptionConstraint{Values: []any{"*"}}, true
	}
	if allEnumerated {
		values := make([]any, 0, len(constraints[0].Values))
		for _, value := range constraints[0].Values {
			inAll := true
			for _, constraint := range constraints[1:] {
				if !containsCapabilityValue(constraint.Values, value) {
					inAll = false
					break
				}
			}
			if inAll {
				values = append(values, value)
			}
		}
		if len(values) == 0 {
			return OptionConstraint{}, false
		}
		return OptionConstraint{Values: values}, true
	}
	// 数值区间：min 取最大、max 取最小；交集为空则放弃该参数
	var minValue, maxValue *float64
	for index, constraint := range constraints {
		if index == 0 {
			minValue, maxValue = constraint.Min, constraint.Max
			continue
		}
		if minValue == nil || (constraint.Min != nil && *constraint.Min > *minValue) {
			minValue = constraint.Min
		}
		if maxValue == nil || (constraint.Max != nil && *constraint.Max < *maxValue) {
			maxValue = constraint.Max
		}
	}
	if minValue != nil && maxValue != nil && *minValue > *maxValue {
		return OptionConstraint{}, false
	}
	return OptionConstraint{Min: minValue, Max: maxValue}, true
}

func containsCapabilityValue(values []any, target any) bool {
	for _, value := range values {
		if normalizedScalar(value) == normalizedScalar(target) {
			return true
		}
	}
	return false
}

// AggregateLogicalModels 执行一次聚合：
//  1. 按分组键收集所有启用渠道下、已启用且有价格的渠道模型；
//  2. 已归入任何（含人工创建的）商品的渠道 SKU 不再重复建商品；
//  3. 同键已有自动商品且开启自动同步 → 只追加缺失线路；
//  4. 否则新建停用商品，线路优先级/权重均为 100，等待管理员确认。
// AggregateLogicalModels 的 actor 为 nil 时按系统进程处理（供给同步后的自动聚合），
// 审计与版本记录的操作人记为 system。
func (s *Service) AggregateLogicalModels(actor *model.User) (*AggregateResult, error) {
	if actor == nil {
		actor = systemAggregateActor()
	}
	if err := s.RequireAdmin(actor); err != nil {
		return nil, err
	}
	result := &AggregateResult{CreatedIDs: []string{}, UpdatedIDs: []string{}}
	channels, err := s.repo.SystemChannels(true)
	if err != nil {
		return nil, err
	}
	channelEnabled := make(map[string]bool, len(channels))
	for _, channel := range channels {
		channelEnabled[channel.ID] = channel.Enabled
	}

	items, err := s.repo.LogicalModels(true)
	if err != nil {
		return nil, err
	}
	graphs, err := s.repo.LogicalModelGraphs(items, true)
	if err != nil {
		return nil, err
	}
	covered := map[string]bool{}
	managedByKey := map[string]*model.LogicalModel{}
	usedCodes := map[string]bool{}
	for index := range items {
		item := &items[index]
		usedCodes[item.Code] = true
		if item.AutoManaged && item.AggregateKey != "" && item.ArchivedAt == nil {
			managedByKey[item.AggregateKey] = item
		}
		if graph := graphs[item.ID]; graph != nil {
			for _, route := range graph.Routes {
				covered[route.ChannelModelID] = true
			}
		}
	}

	// 分组：键 → 渠道模型列表（保持稳定顺序）
	grouped := map[string][]model.ChannelModel{}
	keys := make([]string, 0)
	for _, channel := range channels {
		if !channel.Enabled {
			continue
		}
		channelModels, err := s.repo.ChannelModels(channel.ID, false)
		if err != nil {
			return nil, err
		}
		for _, channelModel := range channelModels {
			if !channelModel.Enabled || covered[channelModel.ID] || !channelModelHasActivePriceTier(channelModel) {
				continue
			}
			if _, specErr := channelModelCapabilitySpec(channelModel, s.protocolRegistry()); specErr != nil {
				continue
			}
			key := aggregateKeyOf(channelModel.Capability, channelModel.BillingMode, channelModel.ModelKey, channelModel.DisplayName)
			if _, seen := grouped[key]; !seen {
				keys = append(keys, key)
			}
			grouped[key] = append(grouped[key], channelModel)
		}
	}
	sort.Strings(keys)

	for _, key := range keys {
		members := grouped[key]
		if len(members) == 0 {
			continue
		}
		specs := make([]CapabilitySpec, 0, len(members))
		for _, member := range members {
			spec, specErr := channelModelCapabilitySpec(member, s.protocolRegistry())
			if specErr != nil {
				continue
			}
			specs = append(specs, spec)
		}
		if len(specs) == 0 {
			continue
		}
		productSpec := intersectCapabilitySpecs(specs)

		if existing, found := managedByKey[key]; found {
			if !existing.AutoSyncRoutes {
				// 关闭了自动同步：只计数，不动
				result.Unchanged++
				continue
			}
			graph := graphs[existing.ID]
			if graph == nil || graph.Revision == nil {
				continue
			}
			currentSpec, specErr := DecodeCapabilitySpec(graph.Revision.CapabilitySpecJSON)
			if specErr != nil {
				continue
			}
			currentDefaults, _ := decodeLogicalDefaults(graph.Revision.DefaultOptionsJSON, currentSpec)
			existingSpecs := make([]CapabilitySpec, 0, len(graph.ChannelModels))
			for _, channelModel := range graph.ChannelModels {
				if spec, specErr := channelModelCapabilitySpec(channelModel, s.protocolRegistry()); specErr == nil {
					existingSpecs = append(existingSpecs, spec)
				}
			}
			allSpecs := append(append([]CapabilitySpec{}, existingSpecs...), specs...)
			routes := make([]LogicalRouteRequest, 0, len(graph.Routes)+len(members))
			added := 0
			for _, route := range graph.Routes {
				routes = append(routes, LogicalRouteRequest{ChannelModelID: route.ChannelModelID, Enabled: route.Enabled, Priority: route.Priority, Weight: route.Weight})
			}
			for _, member := range members {
				routes = append(routes, LogicalRouteRequest{ChannelModelID: member.ID, Enabled: true, Priority: 100, Weight: 100})
				added++
			}
			// 管理员可能手动收窄过创作端范围：现有合同仍被全部线路覆盖时沿用，否则按交集刷新。
			nextSpec := currentSpec
			if validateProductSpecWithinRoutes(currentSpec, allSpecs) != nil {
				nextSpec = intersectCapabilitySpecs(allSpecs)
			}
			if _, err := s.SaveAdminLogicalModel(actor, existing.ID, LogicalModelRequest{
				Code: existing.Code, Name: existing.Name, OptionName: existing.OptionName, Icon: existing.Icon, Description: existing.Description,
				Capability: existing.Capability, Enabled: existing.Enabled, SortOrder: existing.SortOrder,
				PricePolicy: existing.PricePolicy, BillingMode: existing.BillingMode,
				UnitPriceMicrocredits: existing.UnitPriceMicrocredits, InputPriceMicrocredits: existing.InputPriceMicrocredits,
				OutputPriceMicrocredits: existing.OutputPriceMicrocredits, CachedPriceMicrocredits: existing.CachedPriceMicrocredits,
				CacheWritePriceMicrocredits: existing.CacheWritePriceMicrocredits, ImagePricing: existing.ImagePricing,
				CapabilitySpec: nextSpec, DefaultOptions: currentDefaults, Routes: routes,
				AutoSyncRoutes: aggBoolPtr(true), AutoManaged: true, AggregateKey: key,
			}); err != nil {
				return nil, err
			}
			result.RoutesAdded += added
			result.UpdatedIDs = append(result.UpdatedIDs, existing.ID)
			continue
		}

		first := members[0]
		// 前台一级显示官方模型名：去掉（N号）、输入容量段、按条/按秒字样，质量档留在标签里。
		displayName := aggregateDisplayNameOf(first.ModelKey, first.DisplayName)
		code := aggregateCodeOf(first.ModelKey, first.DisplayName)
		for suffix := 2; usedCodes[code]; suffix++ {
			code = aggregateCodeOf(first.ModelKey, first.DisplayName) + "-" + strconv.Itoa(suffix)
		}
		usedCodes[code] = true
		routes := make([]LogicalRouteRequest, 0, len(members))
		for _, member := range members {
			routes = append(routes, LogicalRouteRequest{ChannelModelID: member.ID, Enabled: true, Priority: 100, Weight: 100})
		}
		created, err := s.SaveAdminLogicalModel(actor, "", LogicalModelRequest{
			Code: code, Name: displayName, Description: "自动聚合：" + displayName,
			Capability: normalizeCapability(first.Capability), Enabled: false,
			// 计费方式跟线路走：按条商品是 fixed_request，按秒商品是 per_second，价格仍取渠道 SKU。
			PricePolicy: "channel", BillingMode: aggregateBillingModeOf(members),
			CapabilitySpec: productSpec, DefaultOptions: map[string]any{}, Routes: routes,
			AutoSyncRoutes: aggBoolPtr(true), AutoManaged: true, AggregateKey: key,
		})
		if err != nil {
			return nil, err
		}
		result.Created++
		result.CreatedIDs = append(result.CreatedIDs, created.ID)
	}
	return result, nil
}

func systemAggregateActor() *model.User {
	return &model.User{ID: "system", Username: "system", DisplayName: "供给自动同步", Role: model.UserRoleAdmin, Status: model.UserStatusActive}
}

// autoAggregateLogicalModels 在供给同步后后台刷新自动商品：只追加线路、新建停用商品，不阻塞同步。
func (s *Service) autoAggregateLogicalModels() {
	result, err := s.AggregateLogicalModels(nil)
	if err != nil {
		slog.Warn("auto aggregate logical models failed", "err", err)
		return
	}
	if result.Created > 0 || len(result.UpdatedIDs) > 0 {
		slog.Info("auto aggregate logical models", "created", result.Created, "updated", len(result.UpdatedIDs), "routesAdded", result.RoutesAdded)
	}
}

func aggBoolPtr(value bool) *bool { return &value }
