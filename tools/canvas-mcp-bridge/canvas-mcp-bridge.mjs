#!/usr/bin/env node
// YingCe Canvas MCP stdio bridge.
// Zero-dependency MCP server that forwards tools to the remote Canvas MCP endpoint
// and adds local file upload tools so desktop agents (Codex / WorkBuddy /
// Antigravity / Gemini / Claude / Doubao) can send local images/videos into the canvas.
//
// Usage:
//   node canvas-mcp-bridge.mjs --url https://canvas.isaint.cc --token yc_xxx
// Environment variables:
//   CANVAS_API_URL / CANVAS_API_TOKEN

import fs from "node:fs";
import fsp from "node:fs/promises";
import path from "node:path";
import readline from "node:readline";
import crypto from "node:crypto";
import process from "node:process";

const VERSION = "1.0.0";
const CHUNK_UPLOAD_RETRIES = 2;

function parseArgs(argv) {
    const args = { url: process.env.CANVAS_API_URL || "https://canvas.isaint.cc", token: process.env.CANVAS_API_TOKEN || "" };
    for (let i = 0; i < argv.length; i++) {
        const arg = argv[i];
        if (arg === "--help" || arg === "-h") {
            printHelp();
            process.exit(0);
        }
        if (arg === "--version" || arg === "-v") {
            process.stderr.write(VERSION + "\n");
            process.exit(0);
        }
        if ((arg === "--url" || arg === "-u") && argv[i + 1]) {
            args.url = argv[++i];
            continue;
        }
        if ((arg === "--token" || arg === "-t") && argv[i + 1]) {
            args.token = argv[++i];
            continue;
        }
    }
    return args;
}

function printHelp() {
    process.stderr.write(`YingCe Canvas MCP Bridge v${VERSION}\n\n`);
    process.stderr.write("Usage:\n  node canvas-mcp-bridge.mjs --url https://canvas.isaint.cc --token yc_xxx\n\n");
    process.stderr.write("Environment:\n  CANVAS_API_URL    Canvas site URL (default https://canvas.isaint.cc)\n  CANVAS_API_TOKEN  Canvas API Token created in canvas settings\n");
}

const cli = parseArgs(process.argv.slice(2));
if (!cli.token) {
    process.stderr.write("[canvas-mcp-bridge] Missing token. Pass --token yc_xxx or set CANVAS_API_TOKEN.\n");
    process.exit(1);
}

const trimmedUrl = String(cli.url || "").trim().replace(/\/+$/, "");
const siteBase = trimmedUrl.endsWith("/api") ? trimmedUrl.slice(0, -4) : trimmedUrl;
const apiBase = siteBase + "/api";
const mcpEndpoint = apiBase + "/external/mcp";
const token = String(cli.token).trim();

function authHeaders(extra = {}) {
    return { Authorization: `Bearer ${token}`, ...extra };
}

async function readResponsePayload(response) {
    const contentType = response.headers.get("content-type") || "";
    const text = await response.text();
    if (contentType.includes("text/event-stream")) {
        const events = [];
        for (const line of text.split(/\r?\n/)) {
            if (!line.startsWith("data:")) continue;
            const data = line.slice(5).trim();
            if (!data) continue;
            try { events.push(JSON.parse(data)); } catch { /* ignore keepalive */ }
        }
        return events.length ? events[events.length - 1] : null;
    }
    if (!text.trim()) return null;
    return JSON.parse(text);
}

async function callRemote(method, params) {
    const response = await fetch(mcpEndpoint, {
        method: "POST",
        headers: authHeaders({ "Content-Type": "application/json", Accept: "application/json, text/event-stream" }),
        body: JSON.stringify({ jsonrpc: "2.0", id: crypto.randomUUID(), method, params: params || {} }),
        signal: AbortSignal.timeout(180_000),
    });
    let payload = null;
    try { payload = await readResponsePayload(response); } catch { payload = null; }
    if (!response.ok) {
        const message = payload?.error?.message || payload?.msg || `HTTP ${response.status}`;
        throw new Error(`Canvas MCP request failed: ${message}`);
    }
    if (!payload) throw new Error("Canvas MCP returned an empty response");
    if (payload.error) throw new Error(payload.error.message || JSON.stringify(payload.error));
    return payload.result;
}

