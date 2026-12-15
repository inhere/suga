import { useEffect, useRef, useState } from "react";
import { AlertTriangle } from "lucide-react";
import { ApiError } from "@/api/client";
import { answerPending } from "@/api/query";
import type { PendingItem, QuestionOption } from "@/api/types";
import { errorMessage, optionLabel, zh } from "@/i18n/zh";
import { cn } from "@/lib/utils";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";

// 待答项卡片（设计“屏幕与组件”12）：
// - 按钮逐项取 Question.Options（Label 是 i18n 键，颜色按 Category，Default 项为回车默认）；
// - “总是允许/拒绝”之后的 rule_persist 作为第二张卡片出现（列表里就是两条待答项）；
// - 子 agent 来源在标题上标出；
// - 被另一标签先回答（409 answered）显示“已在另一个标签回答”，2 秒后收起；
// - 回合取消、会话关闭或被接管时显示“已取消”；
// - 有待答项时浏览器标签标题前加“●”。

export interface PendingCardsProps {
  sessionId: string;
  items: PendingItem[];
}

type PendingState = NonNullable<PendingItem["state"]>;

interface LocalOverride {
  state?: PendingState;
  error?: string;
  answer?: string;
}

function optionVariant(category: string): "allow" | "reject" | "choice" {
  if (category === "allow_once" || category === "allow_always") return "allow";
  if (category === "reject_once" || category === "reject_always") return "reject";
  return "choice";
}

function formatArgs(args: PendingItem["args"]): string {
  if (args === undefined || args === null) return "";
  if (typeof args === "string") return args;
  try {
    return JSON.stringify(args, null, 2);
  } catch {
    return String(args);
  }
}

