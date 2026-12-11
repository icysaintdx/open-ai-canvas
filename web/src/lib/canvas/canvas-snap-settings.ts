import { useSyncExternalStore } from "react";

export type CanvasSnapSettings = {
    /** 拖动节点时吸附到网格。 */
    grid: boolean;
    /** 网格间距，使用画布世界坐标。 */
    gridSize: number;
    /** 拖动时吸附到其他节点的边与中心线。 */
    objects: boolean;
    /** 连线流动效果。 */
    connectionFlow: boolean;
};

export const DEFAULT_CANVAS_SNAP_SETTINGS: CanvasSnapSettings = {
    grid: true,
    gridSize: 20,
    objects: true,
    connectionFlow: true,
};

const STORAGE_KEY = "canvas:snap-settings";

export function readCanvasSnapSettings(): CanvasSnapSettings {
    if (typeof window === "undefined") return DEFAULT_CANVAS_SNAP_SETTINGS;
    try {
        const parsed = JSON.parse(window.localStorage.getItem(STORAGE_KEY) || "null") as Partial<CanvasSnapSettings> | null;
        return {
            grid: parsed?.grid !== false,
            gridSize: typeof parsed?.gridSize === "number" && parsed.gridSize >= 4 && parsed.gridSize <= 200 ? parsed.gridSize : DEFAULT_CANVAS_SNAP_SETTINGS.gridSize,
            objects: parsed?.objects !== false,
            connectionFlow: parsed?.connectionFlow !== false,
        };
    } catch {
        return DEFAULT_CANVAS_SNAP_SETTINGS;
    }
}

export function writeCanvasSnapSettings(patch: Partial<CanvasSnapSettings>) {
    if (typeof window === "undefined") return readCanvasSnapSettings();
    const next = { ...readCanvasSnapSettings(), ...patch };
    window.localStorage.setItem(STORAGE_KEY, JSON.stringify(next));
    window.dispatchEvent(new CustomEvent("canvas-snap-settings-changed", { detail: next }));
    return next;
}

function subscribeSnapSettings(callback: () => void) {
    if (typeof window === "undefined") return () => {};
    const onLocalChange = () => callback();
    const onStorage = (event: StorageEvent) => {
        if (event.key === STORAGE_KEY) callback();
    };
    window.addEventListener("canvas-snap-settings-changed", onLocalChange);
    window.addEventListener("storage", onStorage);
    return () => {
        window.removeEventListener("canvas-snap-settings-changed", onLocalChange);
        window.removeEventListener("storage", onStorage);
    };
}

export function useCanvasConnectionFlow() {
    return useSyncExternalStore(
        subscribeSnapSettings,
        () => readCanvasSnapSettings().connectionFlow,
        () => DEFAULT_CANVAS_SNAP_SETTINGS.connectionFlow,
    );
}
