import { useState } from "react";
import { Ban, CircleX, GitBranch, OctagonX, RefreshCw, TriangleAlert, Wrench } from "lucide-react";
import { useEvents, useIssues } from "@/api/query";
import type { Issue, IssueReport, SessionEvent } from "@/api/types";
import { zh } from "@/i18n/zh";
import { clockTime, fullTime } from "@/lib/time";
import { cn } from "@/lib/utils";
import { setUi, selectEvent } from "@/layout/ui-store";
import { navigateHash, sessionHash } from "@/layout/nav";
import { turnNumbers } from "@/components/conversation-model";
import { Button } from "@/components/ui/button";

// 问题视图：顶部按类别的计数（工具失败含 shell 非 0 退出、模型调用失败、模型重试、拒绝、中断、其他），
// 点击类别筛选；列表按类别分组、默认按时间；每行可展开每一次，可跳时间线打开检查器或回对话。

interface DisplayCat {
  key: string;
  cats: string[];
  Icon: typeof Wrench;
  cls: string;
  label: string;
}

const DISPLAY: DisplayCat[] = [
  { key: "tool_failed", cats: ["tool_failed", "shell_exit"], Icon: Wrench, cls: "text-fail", label: zh.issueCategory.tool_failed },
  { key: "model_failed", cats: ["model_failed"], Icon: CircleX, cls: "text-fail", label: zh.issueCategory.model_failed },
  { key: "model_retry", cats: ["model_retry"], Icon: RefreshCw, cls: "text-need", label: zh.issueCategory.model_retry },
  { key: "denial", cats: ["denial"], Icon: Ban, cls: "text-fail", label: zh.issueCategory.denial },
  { key: "interrupted", cats: ["interrupted"], Icon: OctagonX, cls: "text-fail", label: zh.issueCategory.interrupted },
  { key: "other", cats: ["other"], Icon: TriangleAlert, cls: "text-need", label: zh.issueCategory.other },
];

const catStyle = (category: string) => DISPLAY.find((d) => d.cats.includes(category)) ?? DISPLAY[DISPLAY.length - 1];

function catLabel(category: string): string {
  return (zh.issueCategory as Record<string, string>)[category] ?? category;
}

/** 某显示类别的问题数（合并前，按 counts 求和）。 */
export function categoryCount(report: IssueReport | undefined, d: DisplayCat): number {
  if (!report?.counts) return 0;
  return d.cats.reduce((n, c) => n + ((report.counts as Record<string, number>)[c] ?? 0), 0);
}

function issueDetail(i: Issue): string {
  const bits: string[] = [];
  if (i.exit_code !== undefined) bits.push(zh.issues.exit(i.exit_code));
  if (i.category === "model_failed") bits.push(zh.issues.attempt(i.attempt ?? 1, i.fallback));
  if (i.category === "model_retry") {
    bits.push(zh.issues.retries((i.first_line ?? "").replace(/^retries=/, "") || "0"));
    bits.push(zh.issues.wait(((i.retry_wait_ms ?? 0) / 1000).toFixed(1), i.retry_reason ?? ""));
  }
  return bits.filter(Boolean).join(" · ");
}

