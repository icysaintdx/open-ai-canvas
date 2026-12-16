package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"

	"yingce/backend/internal/model"
)

const (
	SupplierSourceOHLao = "ohlao"
	supplierSnapshotTTL = 30 * time.Second
	// ohlaoSupplierAutoSyncMinutes 控制「供给与能力」页自动同步 OHLao 的频率，
	// 可用环境变量 OHLAO_SYNC_INTERVAL_MINUTES 覆盖。
	ohlaoSupplierAutoSyncMinutes = 10
	ohlaoCNYPerUSD               = 7.3
)

// SupplierSnapshot 是路由侧使用的规范化上游供给快照。
// 它只描述“供给是否健康、余额是否充足、倍率是否有优势”，不承担请求转发。
type SupplierSnapshot struct {
	DelistingAlerts []SupplierDelistingAlert `json:"delistingAlerts,omitempty"`
	Source       string                    `json:"source"`
	CapturedAt   time.Time                 `json:"capturedAt"`
	BaseURL      string                    `json:"baseUrl"`
	Channels     []SupplierChannelSnapshot `json:"channels"`
	ChannelCount int                       `json:"channelCount"`
	PreviousModelPlaza []SupplierPlazaModel `json:"previousModelPlaza,omitempty"`
	PreviousModelPlazaSyncedAt *time.Time `json:"previousModelPlazaSyncedAt,omitempty"`
	ModelPlaza             []SupplierPlazaModel `json:"modelPlaza,omitempty"`
	ModelPlazaCount        int                  `json:"modelPlazaCount"`
	ModelPlazaGroupCount   int                  `json:"modelPlazaGroupCount"`
	ModelPlazaSyncedAt     *time.Time           `json:"modelPlazaSyncedAt,omitempty"`
	AutoSyncIntervalMinutes int                 `json:"autoSyncIntervalMinutes"`
}

// SupplierPlazaModel 一行 = 上游渠道 × 分组 × 模型，字段口径与 OHLao 模型广场一致。
type SupplierPlazaModel struct {
	channelID uint
	siteURL string
	fetchedAt string
	cost supplierCostQuote
	ChannelName     string  `json:"channelName"`
	GroupName       string  `json:"groupName"`
	ModelName       string  `json:"modelName"`
	Category        string  `json:"category"`
	BillingKind     string  `json:"billingKind"`
	BillingMode     string  `json:"billingMode"`
	DirectPrice     string  `json:"directPrice,omitempty"`
	ModelRatio      float64 `json:"modelRatio"`
	GroupRatio      float64 `json:"groupRatio"`
	InputPrice      float64 `json:"inputPrice"`
	OutputPrice     float64 `json:"outputPrice"`
	ModelPrice      float64 `json:"modelPrice"`
	PerRequestPrice float64 `json:"perRequestPrice"`
	Description     string  `json:"description,omitempty"`
}

type SupplierChannelSnapshot struct {
	ExternalID     uint                 `json:"externalId"`
	Name           string               `json:"name"`
	SiteURL        string               `json:"siteUrl"`
	Host           string               `json:"host"`
	Platform       string               `json:"platform"`
	Balance        *float64             `json:"balance,omitempty"`
	Currency       string               `json:"currency"`
	BalanceTier    string               `json:"balanceTier"`
	RateMultiplier float64              `json:"rateMultiplier"`
	HealthLevel    string               `json:"healthLevel"`
	LastError      string               `json:"lastError,omitempty"`
	Models         []SupplierModelRatio `json:"models"`
}

type SupplierModelRatio struct {
	ModelName       string  `json:"modelName"`
	Ratio           float64 `json:"ratio"`
	CompletionRatio float64 `json:"completionRatio"`
	Description     string  `json:"description,omitempty"`
}

// SupplierRouteSignal 是单条影策线路对应的供给信号。
type SupplierRouteSignal struct {
	Matched        bool     `json:"matched"`
	ChannelName    string   `json:"channelName,omitempty"`
	Host           string   `json:"host,omitempty"`
	Balance        *float64 `json:"balance,omitempty"`
	Currency       string   `json:"currency,omitempty"`
	BalanceTier    string   `json:"balanceTier,omitempty"`
	RateMultiplier float64  `json:"rateMultiplier,omitempty"`
	ModelRatio     float64  `json:"modelRatio,omitempty"`
	HealthLevel    string   `json:"healthLevel,omitempty"`
	Score          float64  `json:"score"`
	Reason         string   `json:"reason,omitempty"`
}

