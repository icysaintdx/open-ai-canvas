package handler

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"yingce/backend/internal/kernel"
	"yingce/backend/internal/model"
	"yingce/backend/internal/service"
)

var externalTaskWritebackOnce sync.Map

type externalMCPAuth struct {
	UserID  string
	TokenID string
	Scopes  []string
}

type externalMCPAuthContextKey struct{}

type externalCanvasNodeInput struct {
	ClientID   string         `json:"clientId,omitempty" jsonschema:"可选，本次调用内的临时引用名；连接线可用它指向新节点"`
	ID         string         `json:"id,omitempty" jsonschema:"可选，自定义节点 ID；不填自动生成"`
	Type       string         `json:"type" jsonschema:"节点类型：text、image、video、audio、script、batch-table、frame 等"`
	Title      string         `json:"title,omitempty" jsonschema:"节点标题"`
	Content    string         `json:"content,omitempty" jsonschema:"文本/脚本节点的正文，或 image/video/audio 节点的显示 URL"`
	URL        string         `json:"url,omitempty" jsonschema:"图片、视频、音频的外部访问地址"`
	StorageKey string         `json:"storageKey,omitempty" jsonschema:"画布资源标识，例如 resource:<id>；本地文件请先通过画布 MCP 的 canvas_upload_file 上传获得"`
	AssetID    string         `json:"assetId,omitempty" jsonschema:"素材库登记 ID；本地文件上传 tool 会返回。不填时服务端会按 storageKey 自动复用或登记素材"`
	Prompt     string         `json:"prompt,omitempty" jsonschema:"节点提示词；可放在 metadata.prompt"`
	X          *float64       `json:"x,omitempty" jsonschema:"可选，节点 X 坐标；不填自动网格排布"`
	Y          *float64       `json:"y,omitempty" jsonschema:"可选，节点 Y 坐标；不填自动网格排布"`
	Width      float64        `json:"width,omitempty" jsonschema:"可选，节点宽度"`
	Height     float64        `json:"height,omitempty" jsonschema:"可选，节点高度"`
	Metadata   map[string]any `json:"metadata,omitempty" jsonschema:"附加节点 metadata，可包含模型、状态、尺寸等字段"`
}

type externalCanvasConnectionInput struct {
	ID           string `json:"id,omitempty"`
	FromNodeID   string `json:"fromNodeId,omitempty" jsonschema:"起点节点 ID（已有节点或本次节点显式 ID）"`
	FromClientID string `json:"fromClientId,omitempty" jsonschema:"起点节点的 clientId（本次新增节点）"`
	ToNodeID     string `json:"toNodeId,omitempty" jsonschema:"终点节点 ID（已有节点或本次节点显式 ID）"`
	ToClientID   string `json:"toClientId,omitempty" jsonschema:"终点节点的 clientId（本次新增节点）"`
	FromHandleID string `json:"fromHandleId,omitempty"`
	ToHandleID   string `json:"toHandleId,omitempty"`
	Relation     string `json:"relation,omitempty"`
}

type externalCanvasListInput struct{}

type externalCanvasGetInput struct {
	CanvasID string `json:"canvasId" jsonschema:"画布 ID"`
}

type externalCanvasCreateInput struct {
	CanvasID    string                          `json:"canvasId,omitempty" jsonschema:"可选，自定义画布 ID；不填自动生成"`
	Title       string                          `json:"title,omitempty" jsonschema:"画布标题"`
	Nodes       []externalCanvasNodeInput       `json:"nodes,omitempty" jsonschema:"初始节点列表，可一次批量创建分镜/脚本/素材节点"`
	Connections []externalCanvasConnectionInput `json:"connections,omitempty" jsonschema:"初始连线列表，可引用 nodes 的 clientId"`
}

type externalCanvasAddNodesInput struct {
	CanvasID    string                          `json:"canvasId" jsonschema:"目标画布 ID"`
	Nodes       []externalCanvasNodeInput       `json:"nodes" jsonschema:"要批量创建的节点列表"`
	Connections []externalCanvasConnectionInput `json:"connections,omitempty" jsonschema:"要批量创建的连线列表"`
	MutationID  string                          `json:"mutationId,omitempty" jsonschema:"可选幂等 mutationId"`
}

type externalCanvasApplyOpsInput struct {
	CanvasID     string           `json:"canvasId" jsonschema:"目标画布 ID"`
	MutationID   string           `json:"mutationId,omitempty" jsonschema:"可选幂等 mutationId"`
	BaseRevision *int64           `json:"baseRevision,omitempty" jsonschema:"可选，画布版本号；服务端并发冲突时会返回错误"`
	Operations   []map[string]any `json:"operations" jsonschema:"画布原始 operations 数组，支持 create_node、patch_node、remove_node、create_connection、update_connection、remove_connection、set_field、create_canvas；patch_node 缺少 before 时服务端会按当前节点自动补齐"`
}

type externalMediaRefInput struct {
	NodeID     string `json:"nodeId,omitempty" jsonschema:"引用画布中某个节点作为参考素材（自动读取该节点 storageKey/url）"`
	URL        string `json:"url,omitempty" jsonschema:"可直接访问的参考素材 URL"`
	StorageKey string `json:"storageKey,omitempty" jsonschema:"已上传资源的 storageKey，例如 resource:<id>"`
	Name       string `json:"name,omitempty"`
	Type       string `json:"type,omitempty"`
	ID         string `json:"id,omitempty"`
	Role       string `json:"role,omitempty" jsonschema:"参考角色，可选 first_frame、last_frame、reference 等"`
	SlotKey    string `json:"slotKey,omitempty"`
}

type externalGenerateMediaInput struct {
	CanvasID              string                  `json:"canvasId" jsonschema:"画布 ID"`
	Model                 string                  `json:"model" jsonschema:"模型 ID/名称；可从 model_catalog 工具查询，例如 gpt-image-2、seedream-5.5、seedance-2.5"`
	Prompt                string                  `json:"prompt" jsonschema:"生成提示词；参考图/角色描述请写清主体和用途"`
	Mode                  string                  `json:"mode,omitempty" jsonschema:"可选：image 或 video；不填按模型能力推断"`
	NodeID                string                  `json:"nodeId,omitempty" jsonschema:"可选，把结果写回已有节点；不填会自动创建新节点"`
	Title                 string                  `json:"title,omitempty" jsonschema:"新节点标题或素材标题"`
	Operation             string                  `json:"operation,omitempty" jsonschema:"可选，指定视频/图片 operation，例如 text_to_video、image_to_video、reference_to_video"`
	X                     *float64                `json:"x,omitempty"`
	Y                     *float64                `json:"y,omitempty"`
	Size                  string                  `json:"size,omitempty" jsonschema:"图片尺寸/比例，例如 9:16、16:9、1:1 或 1024x1024（以模型支持为准）"`
	Quality               string                  `json:"quality,omitempty"`
	ImageResolution       string                  `json:"imageResolution,omitempty" jsonschema:"图片分辨率档位，例如 1K、2K、4K"`
	Count                 int                     `json:"count,omitempty" jsonschema:"图片生成数量；默认 1"`
	DurationSeconds       float64                 `json:"durationSeconds,omitempty" jsonschema:"视频时长（秒）"`
	Resolution            string                  `json:"resolution,omitempty" jsonschema:"视频分辨率档位，例如 720p、1080p、2K"`
	GenerateAudio         *bool                   `json:"generateAudio,omitempty" jsonschema:"视频是否生成音频"`
	Watermark             *bool                   `json:"watermark,omitempty" jsonschema:"是否保留水印"`
	Seed                  *int                    `json:"seed,omitempty"`
	ReferenceImages       []externalMediaRefInput `json:"referenceImages,omitempty" jsonschema:"参考图列表；可直接引用画布节点 nodeId 或已上传 storageKey/url"`
	ReferenceVideos       []externalMediaRefInput `json:"referenceVideos,omitempty" jsonschema:"参考视频列表"`
	ReferenceAudios       []externalMediaRefInput `json:"referenceAudios,omitempty" jsonschema:"参考音频列表"`
	ConnectFromNodeIDs    []string                `json:"connectFromNodeIds,omitempty" jsonschema:"可选，为自动创建的新节点添加这些已有节点到新节点的连线"`
	Metadata              map[string]any          `json:"metadata,omitempty" jsonschema:"附加到任务 metadata 的字段"`
	IdempotencyKey        string                  `json:"idempotencyKey,omitempty" jsonschema:"可选幂等键"`
	MaxChargeMicrocredits *int64                  `json:"maxChargeMicrocredits,omitempty" jsonschema:"可选，单任务最大扣费上限（微积分）"`
}

