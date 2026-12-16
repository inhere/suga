import { useEffect, useMemo, useState } from "react";
import { useQueryClient } from "@tanstack/react-query";
import {
  Ban,
  Bot,
  Brain,
  ChevronDown,
  ChevronRight,
  CircleDot,
  Clock,
  Cog,
  Cpu,
  Database,
  Hourglass,
  MessageSquareShare,
  Scissors,
  Webhook,
  Wrench,
} from "lucide-react";
import { getTimeline, queryKeys, useTimeline } from "@/api/query";
import type { TraceTimelineKind, TraceTimelineRow } from "@/api/types";
import { zh, turnSourceLabel } from "@/i18n/zh";
import { fmtCost, fmtMs } from "@/lib/format";
import { timeMs } from "@/lib/time";
import { cn } from "@/lib/utils";
import { selectEvent, useUi } from "@/layout/ui-store";
import { sessionHash } from "@/layout/nav";
import { Badge } from "@/components/ui/badge";
import { Input } from "@/components/ui/input";

// 时间线视图：摘要、行类型多选、只看错误/重试/慢/等待、文本搜索、子 agent 展开、?ev= 定位。
// 行与摘要由 /timeline 返回（personal.TraceTimelineRows/Summarize）。

const KINDS: TraceTimelineKind[] = [
  "turn",
  "model",
  "tool",
  "denial",
  "agent",
  "task",
  "context",
  "schedule",
  "hook",
  "steer",
  "local_command",
  "guard",
  "session",
  "approval_rule",
  "memory",
  "other",
];

export const typeStyle: Record<string, { Icon: typeof Cog; text: string; bar: string }> = {
  turn: { Icon: CircleDot, text: "text-accent", bar: "bg-accent/30" },
  model: { Icon: Cpu, text: "text-k-model", bar: "bg-k-model" },
  tool: { Icon: Wrench, text: "text-k-read", bar: "bg-k-read" },
  denial: { Icon: Ban, text: "text-fail", bar: "bg-fail" },
  agent: { Icon: Bot, text: "text-k-agent", bar: "bg-k-agent" },
  task: { Icon: Clock, text: "text-k-shell", bar: "bg-k-shell" },
  context: { Icon: Scissors, text: "text-k-mark", bar: "bg-k-mark" },
  schedule: { Icon: Brain, text: "text-k-mark", bar: "bg-k-mark" },
  hook: { Icon: Webhook, text: "text-k-mark", bar: "bg-k-mark" },
  steer: { Icon: MessageSquareShare, text: "text-accent", bar: "bg-accent" },
  local_command: { Icon: Cog, text: "text-k-mark", bar: "bg-k-mark" },
  guard: { Icon: Cog, text: "text-k-mark", bar: "bg-k-mark" },
  session: { Icon: Cog, text: "text-k-mark", bar: "bg-k-mark" },
  approval_rule: { Icon: Hourglass, text: "text-need", bar: "bg-need" },
  memory: { Icon: Database, text: "text-k-write", bar: "bg-k-write" },
  other: { Icon: Cog, text: "text-k-mark", bar: "bg-k-mark" },
};

function kindLabel(kind: string): string {
  return (zh.timeline.kind as Record<string, string>)[kind] ?? kind;
}

function Toggle({ on, onClick, children }: { on: boolean; onClick: () => void; children: React.ReactNode }) {
  return (
    <button
      type="button"
      aria-pressed={on}
      onClick={onClick}
      className={cn(
        "rounded-full border px-2.5 py-0.5 text-xs",
        on ? "border-transparent bg-accent-soft text-foreground" : "border-border text-ink-2 hover:text-foreground",
      )}
    >
      {children}
    </button>
  );
}

export function rowKey(row: TraceTimelineRow, idx: number, prefix = ""): string {
  if (row.event_id) return `${prefix}${row.event_id}`;
  return `${prefix}row-${row.turn_id || "x"}-${idx}`;
}

export interface JumpTarget {
  key: string;
  eventId: number;
}

/**
 * 后台任务与启动它的调用（attrs.task_id）双向关联表，对应旧页面 traceweb.html 的 tasks/starters：
 * taskByName 由 task 事件名（即任务 id）找任务行，launcherByTaskId 由 task_id 找启动行。
 * 同一个 task_id 有多条启动事件时取最后一条，与旧页面一致。
 */
