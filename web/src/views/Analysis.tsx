import { useMemo } from "react";
import { useTrace } from "@/api/query";
import type { CountItem, TraceAnalysis, TraceViewEvent } from "@/api/types";
import { zh } from "@/i18n/zh";
import { fmtCost, fmtMs, fmtTok } from "@/lib/format";
import { cn } from "@/lib/utils";

// 分析视图：完整列出 TraceAnalysis 的全部字段，分组为回合、模型、工具、等待、子 agent、费用。
// 工具一组把工具调用数与失败数（tool_errors）并排显示失败率；失败数非 0 标红。
// 模型一组单列失败尝试（failed_attempts）、重试次数与等待；说明口径与问题数不同，不声称两者相等。

function Group({ title, rows, note, className }: { title: string; rows: [string, React.ReactNode][]; note?: string; className?: string }) {
  return (
    <section className={cn("rounded-panel border border-border bg-card p-3.5", className)}>
      <h3 className="m-0 mb-2 text-[13px] font-semibold">{title}</h3>
      <dl className="m-0 grid grid-cols-[1fr_auto] gap-x-4 gap-y-1 text-[13px]">
        {rows.map(([k, v]) => (
          <div key={k} className="contents">
            <dt className="text-ink-2">{k}</dt>
            <dd className="m-0 text-right font-mono break-all">{v ?? "—"}</dd>
          </div>
        ))}
      </dl>
      {note && <p className="mt-2 text-xs text-ink-3">{note}</p>}
    </section>
  );
}

function listText(items: CountItem[] | undefined): string {
  if (!items || items.length === 0) return "—";
  return items.map((x) => `${x.name} ${x.count}`).join(" · ");
}

function mapText(m: Record<string, number> | undefined): string {
  if (!m || Object.keys(m).length === 0) return "—";
  return Object.entries(m)
    .map(([k, v]) => `${k} ${v}`)
    .join(" · ");
}

function jsonText(v: unknown): string {
  if (v === undefined || v === null) return "—";
  try {
    return JSON.stringify(v);
  } catch {
    return String(v);
  }
}

function totalCost(events: TraceViewEvent[]): number {
  let cost = 0;
  for (const e of events) {
    if (e.kind !== "model") continue;
    const c = (e.attrs ?? {}).cost_usd;
    if (typeof c === "number") cost += c;
  }
  return cost;
}

