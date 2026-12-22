package app

import (
	"strings"

	agenttool "yingce/backend/internal/agent/tool"
)

type cloudAgentActionContract struct {
	RequiredTool string `json:"requiredTool,omitempty"`
	Label        string `json:"label,omitempty"`
}

func cloudAgentActionContractFor(prompt string, page *CloudAgentPageContext) cloudAgentActionContract {
	text := strings.Join(strings.Fields(strings.TrimSpace(prompt)), "")
	if text == "" {
		return cloudAgentActionContract{}
	}
	if cloudAgentActionContractQuestion(text) || cloudAgentActionContractNegated(text) {
		return cloudAgentActionContract{}
	}
	if cloudAgentActionContractDirectDramaWrite(text) {
		return cloudAgentActionContract{RequiredTool: agenttool.DramaProjectCreate, Label: "把正文写入短剧制作台"}
	}
	if cloudAgentActionContractDirectDramaCreate(text) {
		return cloudAgentActionContract{RequiredTool: agenttool.DramaProjectCreate, Label: "创建短剧作品"}
	}
	if page != nil && page.Kind == "drama" && cloudAgentActionContractDirectEpisodeCreate(text) {
		return cloudAgentActionContract{RequiredTool: agenttool.DramaEpisodeCreate, Label: "新增短剧集"}
	}
	return cloudAgentActionContract{}
}

func cloudAgentActionContractQuestion(text string) bool {
	for _, marker := range []string{"能不能", "可不可以", "可以吗", "能否", "可否", "是否", "怎么", "如何", "为什么", "什么是", "什么意思", "啥意思", "怎么回事", "咋回事", "了解", "介绍", "建议", "想法", "方向"} {
		if strings.Contains(text, marker) {
			return true
		}
	}
	return strings.HasSuffix(text, "吗") || strings.HasSuffix(text, "？") || strings.HasSuffix(text, "?")
}

func cloudAgentActionContractNegated(text string) bool {
	for _, marker := range []string{
		"不要写入", "别写入", "不写入", "无需写入", "不用写入",
		"不要创建", "别创建", "不创建", "无需创建", "不用创建",
		"不要添加", "别添加", "不添加", "无需添加", "不用添加",
	} {
		if strings.Contains(text, marker) {
			return true
		}
	}
	return false
}

func cloudAgentActionContractDirectDramaWrite(text string) bool {
	if !strings.Contains(text, "短剧") || !strings.Contains(text, "写入") {
		return false
	}
	return strings.Contains(text, "制作台") || strings.Contains(text, "制作") || strings.Contains(text, "项目")
}

func cloudAgentActionContractDirectDramaCreate(text string) bool {
	if !strings.Contains(text, "短剧") {
		return false
	}
	for _, marker := range []string{"做成短剧", "导入短剧", "生成短剧", "创建", "新建", "建立"} {
		if strings.Contains(text, marker) {
			return true
		}
	}
	return false
}

func cloudAgentActionContractDirectEpisodeCreate(text string) bool {
	runes := []rune(text)
	// 只匹配明确的“创建分镜集/章”动作词组，并且要求动词之后同一短句里出现“集/章”。
	// 不能用 strings.ContainsAny 按单字判断：例如“第1集导入…什么意思”里的“入”（来自“写入”）
	// 与“集”组合，会把普通导入报错解释误判为必须新建分镜集。
	for _, verb := range []string{"新增", "添加", "新建", "增加", "写入", "追加", "创建", "加一集", "加1集", "加一章", "加1章", "加个", "多加", "再加", "补一集", "补第"} {
		verbRunes := []rune(verb)
		for i := 0; i+len(verbRunes) <= len(runes); i++ {
			if string(runes[i:i+len(verbRunes)]) != verb {
				continue
			}
			if strings.ContainsAny(verb, "集章") {
				return true
			}
			end := i + len(verbRunes)
			limit := end + 12
			if limit > len(runes) {
				limit = len(runes)
			}
			for j := end; j < limit; j++ {
				if strings.ContainsRune("，,。；;!！？?\n", runes[j]) {
					break
				}
				if runes[j] == '集' || runes[j] == '章' {
					return true
				}
			}
		}
	}
	return false
}

func cloudAgentActionContractSatisfied(state *cloudAgentRuntime) bool {
	if state == nil || state.Request.ActionContract.RequiredTool == "" {
		return true
	}
	for _, message := range state.Canonical.Messages {
		if stringField(message, "role") != "tool" {
			continue
		}
		call, ok := cloudAgentPageObservationCall(state, stringField(message, "tool_call_id"))
		if !ok || call.Function.Name != state.Request.ActionContract.RequiredTool {
			continue
		}
		var result map[string]any
		if decodeErr := decodeCloudAgentJSONObject(stringField(message, "content"), &result); decodeErr != nil || result == nil {
			continue
		}
		status := stringField(result, "status")
		if status == "applied" || status == "completed" || status == "success" || status == "succeeded" {
			return true
		}
	}
	return false
}

func cloudAgentRequiredActionNudge(state *cloudAgentRuntime) map[string]any {
	label := "完成用户要求的实际操作"
	tool := "目标工具"
	latest := ""
	if state != nil {
		if state.Request.ActionContract.Label != "" {
			label = state.Request.ActionContract.Label
		}
		if state.Request.ActionContract.RequiredTool != "" {
			tool = state.Request.ActionContract.RequiredTool
		}
		latest = state.Request.Prompt
	}
	return cloudAgentRuntimeMessage(cloudAgentRuntimeContext{
		Kind:              cloudAgentContextRequiredAction,
		PendingTitle:      label,
		Detail:            "用户要求完成真实页面或业务操作。请调用 " + tool + "，工具返回真实成功结果后再结束本轮。若缺少必要信息，请先向用户提问。",
		LatestUserMessage: latest,
	})
}

func cloudAgentPiRequiredActionNudge(state *cloudAgentRuntime) string {
	return stringField(cloudAgentRequiredActionNudge(state), "content")
}
