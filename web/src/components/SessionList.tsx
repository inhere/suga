import { useEffect, useMemo, useRef, useState } from "react";
import { useQueryClient } from "@tanstack/react-query";
import { AlertTriangle, ChevronRight, GitBranch, PanelLeftClose, RefreshCw, Search, SlidersHorizontal } from "lucide-react";
import { queryKeys, useProjects, useSessions } from "@/api/query";
import { hostInfo, type Project, type SessionListItem } from "@/api/types";
import { zh, originLabel, statusLabel } from "@/i18n/zh";
import { relTime } from "@/lib/time";
import {
  ACTIVE_WITHIN_OPTIONS,
  DEFAULT_LIST_FILTER,
  LIST_ORIGINS,
  getStoredListFilter,
  isDefaultListFilter,
  listFilterQuery,
  setStoredListFilter,
  type ActiveWithin,
  type ListFilterState,
} from "@/lib/list-filter";
import { projectLabel, sessionHash } from "@/layout/nav";
import { cn } from "@/lib/utils";
import { Input } from "@/components/ui/input";
import { StatusIcon, normalizeStatus } from "@/components/Status";
import { NewSession } from "@/components/NewSession";

// 会话浏览器：搜索（/ 聚焦）、项目分组（目录最后两级，悬停完整路径，按最近更新排序）、
// 状态/来源/子 agent/只看错误筛选、错误事件数、待答项琥珀点、空状态；窗口聚焦与手动刷新时重载。

type StatusFilter = "all" | "running" | "need" | "idle" | "archived";
const statusFilters: { v: StatusFilter; l: string }[] = [
  { v: "all", l: zh.list.all },
  { v: "running", l: statusLabel("running") },
  { v: "need", l: statusLabel("need") },
  { v: "idle", l: statusLabel("idle") },
  { v: "archived", l: statusLabel("archived") },
];
const origins = LIST_ORIGINS;
const activeLabels: Record<ActiveWithin, string> = {
  "3d": zh.list.active3d,
  "7d": zh.list.active7d,
  "30d": zh.list.active30d,
  all: zh.list.activeAll,
};

function Chip({ on, onClick, children }: { on: boolean; onClick: () => void; children: React.ReactNode }) {
  return (
    <button
      type="button"
      aria-pressed={on}
      onClick={onClick}
      className={cn(
        "rounded-full border px-2.5 py-0.5 text-xs transition-colors",
        on ? "border-transparent bg-accent-soft text-foreground" : "border-border text-ink-2 hover:text-foreground",
      )}
    >
      {children}
    </button>
  );
}

/** 会话项的展示状态：有待答项=need；运行中=running；否则用会话状态。 */
export function sessionDisplayStatus(item: SessionListItem): StatusFilter {
  const h = hostInfo(item.host);
  const phase = h.frontend?.phase;
  const pending = (h.pending ?? []).some((p) => !p.state || p.state === "open") || phase === "waiting";
  if (pending) return "need";
  if (item.status === "running" || (h.kind === "web_self" && phase === "turn")) return "running";
  if (item.status === "archived") return "archived";
  return "idle";
}

function normPath(p: string): string {
  return p.replace(/\\/g, "/").replace(/\/+$/, "");
}

function groupKey(cwd: string): string {
  return normPath(cwd);
}

/** 按项目分组会话；已知项目用 /api/projects 的顺序（按最近更新排序），其余目录按 cwd 自建分组。 */
export function groupSessions(projects: Project[], sessions: SessionListItem[]): { path: string; label: string; sessions: SessionListItem[]; running: boolean }[] {
  const byCwd = new Map<string, SessionListItem[]>();
  for (const s of sessions) {
    const k = groupKey(s.cwd || "");
    byCwd.set(k, [...(byCwd.get(k) ?? []), s]);
  }
  const groups: { path: string; label: string; sessions: SessionListItem[]; running: boolean; order: number }[] = [];
  const seen = new Set<string>();
  const sortedProjects = [...projects].sort((a, b) => Date.parse(b.updated_at) - Date.parse(a.updated_at));
  let order = 0;
  for (const p of sortedProjects) {
    const k = groupKey(p.cwd);
    seen.add(k);
    const list = byCwd.get(k) ?? [];
    if (list.length === 0) continue;
    groups.push({
      path: p.cwd,
      label: projectLabel(p.cwd),
      sessions: list,
      running: list.some((s) => sessionDisplayStatus(s) === "running"),
      order: order++,
    });
  }
  for (const [k, list] of byCwd) {
    if (seen.has(k)) continue;
    const latest = list.reduce((m, s) => Math.max(m, Date.parse(s.updated_at) || 0), 0);
    groups.push({
      path: list[0].cwd || k,
      label: projectLabel(list[0].cwd || k),
      sessions: list,
      running: list.some((s) => sessionDisplayStatus(s) === "running"),
      order: latest,
    });
  }
  // 已知项目按接口给出的最近更新顺序；未知目录按最近会话时间倒序排在后面
  const known = groups.filter((g) => sortedProjects.some((p) => groupKey(p.cwd) === groupKey(g.path)));
  const extra = groups.filter((g) => !known.includes(g)).sort((a, b) => b.order - a.order);
  return [...known, ...extra].map(({ order: _order, ...g }) => g);
}