type externalGenerateBatchInput struct {
	CanvasID string                       `json:"canvasId" jsonschema:"画布 ID"`
	Items    []externalGenerateMediaInput `json:"items" jsonschema:"批量生成任务列表；每个 item 至少填写 prompt 和 model"`
}

type externalTaskInput struct {
	TaskID string `json:"taskId" jsonschema:"任务 ID"`
}

type externalTaskWaitInput struct {
	TaskID         string `json:"taskId" jsonschema:"任务 ID"`
	TimeoutSeconds int    `json:"timeoutSeconds,omitempty" jsonschema:"最多等待秒数，默认 30，最大 180"`
}

type externalTaskListInput struct {
	CanvasID string `json:"canvasId,omitempty" jsonschema:"可选，按画布过滤"`
	Limit    int    `json:"limit,omitempty" jsonschema:"最多返回条数，默认 20，最大 100"`
}

type externalModelCatalogInput struct {
	Mode string `json:"mode,omitempty" jsonschema:"可选过滤：image 或 video"`
}

type externalResolvedModel struct {
	LogicalModelID string
	ModelRef       string
	ChannelID      string
	ModelKey       string
	Protocol       string
	Mode           string
	Name           string
	OptionName     string
}

func RegisterExternalMCPRoutes(api *gin.RouterGroup, svc *service.Service) {
	streamable := mcp.NewStreamableHTTPHandler(func(req *http.Request) *mcp.Server {
		auth, ok := req.Context().Value(externalMCPAuthContextKey{}).(externalMCPAuth)
		if !ok || strings.TrimSpace(auth.UserID) == "" {
			return nil
		}
		return buildExternalMCPServer(svc, auth)
		// 反向代理到 127.0.0.1:8095 时会保留公网 Host（canvas.isaint.cc），
		// 而 SDK 的默认 DNS Rebinding 保护会把这种 loopback 连接误判为非法 Host。
		// 该端点使用个人 API Token Bearer 鉴权且仅经 Nginx 对外提供，因此关闭这项仅面向本机浏览器的保护。
	}, &mcp.StreamableHTTPOptions{Stateless: true, JSONResponse: true, DisableLocalhostProtection: true})

	api.Any("/external/mcp", func(c *gin.Context) {
		user, tokenID, scopes, ok := canvasAPITokenUser(c)
		if !ok || user == nil {
			fail(c, http.StatusUnauthorized, errors.New("外部画布 MCP 需要使用 Canvas API Token（Authorization: Bearer yc_...）"))
			return
		}
		ctx := context.WithValue(c.Request.Context(), externalMCPAuthContextKey{}, externalMCPAuth{UserID: user.ID, TokenID: tokenID, Scopes: scopes})
		streamable.ServeHTTP(c.Writer, c.Request.WithContext(ctx))
	})
}

func buildExternalMCPServer(svc *service.Service, auth externalMCPAuth) *mcp.Server {
	server := mcp.NewServer(&mcp.Implementation{Name: "yingce-canvas", Version: "1.0.0"}, nil)
	addExternalTool(server, auth, "canvas_list", "列出当前账号的画布（ID、标题、更新时间）。外部 Agent 可先用它找到目标画布 ID。", service.CanvasAPIScopeCanvasRead, func(ctx context.Context, input externalCanvasListInput) (any, error) {
		return canvasListTool(svc, auth)
	})
	addExternalTool(server, auth, "canvas_get", "读取画布完整文档（节点、连线、metadata）。建议大画布先用 canvas_list 找到 ID；修改前先读取避免覆盖。", service.CanvasAPIScopeCanvasRead, func(ctx context.Context, input externalCanvasGetInput) (any, error) {
		return canvasGetTool(svc, auth, input)
	})
	addExternalTool(server, auth, "canvas_create", "创建新画布，并可一次批量创建初始节点和连线（分镜脚本、文字节点、图片节点等）。", service.CanvasAPIScopeCanvasWrite, func(ctx context.Context, input externalCanvasCreateInput) (any, error) {
		return canvasCreateTool(svc, auth, input)
	})
	addExternalTool(server, auth, "canvas_add_nodes", "向画布批量添加节点与连线，自动网格排布，适合把反重力/Codex/WorkBuddy 中拆好的分镜或脚本批量落到画布。", service.CanvasAPIScopeCanvasWrite, func(ctx context.Context, input externalCanvasAddNodesInput) (any, error) {
		return canvasAddNodesTool(svc, auth, input)
	})
	addExternalTool(server, auth, "canvas_apply_ops", "对画布执行批量原始 operations（create_node、patch_node、remove_node、create_connection、update_connection、set_field 等），最多 500 项；patch_node 缺少 before 时自动按当前节点补齐。", service.CanvasAPIScopeCanvasWrite, func(ctx context.Context, input externalCanvasApplyOpsInput) (any, error) {
		return canvasApplyOpsTool(svc, auth, input)
	})
	addExternalTool(server, auth, "model_catalog", "查询当前账号可用的画布生图/生视频模型目录及能力参数，返回可传给 generate_media 的模型 ID。", service.CanvasAPIScopeCanvasRead, func(ctx context.Context, input externalModelCatalogInput) (any, error) {
		return modelCatalogTool(svc, auth, input)
	})
	addExternalTool(server, auth, "generate_media", "在画布中提交一次生图或生视频任务：自动新建节点（或写回指定 nodeId）、绑定 taskId，并复用画布计费/模型路由。任务完成后前端加载画布会自动回写结果。", service.CanvasAPIScopeMediaGenerate, func(ctx context.Context, input externalGenerateMediaInput) (any, error) {
		return generateMediaTool(svc, auth, input)
	})
	addExternalTool(server, auth, "generate_batch", "批量提交生图/生视频任务：一次传入多个 item，自动批量创建对应节点并提交任务，返回每个 item 的 nodeId/taskId 或错误。", service.CanvasAPIScopeMediaGenerate, func(ctx context.Context, input externalGenerateBatchInput) (any, error) {
		return generateBatchTool(svc, auth, input)
	})
	addExternalTool(server, auth, "task_status", "查询生成任务当前状态、进度和结果（含 storageKey/url 等 result 信息）。", service.CanvasAPIScopeTaskRead, func(ctx context.Context, input externalTaskInput) (any, error) {
		return taskStatusTool(svc, auth, input)
	})
	addExternalTool(server, auth, "task_wait", "等待任务完成（默认最多 30 秒，可设 timeoutSeconds），返回最终状态和结果，适合脚本轮询。", service.CanvasAPIScopeTaskRead, func(ctx context.Context, input externalTaskWaitInput) (any, error) {
		return taskWaitTool(svc, auth, input)
	})
	addExternalTool(server, auth, "task_list", "列出当前账号最近的生成任务，可按 canvasId 过滤，用于查看批量任务进度。", service.CanvasAPIScopeTaskRead, func(ctx context.Context, input externalTaskListInput) (any, error) {
		return taskListTool(svc, auth, input)
	})
	return server
}

