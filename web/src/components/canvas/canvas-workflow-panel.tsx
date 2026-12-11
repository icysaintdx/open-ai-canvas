import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { App, Button, Empty, Input, Modal, Spin, Tag } from "antd";
import { ArrowUpRight, CheckCircle2, CircleDashed, Clock3, Play, RefreshCw, Workflow, XCircle } from "lucide-react";

import { http } from "@/services/api/request";
import "./canvas-workflow-panel.css";

type WorkflowStep = { id: string; name: string; logicalModelId: string; prompt: string; maxChargeMicrocredits?: number };
type WorkflowDefinition = { id: string; name: string; description: string; enabled: boolean; steps: WorkflowStep[]; createdAt: string; updatedAt: string };
type WorkflowStepRun = { id: string; name: string; status: string; taskId?: string; prompt: string; text?: string; error?: string };
type WorkflowRun = { id: string; definitionId: string; status: string; input: string; steps: WorkflowStepRun[]; resultText?: string; error?: string; createdAt: string; updatedAt: string };

function statusLabel(status: string) {
    if (status === "succeeded") return "已完成";
    if (status === "failed") return "失败";
    if (status === "running") return "运行中";
    if (status === "queued") return "排队中";
    return status || "等待";
}

function StatusIcon({ status }: { status: string }) {
    if (status === "succeeded") return <CheckCircle2 className="size-4 text-[var(--status-success)]" />;
    if (status === "failed") return <XCircle className="size-4 text-[var(--status-error)]" />;
    if (status === "running") return <CircleDashed className="size-4 animate-spin text-[var(--status-warning)]" />;
    if (status === "queued") return <Clock3 className="size-4 text-[var(--status-warning)]" />;
    return <CircleDashed className="size-4 text-foreground/35" />;
}

