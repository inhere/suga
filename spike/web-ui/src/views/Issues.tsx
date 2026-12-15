import { useState } from "react";
import { useNavigate } from "@tanstack/react-router";
import { Ban, CircleX, GitBranch, OctagonX, RefreshCw, TriangleAlert, Wrench } from "lucide-react";
import type { Session } from "@/types";
import { buildIssues, issueCatLabel, issueTotal, type IssueCat } from "@/derive";
import { fmtMs } from "@/lib/format";
import { cn } from "@/lib/utils";
import { setState } from "@/store";
import { Button } from "@/components/ui/button";

const catIcon: Record<IssueCat, { Icon: typeof Wrench; cls: string }> = {
  tool: { Icon: Wrench, cls: "text-fail" }, model: { Icon: CircleX, cls: "text-fail" }, retry: { Icon: RefreshCw, cls: "text-need" },
  denial: { Icon: Ban, cls: "text-fail" }, interrupt: { Icon: OctagonX, cls: "text-fail" }, other: { Icon: TriangleAlert, cls: "text-need" },
};
const cats = Object.keys(issueCatLabel) as IssueCat[];

// 问题视图：按类别分组，点一条跳到时间线对应行并打开检查器
export function Issues({ session }: { session: Session }) {
  const nav = useNavigate();
  const [withAgents, setWith] = useState(false);
  const [cat, setCat] = useState<IssueCat | "all">("all");
  const [openKey, setOpenKey] = useState<string | null>(null);
  const all = buildIssues(session, withAgents);
  const list = all.filter((i) => cat === "all" || i.cat === cat);
  const count = (c: IssueCat) => all.filter((i) => i.cat === c).reduce((n, i) => n + i.count, 0);
  const sid = session.meta.id;

  const toTimeline = (rowId: string) => {
    setState({ selected: { sid, id: rowId } });
    void nav({ to: "/s/$id/$view", params: { id: sid, view: "timeline" }, search: { ev: rowId } });
  };
  const toConv = (turn: number, itemId: string) => {
    void nav({ to: "/s/$id/$view", params: { id: sid, view: "conversation" } });
    setTimeout(() => { const el = document.getElementById(`item-${itemId}`) ?? document.getElementById(`turn-${turn}`); el?.scrollIntoView({ block: "center" }); }, 80);
  };

  return (
    <div className="px-6 py-4 max-md:px-3">
      <div className="mb-3 flex flex-wrap items-center gap-2">
        <button type="button" aria-pressed={cat === "all"} onClick={() => setCat("all")} className={cn("rounded-ctl border px-3 py-1.5 text-left", cat === "all" ? "border-accent/50 bg-accent-soft" : "border-border bg-card")}><div className="text-xs text-ink-3">全部</div><div className="font-mono text-base">{issueTotal(all)}</div></button>
        {cats.map((c) => {
          const { Icon, cls } = catIcon[c];
          return <button key={c} type="button" aria-pressed={cat === c} onClick={() => setCat(c)} className={cn("rounded-ctl border px-3 py-1.5 text-left", cat === c ? "border-accent/50 bg-accent-soft" : "border-border bg-card")}><div className="flex items-center gap-1 text-xs text-ink-3"><Icon className={cn("size-3", cls)} />{issueCatLabel[c]}</div><div className={cn("font-mono text-base", count(c) ? "" : "text-ink-3")}>{count(c)}</div></button>;
        })}
        <label className="ml-auto inline-flex items-center gap-1.5 text-xs text-ink-2"><input type="checkbox" className="accent-[var(--accent)]" checked={withAgents} onChange={(e) => setWith(e.target.checked)} />含子 agent 会话</label>
      </div>
      {list.length === 0 ? <p className="py-12 text-center text-ink-3">这个会话没有记录到错误。</p> : (
        <ul className="m-0 grid list-none gap-1.5 p-0">
          {list.map((i) => {
            const { Icon, cls } = catIcon[i.cat], open = openKey === i.key;
            return (
              <li key={i.key} className="rounded-ctl border border-border bg-card">
                <div className="flex flex-wrap items-center gap-2 px-3 py-2 text-[13px]">
                  <Icon className={cn("size-4 shrink-0", cls)} aria-label={issueCatLabel[i.cat]} />
                  <span className="w-12 font-mono text-xs text-ink-3">回合 {i.turn}</span>
                  <span className="text-xs text-ink-2">{issueCatLabel[i.cat]}</span>
                  <b className="font-mono text-xs">{i.subject}</b>
                  {i.sub && <span className="inline-flex items-center gap-1 rounded bg-muted px-1.5 text-xs text-ink-2"><GitBranch className="size-3" />{i.sub}</span>}
                  <span className="min-w-0 flex-1 truncate font-mono text-xs text-fail" title={i.first}>{i.first}</span>
                  {i.count > 1 && <button type="button" aria-expanded={open} onClick={() => setOpenKey(open ? null : i.key)} className="rounded-full bg-fail-soft px-2 text-xs text-fail">×{i.count}</button>}
                  {i.ms != null && <span className="font-mono text-xs text-ink-3">{fmtMs(i.ms)}</span>}
                  <Button size="xs" variant="outline" onClick={() => toTimeline(i.rowIds[0])}>在时间线中查看</Button>
                  {!i.sub && <Button size="xs" variant="ghost" onClick={() => toConv(i.turn, i.itemIds[0])}>在对话中查看</Button>}
                </div>
                {(i.extra || open) && (
                  <div className="border-t border-border px-3 py-1.5 text-xs text-ink-2">
                    {i.extra && <div className="font-mono">{i.extra}</div>}
                    {open && i.rowIds.map((r, k) => <div key={r} className="font-mono text-ink-3">第 {k + 1} 次 · {r} · {i.first}</div>)}
                  </div>
                )}
              </li>
            );
          })}
        </ul>
      )}
    </div>
  );
}
