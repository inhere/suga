import { useMemo, useState } from "react";
import { Link } from "@tanstack/react-router";
import { Brain, Clock, GitBranch, Link2, ListTree, Scissors, Workflow, X } from "lucide-react";
import type { Item, Session, Turn } from "@/types";
import { buildRows, turnModelIssues, type TRow } from "@/derive";
import { fmtMs } from "@/lib/format";
import { cn } from "@/lib/utils";
import { srcLabel } from "@/i18n";
import { setState, useStore, type LiveTurn } from "@/store";
import { Markdown } from "@/components/Markdown";
import { Badge } from "@/components/ui/badge";
import { Tip } from "@/components/ui/tooltip";
import { DeniedRow, ToolRow, toolIcon } from "@/components/ToolRow";

// ---- 回合脊线：节点 + 按真实耗时比例的细条（压缩的瀑布图） ----
function Spine({ turn, rows, status, first, issues }: { turn: Turn; rows: TRow[]; status: string; first: boolean; issues: ReturnType<typeof turnModelIssues> }) {
  const tr = rows.find((r) => r.type === "turn");
  const base = tr?.start ?? 0, total = Math.max(tr?.dur ?? 1, 1);
  const bars = rows.filter((r) => ["model", "tool", "approval", "agent"].includes(r.type));
  const ring = status === "error" || status === "cancelled" ? "border-fail" : status === "running" ? "border-run" : "border-done";
  const mark = issues.fail > 0 ? "bg-fail" : issues.retry > 0 ? "bg-need" : "";
  return (
    <div className={cn("spine-line relative", first && "[&::before]:top-[18px]")} aria-hidden="false">
      <span className={cn("absolute top-3.5 left-2 grid size-4 place-items-center rounded-full border-2 bg-background", ring)}>
        {status === "running" && <span className="pulse size-1.5 rounded-full bg-run" />}
      </span>
      {mark && (
        <Tip text={`模型调用失败 ${issues.fail} 次，重试 ${issues.retry} 次，等待 ${(issues.wait / 1000).toFixed(1)}s`}>
          <span tabIndex={0} role="img" aria-label="模型调用有失败或重试" className={cn("absolute top-[18px] left-[27px] size-2 rounded-full", mark)} />
        </Tip>
      )}
      <div className="absolute top-9 left-[10px] w-[44px]">
        {bars.map((r) => {
          const left = ((r.start - base) / total) * 36, w = Math.max(2, (r.dur / total) * 36);
          const col = r.status === "error" ? "bg-fail" : r.type === "approval" ? "bg-need" : r.type === "model" ? "bg-k-model" : r.type === "agent" ? "bg-k-agent" : "bg-k-read";
          return <i key={r.id} title={`${r.name} ${fmtMs(r.dur)}`} className={cn("mb-[3px] block h-1 rounded-sm", col)} style={{ marginLeft: Math.min(left, 34), width: Math.min(w, 44 - Math.min(left, 34)) }} />;
        })}
      </div>
    </div>
  );
}

function UserMsg({ text, label, tone, extra }: { text: string; label?: string; tone?: "web" | "steer" | "sess"; extra?: string }) {
  const m = text.match(/^\[(来自[^\]]+)\]\s*/);
  const lab = label ?? m?.[1];
  const body = m ? text.slice(m[0].length) : text;
  const t = tone ?? "web";
  return (
    <div className="my-1.5 max-w-[72ch] rounded-panel border border-border bg-card px-3 py-2">
      <div className="flex items-center gap-2 text-xs text-ink-3">
        你
        {lab && <Badge tone={t === "steer" ? "need" : t === "sess" ? "muted" : "accent"}>{lab}</Badge>}
        {extra && <Badge tone="muted">{extra}</Badge>}
      </div>
      <div className="whitespace-pre-wrap">{body}</div>
    </div>
  );
}

function Think({ ms, tokens, text, live }: { ms: number; tokens: number; text: string; live?: boolean }) {
  const [open, setOpen] = useState(false);
  return (
    <details className="my-1 text-[13px] text-ink-3" open={open} onToggle={(e) => setOpen((e.target as HTMLDetailsElement).open)}>
      <summary className="inline-flex cursor-pointer list-none items-center gap-1.5 hover:text-foreground">
        <Brain className="size-3.5" />{live ? `思考中 · ${tokens} tokens` : `思考 ${fmtMs(ms)}`}
      </summary>
      <div className={cn("mt-1 ml-1 max-w-[72ch] border-l-2 border-border py-1 pl-3 whitespace-pre-wrap", live && "cursor")}>{text}</div>
    </details>
  );
}

