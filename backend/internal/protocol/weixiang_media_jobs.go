package protocol

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/url"
	"path"
	"strconv"
	"strings"
)

// weixiangMediaJobsAdapter 对接微象开放平台的 /media/jobs 异步视频协议。
// 该协议不是 OpenAI /v1/videos 的兼容线：参考素材必须先 POST /assets/reference
// 换取 assetId，再提交 /media/jobs；成片通过 /assets/{assetId}/content 下载。
// 因此这里用宿主内置适配器实现，而不是纯声明式 manifest。
type weixiangMediaJobsAdapter struct {
	info Metadata
}

const weixiangDefaultDuration = 4
const weixiangDefaultResolution = "720P"
const weixiangDefaultRatio = "16:9"
const weixiangContractHeader = "X-Weixiang-Contract"
const weixiangContractVersion = "2"

func weixiangHeaders(extra map[string]string) map[string]string {
	headers := make(map[string]string, len(extra)+1)
	headers[weixiangContractHeader] = weixiangContractVersion
	for key, value := range extra {
		if strings.TrimSpace(key) == "" || strings.TrimSpace(value) == "" {
			continue
		}
		headers[key] = value
	}
	return headers
}

func weixiangMediaJobs() Adapter {
	info := Metadata{
		ID:          "weixiang-media-jobs",
		Version:     "1.0.0",
		Name:        "微象 Media Jobs",
		Vendor:      "微象 API",
		Description: "微象 /media/jobs 异步视频协议，支持参考素材上传、任务轮询与成片下载。",
		Categories:  []Capability{CapabilityVideo},
		Scopes:      allSurfaces(),
		Parameters:  weixiangVideoParameters(),
		Create:      "POST /media/jobs",
		Poll:        "GET /media/jobs/{jobId}",
		ContentType: "application/json",
		Enabled:     true,
		Installable: true,
		Auth: ManifestAuth{
			Type:   "bearer",
			Field:  "apiKey",
			Header: "Authorization",
			Prefix: "Bearer ",
		},
	}
	return weixiangMediaJobsAdapter{info: info}
}

func (a weixiangMediaJobsAdapter) Metadata() Metadata { return a.info }

func (a weixiangMediaJobsAdapter) UploadKinds() []string {
	return []string{"image", "video", "audio"}
}

func (a weixiangMediaJobsAdapter) BuildUpload(_ context.Context, _ RequestContext, media MediaReference) (RequestSpec, error) {
	if strings.TrimSpace(firstNonEmpty(media.URL, media.DataURL)) == "" {
		return RequestSpec{}, fmt.Errorf("微象参考素材缺少 URL 或 DataURL")
	}
	name := weixiangUploadName(media)
	if name == "" {
		name = "reference"
	}
	return RequestSpec{
		Method:      http.MethodPost,
		Path:        "/assets/reference",
		DirectPath:  true,
		ContentType: "application/octet-stream",
		Query:       map[string][]string{"name": {name}},
		Headers:     weixiangHeaders(map[string]string{"Idempotency-Key": weixiangUploadKey(media)}),
		Body:        RawMediaBody{Reference: media},
		Auth:        a.info.Auth,
	}, nil
}

func (a weixiangMediaJobsAdapter) ParseUpload(_ context.Context, body []byte) (string, error) {
	payload, err := decodeObject(body)
	if err != nil {
		return "", err
	}
	if asset := object(payload["asset"]); len(asset) > 0 {
		if id := firstString(asset, "id", "assetId"); id != "" {
			return id, nil
		}
	}
	if id := firstString(payload, "assetId", "id"); id != "" {
		return id, nil
	}
	return "", fmt.Errorf("微象上传响应缺少 asset.id")
}

