import { App, Button, Form, Input, InputNumber, Modal, Select, Switch, Table } from "antd";
import type { ColumnsType } from "antd/es/table";
import { ArrowDown, ArrowUp, Plus, Play, RefreshCw, Save, Trash2, Workflow } from "lucide-react";
import { useCallback, useEffect, useMemo, useState } from "react";

import { http } from "@/services/api/request";
import { listAdminLogicalModels, type AdminLogicalModel } from "@/services/api/logical-models";
import { AdminPageFrame } from "../components/admin-shell";
import { AdminStatusBadge } from "../components/admin-ui";
import "./workflows-page.css";

type WorkflowStep = { id: string; name: string; logicalModelId: string; prompt: string; maxChargeMicrocredits?: number };
type WorkflowDefinition = { id: string; name: string; description: string; enabled: boolean; steps: WorkflowStep[]; createdAt: string; updatedAt: string };
type WorkflowStepRun = { id: string; name: string; status: string; taskId?: string; prompt: string; text?: string; error?: string };
type WorkflowRun = { id: string; definitionId: string; status: string; input: string; steps: WorkflowStepRun[]; resultText?: string; error?: string; createdAt: string; updatedAt: string };

function statusTone(status: string) {
    if (status === "succeeded") return "success" as const;
    if (status === "failed") return "error" as const;
    if (status === "running" || status === "queued") return "warning" as const;
    return "neutral" as const;
}

function stepId(index: number) {
    return `step${index + 1}`;
}

