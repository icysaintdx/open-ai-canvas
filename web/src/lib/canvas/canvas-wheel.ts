/** Mouse wheels on Windows/macOS commonly emit 40-125px per notch (display scaling changes the value). */
export function isDiscreteCanvasWheel(deltaY: number, deltaMode: number) {
    const amount = Math.abs(deltaY);
    if (!Number.isFinite(amount) || !amount) return false;
    if (deltaMode !== 0) return true;
    // 40 是 Windows 125%/150% 缩放下常见的单格滚轮值；低于 40 才按触控板连续滚动处理。
    return amount >= 40;
}
