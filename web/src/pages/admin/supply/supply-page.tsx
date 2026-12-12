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
};

function formatTime(value?: string) {
    if (!value) return "-";
    const date = new Date(value);
    if (Number.isNaN(date.getTime())) return "-";
    return date.toLocaleString("zh-CN", { hour12: false });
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
    const [baseUrl, setBaseUrl] = useState("");
    const [token, setToken] = useState("");
    const [loading, setLoading] = useState(true);
    const [syncing, setSyncing] = useState(false);
    const [tab, setTab] = useState<"supply" | "capability">("supply");
    const [keyword, setKeyword] = useState("");

    const load = useCallback(async () => {
        setLoading(true);
        try {
            const [latest, capabilities] = await Promise.all([http.get<SupplierSnapshot>("/admin/supplier/latest"), http.get<CapabilityModel[]>("/admin/model-capabilities")]);
            setSnapshot(latest && Array.isArray(latest.channels) ? latest : { ...latest, channels: [], channelCount: 0 });
            setModels(Array.isArray(capabilities) ? capabilities : []);
            if (latest?.baseUrl && !baseUrl) setBaseUrl(latest.baseUrl);
        } catch (error) {
            message.error(error instanceof Error ? error.message : "读取供给数据失败");
        } finally {
            setLoading(false);
        }
    }, [baseUrl, message]);

    useEffect(() => {
        void load();
        // 只在首次进入时加载，避免输入框变化触发刷新。
        // eslint-disable-next-line react-hooks/exhaustive-deps
    }, []);

    const sync = async () => {
        setSyncing(true);
        try {
            const next = await http.post<SupplierSnapshot>("/admin/supplier/ohlao/sync", {
                baseUrl: baseUrl.trim() || undefined,
                token: token.trim() || undefined,
            });
            setSnapshot(next);
            setToken("");
            message.success(`已同步 ${next.channelCount} 个上游渠道`);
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
        const modelsCount = list.reduce((sum, channel) => sum + (channel.models?.length || 0), 0);
        const lowBalance = list.filter((channel) => ["empty", "low", "critical"].includes(channel.balanceTier)).length;
        return { healthy, modelsCount, lowBalance };
    }, [snapshot.channels]);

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
            description="这是画布 → OHLao 的只读连接页，不是在 OHLao 里新增画布实例。OHLao 继续管理中转站，画布只读拉取渠道、余额、倍率和健康状态，给参数级路由打分。"
            actions={
                <div className="supply-actions">
                    <Input className="supply-url" placeholder="留空用服务器预置 OHLao 地址" value={baseUrl} onChange={(event) => setBaseUrl(event.target.value)} />
                    <Input.Password className="supply-token" placeholder="留空用服务器预置 Token" value={token} onChange={(event) => setToken(event.target.value)} />
                    <Button type="primary" icon={<Zap className="size-4" />} loading={syncing} onClick={() => void sync()}>
                        同步供给
                    </Button>
                    <Button icon={<RefreshCw className="size-4" />} loading={loading} onClick={() => void load()}>
                        刷新
                    </Button>
                </div>
            }
        >
            <div className="supply-page">
                <div className="supply-guide">
                    <div className="supply-guide-icon"><Activity className="size-4" /></div>
                    <div>
                        <strong>不用在 OHLao 后台“添加实例”</strong>
                        <p>OHLao 是上游中转站运维台，画布是消费端。这里直接连接你已经在跑的 OHLao：服务器已预置地址、管理员账号和 Token，点“同步供给”即可；只有换实例时才需要覆盖下面两个输入框。</p>
                        <a href="https://sub.isaint.cc/ops" target="_blank" rel="noreferrer">打开 OHLao 运维台（仅在那边维护中转站，不在这里加画布）</a>
                    </div>
                </div>
                <div className="supply-stats">
                    <AdminStatTile label="上游渠道" value={snapshot.channelCount || 0} detail={snapshot.capturedAt ? `快照 ${formatTime(snapshot.capturedAt)}` : "尚未同步"} />
                    <AdminStatTile label="健康渠道" value={`${stats.healthy}/${snapshot.channelCount || 0}`} detail="OHLao 监控状态" />
                    <AdminStatTile label="可发现模型" value={stats.modelsCount} detail="按渠道倍率接口汇总" />
                    <AdminStatTile label="余额预警" value={stats.lowBalance} detail="低余额或空余额" />
                </div>

                <div className="supply-toolbar">
                    <Segmented
                        value={tab}
                        onChange={(value) => setTab(value as "supply" | "capability")}
                        options={[
                            { label: `上游供给 ${snapshot.channelCount || 0}`, value: "supply" },
                            { label: `能力矩阵 ${models.length}`, value: "capability" },
                        ]}
                    />
                    <Input.Search className="supply-search" allowClear placeholder="筛选渠道 / 主机 / 平台" value={keyword} onChange={(event) => setKeyword(event.target.value)} />
                </div>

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
                            <strong>还没有公开模型</strong>
                            <p>先在“前台模型”里配置逻辑模型和线路，能力矩阵会自动汇总。</p>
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