func (a weixiangMediaJobsAdapter) BuildCreate(_ context.Context, c RequestContext) (RequestSpec, error) {
	request := c.Request
	if strings.TrimSpace(request.Prompt) == "" {
		return RequestSpec{}, fmt.Errorf("微象视频任务缺少提示词")
	}
	body := map[string]any{
		"model":         strings.TrimSpace(request.Model),
		"prompt":        request.Prompt,
		"duration":      weixiangDuration(request),
		"resolution":    weixiangResolution(request),
		"ratio":         weixiangRatio(request),
		"acceptPricing": true,
	}
	if model := strings.TrimSpace(request.Model); model == "" {
		return RequestSpec{}, fmt.Errorf("微象视频任务缺少模型标识")
	}
	if ids, names := weixiangReferences(request); len(ids) > 0 {
		body["referenceAssetIds"] = ids
		if len(names) > 0 {
			body["referenceNames"] = names
		}
	}
	if value := weixiangExtraString(request, "negativePrompt"); value != "" {
		body["negativePrompt"] = value
	}
	if value, ok := weixiangExtraValue(request, "facePrivacy"); ok {
		body["facePrivacy"] = value
	}
	headers := weixiangHeaders(nil)
	if key := weixiangExtraString(request, "idempotencyKey"); key != "" {
		headers["Idempotency-Key"] = key
	}
	return RequestSpec{Method: http.MethodPost, Path: "/media/jobs", DirectPath: true, ContentType: "application/json", Headers: headers, Body: body, Auth: a.info.Auth}, nil
}

func (a weixiangMediaJobsAdapter) ParseCreate(_ context.Context, body []byte) (CreateResult, error) {
	payload, err := decodeObject(body)
	if err != nil {
		return CreateResult{}, err
	}
	job := object(payload["job"])
	if len(job) == 0 {
		job = payload
	}
	taskID := firstString(job, "id", "jobId")
	if taskID == "" {
		return CreateResult{}, fmt.Errorf("微象创建响应缺少 job.id")
	}
	status, message := weixiangPollStatus(job)
	return CreateResult{TaskID: taskID, Status: status, Message: message, Stage: firstString(job, "state")}, nil
}

func (a weixiangMediaJobsAdapter) BuildPoll(_ context.Context, c PollContext) (RequestSpec, error) {
	if strings.TrimSpace(c.TaskID) == "" {
		return RequestSpec{}, fmt.Errorf("微象任务缺少 jobId")
	}
	return RequestSpec{
		Method:      http.MethodGet,
		Path:        "/media/jobs/" + url.PathEscape(c.TaskID),
		DirectPath:  true,
		ContentType: "application/json",
		Headers:     weixiangHeaders(nil),
		Auth:        a.info.Auth,
	}, nil
}

func (a weixiangMediaJobsAdapter) ParsePoll(_ context.Context, c PollContext, body []byte) (PollResult, error) {
	payload, err := decodeObject(body)
	if err != nil {
		return PollResult{}, err
	}
	job := object(payload["job"])
	if len(job) == 0 {
		job = payload
	}
	taskID := firstNonEmpty(firstString(job, "id", "jobId"), c.TaskID)
	status, message := weixiangPollStatus(job)
	result := &Result{}
	if status == StatusSucceeded {
		assetID := firstString(job, "assetId")
		if assetID == "" {
			if resultObject := object(job["result"]); len(resultObject) > 0 {
				assetID = firstString(resultObject, "assetId")
			}
		}
		if assetID == "" {
			return PollResult{}, fmt.Errorf("微象任务已成功但缺少 assetId")
		}
		result.Videos = []MediaReference{{
			Kind:     "video",
			Name:     firstString(job, "assetName"),
			MIMEType: "video/mp4",
			Metadata: map[string]any{
				"assetId":   assetID,
				"expiresAt": firstString(job, "expiresAt"),
				"state":     firstString(job, "state"),
			},
		}}
		if usage := weixiangUsage(job); len(usage) > 0 {
			result.Usage = usage
		}
	}
	return PollResult{
		TaskID:     taskID,
		Status:     status,
		Result:     result,
		Message:    message,
		Stage:      firstString(job, "state"),
		QueueAhead: weixiangQueueAhead(job),
	}, nil
}

