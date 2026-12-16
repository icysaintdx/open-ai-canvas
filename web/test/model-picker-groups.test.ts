import { expect, test } from "bun:test";
import { groupModelsForPicker, modelChannelLabel } from "../src/lib/model-picker-groups";
import { groupModelsByDisplayName, modelCompatibilityError, modelGroupReferenceLimits, resolveCompatibleModel } from "../src/lib/model-selection";
import { modelQuoteRequest, priceTiersForCurrentSelection, priceTierSummaryLabel } from "../src/lib/model-pricing";
import { modelCatalogChannels, systemChannelModelChannels } from "../src/lib/user-session";
import type { PublicChannelCatalog, PublicChannelModel, PublicLogicalModel } from "../src/services/api/logical-models";
import { defaultConfig, logicalModelIDForConfig, normalizeConfigSnapshot, resolveModelRequestConfig, selectableModelsByCapability } from "../src/stores/use-config-store";
import { defaultModelCapabilityConfig } from "../src/lib/model-capabilities";
import { buildGenerationConfig } from "../src/lib/canvas/canvas-project-generation";
import { CanvasNodeType } from "../src/types/canvas";

function model(label = "", price = 300000, modelKey = "seedance-2.0", displayName = modelKey === "seedance-2.0" ? "Seedance 2.0" : modelKey): PublicChannelModel {
    return {
        id: `${modelKey}-${label || "default"}`,
        modelKey,
        displayName,
        channelLabel: label,
        description: label ? `${label}的使用说明` : "",
        icon: "ByteDance",
        capability: "video",
        protocol: "seedance",
        available: true,
        pricingMode: "provider",
        priceLabel: "",
        capabilityConfig: defaultModelCapabilityConfig("seedance", "seedance-2.0"),
        priceTiers: [{ id: "tier", selector: {}, resolution: "*", videoSeconds: 0, billingMode: "per_second", unitPriceMicrocredits: price, inputTokenPriceMicrocredits: 0, outputTokenPriceMicrocredits: 0, cachedTokenPriceMicrocredits: 0 }],
    };
}

function fixture() {
    const channels: PublicChannelCatalog[] = [
        { id: "a", name: "正常渠道", displayName: "正常渠道", models: [model()] },
        { id: "b", name: "渠道 B", displayName: "渠道 B", models: [model("优惠渠道-993")] },
        { id: "c", name: "渠道 C", displayName: "渠道 C", models: [model("特惠渠道-730", 200000)] },
    ];
    return normalizeConfigSnapshot({ config: { ...defaultConfig, channels: systemChannelModelChannels(channels), model: "b::seedance-2.0", videoModel: "b::seedance-2.0" } }).config;
}

test("视频预告按一级排序并去重，同名可用项优先，预告不产生模型值", () => {
    const config = { ...fixture(), displayGroupOrder: ["其他视频模型", "Seedance 2.0"] };
    const options = selectableModelsByCapability(config, "video");
    const groups = groupModelsForPicker(config, options, [
        { name: "Seedance 2.0", optionName: "优惠渠道-993", icon: "" },
        { name: " Seedance 2.0 ", optionName: "新版本", icon: "" },
        { name: "Seedance 2.0", optionName: "新版本", icon: "Jimeng" },
        { name: "其他视频模型", optionName: "可灵", icon: "Kling" },
    ]);
    expect(groups.map((group) => group.label)).toEqual(config.displayGroupOrder);
    expect(groups[0].models).toEqual([]);
    expect(groups[0].previews).toEqual([{ label: "可灵", icon: "Kling" }]);
    expect(groups[1].icon).toBe("ByteDance");
    expect(groups[1].previews).toEqual([{ label: "新版本", icon: "Jimeng" }]);
    expect(groups[1].models.flatMap((item) => item.models).sort()).toEqual([...options].sort());
    expect(selectableModelsByCapability(config, "video")).toEqual(options);
});

test("商品模式下直连型号按系列展示，不改请求键和渠道模式", () => {
    const names = ["Claude Fable 5.2", "Claude Opus 5.5", "GPT 6.2 Sol", "Gemini 4 Carbon", "Gemini Nano Banana 3", "GPT Image 2.6", "Midjourney"];
    const models = names.map((name, index) => ({ ...model("ISaint", 300000, `key${index}`, name), capability: index < 4 ? "text" : "image" }));
    const catalog = { source: "system" as const, channels: [{ id: "direct", name: "", displayName: "", models }] };
    const channels = modelCatalogChannels({ ...catalog, displayMode: "product" });
    expect(channels[0].modelCosts?.map((item) => item.displayName)).toEqual(["Claude", "Claude", "GPT", "Gemini", "Gemini Nano Banana", "GPT Image", "MJ"]);
    expect(channels[0].modelCosts?.map((item) => item.channelLabel)).toEqual([...names.slice(0, 4), "Nano Banana 3", ...names.slice(5)]);
    expect(channels[0].models).toEqual(models.map((item) => item.modelKey));
    expect(modelCatalogChannels({ ...catalog, displayMode: "channel" })[0].modelCosts?.map((item) => item.displayName)).toEqual(names);
});

