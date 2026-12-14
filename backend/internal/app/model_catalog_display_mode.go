package app

import (
	"encoding/json"
	"strings"
	"time"

	"yingce/backend/internal/model"
)

// 前台模型选择器的展示形态。channel 是画布既有形态（一级渠道、二级渠道内模型），
// product 是商品形态（一级官方模型名、二级售卖方式：按秒 / 按条·满血 …）。
// 该开关只影响目录读模型和前端分组，不改变路由、计费与请求链路。
const ModelCatalogDisplayModeKey = "model_catalog_display_mode_v1"

const (
	ModelCatalogDisplayModeChannel = "channel"
	ModelCatalogDisplayModeProduct = "product"
)

type ModelCatalogDisplayModeSetting struct {
	Mode string `json:"mode"`
}

type modelCatalogDisplayModeValue struct {
	Mode string `json:"mode"`
}

func normalizeModelCatalogDisplayMode(mode string) string {
	if strings.TrimSpace(mode) == ModelCatalogDisplayModeProduct {
		return ModelCatalogDisplayModeProduct
	}
	return ModelCatalogDisplayModeChannel
}

// publicModelCatalogDisplayMode 读不到或损坏时一律回落到历史形态，保证默认行为不变。
func (s *Service) publicModelCatalogDisplayMode() string {
	setting, err := s.repo.SystemSettingOptional(ModelCatalogDisplayModeKey)
	if err != nil || setting == nil || strings.TrimSpace(setting.ValueJSON) == "" {
		return ModelCatalogDisplayModeChannel
	}
	var value modelCatalogDisplayModeValue
	if err := json.Unmarshal([]byte(setting.ValueJSON), &value); err != nil {
		return ModelCatalogDisplayModeChannel
	}
	return normalizeModelCatalogDisplayMode(value.Mode)
}

func (s *Service) AdminModelCatalogDisplayMode(actor *model.User) (ModelCatalogDisplayModeSetting, error) {
	if err := s.RequireAdmin(actor); err != nil {
		return ModelCatalogDisplayModeSetting{}, err
	}
	return ModelCatalogDisplayModeSetting{Mode: s.publicModelCatalogDisplayMode()}, nil
}

func (s *Service) UpdateModelCatalogDisplayMode(actor *model.User, mode string) (ModelCatalogDisplayModeSetting, error) {
	if err := s.RequireAdmin(actor); err != nil {
		return ModelCatalogDisplayModeSetting{}, err
	}
	normalized := strings.TrimSpace(mode)
	if normalized != ModelCatalogDisplayModeChannel && normalized != ModelCatalogDisplayModeProduct {
		return ModelCatalogDisplayModeSetting{}, BadAuthRequest("展示形态只能是 channel 或 product")
	}
	encoded, err := json.Marshal(modelCatalogDisplayModeValue{Mode: normalized})
	if err != nil {
		return ModelCatalogDisplayModeSetting{}, err
	}
	setting := model.SystemSetting{Key: ModelCatalogDisplayModeKey, ValueJSON: string(encoded), UpdatedBy: actor.ID, UpdatedAt: time.Now()}
	if current, currentErr := s.repo.SystemSettingOptional(ModelCatalogDisplayModeKey); currentErr == nil && current != nil {
		setting.CreatedAt = current.CreatedAt
	}
	if err := s.repo.SaveSystemSetting(&setting); err != nil {
		return ModelCatalogDisplayModeSetting{}, err
	}
	if err := s.appendAdminAudit(actor, "model_catalog.display_mode", "system_setting", ModelCatalogDisplayModeKey, "切换前台模型展示形态", map[string]any{"mode": normalized}); err != nil {
		return ModelCatalogDisplayModeSetting{}, err
	}
	return ModelCatalogDisplayModeSetting{Mode: normalized}, nil
}