type SupplierSnapshotSummary struct {
	DelistingAlerts []SupplierDelistingAlert `json:"delistingAlerts,omitempty"`
	ID           string    `json:"id"`
	Source       string    `json:"source"`
	CapturedAt   time.Time `json:"capturedAt"`
	ChannelCount int       `json:"channelCount"`
	CreatedAt    time.Time `json:"createdAt"`
}

type ModelCapabilityMatrixItem struct {
	ID          string                       `json:"id"`
	Name        string                       `json:"name"`
	Capability  string                       `json:"capability"`
	Available   bool                         `json:"available"`
	Regions     []string                     `json:"regions"`
	Inputs      map[string]InputConstraint   `json:"inputs"`
	Options     map[string]OptionConstraint  `json:"options"`
	Routes      []ModelCapabilityMatrixRoute `json:"routes"`
}

type ModelCapabilityMatrixRoute struct {
	RouteID          string              `json:"routeId"`
	ChannelID        string              `json:"channelId"`
	ChannelModelID   string              `json:"channelModelId"`
	ChannelModelName string              `json:"channelModelName"`
	ProviderModelKey string              `json:"providerModelKey"`
	Enabled          bool                `json:"enabled"`
	Available        bool                `json:"available"`
	Priority         int                 `json:"priority"`
	Weight           int                 `json:"weight"`
	Region           string              `json:"region,omitempty"`
	Inputs           map[string]InputConstraint  `json:"inputs"`
	Options          map[string]OptionConstraint `json:"options"`
	Supplier         SupplierRouteSignal `json:"supplier"`
}

type ohlaoChannel struct {
	ID           uint     `json:"id"`
	Name         string   `json:"name"`
	Type         string   `json:"type"`
	SiteURL      string   `json:"site_url"`
	LastBalance  *float64 `json:"last_balance"`
	DiscountRate float64  `json:"discount_rate"`
	LastError    string   `json:"last_error"`
	Monitor      bool     `json:"monitor_enabled"`
}

// ohlaoPlazaRow 对应 OHLao GET /api/ohlao/upstream-models 的单行（Go 字段名即 JSON 键）。
type ohlaoPlazaRow struct {
	ChannelID uint `json:"ChannelID"`
	SiteURL string `json:"SiteURL"`
	FetchedAt string `json:"FetchedAt"`
	ID              uint    `json:"ID"`
	ChannelName     string  `json:"ChannelName"`
	GroupName       string  `json:"GroupName"`
	ModelName       string  `json:"ModelName"`
	Description     string  `json:"Description"`
	Category        string  `json:"Category"`
	BillingKind     string  `json:"BillingKind"`
	BillingMode     string  `json:"BillingMode"`
	BillingExpr     string  `json:"BillingExpr"`
	ModelRatio      float64 `json:"ModelRatio"`
	InputPrice      float64 `json:"InputPrice"`
	OutputPrice     float64 `json:"OutputPrice"`
	PerRequestPrice float64 `json:"PerRequestPrice"`
	ModelPrice      float64 `json:"ModelPrice"`
	PricingJSON     string  `json:"PricingJSON"`
	RawJSON string `json:"RawJSON"`
	OfficialJSON string `json:"OfficialJSON"`
}

func fetchOHLaoModelPlaza(ctx context.Context, baseURL, token string) ([]SupplierPlazaModel, error) {
	var payload struct {
		Data struct {
			Items []ohlaoPlazaRow `json:"items"`
			Total int             `json:"total"`
		} `json:"data"`
	}
	// OHLao 列表接口的 limit 上限是 2000，超过会被重置成 500。
	if err := getOHLaoJSON(ctx, baseURL, "/api/ohlao/upstream-models?limit=2000", token, &payload); err != nil {
		return nil, err
	}
	if payload.Data.Total != len(payload.Data.Items) || payload.Data.Total == 0 {
		return nil, errors.New("OPS 模型目录不完整")
	}
	out := make([]SupplierPlazaModel, 0, len(payload.Data.Items))
	for _, row := range payload.Data.Items {
		if strings.TrimSpace(row.ModelName) == "" {
			return nil, errors.New("OPS 模型标识缺失")
		}
		groupRatio := ohlaoPricingGroupRatio(row.PricingJSON)
		item := SupplierPlazaModel{
			channelID:       row.ChannelID,
			siteURL:         row.SiteURL,
			fetchedAt:       row.FetchedAt,
			cost:            supplierVideoCost(row, groupRatio),
			ChannelName:     strings.TrimSpace(row.ChannelName),
			GroupName:       strings.TrimSpace(row.GroupName),
			ModelName:       strings.TrimSpace(row.ModelName),
			Category:        row.Category,
			BillingKind:     row.BillingKind,
			BillingMode:     row.BillingMode,
			ModelRatio:      row.ModelRatio,
			GroupRatio:      groupRatio,
			InputPrice:      row.InputPrice,
			OutputPrice:     row.OutputPrice,
			ModelPrice:      row.ModelPrice,
			PerRequestPrice: row.PerRequestPrice,
			Description:     row.Description,
		}
		if len(item.Description) > 160 {
			item.Description = item.Description[:160]
		}
		item.DirectPrice = supplierPlazaDirectPrice(row, groupRatio)
		applyISaintPricing(&item, row)
		out = append(out, item)
	}
	return out, nil
}

