import { useMemo } from "react";
import { useTrace } from "@/api/query";
import type { TraceViewEntry, TraceViewEvent } from "@/api/types";
import { zh } from "@/i18n/zh";
import { fmtTok } from "@/lib/format";
import { clockTime } from "@/lib/time";
import { turnNumbers } from "@/components/conversation-model";

// 上下文视图：旧页面“上下文”标签原样迁移。
// 每回合上下文组成条（分类沿用旧页面）、每次模型调用的输入/缓存/输出柱、回合输入与分段原文可展开。

interface PartDef {
  key: string;
  label: string;
  color: string;
}

export const CONTEXT_PARTS: PartDef[] = [
  { key: "system", label: "系统提示", color: "var(--accent)" },
  { key: "tools", label: "工具定义", color: "var(--read)" },
  { key: "environment", label: "环境", color: "var(--mark)" },
  { key: "rules", label: "规则", color: "var(--shell)" },
  { key: "memory_index", label: "记忆索引", color: "var(--agent)" },
  { key: "skills", label: "skills", color: "var(--model)" },
  { key: "append_prompt", label: "追加提示", color: "var(--need)" },
  { key: "deferred_tools", label: "延迟工具", color: "var(--run)" },
  { key: "handoff", label: "交接摘要", color: "var(--fail)" },
  { key: "history", label: "历史", color: "var(--ink-3)" },
  { key: "hook_context", label: "hook 注入", color: "var(--fail)" },
  { key: "input", label: "本轮输入", color: "var(--ink)" },
];

function num(v: unknown): number {
  if (typeof v === "number" && Number.isFinite(v)) return v;
  return 0;
}

function skillsText(a: Record<string, unknown>): string {
  if (a.skills_total == null) return "";
  return `skills 描述 ${num(a.skills_listed)} · 仅名称 ${num(a.skills_named)} · 预载 ${num(a.skills_preloaded)} / 共 ${num(a.skills_total)}`;
}

function StackBar({ attrs }: { attrs: Record<string, unknown> }) {
  const total = CONTEXT_PARTS.reduce((s, p) => s + num(attrs[p.key]), 0) || 1;
  const title = CONTEXT_PARTS.map((p) => `${p.label} ${fmtTok(num(attrs[p.key]))}`).join("\n");
  return (
    <div className="flex h-3.5 overflow-hidden rounded bg-sunken" role="img" aria-label="上下文组成" title={title}>
      {CONTEXT_PARTS.filter((p) => num(attrs[p.key]) > 0).map((p) => (
        <span key={p.key} title={`${p.label} ${fmtTok(num(attrs[p.key]))}`} style={{ width: `${(num(attrs[p.key]) / total) * 100}%`, background: p.color }} />
      ))}
    </div>
  );
}

interface CompactionRaw {
  context?: Record<string, string>;
  summary?: string;
  reason?: string;
}

function compactionRaw(e: TraceViewEntry): CompactionRaw {
  const raw = (e.raw ?? {}) as Record<string, unknown>;
  return {
    context: (raw.context as Record<string, string> | undefined) ?? undefined,
    summary: typeof raw.summary === "string" ? raw.summary : undefined,
    reason: typeof raw.reason === "string" ? raw.reason : undefined,
  };
}

