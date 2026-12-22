import { App, Button, Input, Popconfirm, Select } from "antd";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { Bot, Braces, Check, Copy, Download, FileCode2, KeyRound, PlugZap, RefreshCw, ShieldCheck, Sparkles, Terminal, Trash2 } from "lucide-react";
import { useEffect, useMemo, useRef, useState, type ReactNode } from "react";

import { listCanvasAPITokens, createCanvasAPIToken, revokeCanvasAPIToken, type CanvasAPIToken } from "@/services/api/canvas-api-tokens";
import "./external-agent-pane.css";

const TOKEN_QUERY_KEY = ["canvas-api-tokens"] as const;
const EXPIRY_OPTIONS = [
    { value: 30, label: "30 天" },
    { value: 90, label: "90 天" },
    { value: 365, label: "365 天" },
    { value: 0, label: "永不过期" },
];

const EXTERNAL_TOOLS = [
    { name: "canvas_list", desc: "列出当前账号的画布" },
    { name: "canvas_get", desc: "读取画布完整节点与连线" },
    { name: "canvas_create", desc: "创建画布并批量建节点/连线" },
    { name: "canvas_add_nodes", desc: "向已有画布批量追加节点与连线" },
    { name: "canvas_apply_ops", desc: "执行 create/patch/remove 等底层操作" },
    { name: "model_catalog", desc: "查询可用图片/视频模型与参数" },
    { name: "generate_media", desc: "提交单个生图/生视频任务并自动回写" },
    { name: "generate_batch", desc: "一次提交最多 50 个生成任务" },
    { name: "task_status", desc: "查询任务状态与产物" },
    { name: "task_wait", desc: "等待任务完成并触发节点回写" },
    { name: "task_list", desc: "列出画布最近任务" },
];

const LOCAL_TOOLS = [
    { name: "canvas_upload_file", desc: "上传本机文件并登记素材库，返回 storageKey / assetId" },
    { name: "canvas_upload_files", desc: "批量上传多个文件或整个目录到素材库" },
];

function formatDate(value?: string) {
    if (!value) return "";
    const date = new Date(value);
    if (Number.isNaN(date.getTime())) return value;
    return date.toLocaleString("zh-CN", { year: "numeric", month: "2-digit", day: "2-digit", hour: "2-digit", minute: "2-digit" });
}

function isExpired(token: CanvasAPIToken) {
    return Boolean(token.expiresAt && new Date(token.expiresAt).getTime() <= Date.now());
}

async function writeClipboard(value: string) {
    try {
        await navigator.clipboard.writeText(value);
        return;
    } catch {
        const textarea = document.createElement("textarea");
        textarea.value = value;
        textarea.setAttribute("readonly", "");
        textarea.style.position = "fixed";
        textarea.style.opacity = "0";
        document.body.appendChild(textarea);
        textarea.select();
        document.execCommand("copy");
        document.body.removeChild(textarea);
    }
}

function CopyButton({ value, label = "复制" }: { value: string; label?: string }) {
    const { message } = App.useApp();
    const [copied, setCopied] = useState(false);
    const timerRef = useRef<number | undefined>(undefined);

    useEffect(() => () => window.clearTimeout(timerRef.current), []);

    const handleCopy = async () => {
        try {
            await writeClipboard(value);
            setCopied(true);
            window.clearTimeout(timerRef.current);
            timerRef.current = window.setTimeout(() => setCopied(false), 1800);
        } catch {
            message.error("复制失败，请手动选中复制");
        }
    };

    return (
        <Button size="small" icon={copied ? <Check className="size-3.5" /> : <Copy className="size-3.5" />} onClick={() => void handleCopy()}>
            {copied ? "已复制" : label}
        </Button>
    );
}

function CodeBlock({ title, code, icon }: { title: string; code: string; icon?: ReactNode }) {
    return (
        <div className="ea-code-block">
            <div className="ea-code-head">
                <span className="ea-code-title">
                    {icon}
                    {title}
                </span>
                <CopyButton value={code} />
            </div>
            <pre>{code}</pre>
        </div>
    );
}