func addExternalTool[In any](server *mcp.Server, auth externalMCPAuth, name, description, scope string, fn func(context.Context, In) (any, error)) {
	mcp.AddTool(server, &mcp.Tool{Name: name, Description: description}, func(ctx context.Context, req *mcp.CallToolRequest, input In) (*mcp.CallToolResult, any, error) {
		if scope != "" && !service.CanvasAPITokenAllows(auth.Scopes, scope) {
			return nil, nil, fmt.Errorf("当前 Canvas API Token 缺少权限：%s", scope)
		}
		result, err := fn(ctx, input)
		if err != nil {
			return nil, nil, err
		}
		return nil, result, nil
	})
}

func canvasListTool(svc *service.Service, auth externalMCPAuth) (any, error) {
	items, err := svc.UserCanvasProjectSummaries(auth.UserID)
	if err != nil {
		return nil, err
	}
	return map[string]any{"items": items}, nil
}

func canvasGetTool(svc *service.Service, auth externalMCPAuth, input externalCanvasGetInput) (any, error) {
	if strings.TrimSpace(input.CanvasID) == "" {
		return nil, errors.New("canvasId 不能为空")
	}
	raw, err := svc.UserCanvasProject(auth.UserID, input.CanvasID)
	if err != nil {
		return nil, err
	}
	return map[string]any{"canvasId": input.CanvasID, "project": json.RawMessage(raw)}, nil
}

func canvasCreateTool(svc *service.Service, auth externalMCPAuth, input externalCanvasCreateInput) (any, error) {
	canvasID := strings.TrimSpace(input.CanvasID)
	if canvasID == "" {
		canvasID = "canvas_" + kernel.NewID()
	}
	title := strings.TrimSpace(input.Title)
	if title == "" {
		title = "外部 Agent 画布"
	}
	titleRaw, _ := json.Marshal(title)
	ops := []service.CanvasOperation{{
		Type:  "create_canvas",
		ID:    canvasID,
		Patch: map[string]json.RawMessage{"title": titleRaw},
	}}
	summary, err := svc.ApplyUserCanvasOperations(auth.UserID, canvasID, service.CanvasOperationsRequest{
		MutationID: "mcp-" + kernel.NewID(),
		Operations: ops,
	})
	if err != nil {
		return nil, err
	}
	nodeIDs := map[string]string{}
	if len(input.Nodes) > 0 || len(input.Connections) > 0 {
		addResult, err := addExternalCanvasNodes(svc, auth.UserID, canvasID, input.Nodes, input.Connections, "mcp-"+kernel.NewID())
		if err != nil {
			return map[string]any{"canvasId": canvasID, "title": title, "summary": summary, "error": err.Error()}, nil
		}
		if ids, ok := addResult["nodeIdMap"].(map[string]string); ok {
			nodeIDs = ids
		}
		return map[string]any{"canvasId": canvasID, "title": title, "summary": summary, "nodeIds": nodeIDs, "connections": addResult["connections"]}, nil
	}
	return map[string]any{"canvasId": canvasID, "title": title, "summary": summary}, nil
}

func canvasAddNodesTool(svc *service.Service, auth externalMCPAuth, input externalCanvasAddNodesInput) (any, error) {
	if strings.TrimSpace(input.CanvasID) == "" {
		return nil, errors.New("canvasId 不能为空")
	}
	if len(input.Nodes) == 0 && len(input.Connections) == 0 {
		return nil, errors.New("nodes 与 connections 不能同时为空")
	}
	mutationID := strings.TrimSpace(input.MutationID)
	if mutationID == "" {
		mutationID = "mcp-" + kernel.NewID()
	}
	return addExternalCanvasNodes(svc, auth.UserID, input.CanvasID, input.Nodes, input.Connections, mutationID)
}

func canvasApplyOpsTool(svc *service.Service, auth externalMCPAuth, input externalCanvasApplyOpsInput) (any, error) {
	if strings.TrimSpace(input.CanvasID) == "" {
		return nil, errors.New("canvasId 不能为空")
	}
	if len(input.Operations) == 0 {
		return nil, errors.New("operations 不能为空")
	}
	if len(input.Operations) > 500 {
		return nil, errors.New("单次最多 500 个 operations，请拆分批处理")
	}
	raw, err := svc.UserCanvasProject(auth.UserID, input.CanvasID)
	if err != nil {
		return nil, err
	}
	doc, err := decodeJSONMap(raw)
	if err != nil {
		return nil, err
	}
	ops, err := decodeExternalCanvasOperations(doc, input.Operations)
	if err != nil {
		return nil, err
	}
	mutationID := strings.TrimSpace(input.MutationID)
	if mutationID == "" {
		mutationID = "mcp-" + kernel.NewID()
	}
	summary, err := svc.ApplyUserCanvasOperations(auth.UserID, input.CanvasID, service.CanvasOperationsRequest{
		MutationID:   mutationID,
		BaseRevision: input.BaseRevision,
		Operations:   ops,
	})
	if err != nil {
		return nil, err
	}
	return map[string]any{"canvasId": input.CanvasID, "summary": summary}, nil
}

func modelCatalogTool(svc *service.Service, auth externalMCPAuth, input externalModelCatalogInput) (any, error) {
	user := &model.User{ID: auth.UserID, Status: model.UserStatusActive}
	catalog, err := svc.ModelCatalogForUser(user, nil)
	if err != nil {
		return nil, err
	}
	mode := strings.ToLower(strings.TrimSpace(input.Mode))
	models := make([]map[string]any, 0, len(catalog.Models))
	for _, item := range catalog.Models {
		if mode != "" && item.Capability != mode {
			continue
		}
		models = append(models, map[string]any{
			"id": item.ID, "name": item.Name, "optionName": item.OptionName, "code": item.Code,
			"capability": item.Capability, "available": item.Available, "description": item.Description,
			"defaultOptions": item.DefaultOptions, "capabilitySpec": item.CapabilitySpec,
			"priceLabel": item.PriceLabel,
		})
	}
	channels := make([]map[string]any, 0, len(catalog.Channels))
	for _, channel := range catalog.Channels {
		modelsOut := make([]map[string]any, 0, len(channel.Models))
		for _, item := range channel.Models {
			if mode != "" && item.Capability != mode {
				continue
			}
			modelsOut = append(modelsOut, map[string]any{
				"id": item.ID, "modelKey": item.ModelKey, "displayName": item.DisplayName,
				"capability": item.Capability, "protocol": item.Protocol, "available": item.Available,
				"defaultOptions": item.DefaultOptions, "capabilityConfig": item.CapabilityConfig,
			})
		}
		if len(modelsOut) == 0 {
			continue
		}
		channels = append(channels, map[string]any{"id": channel.ID, "name": channel.Name, "models": modelsOut})
	}
	return map[string]any{"displayMode": catalog.DisplayMode, "models": models, "channels": channels}, nil
}

func generateMediaTool(svc *service.Service, auth externalMCPAuth, input externalGenerateMediaInput) (any, error) {
	return submitExternalGeneration(svc, auth, input)
}