func ohlaoPricingGroupRatio(raw string) float64 {
	if strings.TrimSpace(raw) == "" {
		return 0
	}
	var pricing struct {
		GroupRatio float64 `json:"group_ratio"`
	}
	if json.Unmarshal([]byte(raw), &pricing) != nil {
		return 0
	}
	return pricing.GroupRatio
}

// supplierPlazaDirectPrice 和 OHLao 模型广场的「直价」同一口径：
// 按次价 > 每请求价 > 输入/输出 Token 价 > 简单表达式（u("x") * 系数）> 倍率 × 2。
func supplierPlazaDirectPrice(row ohlaoPlazaRow, groupRatio float64) string {
	if groupRatio <= 0 {
		groupRatio = 1
	}
	money := func(value float64, digits int) string {
		return "¥" + strconv.FormatFloat(value, 'f', digits, 64)
	}
	switch {
	case row.ModelPrice > 0:
		unit := "次"
		if strings.EqualFold(strings.TrimSpace(row.BillingMode), "per_second") {
			unit = "秒"
		}
		return fmt.Sprintf("直价 %s / %s", money(row.ModelPrice, 4), unit)
	case row.PerRequestPrice > 0:
		return fmt.Sprintf("直价 %s / 请求", money(row.PerRequestPrice, 4))
	case row.InputPrice > 0 || row.OutputPrice > 0:
		return fmt.Sprintf("直价 输入 %s / 输出 %s 每百万", money(row.InputPrice*1e6, 4), money(row.OutputPrice*1e6, 4))
	}
	expr := strings.ToLower(row.BillingExpr)
	if start := strings.Index(expr, `u("`); start >= 0 {
		if end := strings.Index(expr[start:], `")`); end > 0 {
			key := expr[start+3 : start+end]
			rest := expr[start+end+2:]
			if star := strings.Index(rest, "*"); star >= 0 {
				tail := strings.TrimSpace(rest[star+1:])
				if coeff, err := strconv.ParseFloat(strings.TrimSpace(strings.Split(tail, ")")[0]), 64); err == nil && coeff > 0 {
					unit := map[string]string{"second": "秒", "count": "条", "image": "张", "token": "1M tokens"}[key]
					if strings.Contains(key, "second") && unit == "" {
						unit = "秒"
					}
					if strings.Contains(key, "count") && unit == "" {
						unit = "条"
					}
					if unit == "" {
						unit = "次"
					}
					return fmt.Sprintf("直价 %s / %s", money(coeff*ohlaoCNYPerUSD*groupRatio, 4), unit)
				}
			}
		}
	}
	if row.ModelRatio > 0 {
		return fmt.Sprintf("直价 %s / 1M", money(row.ModelRatio*2*groupRatio, 4))
	}
	return ""
}

// supplierPlazaModelsByChannel 把模型广场按渠道归并；同一模型多个分组只保留最低有效倍率。
func supplierPlazaModelsByChannel(plaza []SupplierPlazaModel) map[string][]SupplierModelRatio {
	out := map[string][]SupplierModelRatio{}
	best := map[string]map[string]SupplierModelRatio{}
	for _, row := range plaza {
		channelKey := itemNameKey(row.ChannelName)
		if channelKey == "" {
			continue
		}
		ratio := row.ModelRatio
		if row.GroupRatio > 0 {
			ratio *= row.GroupRatio
		}
		candidate := SupplierModelRatio{
			ModelName:   row.ModelName,
			Ratio:       ratio,
			Description: strings.TrimSpace(row.Description),
		}
		current, ok := best[channelKey][row.ModelName]
		if !ok || (candidate.Ratio > 0 && (current.Ratio <= 0 || candidate.Ratio < current.Ratio)) {
			if best[channelKey] == nil {
				best[channelKey] = map[string]SupplierModelRatio{}
			}
			best[channelKey][row.ModelName] = candidate
		}
	}
	for channelKey, models := range best {
		for _, item := range models {
			out[channelKey] = append(out[channelKey], item)
		}
		sort.Slice(out[channelKey], func(i, j int) bool { return out[channelKey][i].ModelName < out[channelKey][j].ModelName })
	}
	return out
}

