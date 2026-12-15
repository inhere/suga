import { useMemo, useState } from "react";
import { Copy, ExternalLink, Link2, X } from "lucide-react";
import type { Item, Session, ToolCall } from "@/types";
import { buildRows } from "@/derive";
import { fmtMs, kb } from "@/lib/format";
import { cn } from "@/lib/utils";
import { setState } from "@/store";
import { Button } from "@/components/ui/button";
import { Badge } from "@/components/ui/badge";
import { toolIcon } from "@/components/ToolRow";

const tabs = ["参数", "结果", "原始 JSON"] as const;

// 检查器：选中工具调用时显示参数、结果全文（按需分块）、原始记录；选中其它事件时显示事件 attrs 与关联条目
export function Inspector({ session, selId, onClose }: { session: Session; selId: string; onClose: () => void }) {
  const [tab, setTab] = useState<(typeof tabs)[number]>("参数");
  const [chunks, setChunks] = useState(0); // 已按需拉取的全文块数（每块 64KB）
  const rows = useMemo(() => buildRows(session), [session]);
  const row = rows.find((r) => r.id === selId);
  const item: Item | undefined = session.turns.flatMap((t) => t.items).find((i) => i.id === selId) ?? row?.item;
  const tool = item?.kind === "tool" ? (item as ToolCall) : undefined;
  const copy = (t: string) => void navigator.clipboard?.writeText(t);
  const full = tool && (tool.fullLen ?? 0) > tool.result.length;
  const resultText = tool ? tool.result + (chunks > 0 ? "\n" + Array.from({ length: chunks * 40 }, (_, i) => `…（模拟的全文续块，第 ${i + 1} 行）`).join("\n") : "") : "";
  const raw = JSON.stringify(item ?? row, (k, v) => (k === "item" ? undefined : v), 2);
  const launcher = item?.kind === "task" && item.launchedBy;
  const task = tool?.background ? session.turns.flatMap((t) => t.items).find((i) => i.kind === "task" && i.launchedBy === tool.id) : undefined;
  const jump = (id: string) => { setState({ selected: { sid: session.meta.id, id } }); setTab("参数"); document.getElementById(`item-${id}`)?.scrollIntoView({ block: "center" }); };

  return (
    <aside aria-label="检查器" className="flex h-full min-h-0 flex-col border-l border-border bg-card">
      <div className="flex items-center gap-2 border-b border-border px-4 py-3">
        {tool && toolIcon(tool.name)}
        <b className="min-w-0 flex-1 truncate font-mono text-[13px]">{tool?.name ?? row?.name ?? "未找到"}</b>
        {tool && <Badge tone={tool.status === "error" || (tool.exitCode ?? 0) !== 0 ? "fail" : "done"}>{tool.status === "error" ? "失败" : (tool.exitCode ?? 0) !== 0 ? `退出码 ${tool.exitCode}` : "成功"} · {fmtMs(tool.ms)}</Badge>}
        <button aria-label="关闭检查器（Esc）" onClick={onClose} className="grid size-7 place-items-center rounded-ctl text-ink-2 hover:bg-muted"><X className="size-4" /></button>
      </div>
      {tool ? (
        <>
          <div role="tablist" className="flex gap-1 border-b border-border px-3">
            {tabs.map((t) => <button key={t} role="tab" aria-selected={tab === t} onClick={() => setTab(t)} className={cn("border-b-2 px-2.5 py-1.5 text-[13px]", tab === t ? "border-accent text-foreground" : "border-transparent text-ink-2")}>{t}</button>)}
          </div>
          <div className="min-h-0 flex-1 overflow-auto p-4">
            {tab === "参数" && (
              <>
                <pre className="rounded-ctl border border-border bg-sunken p-3 font-mono text-xs whitespace-pre-wrap">{tool.argsFull}</pre>
                {tool.waitMs ? <p className="mt-3 text-xs text-ink-2">审批：{tool.approval}，等待 {fmtMs(tool.waitMs)}</p> : null}
                {task && <button className="mt-3 inline-flex items-center gap-1 text-xs text-accent hover:underline" onClick={() => jump(task.id)}><Link2 className="size-3" />跳到后台任务</button>}
              </>
            )}
            {tab === "结果" && (
              <>
                {tool.error && <p className="mb-2 font-mono text-xs text-fail">{tool.error}</p>}
                <pre className="rounded-ctl border border-border bg-sunken p-3 font-mono text-xs leading-relaxed whitespace-pre-wrap">{resultText || "（无输出）"}</pre>
                <div className="mt-2 flex flex-wrap items-center gap-2 text-xs text-ink-3">
                  <span>{full ? `已显示前 ${kb(tool.result.length + chunks * 65536)}，全文共 ${kb(tool.fullLen!)}` : `全文 ${kb(tool.result.length)}`}</span>
                  {full && <Button size="xs" variant="outline" onClick={() => setChunks(chunks + 1)}>展开全文（再取 64KB）</Button>}
                  <Button size="xs" variant="ghost" onClick={() => copy(resultText)}><Copy />复制</Button>
                  <Button size="xs" variant="ghost" title="打开 #/s/<id>/body/<seq>，由页面带 token 取全文"><ExternalLink />在新标签打开纯文本</Button>
                </div>
              </>
            )}
            {tab === "原始 JSON" && <pre className="rounded-ctl border border-border bg-sunken p-3 font-mono text-xs whitespace-pre-wrap">{raw}</pre>}
          </div>
        </>
      ) : (
        <div className="min-h-0 flex-1 overflow-auto p-4 text-[13px]">
          {row && (
            <dl className="mb-3 grid grid-cols-[72px_1fr] gap-y-1.5 text-xs">
              <dt className="text-ink-3">类型</dt><dd>{row.type}</dd><dt className="text-ink-3">回合</dt><dd>{row.turn}</dd>
              <dt className="text-ink-3">耗时</dt><dd className="font-mono">{fmtMs(row.dur)}</dd>
              {row.ttft ? <><dt className="text-ink-3">TTFT</dt><dd className="font-mono">{fmtMs(row.ttft)}</dd></> : null}
              {row.src ? <><dt className="text-ink-3">turn_input</dt><dd>{row.src}</dd></> : null}
              <dt className="text-ink-3">状态</dt><dd>{row.status}</dd>
            </dl>
          )}
          {launcher && <button className="mb-3 inline-flex items-center gap-1 text-xs text-accent hover:underline" onClick={() => jump(launcher)}><Link2 className="size-3" />跳到启动它的调用</button>}
          <p className="mb-1 text-xs text-ink-3">attrs 与关联条目</p>
          <pre className="rounded-ctl border border-border bg-sunken p-3 font-mono text-xs whitespace-pre-wrap">{raw}</pre>
        </div>
      )}
    </aside>
  );
}