func generateBatchTool(svc *service.Service, auth externalMCPAuth, input externalGenerateBatchInput) (any, error) {
	if strings.TrimSpace(input.CanvasID) == "" {
		return nil, errors.New("canvasId 不能为空")
	}
	if len(input.Items) == 0 {
		return nil, errors.New("items 不能为空")
	}
	if len(input.Items) > 50 {
		return nil, errors.New("单次 generate_batch 最多 50 个 item，请分批提交")
	}
	results := make([]map[string]any, 0, len(input.Items))
	successCount := 0
	for index, item := range input.Items {
		if strings.TrimSpace(item.CanvasID) == "" {
			item.CanvasID = input.CanvasID
		}
		result, err := submitExternalGeneration(svc, auth, item)
		entry := map[string]any{"index": index}
		if err != nil {
			entry["ok"] = false
			entry["error"] = err.Error()
		} else {
			entry["ok"] = true
			if m, ok := result.(map[string]any); ok {
				for key, value := range m {
					entry[key] = value
				}
			}
			successCount++
		}
		results = append(results, entry)
	}
	return map[string]any{"canvasId": input.CanvasID, "total": len(input.Items), "succeeded": successCount, "items": results}, nil
}

func taskStatusTool(svc *service.Service, auth externalMCPAuth, input externalTaskInput) (any, error) {
	if strings.TrimSpace(input.TaskID) == "" {
		return nil, errors.New("taskId 不能为空")
	}
	task, err := svc.Task(auth.UserID, input.TaskID)
	if err != nil {
		return nil, err
	}
	return externalTaskSummary(task), nil
}

func taskWaitTool(svc *service.Service, auth externalMCPAuth, input externalTaskWaitInput) (any, error) {
	if strings.TrimSpace(input.TaskID) == "" {
		return nil, errors.New("taskId 不能为空")
	}
	timeout := input.TimeoutSeconds
	if timeout <= 0 {
		timeout = 30
	}
	if timeout > 180 {
		timeout = 180
	}
	deadline := time.Now().Add(time.Duration(timeout) * time.Second)
	for {
		task, err := svc.Task(auth.UserID, input.TaskID)
		if err != nil {
			return nil, err
		}
		if task.Status == model.TaskStatusSucceeded || task.Status == model.TaskStatusFailed || task.Status == model.TaskStatusCancelled {
			summary := externalTaskSummary(task)
			if writeErr := completeExternalMCPTaskWriteback(svc, auth.UserID, task); writeErr != nil {
				if m, ok := summary.(map[string]any); ok {
					m["writebackWarning"] = writeErr.Error()
				}
			}
			return summary, nil
		}
		if time.Now().After(deadline) {
			summary := externalTaskSummary(task)
			if m, ok := summary.(map[string]any); ok {
				m["timedOut"] = true
			}
			return summary, nil
		}
		time.Sleep(time.Second)
	}
}

func taskListTool(svc *service.Service, auth externalMCPAuth, input externalTaskListInput) (any, error) {
	limit := input.Limit
	if limit <= 0 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}
	options := service.TaskListOptions{Limit: limit, ProjectID: strings.TrimSpace(input.CanvasID)}
	tasks, err := svc.TasksWithOptions(auth.UserID, options)
	if err != nil {
		return nil, err
	}
	return map[string]any{"items": tasks}, nil
}

func externalTaskSummary(task *model.Task) any {
	if task == nil {
		return map[string]any{}
	}
	result := map[string]any{
		"id": task.ID, "projectId": task.ProjectID, "type": task.Type, "status": task.Status,
		"stage": task.Stage, "progress": task.Progress, "prompt": task.Prompt,
		"operation": task.Operation, "model": task.Model, "error": task.Error,
		"createdAt": task.CreatedAt, "completedAt": task.CompletedAt,
	}
	if strings.TrimSpace(task.ResultJSON) != "" {
		var parsed any
		if json.Unmarshal([]byte(task.ResultJSON), &parsed) == nil {
			result["result"] = parsed
		} else {
			result["result"] = task.ResultJSON
		}
	}
	return result
}

