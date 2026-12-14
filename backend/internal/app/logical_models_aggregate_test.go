package app

import "testing"

func TestAggregateKeyOfNormalizesNoiseButKeepsSellingMode(t *testing.T) {
	perSecond := aggregateKeyOf("video", "per_second", "video-38", "Seedance 2.5 按秒-30图/10视/10音（1号）")
	sameModel := aggregateKeyOf("video", "per_second", "doubao-seedance-2-5", "seedance 2.5 按秒-30图/10视/10音(12号)")
	if perSecond != sameModel {
		t.Fatalf("call number, capacity segment and spacing must not split the product: %q vs %q", perSecond, sameModel)
	}
	perRequest := aggregateKeyOf("video", "fixed_request", "video-38", "Seedance 2.5 按条-30图/10视/10音（1号）")
	if perRequest == perSecond {
		t.Fatalf("按条 and 按秒 are different products: %q", perRequest)
	}
	full := aggregateKeyOf("video", "fixed_request", "", "Seedance 2.5 满血按条-30图/10视/10音（1号）")
	if full == perRequest {
		t.Fatalf("质量档必须留在键里，避免把价差几倍的线路合并: %q", full)
	}
	if aggregateKeyOf("image", "fixed_request", "", "Seedance 2.5 按条（1号）") == perRequest {
		t.Fatal("不同能力不能合并")
	}
}

func TestAggregateDisplayNameStripsChannelNoise(t *testing.T) {
	cases := map[string]string{
		"Kling 4全参按秒-10图/5视/0音 （20号）":       "Kling 4全参",
		"sd 2.0按秒-9图/3视/3音（5号）":           "sd 2.0",
		"HappyWan 全参·按条-50图/10视/10音（1号）": "HappyWan 全参",
	}
	for input, want := range cases {
		if got := aggregateDisplayNameOf("", input); got != want {
			t.Fatalf("aggregateDisplayNameOf(%q) = %q, want %q", input, got, want)
		}
	}
	if got := aggregateDisplayNameOf("sd-2.0", ""); got != "sd-2.0" {
		t.Fatalf("empty display name must fall back to model key, got %q", got)
	}
	if got := aggregateDisplayNameOf("gemini-nano-banana-3", "未分类"); got != "gemini-nano-banana-3" {
		t.Fatalf("placeholder name must fall back to model key, got %q", got)
	}
	if aggregateKeyOf("image", "fixed_request", "gemini-nano-banana-3", "未分类") == aggregateKeyOf("image", "fixed_request", "gpt-image-2", "未分类") {
		t.Fatal("不同模型不能因为都叫「未分类」被合成一个商品")
	}
}

func TestNormalizeAggregateBillingKeepsMeteredFamiliesApart(t *testing.T) {
	if normalizeAggregateBilling("per_second") != normalizeAggregateBilling("PER_SECOND") {
		t.Fatal("case must not matter")
	}
	if normalizeAggregateBilling("per_second") == normalizeAggregateBilling("token") {
		t.Fatal("按秒 与 按 token 单价口径不同，不能合成一类")
	}
	if normalizeAggregateBilling("fixed_request") != "per-request" || normalizeAggregateBilling("") != "per-request" {
		t.Fatal("fixed_request is the default 按条 口径")
	}
}

func TestIntersectCapabilitySpecsTakesOptionIntersectionAndInputUnion(t *testing.T) {
	specs := []CapabilitySpec{
		{Version: 1, Capability: "video", Inputs: map[string]InputConstraint{"image": {Min: 1, Max: 9}}, Options: map[string]OptionConstraint{"imageResolution": {Values: []any{"720P", "1080P"}}}},
		{Version: 1, Capability: "video", Inputs: map[string]InputConstraint{"image": {Min: 1, Max: 4}, "video": {Min: 0, Max: 1}}, Options: map[string]OptionConstraint{"imageResolution": {Values: []any{"1080P", "4K"}}}},
	}
	got := intersectCapabilitySpecs(specs)
	resolution := got.Options["imageResolution"]
	if len(resolution.Values) != 1 || resolution.Values[0] != "1080P" {
		t.Fatalf("resolution intersection = %#v", resolution.Values)
	}
	if got.Inputs["image"].Max != 9 {
		t.Fatalf("image inputs should keep the wider union range, got %#v", got.Inputs["image"])
	}
	if _, ok := got.Options["videoSeconds"]; ok {
		t.Fatal("options missing from one route must be dropped")
	}
}

func TestIntersectOptionConstraintsKeepsWildcardAndNumericRange(t *testing.T) {
	lo, hi := 1.0, 10.0
	numeric, ok := intersectOptionConstraints([]OptionConstraint{{Min: &lo, Max: &hi}, {Min: &lo}})
	if !ok || numeric.Min == nil || *numeric.Min != 1 {
		t.Fatalf("numeric range = %#v", numeric)
	}
	wild, ok := intersectOptionConstraints([]OptionConstraint{{Values: []any{"*"}}, {Values: []any{"16:9"}}})
	if !ok || len(wild.Values) != 1 || wild.Values[0] != "16:9" {
		t.Fatalf("wildcard should defer to the enumerated route: %#v", wild)
	}
	empty, ok := intersectOptionConstraints([]OptionConstraint{{Values: []any{"720P"}}, {Values: []any{"1080P"}}})
	if ok {
		t.Fatalf("disjoint enumerations must be dropped, got %#v", empty)
	}
}