test("same model display name groups all channels and preserves their prices", () => {
    const config = fixture();
    const groups = groupModelsForPicker(config, selectableModelsByCapability(config, "video"));
    expect(groups).toHaveLength(1);
    expect(config.channels.map((channel) => channel.modelCosts![0].description)).toEqual(["", "优惠渠道-993的使用说明", "特惠渠道-730的使用说明"]);
    expect(groups.map((group) => [group.label, group.kind, group.models.map((item) => [item.label, item.models])])).toEqual([
        [
            "Seedance 2.0",
            "product",
            [
                ["seedance-2.0", ["a::seedance-2.0"]],
                ["优惠渠道-993", ["b::seedance-2.0"]],
                ["特惠渠道-730", ["c::seedance-2.0"]],
            ],
        ],
    ]);
    expect(config.channels.map((channel) => priceTierSummaryLabel(priceTiersForCurrentSelection(channel.modelCosts![0].logicalPriceTiers!, "video", config)))).toEqual(["0.3 积分/秒", "0.3 积分/秒", "0.2 积分/秒"]);
});

test("grouping uses display name even when model keys differ, without merging channel options", () => {
    const channels = systemChannelModelChannels([
        { id: "mita", name: "秘塔", displayName: "秘塔", models: [model("秘塔（满血渠道）", 90_000, "MiniMax H3", "MiniMax H3")] },
        { id: "other", name: "其他供应商", displayName: "其他供应商", models: [model("秘塔（满血渠道）", 80_000, "minimax-h3-alt", "MiniMax H3")] },
    ]);
    const config = normalizeConfigSnapshot({ config: { ...defaultConfig, channels } }).config;
    const groups = groupModelsForPicker(config, selectableModelsByCapability(config, "video"));
    expect(groups).toHaveLength(1);
    expect(groups[0].label).toBe("MiniMax H3");
    expect(groups[0].models.map((item) => item.models)).toEqual([["mita::MiniMax H3"], ["other::minimax-h3-alt"]]);
    expect(groups[0].models.map((item) => item.label)).toEqual(["秘塔（满血渠道）", "秘塔（满血渠道）"]);
});

test("catalog projection keeps promotional tags scoped to each channel model", () => {
    const channels = systemChannelModelChannels([
        { id: "a", name: "A", displayName: "A", models: [{ ...model("A", 100_000), tags: [{ text: "限时特价", color: "purple" }] }] },
        { id: "b", name: "B", displayName: "B", models: [{ ...model("B", 200_000), tags: [{ text: "官方1折", color: "gold" }] }] },
    ]);
    const config = normalizeConfigSnapshot({ config: { ...defaultConfig, channels } }).config;
    expect(config.channels[0].modelCosts![0].tags).toEqual([{ text: "限时特价", color: "purple" }]);
    expect(config.channels[1].modelCosts![0].tags).toEqual([{ text: "官方1折", color: "gold" }]);
});

test("selection and quote keep the chosen channel even when another channel is cheaper", () => {
    const config = fixture();
    const value = "b::seedance-2.0";
    expect(resolveCompatibleModel(config, value, { capability: "video" })).toBe(value);
    expect(resolveModelRequestConfig(config, value)).toMatchObject({ channelId: "b", model: "seedance-2.0" });
    expect(modelQuoteRequest(config, value, "video")).toMatchObject({ channelId: "b", modelKey: "seedance-2.0" });
    config.channels[1].modelCosts![0].channelLabel = "新展示名";
    expect(modelChannelLabel(config, value)).toBe("新展示名");
    expect(resolveModelRequestConfig(config, value)).toMatchObject({ channelId: "b", model: "seedance-2.0" });
});

function sameChannelVariants() {
    const channels = systemChannelModelChannels([{ id: "comfy", name: "Comfy", displayName: "Comfy", models: [model("高速版", 100_000, "h3-fast", "MiniMax H3"), model("多图一致性", 200_000, "h3-multi", "MiniMax H3")] }]);
    return normalizeConfigSnapshot({ config: { ...defaultConfig, channels, model: "comfy::h3-multi", videoModel: "comfy::h3-multi" } }).config;
}