func supplierPlazaGroupCount(plaza []SupplierPlazaModel) int {
	seen := map[string]bool{}
	for _, row := range plaza {
		seen[itemNameKey(row.ChannelName) + "\x00" + row.GroupName] = true
	}
	return len(seen)
}

// SyncOHLaoSupplier 只读拉取 OHLao 的渠道余额与模型倍率，并落一份不可变快照。
// OHLao 仍然是独立服务；画布不直接改它的账号、倍率或调度状态。
func (s *Service) SyncOHLaoSupplier(ctx context.Context, baseURL, token string) (*SupplierSnapshot, error) {
	return s.SyncOHLaoSupplierWithCredentials(ctx, baseURL, token, "", "")
}

// SyncOHLaoSupplierWithCredentials 允许用 OHLao 管理员账号换一个短效 token，
// 避免把会过期的 token 写死在配置里。
func (s *Service) SyncOHLaoSupplierWithCredentials(ctx context.Context, baseURL, token, username, password string) (*SupplierSnapshot, error) {
	baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
	token = strings.TrimSpace(token)
	if baseURL == "" {
		return nil, errors.New("OHLao 地址不能为空")
	}
	if strings.TrimSpace(username) == "" && password == "" {
		// 服务器可以在 ohlao.env 预置管理员账号，优先现场换 token，避免旧 token 过期后整页失联。
		username = strings.TrimSpace(os.Getenv("OHLAO_USERNAME"))
		password = os.Getenv("OHLAO_PASSWORD")
	}
	if strings.TrimSpace(username) != "" && password != "" {
		issued, err := loginOHLao(ctx, baseURL, username, password)
		if err != nil {
			return nil, err
		}
		token = issued
	}
	if token == "" {
		return nil, errors.New("OHLao Token 不能为空")
	}
	parsed, err := url.Parse(baseURL)
	if err != nil || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		return nil, errors.New("OHLao 地址必须是 http(s) URL")
	}

	channels, err := fetchOHLaoChannels(ctx, baseURL, token)
	if err != nil {
		return nil, err
	}
	// 模型广场抓取失败不阻断渠道 / 余额快照；页面会显示「模型目录待同步」。
	plaza, plazaErr := fetchOHLaoModelPlaza(ctx, baseURL, token)
	if plazaErr != nil {
		slog.Warn("OHLao model plaza fetch failed", "err", plazaErr)
	}
	snapshot := &SupplierSnapshot{
		Source:       SupplierSourceOHLao,
		CapturedAt:   time.Now(),
		BaseURL:      baseURL,
		Channels:     make([]SupplierChannelSnapshot, 0, len(channels)),
		ChannelCount: len(channels),
	}
	s.supplierSnapshotMu.Lock()
	snapshot.AutoSyncIntervalMinutes = s.supplierAutoSyncMinutes
	s.supplierSnapshotMu.Unlock()
	if len(plaza) > 0 {
		syncedAt := time.Now()
		snapshot.ModelPlaza = plaza
		snapshot.ModelPlazaCount = len(plaza)
		snapshot.ModelPlazaGroupCount = supplierPlazaGroupCount(plaza)
		snapshot.ModelPlazaSyncedAt = &syncedAt
	}

	// 渠道下的「模型」直接来自模型广场（渠道 × 分组 × 模型），同一模型多个分组取最低有效倍率；
	// 不再读 /api/channels/:id/rates —— 那是倍率监控的分组倍率，不是模型清单。
	modelsByChannel := supplierPlazaModelsByChannel(plaza)
	for _, channel := range channels {
		item := SupplierChannelSnapshot{
			ExternalID:     channel.ID,
			Name:           strings.TrimSpace(channel.Name),
			SiteURL:        strings.TrimSpace(channel.SiteURL),
			Host:           supplierHost(channel.SiteURL),
			Platform:       strings.TrimSpace(channel.Type),
			Balance:        channel.LastBalance,
			Currency:       supplierCurrency(channel.Type, channel.SiteURL),
			HealthLevel:    supplierHealth(channel.LastError, channel.Monitor),
			LastError:      strings.TrimSpace(channel.LastError),
			RateMultiplier: channel.DiscountRate,
			Models:         modelsByChannel[itemNameKey(channel.Name)],
		}
		if item.Models == nil {
			item.Models = []SupplierModelRatio{}
		}
		item.BalanceTier = supplierBalanceTier(item.Balance, item.Currency)
		if item.RateMultiplier <= 0 && len(item.Models) > 0 {
			item.RateMultiplier = item.Models[0].Ratio
		}
		snapshot.Channels = append(snapshot.Channels, item)
	}

	id, idErr := s.repo.NextPrefixedID("sup")
	if idErr != nil || id == "" {
		id = fmt.Sprintf("sup_%d", time.Now().UnixNano())
	}
	if err := s.saveSupplierSync(ctx, id, snapshot); err != nil {
		return nil, err
	}
	s.supplierSnapshotMu.Lock()
	if s.supplierSnapshot == nil || snapshot.CapturedAt.After(s.supplierSnapshot.CapturedAt) {
		s.supplierSnapshot = snapshot
		s.supplierSnapshotAt = time.Now()
	}
	s.supplierSnapshotMu.Unlock()
	// 供给同步完成后刷新自动聚合商品（只追加线路/新建停用商品），后台执行不阻塞同步返回。
	go s.autoAggregateLogicalModels()
	return snapshot, nil
}