func (a weixiangMediaJobsAdapter) BuildCancel(_ context.Context, c PollContext) (RequestSpec, error) {
	if strings.TrimSpace(c.TaskID) == "" {
		return RequestSpec{}, fmt.Errorf("微象任务缺少 jobId")
	}
	return RequestSpec{
		Method:      http.MethodPost,
		Path:        "/media/jobs/" + url.PathEscape(c.TaskID) + "/cancel",
		DirectPath:  true,
		ContentType: "application/json",
		Headers:     weixiangHeaders(nil),
		Auth:        a.info.Auth,
	}, nil
}

func (a weixiangMediaJobsAdapter) BuildResult(_ context.Context, c PollContext) (RequestSpec, error) {
	assetID := ""
	if c.Result != nil {
		for _, items := range [][]MediaReference{c.Result.Videos, c.Result.Images, c.Result.Audios} {
			for _, item := range items {
				if value, ok := item.Metadata["assetId"].(string); ok && strings.TrimSpace(value) != "" {
					assetID = strings.TrimSpace(value)
					break
				}
			}
			if assetID != "" {
				break
			}
		}
	}
	if assetID == "" {
		return RequestSpec{}, fmt.Errorf("微象成片缺少 assetId，无法下载")
	}
	return RequestSpec{
		Method:      http.MethodGet,
		Path:        "/assets/" + url.PathEscape(assetID) + "/content",
		DirectPath:  true,
		ContentType: "application/json",
		Headers:     weixiangHeaders(nil),
		Query:       map[string][]string{"download": {"1"}},
		Auth:        a.info.Auth,
	}, nil
}

func (a weixiangMediaJobsAdapter) ResultAvailable() bool { return true }

func weixiangVideoParameters() []Parameter {
	return []Parameter{
		{Name: "model", Type: "string", Required: true, Mapping: "model", Description: "微象 /media/models 返回的型号标识。"},
		{Name: "prompt", Type: "string", Required: true, Mapping: "prompt", Description: "视频生成提示词。"},
		{Name: "images", Type: "media[]", Mapping: "provider-specific", Description: "参考图片；宿主会先上传为微象素材。"},
		{Name: "videos", Type: "media[]", Mapping: "provider-specific", Description: "参考视频；宿主会先上传为微象素材。"},
		{Name: "audios", Type: "media[]", Mapping: "provider-specific", Description: "参考音频；宿主会先上传为微象素材。"},
		{Name: "duration", Type: "integer", Mapping: "provider-specific", Description: "视频时长，单位秒。"},
		{Name: "aspectRatio", Type: "string", Mapping: "provider-specific", Description: "画幅比例，如 16:9、9:16。"},
		{Name: "resolution", Type: "string", Mapping: "provider-specific", Description: "输出分辨率，如 720P、1080P。"},
	}
}

func weixiangUploadName(media MediaReference) string {
	if name := strings.TrimSpace(media.Name); name != "" && !strings.ContainsAny(name, "/\\") && !strings.Contains(name, ".") {
		return name
	}
	if parsed, err := url.Parse(strings.TrimSpace(media.URL)); err == nil {
		if base := strings.TrimSpace(path.Base(parsed.Path)); base != "" && base != "." && base != "/" {
			return base
		}
	}
	if strings.TrimSpace(media.DataURL) != "" {
		return "reference.bin"
	}
	return "reference"
}

func weixiangUploadKey(media MediaReference) string {
	value := firstNonEmpty(media.URL, media.DataURL, media.ID)
	sum := sha256.Sum256([]byte(media.Kind + "\x00" + value))
	return "weixiang-upload-" + hex.EncodeToString(sum[:16])
}

func weixiangDuration(request GenerationRequest) int {
	seconds := request.Output.Duration
	if seconds == 0 {
		seconds = request.Duration
	}
	if seconds <= 0 {
		return weixiangDefaultDuration
	}
	return seconds
}

func weixiangResolution(request GenerationRequest) string {
	value := firstNonEmpty(request.Output.Resolution, request.Resolution)
	if value == "" {
		return weixiangDefaultResolution
	}
	return strings.ToUpper(strings.TrimSpace(value))
}

