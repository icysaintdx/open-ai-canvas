import { useEffect, useMemo, useState } from "react";
import { Alert, App, Button, InputNumber, Modal, Progress, Radio, Space, Typography } from "antd";
import { saveAs } from "file-saver";

import { getMediaBlob, resolveMediaUrl } from "@/services/file-storage";
import { runFFmpegTask } from "@/lib/canvas/canvas-video-merge";
import type { CanvasNodeData } from "@/types/canvas";

type MediaKind = "image" | "video";

type Operation =
    | "video-compress"
    | "video-scale"
    | "video-trim"
    | "video-gif"
    | "video-audio"
    | "image-compress"
    | "image-scale"
    | "image-png";

const OPERATIONS: Record<MediaKind, Array<{ value: Operation; label: string; hint: string }>> = {
    video: [
        { value: "video-compress", label: "压缩 MP4", hint: "H.264 CRF 28，体积优先，画质可接受" },
        { value: "video-scale", label: "缩放分辨率", hint: "按宽度等比缩放，高度自动取偶数" },
        { value: "video-trim", label: "截取片段", hint: "从指定秒数开始截取指定时长" },
        { value: "video-gif", label: "转 GIF", hint: "默认 12fps、宽 480，适合预览图" },
        { value: "video-audio", label: "提取音频", hint: "输出 MP3，128kbps" },
    ],
    image: [
        { value: "image-compress", label: "压缩 WebP", hint: "质量 80，适合网页与素材库" },
        { value: "image-scale", label: "缩放图片", hint: "按宽度等比缩放" },
        { value: "image-png", label: "转 PNG", hint: "无损输出，体积可能变大" },
    ],
};

function sourceExtension(kind: MediaKind, mimeType?: string) {
    if (mimeType?.includes("webm")) return "webm";
    if (mimeType?.includes("mov")) return "mov";
    if (mimeType?.includes("png")) return "png";
    if (mimeType?.includes("webp")) return "webp";
    return kind === "video" ? "mp4" : "jpg";
}

async function loadSource(node: CanvasNodeData) {
    const metadata = node.metadata || {};
    if (metadata.storageKey) {
        const stored = await getMediaBlob(metadata.storageKey);
        if (stored) return stored;
    }
    const url = await resolveMediaUrl(metadata.storageKey, metadata.content || "");
    if (!url) throw new Error("节点没有可读取的媒体内容");
    const response = await fetch(url);
    if (!response.ok) throw new Error(`读取媒体失败：HTTP ${response.status}`);
    return response.blob();
}

function buildArgs(operation: Operation, input: string, output: string, options: { width: number; start: number; duration: number }) {
    switch (operation) {
        case "video-compress":
            return ["-i", input, "-c:v", "libx264", "-crf", "28", "-preset", "veryfast", "-c:a", "aac", "-b:a", "128k", "-movflags", "+faststart", output];
        case "video-scale":
            return ["-i", input, "-vf", `scale=${Math.max(2, Math.round(options.width))}:-2`, "-c:v", "libx264", "-crf", "23", "-preset", "veryfast", "-c:a", "copy", output];
        case "video-trim":
            return ["-ss", String(Math.max(0, options.start)), "-i", input, "-t", String(Math.max(0.1, options.duration)), "-c:v", "libx264", "-crf", "23", "-preset", "veryfast", "-c:a", "aac", output];
        case "video-gif":
            return ["-i", input, "-vf", `fps=12,scale=${Math.max(2, Math.round(options.width))}:-1:flags=lanczos`, "-loop", "0", output];
        case "video-audio":
            return ["-i", input, "-vn", "-c:a", "libmp3lame", "-b:a", "128k", output];
        case "image-compress":
            return ["-i", input, "-c:v", "libwebp", "-quality", "80", output];
        case "image-scale":
            return ["-i", input, "-vf", `scale=${Math.max(1, Math.round(options.width))}:-1`, output];
        case "image-png":
            return ["-i", input, output];
        default:
            return [];
    }
}

function outputMeta(operation: Operation) {
    if (operation === "video-gif") return { extension: "gif", mime: "image/gif" };
    if (operation === "video-audio") return { extension: "mp3", mime: "audio/mpeg" };
    if (operation === "image-compress") return { extension: "webp", mime: "image/webp" };
    if (operation === "image-png") return { extension: "png", mime: "image/png" };
    if (operation === "image-scale") return { extension: "jpg", mime: "image/jpeg" };
    return { extension: "mp4", mime: "video/mp4" };
}