// itemNameKey 统一渠道名比较口径（去空格、忽略大小写）。
func itemNameKey(raw string) string {
	return strings.ToLower(strings.TrimSpace(raw))
}

// LatestSupplierSnapshot 返回内存缓存或数据库中最新一份供给快照。
func (s *Service) LatestSupplierSnapshot(ctx context.Context) (*SupplierSnapshot, error) {
	s.supplierSnapshotMu.Lock()
	cached := s.supplierSnapshot
	cachedAt := s.supplierSnapshotAt
	s.supplierSnapshotMu.Unlock()
	if cached != nil && time.Since(cachedAt) < supplierSnapshotTTL {
		return cached, nil
	}

	record, err := s.repo.WithContext(ctx).LatestSupplierSnapshot("ohlao_catalog")
	if err == nil && record == nil {
		record, err = s.repo.WithContext(ctx).LatestSupplierSnapshot(SupplierSourceOHLao)
	}
	if err != nil {
		return nil, err
	}
	if record == nil {
		return &SupplierSnapshot{Source: SupplierSourceOHLao, Channels: []SupplierChannelSnapshot{}}, nil
	}
	// 数据库里没有比内存更新的快照时保留内存版本（内存版带模型广场明细）。
	if cached != nil && !record.CapturedAt.After(cached.CapturedAt) {
		return cached, nil
	}
	var snapshot SupplierSnapshot
	if err := json.Unmarshal([]byte(record.PayloadJSON), &snapshot); err != nil {
		return nil, err
	}
	s.supplierSnapshotMu.Lock()
	s.supplierSnapshot = &snapshot
	s.supplierSnapshotAt = time.Now()
	s.supplierSnapshotMu.Unlock()
	return &snapshot, nil
}

// startOHLaoSupplierAutoSync 后台定时拉取 OHLao 供给与模型广场，页面不再依赖手动按钮。
func (s *Service) startOHLaoSupplierAutoSync() {
	baseURL := strings.TrimSpace(os.Getenv("OHLAO_BASE_URL"))
	if baseURL == "" {
		return
	}
	interval := ohlaoSupplierAutoSyncInterval()
	s.supplierSnapshotMu.Lock()
	s.supplierAutoSyncMinutes = int(interval / time.Minute)
	s.supplierSnapshotMu.Unlock()
	s.runWorkerLoop(func(ctx context.Context) {
		timer := time.NewTimer(15 * time.Second)
		defer timer.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-timer.C:
			}
			if _, err := s.SyncOHLaoSupplier(ctx, baseURL, strings.TrimSpace(os.Getenv("OHLAO_TOKEN"))); err != nil {
				slog.Warn("OHLao supplier auto sync failed", "err", err)
			}
			timer.Reset(interval)
		}
	})
}

func ohlaoSupplierAutoSyncInterval() time.Duration {
	if raw := strings.TrimSpace(os.Getenv("OHLAO_SYNC_INTERVAL_MINUTES")); raw != "" {
		if minutes, err := strconv.Atoi(raw); err == nil && minutes > 0 {
			return time.Duration(minutes) * time.Minute
		}
	}
	return ohlaoSupplierAutoSyncMinutes * time.Minute
}

