import { describe, expect, test } from "bun:test";

import { normalizeAdminLogicalModel, type AdminLogicalModel } from "../src/services/api/logical-models";
import { hasProductSpec, productRouteReferences } from "../src/pages/admin/logical-models/product-inspection";

function legacyModel() {
    return {
        id: "model-1",
        code: "seedance",
        name: "Seedance",
        description: "",
        capability: "video",
        sortOrder: 0,
        pricePolicy: "channel",
        billingMode: "fixed_request",
        unitPriceMicrocredits: 0,
        inputPriceMicrocredits: 0,
        outputPriceMicrocredits: 0,
        cachedPriceMicrocredits: 0,
        capabilitySpec: { version: 1, capability: "video" },
        enabled: true,
        activeRevisionId: "revision-1",
        revisionVersion: 1,
        available: false,
    } as AdminLogicalModel;
}

describe("后台前台模型响应归一化", () => {
    test("异常商品的空能力不能用于摘要、模拟或直接切换状态", () => {
        const model = legacyModel();
        expect(hasProductSpec(model)).toBe(true);
        for (const capabilitySpec of [null, {}, { version: 0, capability: "" }]) {
            const invalid = normalizeAdminLogicalModel({ ...model, capabilitySpec, routes: null, priceTiers: null } as unknown as AdminLogicalModel);
            expect(hasProductSpec(invalid)).toBe(false);
            expect(productRouteReferences([invalid], ["sku"])).toEqual([]);
        }
    });

    test("批删预查按渠道模型 ID 匹配所有商品，包含停用线路", () => {
        const product = legacyModel();
        product.enabled = false;
        product.routes = [
            { id: "r1", channelModelId: "sku", enabled: false },
            { id: "r2", channelModelId: "other" },
        ] as AdminLogicalModel["routes"];
        const products = [product, { ...product, id: "model-2" }];
        expect(productRouteReferences(products, ["missing", "sku"]).map(({ product, route }) => [product.id, route.id])).toEqual([
            ["model-1", "r1"],
            ["model-2", "r1"],
        ]);
    });

    test("兼容旧响应中缺失的集合字段", () => {
        const model = normalizeAdminLogicalModel(legacyModel());

        expect(model.routes).toEqual([]);
        expect(model.priceTiers).toEqual([]);
        expect(model.legacyModelIds).toEqual([]);
        expect(model.capabilityProfiles).toEqual([]);
        expect(model.defaultOptions).toEqual({});
    });

    test("保留当前响应中的线路和价格档", () => {
        const input = legacyModel();
        input.routes = [{ id: "route-1" } as AdminLogicalModel["routes"][number]];
        input.priceTiers = [{ selector: { resolution: "720p" } } as AdminLogicalModel["priceTiers"][number]];

        const model = normalizeAdminLogicalModel(input);

        expect(model.routes).toHaveLength(1);
        expect(model.priceTiers).toHaveLength(1);
    });
});
