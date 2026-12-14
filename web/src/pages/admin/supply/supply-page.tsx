import { App, Button, Input, Progress, Segmented, Table, Tag, Tooltip } from "antd";
import type { ColumnsType } from "antd/es/table";
import { Activity, AlertTriangle, Boxes, RefreshCw, Zap } from "lucide-react";
import { useCallback, useEffect, useMemo, useState } from "react";

import { http } from "@/services/api/request";
import { AdminPageFrame } from "../components/admin-shell";
import { AdminStatTile, AdminStatusBadge } from "../components/admin-ui";
import "./supply-page.css";

type InputConstraint = { min?: number; max?: number };
type OptionConstraint = { min?: number; max?: number; values?: string[] };

type SupplierRouteSignal = {
    matched: boolean;
    channelName?: string;
    host?: string;
    balance?: number;
    currency?: string;
    balanceTier?: string;
    rateMultiplier?: number;
    modelRatio?: number;
    healthLevel?: string;
    score: number;
    reason?: string;
};

type SupplierModelRatio = { modelName: string; ratio: number; completionRatio: number; description?: string };
type SupplierPlazaModel = {
    channelName: string;
    groupName: string;
    modelName: string;
    category: string;
    billingKind: string;
    billingMode: string;
    directPrice?: string;
    modelRatio: number;
    groupRatio: number;
    description?: string;
};
type SupplierChannel = {
    externalId: number;
    name: string;
    siteUrl: string;
    host: string;
    platform: string;
    balance?: number;
    currency: string;
    balanceTier: string;
    rateMultiplier: number;
    healthLevel: string;
    lastError?: string;
    models: SupplierModelRatio[];
};

type SupplierSnapshot = {
    source: string;
    capturedAt?: string;
    baseUrl?: string;
    channels: SupplierChannel[];
    channelCount: number;
    modelPlaza?: SupplierPlazaModel[];
    modelPlazaCount?: number;
    modelPlazaGroupCount?: number;
    modelPlazaSyncedAt?: string;
    autoSyncIntervalMinutes?: number;
};

type CapabilityRoute = {
    routeId: string;
    channelId: string;
    channelModelId: string;
    channelModelName: string;
    providerModelKey: string;
    enabled: boolean;
    available: boolean;
    priority: number;
    weight: number;
    region?: string;
    inputs: Record<string, InputConstraint>;
    options: Record<string, OptionConstraint>;
    supplier: SupplierRouteSignal;
};

type CapabilityModel = {
    id: string;
    name: string;
    capability: string;
    available: boolean;
    regions: string[];
    inputs: Record<string, InputConstraint>;
    options: Record<string, OptionConstraint>;
    routes: CapabilityRoute[];
};

const capabilityLabels: Record<string, string> = {
    text: "文本",
    image: "图片",
    video: "视频",
    audio: "音频",
    embedding: "向量",
    other: "其他",
};

const billingKindLabels: Record<string, string> = {
    token: "按 Token",
    per_request: "按次",
    per_second: "按秒",
    expr: "表达式",
    other: "其他",
};

const PLAZA_PAGE_SIZE = 50;

function formatTime(value?: string) {
    if (!value) return "-";
    const date = new Date(value);
    if (Number.isNaN(date.getTime())) return "-";
    return date.toLocaleString("zh-CN", { hour12: false });
}

function formatClock(value?: string) {
    if (!value) return "-";
    const date = new Date(value);
    if (Number.isNaN(date.getTime())) return "-";
    return date.toLocaleTimeString("zh-CN", { hour12: false, hour: "2-digit", minute: "2-digit" });
}

function formatBalance(channel: SupplierChannel) {
    if (channel.balance === undefined || channel.balance === null) return "-";
    return `${channel.balance.toFixed(2)} ${channel.currency || ""}`.trim();
}

function healthTone(level: string) {
    if (level === "healthy" || level === "ok") return "success" as const;
    if (level === "degraded" || level === "warning") return "warning" as const;
    if (level === "down" || level === "error") return "error" as const;
    return "neutral" as const;
}

