package app

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"

	"yingce/backend/internal/model"
)

type ChannelModelsRequest struct {
	ProxyURL  string           `json:"-"`
	BaseURL   string           `json:"baseUrl"`
	APIKey    string           `json:"apiKey"`
	APIFormat string           `json:"apiFormat"`
	Headers   []OutboundHeader `json:"headers"`
}

type channelModelsPayload struct {
	Complete      *bool              `json:"complete"`
	HasMoreCamel  bool               `json:"hasMore"`
	NextPage      json.RawMessage    `json:"next_page"`
	NextCursor    string             `json:"next_cursor"`
	Pagination    json.RawMessage    `json:"pagination"`
	HasMore       bool               `json:"has_more"`
	NextPageToken string             `json:"nextPageToken"`
	Next          string             `json:"next"`
	Total         *int               `json:"total"`
	Data          []channelModelItem `json:"data"`
	Models        []channelModelItem `json:"models"`
	Error         *providerError     `json:"error"`
	Code          *int               `json:"code"`
	Msg           string             `json:"msg"`
}

type channelModelItem struct {
	ID                     string                        `json:"id"`
	Name                   string                        `json:"name"`
	Aliases                []string                      `json:"aliases"`
	Kind                   string                        `json:"kind"`
	DisplayName            string                        `json:"display_name"`
	DisplayNameCamel       string                        `json:"displayName"`
	ModelType              string                        `json:"model_type"`
	ModelTypeCamel         string                        `json:"modelType"`
	SupportedEndpointTypes []string                      `json:"supported_endpoint_types"`
	DefaultParameters      channelModelCatalogParameters `json:"default_parameters"`
	Options                channelModelCatalogOptions    `json:"options"`
	GenerationSpec         channelModelGenerationSpec    `json:"generationSpec"`
	DurationSeconds        []int                         `json:"durationSeconds"`
	Resolutions            []string                      `json:"resolutions"`
	Ratios                 []string                      `json:"ratios"`
	ReferenceImageLimit    int                           `json:"referenceImageLimit"`
	ReferenceVideoLimit    int                           `json:"referenceVideoLimit"`
	ReferenceAudioLimit    int                           `json:"referenceAudioLimit"`
	SupportsImages         *bool                         `json:"supports_images"`
	MinImages              *int                          `json:"min_images"`
	MaxImages              *int                          `json:"max_images"`
}

type channelModelGenerationSpec struct {
	DefaultDuration   int      `json:"defaultDuration"`
	DefaultResolution string   `json:"defaultResolution"`
	DefaultRatio      string   `json:"defaultRatio"`
	Durations         []int    `json:"durations"`
	Resolutions       []string `json:"resolutions"`
	Ratios            []string `json:"ratios"`
}

type channelModelCatalogParameters struct {
	AspectRatio     string `json:"aspect_ratio"`
	DurationSeconds string `json:"duration_seconds"`
	Resolution      string `json:"resolution"`
}

type channelModelCatalogOptions struct {
	AspectRatio     []ChannelModelCatalogOption `json:"aspect_ratio"`
	DurationSeconds []ChannelModelCatalogOption `json:"duration_seconds"`
	Resolution      []ChannelModelCatalogOption `json:"resolution"`
}

func (s *Service) FetchChannelModels(ctx context.Context, actor *model.User, input ChannelModelsRequest) ([]string, error) {
	items, err := s.FetchChannelModelCatalog(ctx, actor, input)
	if err != nil {
		return nil, err
	}
	seen := make(map[string]bool, len(items))
	models := make([]string, 0, len(items))
	for _, item := range items {
		name := strings.TrimSpace(item.ID)
		if name == "" || seen[name] {
			continue
		}
		seen[name] = true
		models = append(models, name)
	}
	sort.Strings(models)
	return models, nil
}

// ChannelModelCatalogItem 是前端自定义渠道拉取模型目录后的最小合同；
// 协议、能力和可选参数均来自上游公开元数据，不展开供应商内部兼容模型。
type ChannelModelCatalogItem struct {
	ID                     string                               `json:"id"`
	DisplayName            string                               `json:"displayName,omitempty"`
	ModelType              string                               `json:"modelType,omitempty"`
	SupportedEndpointTypes []string                             `json:"supportedEndpointTypes,omitempty"`
	DefaultParameters      ChannelModelCatalogDefaultParameters `json:"defaultParameters,omitempty"`
	Options                ChannelModelCatalogOptions           `json:"options,omitempty"`
	SupportsImages         *bool                                `json:"supportsImages,omitempty"`
	MinImages              *int                                 `json:"minImages,omitempty"`
	MaxImages              *int                                 `json:"maxImages,omitempty"`
}