export function taskJumpMaps(rows: TraceTimelineRow[]): {
  taskByName: Map<string, JumpTarget>;
  launcherByTaskId: Map<string, JumpTarget>;
} {
  const taskByName = new Map<string, JumpTarget>();
  const launcherByTaskId = new Map<string, JumpTarget>();
  rows.forEach((r, idx) => {
    if (r.event_kind !== "task" || !r.name) return;
    taskByName.set(r.name, { key: rowKey(r, idx), eventId: r.event_id });
  });
  rows.forEach((r, idx) => {
    const tid = r.attrs?.task_id;
    if (typeof tid === "string" && tid) launcherByTaskId.set(tid, { key: rowKey(r, idx), eventId: r.event_id });
  });
  return { taskByName, launcherByTaskId };
}

/** 同一视图内跳到目标行：选中目标事件（打开检查器）并滚动到该行。 */
function JumpLink({ sessionId, target, label }: { sessionId: string; target: JumpTarget; label: string }) {
  return (
    <a
      href={sessionHash(sessionId, "timeline", { ev: String(target.eventId) })}
      onClick={(e) => {
        e.preventDefault();
        e.stopPropagation();
        selectEvent(sessionId, target.key);
        document.getElementById(`row-${target.key}`)?.scrollIntoView?.({ block: "center" });
      }}
      className="shrink-0 text-xs text-accent hover:underline"
    >
      {label}
    </a>
  );
}

/** 子会话 id 可能在 attrs 的不同键里；没有则返回 undefined（不能展开）。 */
export function childSessionOf(row: TraceTimelineRow): string | undefined {
  const a = row.attrs ?? {};
  for (const k of ["child_session_id", "agent_session_id", "session_id", "child"]) {
    const v = a[k];
    if (typeof v === "string" && v) return v;
  }
  return undefined;
}

function rowDetail(row: TraceTimelineRow): string {
  const a = row.attrs ?? {};
  const bits: string[] = [];
  if (row.error) bits.push(row.error);
  if (typeof a.arg === "string" && a.arg) bits.push(a.arg);
  if (typeof a.command === "string" && a.command) bits.push(a.command);
  if (a.exit_code !== undefined) bits.push(`exit=${a.exit_code}`);
  if (row.wait_ms) bits.push(zh.conversation.approvalWait(fmtMs(row.wait_ms)));
  return bits.join(" · ");
}

