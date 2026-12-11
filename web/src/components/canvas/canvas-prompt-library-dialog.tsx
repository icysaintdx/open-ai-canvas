import { useEffect, useMemo, useState } from "react";
import { Empty, Input, Modal, Spin, Tag } from "antd";
import { ExternalLink, Library, Search } from "lucide-react";

import type { CanvasPromptPreset } from "@/lib/prompts";
import "./canvas-prompt-library.css";

type PromptLibraryCategory = {
    id: string;
    name: string;
    description: string;
    repository: string;
    license: string;
    count: number;
    file: string;
};

type PromptLibraryIndex = {
    version: number;
    updatedAt: string;
    categories: PromptLibraryCategory[];
};

type PromptLibraryItem = {
    id: string;
    title: string;
    prompt: string;
    coverUrl: string;
    tags: string[];
};

const basePath = import.meta.env.BASE_URL.replace(/\/$/, "");

export function CanvasPromptLibraryDialog({ open, onClose, onSelect }: { open: boolean; onClose: () => void; onSelect: (preset: CanvasPromptPreset) => void }) {
    const [index, setIndex] = useState<PromptLibraryIndex | null>(null);
    const [categoryId, setCategoryId] = useState("");
    const [items, setItems] = useState<PromptLibraryItem[]>([]);
    const [query, setQuery] = useState("");
    const [loading, setLoading] = useState(false);
    const [error, setError] = useState("");

    useEffect(() => {
        if (!open || index) return;
        let cancelled = false;
        setLoading(true);
        setError("");
        void fetch(`${basePath}/prompt-library/index.json`)
            .then((response) => {
                if (!response.ok) throw new Error(`HTTP ${response.status}`);
                return response.json() as Promise<PromptLibraryIndex>;
            })
            .then((value) => {
                if (cancelled) return;
                setIndex(value);
                setCategoryId((current) => current || value.categories[0]?.id || "");
            })
            .catch((cause) => {
                if (!cancelled) setError(cause instanceof Error ? cause.message : "提示词库读取失败");
            })
            .finally(() => {
                if (!cancelled) setLoading(false);
            });
        return () => {
            cancelled = true;
        };
    }, [index, open]);

    useEffect(() => {
        if (!open || !index || !categoryId) return;
        const category = index.categories.find((item) => item.id === categoryId);
        if (!category) return;
        let cancelled = false;
        setLoading(true);
        setError("");
        setQuery("");
        void fetch(`${basePath}/prompt-library/${category.file}`)
            .then((response) => {
                if (!response.ok) throw new Error(`HTTP ${response.status}`);
                return response.json() as Promise<PromptLibraryItem[]>;
            })
            .then((value) => {
                if (!cancelled) setItems(Array.isArray(value) ? value : []);
            })
            .catch((cause) => {
                if (!cancelled) {
                    setItems([]);
                    setError(cause instanceof Error ? cause.message : "提示词分类读取失败");
                }
            })
            .finally(() => {
                if (!cancelled) setLoading(false);
            });
        return () => {
            cancelled = true;
        };
    }, [categoryId, index, open]);

    const activeCategory = index?.categories.find((item) => item.id === categoryId);
    const filtered = useMemo(() => {
        const keyword = query.trim().toLowerCase();
        if (!keyword) return items;
        return items.filter((item) => `${item.title} ${item.prompt} ${item.tags.join(" ")}`.toLowerCase().includes(keyword));
    }, [items, query]);
    const visible = filtered.slice(0, 80);

    return (
        <Modal
            open={open}
            onCancel={onClose}
            footer={null}
            width={1040}
            centered
            destroyOnHidden
            title={
                <span className="flex items-center gap-2">
                    <Library className="size-4" />
                    提示词库
                </span>
            }
            className="canvas-prompt-library-modal"
            styles={{ body: { padding: 0 } }}
        >
            <div className="flex h-[min(720px,calc(100dvh-140px))] min-h-0 flex-col overflow-hidden rounded-b-[var(--modal-radius)] md:flex-row">
                <aside className="thin-scrollbar flex shrink-0 gap-1 overflow-x-auto border-b border-foreground/10 p-3 md:w-56 md:flex-col md:overflow-y-auto md:border-b-0 md:border-r">
                    {index?.categories.map((category) => (
                        <button
                            key={category.id}
                            type="button"
                            onClick={() => setCategoryId(category.id)}
                            className={`shrink-0 rounded-lg px-3 py-2 text-left transition md:w-full ${category.id === categoryId ? "bg-foreground/[0.08]" : "hover:bg-foreground/[0.04]"}`}
                        >
                            <span className="flex items-center justify-between gap-2 text-xs font-semibold">
                                <span className="truncate">{category.name}</span>
                                <span className="shrink-0 text-[var(--fs-micro)] opacity-40">{category.count}</span>
                            </span>
                            <span className="mt-1 hidden text-[var(--fs-label)] leading-4 text-foreground/45 md:line-clamp-2">{category.description}</span>
                        </button>
                    ))}
                    {!index && loading ? <div className="grid place-items-center py-8"><Spin size="small" /></div> : null}
                </aside>

                <section className="flex min-h-0 min-w-0 flex-1 flex-col">
                    <div className="shrink-0 space-y-3 border-b border-foreground/10 p-4">
                        <div className="flex flex-wrap items-start justify-between gap-2">
                            <div className="min-w-0">
                                <h3 className="text-sm font-semibold">{activeCategory?.name || "提示词库"}</h3>
                                <p className="mt-1 text-[var(--fs-label)] leading-5 text-foreground/45">{activeCategory?.description || "从公开提示词库选择一条，填入当前提示词。"}</p>
                            </div>
                            {activeCategory ? (
                                <a href={activeCategory.repository} target="_blank" rel="noreferrer" className="inline-flex shrink-0 items-center gap-1 text-[var(--fs-label)] text-foreground/50 hover:text-foreground">
                                    来源 GitHub <ExternalLink className="size-3" />
                                </a>
                            ) : null}
                        </div>
                        <Input
                            allowClear
                            value={query}
                            onChange={(event) => setQuery(event.target.value)}
                            prefix={<Search className="size-4 text-foreground/40" />}
                            placeholder={`搜索 ${activeCategory?.count || 0} 条提示词`}
                        />
                        <div className="flex flex-wrap items-center gap-2 text-[var(--fs-micro)] text-foreground/40">
                            <Tag bordered={false}>{activeCategory?.license || "公开许可"}</Tag>
                            <span>共 {filtered.length} 条{filtered.length > 80 ? "，当前显示前 80 条，输入关键词缩小范围" : ""}</span>
                        </div>
                    </div>

                    <div className="thin-scrollbar min-h-0 flex-1 overflow-y-auto p-3">
                        {loading ? <div className="grid h-full place-items-center"><Spin /></div> : null}
                        {!loading && error ? <Empty description={`读取失败：${error}`} /> : null}
                        {!loading && !error && !visible.length ? <Empty description={query ? "没有匹配的提示词" : "这个分类还没有提示词"} /> : null}
                        <div className="grid gap-2 sm:grid-cols-2">
                            {visible.map((item) => (
                                <button
                                    key={item.id}
                                    type="button"
                                    className="group flex min-h-28 flex-col rounded-xl border border-foreground/10 p-3 text-left transition hover:border-foreground/25 hover:bg-foreground/[0.03]"
                                    onClick={() => {
                                        onSelect({
                                            id: `library:${item.id}`,
                                            name: item.title,
                                            description: `${activeCategory?.name || "提示词库"} · 点击填入提示词`,
                                            prompt: item.prompt,
                                            modes: ["text", "image", "video"],
                                            source: "library",
                                        });
                                        onClose();
                                    }}
                                >
                                    <span className="flex w-full items-start gap-3">
                                        {item.coverUrl ? (
                                            <img
                                                src={item.coverUrl}
                                                alt=""
                                                loading="lazy"
                                                className="size-16 shrink-0 rounded-lg bg-foreground/[0.04] object-cover"
                                                onError={(event) => {
                                                    event.currentTarget.style.display = "none";
                                                }}
                                            />
                                        ) : null}
                                        <span className="min-w-0 flex-1">
                                            <span className="line-clamp-2 text-xs font-semibold">{item.title}</span>
                                            <span className="mt-1 line-clamp-3 text-[var(--fs-label)] leading-4 text-foreground/45">{item.prompt}</span>
                                        </span>
                                    </span>
                                    <span className="mt-auto flex w-full items-center justify-between gap-2 pt-2 text-[var(--fs-micro)] text-foreground/35">
                                        <span className="truncate">{item.tags.slice(0, 3).join(" · ") || "提示词模板"}</span>
                                        <span className="shrink-0 font-medium text-foreground/60 opacity-0 transition group-hover:opacity-100">填入 →</span>
                                    </span>
                                </button>
                            ))}
                        </div>
                    </div>
                </section>
            </div>
        </Modal>
    );
}
