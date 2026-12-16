import { expect, test } from "bun:test";
import { logicalModelChannel } from "../src/lib/user-session";
import type { PublicLogicalModel } from "../src/services/api/logical-models";

function video(modes: PublicLogicalModel["billingMode"][], overrides: Partial<PublicLogicalModel> = {}): PublicLogicalModel {
    return {
        id: "video",
        code: "video",
        name: "视频模型",
        description: "",
        capability: "video",
        sortOrder: 1,
        pricePolicy: "channel",
        billingMode: "fixed_request",
        unitPriceMicrocredits: 0,
        inputPriceMicrocredits: 0,
        outputPriceMicrocredits: 0,
        cachedPriceMicrocredits: 0,
        priceTiers: modes.map((billingMode, index) => ({
            billingMode,
            selector: { videoSeconds: String(5 + index * 5) },
            resolution: "*",
            videoSeconds: 5 + index * 5,
            unitPriceMicrocredits: 100000,
            inputTokenPriceMicrocredits: 0,
            outputTokenPriceMicrocredits: 0,
            cachedTokenPriceMicrocredits: 0,
        })),
        legacyModelIds: [],
        capabilitySpec: { version: 1, capability: "video", operations: ["text_to_video"] },
        capabilityProfiles: [],
        defaultOptions: {},
        available: true,
        ...overrides,
    };
}

function projected(product: PublicLogicalModel) {
    return logicalModelChannel([product])!.modelCosts![0];
}

test("channel video derives the label from all tiers without changing pricing fields", () => {
    const product = video(["per_second", "per_second"], { name: "视频模型 满血" });
    const cost = projected(product);
    expect(cost.channelLabel).toBe("按秒·满血");
    expect(cost.billingMode).toBe("fixed_request");
    expect(cost.logicalPriceTiers).toEqual(product.priceTiers);
    expect(projected(video(["fixed_request"], { billingMode: "per_second" })).channelLabel).toBe("按条");
    expect(projected(video(["token"])).channelLabel).toBe("按 Token");
});

test("mixed video tiers do not depend on their order", () => {
    expect(projected(video(["fixed_request", "per_second"])).channelLabel).toBe("混合计费");
    expect(projected(video(["per_second", "fixed_request"])).channelLabel).toBe("混合计费");
});

test("missing channel tiers do not imply a fixed charge", () => {
    expect(projected(video([])).channelLabel).toBe("跟随渠道");
});

test("unified video still uses product pricing", () => {
    expect(projected(video(["per_second"], { pricePolicy: "unified" })).channelLabel).toBe("按条");
});

test("logical product option name overrides the generated secondary label", () => {
    const product = video(["per_second"], { name: "Seedance 2.5 官转", optionName: "官转A" });
    expect(projected(product).displayName).toBe("Seedance 2.5 官转");
    expect(projected(product).channelLabel).toBe("官转A");
});
