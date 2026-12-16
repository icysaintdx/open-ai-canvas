import { useEffect, useState } from "react";
import { http } from "@/services/api/request";
import { listAdminAllChannelModels, type AdminChannelModelListItem } from "@/services/api/wallet";
import type { ChannelWebsite } from "@/services/api/channel-websites";

const priceFields = { directPrice: "直价", billingKind: "计费类型", billingMode: "计费方式", modelRatio: "模型倍率", groupRatio: "分组倍率", inputPrice: "输入价", outputPrice: "输出价", modelPrice: "模型价", perRequestPrice: "请求价" };
type SupplierPlazaModel = {
    channelName: string;
    groupName: string;
    modelName: string;
} & Partial<Record<keyof typeof priceFields, string | number>>;
type Snapshot = {
    delistingAlerts?: { site: string; group: string; model: string; confirmedAt: string }[];
    channels?: { name: string; host: string }[];
    modelPlaza?: SupplierPlazaModel[];
    modelPlazaCount?: number;
    modelPlazaSyncedAt?: string;
    previousModelPlaza?: SupplierPlazaModel[];
    previousModelPlazaSyncedAt?: string;
};
type Scope = { website: Pick<ChannelWebsite, "name" | "baseUrl">; groups: { id: string; name: string }[] };
type Supply = { snapshot: Snapshot; models: Pick<AdminChannelModelListItem, "channelId" | "providerModelKey" | "modelKey">[] };

const normalize = (value?: string) => (typeof value === "string" ? value.trim().toLowerCase() : "");

function catalog(rows: SupplierPlazaModel[], site: string) {
    const groups = new Map<string, Map<string, SupplierPlazaModel> | null>();
    for (const row of rows) {
        const channel = normalize(row?.channelName);
        if (!channel) return;
        if (channel !== site) continue;
        if (typeof row.groupName !== "string") return;
        const group = row.groupName.trim() || "default";
        let models = groups.get(group);
        if (models === null) continue;
        const key = typeof row.modelName === "string" ? row.modelName.trim() : "";
        if (!key || models?.has(key)) {
            groups.set(group, null);
            continue;
        }
        if (!models) {
            models = new Map();
            groups.set(group, models);
        }
        models.set(key, row);
    }
    return groups;
}

function pricingChanges(before: SupplierPlazaModel, after: SupplierPlazaModel) {
    const differences: string[] = [];
    for (const field of Object.keys(priceFields) as (keyof typeof priceFields)[]) {
        const oldValue = before[field];
        const newValue = after[field];
        if (typeof oldValue === "string" && typeof newValue === "string") {
            if (!oldValue.trim() || !newValue.trim() || oldValue.trim() === newValue.trim()) continue;
        } else if (typeof oldValue !== "number" || typeof newValue !== "number" || !(oldValue > 0 && newValue > 0) || oldValue === newValue) continue;
        differences.push(`${priceFields[field]} ${oldValue} → ${newValue}`);
    }
    return differences.join("；");
}