test("same-channel system variants retain explicit model identity through selection, generation and quote", () => {
    const config = sameChannelVariants();
    const options = selectableModelsByCapability(config, "video");
    expect(groupModelsForPicker(config, options)[0].models).toHaveLength(2);
    expect(groupModelsByDisplayName(config, options).map((group) => group.models)).toEqual(options.map((value) => [value]));
    for (const value of options) {
        expect(resolveCompatibleModel(config, value, { capability: "video" })).toBe(value);
        const generation = buildGenerationConfig(
            config,
            {
                id: "video",
                type: CanvasNodeType.Video,
                title: "Video",
                position: { x: 0, y: 0 },
                width: 100,
                height: 100,
                metadata: { model: value, generationMode: "video" },
            },
            "video",
        );
        expect(generation.model).toBe(value);
        expect(resolveModelRequestConfig(generation, generation.model)).toMatchObject({ channelId: "comfy", model: value.split("::")[1] });
        expect(modelQuoteRequest(config, value, "video")).toMatchObject({ channelId: "comfy", modelKey: value.split("::")[1] });
    }
});

test("same-channel system variants do not borrow capabilities or reroute incompatible selections", () => {
    const config = sameChannelVariants();
    config.channels[0].modelCosts![0].capabilityConfig!.video!.references.maxImages = 0;
    config.channels[0].modelCosts![1].capabilityConfig!.video!.references.maxImages = 2;
    const requirements = { capability: "video" as const, input: { textCount: 1, imageCount: 1, videoCount: 0, audioCount: 0, characterCount: 0 } };
    expect(modelGroupReferenceLimits(config, "comfy::h3-fast", "video")?.maxImages).toBe(0);
    expect(modelCompatibilityError(config, "comfy::h3-fast", requirements)).not.toBe("");
    expect(resolveCompatibleModel(config, "comfy::h3-fast", requirements)).toBe("comfy::h3-fast");
    expect(resolveCompatibleModel(config, "comfy::h3-multi", requirements)).toBe("comfy::h3-multi");
});

test("different display names in one channel create distinct first-level groups", () => {
    const config = fixture();
    const extra = systemChannelModelChannels([
        {
            id: "volc",
            name: "火山引擎",
            displayName: "火山引擎",
            models: [model("Seedance 2 Mini", 300000, "seedance-2-mini", "Seedance 2 Mini"), model("Seedance 2.0 Fast", 300000, "seedance-2-fast", "Seedance 2.0 Fast"), model("Seedance 2.0", 300000, "seedance-2", "Seedance 2.0")],
        },
    ]);
    const groups = groupModelsForPicker({ ...config, channels: extra }, selectableModelsByCapability({ ...config, channels: extra }, "video"));
    expect(groups).toHaveLength(3);
    expect(groups.map((group) => group.label)).toEqual(["Seedance 2 Mini", "Seedance 2.0", "Seedance 2.0 Fast"]);
    const displayGroupOrder = ["Seedance 2.0 Fast", "Seedance 2 Mini", "Seedance 2.0"];
    const ordered = { ...config, channels: extra, displayGroupOrder };
    expect(groupModelsForPicker(ordered, selectableModelsByCapability(ordered, "video")).map((group) => group.label)).toEqual(displayGroupOrder);
    expect(groups.every((group) => group.kind === "product" && group.models.length === 1)).toBe(true);
});

test("group metadata is stable across channel reorder and current selection", () => {
    const config = fixture();
    config.channels[1].modelCosts![0].displayName = "不同展示名";
    config.channels[1].modelCosts![0].icon = "Jimeng";
    const options = selectableModelsByCapability(config, "video");
    const first = groupModelsForPicker(config, options).find((group) => group.label === "不同展示名")!;
    const reordered = groupModelsForPicker({ ...config, channels: [...config.channels].reverse(), model: "c::seedance-2.0" }, options).find((group) => group.label === "不同展示名")!;
    expect([reordered.label, reordered.icon]).toEqual([first.label, first.icon]);
    expect(reordered.models[0].models).toEqual(["b::seedance-2.0"]);
});

test("each channel keeps its own capability restrictions", () => {
    const config = fixture();
    config.channels[0].modelCosts![0].capabilityConfig!.video!.references.maxImages = 0;
    config.channels[1].modelCosts![0].capabilityConfig!.video!.references.maxImages = 2;
    config.channels[1].modelCosts![0].capabilityConfig!.video!.operations = ["image_to_video"];
    const requirements = { capability: "video" as const, input: { textCount: 1, imageCount: 1, videoCount: 0, audioCount: 0, characterCount: 0 } };
    expect(modelCompatibilityError(config, "a::seedance-2.0", requirements)).not.toBe("");
    expect(modelCompatibilityError(config, "b::seedance-2.0", requirements)).toBe("");
    expect(groupModelsForPicker(config, selectableModelsByCapability(config, "video"))[0].models).toHaveLength(3);
});

