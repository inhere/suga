import { useEffect, useRef, useState } from "react";
import { ArrowLeft, Copy, Menu, PanelLeftOpen, RefreshCw, TriangleAlert, Unplug } from "lucide-react";
import type { FrontendState, HostField, SessionInfo } from "@/api/types";
import { hostInfo, hostKind } from "@/api/types";
import { zh, hostLabel } from "@/i18n/zh";
import { fmtCost, fmtMs, fmtTok } from "@/lib/format";
import { cn } from "@/lib/utils";
import { useUi, setUi, clearSelection } from "@/layout/ui-store";
import { sessionHash, VIEWS, type ViewName } from "@/layout/nav";
import type { Bp } from "@/lib/media";
import { Button } from "@/components/ui/button";
import { StatusPill } from "@/components/Status";
import { TakeoverButton } from "@/components/TakeoverButton";

// 会话头：标题、cwd、回合数、token、费用、耗时、模型、问题计数徽标；
// 视图切换、自动刷新、宿主与阶段、复制 id/续接命令、刷新、返回父会话、三档布局的导航按钮。
// 问题徽标在总数增加时闪一次（prefers-reduced-motion 时不闪）。

export const viewTabs: { v: ViewName; l: string }[] = VIEWS.map((v) => ({ v, l: zh.views[v] }));

function copyText(t: string): void {
  try {
    void navigator.clipboard?.writeText(t)?.catch(() => {});
  } catch {
    // 剪贴板不可用时忽略
  }
}

export function prefersReducedMotion(): boolean {
  try {
    return typeof window !== "undefined" && typeof window.matchMedia === "function" && window.matchMedia("(prefers-reduced-motion: reduce)").matches;
  } catch {
    return false;
  }
}

/** 问题徽标：总数增加时闪一次（由 CSS .flash 做 900ms 动画）；reduced-motion 下不加类。 */
export function IssueBadge({ sessionId, total }: { sessionId: string; total: number }) {
  const prev = useRef<number | null>(null);
  const [flash, setFlash] = useState(false);
  useEffect(() => {
    const before = prev.current;
    prev.current = total;
    if (before === null || total <= before || total <= 0) return;
    if (prefersReducedMotion()) return;
    setFlash(true);
    const timer = setTimeout(() => setFlash(false), 1000);
    return () => clearTimeout(timer);
  }, [total]);
  if (total <= 0) return null;
  return (
    <a
      href={sessionHash(sessionId, "issues")}
      aria-label={zh.header.issueBadge(total)}
      data-flash={flash ? "true" : undefined}
      className={cn("inline-flex items-center gap-1 rounded-full bg-fail-soft px-2 text-xs text-fail", flash && "flash")}
    >
      <TriangleAlert className="size-3" />
      {zh.header.issueBadge(total)}
    </a>
  );
}

export interface SessionHeaderProps {
  session: SessionInfo;
  view: string;
  issuesTotal: number;
  host: HostField;
  state?: FrontendState;
  bp: Bp;
  onRefresh?: () => void;
  /** 可选覆盖（测试 / 外壳复用）；默认写 ui store。 */
  autoRefresh?: boolean;
  onAutoRefreshChange?: (v: boolean) => void;
}

