import type { AdminLogicalModel } from "@/services/api/logical-models";

export function hasProductSpec(item: AdminLogicalModel) {
    return ["image", "video", "audio", "text"].includes(item.capability) && item.capabilitySpec?.capability === item.capability;
}

export function productRouteReferences(products: AdminLogicalModel[], modelIds: string[]) {
    const selected = new Set(modelIds);
    return products.flatMap((product) => (product.routes || []).filter((route) => route?.channelModelId && selected.has(route.channelModelId)).map((route) => ({ product, route })));
}
