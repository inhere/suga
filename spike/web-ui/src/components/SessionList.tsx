import { useEffect, useMemo, useRef, useState } from "react";
import { Link, useParams } from "@tanstack/react-router";
import { AlertTriangle, ChevronRight, GitBranch, PanelLeftClose, Plus, Search } from "lucide-react";
import { childCount, errorCount, projects, sessionMetas } from "@/data/mock";
import { originLabel } from "@/i18n";
import { useStore } from "@/store";
import type { Origin, SessionMeta, Status } from "@/types";
import { cn } from "@/lib/utils";
import { Input } from "@/components/ui/input";
import { StatusIcon } from "@/components/Status";
import { NewSession } from "@/components/NewSession";

const statuses: { v: Status | "all"; l: string }[] = [{ v: "all", l: "全部" }, { v: "running", l: "运行中" }, { v: "need", l: "等你" }, { v: "fail", l: "失败" }];
const origins: (Origin | "all")[] = ["all", "chat", "web", "run", "acp", "agent", "sdk"];

function Chip({ on, onClick, children }: { on: boolean; onClick: () => void; children: React.ReactNode }) {
  return (
    <button type="button" aria-pressed={on} onClick={onClick} className={cn("rounded-full border px-2.5 py-0.5 text-xs transition-colors", on ? "border-transparent bg-accent-soft text-foreground" : "border-border text-ink-2 hover:text-foreground")}>
      {children}
    </button>
  );
}

