import { expect, test } from "bun:test";
import { supplierChanges } from "../src/pages/admin/channels/supplier-changes";

const scope = { website: { name: "本地站名", baseUrl: "https://api.example.org/v1" }, groups: [{ id: "key1", name: "VIP" }] };
const row = (modelName: string, directPrice?: string) => ({ channelName: "供给站", groupName: "VIP", modelName, directPrice });
const snapshot = {
    channels: [{ name: "供给站", host: "api.example.org" }],
    previousModelPlazaSyncedAt: "2026-12-15T09:00:00Z",
    modelPlazaSyncedAt: "2026-12-16T09:00:00Z",
    previousModelPlaza: [row("upstream", "¥1"), row("removed"), row("unused")],
    modelPlaza: [row("upstream", "¥2"), row("new"), row("configured"), { ...row("removed"), groupName: "other" }, { ...row("foreign"), channelName: "别站" }],
};
const models = [
    { channelId: "key1", modelKey: "alias", providerModelKey: "upstream" },
    { channelId: "key1", modelKey: "removed", providerModelKey: "" },
    { channelId: "key1", modelKey: "configured", providerModelKey: "configured" },
    { channelId: "key2", modelKey: "new", providerModelKey: "new" },
];

test("only actionable changes for the selected site and key use the upstream model identity", () => {
    const report = supplierChanges(scope, { snapshot, models });
    expect(report?.pending).toEqual(["VIP · upstream 改价，复核定价：直价 ¥1 → ¥2", "VIP · removed 已移除，核查路由和替代模型", "VIP · new 新增，评估是否接入"]);
});

test("invalid catalog rows cannot crash rendering or imply a removal", () => {
    for (const invalid of [null, { ...row("bad"), groupName: 42 }, { ...row("bad"), modelName: 42 }]) {
        const modelPlaza = [...snapshot.modelPlaza, invalid] as typeof snapshot.modelPlaza;
        const report = supplierChanges(scope, { snapshot: { ...snapshot, modelPlaza }, models });
        expect(report?.pending ?? []).toEqual([]);
        expect(report?.skipped.length ?? 1).toBeGreaterThan(0);
    }
});

test("additional key groups do not rescan unrelated OPS rows", () => {
    let reads = 0;
    const foreign = {
        ...row("other"),
        get channelName() {
            reads++;
            return "other";
        },
    };
    const groups = [...scope.groups, ...Array.from({ length: 30 }, (_, index) => ({ name: `extra${index}`, id: `${index}` }))];
    const report = supplierChanges({ ...scope, groups }, { snapshot: { ...snapshot, modelPlaza: [...snapshot.modelPlaza, foreign] }, models });
    expect(report?.pending).toHaveLength(3);
    expect(report?.skipped).toHaveLength(30);
    expect(reads).toBeLessThanOrEqual(2);
});

test("confirmed stop is scoped to the site and group and replaces the removal warning", () => {
    const alert = { site: "供给站", group: "VIP", model: "removed", confirmedAt: snapshot.modelPlazaSyncedAt };
    const report = supplierChanges(scope, { models, snapshot: { ...snapshot, delistingAlerts: [alert, { ...alert, site: "别站" }, { ...alert, group: "other" }] } });
    expect(report?.stopped).toEqual([alert]);
    expect(report?.pending.join()).not.toContain("removed");
});

test("no comparison without ordered complete snapshots or an unambiguous website", () => {
    for (const patch of [
        { previousModelPlaza: undefined },
        { modelPlaza: [] },
        { modelPlazaCount: 99 },
        { modelPlazaSyncedAt: undefined },
        { previousModelPlazaSyncedAt: snapshot.modelPlazaSyncedAt },
        { channels: [...snapshot.channels, { name: "别站", host: "api.example.org" }] },
    ]) {
        expect(supplierChanges(scope, { snapshot: { ...snapshot, ...patch }, models })).toBeUndefined();
    }
});

test("missing groups, duplicate identities and unnamed rows cannot cause mass removals", () => {
    for (const modelPlaza of [[{ ...row("other"), groupName: "other" }], [row("duplicate"), row("duplicate")], [row(""), row("new")]]) {
        const result = supplierChanges(scope, { snapshot: { ...snapshot, modelPlaza }, models });
        expect(result?.pending).toEqual([]);
        expect(result?.skipped[0]).toStartWith("VIP");
    }
});

test("NewToken API alias identifies an absent group even at first sync", () => {
    const report = supplierChanges(
        { ...scope, website: { name: "NewToken", baseUrl: "https://api.newtoken.club" } },
        { snapshot: { ...snapshot, channels: [{ name: "供给站", host: "newtoken.club" }], previousModelPlaza: undefined, modelPlaza: [{ ...row("new"), groupName: "other" }] }, models },
    );
    expect(report?.skipped[0]).toContain("无同名分组");
    expect(report?.pending).toEqual([]);
});

test("missing prices are not changes, but precise ratio changes are actionable", () => {
    const previousModelPlaza = [{ ...row("upstream", "¥1"), modelRatio: 1 }];
    const compare = (modelRatio?: number) => supplierChanges(scope, { snapshot: { ...snapshot, previousModelPlaza, modelPlaza: [{ ...row("upstream"), modelRatio }] }, models });
    expect(compare()?.pending).toEqual([]);
    expect(compare()?.unpriced).toEqual(["VIP · upstream"]);
    expect(compare(0)?.pending).toEqual([]);
    expect(compare(1.01)?.pending[0]).toContain("模型倍率 1 → 1.01");
});
