import { useEffect, useMemo, useState } from "react";
import { Link, useSearch } from "@tanstack/react-router";
import { Ban, Bot, Brain, ChevronDown, ChevronRight, CircleDot, Clock, Cog, Cpu, Database, Hourglass, MessageSquareShare, Scissors, Webhook, Wrench } from "lucide-react";
import type { Session } from "@/types";
import { buildRows, rowTypeLabel, totalDur, type RowType, type TRow } from "@/derive";
import { getSession } from "@/data/mock";
import { srcLabel } from "@/i18n";
import { fmtCost, fmtMs } from "@/lib/format";
import { cn } from "@/lib/utils";
import { setState, useStore } from "@/store";
import { Badge } from "@/components/ui/badge";
import { Input } from "@/components/ui/input";
import type { TurnSrc } from "@/types";

// 行类型的固定图标与颜色
export const typeStyle: Record<RowType, { Icon: typeof Cog; text: string; bar: string }> = {
  turn: { Icon: CircleDot, text: "text-accent", bar: "bg-accent/30" },
  model: { Icon: Cpu, text: "text-k-model", bar: "bg-k-model" },
  tool: { Icon: Wrench, text: "text-k-read", bar: "bg-k-read" },
  approval: { Icon: Hourglass, text: "text-need", bar: "bg-need" },
  denial: { Icon: Ban, text: "text-fail", bar: "bg-fail" },
  agent: { Icon: Bot, text: "text-k-agent", bar: "bg-k-agent" },
  task: { Icon: Clock, text: "text-k-shell", bar: "bg-k-shell" },
  context: { Icon: Scissors, text: "text-k-mark", bar: "bg-k-mark" },
  schedule: { Icon: Brain, text: "text-k-mark", bar: "bg-k-mark" },
  hook: { Icon: Webhook, text: "text-k-mark", bar: "bg-k-mark" },
  inject: { Icon: MessageSquareShare, text: "text-accent", bar: "bg-accent" },
  memory: { Icon: Database, text: "text-k-write", bar: "bg-k-write" },
  other: { Icon: Cog, text: "text-k-mark", bar: "bg-k-mark" },
};

function Toggle({ on, set, children }: { on: boolean; set: () => void; children: React.ReactNode }) {
  return <button type="button" aria-pressed={on} onClick={set} className={cn("rounded-full border px-2.5 py-0.5 text-xs", on ? "border-transparent bg-accent-soft text-foreground" : "border-border text-ink-2 hover:text-foreground")}>{children}</button>;
}