export function ContextView({ sessionId }: { sessionId: string }) {
  const traceQ = useTrace(sessionId, {});
  const events = traceQ.data?.events ?? [];
  const entries = traceQ.data?.entries ?? [];
  const nums = useMemo(() => turnNumbers(events), [events]);

  const ctxEvents = useMemo(() => events.filter((e) => e.kind === "context"), [events]);
  const models = useMemo(() => events.filter((e) => e.kind === "model" && !(e.attrs ?? {}).purpose), [events]);
  const users = useMemo(() => entries.filter((e) => e.type === "user"), [entries]);
  const compactions = useMemo(() => entries.filter((e) => e.type === "compaction"), [entries]);
  // 旧记录没有 tool_names 时，退回列出本会话调用过的工具（旧页面对照）。
  const usedTools = useMemo(
    () =>
      Array.from(new Set(events.filter((e) => (e.kind === "tool" || e.kind === "denial") && e.name).map((e) => e.name))).sort(),
    [events],
  );
  const maxTok = useMemo(() => Math.max(...models.map((e) => (e.input_tokens ?? 0) + (e.output_tokens ?? 0)), 1), [models]);

  if (traceQ.isLoading) return <p className="p-6 text-sm text-ink-3">{zh.loading}</p>;
  if (traceQ.isError) return <p className="p-6 text-sm text-fail">{(traceQ.error as Error)?.message || zh.errors.internal}</p>;

  const userKind = (e: TraceViewEntry) => (e.notice ? "后台任务通知" : e.steer ? "插话" : "用户输入");

  return (
    <div className="px-6 py-4 max-md:px-3">
      <div className="mb-4 flex flex-wrap gap-x-4 gap-y-1 text-xs text-ink-2">
        {CONTEXT_PARTS.map((p) => (
          <span key={p.key} className="inline-flex items-center gap-1.5">
            <i className="size-2.5 rounded-sm" style={{ background: p.color }} />
            {p.label}
          </span>
        ))}
      </div>

      <section className="mb-5">
        <h3 className="m-0 mb-2 text-[13px] font-semibold">每回合上下文组成（首次请求，字符）</h3>
        {ctxEvents.length === 0 && <p className="text-xs text-ink-3">这个会话没有 context 事件（较早的版本不记录）。</p>}
        <ol className="m-0 grid list-none gap-3 p-0">
          {ctxEvents.map((e, i) => {
            const a = (e.attrs ?? {}) as Record<string, unknown>;
            const head = [`回合 ${nums.get(e.turn_id ?? "") ?? i + 1}`, clockTime(e.start), a.est_tokens != null ? `约 ${fmtTok(num(a.est_tokens))} tokens` : "", `工具 ${num(a.tools_count)} 个`, skillsText(a)]
              .filter(Boolean)
              .join(" · ");
            const names = Array.isArray(a.tool_names) ? (a.tool_names as unknown[]).filter((x): x is string => typeof x === "string") : [];
            const toolsCount = num(a.tools_count) || names.length;
            const toolsHead = `工具定义（${toolsCount} 个${num(a.tools_mcp) ? `，MCP ${num(a.tools_mcp)}` : ""}，${fmtTok(num(a.tools))} 字符）`;
            return (
              <li key={e.id} className="rounded-panel border border-border bg-card p-3">
                <div className="mb-1.5 text-xs text-ink-2">{head}</div>
                <StackBar attrs={a} />
                <div className="mt-2 grid gap-1 text-xs text-ink-2">
                  {CONTEXT_PARTS.filter((p) => num(a[p.key]) > 0).map((p) => (
                    <div key={p.key} className="flex justify-between gap-3">
                      <span>{p.label}</span>
                      <span className="font-mono text-ink-3">{fmtTok(num(a[p.key]))}</span>
                    </div>
                  ))}
                </div>
                {names.length > 0 ? (
                  <details className="mt-2 text-xs text-ink-2">
                    <summary className="cursor-pointer">{toolsHead}</summary>
                    <pre className="mt-1 rounded-ctl border border-border bg-sunken p-2 font-mono whitespace-pre-wrap">{names.join("\n")}</pre>
                  </details>
                ) : toolsCount > 0 ? (
                  <details className="mt-2 text-xs text-ink-2">
                    <summary className="cursor-pointer">{toolsHead}</summary>
                    <p className="mt-1 text-ink-3">没有工具名单（旧记录）；本会话调用过的工具：</p>
                    <pre className="mt-1 rounded-ctl border border-border bg-sunken p-2 font-mono whitespace-pre-wrap">{usedTools.join("\n") || "（没有调用工具）"}</pre>
                  </details>
                ) : null}
              </li>
            );
          })}
        </ol>
      </section>

      <section className="mb-5">
        <h3 className="m-0 mb-2 text-[13px] font-semibold">每次模型调用的输入（深色 = 命中缓存）与输出</h3>
        <ol className="m-0 grid list-none gap-1.5 p-0">
          {models.map((e, i) => {
            const inTok = e.input_tokens ?? 0;
            const cache = Math.min(e.cache_read_tokens ?? 0, inTok);
            const out = e.output_tokens ?? 0;
            const total = inTok + out;
            return (
              <li key={e.id} className="grid grid-cols-[90px_minmax(0,1fr)_170px] items-center gap-2 text-xs max-md:grid-cols-1" title={`in ${fmtTok(inTok)} 缓存 ${fmtTok(cache)} out ${fmtTok(out)}`}>
                <span className="font-mono text-ink-3">#{i + 1} {e.name}</span>
                <div className="flex h-2.5 overflow-hidden rounded-sm bg-sunken" style={{ width: `${(total / maxTok) * 100}%` }}>
                  <i style={{ flex: cache, background: "var(--run)" }} />
                  <i style={{ flex: Math.max(inTok - cache, 0), background: "var(--read)" }} />
                  <i style={{ flex: out, background: "var(--shell)" }} />
                </div>
                <span className="font-mono text-ink-3">入 {fmtTok(inTok)} · 缓存 {fmtTok(cache)} · 出 {fmtTok(out)}</span>
              </li>
            );
          })}
        </ol>
        <div className="mt-1.5 flex gap-4 text-xs text-ink-2">
          <span className="inline-flex items-center gap-1.5"><i className="size-2.5 rounded-sm" style={{ background: "var(--run)" }} />缓存命中</span>
          <span className="inline-flex items-center gap-1.5"><i className="size-2.5 rounded-sm" style={{ background: "var(--read)" }} />未命中输入</span>
          <span className="inline-flex items-center gap-1.5"><i className="size-2.5 rounded-sm" style={{ background: "var(--shell)" }} />输出</span>
        </div>
      </section>

      {users.length > 0 && (
        <section className="mb-5">
          <h3 className="m-0 mb-2 text-[13px] font-semibold">各回合的 user entry（人的输入与注入）</h3>
          <ol className="m-0 grid list-none gap-1.5 p-0">
            {users.map((e) => {
              const turnNo = e.turn_id ? nums.get(e.turn_id) : undefined;
              const head = [turnNo ? `回合 ${turnNo}` : "回合 -", clockTime(e.time), userKind(e)].join(" · ");
              return (
                <li key={e.seq} className="rounded-ctl border border-border bg-card p-2">
                  <details open={!e.notice}>
                    <summary className={e.notice ? "cursor-pointer text-xs text-ink-3" : "cursor-pointer text-xs text-ink-2"}>
                      {head}（{fmtTok((e.content ?? "").length)} 字符）
                    </summary>
                    <pre className="mt-1 rounded-ctl border border-border bg-sunken p-2 font-mono text-xs whitespace-pre-wrap text-ink-2">{e.content || "（空）"}</pre>
                  </details>
                </li>
              );
            })}
          </ol>
        </section>
      )}

      {compactions.length > 0 && (
        <section>
          <h3 className="m-0 mb-2 text-[13px] font-semibold">分段上下文原文</h3>
          <ol className="m-0 grid list-none gap-1.5 p-0">
            {compactions.map((e) => {
              const raw = compactionRaw(e);
              return (
                <li key={e.seq} className="rounded-ctl border border-border bg-card p-2">
                  <div className="text-xs text-ink-3">{clockTime(e.time)}{raw.reason ? ` · ${raw.reason}` : ""}</div>
                  {raw.context &&
                    CONTEXT_PARTS.filter((p) => typeof raw.context?.[p.key] === "string" && raw.context[p.key]).map((p) => (
                      <details key={p.key} className="mt-1 text-xs text-ink-2">
                        <summary className="cursor-pointer">
                          {p.label}（{fmtTok((raw.context?.[p.key] ?? "").length)} 字符）
                        </summary>
                        <pre className="mt-1 rounded-ctl border border-border bg-sunken p-2 font-mono whitespace-pre-wrap">{raw.context?.[p.key]}</pre>
                      </details>
                    ))}
                  {raw.summary && (
                    <details className="mt-1 text-xs text-ink-2">
                      <summary className="cursor-pointer">交接摘要（{fmtTok(raw.summary.length)} 字符）</summary>
                      <pre className="mt-1 rounded-ctl border border-border bg-sunken p-2 font-mono whitespace-pre-wrap">{raw.summary}</pre>
                    </details>
                  )}
                </li>
              );
            })}
          </ol>
        </section>
      )}
    </div>
  );
}

/** 供测试复用：提取上下文事件里的分类值。 */
export function contextAttrSum(attrs: Record<string, unknown>, key: string): number {
  return num(attrs[key]);
}

export type { TraceViewEvent };