export function Issues({ sessionId }: { sessionId: string }) {
  const [withAgents, setWithAgents] = useState(false);
  const [cat, setCat] = useState<string>("all");
  const [openKey, setOpenKey] = useState<string | null>(null);
  const issuesQ = useIssues(sessionId, withAgents);
  const eventsQ = useEvents(sessionId, {});
  const report = issuesQ.data;
  const nums = turnNumbers(eventsQ.data ?? []);

  const all = report?.issues ?? [];
  const list = all.filter((i) => cat === "all" || catStyle(i.category).key === cat);
  const total = report?.total ?? 0;

  const toTimeline = (eventId: number | undefined) => {
    const ev = eventId !== undefined ? String(eventId) : undefined;
    if (ev) selectEvent(sessionId, ev);
    navigateHash(sessionHash(sessionId, "timeline", ev ? { ev } : undefined));
  };
  const toConversation = (i: Issue) => {
    if (i.turn_id) setUi({ focusTurn: { sessionId, turnId: i.turn_id } });
    navigateHash(sessionHash(sessionId, "conversation"));
  };

  if (issuesQ.isLoading) return <p className="p-6 text-sm text-ink-3">{zh.loading}</p>;
  if (issuesQ.isError) return <p className="p-6 text-sm text-fail">{(issuesQ.error as Error)?.message || zh.errors.internal}</p>;

  const groups = cat === "all" ? DISPLAY.map((d) => ({ d, items: list.filter((i) => catStyle(i.category).key === d.key) })).filter((g) => g.items.length > 0) : [{ d: DISPLAY.find((d) => d.key === cat)!, items: list }];

  return (
    <div className="px-6 py-4 max-md:px-3">
      <div className="mb-3 flex flex-wrap items-center gap-2">
        <button
          type="button"
          aria-pressed={cat === "all"}
          onClick={() => setCat("all")}
          className={cn("rounded-ctl border px-3 py-1.5 text-left", cat === "all" ? "border-accent/50 bg-accent-soft" : "border-border bg-card")}
        >
          <div className="text-xs text-ink-3">{zh.issues.all}</div>
          <div className="font-mono text-base">{total}</div>
        </button>
        {DISPLAY.map((d) => {
          const n = categoryCount(report, d);
          return (
            <button
              key={d.key}
              type="button"
              aria-pressed={cat === d.key}
              onClick={() => setCat(d.key)}
              className={cn("rounded-ctl border px-3 py-1.5 text-left", cat === d.key ? "border-accent/50 bg-accent-soft" : "border-border bg-card")}
            >
              <div className="flex items-center gap-1 text-xs text-ink-3">
                <d.Icon className={cn("size-3", d.cls)} />
                {d.label}
              </div>
              <div className={cn("font-mono text-base", n ? "" : "text-ink-3")}>{n}</div>
            </button>
          );
        })}
        <label className="ml-auto inline-flex items-center gap-1.5 text-xs text-ink-2">
          <input type="checkbox" className="accent-[var(--accent)]" checked={withAgents} onChange={(e) => setWithAgents(e.target.checked)} />
          {zh.issues.includeAgents}
        </label>
      </div>
      {total === 0 ? (
        <p className="py-12 text-center text-ink-3">{zh.emptyNoIssues}</p>
      ) : list.length === 0 ? (
        <p className="py-12 text-center text-ink-3">{zh.list.emptyFiltered}</p>
      ) : (
        <div className="grid gap-4">
          {groups.map(({ d, items }) => (
            <section key={d.key} aria-label={d.label}>
              <h2 className="m-0 mb-1.5 flex items-center gap-1.5 text-xs font-semibold text-ink-2">
                <d.Icon className={cn("size-3.5", d.cls)} />
                {d.label}
                <span className="font-mono text-ink-3">{categoryCount(report, d)}</span>
              </h2>
              <ul className="m-0 grid list-none gap-1.5 p-0">
                {items.map((i, idx) => {
                  const style = catStyle(i.category);
                  const key = `${i.category}-${i.turn_id ?? ""}-${i.event_ids?.[0] ?? idx}-${i.object}`;
                  const open = openKey === key;
                  const detail = issueDetail(i);
                  const tid = i.turn_id ? nums.get(i.turn_id) : undefined;
                  return (
                    <li key={key} className="rounded-ctl border border-border bg-card">
                      <div className="flex flex-wrap items-center gap-2 px-3 py-2 text-[13px]">
                        <style.Icon className={cn("size-4 shrink-0", style.cls)} aria-label={catLabel(i.category)} />
                        <span className="font-mono text-xs text-ink-3">{clockTime(i.at)}</span>
                        <span className="w-14 font-mono text-xs text-ink-3">{tid ? zh.issues.turn(String(tid)) : "-"}</span>
                        <span className="text-xs text-ink-2">{catLabel(i.category)}</span>
                        <b className="font-mono text-xs">{i.object}</b>
                        <span className="min-w-0 flex-1 truncate font-mono text-xs text-fail" title={fullTime(i.at)}>
                          {i.first_line}
                        </span>
                        {(i.count ?? 1) > 1 && (
                          <button
                            type="button"
                            aria-expanded={open}
                            onClick={() => setOpenKey(open ? null : key)}
                            className="rounded-full bg-fail-soft px-2 text-xs text-fail"
                          >
                            {zh.issues.times(i.count)}
                          </button>
                        )}
                        <Button size="xs" variant="outline" onClick={() => toTimeline(i.event_ids?.[0])}>
                          {zh.issues.viewTimeline}
                        </Button>
                        <Button size="xs" variant="ghost" onClick={() => toConversation(i)}>
                          {zh.issues.viewConversation}
                        </Button>
                      </div>
                      {(detail || open) && (
                        <div className="border-t border-border px-3 py-1.5 text-xs text-ink-2">
                          {detail && <div className="font-mono">{detail}</div>}
                          {open &&
                            (i.event_ids ?? []).map((id, k) => (
                              <div key={id} className="font-mono text-ink-3">
                                {zh.issues.occurrence(k + 1, String(id))} · {i.first_line}
                              </div>
                            ))}
                        </div>
                      )}
                    </li>
                  );
                })}
              </ul>
            </section>
          ))}
        </div>
      )}
    </div>
  );
}

// 固定导出分组定义供测试复用
export { DISPLAY as issueDisplayCategories };