export function MediaOpsToolbox({ node, open, onClose }: { node: CanvasNodeData | null; open: boolean; onClose: () => void }) {
    const { message } = App.useApp();
    const kind: MediaKind = node?.type === "video" ? "video" : "image";
    const operations = OPERATIONS[kind];
    const [operation, setOperation] = useState<Operation>(operations[0].value);
    const [width, setWidth] = useState(1280);
    const [start, setStart] = useState(0);
    const [duration, setDuration] = useState(5);
    const [running, setRunning] = useState(false);
    const [progress, setProgress] = useState(0);
    const [error, setError] = useState("");

    useEffect(() => {
        if (!open) return;
        const nextKind: MediaKind = node?.type === "video" ? "video" : "image";
        setOperation(OPERATIONS[nextKind][0].value);
        setWidth(node?.metadata?.naturalWidth || 1280);
        setStart(0);
        setDuration(Math.max(1, Math.min(30, Math.round((node?.metadata?.durationMs || 5000) / 1000))));
        setProgress(0);
        setError("");
    }, [node?.id, node?.metadata?.durationMs, node?.metadata?.naturalWidth, open]);

    const hint = useMemo(() => operations.find((item) => item.value === operation)?.hint || "", [operation, operations]);

    const run = async () => {
        if (!node) return;
        setRunning(true);
        setError("");
        setProgress(1);
        try {
            const blob = await loadSource(node);
            const ext = sourceExtension(kind, blob.type);
            const output = outputMeta(operation);
            const result = await runFFmpegTask(async (ffmpeg) => {
                const serial = `${Date.now()}-${Math.random().toString(36).slice(2, 7)}`;
                const inputName = `mediaops-${serial}.${ext}`;
                const outputName = `mediaops-${serial}.${output.extension}`;
                await ffmpeg.writeFile(inputName, new Uint8Array(await blob.arrayBuffer()));
                setProgress(35);
                const code = await ffmpeg.exec(buildArgs(operation, inputName, outputName, { width, start, duration }), 180_000);
                if (code !== 0) throw new Error(`FFmpeg 退出码 ${code}，请检查参数或源文件格式`);
                const data = await ffmpeg.readFile(outputName);
                await ffmpeg.deleteFile(inputName).catch(() => undefined);
                await ffmpeg.deleteFile(outputName).catch(() => undefined);
                return data instanceof Uint8Array ? data : new Uint8Array(data as unknown as ArrayBuffer);
            }, (state) => setProgress(Math.max(35, Math.min(95, state.progress))));
            const name = `${(node.title || "媒体").replace(/[\\/:*?"<>|]+/g, "-")}-${operation}.${output.extension}`;
            const buffer = new ArrayBuffer(result.byteLength);
            new Uint8Array(buffer).set(result);
            saveAs(new Blob([buffer], { type: output.mime }), name);
            setProgress(100);
            message.success(`已生成 ${name}，浏览器已开始下载`);
        } catch (cause) {
            const text = cause instanceof Error ? cause.message : String(cause);
            setError(text);
            message.error(text);
        } finally {
            setRunning(false);
        }
    };

    return (
        <Modal open={open} title="客户端媒体工具箱" onCancel={onClose} footer={null} width={560} destroyOnHidden>
            <Space direction="vertical" size={14} className="w-full">
                <Alert type="info" showIcon message="全部在本机浏览器执行，不占用服务器 CPU" description="通过 FFmpeg.wasm 处理当前节点媒体，结果直接下载；适合大文件批处理前的轻量转码、压缩与截取。" />
                <Radio.Group value={operation} onChange={(event) => setOperation(event.target.value as Operation)} optionType="button" buttonStyle="solid">
                    {operations.map((item) => (
                        <Radio.Button key={item.value} value={item.value}>
                            {item.label}
                        </Radio.Button>
                    ))}
                </Radio.Group>
                <Typography.Text type="secondary">{hint}</Typography.Text>
                {operation === "video-scale" || operation === "video-gif" || operation === "image-scale" ? (
                    <div className="flex items-center gap-2">
                        <Typography.Text>宽度</Typography.Text>
                        <InputNumber min={16} max={7680} value={width} onChange={(value) => setWidth(value || 1280)} addonAfter="px" />
                    </div>
                ) : null}
                {operation === "video-trim" ? (
                    <div className="flex items-center gap-4">
                        <span className="flex items-center gap-2">
                            <Typography.Text>起点</Typography.Text>
                            <InputNumber min={0} max={36000} value={start} onChange={(value) => setStart(value || 0)} addonAfter="秒" />
                        </span>
                        <span className="flex items-center gap-2">
                            <Typography.Text>时长</Typography.Text>
                            <InputNumber min={0.1} max={3600} step={0.5} value={duration} onChange={(value) => setDuration(value || 1)} addonAfter="秒" />
                        </span>
                    </div>
                ) : null}
                {running ? <Progress percent={progress} size="small" /> : null}
                {error ? <Alert type="error" showIcon message={error} /> : null}
                <div className="flex justify-end gap-2">
                    <Button onClick={onClose} disabled={running}>
                        取消
                    </Button>
                    <Button type="primary" loading={running} onClick={run}>
                        开始处理并下载
                    </Button>
                </div>
            </Space>
        </Modal>
    );
}