export function SessionList({ onPick, onCollapse }: { onPick: () => void; onCollapse?: () => void }) {
  const { id: current } = useParams({ strict: false }) as { id?: string };
  useStore((s) => s.rev); // 新建会话后刷新
  const pendings = useStore((s) => s.pendings);
  const live = useStore((s) => s.live);
  const [q, setQ] = useState("");
  const [st, setSt] = useState<Status | "all">("all");
  const [org, setOrg] = useState<Origin | "all">("all");
  const [agents, setAgents] = useState(false);
  const [onlyErr, setOnlyErr] = useState(false);
  const [open, setOpen] = useState<Record<string, boolean>>({ p1: true });
  const qRef = useRef<HTMLInputElement>(null);

  // `/` 聚焦搜索
  useEffect(() => {
    const f = (e: KeyboardEvent) => {
      const t = e.target as HTMLElement;
      if (e.key === "/" && !/INPUT|TEXTAREA|SELECT/.test(t.tagName)) { e.preventDefault(); qRef.current?.focus(); }
    };
    window.addEventListener("keydown", f);
    return () => window.removeEventListener("keydown", f);
  }, []);

  const eff = (m: SessionMeta): Status => {
    if ((pendings[m.id] ?? []).some((p) => p.state === "open") || m.hasPending && !pendings[m.id]) return "need";
    const l = live[m.id];
    if (l?.length && ["thinking", "replying", "tool"].includes(l[l.length - 1].phase)) return "running";
    return m.status;
  };
  const rows = useMemo(() => sessionMetas.filter((m) => {
    if (!agents && m.origin === "agent") return false;
    if (st !== "all" && eff(m) !== st) return false;
    if (org !== "all" && m.origin !== org) return false;
    if (onlyErr && !errorCount(m.id)) return false;
    const s = q.trim().toLowerCase();
    return !s || m.title.toLowerCase().includes(s) || m.id.startsWith(s) || m.short.startsWith(s);
  // eslint-disable-next-line react-hooks/exhaustive-deps
  }), [q, st, org, agents, onlyErr, pendings, live]);

  return (
    <nav aria-label="会话浏览器" className="flex h-full min-h-0 flex-col bg-card">
      <div className="flex items-center gap-2.5 px-4 pt-3.5 pb-2.5">
        <span className="size-[22px] shrink-0 rounded-md" style={{ background: "conic-gradient(from 210deg, var(--accent), var(--run), var(--accent))" }} />
        <b className="text-base tracking-wide">suga</b>
        <span className="ml-auto font-mono text-xs text-ink-3">v0.69</span>
        {onCollapse && <button aria-label="收起会话列表" onClick={onCollapse} className="grid size-7 place-items-center rounded-ctl text-ink-2 hover:bg-muted"><PanelLeftClose className="size-4" /></button>}
      </div>
      <div className="px-3 pb-2"><NewSession onCreated={onPick}><button className="flex h-8 w-full items-center justify-center gap-1.5 rounded-ctl bg-primary text-[13px] font-semibold text-primary-foreground hover:brightness-110"><Plus className="size-3.5" />新会话</button></NewSession></div>
      <div className="relative mx-3 mb-2">
        <Search className="pointer-events-none absolute top-2.5 left-2.5 size-3.5 text-ink-3" />
        <Input ref={qRef} aria-label="搜索会话" placeholder="搜索标题、id 或短名" value={q} onChange={(e) => setQ(e.target.value)} className="pl-8" />
        <kbd className="absolute top-1.5 right-2">/</kbd>
      </div>
      <div className="flex flex-wrap gap-1.5 px-3 pb-1.5" role="group" aria-label="状态筛选">
        {statuses.map((s) => <Chip key={s.v} on={st === s.v} onClick={() => setSt(s.v)}>{s.l}</Chip>)}
      </div>
      <div className="flex flex-wrap items-center gap-1.5 px-3 pb-2.5">
        <select aria-label="来源筛选" value={org} onChange={(e) => setOrg(e.target.value as Origin | "all")} className="h-6 rounded-full border border-border bg-card px-2 text-xs text-ink-2">
          {origins.map((o) => <option key={o} value={o}>{o === "all" ? "全部来源" : `来源 ${o}`}</option>)}
        </select>
        <Chip on={agents} onClick={() => setAgents(!agents)}>子 agent</Chip>
        <Chip on={onlyErr} onClick={() => setOnlyErr(!onlyErr)}>只看有错误</Chip>
      </div>
      <div className="min-h-0 flex-1 overflow-auto px-1.5 pb-4">
        {projects.map((p) => {
          const list = rows.filter((m) => m.project === p.id);
          const all = sessionMetas.filter((m) => m.project === p.id && m.origin !== "agent");
          const isOpen = open[p.id] || !!q;
          if (!list.length && (q || st !== "all" || onlyErr || org !== "all")) return null;
          return (
            <section key={p.id} className="mt-1">
              <button type="button" aria-expanded={isOpen} title={p.path} onClick={() => setOpen({ ...open, [p.id]: !open[p.id] })} className="flex w-full items-center gap-2 rounded-ctl px-2.5 py-1.5 text-left text-ink-2 hover:bg-muted">
                <ChevronRight className={cn("size-3.5 text-ink-3 transition-transform duration-150", isOpen && "rotate-90")} />
                <span className="min-w-0 flex-1 truncate font-semibold text-foreground">{p.name}</span>
                {all.some((m) => eff(m) === "running") && <span className="flex items-center gap-1 text-xs text-run"><span className="size-1.5 rounded-full bg-run" />运行中</span>}
                <span className="font-mono text-xs text-ink-3">{all.length}</span>
              </button>
              {isOpen && (
                <ul className="pl-3">
                  {list.length === 0 && <li className="px-3 py-3 text-xs text-ink-3">这个目录还没有 suga 会话。点“新会话”开始，或在终端运行 suga chat。</li>}
                  {list.map((m) => {
                    const e = errorCount(m.id), c = childCount(m.id), s = eff(m);
                    return (
                      <li key={m.id}>
                        <Link to="/s/$id/$view" params={{ id: m.id, view: "conversation" }} onClick={onPick}
                          className={cn("grid grid-cols-[14px_1fr_auto] gap-x-2 gap-y-0.5 rounded-ctl border px-2.5 py-1.5 hover:bg-muted", current === m.id ? "border-accent/40 bg-accent-soft" : "border-transparent")}>
                          <span className="row-span-2 mt-1.5"><StatusIcon status={s} /></span>
                          <span className="truncate text-[13px]">{m.title}</span>
                          <span className="text-xs whitespace-nowrap text-ink-3">{m.updated}</span>
                          <span className="col-span-2 flex flex-wrap items-center gap-2 text-xs text-ink-3">
                            <span className="rounded border border-border px-1.5 font-mono text-[11px]">{originLabel[m.origin]}</span>
                            {c > 0 && <span className="flex items-center gap-0.5"><GitBranch className="size-3" />{c}</span>}
                            {e > 0 && <span className="flex items-center gap-0.5 text-fail" title={`${e} 个错误事件`}><AlertTriangle className="size-3" />{e} 个错误事件</span>}
                            {s === "need" && <span className="flex items-center gap-1 text-need"><span className="size-1.5 rounded-full bg-need" />待答项</span>}
                          </span>
                        </Link>
                      </li>
                    );
                  })}
                </ul>
              )}
            </section>
          );
        })}
      </div>
    </nav>
  );
}