type ChannelModelCatalogDefaultParameters struct {
	AspectRatio     string `json:"aspectRatio,omitempty"`
	DurationSeconds string `json:"durationSeconds,omitempty"`
	Resolution      string `json:"resolution,omitempty"`
}

type ChannelModelCatalogOptions struct {
	AspectRatio     []ChannelModelCatalogOption `json:"aspectRatio,omitempty"`
	DurationSeconds []ChannelModelCatalogOption `json:"durationSeconds,omitempty"`
	Resolution      []ChannelModelCatalogOption `json:"resolution,omitempty"`
}

type ChannelModelCatalogOption struct {
	Value string `json:"value"`
	Label string `json:"label,omitempty"`
}

func (s *Service) FetchChannelModelCatalog(ctx context.Context, actor *model.User, input ChannelModelsRequest) ([]ChannelModelCatalogItem, error) {
	if actor == nil || strings.TrimSpace(actor.ID) == "" {
		return nil, Unauthorized("请先登录")
	}
	baseURL := strings.TrimRight(strings.TrimSpace(input.BaseURL), "/")
	apiKey := strings.TrimSpace(input.APIKey)
	if baseURL == "" {
		return nil, BadAuthRequest("请填写 Base URL")
	}
	if apiKey == "" {
		return nil, BadAuthRequest("请填写 API Key")
	}
	apiFormat := strings.ToLower(strings.TrimSpace(input.APIFormat))
	if apiFormat == "" {
		apiFormat = "openai"
	}
	if apiFormat != "openai" && apiFormat != "gemini" {
		return nil, BadAuthRequest("接口协议不支持拉取模型")
	}
	headers, err := NormalizeOutboundHeaders(input.Headers)
	if err != nil {
		return nil, err
	}

	target := apiURL(baseURL, "/models")
	// 微象这类网关的 Base URL 是 /api/v1/openapi 形式，API 版本在 /openapi 之下，
	// 不能再按 OpenAI 习惯补 /v1，否则会拼成 /openapi/v1/models。
	openAPIBase := strings.HasSuffix(strings.ToLower(strings.TrimRight(baseURL, "/")), "/openapi")
	if openAPIBase {
		target = strings.TrimRight(baseURL, "/") + "/models"
	}
	if apiFormat == "gemini" {
		if !strings.HasSuffix(strings.ToLower(baseURL), "/v1beta") {
			baseURL += "/v1beta"
		}
		target = baseURL + "/models"
	}
	if _, err := ValidateOutboundURLWithProxy(target, input.ProxyURL); err != nil {
		return nil, err
	}
	ctx = context.WithValue(ctx, providerProxyURLKey{}, input.ProxyURL)
	var payload channelModelsPayload
	allItems := []channelModelItem{}
	pageURL := target
	seenPages := map[string]bool{}
	for page := 0; ; page++ {
		if page >= 20 || seenPages[pageURL] {
			return nil, NewAppError(http.StatusBadGateway, "模型目录分页未完整结束，本次未更新读取结果")
		}
		seenPages[pageURL] = true
		request, err := http.NewRequestWithContext(ctx, http.MethodGet, pageURL, nil)
		if err != nil {
			return nil, BadAuthRequest("模型服务地址无效")
		}
		if apiFormat == "gemini" {
			request.Header.Set("x-goog-api-key", apiKey)
		} else {
			request.Header.Set("Authorization", "Bearer "+apiKey)
		}
		ApplyOutboundHeaders(request, headers)
		// 微象 /api/v1/openapi 目录要求合同版本头；渠道自定义头优先。
		if openAPIBase && request.Header.Get("X-Weixiang-Contract") == "" {
			request.Header.Set("X-Weixiang-Contract", "2")
		}

		// 只代理固定的模型目录 GET；用户密钥仅用于本次请求，不写入数据库或日志。
		data, _, err := doBinary(request)
		if err != nil {
			return nil, channelModelsUpstreamError(err)
		}
		payload = channelModelsPayload{}
		if err := json.Unmarshal(data, &payload); err != nil {
			return nil, WrapAppError(http.StatusBadGateway, "模型服务返回的不是有效 JSON", err)
		}
		if payload.Error != nil && strings.TrimSpace(payload.Error.Message) != "" {
			return nil, NewAppError(http.StatusBadGateway, "模型服务返回失败，请检查渠道配置")
		}
		if payload.Code != nil && *payload.Code != 0 {
			return nil, NewAppError(http.StatusBadGateway, "模型服务返回失败，请检查渠道配置")
		}
		if (payload.Complete != nil && !*payload.Complete) || payload.HasMoreCamel || payload.NextCursor != "" || (len(payload.NextPage) > 0 && string(payload.NextPage) != "null") || (len(payload.Pagination) > 0 && string(payload.Pagination) != "null") {
			return nil, NewAppError(http.StatusBadGateway, "模型目录未声明完整结束或使用不支持的分页格式，本次未更新读取结果")
		}
		pageItems := payload.Data
		if apiFormat == "gemini" {
			pageItems = payload.Models
		}
		if pageItems == nil && len(payload.Models) > 0 {
			// 微象等新媒体任务网关在 /models 返回 {models:[...]}；该数组仍按
			// OpenAI 兼容目录处理，不改变分页与鉴权路径。
			pageItems = payload.Models
		}
		if pageItems == nil {
			return nil, NewAppError(http.StatusBadGateway, "模型服务未返回完整目录数组，本次未更新读取结果")
		}
		for _, item := range pageItems {
			if strings.TrimSpace(firstNonEmpty(item.ID, item.Name)) == "" {
				return nil, NewAppError(http.StatusBadGateway, "模型目录存在缺少标识的条目，本次未更新读取结果")
			}
		}
		allItems = append(allItems, pageItems...)
		if len(allItems) > 5000 {
			return nil, NewAppError(http.StatusBadGateway, "模型目录超过 5000 条，本次未更新读取结果")
		}
		if payload.NextPageToken == "" && !payload.HasMore && payload.Next == "" {
			if payload.Total != nil && *payload.Total > len(allItems) {
				return nil, NewAppError(http.StatusBadGateway, "模型目录条数不完整，本次未更新读取结果")
			}
			break
		}
		next, _ := url.Parse(target)
		query := next.Query()
		if apiFormat == "gemini" && payload.NextPageToken != "" {
			query.Set("pageToken", payload.NextPageToken)
		} else if apiFormat == "openai" && payload.HasMore && len(pageItems) > 0 {
			query.Set("after", firstNonEmpty(pageItems[len(pageItems)-1].ID, pageItems[len(pageItems)-1].Name))
		} else {
			return nil, NewAppError(http.StatusBadGateway, "模型目录使用不支持的分页格式，本次未更新读取结果")
		}
		next.RawQuery = query.Encode()
		pageURL = next.String()
	}

	items := allItems
	seen := make(map[string]bool, len(items))
	catalog := make([]ChannelModelCatalogItem, 0, len(items))
	for _, item := range items {
		name := strings.TrimPrefix(strings.TrimSpace(firstNonEmpty(item.ID, item.Name, firstAlias(item.Aliases))), "models/")
		if name == "" || seen[name] {
			continue
		}
		seen[name] = true
		defaultAspectRatio := firstNonEmpty(item.DefaultParameters.AspectRatio, item.GenerationSpec.DefaultRatio)
		defaultDuration := firstNonEmpty(item.DefaultParameters.DurationSeconds, intString(item.GenerationSpec.DefaultDuration))
		defaultResolution := firstNonEmpty(item.DefaultParameters.Resolution, item.GenerationSpec.DefaultResolution)
		aspectRatios := item.Options.AspectRatio
		if len(aspectRatios) == 0 && len(item.GenerationSpec.Ratios) > 0 {
			aspectRatios = catalogOptionsFromStrings(item.GenerationSpec.Ratios)
		} else if len(aspectRatios) == 0 && len(item.Ratios) > 0 {
			aspectRatios = catalogOptionsFromStrings(item.Ratios)
		}
		durations := item.Options.DurationSeconds
		if len(durations) == 0 {
			if len(item.GenerationSpec.Durations) > 0 {
				durations = catalogOptionsFromInts(item.GenerationSpec.Durations)
			} else if len(item.DurationSeconds) > 0 {
				durations = catalogOptionsFromInts(item.DurationSeconds)
			}
		}
		resolutions := item.Options.Resolution
		if len(resolutions) == 0 && len(item.GenerationSpec.Resolutions) > 0 {
			resolutions = catalogOptionsFromStrings(item.GenerationSpec.Resolutions)
		} else if len(resolutions) == 0 && len(item.Resolutions) > 0 {
			resolutions = catalogOptionsFromStrings(item.Resolutions)
		}
		modelType := normalizeCatalogModelType(firstNonEmpty(item.ModelType, item.ModelTypeCamel, item.Kind))
		supportsImages := item.SupportsImages
		maxImages := item.MaxImages
		if supportsImages == nil && item.ReferenceImageLimit > 0 {
			value := true
			supportsImages = &value
		}
		if maxImages == nil && item.ReferenceImageLimit > 0 {
			value := item.ReferenceImageLimit
			maxImages = &value
		}
		catalog = append(catalog, ChannelModelCatalogItem{
			ID:                     name,
			DisplayName:            strings.TrimSpace(firstNonEmpty(item.DisplayName, item.DisplayNameCamel)),
			ModelType:              modelType,
			SupportedEndpointTypes: normalizeCatalogEndpointTypes(item.SupportedEndpointTypes),
			DefaultParameters: ChannelModelCatalogDefaultParameters{
				AspectRatio:     strings.TrimSpace(defaultAspectRatio),
				DurationSeconds: strings.TrimSpace(defaultDuration),
				Resolution:      strings.TrimSpace(defaultResolution),
			},
			Options: ChannelModelCatalogOptions{
				AspectRatio:     normalizeCatalogOptions(aspectRatios),
				DurationSeconds: normalizeCatalogOptions(durations),
				Resolution:      normalizeCatalogOptions(resolutions),
			},
			SupportsImages: supportsImages,
			MinImages:      item.MinImages,
			MaxImages:      maxImages,
		})
	}
	sort.Slice(catalog, func(left int, right int) bool {
		return catalog[left].ID < catalog[right].ID
	})
	if s.isPluginEnabled() {
		catalog = extendChannelModelCatalog(baseURL, apiFormat, headers, catalog)
	}
	return catalog, nil
}