async function callRest(method, endpoint, body, headers = {}) {
    let lastError;
    for (let attempt = 0; attempt < CHUNK_UPLOAD_RETRIES; attempt++) {
        try {
            const response = await fetch(apiBase + endpoint, {
                method,
                headers: authHeaders({ ...headers }),
                body,
                signal: AbortSignal.timeout(600_000),
            });
            let payload = null;
            const text = await response.text();
            if (text.trim()) {
                try { payload = JSON.parse(text); } catch { payload = { raw: text }; }
            }
            if (!response.ok || (payload && typeof payload.code === "number" && payload.code !== 0)) {
                const message = payload?.msg || payload?.message || payload?.error?.message || `HTTP ${response.status}`;
                const error = new Error(message);
                error.retryable = response.status >= 500 || response.status === 429 || response.status === 408;
                throw error;
            }
            return payload && Object.prototype.hasOwnProperty.call(payload, "data") ? payload.data : payload;
        } catch (error) {
            lastError = error;
            if (!error.retryable || attempt === CHUNK_UPLOAD_RETRIES - 1) break;
            await new Promise((resolve) => setTimeout(resolve, 600 * (attempt + 1)));
        }
    }
    throw lastError;
}

function extOf(fileName) {
    return path.extname(String(fileName || "")).toLowerCase();
}

function detectKind(fileName, explicitKind) {
    if (explicitKind && ["image", "video", "audio", "file"].includes(explicitKind)) return explicitKind;
    const ext = extOf(fileName);
    if ([".png", ".jpg", ".jpeg", ".webp", ".gif", ".bmp", ".tif", ".tiff", ".avif"].includes(ext)) return "image";
    if ([".mp4", ".mov", ".webm", ".mkv", ".avi", ".m4v", ".mpeg", ".mpg"].includes(ext)) return "video";
    if ([".mp3", ".wav", ".m4a", ".aac", ".ogg", ".flac", ".opus"].includes(ext)) return "audio";
    return "file";
}

function mimeOf(fileName, kind) {
    const ext = extOf(fileName);
    const map = {
        ".png": "image/png", ".jpg": "image/jpeg", ".jpeg": "image/jpeg", ".webp": "image/webp", ".gif": "image/gif",
        ".bmp": "image/bmp", ".tif": "image/tiff", ".tiff": "image/tiff", ".avif": "image/avif",
        ".mp4": "video/mp4", ".mov": "video/quicktime", ".webm": "video/webm", ".mkv": "video/x-matroska", ".m4v": "video/mp4",
        ".mp3": "audio/mpeg", ".wav": "audio/wav", ".m4a": "audio/mp4", ".aac": "audio/aac", ".ogg": "audio/ogg", ".flac": "audio/flac",
    };
    if (map[ext]) return map[ext];
    if (kind === "image") return "image/png";
    if (kind === "video") return "video/mp4";
    if (kind === "audio") return "audio/mpeg";
    return "application/octet-stream";
}

function detectImageSize(buffer) {
    try {
        if (!buffer || buffer.length < 24) return { width: 0, height: 0 };
        // PNG
        if (buffer[0] === 0x89 && buffer[1] === 0x50 && buffer[2] === 0x4e && buffer[3] === 0x47) {
            return { width: buffer.readUInt32BE(16), height: buffer.readUInt32BE(20) };
        }
        // GIF
        if (buffer.slice(0, 3).toString("ascii") === "GIF") {
            return { width: buffer.readUInt16LE(6), height: buffer.readUInt16LE(8) };
        }
        // JPEG
        if (buffer[0] === 0xff && buffer[1] === 0xd8) {
            let offset = 2;
            while (offset + 9 < buffer.length) {
                if (buffer[offset] !== 0xff) { offset++; continue; }
                const marker = buffer[offset + 1];
                if (marker === 0xd8 || marker === 0x01 || (marker >= 0xd0 && marker <= 0xd7)) { offset += 2; continue; }
                const length = buffer.readUInt16BE(offset + 2);
                if (length < 2) break;
                if (marker >= 0xc0 && marker <= 0xcf && ![0xc4, 0xc8, 0xcc].includes(marker)) {
                    return { width: buffer.readUInt16BE(offset + 7), height: buffer.readUInt16BE(offset + 5) };
                }
                offset += 2 + length;
            }
        }
        // WebP (VP8X / VP8 / VP8L)
        if (buffer.slice(0, 4).toString("ascii") === "RIFF" && buffer.slice(8, 12).toString("ascii") === "WEBP") {
            const fmt = buffer.slice(12, 16).toString("ascii");
            if (fmt === "VP8X") return { width: 1 + buffer.readUIntLE(24, 3), height: 1 + buffer.readUIntLE(27, 3) };
            if (fmt === "VP8 ") return { width: buffer.readUInt16LE(26) & 0x3fff, height: buffer.readUInt16LE(28) & 0x3fff };
            if (fmt === "VP8L") {
                const bits = buffer.readUInt32LE(21);
                return { width: (bits & 0x3fff) + 1, height: ((bits >> 14) & 0x3fff) + 1 };
            }
        }
    } catch { /* ignore */ }
    return { width: 0, height: 0 };
}