func submitExternalGeneration(svc *service.Service, auth externalMCPAuth, input externalGenerateMediaInput) (any, error) {
	canvasID := strings.TrimSpace(input.CanvasID)
	if canvasID == "" {
		return nil, errors.New("canvasId 不能为空")
	}
	prompt := strings.TrimSpace(input.Prompt)
	if prompt == "" {
		return nil, errors.New("prompt 不能为空")
	}
	raw, err := svc.UserCanvasProject(auth.UserID, canvasID)
	if err != nil {
		return nil, err
	}
	doc, err := decodeJSONMap(raw)
	if err != nil {
		return nil, err
	}
	resolved, err := resolveExternalModel(svc, auth.UserID, input.Model, input.Mode)
	if err != nil {
		return nil, err
	}
	mode := resolved.Mode
	if mode == "" {
		mode = strings.ToLower(strings.TrimSpace(input.Mode))
	}
	if mode != "image" && mode != "video" {
		return nil, fmt.Errorf("当前模型能力为 %q，仅支持 image/video", mode)
	}
	refImages, err := resolveExternalMediaRefs(doc, input.ReferenceImages, "image")
	if err != nil {
		return nil, fmt.Errorf("referenceImages: %w", err)
	}
	refVideos, err := resolveExternalMediaRefs(doc, input.ReferenceVideos, "video")
	if err != nil {
		return nil, fmt.Errorf("referenceVideos: %w", err)
	}
	refAudios, err := resolveExternalMediaRefs(doc, input.ReferenceAudios, "audio")
	if err != nil {
		return nil, fmt.Errorf("referenceAudios: %w", err)
	}
	operation := strings.TrimSpace(input.Operation)
	if operation == "" {
		if mode == "image" {
			operation = "image"
		} else {
			switch {
			case len(refVideos) > 0 || len(refImages) > 2:
				operation = "reference_to_video"
			case len(refImages) > 0 || len(input.ReferenceImages) > 0:
				operation = "image_to_video"
			case len(refAudios) > 0:
				operation = "audio_to_video"
			default:
				operation = "text_to_video"
			}
		}
	}
	config, capabilityOptions := buildExternalGenerationOptions(input)
	if resolved.LogicalModelID == "" {
		config["channelId"] = resolved.ChannelID
		config["model"] = resolved.ModelKey
	}
	nodeID := strings.TrimSpace(input.NodeID)
	existingNode := map[string]any(nil)
	if nodeID != "" {
		existingNode = canvasNodeByID(doc, nodeID)
		if existingNode == nil {
			return nil, fmt.Errorf("nodeId %q 不存在", nodeID)
		}
	} else {
		nodeID = "node_" + kernel.NewID()
	}
	title := strings.TrimSpace(input.Title)
	if title == "" {
		title = truncateRunes(prompt, 24)
		if title == "" {
			title = "外部 Agent 生成"
		}
	}
	metadata := map[string]any{
		"nodeId":     nodeID,
		"assetTitle": title,
		"source":     "external-mcp",
	}
	for key, value := range input.Metadata {
		metadata[key] = value
	}
	taskInput := map[string]any{
		"mode":              mode,
		"prompt":            prompt,
		"config":            config,
		"capabilityOptions": capabilityOptions,
		"metadata":          metadata,
	}
	if len(refImages) > 0 {
		taskInput["referenceImages"] = mediaRefsToAny(refImages)
	}
	if len(refVideos) > 0 {
		taskInput["referenceVideos"] = mediaRefsToAny(refVideos)
	}
	if len(refAudios) > 0 {
		taskInput["referenceAudios"] = mediaRefsToAny(refAudios)
	}
	idempotencyKey := strings.TrimSpace(input.IdempotencyKey)
	if idempotencyKey == "" {
		idempotencyKey = "mcp-" + kernel.NewID()
	}
	createReq := service.CreateTaskRequest{
		ProjectID:             canvasID,
		Type:                  "canvas_" + mode,
		Operation:             operation,
		Prompt:                prompt,
		Model:                 resolved.OptionName,
		LogicalModelID:        resolved.LogicalModelID,
		MaxChargeMicrocredits: input.MaxChargeMicrocredits,
		IdempotencyKey:        idempotencyKey,
		Input:                 taskInput,
	}
	task, err := svc.CreateTask(auth.UserID, createReq)
	if err != nil {
		return nil, err
	}
	taskID := task.ID
	nodeMeta := map[string]any{
		"prompt":          prompt,
		"status":          "loading",
		"taskId":          taskID,
		"taskCreatedAt":   time.Now().UTC().Format(time.RFC3339Nano),
		"generationModel": resolved.OptionName,
		"generationMode":  mode,
	}
	if len(input.Metadata) > 0 {
		for key, value := range input.Metadata {
			nodeMeta[key] = value
		}
	}
	nodeMeta["status"] = "loading"
	nodeMeta["taskId"] = taskID
	startX, startY := nextExternalNodeOrigin(doc)
	if input.X != nil {
		startX = *input.X
	}
	if input.Y != nil {
		startY = *input.Y
	}
	nodeType := mode
	width, height := defaultExternalNodeSize(nodeType)
	ops := make([]service.CanvasOperation, 0, 4)
	if existingNode == nil {
		node := map[string]any{
			"id": nodeID, "type": nodeType, "title": title,
			"position": map[string]any{"x": startX, "y": startY},
			"width":    width, "height": height, "metadata": nodeMeta,
		}
		ops = append(ops, service.CanvasOperation{Type: "create_node", Node: mustRawJSON(node)})
	} else {
		existingMeta, _ := existingNode["metadata"].(map[string]any)
		if existingMeta == nil {
			existingMeta = map[string]any{}
		}
		patch := map[string]json.RawMessage{}
		before := map[string]json.RawMessage{}
		for _, key := range []string{"prompt", "status", "taskId", "taskCreatedAt", "generationModel", "generationMode"} {
			value, ok := nodeMeta[key]
			if !ok {
				continue
			}
			path := "metadata." + key
			patch[path] = mustRawJSON(value)
			if current, exists := existingMeta[key]; exists {
				before[path] = mustRawJSON(current)
			} else {
				before[path] = json.RawMessage("null")
			}
		}
		ops = append(ops, service.CanvasOperation{Type: "patch_node", ID: nodeID, Patch: patch, Before: before})
	}
	sourceNodeIDs := make([]string, 0, len(input.ConnectFromNodeIDs)+len(input.ReferenceImages)+len(input.ReferenceVideos)+len(input.ReferenceAudios))
	sourceNodeIDs = append(sourceNodeIDs, input.ConnectFromNodeIDs...)
	for _, ref := range input.ReferenceImages {
		if strings.TrimSpace(ref.NodeID) != "" {
			sourceNodeIDs = append(sourceNodeIDs, ref.NodeID)
		}
	}
	for _, ref := range input.ReferenceVideos {
		if strings.TrimSpace(ref.NodeID) != "" {
			sourceNodeIDs = append(sourceNodeIDs, ref.NodeID)
		}
	}
	for _, ref := range input.ReferenceAudios {
		if strings.TrimSpace(ref.NodeID) != "" {
			sourceNodeIDs = append(sourceNodeIDs, ref.NodeID)
		}
	}
	existingConnections := canvasConnectionsFromDoc(doc)
	seenSources := map[string]bool{}
	for _, sourceID := range sourceNodeIDs {
		sourceID = strings.TrimSpace(sourceID)
		if sourceID == "" || sourceID == nodeID || seenSources[sourceID] {
			continue
		}
		seenSources[sourceID] = true
		if canvasNodeByID(doc, sourceID) == nil && sourceID != nodeID {
			continue
		}
		if externalConnectionExists(existingConnections, sourceID, nodeID) {
			continue
		}
		conn := map[string]any{
			"id":         "conn_" + kernel.NewID(),
			"fromNodeId": sourceID,
			"toNodeId":   nodeID,
		}
		ops = append(ops, service.CanvasOperation{Type: "create_connection", Connection: mustRawJSON(conn)})
	}
	if len(ops) > 0 {
		if _, err := svc.ApplyUserCanvasOperations(auth.UserID, canvasID, service.CanvasOperationsRequest{
			MutationID: "mcp-" + kernel.NewID(),
			Operations: ops,
		}); err != nil {
			return map[string]any{"canvasId": canvasID, "nodeId": nodeID, "taskId": taskID, "warning": "任务已创建，但写入画布节点失败：" + err.Error()}, nil
		}
	}
	go watchExternalMCPTaskWriteback(svc, auth.UserID, canvasID, nodeID, taskID)
	return map[string]any{
		"canvasId": canvasID, "nodeId": nodeID, "taskId": taskID, "status": task.Status,
		"model": resolved.OptionName, "mode": mode, "operation": operation,
	}, nil
}

func watchExternalMCPTaskWriteback(svc *service.Service, userID, canvasID, nodeID, taskID string) {
	deadline := time.Now().Add(2 * time.Hour)
	for time.Now().Before(deadline) {
		time.Sleep(2 * time.Second)
		task, err := svc.Task(userID, taskID)
		if err != nil {
			continue
		}
		if task.Status != model.TaskStatusSucceeded && task.Status != model.TaskStatusFailed && task.Status != model.TaskStatusCancelled {
			continue
		}
		if _, loaded := externalTaskWritebackOnce.LoadOrStore(taskID, true); loaded {
			return
		}
		if err := svc.CompleteExternalMCPMediaTask(userID, canvasID, nodeID, taskID); err != nil {
			externalTaskWritebackOnce.Delete(taskID)
		}
		return
	}
}

func completeExternalMCPTaskWriteback(svc *service.Service, userID string, task *model.Task) error {
	if task == nil {
		return nil
	}
	nodeID := externalTaskNodeID(task)
	if nodeID == "" || strings.TrimSpace(task.ProjectID) == "" {
		return nil
	}
	if _, loaded := externalTaskWritebackOnce.LoadOrStore(task.ID, true); loaded {
		return nil
	}
	if err := svc.CompleteExternalMCPMediaTask(userID, task.ProjectID, nodeID, task.ID); err != nil {
		externalTaskWritebackOnce.Delete(task.ID)
		return err
	}
	return nil
}

func externalTaskNodeID(task *model.Task) string {
	if task == nil || strings.TrimSpace(task.InputJSON) == "" {
		return ""
	}
	var input struct {
		Metadata struct {
			NodeID string `json:"nodeId"`
		} `json:"metadata"`
	}
	if json.Unmarshal([]byte(task.InputJSON), &input) != nil {
		return ""
	}
	return strings.TrimSpace(input.Metadata.NodeID)
}

func resolveExternalModel(svc *service.Service, userID, modelRef, requestedMode string) (*externalResolvedModel, error) {
	user := &model.User{ID: userID, Status: model.UserStatusActive}
	catalog, err := svc.ModelCatalogForUser(user, nil)
	if err != nil {
		return nil, err
	}
	ref := strings.TrimSpace(modelRef)
	mode := strings.ToLower(strings.TrimSpace(requestedMode))
	matchesOrEmpty := func(values ...string) bool {
		if ref == "" {
			return true
		}
		for _, value := range values {
			if strings.TrimSpace(value) != "" && strings.EqualFold(strings.TrimSpace(value), ref) {
				return true
			}
		}
		return false
	}
	if catalog.DisplayMode == "product" {
		for _, item := range catalog.Models {
			if !matchesOrEmpty(item.ID, item.OptionName, item.Code, item.Name) {
				continue
			}
			if mode != "" && item.Capability != mode {
				continue
			}
			if item.Capability != "image" && item.Capability != "video" {
				continue
			}
			if ref != "" && !item.Available {
				return nil, fmt.Errorf("模型 %s 当前不可用", ref)
			}
			return &externalResolvedModel{
				LogicalModelID: item.ID, ModelRef: item.ID, Mode: item.Capability,
				Name: item.Name, OptionName: firstNonEmptyString(item.OptionName, item.Name, item.ID),
			}, nil
		}
	}
	for _, channel := range catalog.Channels {
		for _, item := range channel.Models {
			if !matchesOrEmpty(item.ID, item.ModelKey, item.DisplayName) {
				continue
			}
			if mode != "" && item.Capability != mode {
				continue
			}
			if item.Capability != "image" && item.Capability != "video" {
				continue
			}
			if ref != "" && !item.Available {
				return nil, fmt.Errorf("模型 %s 当前不可用", ref)
			}
			return &externalResolvedModel{
				ChannelID: channel.ID, ModelKey: item.ModelKey, Protocol: string(item.Protocol),
				Mode: item.Capability, Name: item.DisplayName, OptionName: item.ModelKey,
			}, nil
		}
	}
	if ref == "" {
		return nil, errors.New("没有可用的生图/生视频模型，请先调用 model_catalog 查看")
	}
	return nil, fmt.Errorf("未找到模型 %q（请先调用 model_catalog 查看可用模型 ID）", ref)
}