export function SessionList({ onPick, onCollapse }: { onPick?: () => void; onCollapse?: () => void }) {
  const qc = useQueryClient();
  const [q, setQ] = useState("");
  const [st, setSt] = useState<StatusFilter>("all");
  const [filter, setFilter] = useState<ListFilterState>(() => getStoredListFilter());
  const [panelOpen, setPanelOpen] = useState(false);
  // 默认只展开第一个目录分组；用户手动展开/折叠覆盖默认值并保留到本页结束
  const [openMap, setOpenMap] = useState<Record<string, boolean>>({});
  const [newOpen, setNewOpen] = useState(false);
  const qRef = useRef<HTMLInputElement>(null);

  useEffect(() => {
    setStoredListFilter(filter);
  }, [filter]);

  const filterParams = useMemo(() => listFilterQuery(filter), [filter]);
  const params = useMemo(
    () => ({
      ...filterParams,
      q: q.trim() || undefined,
      origin: filter.origin === "all" ? undefined : filter.origin,
      agents: filter.agents || undefined,
      errors: filter.onlyErrors || undefined,
    }),
    [filterParams, q, filter],
  );
  const projectsQ = useProjects(filterParams);
  const sessionsQ = useSessions(params);

  const patchFilter = (patch: Partial<ListFilterState>) => setFilter((prev) => ({ ...prev, ...patch }));

  // `/` 聚焦搜索（不在输入框/文本域/下拉里时）
  useEffect(() => {
    const f = (e: KeyboardEvent) => {
      const t = e.target as HTMLElement | null;
      const tag = t?.tagName ?? "";
      if (e.key === "/" && !/INPUT|TEXTAREA|SELECT/.test(tag) && !t?.isContentEditable) {
        e.preventDefault();
        qRef.current?.focus();
      }
    };
    window.addEventListener("keydown", f);
    return () => window.removeEventListener("keydown", f);
  }, []);

  const refresh = () => {
    void qc.invalidateQueries({ queryKey: ["sessions"] });
    void qc.invalidateQueries({ queryKey: queryKeys.projects });
  };

  const allSessions = sessionsQ.data ?? [];
  const rows = useMemo(() => {
    const needle = q.trim().toLowerCase();
    return allSessions.filter((s) => {
      if (filter.agents) return true;
      if (s.origin === "agent") return false;
      if (st !== "all" && sessionDisplayStatus(s) !== st) return false;
      if (filter.origin !== "all" && s.origin !== filter.origin) return false;
      if (filter.onlyErrors && !(s.error_count > 0)) return false;
      if (!needle) return true;
      const title = (s.title || "").toLowerCase();
      const id = s.id.toLowerCase();
      const short = (s.short_name || "").toLowerCase();
      return title.includes(needle) || id.startsWith(needle) || short.startsWith(needle);
    });
  }, [allSessions, q, st, filter]);

  const groups = useMemo(() => groupSessions(projectsQ.data ?? [], rows), [projectsQ.data, rows]);
  const filtered = q.trim() !== "" || st !== "all" || !isDefaultListFilter(filter);
  const changed = !isDefaultListFilter(filter);

  return (
    <nav aria-label="会话浏览器" className="flex h-full min-h-0 flex-col bg-card">
      <div className="flex items-center gap-2.5 px-4 pt-3.5 pb-2.5">
        <span className="size-[22px] shrink-0 rounded-md" style={{ background: "conic-gradient(from 210deg, var(--accent), var(--run), var(--accent))" }} />
        <b className="text-base tracking-wide">suga</b>
        <span className="flex-1" />
        <button
          type="button"
          onClick={() => setNewOpen(true)}
          className="rounded-ctl border border-border px-2 py-0.5 text-xs text-ink-2 hover:bg-muted hover:text-foreground"
        >
          {zh.list.newSession}
        </button>
        <button type="button" aria-label={zh.refresh} title={zh.refresh} onClick={refresh} className="grid size-7 place-items-center rounded-ctl text-ink-2 hover:bg-muted">
          <RefreshCw className="size-4" />
        </button>
        {onCollapse && (
          <button type="button" aria-label={zh.list.collapse} onClick={onCollapse} className="grid size-7 place-items-center rounded-ctl text-ink-2 hover:bg-muted">
            <PanelLeftClose className="size-4" />
          </button>
        )}
      </div>
      <div className="relative mx-3 mb-2">
        <Search className="pointer-events-none absolute top-2.5 left-2.5 size-3.5 text-ink-3" />
        <Input
          ref={qRef}
          aria-label={zh.list.searchPlaceholder}
          placeholder={zh.list.searchPlaceholder}
          value={q}
          onChange={(e) => setQ(e.target.value)}
          className="pl-8"
        />
        <kbd className="absolute top-1.5 right-2">/</kbd>
      </div>
      <div className="flex items-start gap-1.5 px-3 pb-1.5">
        <div className="flex flex-1 flex-wrap gap-1.5" role="group" aria-label={zh.list.filterStatus}>
          {statusFilters.map((s) => (
            <Chip key={s.v} on={st === s.v} onClick={() => setSt(s.v)}>
              {s.l}
            </Chip>
          ))}
        </div>
        <div className="relative">
          <button
            type="button"
            aria-label={zh.list.filter}
            aria-expanded={panelOpen}
            title={changed ? zh.list.filterActive : zh.list.filter}
            onClick={() => setPanelOpen((v) => !v)}
            className={cn(
              "relative grid size-7 place-items-center rounded-ctl border border-border text-ink-2 hover:bg-muted hover:text-foreground",
              panelOpen && "bg-muted text-foreground",
            )}
          >
            <SlidersHorizontal className="size-3.5" />
            {changed && <span data-testid="filter-dot" title={zh.list.filterActive} className="absolute top-0.5 right-0.5 size-1.5 rounded-full bg-accent" />}
          </button>
          {panelOpen && (
            <div
              role="dialog"
              aria-label={zh.list.filterPanel}
              className="absolute top-8 right-0 z-30 grid w-60 gap-2.5 rounded-panel border border-border bg-card p-3 text-xs shadow-lg"
            >
              <label className="grid gap-1 text-ink-2">
                <span>{zh.list.activeWithin}</span>
                <select
                  aria-label={zh.list.activeWithin}
                  value={filter.activeWithin}
                  onChange={(e) => patchFilter({ activeWithin: e.target.value as ActiveWithin })}
                  className="h-7 rounded-ctl border border-border bg-sunken px-2 text-xs text-foreground"
                >
                  {ACTIVE_WITHIN_OPTIONS.map((a) => (
                    <option key={a} value={a}>
                      {activeLabels[a]}
                    </option>
                  ))}
                </select>
              </label>
              <label className="inline-flex items-center gap-2 text-ink-2">
                <input
                  type="checkbox"
                  aria-label={zh.list.showRun}
                  className="accent-[var(--accent)]"
                  checked={filter.showRun}
                  onChange={(e) => patchFilter({ showRun: e.target.checked })}
                />
                {zh.list.showRun}
              </label>
              <label className="grid gap-1 text-ink-2">
                <span>{zh.list.filterOrigin}</span>
                <select
                  aria-label={zh.list.filterOrigin}
                  value={filter.origin}
                  onChange={(e) => patchFilter({ origin: e.target.value as (typeof origins)[number] })}
                  className="h-7 rounded-ctl border border-border bg-sunken px-2 text-xs text-foreground"
                >
                  {origins.map((o) => (
                    <option key={o} value={o}>
                      {o === "all" ? zh.list.allOrigins : `${zh.list.filterOrigin} ${originLabel(o)}`}
                    </option>
                  ))}
                </select>
              </label>
              <label className="inline-flex items-center gap-2 text-ink-2">
                <input
                  type="checkbox"
                  aria-label={zh.list.showAgents}
                  className="accent-[var(--accent)]"
                  checked={filter.agents}
                  onChange={(e) => patchFilter({ agents: e.target.checked })}
                />
                {zh.list.showAgents}
              </label>
              <label className="inline-flex items-center gap-2 text-ink-2">
                <input
                  type="checkbox"
                  aria-label={zh.list.onlyErrors}
                  className="accent-[var(--accent)]"
                  checked={filter.onlyErrors}
                  onChange={(e) => patchFilter({ onlyErrors: e.target.checked })}
                />
                {zh.list.onlyErrors}
              </label>
              <button
                type="button"
                onClick={() => setFilter({ ...DEFAULT_LIST_FILTER })}
                className="justify-self-start rounded-ctl border border-border px-2 py-0.5 text-ink-2 hover:bg-muted hover:text-foreground"
              >
                {zh.list.resetDefault}
              </button>
            </div>
          )}
        </div>
      </div>
      <div className="min-h-0 flex-1 overflow-auto px-1.5 pb-4">
        {sessionsQ.isLoading && <p className="px-3 py-4 text-xs text-ink-3">{zh.loading}</p>}
        {!sessionsQ.isLoading && rows.length === 0 && (
          <p className="px-3 py-6 text-xs text-ink-3">{filtered ? zh.list.emptyFiltered : zh.emptyNoSessions}</p>
        )}
        {groups.map((g, idx) => {
          const key = groupKey(g.path);
          const isOpen = openMap[key] ?? idx === 0;
          return (
            <section key={key} className="mt-1">
              <button
                type="button"
                aria-expanded={isOpen}
                title={g.path}
                onClick={() => setOpenMap({ ...openMap, [key]: !isOpen })}
                className="flex w-full items-center gap-2 rounded-ctl px-2.5 py-1.5 text-left text-ink-2 hover:bg-muted"
              >
                <ChevronRight className={cn("size-3.5 text-ink-3 transition-transform duration-150", isOpen && "rotate-90")} />
                <span className="min-w-0 flex-1 truncate font-semibold text-foreground">{g.label}</span>
                {g.running && (
                  <span className="flex items-center gap-1 text-xs text-run">
                    <span className="size-1.5 rounded-full bg-run" />
                    {statusLabel("running")}
                  </span>
                )}
                <span className="font-mono text-xs text-ink-3">{g.sessions.length}</span>
              </button>
              {isOpen && (
                <ul className="pl-3">
                  {g.sessions.map((s) => {
                    const display = sessionDisplayStatus(s);
                    const pending = display === "need";
                    return (
                      <li key={s.id}>
                        <a
                          href={sessionHash(s.id, "conversation")}
                          onClick={onPick}
                          className={cn("grid grid-cols-[14px_1fr_auto] gap-x-2 gap-y-0.5 rounded-ctl border px-2.5 py-1.5 hover:bg-muted", "border-transparent")}
                        >
                          <span className="row-span-2 mt-1.5">
                            <StatusIcon status={display === "need" ? "need" : display} />
                          </span>
                          <span className="truncate text-[13px]">{s.title || s.id}</span>
                          <span className="text-xs whitespace-nowrap text-ink-3">{relTime(s.updated_at)}</span>
                          <span className="col-span-2 flex flex-wrap items-center gap-2 text-xs text-ink-3">
                            {s.origin && <span className="rounded border border-border px-1.5 font-mono text-[11px]">{originLabel(s.origin)}</span>}
                            {(s.children ?? 0) > 0 && (
                              <span className="flex items-center gap-0.5">
                                <GitBranch className="size-3" />
                                {s.children}
                              </span>
                            )}
                            {(s.error_count ?? 0) > 0 && (
                              <span className="flex items-center gap-0.5 text-fail" title={zh.list.errorEvents(s.error_count)}>
                                <AlertTriangle className="size-3" />
                                {s.error_count}
                              </span>
                            )}
                            {pending && (
                              <span className="flex items-center gap-1 text-need">
                                <span className="size-1.5 rounded-full bg-need" />
                                {zh.list.pending}
                              </span>
                            )}
                            {s.status === "archived" && <span className="sr-only">{statusLabel("archived")}</span>}
                          </span>
                        </a>
                      </li>
                    );
                  })}
                </ul>
              )}
            </section>
          );
        })}
      </div>
      {newOpen && (
        <NewSession
          open={newOpen}
          onClose={() => setNewOpen(false)}
          defaultCwd={projectsQ.data?.[0]?.cwd}
          onCreated={(id) => {
            setNewOpen(false);
            onPick?.();
            window.location.hash = sessionHash(id, "conversation");
          }}
        />
      )}
    </nav>
  );
}

// 供外面判断展示状态（保留 normalizeStatus 复用）
export const listStatusIconClass = (s: SessionListItem) => normalizeStatus(sessionDisplayStatus(s));