export default function WorkflowsPage() {
    const { message, modal } = App.useApp();
    const [workflows, setWorkflows] = useState<WorkflowDefinition[]>([]);
    const [models, setModels] = useState<AdminLogicalModel[]>([]);
    const [loading, setLoading] = useState(true);
    const [editorOpen, setEditorOpen] = useState(false);
    const [editing, setEditing] = useState<WorkflowDefinition | null>(null);
    const [form] = Form.useForm<{ name: string; description: string; enabled: boolean; steps: WorkflowStep[] }>();
    const steps = Form.useWatch("steps", form) || [];
    const [saving, setSaving] = useState(false);
    const [runTarget, setRunTarget] = useState<WorkflowDefinition | null>(null);
    const [runInput, setRunInput] = useState("");
    const [running, setRunning] = useState(false);
    const [activeRun, setActiveRun] = useState<WorkflowRun | null>(null);
    const [runs, setRuns] = useState<WorkflowRun[]>([]);
    const [runsLoading, setRunsLoading] = useState(false);

    const load = useCallback(async () => {
        setLoading(true);
        try {
            const [list, catalog] = await Promise.all([http.get<WorkflowDefinition[]>("/workflows"), listAdminLogicalModels()]);
            setWorkflows(Array.isArray(list) ? list : []);
            setModels((catalog.models || []).filter((item) => item.capability === "text"));
        } catch (error) {
            message.error(error instanceof Error ? error.message : "读取工作流失败");
        } finally {
            setLoading(false);
        }
    }, [message]);

    useEffect(() => {
        void load();
    }, [load]);

    const openCreate = () => {
        setEditing(null);
        form.setFieldsValue({ name: "", description: "", enabled: true, steps: [{ id: stepId(0), name: "步骤 1", logicalModelId: "", prompt: "{{input}}" }] });
        setEditorOpen(true);
    };

    const openEdit = (item: WorkflowDefinition) => {
        setEditing(item);
        form.setFieldsValue({ name: item.name, description: item.description, enabled: item.enabled, steps: item.steps });
        setEditorOpen(true);
    };

    const save = async () => {
        const values = await form.validateFields();
        setSaving(true);
        try {
            const payload = { ...values, steps: values.steps.map((step, index) => ({ ...step, id: step.id || stepId(index) })) };
            if (editing) await http.patch(`/workflows/${encodeURIComponent(editing.id)}`, payload);
            else await http.post("/workflows", payload);
            message.success(editing ? "工作流已更新" : "工作流已创建");
            setEditorOpen(false);
            await load();
        } catch (error) {
            message.error(error instanceof Error ? error.message : "保存失败");
        } finally {
            setSaving(false);
        }
    };

    const remove = (item: WorkflowDefinition) => {
        modal.confirm({
            title: "删除工作流",
            content: `确认删除「${item.name}」？历史执行记录保留。`,
            okType: "danger",
            onOk: async () => {
                await http.delete(`/workflows/${encodeURIComponent(item.id)}`);
                message.success("已删除");
                await load();
            },
        });
    };

    const openRun = (item: WorkflowDefinition) => {
        setRunTarget(item);
        setRunInput("");
        setActiveRun(null);
        setRuns([]);
        void loadRuns(item.id);
    };

    const loadRuns = async (definitionId: string) => {
        setRunsLoading(true);
        try {
            const list = await http.get<WorkflowRun[]>(`/workflows/${encodeURIComponent(definitionId)}/runs?limit=20`);
            const items = Array.isArray(list) ? list : [];
            setRuns(items);
            if (items[0]) setActiveRun(items[0]);
        } catch (error) {
            message.error(error instanceof Error ? error.message : "读取执行记录失败");
        } finally {
            setRunsLoading(false);
        }
    };

    const startRun = async () => {
        if (!runTarget) return;
        if (!runInput.trim()) {
            message.warning("先填写输入内容");
            return;
        }
        setRunning(true);
        try {
            const run = await http.post<WorkflowRun>(`/workflows/${encodeURIComponent(runTarget.id)}/run`, { input: runInput });
            setActiveRun(run);
            message.success("已开始执行");
            void pollRun(run.id);
        } catch (error) {
            message.error(error instanceof Error ? error.message : "启动失败");
        } finally {
            setRunning(false);
        }
    };

    const pollRun = async (runId: string) => {
        for (let attempt = 0; attempt < 300; attempt += 1) {
            await new Promise((resolve) => setTimeout(resolve, 2000));
            try {
                const run = await http.get<WorkflowRun>(`/workflow-runs/${encodeURIComponent(runId)}`);
                setActiveRun(run);
                if (run.status === "succeeded" || run.status === "failed") {
                    if (runTarget) void loadRuns(runTarget.id);
                    return;
                }
            } catch {
                return;
            }
        }
    };

    const moveStep = (index: number, direction: -1 | 1) => {
        const next = [...steps];
        const target = index + direction;
        if (target < 0 || target >= next.length) return;
        [next[index], next[target]] = [next[target], next[index]];
        form.setFieldValue("steps", next.map((step, position) => ({ ...step, id: step.id || stepId(position) })));
    };

    const columns: ColumnsType<WorkflowDefinition> = [
        {
            title: "工作流",
            dataIndex: "name",
            width: 240,
            render: (value: string, record) => (
                <div className="workflow-name">
                    <strong>{value}</strong>
                    <span>{record.description || "无描述"}</span>
                </div>
            ),
        },
        { title: "步骤", dataIndex: "steps", width: 70, align: "right", render: (value: WorkflowStep[]) => value?.length || 0 },
        {
            title: "链路",
            key: "chain",
            render: (_, record) => (
                <div className="workflow-chain">
                    {(record.steps || []).map((step, index) => (
                        <span key={step.id}>
                            {index ? "→" : ""}
                            {step.name}
                        </span>
                    ))}
                </div>
            ),
        },
        { title: "状态", dataIndex: "enabled", width: 76, render: (value: boolean) => <AdminStatusBadge label={value ? "启用" : "停用"} tone={value ? "success" : "neutral"} /> },
        { title: "更新时间", dataIndex: "updatedAt", width: 160, render: (value: string) => new Date(value).toLocaleString("zh-CN", { hour12: false }) },
        {
            title: "操作",
            key: "actions",
            width: 200,
            render: (_, record) => (
                <div className="workflow-actions">
                    <Button size="small" type="primary" icon={<Play className="size-3.5" />} onClick={() => openRun(record)}>
                        运行
                    </Button>
                    <Button size="small" onClick={() => openEdit(record)}>
                        编辑
                    </Button>
                    <Button size="small" danger icon={<Trash2 className="size-3.5" />} onClick={() => remove(record)} />
                </div>
            ),
        },
    ];

    const currentModels = useMemo(() => models.map((item) => ({ value: item.id, label: `${item.name} · ${item.id}` })), [models]);

    return (
        <AdminPageFrame
            title="自动化工作流"
            description="把多个文本模型串成顺序流水线。每一步按当前模型目录重新路由和计费，不冻结渠道。"
            actions={
                <div className="workflow-header-actions">
                    <Button icon={<RefreshCw className="size-4" />} loading={loading} onClick={() => void load()}>
                        刷新
                    </Button>
                    <Button type="primary" icon={<Plus className="size-4" />} onClick={openCreate}>
                        新建工作流
                    </Button>
                </div>
            }
        >
            <div className="workflow-page">
                <Table rowKey="id" size="small" loading={loading} columns={columns} dataSource={workflows} pagination={false} scroll={{ x: 1100 }} />
                {!loading && !workflows.length ? (
                    <div className="workflow-empty">
                        <Workflow className="size-5" />
                        <div>
                            <strong>还没有工作流</strong>
                            <p>新建一个流水线，例如「商品卖点 → 广告文案 → 分镜脚本」，每一段都可以选不同的文本模型。</p>
                        </div>
                    </div>
                ) : null}
            </div>

            <Modal title={editing ? `编辑工作流 · ${editing.name}` : "新建工作流"} open={editorOpen} width={860} onCancel={() => setEditorOpen(false)} onOk={() => void save()} confirmLoading={saving} okText="保存" destroyOnHidden>
                <Form form={form} layout="vertical" className="workflow-form">
                    <div className="grid grid-cols-12 gap-3">
                        <Form.Item className="col-span-12 sm:col-span-7" name="name" label="名称" rules={[{ required: true, message: "填写名称" }]}>
                            <Input placeholder="例如：商品文案流水线" />
                        </Form.Item>
                        <Form.Item className="col-span-12 sm:col-span-3" name="enabled" label="启用" valuePropName="checked">
                            <Switch />
                        </Form.Item>
                    </div>
                    <Form.Item name="description" label="描述">
                        <Input.TextArea rows={2} placeholder="这条流水线解决什么问题，输入什么，输出什么" />
                    </Form.Item>
                    <div className="workflow-steps-head">
                        <strong>步骤</strong>
                        <Button size="small" icon={<Plus className="size-3.5" />} onClick={() => form.setFieldValue("steps", [...steps, { id: stepId(steps.length), name: `步骤 ${steps.length + 1}`, logicalModelId: "", prompt: "{{steps.step" + steps.length + "}}" }])}>
                            添加步骤
                        </Button>
                    </div>
                    <div className="workflow-steps">
                        {steps.map((step, index) => (
                            <div className="workflow-step" key={step.id || index}>
                                <div className="workflow-step-index">{index + 1}</div>
                                <div className="workflow-step-body">
                                    <div className="grid grid-cols-12 gap-2">
                                        <Form.Item className="col-span-12 sm:col-span-3" name={["steps", index, "name"]} label="步骤名" rules={[{ required: true, message: "填写步骤名" }]}>
                                            <Input placeholder="例如：卖点提炼" />
                                        </Form.Item>
                                        <Form.Item className="col-span-12 sm:col-span-5" name={["steps", index, "logicalModelId"]} label="文本模型" rules={[{ required: true, message: "选择模型" }]}>
                                            <Select showSearch optionFilterProp="label" options={currentModels} placeholder="选择前台文本模型" />
                                        </Form.Item>
                                        <Form.Item className="col-span-12 sm:col-span-2" name={["steps", index, "maxChargeMicrocredits"]} label="单步上限">
                                            <InputNumber className="w-full" min={0} placeholder="不限" />
                                        </Form.Item>
                                        <Form.Item className="col-span-12 sm:col-span-2" name={["steps", index, "id"]} label="引用 ID">
                                            <Input placeholder={stepId(index)} />
                                        </Form.Item>
                                    </div>
                                    <Form.Item name={["steps", index, "prompt"]} label="提示词模板" rules={[{ required: true, message: "填写提示词" }]} extra="用 {{input}} 引用原始输入，用 {{steps.上一步ID}} 引用上一步输出。">
                                        <Input.TextArea rows={3} placeholder={"例如：基于以下商品信息提炼 5 个卖点：\n{{input}}"} />
                                    </Form.Item>
                                </div>
                                <div className="workflow-step-tools">
                                    <Button size="small" type="text" icon={<ArrowUp className="size-3.5" />} disabled={index === 0} onClick={() => moveStep(index, -1)} />
                                    <Button size="small" type="text" icon={<ArrowDown className="size-3.5" />} disabled={index === steps.length - 1} onClick={() => moveStep(index, 1)} />
                                    <Button size="small" type="text" danger icon={<Trash2 className="size-3.5" />} disabled={steps.length <= 1} onClick={() => form.setFieldValue("steps", steps.filter((_, position) => position !== index))} />
                                </div>
                            </div>
                        ))}
                    </div>
                    <div className="workflow-form-footnote">
                        <Save className="size-3.5" />
                        保存只存定义；每次运行会重新按当前模型、价格和供给路由执行。
                    </div>
                </Form>
            </Modal>

            <Modal
                title={runTarget ? `运行 · ${runTarget.name}` : "运行工作流"}
                open={Boolean(runTarget)}
                width={860}
                onCancel={() => setRunTarget(null)}
                footer={
                    <div className="flex justify-between gap-2">
                        <Button onClick={() => runTarget && void loadRuns(runTarget.id)} loading={runsLoading}>
                            刷新记录
                        </Button>
                        <div className="flex gap-2">
                            <Button onClick={() => setRunTarget(null)}>关闭</Button>
                            <Button type="primary" icon={<Play className="size-4" />} loading={running} onClick={() => void startRun()}>
                                开始执行
                            </Button>
                        </div>
                    </div>
                }
                destroyOnHidden
            >
                <div className="workflow-run">
                    <Input.TextArea rows={4} value={runInput} onChange={(event) => setRunInput(event.target.value)} placeholder="输入原始内容，例如商品信息、文章主题或一段需求" />
                    {activeRun ? (
                        <div className="workflow-run-view">
                            <div className="workflow-run-head">
                                <AdminStatusBadge label={activeRun.status} tone={statusTone(activeRun.status)} />
                                <span className="supply-mono">{activeRun.id}</span>
                                {activeRun.error ? <span className="workflow-error">{activeRun.error}</span> : null}
                            </div>
                            <div className="workflow-run-steps">
                                {activeRun.steps.map((step) => (
                                    <div key={step.id} className="workflow-run-step">
                                        <div className="workflow-run-step-head">
                                            <strong>{step.name}</strong>
                                            <AdminStatusBadge label={step.status} tone={statusTone(step.status)} />
                                            {step.taskId ? <span className="supply-mono">{step.taskId}</span> : null}
                                        </div>
                                        {step.text ? <pre>{step.text}</pre> : null}
                                        {step.error ? <div className="workflow-error">{step.error}</div> : null}
                                    </div>
                                ))}
                            </div>
                            {activeRun.resultText ? (
                                <div className="workflow-result">
                                    <strong>最终输出</strong>
                                    <pre>{activeRun.resultText}</pre>
                                </div>
                            ) : null}
                        </div>
                    ) : null}
                    {runs.length ? (
                        <div className="workflow-run-history">
                            <strong>最近执行</strong>
                            {runs.slice(0, 8).map((run) => (
                                <button key={run.id} type="button" className={run.id === activeRun?.id ? "is-active" : ""} onClick={() => setActiveRun(run)}>
                                    <AdminStatusBadge label={run.status} tone={statusTone(run.status)} />
                                    <span>{new Date(run.createdAt).toLocaleString("zh-CN", { hour12: false })}</span>
                                    {run.resultText ? <em>{run.resultText.slice(0, 60)}</em> : null}
                                </button>
                            ))}
                        </div>
                    ) : null}
                </div>
            </Modal>
        </AdminPageFrame>
    );
}