func buildExternalGenerationOptions(input externalGenerateMediaInput) (map[string]any, map[string]any) {
	config := map[string]any{}
	options := map[string]any{}
	set := func(key string, value any) {
		config[key] = value
		options[key] = value
	}
	if strings.TrimSpace(input.Size) != "" {
		set("size", strings.TrimSpace(input.Size))
	}
	if strings.TrimSpace(input.Quality) != "" {
		set("quality", strings.TrimSpace(input.Quality))
	}
	if strings.TrimSpace(input.ImageResolution) != "" {
		set("imageResolution", strings.TrimSpace(input.ImageResolution))
	}
	if input.Count > 0 {
		set("count", input.Count)
	}
	if input.DurationSeconds > 0 {
		seconds := input.DurationSeconds
		if seconds == float64(int(seconds)) {
			set("videoSeconds", int(seconds))
		} else {
			set("videoSeconds", seconds)
		}
	}
	if strings.TrimSpace(input.Resolution) != "" {
		set("vquality", strings.TrimSpace(input.Resolution))
	}
	if input.GenerateAudio != nil {
		set("videoGenerateAudio", *input.GenerateAudio)
	}
	if input.Watermark != nil {
		set("videoWatermark", *input.Watermark)
	}
	if input.Seed != nil {
		set("seed", *input.Seed)
	}
	return config, options
}

func resolveExternalMediaRefs(doc map[string]any, refs []externalMediaRefInput, kind string) ([]map[string]any, error) {
	result := make([]map[string]any, 0, len(refs))
	for index, ref := range refs {
		item := map[string]any{}
		storageKey := strings.TrimSpace(ref.StorageKey)
		url := strings.TrimSpace(ref.URL)
		name := strings.TrimSpace(ref.Name)
		mediaType := strings.TrimSpace(ref.Type)
		if strings.TrimSpace(ref.NodeID) != "" {
			node := canvasNodeByID(doc, strings.TrimSpace(ref.NodeID))
			if node == nil {
				return nil, fmt.Errorf("第 %d 项引用的节点 %q 不存在", index+1, ref.NodeID)
			}
			meta, _ := node["metadata"].(map[string]any)
			if storageKey == "" {
				storageKey = strings.TrimSpace(stringValue(meta["storageKey"]))
			}
			if url == "" {
				url = strings.TrimSpace(stringValue(meta["content"]))
			}
			if name == "" {
				name = strings.TrimSpace(stringValue(node["title"]))
			}
		}
		if storageKey == "" && url == "" {
			return nil, fmt.Errorf("第 %d 项必须提供 nodeId、storageKey 或 url", index+1)
		}
		if name == "" {
			name = fmt.Sprintf("%s-%d", kind, index+1)
		}
		if mediaType == "" {
			mediaType = defaultMediaType(kind)
		}
		id := strings.TrimSpace(ref.ID)
		if id == "" {
			id = kind + "_" + kernel.NewID()
		}
		item["id"] = id
		item["name"] = name
		item["type"] = mediaType
		if url != "" {
			item["url"] = url
		}
		if storageKey != "" {
			item["storageKey"] = storageKey
		}
		if role := strings.TrimSpace(ref.Role); role != "" {
			item["role"] = role
		}
		if slotKey := strings.TrimSpace(ref.SlotKey); slotKey != "" {
			item["slotKey"] = slotKey
		}
		result = append(result, item)
	}
	return result, nil
}

func mediaRefsToAny(refs []map[string]any) []any {
	result := make([]any, 0, len(refs))
	for _, ref := range refs {
		result = append(result, ref)
	}
	return result
}

func defaultMediaType(kind string) string {
	switch kind {
	case "image":
		return "image/png"
	case "video":
		return "video/mp4"
	case "audio":
		return "audio/mpeg"
	default:
		return "application/octet-stream"
	}
}

func addExternalCanvasNodes(svc *service.Service, userID, canvasID string, nodes []externalCanvasNodeInput, connections []externalCanvasConnectionInput, mutationID string) (map[string]any, error) {
	if len(nodes) == 0 && len(connections) == 0 {
		return map[string]any{"nodeIdMap": map[string]string{}, "connections": 0}, nil
	}
	raw, err := svc.UserCanvasProject(userID, canvasID)
	if err != nil {
		return nil, err
	}
	doc, err := decodeJSONMap(raw)
	if err != nil {
		return nil, err
	}
	existingNodes := canvasNodesFromDoc(doc)
	existingIDs := map[string]bool{}
	for _, node := range existingNodes {
		if id := strings.TrimSpace(stringValue(node["id"])); id != "" {
			existingIDs[id] = true
		}
	}
	if len(nodes)+len(connections) > 490 {
		return nil, errors.New("单次添加节点+连线不能超过 490 项，请分批调用 canvas_add_nodes")
	}
	startX, startY := nextExternalNodeOrigin(doc)
	const columns = 4
	const spacingX = 420.0
	const spacingY = 360.0
	nodeIdMap := map[string]string{}
	clientMap := map[string]string{}
	newNodeIDs := map[string]string{}
	preparedNodes := make([]externalCanvasNodeInput, 0, len(nodes))
	for index, input := range nodes {
		if strings.TrimSpace(input.Type) == "" {
			return nil, fmt.Errorf("第 %d 个节点缺少 type", index+1)
		}
		nodeID := strings.TrimSpace(input.ID)
		if nodeID == "" {
			nodeID = "node_" + kernel.NewID()
		}
		if existingIDs[nodeID] {
			return nil, fmt.Errorf("节点 ID %q 已存在", nodeID)
		}
		if _, used := newNodeIDs[nodeID]; used {
			return nil, fmt.Errorf("本次节点列表存在重复 ID %q", nodeID)
		}
		newNodeIDs[nodeID] = nodeID
		input.ID = nodeID
		if err := hydrateExternalCanvasNodeResource(svc, userID, &input); err != nil {
			return nil, fmt.Errorf("第 %d 个节点素材校验失败：%w", index+1, err)
		}
		preparedNodes = append(preparedNodes, input)
		nodeIdMap[nodeID] = nodeID
		clientID := strings.TrimSpace(input.ClientID)
		if clientID != "" {
			clientMap[clientID] = nodeID
			nodeIdMap[clientID] = nodeID
		}
	}
	ops := make([]service.CanvasOperation, 0, len(nodes)+len(connections))
	gridIndex := 0
	for _, input := range preparedNodes {
		node := buildExternalCanvasNode(input, input.ID, gridIndex, startX, startY, columns, spacingX, spacingY)
		if input.X == nil && input.Y == nil {
			gridIndex++
		}
		ops = append(ops, service.CanvasOperation{Type: "create_node", Node: mustRawJSON(node)})
	}
	existingConnections := canvasConnectionsFromDoc(doc)
	createdConnections := 0
	for index, conn := range connections {
		fromID := resolveExternalEndpoint(conn.FromNodeID, conn.FromClientID, clientMap)
		toID := resolveExternalEndpoint(conn.ToNodeID, conn.ToClientID, clientMap)
		if fromID == "" || toID == "" {
			return nil, fmt.Errorf("第 %d 条连线缺少合法的 fromNodeId/fromClientId 或 toNodeId/toClientId", index+1)
		}
		if existingIDs[fromID] == false && newNodeIDs[fromID] == "" {
			return nil, fmt.Errorf("第 %d 条连线起点 %q 不存在", index+1, fromID)
		}
		if existingIDs[toID] == false && newNodeIDs[toID] == "" {
			return nil, fmt.Errorf("第 %d 条连线终点 %q 不存在", index+1, toID)
		}
		if externalConnectionExists(existingConnections, fromID, toID) {
			continue
		}
		link := map[string]any{
			"id":         firstNonEmptyString(conn.ID, "conn_"+kernel.NewID()),
			"fromNodeId": fromID,
			"toNodeId":   toID,
		}
		if strings.TrimSpace(conn.FromHandleID) != "" {
			link["fromHandleId"] = conn.FromHandleID
		}
		if strings.TrimSpace(conn.ToHandleID) != "" {
			link["toHandleId"] = conn.ToHandleID
		}
		if strings.TrimSpace(conn.Relation) != "" {
			link["relation"] = conn.Relation
		}
		ops = append(ops, service.CanvasOperation{Type: "create_connection", Connection: mustRawJSON(link)})
		createdConnections++
		existingConnections = append(existingConnections, link)
	}
	if len(ops) == 0 {
		return map[string]any{"nodeIdMap": nodeIdMap, "connections": 0}, nil
	}
	summary, err := svc.ApplyUserCanvasOperations(userID, canvasID, service.CanvasOperationsRequest{
		MutationID: mutationID,
		Operations: ops,
	})
	if err != nil {
		return nil, err
	}
	return map[string]any{"nodeIdMap": nodeIdMap, "connections": createdConnections, "summary": summary}, nil
}