// SupplierRouteScore 把一条渠道线路映射到供给信号。匹配不到时返回零分且不阻塞路由。
func (s *Service) SupplierRouteScore(ctx context.Context, channel model.ModelChannel, providerModelKey string) SupplierRouteSignal {
	snapshot, err := s.LatestSupplierSnapshot(ctx)
	if err != nil || snapshot == nil || len(snapshot.Channels) == 0 {
		return SupplierRouteSignal{}
	}
	host := supplierHost(channel.BaseURL)
	if host == "" {
		return SupplierRouteSignal{}
	}
	for _, item := range snapshot.Channels {
		if item.Host == "" || !strings.EqualFold(item.Host, host) {
			continue
		}
		signal := SupplierRouteSignal{
			Matched:        true,
			ChannelName:    item.Name,
			Host:           item.Host,
			Balance:        item.Balance,
			Currency:       item.Currency,
			BalanceTier:    item.BalanceTier,
			RateMultiplier: item.RateMultiplier,
			HealthLevel:    item.HealthLevel,
		}
		for _, modelRate := range item.Models {
			if strings.EqualFold(modelRate.ModelName, strings.TrimSpace(providerModelKey)) {
				signal.ModelRatio = modelRate.Ratio
				break
			}
		}
		if signal.ModelRatio <= 0 {
			signal.ModelRatio = item.RateMultiplier
		}
		signal.Score, signal.Reason = supplierSignalScore(signal, snapshot.CapturedAt)
		return signal
	}
	return SupplierRouteSignal{}
}

