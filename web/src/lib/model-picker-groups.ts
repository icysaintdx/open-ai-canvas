import { groupModelsByDisplayName, isPlatformPickerModel, type DisplayModelGroup } from "@/lib/model-selection";
import { compareDisplayMembers, displayGroupComparator } from "./model-display-order";
import type { UnavailableVideoOption } from "@/services/api/logical-models";
import { modelIcon, modelOptionName, PUBLIC_MODEL_CATALOG_ID, resolveModelChannel, type AiConfig } from "@/stores/use-config-store";

export type ModelPickerGroup = {
    key: string;
    label: string;
    icon: string;
    scope: string;
    kind: "product" | "channel";
    models: DisplayModelGroup[];
    previews?: { label: string; icon: string }[];
};

export { isDirectSystemModel } from "@/lib/model-selection";

export function modelChannelLabel(config: AiConfig, value: string) {
    const channel = resolveModelChannel(config, value);
    const cost = channel.modelCosts?.find((item) => item.model === modelOptionName(value));
    if (channel.scope === "system") return cost?.channelLabel?.trim() || modelOptionName(value);
    return cost?.channelLabel?.trim() || channel.name || "未命名渠道";
}

function modelSortOrder(config: AiConfig, value: string | undefined) {
    if (!value) return 0;
    const cost = resolveModelChannel(config, value).modelCosts?.find((item) => item.model === modelOptionName(value));
    return cost?.sortOrder ?? 0;
}

// 一级按已设置的模型展示名跨渠道聚合，空值归入未分类；二级保留独立调用与售价。
export function groupModelsForPicker(config: AiConfig, options: string[], previews: UnavailableVideoOption[] = []): ModelPickerGroup[] {
    const groups = new Map<string, ModelPickerGroup>();
    for (const channel of config.channels) {
        const models = options.filter((value) => resolveModelChannel(config, value).id === channel.id);
        // 平台商品（已发布逻辑模型）与直连系统模型一样按展示名归入商品分组；
        // 商品内部的多条线路由后台路由，前台只露出一项。
        const directModels = models.filter((value) => isPlatformPickerModel(config, value));
        for (const value of directModels) {
            const cost = channel.modelCosts?.find((item) => item.model === modelOptionName(value));
            const label = cost?.displayName?.trim() || "未分类";
            const key = JSON.stringify(["product", label]);
            let group = groups.get(key);
            if (!group) {
                group = { key, label, icon: modelIcon(config, value), scope: "平台服务", kind: "product", models: [] };
                groups.set(key, group);
            }
            group.icon ||= modelIcon(config, value);
            group.models.push({ key: value, label: modelChannelLabel(config, value), models: [value] });
        }
        const otherModels = models.filter((value) => !isPlatformPickerModel(config, value));
        if (otherModels.length) {
            const key = JSON.stringify(["channel", channel.id]);
            groups.set(key, {
                key,
                label: channel.scope === "system" ? "系统模型" : channel.name || "未命名渠道",
                icon: modelIcon(config, otherModels[0]),
                scope: channel.id === PUBLIC_MODEL_CATALOG_ID ? "" : "我的模型",
                kind: "channel",
                models: groupModelsByDisplayName(config, otherModels),
            });
        }
    }
    for (const preview of previews) {
        if (typeof preview?.name !== "string" || !preview.name.trim()) continue;
        const label = preview.name.trim();
        const option = typeof preview.optionName === "string" ? preview.optionName.trim() : "";
        const icon = typeof preview.icon === "string" ? preview.icon.trim() : "";
        const key = JSON.stringify(["product", label]);
        let group = groups.get(key);
        if (!group) {
            group = { key, label, icon, scope: "平台服务", kind: "product", models: [] };
            groups.set(key, group);
        }
        group.icon ||= icon;
        if (!option || group.models.some((item) => item.label === option)) continue;
        const items = (group.previews ??= []);
        const existing = items.find((item) => item.label === option);
        if (existing) existing.icon ||= icon;
        else items.push({ label: option, icon });
    }
    const result = Array.from(groups.values());
    const idFor = (value: string) => resolveModelChannel(config, value).modelCosts?.find((item) => item.model === modelOptionName(value))?.channelModelId ?? value;
    for (const group of result) {
        if (group.kind !== "product") continue;
        group.models.sort((left, right) => compareDisplayMembers(modelSortOrder(config, left.models[0]), modelSortOrder(config, right.models[0]), idFor(left.models[0]), idFor(right.models[0])));
    }
    const order = config.displayGroupOrder ?? [];
    {
        const compareGroups = displayGroupComparator(previews.length ? [...order, ...["Seedance 2.5", "Seedance 2.5 Flash", "Seedance 2.0", "Seedance 2.0 Fast", "Seedance 2.0 Mini"].filter((name) => !order.includes(name))] : order);
        const index = new Map(order.map((name, position) => [name, position]));
        result.sort((left, right) => {
            const leftIndex = index.get(left.label);
            const rightIndex = index.get(right.label);
            if (leftIndex === undefined && rightIndex === undefined) {
                if (left.kind === "product" && right.kind === "product") {
                    const last = Number(left.label === "其他视频模型") - Number(right.label === "其他视频模型");
                    if (last) return last;
                }
                if (left.kind === right.kind) return left.kind === "product" ? compareGroups(left.label, right.label) : 0;
                return left.kind === "product" ? -1 : 1;
            }
            if (leftIndex === undefined) return 1;
            if (rightIndex === undefined) return -1;
            return leftIndex - rightIndex;
        });
    }
    return result;
}