func weixiangRatio(request GenerationRequest) string {
	value := firstNonEmpty(request.Output.AspectRatio, request.AspectRatio)
	if value == "" {
		return weixiangDefaultRatio
	}
	return strings.TrimSpace(value)
}

func weixiangReferences(request GenerationRequest) ([]string, map[string]string) {
	ids := make([]string, 0, len(request.Images)+len(request.Videos)+len(request.Audios))
	names := make(map[string]string, cap(ids))
	appendItems := func(items []MediaReference, prefix string) {
		for index, item := range items {
			id := ""
			if value, ok := item.Metadata[MediaUploadIDKey].(string); ok {
				id = strings.TrimSpace(value)
			}
			if id == "" {
				continue
			}
			ids = append(ids, id)
			label := strings.TrimSpace(item.Name)
			if label == "" || strings.ContainsAny(label, "/\\") || strings.Contains(label, ".") {
				label = prefix + strconv.Itoa(index+1)
			}
			names[id] = label
		}
	}
	appendItems(request.Images, "图片")
	appendItems(request.Videos, "视频")
	appendItems(request.Audios, "音频")
	return ids, names
}

func weixiangPollStatus(job map[string]any) (Status, string) {
	state := strings.ToLower(strings.TrimSpace(firstString(job, "state", "status")))
	switch state {
	case "queued", "preparing_references", "submitting":
		return StatusPending, firstString(job, "stage", "message")
	case "running", "importing", "submission_unknown", "needs_review":
		return StatusProcessing, firstNonEmpty(firstString(job, "failureExplanation"), firstString(job, "message"), weixiangReviewMessage(state))
	case "succeeded":
		if available, ok := job["assetAvailable"].(bool); ok && !available {
			return StatusProcessing, "上游已生成，素材暂不可下载"
		}
		return StatusSucceeded, ""
	case "failed", "error":
		return StatusFailed, firstNonEmpty(firstString(job, "failureExplanation"), firstString(job, "errorCode"), firstString(job, "message"))
	case "cancelled", "canceled":
		return StatusCancelled, firstString(job, "message")
	default:
		return StatusPending, firstString(job, "message")
	}
}

func weixiangReviewMessage(state string) string {
	switch state {
	case "submission_unknown":
		return "上游提交结果未知，保留原任务编号核对"
	case "needs_review":
		return "上游任务需要人工核对"
	default:
		return ""
	}
}

func weixiangUsage(job map[string]any) map[string]any {
	usage := map[string]any{}
	if seconds := weixiangNumber(job["duration"]); seconds > 0 {
		usage["duration"] = seconds
	}
	if resolution := firstString(job, "resolution"); resolution != "" {
		usage["resolution"] = resolution
	}
	return usage
}

func weixiangQueueAhead(job map[string]any) int {
	if value := weixiangNumber(job["queueAhead"]); value > 0 {
		return int(value)
	}
	return 0
}

func weixiangNumber(value any) float64 {
	switch typed := value.(type) {
	case float64:
		return typed
	case float32:
		return float64(typed)
	case int:
		return float64(typed)
	case int64:
		return float64(typed)
	case jsonNumber:
		number, _ := typed.Float64()
		return number
	default:
		return 0
	}
}

func weixiangExtraString(request GenerationRequest, key string) string {
	value, _ := weixiangExtraValue(request, key)
	text, _ := value.(string)
	return strings.TrimSpace(text)
}

func weixiangExtraValue(request GenerationRequest, key string) (any, bool) {
	if request.Extra != nil {
		if value, ok := request.Extra[key]; ok {
			return value, true
		}
	}
	for _, options := range request.ProviderOptions {
		if value, ok := options[key]; ok {
			return value, true
		}
	}
	return nil, false
}

// jsonNumber 避免在 protocol 包引入 encoding/json 的公开依赖，只用于兼容解码后的数字。
type jsonNumber interface {
	Float64() (float64, error)
}