async function registerUploadedAsset(file) {
    if (!["image", "video", "audio"].includes(file.kind)) return "";
    const assetId = "asset_mcp_" + crypto.randomUUID().replace(/-/g, "");
    const now = new Date().toISOString();
    const data = {
        storageKey: file.storageKey,
        bytes: file.bytes,
        mimeType: file.mimeType,
    };
    if (file.kind === "image") {
        data.dataUrl = file.url;
        data.width = file.width || 1;
        data.height = file.height || 1;
    } else {
        data.url = file.url;
        if (file.kind === "video") {
            data.width = file.width || 0;
            data.height = file.height || 0;
        }
    }
    const asset = {
        id: assetId,
        kind: file.kind,
        title: file.fileName.replace(/\.[^.]+$/, "") || file.fileName,
        category: "material",
        status: "confirmed",
        coverUrl: file.kind === "image" ? file.url : "",
        tags: ["MCP 上传"],
        data,
        createdAt: now,
        updatedAt: now,
    };
    await callRest("PUT", `/assets/${encodeURIComponent(assetId)}`, JSON.stringify({ asset }), {
        "Content-Type": "application/json",
    });
    return assetId;
}

async function uploadLocalFile(filePath, options = {}) {
    const absolutePath = path.resolve(String(filePath || ""));
    const stat = await fsp.stat(absolutePath);
    if (!stat.isFile()) throw new Error(`不是文件: ${absolutePath}`);
    if (stat.size <= 0) throw new Error(`文件为空: ${absolutePath}`);
    const fileName = String(options.fileName || path.basename(absolutePath)).slice(0, 255);
    const kind = detectKind(fileName, options.kind);
    let width = 0, height = 0;
    if (kind === "image") {
        const head = Buffer.alloc(Math.min(stat.size, 256 * 1024));
        const fh = await fsp.open(absolutePath, "r");
        try { await fh.read(head, 0, head.length, 0); } finally { await fh.close(); }
        const size = detectImageSize(head);
        width = size.width;
        height = size.height;
    }
    const idempotencyKey = "mcp-upload-" + crypto.randomUUID();
    const sessionData = await callRest("POST", "/resources/uploads", JSON.stringify({
        fileName, kind, size: stat.size, width, height, durationMs: 0, idempotencyKey,
    }), { "Content-Type": "application/json" });
    const session = sessionData?.uploadId ? sessionData : sessionData?.data;
    if (!session?.uploadId) throw new Error("上传会话创建失败：返回缺少 uploadId");
    const chunkSize = Number(session.chunkSize) || 8 * 1024 * 1024;
    const chunkCount = Number(session.chunkCount) || Math.ceil(stat.size / chunkSize);
    const fh = await fsp.open(absolutePath, "r");
    try {
        for (let index = 0; index < chunkCount; index++) {
            const length = Math.min(chunkSize, stat.size - index * chunkSize);
            const buffer = Buffer.allocUnsafe(length);
            let readTotal = 0;
            while (readTotal < length) {
                const { bytesRead } = await fh.read(buffer, readTotal, length - readTotal, index * chunkSize + readTotal);
                if (!bytesRead) throw new Error("读取本地文件失败");
                readTotal += bytesRead;
            }
            await callRest("PUT", `/resources/uploads/${encodeURIComponent(session.uploadId)}/chunks/${index}`, buffer, {
                "Content-Type": "application/octet-stream",
            });
        }
    } finally {
        await fh.close();
    }
    const completed = await callRest("POST", `/resources/uploads/${encodeURIComponent(session.uploadId)}/complete`, undefined, {});
    const resource = completed?.resource || completed?.data?.resource || completed;
    if (!resource?.id) throw new Error("上传完成但返回缺少 resource.id");
    const resourceId = String(resource.id);
    const url = resource.url || `/api/resources/${resourceId}/file`;
    const uploaded = {
        path: absolutePath,
        fileName: resource.fileName || fileName,
        kind: resource.kind || kind,
        mimeType: resource.mimeType || mimeOf(fileName, kind),
        bytes: Number(resource.bytes || stat.size),
        width: Number(resource.width || width || 0),
        height: Number(resource.height || height || 0),
        resourceId,
        storageKey: `resource:${resourceId}`,
        url,
    };
    try {
        uploaded.assetId = await registerUploadedAsset(uploaded);
    } catch (error) {
        // 资源本身已上传成功；明确告知调用方素材库登记失败，避免后续写入画布时才报错。
        uploaded.assetId = "";
        uploaded.assetError = error instanceof Error ? error.message : String(error);
    }
    return uploaded;
}

