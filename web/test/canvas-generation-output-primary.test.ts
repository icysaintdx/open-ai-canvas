import { expect, test } from "bun:test";
import { applyGenerationOutputPrimary } from "../src/lib/canvas/canvas-project-domain";
import { CanvasNodeType, type CanvasNodeData } from "../src/types/canvas";

const root: CanvasNodeData = {
    id: "root",
    type: CanvasNodeType.Audio,
    title: "音频",
    position: { x: 0, y: 0 },
    width: 320,
    height: 180,
    metadata: { taskId: "task", status: "success", generationOutputCount: 2, generationOutputNodeIds: ["first", "child"] },
};
const child: CanvasNodeData = {
    id: "child",
    type: CanvasNodeType.Audio,
    title: "音频 · 2",
    position: { x: 400, y: 0 },
    width: 320,
    height: 180,
    metadata: { taskId: "task", generationOutputTaskId: "task", assetId: "second", generationOutputRootId: "root", generationOutputIndex: 1, content: "audio://second", storageKey: "audio:second", status: "success", durationMs: 184000 },
};

test("audio output can become the selected primary result", () => {
    expect(applyGenerationOutputPrimary(root, child).metadata).toMatchObject({ generationOutputPrimaryIndex: 1, content: "audio://second", storageKey: "audio:second", durationMs: 184000 });
});

test("unrelated output cannot replace the root projection", () => {
    expect(applyGenerationOutputPrimary(root, { ...child, metadata: { ...child.metadata, taskId: "old" } })).toBe(root);
    expect(applyGenerationOutputPrimary(root, { ...child, metadata: { ...child.metadata, generationOutputRootId: "other" } })).toBe(root);
});