export function SessionHeader({ session, view, issuesTotal, host, state, bp, onRefresh, autoRefresh, onAutoRefreshChange }: SessionHeaderProps) {
  const storeAuto = useUi((s) => s.autoRefresh);
  const collapsed = useUi((s) => s.leftCollapsed);
  const auto = autoRefresh ?? storeAuto;
  const setAuto = onAutoRefreshChange ?? ((v: boolean) => setUi({ autoRefresh: v }));

  const h = hostInfo(host);
  const kind = hostKind(host);
  const phase = state?.phase ?? h.frontend?.phase;
  const pendingOpen = (h.pending ?? []).some((p) => !p.state || p.state === "open") || h.frontend?.waiting != null || phase === "waiting";
  const phaseText =
    phase === "waiting"
      ? zh.phase.waiting
      : phase === "turn"
        ? zh.phase.turn
        : phase === "stop_wait"
          ? zh.phase.stop_wait
          : "";
  const uiStatus = pendingOpen ? "need" : kind === "web_self" && phase === "turn" ? "running" : session.status;
  const turns = session.turn_count ?? session.turns ?? 0;
  const usage = session.usage ?? {};
  const totalTok = (usage.input_tokens ?? 0) + (usage.output_tokens ?? 0) + (usage.cache_read_tokens ?? 0) + (usage.cache_write_tokens ?? 0);
  const resumeSelector = session.short_name || session.id;
  const resumeCmd = `suga chat --resume ${resumeSelector}`;

  return (
    <header className="border-b border-border bg-background px-6 pt-3.5 max-md:px-3">
      {session.parent_id && (
        <a href={sessionHash(session.parent_id, "conversation")} className="mb-1 inline-flex items-center gap-1 text-xs text-accent hover:underline">
          <ArrowLeft className="size-3" />
          {zh.header.backToParent(session.parent_id)}
        </a>
      )}
      <div className="flex items-start gap-2.5">
        {bp === "mobile" && (
          <a href="#/" aria-label={zh.header.backToList} className="mt-1 grid size-7 place-items-center rounded-ctl text-ink-2 hover:bg-muted">
            <ArrowLeft className="size-4" />
          </a>
        )}
        {bp === "tablet" && (
          <button type="button" aria-label={zh.list.openList} onClick={() => setUi({ drawerOpen: true })} className="mt-1 grid size-7 place-items-center rounded-ctl text-ink-2 hover:bg-muted">
            <Menu className="size-4" />
          </button>
        )}
        {bp === "desktop" && collapsed && (
          <button type="button" aria-label={zh.list.expand} onClick={() => setUi({ leftCollapsed: false })} className="mt-1 grid size-7 place-items-center rounded-ctl text-ink-2 hover:bg-muted">
            <PanelLeftOpen className="size-4" />
          </button>
        )}
        <h1 className="m-0 min-w-0 flex-1 text-xl leading-snug font-semibold">{session.title || session.id}</h1>
        <StatusPill status={uiStatus} />
      </div>
      <div className="mt-2 mb-2.5 flex flex-wrap items-center gap-x-4 gap-y-1 text-[13px] text-ink-2">
        <button type="button" title={zh.header.copyPath} onClick={() => copyText(session.cwd)} className="inline-flex items-center gap-1.5 font-mono text-xs hover:text-foreground">
          <Copy className="size-3" />
          {session.cwd}
        </button>
        <span>{zh.header.turns(turns)}</span>
        <span>{zh.header.tokens(fmtTok(totalTok))}</span>
        {usage.cost_usd !== undefined && <span>{fmtCost(usage.cost_usd)}</span>}
        {usage.duration_ms !== undefined && <span>{fmtMs(usage.duration_ms)}</span>}
        {session.model && <span className="font-mono text-xs">{session.model}</span>}
        <span className="inline-flex items-center gap-1">
          <Unplug className="size-3 text-ink-3" />
          {zh.header.host}：{hostLabel(kind)}
          {h.pid && kind !== "web_self" && kind !== "none" ? ` pid ${h.pid}` : ""}
          {phaseText && kind === "web_self" ? ` · ${phaseText}` : ""}
        </span>
        <IssueBadge sessionId={session.id} total={issuesTotal} />
      </div>
      {(kind === "chat" || kind === "web_other") && (
        <div className="mb-2 rounded-ctl border border-border bg-card px-3 py-1.5 text-xs text-ink-2">{zh.header.remoteHint(hostLabel(kind))}</div>
      )}
      <div className="flex items-end gap-3">
        <nav aria-label="会话视图" className="flex min-w-0 flex-1 gap-0.5 overflow-x-auto [scrollbar-width:none]">
          {viewTabs.map((x) => (
            <a
              key={x.v}
              href={sessionHash(session.id, x.v)}
              aria-current={view === x.v ? "page" : undefined}
              className={cn(
                "border-b-2 px-3 py-2 text-[13px] whitespace-nowrap",
                view === x.v ? "border-accent text-foreground" : "border-transparent text-ink-2 hover:text-foreground",
              )}
            >
              {x.l}
              {x.v === "issues" && issuesTotal > 0 && <span className="ml-1.5 rounded-full bg-fail-soft px-1.5 text-[11px] text-fail">{issuesTotal}</span>}
            </a>
          ))}
        </nav>
        <div className="flex flex-wrap items-center justify-end gap-1.5 pb-1.5">
          <TakeoverButton sessionId={session.id} host={host} />
          <label className="inline-flex items-center gap-1.5 text-xs whitespace-nowrap text-ink-2">
            <input type="checkbox" className="accent-[var(--accent)]" checked={auto} onChange={(e) => setAuto(e.target.checked)} />
            {zh.header.autoRefresh}
          </label>
          <Button size="icon-sm" variant="ghost" aria-label={zh.header.copyId} title={zh.header.copyId} onClick={() => copyText(session.id)}>
            <Copy />
          </Button>
          <Button size="sm" variant="ghost" title={resumeCmd} onClick={() => copyText(resumeCmd)}>
            {zh.header.copyResume}
          </Button>
          <Button
            size="icon-sm"
            variant="ghost"
            aria-label={zh.refresh}
            title={zh.refresh}
            onClick={() => {
              clearSelection();
              onRefresh?.();
            }}
          >
            <RefreshCw />
          </Button>
        </div>
      </div>
    </header>
  );
}
