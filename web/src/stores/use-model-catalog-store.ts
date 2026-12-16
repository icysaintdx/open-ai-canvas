import { create } from "zustand";

import type { UnavailableVideoOption } from "@/services/api/logical-models";

type ModelCatalogState = {
    status: "idle" | "loading" | "ready" | "error";
    unavailableVideoOptions?: UnavailableVideoOption[];
};

export const useModelCatalogStore = create<ModelCatalogState>(() => ({ status: "idle" }));
