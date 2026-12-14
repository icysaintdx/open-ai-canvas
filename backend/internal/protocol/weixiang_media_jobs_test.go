package protocol

import (
	"context"
	"encoding/json"
	"testing"
)

func TestWeixiangMediaJobsUploadCreatePollResult(t *testing.T) {
	adapter := weixiangMediaJobs()
	uploader, ok := adapter.(MediaUploadAdapter)
	if !ok {
		t.Fatal("weixiang adapter must expose media upload")
	}
	if kinds := uploader.UploadKinds(); len(kinds) != 3 {
		t.Fatalf("upload kinds = %v", kinds)
	}
	media := MediaReference{Kind: "image", URL: "https://cdn.example.com/图片 1.png", Name: "图片1"}
	upload, err := uploader.BuildUpload(context.Background(), RequestContext{}, media)
	if err != nil {
		t.Fatal(err)
	}
	if upload.Method != "POST" || upload.Path != "/assets/reference" || upload.ContentType != "application/octet-stream" {
		t.Fatalf("upload spec = %#v", upload)
	}
	if upload.Headers["Idempotency-Key"] == "" || upload.Query["name"][0] != "图片1" {
		t.Fatalf("upload headers/query = %#v %#v", upload.Headers, upload.Query)
	}
	if _, ok := upload.Body.(RawMediaBody); !ok {
		t.Fatalf("upload body = %T", upload.Body)
	}
	assetID, err := uploader.ParseUpload(context.Background(), []byte(`{"asset":{"id":"asset-1"}}`))
	if err != nil || assetID != "asset-1" {
		t.Fatalf("asset id = %q, err = %v", assetID, err)
	}

	request := GenerationRequest{
		Model:       "model-05-8f8273e01dc501a7d93658e1",
		Prompt:      "镜头推进",
		Duration:    5,
		Resolution:  "1080p",
		AspectRatio: "9:16",
		Images: []MediaReference{{Kind: "image", Name: "图片1", Metadata: map[string]any{MediaUploadIDKey: "asset-1"}}},
		Videos: []MediaReference{{Kind: "video", Name: "视频1", Metadata: map[string]any{MediaUploadIDKey: "asset-2"}}},
	}
	create, err := adapter.BuildCreate(context.Background(), RequestContext{Request: request})
	if err != nil {
		t.Fatal(err)
	}
	body, _ := json.Marshal(create.Body)
	var payload map[string]any
	_ = json.Unmarshal(body, &payload)
	if payload["model"] != request.Model || payload["duration"] != float64(5) || payload["resolution"] != "1080P" || payload["ratio"] != "9:16" {
		t.Fatalf("create body = %s", body)
	}
	if payload["acceptPricing"] != true {
		t.Fatalf("acceptPricing missing: %s", body)
	}
	ids, _ := payload["referenceAssetIds"].([]any)
	if len(ids) != 2 || ids[0] != "asset-1" || ids[1] != "asset-2" {
		t.Fatalf("reference ids = %#v", payload["referenceAssetIds"])
	}

	poll, err := adapter.BuildPoll(context.Background(), PollContext{TaskID: "job-1"})
	if err != nil || poll.Path != "/media/jobs/job-1" {
		t.Fatalf("poll spec = %#v, err = %v", poll, err)
	}
	pollBody := []byte(`{"job":{"id":"job-1","state":"succeeded","assetAvailable":true,"assetId":"asset-9","assetName":"out.mp4","duration":5,"resolution":"1080P"}}`)
	state, err := adapter.ParsePoll(context.Background(), PollContext{TaskID: "job-1"}, pollBody)
	if err != nil || state.Status != StatusSucceeded || state.Result == nil || len(state.Result.Videos) != 1 {
		t.Fatalf("poll state = %#v, err = %v", state, err)
	}
	if state.Result.Videos[0].Metadata["assetId"] != "asset-9" || state.Result.Videos[0].URL != "" {
		t.Fatalf("poll video = %#v", state.Result.Videos[0])
	}

	resultAdapter, ok := adapter.(ResultAdapter)
	if !ok {
		t.Fatal("weixiang adapter must expose result download")
	}
	resultSpec, err := resultAdapter.BuildResult(context.Background(), PollContext{TaskID: "job-1", Result: state.Result})
	if err != nil {
		t.Fatal(err)
	}
	if resultSpec.Method != "GET" || resultSpec.Path != "/assets/asset-9/content" || resultSpec.Query["download"][0] != "1" {
		t.Fatalf("result spec = %#v", resultSpec)
	}

	failed, err := adapter.ParsePoll(context.Background(), PollContext{TaskID: "job-2"}, []byte(`{"job":{"id":"job-2","state":"failed","errorCode":"generation_failed"}}`))
	if err != nil || failed.Status != StatusFailed || failed.Message != "generation_failed" {
		t.Fatalf("failed state = %#v, err = %v", failed, err)
	}
}