function healthLabel(level: string) {
    return { healthy: "正常", ok: "正常", degraded: "降级", warning: "预警", down: "异常", error: "异常" }[level] || level || "-";
}

function constraintText(value?: InputConstraint | OptionConstraint) {
    if (!value) return "-";
    const min = value.min ?? 0;
    const max = value.max ?? 0;
    if ("values" in value && value.values?.length) return value.values.join(" / ");
    if (min && max) return `${min}-${max}`;
    if (max) return `≤${max}`;
    if (min) return `≥${min}`;
    return "-";
}

function summaryInputs(inputs: Record<string, InputConstraint>) {
    const parts = Object.entries(inputs)
        .filter(([, value]) => value && (value.max || value.min))
        .map(([key, value]) => `${key}:${constraintText(value)}`);
    return parts.length ? parts.join("  ") : "-";
}

function summaryOptions(options: Record<string, OptionConstraint>) {
    const parts = Object.entries(options)
        .filter(([, value]) => value && (value.max || value.min || value.values?.length))
        .map(([key, value]) => `${key}:${constraintText(value)}`);
    return parts.length ? parts.join("  ") : "-";
}

export default function SupplyPage() {
    const { message } = App.useApp();
    const [snapshot, setSnapshot] = useState<SupplierSnapshot>({ source: "ohlao", channels: [], channelCount: 0 });
    const [models, setModels] = useState<CapabilityModel[]>([]);
    const [loading, setLoading] = useState(true);
    const [syncing, setSyncing] = useState(false);
    const [tab, setTab] = useState<"supply" | "plaza" | "capability">("supply");
    const [keyword, setKeyword] = useState("");
    const [plazaChannel, setPlazaChannel] = useState("");
    const [plazaCategory, setPlazaCategory] = useState("");
    const [plazaKeyword, setPlazaKeyword] = useState("");
    const [plazaPage, setPlazaPage] = useState(1);

    const load = useCallback(async () => {
        setLoading(true);
        try {
            const [latest, capabilities] = await Promise.all([http.get<SupplierSnapshot>("/admin/supplier/latest"), http.get<CapabilityModel[]>("/admin/model-capabilities")]);
            setSnapshot(latest && Array.isArray(latest.channels) ? latest : { ...latest, channels: [], channelCount: 0 });
            setModels(Array.isArray(capabilities) ? capabilities : []);
        } catch (error) {
            message.error(error instanceof Error ? error.message : "读取供给数据失败");
        } finally {
            setLoading(false);
        }
    }, [message]);

    useEffect(() => {
        void load();
        // 首次进入加载后，每 60 秒静默刷新一次，后台自动同步的结果会自动出现在页面上。
        const timer = window.setInterval(() => void load(), 60_000);
        return () => window.clearInterval(timer);
        // eslint-disable-next-line react-hooks/exhaustive-deps
    }, []);

    const sync = async () => {
        setSyncing(true);
        try {
            const next = await http.post<SupplierSnapshot>("/admin/supplier/ohlao/sync");
            setSnapshot(next && Array.isArray(next.channels) ? next : { ...next, channels: [], channelCount: 0 });
            message.success(`已同步 ${next.channelCount} 个上游渠道、${next.modelPlazaCount || 0} 条模型目录`);
        } catch (error) {
            message.error(error instanceof Error ? error.message : "同步失败");
        } finally {
            setSyncing(false);
        }
    };

    const channels = useMemo(() => {
        const text = keyword.trim().toLowerCase();
        if (!text) return snapshot.channels || [];
        return (snapshot.channels || []).filter((channel) => `${channel.name} ${channel.host} ${channel.platform}`.toLowerCase().includes(text));
    }, [keyword, snapshot.channels]);

    const stats = useMemo(() => {
        const list = snapshot.channels || [];
        const healthy = list.filter((channel) => ["healthy", "ok"].includes(channel.healthLevel)).length;
        const modelsCount = snapshot.modelPlazaCount || list.reduce((sum, channel) => sum + (channel.models?.length || 0), 0);
        const lowBalance = list.filter((channel) => ["empty", "low", "critical"].includes(channel.balanceTier)).length;
        return { healthy, modelsCount, lowBalance };
    }, [snapshot.channels, snapshot.modelPlazaCount]);

    const plazaChannels = useMemo(() => {
        const seen = new Map<string, number>();
        for (const row of snapshot.modelPlaza || []) {
            if (!row.channelName) continue;
            seen.set(row.channelName, (seen.get(row.channelName) || 0) + 1);
        }
        return [...seen.entries()].sort((a, b) => a[0].localeCompare(b[0]));
    }, [snapshot.modelPlaza]);

    const plazaCategories = useMemo(() => {
        const seen = new Map<string, number>();
        for (const row of snapshot.modelPlaza || []) {
            if (!row.category) continue;
            seen.set(row.category, (seen.get(row.category) || 0) + 1);
        }
        return [...seen.entries()].sort((a, b) => b[1] - a[1]);
    }, [snapshot.modelPlaza]);

    const plazaRows = useMemo(() => {
        const text = plazaKeyword.trim().toLowerCase();
        return (snapshot.modelPlaza || []).filter((row) => {
            if (plazaChannel && row.channelName !== plazaChannel) return false;
            if (plazaCategory && row.category !== plazaCategory) return false;
            if (text && !`${row.modelName} ${row.groupName} ${row.channelName} ${row.description || ""}`.toLowerCase().includes(text)) return false;
            return true;
        });
    }, [snapshot.modelPlaza, plazaChannel, plazaCategory, plazaKeyword]);

    const plazaColumns: ColumnsType<SupplierPlazaModel> = [
        { title: "渠道", dataIndex: "channelName", width: 96, fixed: "left", render: (value: string) => <span className="supply-mono">{value}</span> },
        { title: "分组", dataIndex: "groupName", width: 170, ellipsis: true, render: (value: string) => <Tag>{value || "default"}</Tag> },
        { title: "模型", dataIndex: "modelName", width: 220, ellipsis: true, render: (value: string) => <span className="supply-mono">{value}</span> },
        { title: "分类", dataIndex: "category", width: 70, render: (value: string) => <Tag>{capabilityLabels[value] || value || "-"}</Tag> },
        { title: "计费", dataIndex: "billingKind", width: 90, render: (value: string) => billingKindLabels[value] || value || "-" },
        {
            title: "直价 / 倍率",
            key: "price",
            width: 230,
            render: (_, record) => (
                <div className="supply-channel-name">
                    <strong className="supply-mono">{record.directPrice || "-"}</strong>
                    <span className="supply-mono">
                        {Number(record.modelRatio || 0) > 0
                            ? `倍率 ${Number(record.modelRatio).toFixed(4)}${record.groupRatio > 0 ? ` × 分组 ${record.groupRatio} = ${(Number(record.modelRatio) * record.groupRatio).toFixed(4)}` : ""}`
                            : "上游直价，无倍率"}
                    </span>
                </div>
            ),
        },
        { title: "说明", dataIndex: "description", ellipsis: true, render: (value: string) => <span title={value}>{value || <span className="supply-muted">-</span>}</span> },
    ];

    const channelColumns: ColumnsType<SupplierChannel> = [
        {
            title: "上游渠道",
            dataIndex: "name",
            fixed: "left",
            width: 180,
            render: (value: string, record) => (
                <div className="supply-channel-name">
                    <strong>{value || `渠道 ${record.externalId}`}</strong>
                    <span>{record.platform || "newapi"}</span>
                </div>
            ),
        },
        { title: "站点", dataIndex: "host", width: 180, ellipsis: true, render: (value: string) => <span className="supply-mono">{value || "-"}</span> },
        { title: "余额", key: "balance", width: 120, render: (_, record) => <span className="supply-mono">{formatBalance(record)}</span> },
        {
            title: "余额档",
            dataIndex: "balanceTier",
            width: 88,
            render: (value: string) => <AdminStatusBadge label={value || "-"} tone={value === "healthy" || value === "ok" ? "success" : value === "low" ? "warning" : value === "critical" || value === "empty" ? "error" : "neutral"} />,
        },
        { title: "折扣", dataIndex: "rateMultiplier", width: 80, align: "right", render: (value: number) => <span className="supply-mono">{value ? `${(value * 100).toFixed(0)}%` : "-"}</span> },
        {
            title: "健康",
            dataIndex: "healthLevel",
            width: 86,
            render: (value: string, record) => (
                <Tooltip title={record.lastError || healthLabel(value)}>
                    <AdminStatusBadge label={healthLabel(value)} tone={healthTone(value)} />
                </Tooltip>
            ),
        },
        { title: "模型", dataIndex: "models", width: 72, align: "right", render: (value: SupplierModelRatio[]) => <span className="supply-mono">{value?.length || 0}</span> },
        {
            title: "最近错误",
            dataIndex: "lastError",
            ellipsis: true,
            render: (value: string) => (value ? <span className="supply-error">{value}</span> : <span className="supply-muted">-</span>),
        },
    ];

    const routeColumns: ColumnsType<CapabilityRoute> = [
        { title: "线路", dataIndex: "routeId", width: 140, ellipsis: true, render: (value: string) => <span className="supply-mono">{value}</span> },
        { title: "渠道模型", key: "channelModel", width: 200, ellipsis: true, render: (_, record) => <span title={record.channelModelName}>{record.channelModelName}</span> },
        { title: "上游模型", dataIndex: "providerModelKey", width: 160, ellipsis: true, render: (value: string) => <span className="supply-mono">{value || "-"}</span> },
        { title: "区域", dataIndex: "region", width: 70, render: (value: string) => (value ? <Tag>{value}</Tag> : <span className="supply-muted">-</span>) },
        { title: "优先级", dataIndex: "priority", width: 70, align: "right" },
        { title: "权重", dataIndex: "weight", width: 60, align: "right" },
        {
            title: "供给分",
            key: "score",
            width: 108,
            render: (_, record) => (
                <Tooltip title={record.supplier.reason || "未匹配 OHLao 快照"}>
                    <Progress percent={Math.round(record.supplier.score || 0)} size="small" strokeColor={record.supplier.score >= 70 ? "#16a34a" : record.supplier.score >= 40 ? "#d97706" : "#dc2626"} />
                </Tooltip>
            ),
        },
        {
            title: "余额 / 倍率",
            key: "balance",
            width: 130,
            render: (_, record) => (
                <span className="supply-mono">
                    {record.supplier.balance === undefined || record.supplier.balance === null ? "-" : `${record.supplier.balance.toFixed(2)} ${record.supplier.currency || ""}`}
                    {" / "}
                    {record.supplier.rateMultiplier ? `${(record.supplier.rateMultiplier * 100).toFixed(0)}%` : "-"}
                </span>
            ),
        },
        {
            title: "参数能力",
            key: "constraints",
            ellipsis: true,
            render: (_, record) => <span className="supply-constraints">{summaryInputs(record.inputs)} {summaryOptions(record.options)}</span>,
        },
    ];

    const modelColumns: ColumnsType<CapabilityModel> = [
        {
            title: "公开模型",
            dataIndex: "name",
            width: 220,
            fixed: "left",
            render: (value: string, record) => (
                <div className="supply-channel-name">
                    <strong>{value}</strong>
                    <span>{record.id}</span>
                </div>
            ),
        },
        { title: "能力", dataIndex: "capability", width: 74, render: (value: string) => <Tag>{capabilityLabels[value] || value}</Tag> },
        {
            title: "可用",
            dataIndex: "available",
            width: 64,
            align: "center",
            render: (value: boolean) => <AdminStatusBadge label={value ? "可" : "停"} tone={value ? "success" : "error"} />,
        },
        {
            title: "区域",
            dataIndex: "regions",
            width: 100,
            render: (value: string[]) => (value?.length ? value.map((region) => <Tag key={region}>{region}</Tag>) : <span className="supply-muted">全部</span>),
        },
        { title: "输入约束", key: "inputs", width: 260, ellipsis: true, render: (_, record) => <span className="supply-constraints">{summaryInputs(record.inputs)}</span> },
        { title: "参数约束", key: "options", width: 280, ellipsis: true, render: (_, record) => <span className="supply-constraints">{summaryOptions(record.options)}</span> },
        { title: "线路", dataIndex: "routes", width: 64, align: "right", render: (value: CapabilityRoute[]) => <span className="supply-mono">{value?.length || 0}</span> },
    ];

    return (
        <AdminPageFrame
            title="供给与能力"
            description="画布只读连接 OHLao：渠道、余额、分组倍率和模型广场全量目录每 N 分钟自动同步一次（服务器已预置地址和 Token），能力矩阵据此给参数级路由打分。"
            actions={
                <div className="supply-actions">
                    <Button type="primary" icon={<Zap className="size-4" />} loading={syncing} onClick={() => void sync()}>
                        立即同步
                    </Button>
                    <Button icon={<RefreshCw className="size-4" />} loading={loading} onClick={() => void load()}>
                        刷新
                    </Button>
                </div>
            }
        >
            <div className="supply-page">
                <div className="supply-guide">
                    <a href="https://canvas.isaint.cc/ops/channels/models" target="_blank" rel="noreferrer">打开运维台模型广场</a>
                </div>
                <div className="supply-stats">
                    <AdminStatTile label="上游渠道" value={snapshot.channelCount || 0} detail={snapshot.capturedAt ? `快照 ${formatTime(snapshot.capturedAt)}` : "尚未同步"} />
                    <AdminStatTile label="健康渠道" value={`${stats.healthy}/${snapshot.channelCount || 0}`} detail="OHLao 监控状态" />
                    <AdminStatTile label="模型目录" value={stats.modelsCount} detail={snapshot.modelPlazaGroupCount ? `OHLao 模型广场 · ${snapshot.modelPlazaGroupCount} 个渠道分组` : "OHLao 模型广场全量"} />
                    <AdminStatTile
                        label="自动同步"
                        value={snapshot.autoSyncIntervalMinutes ? `每 ${snapshot.autoSyncIntervalMinutes} 分钟` : "待启动"}
                        detail={snapshot.modelPlazaSyncedAt ? `模型目录 ${formatClock(snapshot.modelPlazaSyncedAt)} 更新` : "后台服务启动后 15 秒内首次同步"}
                    />
                    <AdminStatTile label="余额预警" value={stats.lowBalance} detail="低余额或空余额" />
                </div>

                <div className="supply-toolbar">
                    <Segmented
                        value={tab}
                        onChange={(value) => setTab(value as "supply" | "plaza" | "capability")}
                        options={[
                            { label: `上游供给 ${snapshot.channelCount || 0}`, value: "supply" },
                            { label: `模型目录 ${stats.modelsCount}`, value: "plaza" },
                            { label: `能力矩阵 ${models.length}`, value: "capability" },
                        ]}
                    />
                    {tab === "plaza" ? (
                        <div className="supply-actions">
                            <select className="supply-select" value={plazaChannel} onChange={(event) => { setPlazaChannel(event.target.value); setPlazaPage(1); }}>
                                <option value="">全部渠道</option>
                                {plazaChannels.map(([name, count]) => (
                                    <option key={name} value={name}>{name}（{count}）</option>
                                ))}
                            </select>
                            <select className="supply-select" value={plazaCategory} onChange={(event) => { setPlazaCategory(event.target.value); setPlazaPage(1); }}>
                                <option value="">全部分类</option>
                                {plazaCategories.map(([key, count]) => (
                                    <option key={key} value={key}>{capabilityLabels[key] || key}（{count}）</option>
                                ))}
                            </select>
                            <Input.Search className="supply-search" allowClear placeholder="搜模型 / 分组 / 说明" value={plazaKeyword} onChange={(event) => { setPlazaKeyword(event.target.value); setPlazaPage(1); }} />
                        </div>
                    ) : (
                        <Input.Search className="supply-search" allowClear placeholder="筛选渠道 / 主机 / 平台" value={keyword} onChange={(event) => setKeyword(event.target.value)} />
                    )}
                </div>

                {tab === "plaza" ? (
                    <Table
                        className="supply-table"
                        rowKey={(record) => `${record.channelName}|${record.groupName}|${record.modelName}`}
                        size="small"
                        loading={loading}
                        columns={plazaColumns}
                        dataSource={plazaRows}
                        pagination={{ current: plazaPage, pageSize: PLAZA_PAGE_SIZE, showSizeChanger: false, size: "small", showTotal: (total) => `共 ${total} 条` }}
                        scroll={{ x: 1180 }}
                    />
                ) : null}
                {!loading && tab === "plaza" && !plazaRows.length ? (
                    <div className="supply-empty">
                        <AlertTriangle className="size-5" />
                        <div>
                            <strong>模型目录还是空的</strong>
                            <p>后台会自动从 OHLao 模型广场同步；刚重启时等 15 秒，或点「立即同步」。OHLao 那边需要先在「渠道与倍率 → 模型广场」抓取过一次。</p>
                        </div>
                    </div>
                ) : null}

                {tab === "supply" ? (
                    <Table
                        className="supply-table"
                        rowKey={(record) => String(record.externalId)}
                        size="small"
                        loading={loading}
                        columns={channelColumns}
                        dataSource={channels}
                        pagination={false}
                        scroll={{ x: 1180 }}
                        expandable={{
                            expandedRowRender: (record) => (
                                <div className="supply-models">
                                    {(record.models || []).length ? (
                                        <Table
                                            rowKey="modelName"
                                            size="small"
                                            pagination={false}
                                            dataSource={record.models}
                                            columns={[
                                                { title: "模型", dataIndex: "modelName", width: 260, render: (value: string) => <span className="supply-mono">{value}</span> },
                                                { title: "倍率", dataIndex: "ratio", width: 90, align: "right", render: (value: number) => value?.toFixed(4) },
                                                { title: "补全倍率", dataIndex: "completionRatio", width: 110, align: "right", render: (value: number) => value?.toFixed(4) },
                                                { title: "描述", dataIndex: "description", ellipsis: true },
                                            ]}
                                        />
                                    ) : (
                                        <div className="supply-muted">该渠道没有返回模型倍率。</div>
                                    )}
                                </div>
                            ),
                            rowExpandable: (record) => Boolean(record.models?.length),
                        }}
                    />
                ) : (
                    <Table
                        className="supply-table"
                        rowKey="id"
                        size="small"
                        loading={loading}
                        columns={modelColumns}
                        dataSource={models}
                        pagination={{ pageSize: 20, showSizeChanger: false, size: "small" }}
                        scroll={{ x: 1280 }}
                        expandable={{
                            expandedRowRender: (record) => (
                                <Table
                                    className="supply-table supply-route-table"
                                    rowKey="routeId"
                                    size="small"
                                    pagination={false}
                                    columns={routeColumns}
                                    dataSource={record.routes || []}
                                    scroll={{ x: 1100 }}
                                />
                            ),
                            rowExpandable: (record) => Boolean(record.routes?.length),
                        }}
                    />
                )}

                {!loading && tab === "supply" && !channels.length ? (
                    <div className="supply-empty">
                        <AlertTriangle className="size-5" />
                        <div>
                            <strong>还没有上游供给快照</strong>
                            <p>直接点上方“同步供给”即可，服务器已经预置 OHLao 地址和 Token。若换了 OHLao 实例，再填新的地址和 Token；ISaint 只读拉取，不会改 OHLao 的账号、倍率或调度。</p>
                        </div>
                    </div>
                ) : null}
                {!loading && tab === "capability" && !models.length ? (
                    <div className="supply-empty">
                        <Boxes className="size-5" />
                        <div>
                            <strong>能力矩阵还是空的</strong>
                            <p>矩阵会先汇总 OHLao 模型广场里的上游模型（线路 = 渠道 × 分组）；在「前台模型」配置逻辑模型和线路后，再切换为画布公开模型的能力视图。</p>
                        </div>
                    </div>
                ) : null}

                <div className="supply-footnote">
                    <Activity className="size-3.5" />
                    供给分只参与线路排序，不会绕过价格档、参考素材数量和区域等硬约束。
                </div>
            </div>
        </AdminPageFrame>
    );
}