func normalizeCatalogModelType(value string) string {
	normalized := strings.ToLower(strings.TrimSpace(value))
	switch normalized {
	case "text", "image", "video", "audio":
		return normalized
	default:
		return ""
	}
}

func firstAlias(values []string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}

func intString(value int) string {
	if value <= 0 {
		return ""
	}
	return strconv.Itoa(value)
}

func catalogOptionsFromStrings(values []string) []ChannelModelCatalogOption {
	options := make([]ChannelModelCatalogOption, 0, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value != "" {
			options = append(options, ChannelModelCatalogOption{Value: value})
		}
	}
	return options
}

func catalogOptionsFromInts(values []int) []ChannelModelCatalogOption {
	options := make([]ChannelModelCatalogOption, 0, len(values))
	for _, value := range values {
		if value > 0 {
			options = append(options, ChannelModelCatalogOption{Value: strconv.Itoa(value)})
		}
	}
	return options
}

func normalizeCatalogOptions(options []ChannelModelCatalogOption) []ChannelModelCatalogOption {
	seen := make(map[string]bool, len(options))
	normalized := make([]ChannelModelCatalogOption, 0, len(options))
	for _, option := range options {
		value := strings.TrimSpace(option.Value)
		if value == "" || seen[value] {
			continue
		}
		seen[value] = true
		normalized = append(normalized, ChannelModelCatalogOption{Value: value, Label: strings.TrimSpace(option.Label)})
	}
	return normalized
}

func normalizeCatalogEndpointTypes(values []string) []string {
	seen := make(map[string]bool, len(values))
	normalized := make([]string, 0, len(values))
	for _, value := range values {
		item := strings.TrimSpace(value)
		if item == "" || seen[item] {
			continue
		}
		seen[item] = true
		normalized = append(normalized, item)
	}
	return normalized
}

func channelModelsUpstreamError(err error) error {
	var authErr *AuthError
	if errors.As(err, &authErr) {
		return authErr
	}
	var httpErr providerHTTPError
	if !errors.As(err, &httpErr) {
		return WrapAppError(http.StatusBadGateway, "连接模型服务失败，请检查渠道地址和网络", err)
	}
	switch httpErr.StatusCode {
	case http.StatusUnauthorized, http.StatusForbidden:
		return NewAppError(http.StatusBadGateway, "模型服务鉴权失败，请检查 API Key")
	case http.StatusNotFound:
		return NewAppError(http.StatusBadGateway, "模型服务未提供 /models 接口")
	case http.StatusTooManyRequests:
		return NewAppError(http.StatusBadGateway, "模型服务请求过于频繁或额度不足")
	default:
		return WrapAppError(http.StatusBadGateway, httpErr.Error(), err)
	}
}