export function renderItem(sid: string, it: Item, i: number, items: Item[]) {
  switch (it.kind) {
    case "think": return <Think key={it.id} ms={it.ms} tokens={it.tokens} text={it.text} />;
    case "tool": return <ToolRow key={it.id} sid={sid} t={it} />;
    case "reply": return <div key={it.id} className="my-2"><Markdown text={it.text} /></div>;
    case "injected": return <UserMsg key={it.id} text={it.text} label={it.label} tone={it.tone} />;
    case "denial": return <DeniedRow key={it.id} tool={it.tool} text={it.error} />;
    case "interrupt": return <DeniedRow key={it.id} tool={it.tool} text={it.reason} icon="stop" />;
    case "agent": return (
      <div key={it.id} className="my-2 max-w-[72ch] rounded-ctl border border-l-[3px] border-border border-l-k-agent bg-card px-3 py-2">
        <div className="flex items-center gap-2 text-[13px]"><Workflow className="size-3.5 text-k-agent" /><b>子 agent</b><span className="truncate">{it.title}</span><span className="ml-auto font-mono text-xs text-ink-3">{fmtMs(it.ms)}</span></div>
        <p className="my-1 text-[13px] text-ink-2">{it.summary}</p>
        <Link to="/s/$id/$view" params={{ id: it.child, view: "conversation" }} className="inline-flex items-center gap-1 text-xs text-accent hover:underline"><GitBranch className="size-3" />打开子会话</Link>
      </div>
    );
    case "divider": return <Divider key={it.id} label={it.label} detail={it.detail} />;
    case "task": {
      const launcher = it.launchedBy ? items.find((x) => x.id === it.launchedBy) : undefined;
      return (
        <div key={it.id} className="my-0.5 flex items-center gap-2 px-2 py-1 text-xs text-ink-2">
          <Clock className="size-3.5 text-k-mark" />后台任务 <span className="font-mono">{it.name}</span><span className="truncate text-ink-3">{it.detail}</span><span className="font-mono text-ink-3">{fmtMs(it.ms)}</span>
          {launcher && <button type="button" className="inline-flex items-center gap-1 text-accent hover:underline" onClick={() => { setState({ selected: { sid, id: launcher.id } }); document.getElementById(`item-${launcher.id}`)?.scrollIntoView({ block: "center" }); }}><Link2 className="size-3" />跳到启动它的调用</button>}
        </div>
      );
    }
    case "hook": return <div key={it.id} className="my-0.5 flex items-center gap-2 px-2 text-xs text-ink-3"><ListTree className="size-3.5" />hook {it.name} <span className="font-mono">{fmtMs(it.ms)}</span></div>;
    case "misc": return <div key={it.id} className="my-0.5 flex items-center gap-2 px-2 text-xs text-ink-3"><Scissors className="size-3.5" />{it.name}</div>;
    default: return null; // model：只出现在脊线与时间线
  }
}

function Divider({ label, detail }: { label: string; detail: string }) {
  const [open, setOpen] = useState(false);
  return (
    <div className="my-3">
      <button type="button" aria-expanded={open} onClick={() => setOpen(!open)} className="flex w-full items-center gap-3 text-xs text-ink-3 hover:text-foreground">
        <span className="h-px flex-1 border-t border-dashed border-line-strong" />{label}<span className="h-px flex-1 border-t border-dashed border-line-strong" />
      </button>
      {open && <p className="mx-auto mt-1 max-w-[72ch] text-center text-xs text-ink-2">{detail}</p>}
    </div>
  );
}

function TurnBlock({ sid, turn, rows, first }: { sid: string; turn: Turn; rows: TRow[]; first: boolean }) {
  const tr = rows.find((r) => r.type === "turn")!;
  const run = turn.status === "running";
  return (
    <section aria-label={`回合 ${turn.n}`} id={`turn-${turn.n}`} className="grid grid-cols-[64px_minmax(0,1fr)] node-in">
      <Spine turn={turn} rows={rows} status={turn.status} first={first} issues={turnModelIssues(turn)} />
      <div className="min-w-0 border-b border-border/60 pt-2.5 pb-4">
        <div className="mb-1.5 flex items-baseline gap-2.5 text-[13px] text-ink-3">
          <b className="font-semibold text-ink-2">回合 {turn.n}</b>{turn.start}
          {turn.input.src !== "keyboard" && <Badge tone="muted">{srcLabel[turn.input.src]}{turn.input.merged ? ` · 合并 ${turn.input.merged} 条` : ""}</Badge>}
          {turn.status === "cancelled" && <Badge tone="fail">已取消</Badge>}
          {run ? <Badge tone="run">进行中</Badge> : <span className="ml-auto font-mono text-xs">{fmtMs(tr.dur)}</span>}
        </div>
        <UserMsg text={turn.input.text} label={turn.input.src === "send" ? undefined : undefined} />
        {turn.items.map((it, i, a) => renderItem(sid, it, i, a))}
      </div>
    </section>
  );
}