func hydrateExternalCanvasNodeResource(svc *service.Service, userID string, input *externalCanvasNodeInput) error {
	nodeType := strings.ToLower(strings.TrimSpace(input.Type))
	if nodeType != "image" && nodeType != "video" && nodeType != "audio" {
		return nil
	}
	metadata := input.Metadata
	if metadata == nil {
		metadata = map[string]any{}
	}
	assetID := firstNonEmptyString(input.AssetID, stringValue(metadata["assetId"]))
	storageKey := firstNonEmptyString(input.StorageKey, stringValue(metadata["storageKey"]))
	content := firstNonEmptyString(input.Content, input.URL, stringValue(metadata["content"]))
	resourceID := ""
	if strings.HasPrefix(storageKey, "resource:") {
		resourceID = strings.TrimSpace(strings.TrimPrefix(storageKey, "resource:"))
	}
	if resourceID == "" {
		resourceID = externalResourceIDFromURL(content)
	}
	if resourceID == "" {
		return nil
	}
	asset, resource, err := svc.EnsureExternalMCPResourceAsset(userID, resourceID, nodeType, input.Title)
	if err != nil {
		return err
	}
	if assetID == "" {
		assetID = asset.ID
	}
	if assetID != "" {
		metadata["assetId"] = assetID
	}
	storageKey = "resource:" + resourceID
	metadata["storageKey"] = storageKey
	if strings.TrimSpace(stringValue(metadata["content"])) == "" {
		metadata["content"] = "/api/resources/" + resourceID + "/file"
	}
	if strings.TrimSpace(stringValue(metadata["status"])) == "" {
		metadata["status"] = "success"
	}
	if resource.Width > 0 {
		if _, exists := metadata["naturalWidth"]; !exists {
			metadata["naturalWidth"] = resource.Width
		}
	}
	if resource.Height > 0 {
		if _, exists := metadata["naturalHeight"]; !exists {
			metadata["naturalHeight"] = resource.Height
		}
	}
	if _, exists := metadata["mimeType"]; !exists && strings.TrimSpace(resource.MimeType) != "" {
		metadata["mimeType"] = resource.MimeType
	}
	if _, exists := metadata["bytes"]; !exists && resource.Size > 0 {
		metadata["bytes"] = resource.Size
	}
	input.StorageKey = storageKey
	if strings.TrimSpace(input.Content) == "" && strings.TrimSpace(input.URL) == "" {
		input.Content = "/api/resources/" + resourceID + "/file"
	}
	input.Metadata = metadata
	return nil
}

func externalResourceIDFromURL(raw string) string {
	value := strings.TrimSpace(raw)
	const marker = "/api/resources/"
	index := strings.Index(value, marker)
	if index < 0 {
		return ""
	}
	rest := value[index+len(marker):]
	if slash := strings.Index(rest, "/"); slash > 0 {
		rest = rest[:slash]
	}
	if slash := strings.IndexAny(rest, "?#"); slash >= 0 {
		rest = rest[:slash]
	}
	return strings.TrimSpace(rest)
}

func buildExternalCanvasNode(input externalCanvasNodeInput, nodeID string, gridIndex int, startX, startY float64, columns int, spacingX, spacingY float64) map[string]any {
	nodeType := strings.ToLower(strings.TrimSpace(input.Type))
	if nodeType == "" {
		nodeType = "text"
	}
	x := startX + float64(gridIndex%columns)*spacingX
	y := startY + float64(gridIndex/columns)*spacingY
	if input.X != nil {
		x = *input.X
	}
	if input.Y != nil {
		y = *input.Y
	}
	width, height := defaultExternalNodeSize(nodeType)
	if input.Width > 0 {
		width = input.Width
	}
	if input.Height > 0 {
		height = input.Height
	}
	metadata := map[string]any{}
	for key, value := range input.Metadata {
		metadata[key] = value
	}
	if prompt := strings.TrimSpace(input.Prompt); prompt != "" {
		metadata["prompt"] = prompt
	}
	if content := strings.TrimSpace(input.Content); content != "" {
		metadata["content"] = content
	}
	storageKey := strings.TrimSpace(input.StorageKey)
	if storageKey != "" {
		if _, exists := metadata["storageKey"]; !exists {
			metadata["storageKey"] = storageKey
		}
	}
	if assetID := strings.TrimSpace(input.AssetID); assetID != "" {
		if _, exists := metadata["assetId"]; !exists {
			metadata["assetId"] = assetID
		}
	}
	url := strings.TrimSpace(input.URL)
	if url != "" {
		metadata["content"] = url
	}
	if url == "" && storageKey != "" && strings.HasPrefix(storageKey, "resource:") {
		resourceID := strings.TrimPrefix(storageKey, "resource:")
		if _, exists := metadata["content"]; !exists {
			metadata["content"] = "/api/resources/" + resourceID + "/file"
		}
	}
	if status := strings.TrimSpace(stringValue(metadata["status"])); status == "" {
		hasMedia := strings.TrimSpace(stringValue(metadata["content"])) != ""
		if hasMedia && (nodeType == "text" || nodeType == "script" || nodeType == "image" || nodeType == "video" || nodeType == "audio") {
			metadata["status"] = "success"
		}
	}
	title := strings.TrimSpace(input.Title)
	if title == "" {
		title = strings.TrimSpace(input.Prompt)
		if title == "" {
			title = strings.TrimSpace(input.Content)
		}
		title = truncateRunes(title, 24)
		if title == "" {
			title = strings.ToUpper(nodeType[:min(1, len(nodeType))]) + nodeType[min(1, len(nodeType)):] + " 节点"
		}
	}
	return map[string]any{
		"id": nodeID, "type": nodeType, "title": title,
		"position": map[string]any{"x": x, "y": y},
		"width":    width, "height": height,
		"metadata": metadata,
	}
}

