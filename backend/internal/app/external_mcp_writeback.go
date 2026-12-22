package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"gorm.io/gorm"

	"yingce/backend/internal/kernel"
	"yingce/backend/internal/model"
)

// CompleteExternalMCPMediaTask 把外部 Agent 通过 Canvas MCP 提交的生成任务结果回写到节点。
// 复用云 Agent 的写回逻辑（状态、错误信息、资源地址、storageKey、宽高），保证两种入口产物一致。
func (s *Service) CompleteExternalMCPMediaTask(userID, canvasID, nodeID, taskID string) error {
	userID = strings.TrimSpace(userID)
	canvasID = strings.TrimSpace(canvasID)
	nodeID = strings.TrimSpace(nodeID)
	taskID = strings.TrimSpace(taskID)
	if userID == "" || canvasID == "" || nodeID == "" || taskID == "" {
		return BadAuthRequest("缺少任务回写参数")
	}
	task, err := s.repo.TaskForUser(userID, taskID)
	if err != nil {
		return err
	}
	if task.Status != model.TaskStatusSucceeded && task.Status != model.TaskStatusFailed && task.Status != model.TaskStatusCancelled {
		return nil
	}
	policy, err := s.RuntimePolicy()
	if err != nil {
		return err
	}
	_, err = completeCloudAgentMediaNode(s.repo, userID, canvasID, nodeID, task, policy)
	return err
}

// EnsureExternalMCPResourceAsset 确保外部 MCP 写入的媒体节点引用的是已登记的素材：
// 优先复用 bridge 上传时创建的素材记录，找不到则按同一结构补建，并返回资源元信息供节点补齐宽高。
func (s *Service) EnsureExternalMCPResourceAsset(userID, resourceID, kind, title string) (*model.Asset, *model.Resource, error) {
	userID = strings.TrimSpace(userID)
	resourceID = strings.TrimSpace(resourceID)
	kind = strings.ToLower(strings.TrimSpace(kind))
	if userID == "" || resourceID == "" {
		return nil, nil, BadAuthRequest("缺少资源或账号信息")
	}
	if kind != "image" && kind != "video" && kind != "audio" {
		return nil, nil, BadAuthRequest("仅图片、视频、音频节点需要关联素材库")
	}
	resource, err := s.repo.ResourceForUser(userID, resourceID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil, NotFound("引用的本地素材不存在或不属于当前账号")
		}
		return nil, nil, err
	}
	if resource.Status != model.ResourceStatusReady {
		return nil, nil, BadAuthRequest("引用的本地素材尚未就绪，请稍后重试")
	}
	if !strings.HasPrefix(resource.MimeType, kind+"/") {
		return nil, nil, BadAuthRequest(fmt.Sprintf("素材类型不匹配：节点为 %s，资源为 %s", kind, resource.MimeType))
	}
	if existing, findErr := s.repo.AssetForUserResource(userID, resourceID, kind); findErr == nil && existing != nil {
		return existing, resource, nil
	} else if findErr != nil && !errors.Is(findErr, gorm.ErrRecordNotFound) {
		return nil, nil, findErr
	}
	title = strings.TrimSpace(title)
	if title == "" {
		title = "MCP 上传素材"
	}
	now := time.Now().UTC()
	fileURL := "/api/resources/" + resourceID + "/file"
	data := map[string]any{
		"storageKey": "resource:" + resourceID,
		"bytes":      resource.Size,
		"mimeType":   resource.MimeType,
	}
	if kind == "image" {
		data["dataUrl"] = fileURL
		data["width"] = resource.Width
		data["height"] = resource.Height
	} else {
		data["url"] = fileURL
		if kind == "video" {
			data["width"] = resource.Width
			data["height"] = resource.Height
		}
	}
	payload := map[string]any{
		"id":       "asset_mcp_" + kernel.NewID(),
		"kind":     kind,
		"title":    title,
		"category": model.AssetCategoryMaterial,
		"status":   model.AssetVersionStatusConfirmed,
		"coverUrl": func() string {
			if kind == "image" {
				return fileURL
			}
			return ""
		}(),
		"tags":      []string{"MCP 上传"},
		"data":      data,
		"createdAt": now.Format(time.RFC3339Nano),
		"updatedAt": now.Format(time.RFC3339Nano),
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return nil, nil, err
	}
	summary, err := s.UpsertUserAsset(userID, raw)
	if err != nil {
		return nil, nil, err
	}
	asset, err := s.repo.AssetForUser(userID, summary.ID)
	if err != nil {
		return nil, nil, err
	}
	return asset, resource, nil
}
