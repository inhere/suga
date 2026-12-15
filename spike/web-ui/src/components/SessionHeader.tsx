import { useState } from "react";
import { Link } from "@tanstack/react-router";
import { ArrowLeft, Copy, Menu, PanelLeftOpen, RefreshCw, TriangleAlert, Unplug } from "lucide-react";
import type { Host, Session } from "@/types";
import { analyze, buildIssues, issueTotal } from "@/derive";
import { hostLabel } from "@/i18n";
import { fmtCost, fmtMs, fmtTok } from "@/lib/format";
import { cn } from "@/lib/utils";
import { takeover } from "@/live";
import { setState, useStore } from "@/store";
import { getSession } from "@/data/mock";
import { Button } from "@/components/ui/button";
import { StatusPill } from "@/components/Status";
import type { Bp } from "@/lib/media";

export const views = [
  { v: "conversation", l: "对话" }, { v: "timeline", l: "时间线" }, { v: "issues", l: "问题" },
  { v: "context", l: "上下文" }, { v: "analysis", l: "分析" }, { v: "env", l: "环境" },
] as const;

export function SessionHeader({ session, host, view, bp }: { session: Session; host: Host; view: string; bp: Bp }) {
  const m = session.meta;
  const live = useStore((s) => s.live[m.id]);
  const pend = useStore((s) => s.pendings[m.id]) ?? [];
  const auto = useStore((s) => s.autoRefresh);
  const collapsed = useStore((s) => s.leftCollapsed);
  const [err, setErr] = useState("");
  const [busy, setBusy] = useState(false);
  const a = analyze(session);
  const issues = issueTotal(buildIssues(session, false));
  const parent = m.parent ? getSession(m.parent) : undefined;
  const last = live?.[live.length - 1];
  const stage = pend.some((p) => p.state === "open") ? "等你回答" : last && !["done", "cancelled"].includes(last.phase) ? { thinking: "思考中", replying: "等待模型 · 输出中", tool: "执行工具", waiting: "等你回答", done: "", cancelled: "" }[last.phase] : "";
  const status = stage === "等你回答" ? "need" : stage ? "running" : m.status;
  const cmd = `suga chat --resume ${m.short}`;
  const copy = (t: string) => void navigator.clipboard?.writeText(t);
  const doTakeover = async () => { setBusy(true); const r = await takeover(m.id, m.hostBusy); setBusy(false); setErr(r.ok ? "" : r.error ?? ""); };
  const totalTok = a.inTok + a.outTok + a.cacheTok;

  return (
    <header className="border-b border-border bg-background px-6 pt-3.5 max-md:px-3">
      {parent && <Link to="/s/$id/$view" params={{ id: parent.meta.id, view: "conversation" }} className="mb-1 inline-flex items-center gap-1 text-xs text-accent hover:underline"><ArrowLeft className="size-3" />返回父会话：{parent.meta.title}</Link>}
      <div className="flex items-start gap-2.5">
        {bp === "mobile" && <Link to="/" aria-label="返回会话列表" className="mt-1 grid size-7 place-items-center rounded-ctl text-ink-2 hover:bg-muted"><ArrowLeft className="size-4" /></Link>}
        {bp === "tablet" && <button aria-label="打开会话列表" onClick={() => setState({ drawerOpen: true })} className="mt-1 grid size-7 place-items-center rounded-ctl text-ink-2 hover:bg-muted"><Menu className="size-4" /></button>}
        {bp === "desktop" && collapsed && <button aria-label="展开会话列表" onClick={() => setState({ leftCollapsed: false })} className="mt-1 grid size-7 place-items-center rounded-ctl text-ink-2 hover:bg-muted"><PanelLeftOpen className="size-4" /></button>}
        <h1 className="m-0 min-w-0 flex-1 text-xl leading-snug font-semibold">{m.title}</h1>
        <StatusPill status={status} />
      </div>
      <div className="mt-2 mb-2.5 flex flex-wrap items-center gap-x-4 gap-y-1 text-[13px] text-ink-2">
        <button type="button" title="复制路径" onClick={() => copy("~/work/demo-api")} className="inline-flex items-center gap-1.5 font-mono text-xs hover:text-foreground"><Copy className="size-3" />~/work/{m.project === "p1" ? "demo-api" : m.project === "p2" ? "acme-shop" : "notes-cli"}</button>
        <span>{a.turns + (live?.length ?? 0)} 回合</span><span>{fmtTok(totalTok)} tokens</span><span>{fmtCost(a.cost)}</span><span>{fmtMs(a.dur)}</span><span className="font-mono text-xs">{m.model}</span>
        <span className="inline-flex items-center gap-1"><Unplug className="size-3 text-ink-3" />宿主：{hostLabel[host]}{m.hostPid && (host === "chat" || host === "web_other" || host === "acp") ? ` pid ${m.hostPid}` : ""}{stage && host === "web_self" ? ` · ${stage}` : ""}</span>
        {issues > 0 && <Link to="/s/$id/$view" params={{ id: m.id, view: "issues" }} className="flash inline-flex items-center gap-1 rounded-full bg-fail-soft px-2 text-xs text-fail"><TriangleAlert className="size-3" />问题 {issues}</Link>}
      </div>
      {(host === "chat" || host === "web_other") && <div className="mb-2 rounded-ctl border border-border bg-card px-3 py-1.5 text-xs text-ink-2">这个会话由{hostLabel[host]}运行，回复写完后才显示；接到网页可逐字查看，并在网页里回答审批。</div>}
      {err && <div role="alert" className="mb-2 rounded-ctl border border-fail/40 bg-fail-soft px-3 py-1.5 text-xs text-fail">{err}</div>}
      <div className="flex items-end gap-3">
        <nav aria-label="会话视图" className="flex min-w-0 flex-1 gap-0.5 overflow-x-auto [scrollbar-width:none]">
          {views.map((x) => (
            <Link key={x.v} to="/s/$id/$view" params={{ id: m.id, view: x.v }} aria-current={view === x.v ? "page" : undefined}
              className={cn("border-b-2 px-3 py-2 text-[13px] whitespace-nowrap", view === x.v ? "border-accent text-foreground" : "border-transparent text-ink-2 hover:text-foreground")}>
              {x.l}{x.v === "issues" && issues > 0 && <span className="ml-1.5 rounded-full bg-fail-soft px-1.5 text-[11px] text-fail">{issues}</span>}
            </Link>
          ))}
        </nav>
        <div className="flex flex-wrap items-center justify-end gap-1.5 pb-1.5">
          <label className="inline-flex items-center gap-1.5 text-xs whitespace-nowrap text-ink-2"><input type="checkbox" className="accent-[var(--accent)]" checked={auto} onChange={(e) => setState({ autoRefresh: e.target.checked })} />自动刷新</label>
          {(host === "chat" || host === "web_other") && <Button size="sm" variant="warn" disabled={busy} onClick={() => void doTakeover()}>{busy ? "接管中…" : "接到网页"}</Button>}
          <Button size="icon-sm" variant="ghost" aria-label="复制会话 id" title="复制会话 id" onClick={() => copy(m.id)}><Copy /></Button>
          <Button size="sm" variant="ghost" title={cmd} onClick={() => copy(cmd)}>复制续接命令</Button>
          <Button size="icon-sm" variant="ghost" aria-label="刷新" title="刷新" onClick={() => setState({ rev: Date.now() })}><RefreshCw /></Button>
        </div>
      </div>
    </header>
  );
}