export function PendingCards({ sessionId, items }: PendingCardsProps) {
  const [overrides, setOverrides] = useState<Record<string, LocalOverride>>({});
  const [dismissed, setDismissed] = useState<Record<string, boolean>>({});
  const [answering, setAnswering] = useState<Record<string, boolean>>({});
  const timers = useRef(new Map<string, ReturnType<typeof setTimeout>>());

  useEffect(() => {
    const m = timers.current;
    return () => {
      m.forEach((t) => clearTimeout(t));
      m.clear();
    };
  }, []);

  const stateOf = (it: PendingItem): PendingState => overrides[it.qid]?.state ?? it.state ?? "open";

  const scheduleDismiss = (qid: string) => {
    if (timers.current.has(qid)) return;
    const t = setTimeout(() => {
      timers.current.delete(qid);
      setDismissed((prev) => ({ ...prev, [qid]: true }));
    }, 2000);
    timers.current.set(qid, t);
  };

  // 流推送的 other_tab 状态也在 2 秒后收起
  useEffect(() => {
    for (const it of items) {
      if (stateOf(it) === "other_tab" && !dismissed[it.qid]) scheduleDismiss(it.qid);
    }
    // scheduleDismiss 依赖 ref 与 setState，无需列入依赖
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [items, overrides, dismissed]);

  // 有未结束的待答项时，浏览器标签标题前加“●”
  const hasOpen = items.some((it) => {
    if (dismissed[it.qid]) return false;
    if (stateOf(it) !== "open") return false;
    return (it.options?.length ?? 0) > 0;
  });
  useEffect(() => {
    if (!hasOpen) return;
    const base = document.title.replace(/^●\s*/, "");
    document.title = `● ${base}`;
    return () => {
      document.title = base;
    };
  }, [hasOpen]);

  async function answer(item: PendingItem, opt: QuestionOption) {
    if (answering[item.qid]) return;
    setAnswering((prev) => ({ ...prev, [item.qid]: true }));
    try {
      await answerPending(sessionId, item.qid, { reply: opt.reply });
      setOverrides((prev) => ({ ...prev, [item.qid]: { state: "answered", answer: opt.reply } }));
    } catch (e) {
      const err = e as ApiError;
      if (err?.status === 409 && err?.code === "answered") {
        setOverrides((prev) => ({ ...prev, [item.qid]: { state: "other_tab" } }));
      } else {
        setOverrides((prev) => ({
          ...prev,
          [item.qid]: { state: prev[item.qid]?.state ?? item.state ?? "open", answer: prev[item.qid]?.answer, error: errorMessage(err?.code, err?.message) },
        }));
      }
    } finally {
      setAnswering((prev) => ({ ...prev, [item.qid]: false }));
    }
  }

  const visible = items.filter((it) => {
    if (dismissed[it.qid]) return false;
    const st = stateOf(it);
    if (st === "answered") return false;
    // 只带 qid/state 的局部更新若没有对应问题内容则忽略
    if (!it.options || it.options.length === 0) return false;
    return true;
  });
  if (visible.length === 0) return null;

  return (
    <div className="flex flex-col gap-2 px-4 pt-2 max-md:px-3" aria-label={zh.pending.title}>
      {visible.map((item) => {
        const st = stateOf(item);
        const override = overrides[item.qid];
        const kindLabel = zh.pending.kind[item.kind] ?? item.kind;
        const toolLabel = item.tool || kindLabel;
        const argsText = formatArgs(item.args);
        const options = item.options ?? [];
        const interactive = st === "open";
        const onKeyDown = (e: React.KeyboardEvent<HTMLDivElement>) => {
          if (!interactive || e.key !== "Enter" || e.shiftKey) return;
          const tag = (e.target as HTMLElement | null)?.tagName ?? "";
          if (tag === "BUTTON" || tag === "TEXTAREA" || tag === "INPUT" || tag === "SELECT") return;
          const def = options.find((o) => o.default);
          if (!def) return;
          e.preventDefault();
          void answer(item, def);
        };
        return (
          <section
            key={item.qid}
            role="group"
            aria-label={toolLabel}
            tabIndex={interactive ? 0 : -1}
            onKeyDown={onKeyDown}
            data-qid={item.qid}
            data-state={st}
            className={cn(
              "rounded-panel border border-need/50 bg-need-soft/60 px-3 py-2.5 text-[13px] outline-none focus-visible:ring-2 focus-visible:ring-ring",
              !interactive && "opacity-90",
            )}
          >
            <div className="flex flex-wrap items-center gap-2">
              <AlertTriangle className="size-3.5 text-need" />
              <b>{kindLabel}</b>
              <span className="font-mono text-xs text-ink-2">{toolLabel}</span>
              {item.source && <Badge tone="accent">{zh.pending.subAgent(item.source)}</Badge>}
              <span className="ml-auto text-xs text-ink-3">{zh.pending.title}</span>
            </div>
            {interactive ? (
              <>
                {item.prompt && <p className="mt-1.5 whitespace-pre-wrap text-ink-2">{item.prompt}</p>}
                {item.details && <p className="mt-1 whitespace-pre-wrap text-xs text-ink-3">{item.details}</p>}
                {item.diff && (
                  <div className="mt-2">
                    <div className="text-xs text-ink-3">{zh.pending.diff}</div>
                    <pre className="mt-1 max-h-56 overflow-auto rounded-ctl bg-sunken p-2 font-mono text-xs whitespace-pre-wrap">{item.diff}</pre>
                  </div>
                )}
                {argsText && (
                  <div className="mt-2">
                    <div className="text-xs text-ink-3">{zh.pending.args}</div>
                    <pre className="mt-1 max-h-56 overflow-auto rounded-ctl bg-sunken p-2 font-mono text-xs whitespace-pre-wrap">{argsText}</pre>
                  </div>
                )}
                <div className="mt-2.5 flex flex-wrap items-center gap-2">
                  {options.map((opt) => (
                    <Button
                      key={opt.reply || opt.label}
                      size="sm"
                      variant={optionVariant(opt.category)}
                      title={opt.default ? zh.pending.default : undefined}
                      data-default={opt.default ? "true" : undefined}
                      disabled={!!answering[item.qid]}
                      onClick={() => void answer(item, opt)}
                    >
                      {optionLabel(opt.label)}
                    </Button>
                  ))}
                </div>
              </>
            ) : st === "other_tab" ? (
              <p className="mt-1.5 text-ink-2">{zh.pending.answeredOtherTab}</p>
            ) : (
              <p className="mt-1.5 text-ink-2">{zh.pending.cancelled}</p>
            )}
            {override?.error && (
              <p role="alert" className="mt-1.5 text-xs text-fail">
                {override.error}
              </p>
            )}
          </section>
        );
      })}
    </div>
  );
}