test("managed products appear once alongside uncovered routes while personal models stay separate", () => {
    const config = fixture();
    config.channels[1].id = "managed";
    config.channels[1].modelCosts![0].logicalModelId = "logical-test";
    config.channels[2].scope = "user";
    const groups = groupModelsForPicker(config, ["a::seedance-2.0", "managed::seedance-2.0", "c::seedance-2.0"]);
    expect(groups.map((item) => item.kind)).toEqual(["product", "channel"]);
    expect(groups[0].models.flatMap((item) => item.models).sort()).toEqual(["a::seedance-2.0", "managed::seedance-2.0"]);
    expect(groupModelsForPicker(config, [])).toEqual([]);
});

function product(id: string, billingMode: PublicLogicalModel["billingMode"], sortOrder: number): PublicLogicalModel {
    return {
        id,
        code: id,
        name: "Seedance 2.5",
        description: "",
        capability: "video",
        sortOrder,
        pricePolicy: "unified",
        billingMode,
        unitPriceMicrocredits: 300000,
        inputPriceMicrocredits: 0,
        outputPriceMicrocredits: 0,
        cachedPriceMicrocredits: 0,
        priceTiers: [],
        legacyModelIds: [],
        capabilitySpec: { version: 1, capability: "video", operations: ["text_to_video"] },
        capabilityProfiles: [],
        defaultOptions: {},
        available: true,
    };
}

test("product IDs survive catalog reorder and same-name products never share capabilities or quotes", () => {
    const products = [product("second", "per_second", 1), product("clip", "fixed_request", 2), { ...product("full", "fixed_request", 3), name: "Seedance 2.5 满血" }];
    for (const models of [products, [...products].reverse()]) {
        const channels = modelCatalogChannels({ source: "system", displayMode: "product", models, channels: [] });
        const config = normalizeConfigSnapshot({ config: { ...defaultConfig, channels, model: "managed::clip", videoModel: "managed::clip" } }).config;
        const options = selectableModelsByCapability(config, "video");
        const groups = groupModelsForPicker(config, options);
        expect(groups.map((group) => group.label)).toEqual(["Seedance 2.5"]);
        expect(groups[0].models.map((item) => [item.label, item.models])).toEqual([
            ["按秒", ["managed::second"]],
            ["按条", ["managed::clip"]],
            ["按条·满血", ["managed::full"]],
        ]);
        expect(groupModelsByDisplayName(config, options)).toHaveLength(3);
        expect(logicalModelIDForConfig(config)).toBe("clip");
        expect(logicalModelIDForConfig({ ...config, model: "removed::clip" })).toBe("");
        expect(modelQuoteRequest(config, "managed::second", "video")).toMatchObject({ logicalModelID: "second" });
    }
});

test("only available published products hide covered models and channel mode ignores products", () => {
    const models = [product("live", "per_second", 1), { ...product("offline", "per_second", 2), available: false }];
    const channels = [{ id: "provider", name: "Provider", displayName: "Provider", models: ["live", "offline", "draft"].map((id) => ({ ...model(id, 300000, id), coveredByLogicalModelId: id })) }];
    const project = (displayMode: "channel" | "product") => modelCatalogChannels({ source: "system", displayMode, models, channels }).map((channel) => [channel.id, channel.models]);
    expect(project("product")).toEqual([
        ["managed", ["live"]],
        ["provider", ["offline", "draft"]],
    ]);
    expect(project("channel")).toEqual([["provider", ["live", "offline", "draft"]]]);
});

test("new models share 未分类 while explicit groups equal to model IDs remain intact", () => {
    const channels = systemChannelModelChannels([{ id: "upstream", name: "Provider", displayName: "Provider", models: [model("upstream-a", 300000, "a", "未分类"), model("upstream-b", 300000, "b", "未分类"), model("upstream-c", 300000, "c", "c")] }]);
    const config = normalizeConfigSnapshot({ config: { ...defaultConfig, channels } }).config;
    const groups = groupModelsForPicker(config, selectableModelsByCapability(config, "video"));
    expect(groups.map((group) => group.label)).toEqual(["未分类", "c"]);
    expect(groups[0].models.map((item) => [item.label, item.models])).toEqual([
        ["upstream-a", ["upstream::a"]],
        ["upstream-b", ["upstream::b"]],
    ]);
    expect(groups[1].models[0].models).toEqual(["upstream::c"]);
});