export function Timeline({ session }: { session: Session }) {
  const sid = session.meta.id;
  const { ev } = useSearch({ strict: false }) as { ev?: string };
  const sel = useStore((s) => s.selected);
  const [types, setTypes] = useState<Set<RowType>>(new Set());
  const [flags, setFlags] = useState({ err: false, retry: false, slow: false, wait: false });
  const [q, setQ] = useState("");
  const [open, setOpen] = useState<Record<string, boolean>>({});
  const base = useMemo(() => buildRows(session), [session]);
  const total = totalDur(session);

  // 展开的子 agent 行内嵌子会话事件（缩进一级）
  const rows = useMemo(() => {
    const out: TRow[] = [];
    for (const r of base) {
      out.push(r);
      if (r.type === "agent" && r.child && open[r.id]) {
        const c = getSession(r.child);
        if (c) out.push(...buildRows(c, 1, r.start, `${r.child}:`).filter((x) => x.type !== "turn"));
      }
    }
    return out;
  }, [base, open]);

  const shown = rows.filter((r) => {
    if (types.size && !types.has(r.type)) return false;
    if (flags.err && r.status !== "error") return false;
    if (flags.retry && !r.retry) return false;
    if (flags.slow && r.dur < 2000) return false;
    if (flags.wait && r.type !== "approval") return false;
    const s = q.trim().toLowerCase();
    return !s || r.name.toLowerCase().includes(s) || r.detail.toLowerCase().includes(s);
  });

  // 从问题视图跳来：?ev= 定位并打开检查器
  useEffect(() => {
    if (!ev) return;
    setState({ selected: { sid, id: ev } });
    document.getElementById(`row-${ev}`)?.scrollIntoView({ block: "center" });
  }, [ev, sid]);

  const a = useMemo(() => {
    const m = base.filter((r) => r.type === "model"), t = base.filter((r) => r.type === "tool");
    const slow = [...t].sort((x, y) => y.dur - x.dur)[0];
    return {
      turns: base.filter((r) => r.type === "turn").length, models: m.length, tools: t.length,
      wait: base.filter((r) => r.type === "approval").reduce((n, r) => n + r.dur, 0),
      toolErr: t.filter((r) => r.status === "error").length, modelErr: m.filter((r) => r.status === "error").length, retry: m.filter((r) => r.retry).length,
      slow: slow ? `${slow.name} ${fmtMs(slow.dur)}` : "—", cost: m.reduce((n, r) => n + (r.cost ?? 0), 0),
    };
  }, [base]);
  const Cell = ({ l, v, to }: { l: string; v: React.ReactNode; to?: boolean }) => (
    <div className="min-w-24 rounded-ctl border border-border bg-card px-3 py-1.5">
      <div className="text-xs text-ink-3">{l}</div>
      <div className="font-mono text-[13px]">{to ? <Link to="/s/$id/$view" params={{ id: sid, view: "issues" }} className="text-fail hover:underline">{v}</Link> : v}</div>
    </div>
  );

  return (
    <div className="px-6 py-4 max-md:px-3">
      <div className="mb-3 flex flex-wrap gap-2">
        <Cell l="回合" v={a.turns} /><Cell l="模型调用" v={a.models} /><Cell l="工具调用" v={a.tools} /><Cell l="审批等待" v={fmtMs(a.wait)} />
        <Cell l="工具错误" v={a.toolErr} to={a.toolErr > 0} /><Cell l="模型错误 / 重试" v={`${a.modelErr} / ${a.retry}`} to={a.modelErr + a.retry > 0} />
        <Cell l="最慢的工具" v={a.slow} /><Cell l="总费用" v={fmtCost(a.cost)} />
      </div>
      <div className="mb-2 flex flex-wrap items-center gap-1.5" role="group" aria-label="行类型筛选">
        {(Object.keys(rowTypeLabel) as RowType[]).map((t) => (
          <Toggle key={t} on={types.has(t)} set={() => { const n = new Set(types); n.has(t) ? n.delete(t) : n.add(t); setTypes(n); }}>{rowTypeLabel[t]}</Toggle>
        ))}
      </div>
      <div className="mb-3 flex flex-wrap items-center gap-1.5">
        <Toggle on={flags.err} set={() => setFlags({ ...flags, err: !flags.err })}>只看错误</Toggle>
        <Toggle on={flags.retry} set={() => setFlags({ ...flags, retry: !flags.retry })}>只看重试</Toggle>
        <Toggle on={flags.slow} set={() => setFlags({ ...flags, slow: !flags.slow })}>只看慢调用（≥2s）</Toggle>
        <Toggle on={flags.wait} set={() => setFlags({ ...flags, wait: !flags.wait })}>只看等待</Toggle>
        <Input aria-label="搜索时间线" placeholder="搜索名称或参数" value={q} onChange={(e) => setQ(e.target.value)} className="ml-auto max-w-56" />
      </div>
      <ol className="m-0 list-none p-0" aria-label="时间线">
        {shown.map((r) => {
          const { Icon, text, bar } = typeStyle[r.type];
          const err = r.status === "error", selected = sel?.sid === sid && sel.id === r.id;
          const left = Math.min((r.start / total) * 100, 99.4), w = Math.max((r.dur / total) * 100, 0.6);
          return (
            <li key={r.id} id={`row-${r.id}`}
              aria-label={`回合 ${r.turn}，${rowTypeLabel[r.type]} ${r.name}，${err ? "失败" : r.retry ? "有重试" : "成功"}，${fmtMs(r.dur)}`}
              className={cn("grid grid-cols-[minmax(150px,240px)_minmax(0,1fr)] items-center gap-3 rounded-ctl border border-transparent px-2 py-1 hover:bg-card max-md:grid-cols-1",
                err && "border-l-2 border-l-fail bg-fail-soft/30", r.retry && !err && "border-l-2 border-l-need bg-need-soft/40", selected && "!border-accent/40 !bg-accent-soft")}>
              <button type="button" onClick={() => setState({ selected: { sid, id: r.id } })} className="flex min-w-0 items-center gap-2 text-left" style={{ paddingLeft: r.depth * 18 }}>
                {r.type === "agent" && r.child
                  ? <span role="button" aria-label={open[r.id] ? "收起子 agent 事件" : "展开子 agent 事件"} onClick={(e) => { e.stopPropagation(); setOpen({ ...open, [r.id]: !open[r.id] }); }} className="text-ink-3">{open[r.id] ? <ChevronDown className="size-3.5" /> : <ChevronRight className="size-3.5" />}</span>
                  : <span className="w-3.5" />}
                <Icon className={cn("size-3.5 shrink-0", text)} />
                <span className="min-w-0 flex-1 truncate text-[13px]">{r.name}</span>
                {r.src && r.type === "turn" && <Badge tone="muted">{srcLabel[r.src as TurnSrc]}</Badge>}
                {err && <Badge tone="fail">错误</Badge>}{r.retry && <Badge tone="need">重试</Badge>}
              </button>
              <div className="relative h-4" aria-hidden="true">
                <div className="absolute inset-y-[7px] right-0 left-0 bg-border/50" />
                <div className={cn("absolute top-[3px] h-2.5 rounded-sm", err ? "bg-fail" : bar, r.type === "turn" && "opacity-50")} style={{ left: `${left}%`, width: `${w}%` }}>
                  {r.ttft ? <span className="absolute inset-y-0 left-0 rounded-l-sm bg-white/35" style={{ width: `${Math.min(100, (r.ttft / r.dur) * 100)}%` }} /> : null}
                </div>
                <span className="absolute top-0 font-mono text-[11px] text-ink-3" style={{ left: `min(${left + w}%, calc(100% - 44px))`, paddingLeft: 4 }}>{fmtMs(r.dur)}</span>
              </div>
            </li>
          );
        })}
        {shown.length === 0 && <li className="py-10 text-center text-ink-3">没有符合筛选的事件。</li>}
      </ol>
    </div>
  );
}