export function supplierChanges({ website, groups }: Scope, { snapshot, models }: Supply) {
    const { modelPlaza: current, previousModelPlaza: previous, modelPlazaSyncedAt: end, previousModelPlazaSyncedAt: start } = snapshot;
    if (!Array.isArray(current) || !current.length || !end || !Number.isFinite(Date.parse(end)) || (snapshot.modelPlazaCount != null && snapshot.modelPlazaCount !== current.length)) return;
    const comparable = Array.isArray(previous) && previous.length && start && Date.parse(start) < Date.parse(end);
    let host: string;
    try {
        host = new URL(website.baseUrl).hostname.replace(/^www\./, "");
    } catch {
        return;
    }
    if (host === "v6k.top") host = "zenveo.vip";
    if (host === "api.newtoken.club") host = "newtoken.club";
    const matches = snapshot.channels?.filter((channel) => host && normalize(channel.host) === host) || [];
    const site = normalize(matches.length === 1 ? matches[0].name : website.name);
    const sameName = snapshot.channels?.filter((channel) => normalize(channel.name) === site) || [];
    if (!site || matches.length > 1 || sameName.length > 1 || (sameName[0]?.host && normalize(sameName[0].host) !== host)) return;
    const stopped = (snapshot.delistingAlerts ?? []).filter((alert) => normalize(alert.site) === site && groups.some((group) => group.name.trim() === alert.group));
    const pending: string[] = [];
    const skipped: string[] = [];
    const unpriced: string[] = [];
    const beforeGroups = comparable ? catalog(previous, site) : undefined;
    const afterGroups = catalog(current, site);
    for (const group of groups) {
        const name = group.name.trim();
        const before = beforeGroups?.get(name);
        const after = afterGroups?.get(name);
        if (afterGroups?.size && !afterGroups.has(name)) {
            skipped.push(`${name}（当前目录无同名分组，请核对绑定或迁移线路）`);
            continue;
        }
        if (!before || !after) {
            if (comparable) skipped.push(name);
            continue;
        }
        const configured = new Set(models.filter((model) => model.channelId === group.id).map((model) => model.providerModelKey?.trim() || model.modelKey.trim()));
        for (const [key, oldRow] of before) {
            if (!configured.has(key)) continue;
            const row = after.get(key);
            if (!row) {
                if (!stopped.some((alert) => alert.group === name && alert.model === key)) pending.push(`${name} · ${key} 已移除，核查路由和替代模型`);
            } else {
                const changes = pricingChanges(oldRow, row);
                if (changes) pending.push(`${name} · ${key} 改价，复核定价：${changes}`);
                else if (!oldRow.directPrice || !row.directPrice) unpriced.push(`${name} · ${key}`);
            }
        }
        for (const key of after.keys()) {
            if (!before.has(key) && !configured.has(key)) pending.push(`${name} · ${key} 新增，评估是否接入`);
        }
    }
    if (!comparable && !skipped.length && !stopped.length) return;
    return { stopped, pending, skipped, unpriced, start: comparable ? start : undefined, end };
}

export function SupplierChanges(scope: Scope) {
    const [data, setData] = useState<Supply | null>();
    useEffect(() => {
        const controller = new AbortController();
        const { signal } = controller;
        let timer: number;
        async function refresh() {
            try {
                const [snapshot, result, history] = await Promise.all([http.get<Snapshot>("/admin/supplier/latest", { signal }), listAdminAllChannelModels(), http.get<Snapshot[]>("/admin/supplier/snapshots", { signal, params: { limit: 100 } })]);
                const delistingAlerts = history.flatMap((entry) => entry.delistingAlerts ?? []);
                if (!signal.aborted) setData(snapshot && Array.isArray(result.models) ? { snapshot: { ...snapshot, delistingAlerts }, models: result.models } : null);
            } catch {
                if (!signal.aborted) setData(null);
            }
            if (!signal.aborted) timer = window.setTimeout(refresh, 300000);
        }
        void refresh();
        return () => {
            controller.abort();
            window.clearTimeout(timer);
        };
    }, []);
    const report = data && supplierChanges(scope, data);
    const status =
        data === undefined
            ? "正在读取供应目录"
            : !data
              ? "供应目录或模型读取失败"
              : !report
                ? "缺少可比的完整站点目录"
                : report.pending.length
                  ? `${report.pending.length} 项待处理`
                  : report.skipped.length || report.unpriced.length
                    ? "存在未核对项"
                    : "未发现待处理变更";
    return (
        <div className="max-h-44 shrink-0 overflow-auto px-4 py-2 text-xs text-foreground/70" aria-live="polite">
            <strong className="text-foreground">OPS · {status}</strong>
            {report && (
                <>
                    <span className="ml-2">
                        {report.start && `${new Date(report.start).toLocaleString()} → `}
                        {new Date(report.end).toLocaleString()}
                    </span>
                    {report.stopped.map((alert) => (
                        <p className="break-words font-medium text-foreground" key={`${alert.confirmedAt}:${alert.group}:${alert.model}`}>
                            {new Date(alert.confirmedAt).toLocaleString()} · 上游下架，已自动停用线路：{alert.group} · {alert.model}
                        </p>
                    ))}
                    {report.skipped.length > 0 && <p>目录缺失或匹配不唯一，未比较：{report.skipped.join("、")}</p>}
                    <ul className="space-y-1 break-words">
                        {report.pending.map((item, index) => (
                            <li key={index}>{item}</li>
                        ))}
                    </ul>
                    {report.unpriced.length > 0 && <p>直价缺失，未核对直价：{report.unpriced.join("、")}</p>}
                </>
            )}
        </div>
    );
}