function LiveBlock({ lt, n }: { lt: LiveTurn; n: number }) {
  const active = lt.phase !== "done" && lt.phase !== "cancelled";
  const lastText = lt.segs.map((s) => s.t).lastIndexOf("text");
  return (
    <section aria-label={`回合 ${n}`} className="grid grid-cols-[64px_minmax(0,1fr)] node-in">
      <div className="spine-line relative">
        <span className={cn("absolute top-3.5 left-2 grid size-4 place-items-center rounded-full border-2 bg-background", lt.phase === "cancelled" ? "border-fail" : active ? "border-run" : "border-done")}>{active && <span className="pulse size-1.5 rounded-full bg-run" />}</span>
      </div>
      <div className="min-w-0 border-b border-border/60 pt-2.5 pb-4">
        <div className="mb-1.5 flex items-baseline gap-2.5 text-[13px] text-ink-3"><b className="font-semibold text-ink-2">回合 {n}</b>刚刚
          {active ? <Badge tone={lt.phase === "waiting" ? "need" : "run"}>{lt.phase === "thinking" ? "思考中" : lt.phase === "tool" ? "执行工具" : lt.phase === "waiting" ? "等你回答" : "等待模型 · 输出中"}</Badge> : lt.phase === "cancelled" ? <Badge tone="fail">已取消</Badge> : null}
        </div>
        <UserMsg text={lt.user} />
        {lt.think && <Think ms={lt.thinkMs} tokens={Math.round(lt.think.length * 1.6)} text={lt.think} live={lt.phase === "thinking"} />}
        {lt.segs.map((s, i) => s.t === "text"
          ? <div key={i} className="my-2"><Markdown text={s.text} streaming={active && i === lastText} /></div>
          : <LiveTool key={s.id} s={s} />)}
        {lt.steers.map((t, i) => <UserMsg key={i} text={t} label="插话" tone="steer" />)}
      </div>
    </section>
  );
}

function LiveTool({ s }: { s: Extract<LiveTurn["segs"][number], { t: "tool" }> }) {
  const bad = s.status === "denied" || s.status === "error";
  return (
    <div className={cn("my-0.5 flex items-center gap-2 rounded-ctl border border-transparent px-2 py-1", bad && "border-l-2 border-l-fail")}>
      {toolIcon(s.name)}<span className="font-mono text-xs">{s.name}</span><span className="truncate font-mono text-xs text-ink-3">{s.args}</span>
      <span className="ml-auto flex items-center gap-2 text-xs">
        {s.note && <Badge tone={s.status === "running" ? "need" : s.status === "ok" ? "done" : "fail"}>{s.note}</Badge>}
        <span className={s.status === "running" ? "pulse text-run" : s.status === "ok" ? "text-done" : "text-fail"}>{s.status === "running" ? "运行中" : s.status === "ok" ? "完成" : s.status === "denied" ? "已拒绝" : "已中断"}</span>
        <span className="font-mono text-ink-3">{fmtMs(s.ms)}</span>
      </span>
    </div>
  );
}

export function Conversation({ session }: { session: Session }) {
  const sid = session.meta.id;
  const live = useStore((s) => s.live[sid]) ?? [];
  const delivered = useStore((s) => s.delivered[sid]) ?? [];
  const notice = useStore((s) => s.notice[sid]);
  const rows = useMemo(() => buildRows(session), [session]);
  return (
    <div className="px-6 pt-2 pb-8 max-md:px-3">
      {notice && (
        <div role="status" className="mx-auto mt-2 mb-1 flex max-w-[72ch] items-center gap-2 rounded-ctl border border-accent/30 bg-accent-soft px-3 py-1.5 text-[13px]">
          {notice}<button aria-label="关闭提示" className="ml-auto text-ink-3 hover:text-foreground" onClick={() => setState((s) => ({ notice: { ...s.notice, [sid]: "" } }))}><X className="size-3.5" /></button>
        </div>
      )}
      {session.turns.length === 0 && live.length === 0 && <p className="py-10 text-center text-ink-3">这个会话还没有记录。</p>}
      {session.turns.map((t, i) => <TurnBlock key={t.n} sid={sid} turn={t} first={i === 0} rows={rows.filter((r) => r.turn === t.n)} />)}
      {live.map((l, i) => <LiveBlock key={l.id} lt={l} n={session.turns.length + i + 1} />)}
      {delivered.length > 0 && (
        <div className="grid grid-cols-[64px_minmax(0,1fr)]"><div className="spine-line relative" />
          <div className="pt-2 pb-4">
            {delivered.map((d) => d.state === "waiting"
              ? <div key={d.id} className="my-1.5 max-w-[72ch] rounded-panel border border-dashed border-line-strong px-3 py-2 opacity-75"><div className="text-xs text-ink-3">已送达，等待回合…</div><div>{d.text}</div></div>
              : <UserMsg key={d.id} text={`[来自 web] ${d.text}`} />)}
          </div>
        </div>
      )}
    </div>
  );
}