const MEDIA_EXTENSIONS = new Set([".png", ".jpg", ".jpeg", ".webp", ".gif", ".bmp", ".mp4", ".mov", ".webm", ".mkv", ".m4v", ".mp3", ".wav", ".m4a", ".aac", ".ogg", ".flac"]);

async function collectFiles(input) {
    const paths = Array.isArray(input.paths) ? input.paths : Array.isArray(input.files) ? input.files : [];
    if (input.path) paths.push(input.path);
    const result = [];
    for (const raw of paths) result.push(path.resolve(String(raw)));
    const directory = input.directory || input.dir;
    if (directory) {
        const root = path.resolve(String(directory));
        const recursive = input.recursive !== false;
        const extensionFilter = Array.isArray(input.extensions) && input.extensions.length > 0
            ? new Set(input.extensions.map((item) => String(item).toLowerCase().startsWith(".") ? String(item).toLowerCase() : "." + String(item).toLowerCase()))
            : MEDIA_EXTENSIONS;
        const walk = async (dir) => {
            const entries = await fsp.readdir(dir, { withFileTypes: true });
            for (const entry of entries) {
                const full = path.join(dir, entry.name);
                if (entry.isDirectory()) {
                    if (recursive) await walk(full);
                    continue;
                }
                if (!entry.isFile()) continue;
                if (extensionFilter.has(path.extname(entry.name).toLowerCase())) result.push(full);
            }
        };
        await walk(root);
    }
    return [...new Set(result)];
}

const LOCAL_TOOLS = [
    {
        name: "canvas_upload_file",
        description: "上传本机文件（图片/视频/音频等）到当前 Canvas 账号资源库并登记到素材库，返回 storageKey（resource:<id>）、assetId 和 url。写入图片/视频节点时，metadata 里同时填 storageKey、assetId、content=url、status=success 以及宽高/字节/mimeType；仅作参考图时可直接把 storageKey 传给 generate_media.referenceImages。路径可为绝对路径或相对 MCP 启动目录的相对路径。若返回 assetError，说明资源已上传但素材库登记失败，不要直接用于画布节点。",
        inputSchema: {
            type: "object",
            properties: {
                path: { type: "string", description: "本机文件绝对路径或相对路径" },
                filePath: { type: "string", description: "path 的别名" },
                fileName: { type: "string", description: "可选，覆盖上传后的文件名" },
                kind: { type: "string", enum: ["image", "video", "audio", "file"], description: "可选，资源类型；默认按扩展名识别" },
            },
            required: ["path"],
        },
    },
    {
        name: "canvas_upload_files",
        description: "批量上传本机多个文件或整个目录中的图片/视频/音频到 Canvas 资源库并登记到素材库，返回每个文件的 storageKey、assetId 和 url。适合把本地分镜图、角色参考图批量送到画布。",
        inputSchema: {
            type: "object",
            properties: {
                paths: { type: "array", items: { type: "string" }, description: "本机文件路径列表" },
                directory: { type: "string", description: "可选，目录路径；会按扩展名收集媒体文件" },
                recursive: { type: "boolean", description: "目录是否递归，默认 true" },
                extensions: { type: "array", items: { type: "string" }, description: "可选，扩展名过滤，如 [\".png\",\".jpg\"]" },
                limit: { type: "number", description: "最多上传文件数，默认 50，最大 200" },
            },
        },
    },
];

async function handleLocalTool(name, args) {
    if (name === "canvas_upload_file") {
        const filePath = args?.path || args?.filePath || args?.file_path;
        if (!filePath) throw new Error("path 不能为空");
        return await uploadLocalFile(filePath, args || {});
    }
    if (name === "canvas_upload_files") {
        const files = await collectFiles(args || {});
        const limit = Math.max(1, Math.min(200, Number(args?.limit) || 50));
        const selected = files.slice(0, limit);
        if (!selected.length) throw new Error("没有找到可上传的文件");
        const uploaded = [];
        const failed = [];
        for (const filePath of selected) {
            try {
                uploaded.push(await uploadLocalFile(filePath, { kind: args?.kind }));
            } catch (error) {
                failed.push({ path: filePath, error: error instanceof Error ? error.message : String(error) });
            }
        }
        return { total: selected.length, succeeded: uploaded.length, uploaded, failed };
    }
    throw new Error(`Unknown local tool: ${name}`);
}