export function ExternalAgentPane() {
    const { message } = App.useApp();
    const queryClient = useQueryClient();
    const [name, setName] = useState("");
    const [expiresInDays, setExpiresInDays] = useState(90);
    const [creating, setCreating] = useState(false);
    const [issuedToken, setIssuedToken] = useState("");
    const [revokingId, setRevokingId] = useState("");

    const tokensQuery = useQuery({
        queryKey: TOKEN_QUERY_KEY,
        queryFn: ({ signal }) => listCanvasAPITokens(signal),
        staleTime: 0,
        refetchOnWindowFocus: true,
    });
    const tokens = tokensQuery.data?.tokens || [];

    const origin = typeof window === "undefined" ? "https://canvas.isaint.cc" : window.location.origin;
    const endpoint = `${origin}/api/external/mcp`;
    const bridgeUrl = `${origin}/mcp/canvas-mcp-bridge.mjs`;
    const tokenForSamples = issuedToken || "yc_你的Token";
    const bridgePath = "/path/to/canvas-mcp-bridge.mjs";

    const codexCommand = `codex mcp add yingce-canvas -- node ${bridgePath} --url ${origin} --token ${tokenForSamples}`;
    const downloadCommand = `curl -fsSL ${bridgeUrl} -o canvas-mcp-bridge.mjs`;
    const genericConfig = useMemo(
        () =>
            JSON.stringify(
                {
                    mcpServers: {
                        "yingce-canvas": {
                            command: "node",
                            args: [bridgePath],
                            env: {
                                CANVAS_API_URL: origin,
                                CANVAS_API_TOKEN: tokenForSamples,
                            },
                        },
                    },
                },
                null,
                2,
            ),
        [bridgePath, origin, tokenForSamples],
    );

    const handleCreate = async () => {
        if (creating) return;
        setCreating(true);
        try {
            const created = await createCanvasAPIToken({ name: name.trim(), expiresInDays });
            setIssuedToken(created.token);
            setName("");
            queryClient.setQueryData<{ tokens: CanvasAPIToken[] }>(TOKEN_QUERY_KEY, (current) => ({
                tokens: [created.tokenInfo, ...(current?.tokens || []).filter((item) => item.id !== created.tokenInfo.id)],
            }));
            void queryClient.invalidateQueries({ queryKey: TOKEN_QUERY_KEY });
            message.success("Token 已创建，请立即复制保存");
        } catch (error) {
            message.error(error instanceof Error ? error.message : "创建 Token 失败");
        } finally {
            setCreating(false);
        }
    };

    const handleRevoke = async (tokenId: string) => {
        if (revokingId) return;
        setRevokingId(tokenId);
        try {
            await revokeCanvasAPIToken(tokenId);
            queryClient.setQueryData<{ tokens: CanvasAPIToken[] }>(TOKEN_QUERY_KEY, (current) => ({
                tokens: (current?.tokens || []).filter((item) => item.id !== tokenId),
            }));
            void queryClient.invalidateQueries({ queryKey: TOKEN_QUERY_KEY });
            message.success("Token 已吊销");
        } catch (error) {
            message.error(error instanceof Error ? error.message : "吊销 Token 失败");
        } finally {
            setRevokingId("");
        }
    };

    return (
        <div className="ea-pane">
            <div className="settings-pane-header">
                <div className="min-w-0">
                    <h2>外部 Agent 接入</h2>
                    <p>让 Codex、WorkBuddy、Antigravity、Gemini、豆包等通过 Canvas MCP 直接操作画布：批量创建节点与连线、上传本地素材、批量生图/生视频，并把结果自动写回画布。</p>
                </div>
                <Button icon={<Download className="size-4" />} href={bridgeUrl} download="canvas-mcp-bridge.mjs">
                    下载本地桥接脚本
                </Button>
            </div>

            <div className="ea-sections">
                <section className="ea-overview">
                    <div className="ea-overview-head">
                        <span className="ea-overview-icon" aria-hidden>
                            <PlugZap className="size-5" />
                        </span>
                        <div className="ea-overview-copy">
                            <h3>Canvas MCP 入站连接器</h3>
                            <p>个人 API Token 鉴权 · Streamable HTTP · 兼容任意支持 stdio 的 MCP 客户端</p>
                        </div>
                        <span className="ea-pill ea-pill-good">
                            <ShieldCheck className="size-3.5" />
                            服务已就绪
                        </span>
                    </div>
                    <div className="ea-endpoint-row">
                        <div className="ea-endpoint-field">
                            <span className="ea-field-label">MCP 服务地址</span>
                            <code>{endpoint}</code>
                        </div>
                        <CopyButton value={endpoint} label="复制地址" />
                    </div>
                    <div className="ea-fact-grid">
                        <div className="ea-fact">
                            <span>鉴权方式</span>
                            <strong>Authorization: Bearer yc_…</strong>
                        </div>
                        <div className="ea-fact">
                            <span>Token 存储</span>
                            <strong>仅保存 SHA-256 摘要，明文只显示一次</strong>
                        </div>
                        <div className="ea-fact">
                            <span>本地桥要求</span>
                            <strong>Node.js 18+，零第三方依赖</strong>
                        </div>
                    </div>
                </section>

                <section className="ea-card">
                    <div className="ea-card-head">
                        <div className="ea-card-title">
                            <KeyRound className="size-4" />
                            <div>
                                <h3>个人 Canvas API Token</h3>
                                <p>每个外部 Agent 或电脑建议单独创建一个 Token，可在不用时独立吊销。</p>
                            </div>
                        </div>
                        <Button icon={<RefreshCw className={`size-4 ${tokensQuery.isFetching ? "animate-spin" : ""}`} />} onClick={() => void tokensQuery.refetch()} disabled={tokensQuery.isFetching}>
                            刷新
                        </Button>
                    </div>

                    <div className="ea-token-form">
                        <Input
                            value={name}
                            onChange={(event) => setName(event.target.value)}
                            onPressEnter={() => void handleCreate()}
                            maxLength={80}
                            placeholder="Token 名称，例如：Codex 本地工作台"
                            prefix={<Bot className="size-4 opacity-55" />}
                            allowClear
                        />
                        <Select value={expiresInDays} onChange={setExpiresInDays} options={EXPIRY_OPTIONS} style={{ width: 132 }} />
                        <Button type="primary" loading={creating} onClick={() => void handleCreate()}>
                            创建 Token
                        </Button>
                    </div>

                    {issuedToken ? (
                        <div className="ea-issued" role="status">
                            <div className="ea-issued-head">
                                <strong>新 Token 已生成，请立即保存</strong>
                                <span>关闭或离开本页后将无法再次查看完整 Token。</span>
                            </div>
                            <div className="ea-issued-row">
                                <code>{issuedToken}</code>
                                <CopyButton value={issuedToken} label="复制 Token" />
                                <Button size="small" onClick={() => setIssuedToken("")}>
                                    我已保存，隐藏
                                </Button>
                            </div>
                        </div>
                    ) : null}

                    {tokensQuery.isLoading ? (
                        <div className="ea-empty">正在读取 Token 列表…</div>
                    ) : tokensQuery.isError ? (
                        <div className="ea-empty ea-error">
                            <span>{tokensQuery.error instanceof Error ? tokensQuery.error.message : "读取 Token 列表失败"}</span>
                            <Button size="small" onClick={() => void tokensQuery.refetch()}>
                                重试
                            </Button>
                        </div>
                    ) : tokens.length === 0 ? (
                        <div className="ea-empty">
                            <KeyRound className="size-5" />
                            <strong>还没有 API Token</strong>
                            <span>填写名称并点击「创建 Token」，然后用它配置下方任意一个 MCP 客户端。</span>
                        </div>
                    ) : (
                        <div className="ea-token-list">
                            {tokens.map((token) => (
                                <div className="ea-token-item" key={token.id}>
                                    <div className="ea-token-main">
                                        <div className="ea-token-name">
                                            <strong>{token.name || "未命名 Token"}</strong>
                                            {isExpired(token) ? <span className="ea-pill ea-pill-danger">已过期</span> : <span className="ea-pill ea-pill-muted">有效</span>}
                                        </div>
                                        <code className="ea-token-prefix">{token.tokenPrefix}••••••••••••</code>
                                    </div>
                                    <div className="ea-token-meta">
                                        <span>创建：{formatDate(token.createdAt)}</span>
                                        <span>最近使用：{token.lastUsedAt ? formatDate(token.lastUsedAt) : "尚未使用"}</span>
                                        <span>{token.expiresAt ? `到期：${formatDate(token.expiresAt)}` : "永不过期"}</span>
                                    </div>
                                    <div className="ea-token-actions">
                                        <Popconfirm
                                            title="吊销这个 Token？"
                                            description="使用它的外部 Agent 会立即失去画布访问权限，操作不可恢复。"
                                            okText="吊销"
                                            cancelText="取消"
                                            okButtonProps={{ danger: true, loading: revokingId === token.id }}
                                            onConfirm={() => handleRevoke(token.id)}
                                        >
                                            <Button danger size="small" icon={<Trash2 className="size-3.5" />} disabled={Boolean(revokingId)}>
                                                吊销
                                            </Button>
                                        </Popconfirm>
                                    </div>
                                </div>
                            ))}
                        </div>
                    )}
                </section>

                <section className="ea-card">
                    <div className="ea-card-head">
                        <div className="ea-card-title">
                            <Terminal className="size-4" />
                            <div>
                                <h3>三步接入任意编程 Agent</h3>
                                <p>下载一次本地桥脚本，把它配置到 Agent 的 MCP 设置里即可。脚本负责本机文件上传，并转发全部远端画布工具。</p>
                            </div>
                        </div>
                    </div>

                    <div className="ea-steps">
                        <div className="ea-step">
                            <span className="ea-step-index">1</span>
                            <div className="ea-step-body">
                                <h4>下载本地桥接脚本</h4>
                                <p>需要本机已安装 Node.js 18 或更高版本。也可以点击右上角「下载本地桥接脚本」。</p>
                                <CodeBlock title="终端下载" code={downloadCommand} icon={<Download className="size-3.5" />} />
                            </div>
                        </div>
                        <div className="ea-step">
                            <span className="ea-step-index">2</span>
                            <div className="ea-step-body">
                                <h4>配置 MCP 客户端</h4>
                                <p>Codex 可直接执行下面的命令；WorkBuddy、Antigravity、Gemini、豆包等客户端选择「stdio」或导入通用 JSON 配置，并把路径改为脚本的实际绝对路径。</p>
                                <div className="ea-code-grid">
                                    <CodeBlock title="Codex CLI 一行接入" code={codexCommand} icon={<Terminal className="size-3.5" />} />
                                    <CodeBlock title="通用 mcpServers JSON" code={genericConfig} icon={<Braces className="size-3.5" />} />
                                </div>
                            </div>
                        </div>
                        <div className="ea-step">
                            <span className="ea-step-index">3</span>
                            <div className="ea-step-body">
                                <h4>在 Agent 里直接下达画布任务</h4>
                                <p>连接成功后，Agent 会自动看到 13 个工具。可以直接让它读取本地分镜/参考图，然后批量建节点、连线、生图和生视频。</p>
                                <div className="ea-prompt-example">
                                    <Sparkles className="size-4" />
                                    <span>“读取本地的分镜脚本和参考图，在「短剧第 1 集」画布里批量创建 6 个镜头节点并连线，按 9:16 批量生图；全部提交后等待结果，把失败项列给我。”</span>
                                </div>
                            </div>
                        </div>
                    </div>
                </section>

                <section className="ea-card">
                    <div className="ea-card-head">
                        <div className="ea-card-title">
                            <FileCode2 className="size-4" />
                            <div>
                                <h3>可用工具</h3>
                                <p>远端工具走画布后端任务队列、计费与产物存储；本地桥额外提供本机素材上传。</p>
                            </div>
                        </div>
                    </div>
                    <div className="ea-tool-groups">
                        <div className="ea-tool-group">
                            <h4>画布与任务（远端）</h4>
                            <div className="ea-tool-list">
                                {EXTERNAL_TOOLS.map((tool) => (
                                    <div className="ea-tool" key={tool.name}>
                                        <code>{tool.name}</code>
                                        <span>{tool.desc}</span>
                                    </div>
                                ))}
                            </div>
                        </div>
                        <div className="ea-tool-group">
                            <h4>本机素材上传（本地桥）</h4>
                            <div className="ea-tool-list">
                                {LOCAL_TOOLS.map((tool) => (
                                    <div className="ea-tool" key={tool.name}>
                                        <code>{tool.name}</code>
                                        <span>{tool.desc}</span>
                                    </div>
                                ))}
                            </div>
                            <p className="ea-tool-note">上传返回的 storageKey（形如 resource:&lt;id&gt;）与 assetId 可直接用于 generate_media 参考图；写入画布图片/视频节点时，需在节点 metadata 同时填 storageKey、assetId、content=url、status=success，否则画布素材库校验会拒收。</p>
                        </div>
                    </div>
                </section>
            </div>
        </div>
    );
}