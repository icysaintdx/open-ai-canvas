package app

import (
	"encoding/json"
	"testing"

	"yingce/backend/internal/protocol"
)

func TestWeixiangBundledManifestLoadsAsHostAdapter(t *testing.T) {
	raw, err := json.Marshal(weixiangProtocolManifest())
	if err != nil {
		t.Fatal(err)
	}
	adapters, err := protocol.LoadInstalledProviders(raw, protocol.Builtins().Resolve)
	if err != nil {
		t.Fatal(err)
	}
	if len(adapters) != 1 {
		t.Fatalf("adapters = %d", len(adapters))
	}
	adapter := adapters[0]
	meta := adapter.Metadata()
	if meta.ID != "weixiang-media-jobs" || len(meta.Categories) != 1 || meta.Categories[0] != protocol.CapabilityVideo {
		t.Fatalf("metadata = %#v", meta)
	}
	if _, ok := adapter.(protocol.MediaUploadAdapter); !ok {
		t.Fatal("host-backed manifest must forward media upload")
	}
	if _, ok := adapter.(protocol.ResultAdapter); !ok {
		t.Fatal("host-backed manifest must forward result download")
	}
	if _, ok := adapter.(protocol.ResultCapability); !ok || !adapter.(protocol.ResultCapability).ResultAvailable() {
		t.Fatal("host-backed manifest must advertise result download")
	}
}