func defaultExternalNodeSize(nodeType string) (float64, float64) {
	switch strings.ToLower(strings.TrimSpace(nodeType)) {
	case "image":
		return 360, 360
	case "video":
		return 480, 270
	case "audio":
		return 360, 120
	case "text":
		return 320, 160
	case "script":
		return 420, 300
	case "batch-table":
		return 520, 320
	case "frame":
		return 480, 300
	default:
		return 360, 240
	}
}

func nextExternalNodeOrigin(doc map[string]any) (float64, float64) {
	maxY := -220.0
	found := false
	for _, node := range canvasNodesFromDoc(doc) {
		pos, _ := node["position"].(map[string]any)
		y, ok := numericValue(pos["y"])
		if !ok {
			continue
		}
		height, _ := numericValue(node["height"])
		if height <= 0 {
			height = 240
		}
		if bottom := y + height; !found || bottom > maxY {
			maxY = bottom
			found = true
		}
	}
	if !found {
		return 40, 40
	}
	return 40, maxY + 160
}

func decodeExternalCanvasOperations(doc map[string]any, rawOps []map[string]any) ([]service.CanvasOperation, error) {
	result := make([]service.CanvasOperation, 0, len(rawOps))
	for index, rawOp := range rawOps {
		opType := strings.ToLower(strings.TrimSpace(stringValue(rawOp["type"])))
		if opType == "" {
			return nil, fmt.Errorf("第 %d 个 operation 缺少 type", index+1)
		}
		if opType == "patch_node" {
			nodeID := strings.TrimSpace(stringValue(rawOp["id"]))
			patchRaw, ok := rawOp["patch"]
			if !ok || nodeID == "" {
				return nil, fmt.Errorf("第 %d 个 patch_node 缺少 id 或 patch", index+1)
			}
			patchBytes, _ := json.Marshal(patchRaw)
			var patch map[string]json.RawMessage
			if err := json.Unmarshal(patchBytes, &patch); err != nil || len(patch) == 0 {
				return nil, fmt.Errorf("第 %d 个 patch_node 的 patch 格式错误", index+1)
			}
			var before map[string]json.RawMessage
			if beforeRaw, exists := rawOp["before"]; exists && beforeRaw != nil {
				beforeBytes, _ := json.Marshal(beforeRaw)
				_ = json.Unmarshal(beforeBytes, &before)
			}
			if before == nil {
				before = map[string]json.RawMessage{}
			}
			if len(before) < len(patch) {
				node := canvasNodeByID(doc, nodeID)
				if node == nil {
					return nil, fmt.Errorf("第 %d 个 patch_node 的节点 %q 不存在", index+1, nodeID)
				}
				for path := range patch {
					if _, exists := before[path]; exists {
						continue
					}
					value, found := nestedMapValue(node, strings.Split(path, "."))
					if !found {
						before[path] = json.RawMessage("null")
					} else {
						before[path] = mustRawJSON(value)
					}
				}
			}
			rawOp["patch"] = patch
			rawOp["before"] = before
		}
		if opType == "remove_node" {
			nodeID := strings.TrimSpace(stringValue(rawOp["id"]))
			if rawOp["expected"] == nil && nodeID != "" {
				node := canvasNodeByID(doc, nodeID)
				if node != nil {
					rawOp["expected"] = node
				}
			}
		}
		encoded, err := json.Marshal(rawOp)
		if err != nil {
			return nil, fmt.Errorf("第 %d 个 operation 序列化失败：%w", index+1, err)
		}
		var op service.CanvasOperation
		if err := json.Unmarshal(encoded, &op); err != nil {
			return nil, fmt.Errorf("第 %d 个 operation 格式错误：%w", index+1, err)
		}
		op.Type = opType
		result = append(result, op)
	}
	return result, nil
}

func decodeJSONMap(raw json.RawMessage) (map[string]any, error) {
	content := raw
	var wrapped struct {
		Project json.RawMessage `json:"project"`
	}
	if json.Unmarshal(raw, &wrapped) == nil && len(wrapped.Project) > 0 {
		content = wrapped.Project
	}
	decoder := json.NewDecoder(strings.NewReader(string(content)))
	decoder.UseNumber()
	var doc map[string]any
	if err := decoder.Decode(&doc); err != nil {
		return nil, fmt.Errorf("画布文档解析失败：%w", err)
	}
	return doc, nil
}

func canvasNodesFromDoc(doc map[string]any) []map[string]any {
	rawNodes, ok := doc["nodes"].([]any)
	if !ok {
		return nil
	}
	result := make([]map[string]any, 0, len(rawNodes))
	for _, raw := range rawNodes {
		if node, ok := raw.(map[string]any); ok {
			result = append(result, node)
		}
	}
	return result
}

func canvasNodeByID(doc map[string]any, nodeID string) map[string]any {
	nodeID = strings.TrimSpace(nodeID)
	if nodeID == "" {
		return nil
	}
	for _, node := range canvasNodesFromDoc(doc) {
		if strings.TrimSpace(stringValue(node["id"])) == nodeID {
			return node
		}
	}
	return nil
}

func canvasConnectionsFromDoc(doc map[string]any) []map[string]any {
	rawConnections, ok := doc["connections"].([]any)
	if !ok {
		return nil
	}
	result := make([]map[string]any, 0, len(rawConnections))
	for _, raw := range rawConnections {
		if conn, ok := raw.(map[string]any); ok {
			result = append(result, conn)
		}
	}
	return result
}

func externalConnectionExists(connections []map[string]any, fromID, toID string) bool {
	for _, conn := range connections {
		if strings.TrimSpace(stringValue(conn["fromNodeId"])) == fromID && strings.TrimSpace(stringValue(conn["toNodeId"])) == toID {
			return true
		}
	}
	return false
}

func resolveExternalEndpoint(nodeID, clientID string, clientMap map[string]string) string {
	if id := strings.TrimSpace(nodeID); id != "" {
		return id
	}
	if client := strings.TrimSpace(clientID); client != "" {
		return clientMap[client]
	}
	return ""
}

func nestedMapValue(value any, path []string) (any, bool) {
	current := value
	for _, part := range path {
		object, ok := current.(map[string]any)
		if !ok {
			return nil, false
		}
		next, exists := object[part]
		if !exists {
			return nil, false
		}
		current = next
	}
	return current, true
}

func mustRawJSON(value any) json.RawMessage {
	encoded, err := json.Marshal(value)
	if err != nil {
		return json.RawMessage("null")
	}
	return encoded
}

func stringValue(value any) string {
	switch typed := value.(type) {
	case string:
		return typed
	case json.Number:
		return typed.String()
	case fmt.Stringer:
		return typed.String()
	case nil:
		return ""
	default:
		return fmt.Sprint(typed)
	}
}

func numericValue(value any) (float64, bool) {
	switch typed := value.(type) {
	case float64:
		return typed, true
	case float32:
		return float64(typed), true
	case int:
		return float64(typed), true
	case int64:
		return float64(typed), true
	case json.Number:
		parsed, err := typed.Float64()
		return parsed, err == nil
	default:
		return 0, false
	}
}

func firstNonEmptyString(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}

func truncateRunes(value string, limit int) string {
	runes := []rune(strings.TrimSpace(value))
	if limit <= 0 || len(runes) <= limit {
		return string(runes)
	}
	return string(runes[:limit])
}