export function CanvasWorkflowPanel({ open, onClose }: { open: boolean; onClose: () => void }) {
    const { message } = App.useApp();
    const [definitions, setDefinitions] = useState<WorkflowDefinition[]>([]);
    const [selectedId, setSelectedId] = useState("");
    const [loading, setLoading] = useState(false);
    const [input, setInput] = useState("");
    const [activeRun, setActiveRun] = useState<WorkflowRun | null>(null);
    const [runs, setRuns] = useState<WorkflowRun[]>([]);
    const [starting, setStarting] = useState(false);
    const pollTimer = useRef<ReturnType<typeof setTimeout> | null>(null);
    const aliveRef = useRef(true);

    const stopPolling = useCallback(() => {
        if (pollTimer.current) {
            clearTimeout(pollTimer.current);
            pollTimer.current = null;
        }
    }, []);

    const selected = useMemo(() => definitions.find((item) => item.id === selectedId) || null, [definitions, selectedId]);

    const load = useCallback(async () => {
        setLoading(true);
        try {
            const list = await http.get<WorkflowDefinition[]>("/workflows");
            const items = Array.isArray(list) ? list : [];
            setDefinitions(items);
            setSelectedId((current) => (current && items.some((item) => item.id === current) ? current : items[0]?.id || ""));
        } catch (error) {
            message.error(error instanceof Error ? error.message : "读取工作流失败");
        } finally {
            setLoading(false);
        }
    }, [message]);

    const loadRuns = useCallback(async (definitionId: string) => {
        if (!definitionId) return;
        try {
            const list = await http.get<WorkflowRun[]>(`/workflows/${encodeURIComponent(definitionId)}/runs?limit=8`);
            const items = Array.isArray(list) ? list : [];
            setRuns(items);
            setActiveRun(items[0] || null);
        } catch {
            setRuns([]);
            setActiveRun(null);
        }
    }, []);

    useEffect(() => {
        aliveRef.current = true;
        if (!open) {
            stopPolling();
            return;
        }
        void load();
        return () => {
            aliveRef.current = false;
            stopPolling();
        };
    }, [load, open, stopPolling]);

    useEffect(() => {
        if (!open || !selectedId) return;
        setActiveRun(null);
        setInput("");
        void loadRuns(selectedId);
    }, [loadRuns, open, selectedId]);

    const pollRun = useCallback(
        (runId: string) => {
            stopPolling();
            let attempts = 0;
            const tick = async () => {
                if (!aliveRef.current || attempts >= 300) return;
                attempts += 1;
                try {
                    const run = await http.get<WorkflowRun>(`/workflow-runs/${encodeURIComponent(runId)}`);
                    if (!aliveRef.current) return;
                    setActiveRun(run);
                    if (run.status === "succeeded" || run.status === "failed") {
                        if (selectedId) void loadRuns(selectedId);
                        return;
                    }
                } catch {
                    return;
                }
                pollTimer.current = setTimeout(tick, 2000);
            };
            pollTimer.current = setTimeout(tick, 1500);
        },
        [loadRuns, selectedId, stopPolling],
    );

    const start = async () => {
        if (!selected) return;
        if (!input.trim()) {
            message.warning("先填写这次工作流的输入内容");
            return;
        }
        setStarting(true);
        try {
            const run = await http.post<WorkflowRun>(`/workflows/${encodeURIComponent(selected.id)}/run`, { input });
            setActiveRun(run);
            message.success("工作流已开始执行");
            pollRun(run.id);
        } catch (error) {
            message.error(error instanceof Error ? error.message : "启动失败");
        } finally {
            setStarting(false);
        }
    };

    return (
        <Modal
            open={open}
            onCancel={onClose}
            footer={null}
            width={980}
            centered
            title={
                <span className="flex items-center gap-2">
                    <Workflow className="size-4" />
                    自动化工作流
                </span>
            }
            className="canvas-workflow-modal"
            styles={{ body: { padding: 0 } }}
        >
            <div className="flex h-[min(720px,calc(100dvh-140px))] min-h-0 flex-col overflow-hidden md:flex-row">
                <aside className="thin-scrollbar flex shrink-0 gap-1 overflow-x-auto border-b border-foreground/10 p-3 md:w-60 md:flex-col md:overflow-y-auto md:border-b-0 md:border-r">
                    <div className="hidden items-center justify-between px-2 pb-2 md:flex">
                        <span className="text-[var(--fs-label)] font-semibold text-foreground/45">我的工作流</span>
                        <Button type="text" size="small" icon={<RefreshCw className="size-3.5" />} onClick={() => void load()} aria-label="刷新工作流" />
                    </div>
                    {loading && !definitions.length ? <div className="grid place-items-center py-8"><Spin size="small" /></div> : null}
                    {definitions.map((item) => (
                        <button
                            key={item.id}
                            type="button"
                            className={`shrink-0 rounded-lg px-3 py-2 text-left transition md:w-full ${item.id === selectedId ? "bg-foreground/[0.08]" : "hover:bg-foreground/[0.04]"}`}
                            onClick={() => setSelectedId(item.id)}
                        >
                            <span className="flex items-center gap-2 text-xs font-semibold">
                                <span className="truncate">{item.name}</span>
                                {!item.enabled ? <Tag bordered={false} className="ml-auto shrink-0">停用</Tag> : null}
                            </span>
                            <span className="mt-1 line-clamp-2 text-[var(--fs-label)] leading-4 text-foreground/40">{item.description || `${item.steps.length} 个步骤`}</span>
                        </button>
                    ))}
                    {!loading && !definitions.length ? (
                        <div className="px-2 py-6 text-center text-xs leading-5 text-foreground/45">
                            还没有工作流。
                            <a className="mt-2 block text-foreground/70 underline" href="/admin/workflows" target="_blank" rel="noreferrer">
                                去编排第一个
                            </a>
                        </div>
                    ) : null}
                    <a className="mt-auto hidden items-center gap-1 px-2 py-3 text-[var(--fs-label)] text-foreground/40 hover:text-foreground md:flex" href="/admin/workflows" target="_blank" rel="noreferrer">
                        打开完整编排台 <ArrowUpRight className="size-3" />
                    </a>
                </aside>

                <section className="flex min-h-0 min-w-0 flex-1 flex-col">
                    {selected ? (
                        <>
                            <div className="shrink-0 border-b border-foreground/10 p-4">
                                <div className="flex flex-wrap items-start justify-between gap-2">
                                    <div className="min-w-0">
                                        <h3 className="text-sm font-semibold">{selected.name}</h3>
                                        <p className="mt-1 text-[var(--fs-label)] leading-5 text-foreground/45">{selected.description || "线性执行多个文本步骤，步骤结果可被后续步骤引用。"}</p>
                                    </div>
                                    <Tag bordered={false}>{selected.steps.length} 步</Tag>
                                </div>
                                <div className="mt-3 flex items-center gap-2 text-[var(--fs-micro)] text-foreground/40">
                                    <span>执行引擎在后端，关闭面板不会中断；这里负责触发和查看结果。</span>
                                </div>
                            </div>

                            <div className="thin-scrollbar min-h-0 flex-1 space-y-4 overflow-y-auto p-4">
                                <div>
                                    <label className="mb-2 block text-xs font-semibold" htmlFor="canvas-workflow-input">这次输入</label>
                                    <Input.TextArea
                                        id="canvas-workflow-input"
                                        value={input}
                                        onChange={(event) => setInput(event.target.value)}
                                        autoSize={{ minRows: 3, maxRows: 7 }}
                                        placeholder="输入主题、素材说明或要处理的文本，会替换步骤里的 {{input}}"
                                    />
                                    <div className="mt-2 flex items-center justify-between gap-2">
                                        <span className="text-[var(--fs-label)] text-foreground/35">步骤里可用 {"{{input}}"}、{"{{steps.step1}}"}、{"{{steps.step1.text}}"}</span>
                                        <Button type="primary" icon={<Play className="size-3.5" />} loading={starting} disabled={!selected.enabled} onClick={() => void start()}>
                                            运行
                                        </Button>
                                    </div>
                                </div>

                                {activeRun ? (
                                    <div className="rounded-xl border border-foreground/10">
                                        <div className="flex items-center justify-between gap-2 border-b border-foreground/10 px-3 py-2">
                                            <span className="flex items-center gap-2 text-xs font-semibold">
                                                <StatusIcon status={activeRun.status} />
                                                本次执行 · {statusLabel(activeRun.status)}
                                            </span>
                                            <span className="text-[var(--fs-micro)] text-foreground/35">{activeRun.createdAt ? new Date(activeRun.createdAt).toLocaleString() : ""}</span>
                                        </div>
                                        <div className="space-y-2 p-3">
                                            {activeRun.steps.map((step, index) => (
                                                <div key={step.id} className="rounded-lg bg-foreground/[0.03] p-2.5">
                                                    <div className="flex items-center gap-2 text-xs font-medium">
                                                        <StatusIcon status={step.status} />
                                                        <span>{index + 1}. {step.name}</span>
                                                        <span className="ml-auto text-[var(--fs-micro)] text-foreground/35">{statusLabel(step.status)}</span>
                                                    </div>
                                                    {step.text ? <p className="mt-2 whitespace-pre-wrap text-[var(--fs-label)] leading-5 text-foreground/65">{step.text}</p> : null}
                                                    {step.error ? <p className="mt-2 text-[var(--fs-label)] leading-5 text-[var(--status-error)]">{step.error}</p> : null}
                                                </div>
                                            ))}
                                            {activeRun.error ? <p className="text-xs leading-5 text-[var(--status-error)]">{activeRun.error}</p> : null}
                                            {activeRun.resultText ? (
                                                <div className="rounded-lg border border-foreground/10 p-3">
                                                    <div className="mb-1 text-[var(--fs-label)] font-semibold text-foreground/45">最终结果</div>
                                                    <p className="whitespace-pre-wrap text-xs leading-5">{activeRun.resultText}</p>
                                                </div>
                                            ) : null}
                                        </div>
                                    </div>
                                ) : null}

                                <div>
                                    <div className="mb-2 flex items-center justify-between">
                                        <span className="text-xs font-semibold">最近执行</span>
                                        <Button type="text" size="small" icon={<RefreshCw className="size-3.5" />} onClick={() => void loadRuns(selected.id)}>刷新</Button>
                                    </div>
                                    <div className="space-y-1">
                                        {runs.map((run) => (
                                            <button key={run.id} type="button" className="flex w-full items-center gap-2 rounded-lg px-2 py-2 text-left text-[var(--fs-label)] hover:bg-foreground/[0.04]" onClick={() => setActiveRun(run)}>
                                                <StatusIcon status={run.status} />
                                                <span className="min-w-0 flex-1 truncate">{run.input || "无输入"}</span>
                                                <span className="shrink-0 text-foreground/35">{statusLabel(run.status)}</span>
                                            </button>
                                        ))}
                                        {!runs.length ? <div className="px-2 py-4 text-[var(--fs-label)] text-foreground/35">还没有执行记录</div> : null}
                                    </div>
                                </div>
                            </div>
                        </>
                    ) : (
                        <div className="grid h-full place-items-center p-8">
                            {loading ? <Spin /> : <Empty description="先在编排台创建一个工作流" />}
                        </div>
                    )}
                </section>
            </div>
        </Modal>
    );
}