export function Timeline({ sessionId, ev }: { sessionId: string; ev?: string }) {
  const qc = useQueryClient();
  const timelineQ = useTimeline(sessionId, false);
  const selected = useUi((s) => s.selected);
  const [types, setTypes] = useState<Set<string>>(new Set());
  const [flags, setFlags] = useState({ err: false, retry: false, slow: false, wait: false });
  const [q, setQ] = useState("");
  const [expanded, setExpanded] = useState<Record<string, boolean>>({});
  const [children, setChildren] = useState<Record<string, TraceTimelineRow[]>>({});

  const base = timelineQ.data?.rows ?? [];
  const summary = timelineQ.data?.summary;
  const jumpMaps = useMemo(() => taskJumpMaps(base), [base]);

  // ?ev= 定位：选中并在检查器里打开（只做一次，避免重复触发）
  useEffect(() => {
    if (!ev) return;
    selectEvent(sessionId, ev);
    const el = document.getElementById(`row-${ev}`);
    el?.scrollIntoView?.({ block: "center" });
  }, [ev, sessionId, base.length]);

  const loadChild = async (row: TraceTimelineRow, key: string) => {
    const toggled = !expanded[key];
    setExpanded({ ...expanded, [key]: toggled });
    if (!toggled || children[key]) return;
    const childId = childSessionOf(row);
    if (!childId) return;
    try {
      const data = await qc.fetchQuery({
        queryKey: queryKeys.timeline(childId, false),
        queryFn: () => getTimeline(childId, false),
      });
      setChildren((c) => ({ ...c, [key]: data.rows }));
    } catch {
      setChildren((c) => ({ ...c, [key]: [] }));
    }
  };

  const matches = useMemo(() => {
    const needle = q.trim().toLowerCase();
    return (r: TraceTimelineRow): boolean => {
      if (types.size && !types.has(r.kind)) return false;
      const isErr = !!r.issue || r.status === "error";
      if (flags.err && !isErr) return false;
      if (flags.retry && !r.retry) return false;
      if (flags.slow && r.duration_ms < 2000) return false;
      if (flags.wait && !((r.wait_ms ?? 0) > 0)) return false;
      if (!needle) return true;
      const hay = `${r.name} ${r.event_kind} ${r.error ?? ""} ${r.source ?? ""} ${rowDetail(r)} ${JSON.stringify(r.attrs ?? {})}`.toLowerCase();
      return hay.includes(needle);
    };
  }, [types, flags, q]);

  const shown = useMemo(() => {
    const out: { row: TraceTimelineRow; key: string; depth: number }[] = [];
    base.forEach((r, idx) => {
      if (!matches(r)) return;
      const key = rowKey(r, idx);
      out.push({ row: r, key, depth: 0 });
      if (r.kind === "agent" && expanded[key]) {
        for (const [ci, cr] of (children[key] ?? []).entries()) {
          if (!matches(cr)) continue;
          out.push({ row: cr, key: rowKey(cr, ci, `${key}:`), depth: 1 });
        }
      }
    });
    return out;
  }, [base, children, expanded, matches]);

  const span = useMemo(() => {
    const starts = base.map((r) => timeMs(r.started_at)).filter((t) => t > 0);
    if (starts.length === 0) return { t0: 0, span: 1 };
    const t0 = Math.min(...starts);
    const end = Math.max(...base.map((r) => timeMs(r.started_at) + r.duration_ms + (r.wait_ms ?? 0)));
    return { t0, span: Math.max(end - t0, 1) };
  }, [base]);

  if (timelineQ.isLoading) return <p className="p-6 text-sm text-ink-3">{zh.loading}</p>;
  if (timelineQ.isError) return <p className="p-6 text-sm text-fail">{(timelineQ.error as Error)?.message || zh.errors.internal}</p>;

  const Cell = ({ l, v, link }: { l: string; v: React.ReactNode; link?: boolean }) => (
    <div className="min-w-24 rounded-ctl border border-border bg-card px-3 py-1.5">
      <div className="text-xs text-ink-3">{l}</div>
      <div className="font-mono text-[13px]">
        {link ? (
          <a href={sessionHash(sessionId, "issues")} className="text-fail hover:underline">
            {v}
          </a>
        ) : (
          v
        )}
      </div>
    </div>
  );

  const slowest = summary?.slowest_tool ? `${summary.slowest_tool} ${fmtMs(summary.slowest_tool_ms)}` : "—";

  return (
    <div className="px-6 py-4 max-md:px-3">
      <div className="mb-3 flex flex-wrap gap-2">
        <Cell l={zh.timeline.summary.turns} v={summary?.turns ?? 0} />
        <Cell l={zh.timeline.summary.modelCalls} v={summary?.model_calls ?? 0} />
        <Cell l={zh.timeline.summary.toolCalls} v={summary?.tool_calls ?? 0} />
        <Cell l={zh.timeline.summary.approvalWait} v={fmtMs(summary?.approval_wait_ms ?? 0)} />
        <Cell l={zh.timeline.summary.toolErrors} v={summary?.tool_errors ?? 0} link={(summary?.tool_errors ?? 0) > 0} />
        <Cell
          l={zh.timeline.summary.modelErrorsRetries}
          v={`${summary?.model_errors ?? 0} / ${summary?.retries ?? 0}`}
          link={(summary?.model_errors ?? 0) + (summary?.retries ?? 0) > 0}
        />
        <Cell l={zh.timeline.summary.slowestTool} v={slowest} />
        <Cell l={zh.timeline.summary.cost} v={fmtCost(summary?.cost_usd ?? 0)} />
      </div>
      <div className="mb-2 flex flex-wrap items-center gap-1.5" role="group" aria-label={zh.timeline.filterTypes}>
        {KINDS.map((t) => (
          <Toggle
            key={t}
            on={types.has(t)}
            onClick={() => {
              const n = new Set(types);
              if (n.has(t)) n.delete(t);
              else n.add(t);
              setTypes(n);
            }}
          >
            {kindLabel(t)}
          </Toggle>
        ))}
      </div>
      <div className="mb-3 flex flex-wrap items-center gap-1.5">
        <Toggle on={flags.err} onClick={() => setFlags({ ...flags, err: !flags.err })}>
          {zh.timeline.onlyErrors}
        </Toggle>
        <Toggle on={flags.retry} onClick={() => setFlags({ ...flags, retry: !flags.retry })}>
          {zh.timeline.onlyRetries}
        </Toggle>
        <Toggle on={flags.slow} onClick={() => setFlags({ ...flags, slow: !flags.slow })}>
          {zh.timeline.onlySlow}
        </Toggle>
        <Toggle on={flags.wait} onClick={() => setFlags({ ...flags, wait: !flags.wait })}>
          {zh.timeline.onlyWait}
        </Toggle>
        <Input
          aria-label={zh.timeline.search}
          placeholder={zh.timeline.searchPlaceholder}
          value={q}
          onChange={(e) => setQ(e.target.value)}
          className="ml-auto max-w-56"
        />
      </div>
      <ol className="m-0 list-none p-0" aria-label={zh.timeline.listAria}>
        {shown.map(({ row: r, key, depth }) => {
          const style = typeStyle[r.kind] ?? typeStyle.other;
          const { Icon, text, bar } = style;
          const err = r.issue || r.status === "error";
          const isSel = selected?.sessionId === sessionId && selected.id === key;
          const start = timeMs(r.started_at) - span.t0;
          const wait = r.wait_ms ?? 0;
          const left = Math.min(Math.max((start - wait) / span.span, 0) * 100, 99.4);
          const width = Math.min(Math.max(((r.duration_ms + wait) / span.span) * 100, 0.6), 100 - left);
          const waitPct = wait > 0 && wait + r.duration_ms > 0 ? (wait / (wait + r.duration_ms)) * 100 : 0;
          const childId = r.kind === "agent" ? childSessionOf(r) : undefined;
          // 后台任务行 -> 启动它的 shell_exec；带 task_id 的启动行 -> 对应的后台任务行。
          const launcher = r.event_kind === "task" ? jumpMaps.launcherByTaskId.get(r.name) : undefined;
          const taskId = typeof r.attrs?.task_id === "string" ? (r.attrs.task_id as string) : "";
          const task = taskId ? jumpMaps.taskByName.get(taskId) : undefined;
          const stateWord = err ? zh.timeline.error : r.retry ? zh.timeline.retry : zh.conversation.statusOk;
          return (
            <li
              key={`${key}-${depth}`}
              id={`row-${key}`}
              aria-label={zh.timeline.rowAria(r.turn_id ? String(r.turn_id) : "-", kindLabel(r.kind), r.name, stateWord, fmtMs(r.duration_ms))}
              className={cn(
                "grid grid-cols-[minmax(150px,260px)_minmax(0,1fr)] items-center gap-3 rounded-ctl border border-transparent px-2 py-1 hover:bg-card max-md:grid-cols-1",
                err && "border-l-2 border-l-fail bg-fail-soft/30",
                r.retry && !err && "border-l-2 border-l-need bg-need-soft/40",
                isSel && "!border-accent/40 !bg-accent-soft",
              )}
            >
              <div className="flex min-w-0 items-center gap-2" style={{ paddingLeft: depth * 18 }}>
                {childId ? (
                  <button
                    type="button"
                    aria-label={expanded[key] ? zh.timeline.collapseChild : zh.timeline.expandChild}
                    aria-expanded={!!expanded[key]}
                    onClick={() => void loadChild(r, key)}
                    className="text-ink-3 hover:text-foreground"
                  >
                    {expanded[key] ? <ChevronDown className="size-3.5" /> : <ChevronRight className="size-3.5" />}
                  </button>
                ) : (
                  <span className="w-3.5" />
                )}
                <button type="button" onClick={() => selectEvent(sessionId, key)} className="flex min-w-0 flex-1 items-center gap-2 text-left">
                  <Icon className={cn("size-3.5 shrink-0", text)} />
                  <span className="min-w-0 flex-1 truncate text-[13px]">{r.name || r.event_kind}</span>
                  {r.source && r.kind === "turn" && <Badge tone="muted">{turnSourceLabel(r.source)}</Badge>}
                  {r.wait_ms ? <Badge tone="need">{zh.conversation.approvalWait(fmtMs(r.wait_ms))}</Badge> : null}
                  {err && <Badge tone="fail">{zh.timeline.error}</Badge>}
                  {r.retry && <Badge tone="need">{zh.timeline.retry}</Badge>}
                </button>
                {launcher && <JumpLink sessionId={sessionId} target={launcher} label={zh.conversation.jumpLauncher} />}
                {task && <JumpLink sessionId={sessionId} target={task} label={zh.inspector.jumpTask} />}
              </div>
              <div className="relative h-4" aria-hidden="true">
                <div className="absolute inset-y-[7px] right-0 left-0 bg-border/50" />
                <div
                  className={cn("absolute top-[3px] h-2.5 rounded-sm", err ? "bg-fail" : bar, r.kind === "turn" && "opacity-50")}
                  style={{ left: `${left}%`, width: `${width}%` }}
                >
                  {waitPct > 0 && <span className="absolute inset-y-0 left-0 rounded-l-sm bg-need" style={{ width: `${waitPct}%` }} />}
                  {r.ttft_ms ? <span className="absolute inset-y-0 right-0 rounded-r-sm bg-background/35" style={{ width: `${Math.min(100, ((r.duration_ms - (r.ttft_ms ?? 0)) / Math.max(r.duration_ms, 1)) * 100)}%` }} /> : null}
                </div>
                <span className="absolute top-0 font-mono text-[11px] text-ink-3" style={{ left: `min(${left + width}%, calc(100% - 44px))`, paddingLeft: 4 }}>
                  {fmtMs(r.duration_ms)}
                </span>
              </div>
            </li>
          );
        })}
        {shown.length === 0 && <li className="py-10 text-center text-ink-3">{zh.timeline.emptyFiltered}</li>}
      </ol>
    </div>
  );
}
