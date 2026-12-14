package app

import "yingce/backend/internal/protocol"

// bundledProtocolPluginManifests 返回随程序发布的宿主协议插件清单。
// 这些插件的执行引擎在 application binary 内，包清单只负责让插件管理、
// 渠道协议选择和模型配置看到它们；不要把执行逻辑写进 manifest。
func bundledProtocolPluginManifests() []protocol.Manifest {
	return []protocol.Manifest{weixiangProtocolManifest()}
}

func weixiangProtocolManifest() protocol.Manifest {
	providerID := "weixiang-media-jobs"
	surfaces := []protocol.Surface{
		protocol.SurfaceAdminSystemChannel,
		protocol.SurfaceUserCustomChannel,
		protocol.SurfaceCanvas,
		protocol.SurfaceCreation,
		protocol.SurfaceAgent,
	}
	auth := protocol.ManifestAuth{Type: "bearer", Field: "apiKey", Header: "Authorization", Prefix: "Bearer "}
	return protocol.Manifest{
		APIVersion: "yingce.plugin/v1",
		Metadata: protocol.Metadata{
			ID:          providerID,
			Name:        "微象 Media Jobs",
			Version:     "1.0.0",
			Vendor:      "微象 API",
			Description: "微象 /media/jobs 异步视频协议，支持参考素材上传、任务轮询与成片下载。",
			Categories:  []protocol.Capability{protocol.CapabilityVideo},
			Scopes:      surfaces,
			Enabled:     true,
			Installable: true,
		},
		Surfaces: []string{
			string(protocol.SurfaceAdminSystemChannel),
			string(protocol.SurfaceUserCustomChannel),
			string(protocol.SurfaceCanvas),
			string(protocol.SurfaceCreation),
			string(protocol.SurfaceAgent),
		},
		Runtime: protocol.ManifestRuntime{Backend: "host:" + providerID, Web: "host"},
		Contributes: protocol.ManifestContributions{
			Providers: []protocol.ManifestProvider{{
				ID:           providerID,
				Label:        "微象 Media Jobs",
				Kind:         protocol.ProviderKindGeneration,
				Capabilities: []protocol.Capability{protocol.CapabilityVideo},
				Scopes:       surfaces,
				BaseURL:      "https://weixiangapi.com/api/v1/openapi",
				Auth:         auth,
				Parameters: []protocol.Parameter{
					{Name: "model", Type: "string", Required: true, Mapping: "model", Description: "微象 /media/models 返回的型号标识。"},
					{Name: "prompt", Type: "string", Required: true, Mapping: "prompt", Description: "视频生成提示词。"},
					{Name: "images", Type: "media[]", Mapping: "provider-specific", Description: "参考图片；宿主会先上传为微象素材。"},
					{Name: "videos", Type: "media[]", Mapping: "provider-specific", Description: "参考视频；宿主会先上传为微象素材。"},
					{Name: "audios", Type: "media[]", Mapping: "provider-specific", Description: "参考音频；宿主会先上传为微象素材。"},
					{Name: "duration", Type: "integer", Mapping: "provider-specific", Description: "视频时长，单位秒。"},
					{Name: "aspectRatio", Type: "string", Mapping: "provider-specific", Description: "画幅比例，如 16:9、9:16。"},
					{Name: "resolution", Type: "string", Mapping: "provider-specific", Description: "输出分辨率，如 720P、1080P。"},
				},
				Create: protocol.ManifestOperation{
					Method:      "POST",
					Path:        "/media/jobs",
					ContentType: "application/json",
					Body: map[string]any{
						"model":         "{{model}}",
						"prompt":        "{{prompt}}",
						"duration":      "{{duration}}",
						"resolution":    "{{resolution}}",
						"ratio":         "{{ratio}}",
						"acceptPricing": true,
					},
				},
				Poll: &protocol.ManifestOperation{Method: "GET", Path: "/media/jobs/{{taskId}}", ContentType: "application/json"},
				Cancel: &protocol.ManifestOperation{
					Method:      "POST",
					Path:        "/media/jobs/{{taskId}}/cancel",
					ContentType: "application/json",
				},
				Response: protocol.ManifestResponse{
					TaskIDPaths:  []string{"job.id"},
					StatusPaths:  []string{"job.state"},
					ErrorPaths:   []string{"job.errorCode", "job.failureExplanation"},
					MessagePaths: []string{"job.failureExplanation", "job.message"},
				},
			}},
		},
	}
}

func isSystemProtocolPluginID(id string) bool {
	return id == "weixiang-media-jobs"
}

// systemProtocolResolver 只给系统内置协议插件开放宿主执行器；上传插件和
// 官方包仍然不能声明 host: 后端。
func systemProtocolResolver(source string) protocol.AdapterResolver {
	if source != PluginOriginSystem {
		return nil
	}
	return protocol.Builtins().Resolve
}