function textToolResult(payload, isError = false) {
    return {
        content: [{ type: "text", text: typeof payload === "string" ? payload : JSON.stringify(payload) }],
        ...(isError ? { isError: true } : {}),
    };
}

let cachedRemoteTools = null;
let cachedRemoteToolsAt = 0;

async function listRemoteTools() {
    const now = Date.now();
    if (cachedRemoteTools && now - cachedRemoteToolsAt < 30_000) return cachedRemoteTools;
    const result = await callRemote("tools/list", {});
    cachedRemoteTools = Array.isArray(result?.tools) ? result.tools : [];
    cachedRemoteToolsAt = now;
    return cachedRemoteTools;
}

async function handleRequest(message) {
    const { id, method, params } = message || {};
    if (!method) return null;
    if (method === "initialize") {
        return {
            jsonrpc: "2.0",
            id,
            result: {
                protocolVersion: params?.protocolVersion || "2024-11-05",
                capabilities: { tools: { listChanged: false } },
                serverInfo: { name: "yingce-canvas-bridge", version: VERSION },
            },
        };
    }
    if (method === "notifications/initialized" || method === "initialized") return null;
    if (method === "ping") return { jsonrpc: "2.0", id, result: {} };
    if (method === "tools/list") {
        let remoteTools = [];
        try { remoteTools = await listRemoteTools(); } catch (error) { process.stderr.write(`[canvas-mcp-bridge] tools/list remote failed: ${error.message}\n`); }
        const remoteNames = new Set(remoteTools.map((tool) => tool.name));
        const tools = [...remoteTools, ...LOCAL_TOOLS.filter((tool) => !remoteNames.has(tool.name))];
        return { jsonrpc: "2.0", id, result: { tools } };
    }
    if (method === "tools/call") {
        const name = String(params?.name || "");
        const args = params?.arguments || {};
        if (name.startsWith("canvas_upload_")) {
            try {
                const result = await handleLocalTool(name, args);
                return { jsonrpc: "2.0", id, result: textToolResult(result) };
            } catch (error) {
                return { jsonrpc: "2.0", id, result: textToolResult({ error: error instanceof Error ? error.message : String(error) }, true) };
            }
        }
        try {
            const result = await callRemote("tools/call", { name, arguments: args });
            return { jsonrpc: "2.0", id, result };
        } catch (error) {
            return { jsonrpc: "2.0", id, result: textToolResult({ error: error instanceof Error ? error.message : String(error) }, true) };
        }
    }
    if (method === "resources/list") return { jsonrpc: "2.0", id, result: { resources: [] } };
    if (method === "prompts/list") return { jsonrpc: "2.0", id, result: { prompts: [] } };
    return { jsonrpc: "2.0", id, error: { code: -32601, message: `Method not found: ${method}` } };
}

function writeMessage(message) {
    if (!message) return;
    process.stdout.write(JSON.stringify(message) + "\n");
}

const rl = readline.createInterface({ input: process.stdin, crlfDelay: Infinity });
let queue = Promise.resolve();
rl.on("line", (line) => {
    const trimmed = line.trim();
    if (!trimmed) return;
    queue = queue.then(async () => {
        let message;
        try {
            message = JSON.parse(trimmed);
        } catch (error) {
            writeMessage({ jsonrpc: "2.0", id: null, error: { code: -32700, message: "Parse error: " + error.message } });
            return;
        }
        try {
            const response = await handleRequest(message);
            writeMessage(response);
        } catch (error) {
            if (message && message.id !== undefined) {
                writeMessage({ jsonrpc: "2.0", id: message.id, error: { code: -32603, message: error instanceof Error ? error.message : String(error) } });
            }
        }
    }).catch((error) => {
        process.stderr.write(`[canvas-mcp-bridge] fatal: ${error instanceof Error ? error.stack : String(error)}\n`);
    });
});
rl.on("close", () => {
    queue.finally(() => process.exit(0));
});
process.stderr.write(`[canvas-mcp-bridge] v${VERSION} ready -> ${mcpEndpoint}\n`);