func loginOHLao(ctx context.Context, baseURL, username, password string) (string, error) {
	requestCtx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	payload, err := json.Marshal(map[string]any{
		"username":    strings.TrimSpace(username),
		"password":    password,
		"remember_me": true,
	})
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(requestCtx, http.MethodPost, strings.TrimRight(baseURL, "/")+"/api/auth/login", strings.NewReader(string(payload)))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	resp, err := (&http.Client{Timeout: 12 * time.Second}).Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return "", err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("OHLao 登录失败 HTTP %d：%s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	var parsed struct {
		Data struct {
			Token string `json:"token"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return "", fmt.Errorf("OHLao 登录返回不是有效 JSON：%w", err)
	}
	if strings.TrimSpace(parsed.Data.Token) == "" {
		return "", errors.New("OHLao 登录没有返回 token")
	}
	return parsed.Data.Token, nil
}

func fetchOHLaoChannels(ctx context.Context, baseURL, token string) ([]ohlaoChannel, error) {
	var payload struct {
		Data []ohlaoChannel `json:"data"`
	}
	if err := getOHLaoJSON(ctx, baseURL, "/api/channels", token, &payload); err != nil {
		return nil, err
	}
	return payload.Data, nil
}

func getOHLaoJSON(ctx context.Context, baseURL, path, token string, target any) error {
	requestCtx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(requestCtx, http.MethodGet, strings.TrimRight(baseURL, "/")+path, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "application/json")
	resp, err := (&http.Client{Timeout: 12 * time.Second}).Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("OHLao 返回 HTTP %d：%s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	if err := json.Unmarshal(body, target); err != nil {
		return fmt.Errorf("OHLao 返回不是有效 JSON：%w", err)
	}
	return nil
}

func supplierHost(raw string) string {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return ""
	}
	host := strings.ToLower(strings.TrimSpace(parsed.Hostname()))
	return strings.TrimPrefix(host, "www.")
}

func supplierCurrency(channelType, siteURL string) string {
	lower := strings.ToLower(channelType + " " + siteURL)
	if strings.Contains(lower, "sub2api") || strings.Contains(lower, "usd") {
		return "USD"
	}
	return "CNY"
}

func supplierHealth(lastError string, monitor bool) string {
	if strings.TrimSpace(lastError) != "" {
		return "warning"
	}
	if !monitor {
		return "unknown"
	}
	return "healthy"
}

func supplierBalanceTier(balance *float64, currency string) string {
	if balance == nil {
		return "unknown"
	}
	value := *balance
	critical, low, healthy := 10.0, 50.0, 200.0
	if strings.EqualFold(currency, "USD") {
		critical, low, healthy = 2, 10, 30
	}
	switch {
	case value <= critical:
		return "critical"
	case value <= low:
		return "low"
	case value <= healthy:
		return "healthy"
	default:
		return "rich"
	}
}

func supplierSignalScore(signal SupplierRouteSignal, capturedAt time.Time) (float64, string) {
	score := 0.0
	reasons := make([]string, 0, 4)
	switch signal.BalanceTier {
	case "rich":
		score += 40
		reasons = append(reasons, "余额充足")
	case "healthy":
		score += 30
		reasons = append(reasons, "余额健康")
	case "low":
		score += 10
		reasons = append(reasons, "余额偏低")
	case "critical":
		score += 0
		reasons = append(reasons, "余额临界")
	default:
		score += 15
		reasons = append(reasons, "余额未知")
	}
	if signal.ModelRatio > 0 {
		rateScore := (0.60 - signal.ModelRatio) / 0.25 * 30
		if rateScore < 0 {
			rateScore = 0
		}
		if rateScore > 30 {
			rateScore = 30
		}
		score += rateScore
		reasons = append(reasons, fmt.Sprintf("倍率 %.3f", signal.ModelRatio))
	}
	switch signal.HealthLevel {
	case "healthy":
		score += 20
	case "warning":
		score += 8
		reasons = append(reasons, "上游有告警")
	default:
		score += 10
	}
	if !capturedAt.IsZero() {
		age := time.Since(capturedAt)
		switch {
		case age < 10*time.Minute:
			score += 10
		case age < time.Hour:
			score += 5
		default:
			reasons = append(reasons, "快照偏旧")
		}
	}
	if score > 100 {
		score = 100
	}
	return score, strings.Join(reasons, " · ")
}

// selectLogicalRoute 在原有 priority 过滤之后，把 OHLao 的余额/倍率/健康分
// 作为二级排序。没有供给快照时完全退回原有的权重随机，不改变既有行为。
func (s *Service) selectLogicalRoute(ctx context.Context, routes []cachedLogicalRoute) cachedLogicalRoute {
	if len(routes) <= 1 {
		if len(routes) == 1 {
			return routes[0]
		}
		return cachedLogicalRoute{}
	}
	type scoredRoute struct {
		route  cachedLogicalRoute
		signal SupplierRouteSignal
	}
	scored := make([]scoredRoute, 0, len(routes))
	matched := 0
	for _, route := range routes {
		signal := s.SupplierRouteScore(ctx, route.Channel, route.ChannelModel.ProviderModelKey)
		if signal.Matched {
			matched++
		}
		scored = append(scored, scoredRoute{route: route, signal: signal})
	}
	if matched == 0 {
		return weightedRoute(routes)
	}
	sort.SliceStable(scored, func(i, j int) bool {
		return scored[i].signal.Score > scored[j].signal.Score
	})
	best := scored[0].signal.Score
	candidates := make([]cachedLogicalRoute, 0, 3)
	for _, item := range scored {
		if !item.signal.Matched {
			continue
		}
		if len(candidates) >= 3 || item.signal.Score < best-10 {
			break
		}
		candidates = append(candidates, item.route)
	}
	if len(candidates) == 0 {
		return weightedRoute(routes)
	}
	return weightedRoute(candidates)
}

func (s *Service) IdempotencyRecord(ctx context.Context, fingerprint string) (*model.IdempotencyRecord, error) {
	return s.repo.WithContext(ctx).IdempotencyRecord(fingerprint)
}

func (s *Service) SaveIdempotencyRecord(ctx context.Context, record *model.IdempotencyRecord) error {
	return s.repo.WithContext(ctx).SaveIdempotencyRecord(record)
}

func (s *Service) DeleteExpiredIdempotencyRecords(ctx context.Context, now time.Time) error {
	return s.repo.WithContext(ctx).DeleteExpiredIdempotencyRecords(now)
}

func (s *Service) ListSupplierSnapshots(ctx context.Context, limit int) ([]SupplierSnapshotSummary, error) {	records, err := s.repo.WithContext(ctx).ListSupplierSnapshots(SupplierSourceOHLao, limit)
	if err != nil {
		return nil, err
	}
	result := make([]SupplierSnapshotSummary, 0, len(records))
	for _, record := range records {
		var history SupplierSnapshotSummary
		if err := json.Unmarshal([]byte(record.PayloadJSON), &history); err != nil {
			return nil, err
		}
		result = append(result, SupplierSnapshotSummary{
			DelistingAlerts: history.DelistingAlerts,
			ID:           record.ID,
			Source:       record.Source,
			CapturedAt:   record.CapturedAt,
			ChannelCount: record.ChannelCount,
			CreatedAt:    record.CreatedAt,
		})
	}
	return result, nil
}

// AdminModelCapabilities 返回后台“模型能力矩阵”：每个公开模型的有效输入/参数约束，
// 以及每条供应线路的独立能力、区域和 OHLao 供给信号。
func (s *Service) AdminModelCapabilities(actor *model.User, capability string) ([]ModelCapabilityMatrixItem, error) {
	models, err := s.AdminLogicalModels(actor)
	if err != nil {
		return nil, err
	}
	capability = normalizeCapability(capability)
	result := make([]ModelCapabilityMatrixItem, 0, len(models))
	for _, item := range models {
		if capability != "" && normalizeCapability(item.Capability) != capability {
			continue
		}
		matrix := ModelCapabilityMatrixItem{
			ID:         item.ID,
			Name:       item.Name,
			Capability: item.Capability,
			Available:  item.Available,
			Regions:    []string{},
			Inputs:     item.CapabilitySpec.Inputs,
			Options:    item.CapabilitySpec.Options,
			Routes:     make([]ModelCapabilityMatrixRoute, 0, len(item.Routes)),
		}
		if matrix.Inputs == nil {
			matrix.Inputs = map[string]InputConstraint{}
		}
		if matrix.Options == nil {
			matrix.Options = map[string]OptionConstraint{}
		}
		seenRegions := map[string]bool{}
		for _, route := range item.Routes {
			if route.CapabilitySpec.Region != "" && !seenRegions[route.CapabilitySpec.Region] {
				seenRegions[route.CapabilitySpec.Region] = true
				matrix.Regions = append(matrix.Regions, route.CapabilitySpec.Region)
			}
			matrix.Routes = append(matrix.Routes, ModelCapabilityMatrixRoute{
				RouteID:          route.ID,
				ChannelID:        route.ChannelID,
				ChannelModelID:   route.ChannelModelID,
				ChannelModelName: route.ChannelModelName,
				ProviderModelKey: route.ProviderModelKey,
				Enabled:          route.Enabled,
				Available:        route.Available,
				Priority:         route.Priority,
				Weight:           route.Weight,
				Region:           route.CapabilitySpec.Region,
				Inputs:           route.CapabilitySpec.Inputs,
				Options:          route.CapabilitySpec.Options,
				Supplier:         route.Supplier,
			})
		}
		result = append(result, matrix)
	}
	if len(result) == 0 {
		// 画布还没有配置公开模型时，能力矩阵直接展示 OHLao 模型广场（上游模型目录），
		// 一行 = 一个上游模型，线路 = 提供它的渠道 × 分组。
		result = s.capabilitiesFromPlaza(context.Background())
	}
	return result, nil
}

func (s *Service) capabilitiesFromPlaza(ctx context.Context) []ModelCapabilityMatrixItem {
	snapshot, err := s.LatestSupplierSnapshot(ctx)
	if err != nil || snapshot == nil || len(snapshot.ModelPlaza) == 0 {
		return nil
	}
	channels := make(map[string]SupplierChannelSnapshot, len(snapshot.Channels))
	for _, channel := range snapshot.Channels {
		channels[itemNameKey(channel.Name)] = channel
	}
	byModel := map[string]*ModelCapabilityMatrixItem{}
	order := make([]string, 0, 64)
	for _, row := range snapshot.ModelPlaza {
		item, ok := byModel[row.ModelName]
		if !ok {
			capability := row.Category
			if capability == "" {
				capability = "text"
			}
			item = &ModelCapabilityMatrixItem{
				ID:         "upstream:" + row.ModelName,
				Name:       row.ModelName,
				Capability: capability,
				Available:  true,
				Regions:    []string{},
				Inputs:     map[string]InputConstraint{},
				Options:    map[string]OptionConstraint{},
				Routes:     make([]ModelCapabilityMatrixRoute, 0, 2),
			}
			byModel[row.ModelName] = item
			order = append(order, row.ModelName)
		}
		channel := channels[itemNameKey(row.ChannelName)]
		signal := SupplierRouteSignal{
			Matched:        channel.Name != "",
			ChannelName:    channel.Name,
			Host:           channel.Host,
			Balance:        channel.Balance,
			Currency:       channel.Currency,
			BalanceTier:    channel.BalanceTier,
			RateMultiplier: channel.RateMultiplier,
			HealthLevel:    channel.HealthLevel,
		}
		ratio := row.ModelRatio
		if row.GroupRatio > 0 {
			ratio *= row.GroupRatio
		}
		signal.ModelRatio = ratio
		if signal.ModelRatio <= 0 {
			signal.ModelRatio = channel.RateMultiplier
		}
		signal.Score, signal.Reason = supplierSignalScore(signal, snapshot.CapturedAt)
		item.Routes = append(item.Routes, ModelCapabilityMatrixRoute{
			RouteID:          row.ChannelName + " / " + row.GroupName,
			ChannelID:        row.ChannelName,
			ChannelModelName: row.GroupName,
			ProviderModelKey: row.ModelName,
			Enabled:          true,
			Available:        true,
			Inputs:           map[string]InputConstraint{},
			Options:          map[string]OptionConstraint{},
			Supplier:         signal,
		})
	}
	sort.Strings(order)
	out := make([]ModelCapabilityMatrixItem, 0, len(order))
	for _, name := range order {
		out = append(out, *byModel[name])
	}
	return out
}