export function AnalysisView({ sessionId }: { sessionId: string }) {
  const traceQ = useTrace(sessionId, {});
  const a: TraceAnalysis | undefined = traceQ.data?.analysis;
  const events = traceQ.data?.events ?? [];
  const cost = useMemo(() => totalCost(events), [events]);

  if (traceQ.isLoading) return <p className="p-6 text-sm text-ink-3">{zh.loading}</p>;
  if (traceQ.isError) return <p className="p-6 text-sm text-fail">{(traceQ.error as Error)?.message || zh.errors.internal}</p>;
  if (!a) return <p className="p-6 text-sm text-ink-3">{zh.emptyNoSessions}</p>;

  const toolNames = Array.from(new Set([...Object.keys(a.tools ?? {}), ...Object.keys(a.tool_errors ?? {})]));
  const tools = toolNames
    .map((name) => ({
      name,
      calls: a.tools?.[name] ?? 0,
      fails: a.tool_errors?.[name] ?? 0,
    }))
    .sort((x, y) => y.calls - x.calls || y.fails - x.fails);

  return (
    <div className="grid gap-3 px-6 py-4 max-md:px-3 lg:grid-cols-2">
      <Group
        title="回合"
        rows={[
          ["模型调用", a.model_calls],
          ["工具调用", a.tool_calls],
          ["并行步", a.parallel_steps],
          ["单步最多调用", a.max_calls_per_step],
          ["压缩次数", a.compactions],
          ["折叠次数", a.folds],
          ["溢出", a.spills],
          ["最小化", a.minimized],
        ]}
      />
      <Group
        title="模型"
        rows={[
          ["输入 token", fmtTok(a.input_tokens)],
          ["缓存读 token", fmtTok(a.cache_read_tokens)],
          ["输出 token", fmtTok(a.output_tokens)],
          ["模型耗时", fmtMs(a.model_ms)],
          ["思考字符", a.reasoning_chars],
          ["正文字符", a.text_chars],
          ["失败尝试", <span key="f" className={a.failed_attempts ? "text-fail" : ""}>{a.failed_attempts ?? 0}</span>],
          ["重试次数", <span key="r" className={a.retries ? "text-need" : ""}>{a.retries}</span>],
          ["重试等待", fmtMs(a.retry_wait_ms)],
          ["未命中输入 token", fmtTok(a.uncached_input_tokens)],
          ["未命中（新）", fmtTok(a.uncached_fresh)],
          ["未命中（提供方）", fmtTok(a.uncached_provider)],
          ["未命中重建", mapText(a.uncached_rebuilt)],
          ["前缀断裂", mapText(a.prefix_breaks)],
          ["前缀复用 token", fmtTok(a.prefix_reused_tokens)],
          ["前缀复用读 token", fmtTok(a.prefix_reuse_read_tokens)],
          ["前缀复用率", `${(a.prefix_reuse_rate * 100).toFixed(1)}%`],
          ["缓存桶", jsonText(a.cache_buckets)],
          ["稳态低命中", jsonText(a.steady_low_hit)],
        ]}
        note="失败尝试包含“没有报告用量”的尝试，与问题数的口径不同，不声称两者相等。"
      />
      <Group
        title="工具"
        rows={[
          ["工具耗时", fmtMs(a.tool_ms)],
          ["shell 运行", a.shell_runs],
          ["shell 失败", <span key="sf" className={a.shell_failures ? "text-fail" : ""}>{a.shell_failures}</span>],
          ["shell 有 stderr 但退出 0", a.shell_stderr_exit0],
          ["重复读取", listText(a.rereads)],
          ["写后读取", a.reads_after_write],
          ["每文件编辑", listText(a.edits_per_file)],
          ["重复命令", listText(a.repeated_commands)],
          ["测试运行", a.test_runs],
          ["通过后再运行", a.test_runs_after_pass],
          ["探索步", a.explore_steps],
          ["写到通过所需步", a.write_to_green_steps],
          ["通过后步数", a.after_green_steps],
          ["编辑步", a.edit_steps],
          ["单次编辑步", a.single_edit_steps],
        ]}
        note="工具失败数（tool_errors）含被拒绝的调用，与问题数口径不同，不声称两者相等。"
      />
      <Group
        title="等待"
        rows={[
          ["后台任务", a.background_tasks],
          ["后台耗时", fmtMs(a.background_ms)],
          ["观测任务", a.watch_tasks],
          ["观测运行", a.watch_runs],
          ["观测变化", a.watch_changes],
          ["Stop hook", a.stop_hooks],
          ["后台重叠", fmtMs(a.background_overlap_ms)],
          ["任务等待次数", a.task_waits],
          ["任务等待耗时", fmtMs(a.task_wait_ms)],
          ["立即等待", a.immediate_waits],
          ["最慢调用", (a.slowest ?? []).length ? (a.slowest ?? []).map((s) => `#${s.step} ${fmtMs(s.duration_ms)} / out ${fmtTok(s.output_tokens)} / ${s.tool_calls} 工具`).join("；") : "—"],
        ]}
      />
      <Group
        title="子 agent"
        rows={[
          ["子 agent 调用", a.agent_calls],
          ["子 agent 步数", a.agent_steps],
          ["子 agent 工具调用", a.agent_tool_calls],
          ["子 agent 输入 token", fmtTok(a.agent_input_tokens)],
          ["子 agent 缓存读", fmtTok(a.agent_cache_read_tokens)],
          ["子 agent 输出 token", fmtTok(a.agent_output_tokens)],
          ["子 agent 费用", fmtCost(a.agent_cost_usd)],
          ["子 agent 耗时", fmtMs(a.agent_ms)],
          ["子 agent 停止原因", mapText(a.agent_stops)],
        ]}
      />
      <Group title="费用" rows={[["总费用", fmtCost(cost)], ["子 agent 费用", fmtCost(a.agent_cost_usd)], ["口径", "model 事件 attrs.cost_usd"]]} />
      <Group
        title="分段上下文（segment_sections）"
        className="lg:col-span-2"
        rows={(a.segment_sections ?? []).length ? (a.segment_sections ?? []).map((s) => [`分段 ${s.segment}${s.reason ? ` · ${s.reason}` : ""}`, `${fmtTok(s.bytes)}${s.sections?.length ? ` · ${s.sections.map((x) => `${x.name} ${fmtTok(x.bytes)}`).join(", ")}` : ""}${s.changed?.length ? ` · 变更：${s.changed.join(", ")}` : ""}`]) : [["分段", "—"]]}
      />
      <section className="rounded-panel border border-border bg-card p-3.5 lg:col-span-2">
        <h3 className="m-0 mb-2 text-[13px] font-semibold">工具调用与失败率</h3>
        {tools.length === 0 ? (
          <p className="text-xs text-ink-3">没有工具调用记录。</p>
        ) : (
          <table className="w-full text-[13px]">
            <thead>
              <tr className="text-left text-xs text-ink-3">
                <th className="py-1 font-normal">工具</th>
                <th className="text-right font-normal">调用数</th>
                <th className="text-right font-normal">失败数</th>
                <th className="text-right font-normal">失败率</th>
              </tr>
            </thead>
            <tbody>
              {tools.map((t) => (
                <tr key={t.name} className="border-t border-border">
                  <td className="py-1 font-mono text-xs">{t.name}</td>
                  <td className="text-right font-mono">{t.calls}</td>
                  <td className={cn("text-right font-mono", t.fails > 0 && "text-fail")}>{t.fails}</td>
                  <td className={cn("text-right font-mono", t.fails > 0 && "text-fail")}>{t.calls > 0 ? `${Math.round((t.fails / t.calls) * 100)}%` : "—"}</td>
                </tr>
              ))}
            </tbody>
          </table>
        )}
      </section>
    </div>
  );
}

export type { TraceAnalysis };
