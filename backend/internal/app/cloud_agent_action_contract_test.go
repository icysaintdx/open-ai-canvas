package app

import (
	"testing"

	agenttool "yingce/backend/internal/agent/tool"
)

func TestCloudAgentActionContractDetectsDirectDramaWrite(t *testing.T) {
	contract := cloudAgentActionContractFor("把刚才生成的小说直接写入短剧制作台", &CloudAgentPageContext{Kind: "workspace", PageID: "home"})
	if contract.RequiredTool != agenttool.DramaProjectCreate {
		t.Fatalf("required tool = %q", contract.RequiredTool)
	}
	if cloudAgentActionContractFor("帮我想一个短剧方向", &CloudAgentPageContext{Kind: "workspace", PageID: "home"}).RequiredTool != "" {
		t.Fatal("creative discussion was treated as an immediate write")
	}
}

func TestCloudAgentActionContractSeparatesQuestionsNegationsAndEpisodes(t *testing.T) {
	for _, prompt := range []string{
		"怎么创建短剧",
		"能不能直接写入短剧制作台",
		"不要创建短剧",
		"我想了解创建短剧的流程",
	} {
		if contract := cloudAgentActionContractFor(prompt, &CloudAgentPageContext{Kind: "workspace", PageID: "home"}); contract.RequiredTool != "" {
			t.Fatalf("prompt %q incorrectly required %s", prompt, contract.RequiredTool)
		}
	}
	if contract := cloudAgentActionContractFor("创建一个短剧项目", &CloudAgentPageContext{Kind: "workspace", PageID: "home"}); contract.RequiredTool != agenttool.DramaProjectCreate {
		t.Fatalf("project creation contract = %+v", contract)
	}
	if contract := cloudAgentActionContractFor("添加第三章正文", &CloudAgentPageContext{Kind: "drama", ProjectID: "project"}); contract.RequiredTool != agenttool.DramaEpisodeCreate {
		t.Fatalf("episode creation contract = %+v", contract)
	}
	if contract := cloudAgentActionContractFor("添加第三章正文", &CloudAgentPageContext{Kind: "workspace", PageID: "home"}); contract.RequiredTool != "" {
		t.Fatalf("episode creation escaped its drama page scope: %+v", contract)
	}
	for _, prompt := range []string{
		"第1集:直通保真导入需要时长列，例如镜号、时长、动作、台词 \n以上报错 什么意思",
		"第1集导入需要增加时长列",
		"第2集这段导入报错是什么原因",
	} {
		if contract := cloudAgentActionContractFor(prompt, &CloudAgentPageContext{Kind: "drama", ProjectID: "project"}); contract.RequiredTool != "" {
			t.Fatalf("prompt %q incorrectly required %s", prompt, contract.RequiredTool)
		}
	}
	for _, prompt := range []string{"新增第2集", "添加第三章正文", "加一集", "在项目里追加一集分镜"} {
		if contract := cloudAgentActionContractFor(prompt, &CloudAgentPageContext{Kind: "drama", ProjectID: "project"}); contract.RequiredTool != agenttool.DramaEpisodeCreate {
			t.Fatalf("prompt %q episode creation contract = %+v", prompt, contract)
		}
	}
}

func TestCloudAgentActionContractRequiresARealToolReceipt(t *testing.T) {
	call := cloudAgentStoryboardCall(t, agenttool.DramaProjectCreate, "create", map[string]any{"title": "作品", "sourceText": "第一章 正文", "sourceFormat": "novel"})
	state := &cloudAgentRuntime{
		Request: CloudAgentRequest{ActionContract: cloudAgentActionContract{RequiredTool: agenttool.DramaProjectCreate}},
		Canonical: canonicalAgentRequest{Messages: []map[string]any{
			{"role": "assistant", "tool_calls": []map[string]any{{"id": call.ID, "function": map[string]any{"name": call.Function.Name, "arguments": call.Function.Arguments}}}},
			{"role": "tool", "tool_call_id": call.ID, "content": `{"status":"requested"}`},
		}},
	}
	if cloudAgentActionContractSatisfied(state) {
		t.Fatal("a requested but unapplied tool receipt satisfied the contract")
	}
	state.Canonical.Messages[1]["content"] = `{"status":"applied","projectId":"project-1"}`
	if !cloudAgentActionContractSatisfied(state) {
		t.Fatal("applied tool receipt did not satisfy the contract")
	}
}
