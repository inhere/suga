import { useEffect, useMemo, useState } from "react";
import { Copy, ExternalLink, X } from "lucide-react";
import { useEntryBody, useTrace } from "@/api/query";
import type { TraceViewEntry, TraceViewEvent } from "@/api/types";
import { zh } from "@/i18n/zh";
import { fmtMs, kb } from "@/lib/format";
import { fullTime } from "@/lib/time";
import { cn } from "@/lib/utils";
import { bodyHash, sessionHash } from "@/layout/nav";
import { selectEntry, selectEvent, type InspectorSelection } from "@/layout/ui-store";
import { Button } from "@/components/ui/button";
import { Badge } from "@/components/ui/badge";
import { toolIcon } from "@/components/ToolRow";

// 检查器：工具条目显示参数/结果/原始 JSON；结果按需拉全文（/entries/{seq}/body），
// 可在新标签打开纯文本路由；全文超过 200KB 时按 64KB 分块追加显示。
// 选中事件时显示事件 attrs 与关联条目。

const TABS = ["args", "result", "raw"] as const;
type Tab = (typeof TABS)[number];
const tabLabel: Record<Tab, string> = { args: zh.inspector.args, result: zh.inspector.result, raw: zh.inspector.raw };
const CHUNK = 64 * 1024;
const BIG = 200 * 1024;

function copyText(t: string): void {
  try {
    void navigator.clipboard?.writeText(t)?.catch(() => {});
  } catch {
    // 忽略
  }
}

function EntryRaw({ entry }: { entry: TraceViewEntry }) {
  const raw = entry.raw ?? entry;
  return <pre className="rounded-ctl border border-border bg-sunken p-3 font-mono text-xs whitespace-pre-wrap">{JSON.stringify(raw, null, 2)}</pre>;
}

function EntryTabs({ sessionId, entry }: { sessionId: string; entry: TraceViewEntry }) {
  const [tab, setTab] = useState<Tab>("args");
  const [chunks, setChunks] = useState(1);
  const resultRequested = tab === "result";
  const bodyQ = useEntryBody(sessionId, resultRequested ? entry.seq : undefined);
  const body = bodyQ.data;
  const fullText = body?.content || body?.reasoning || entry.content || "";
  const fullLen = body?.full_len ?? fullText.length;
  const big = fullText.length > BIG;
  const shownText = big ? fullText.slice(0, chunks * CHUNK) : fullText;
  const shownBytes = big ? Math.min(fullText.length, chunks * CHUNK) : fullText.length;
  const canLoadMore = big && chunks * CHUNK < fullText.length;

  useEffect(() => {
    setTab("args");
    setChunks(1);
  }, [entry.seq]);

  const openPlain = () => {
    window.open(`${window.location.pathname}${window.location.search}${bodyHash(sessionId, entry.seq)}`, "_blank", "noopener,noreferrer");
  };

  return (
    <>
      <div role="tablist" aria-label={zh.inspector.tablist} className="flex gap-1 border-b border-border px-3">
        {TABS.map((t) => (
          <button
            key={t}
            type="button"
            role="tab"
            aria-selected={tab === t}
            onClick={() => setTab(t)}
            className={cn("border-b-2 px-2.5 py-1.5 text-[13px]", tab === t ? "border-accent text-foreground" : "border-transparent text-ink-2")}
          >
            {tabLabel[t]}
          </button>
        ))}
      </div>
      <div className="min-h-0 flex-1 overflow-auto p-4">
        {tab === "args" && (
          <>
            {entry.args !== undefined ? (
              <pre className="rounded-ctl border border-border bg-sunken p-3 font-mono text-xs whitespace-pre-wrap">{JSON.stringify(entry.args, null, 2)}</pre>
            ) : (
              <p className="text-xs text-ink-3">{zh.conversation.noOutput}</p>
            )}
          </>
        )}
        {tab === "result" && (
          <>
            {entry.is_error && <p className="mb-2 font-mono text-xs text-fail">{entry.content?.split("\n")[0]}</p>}
            {bodyQ.isLoading && <p className="text-xs text-ink-3">{zh.inspector.loadingBody}</p>}
            {bodyQ.isError && <p className="text-xs text-fail">{(bodyQ.error as Error)?.message || zh.errors.internal}</p>}
            <pre className="rounded-ctl border border-border bg-sunken p-3 font-mono text-xs leading-relaxed whitespace-pre-wrap">
              {shownText || zh.conversation.noOutput}
            </pre>
            <div className="mt-2 flex flex-wrap items-center gap-2 text-xs text-ink-3">
              <span>
                {big ? zh.inspector.shown(kb(shownBytes), kb(fullLen)) : `${zh.inspector.fullBody} ${kb(fullLen)}`}
              </span>
              {canLoadMore && (
                <Button size="xs" variant="outline" onClick={() => setChunks((c) => c + 1)}>
                  {zh.inspector.loadMore}
                </Button>
              )}
              {body?.truncated && <span className="text-need">{zh.inspector.bodyTruncated}</span>}
              <Button size="xs" variant="ghost" onClick={() => copyText(fullText)}>
                <Copy />
                {zh.inspector.copy}
              </Button>
              <Button size="xs" variant="ghost" onClick={openPlain}>
                <ExternalLink />
                {zh.inspector.openPlain}
              </Button>
            </div>
          </>
        )}
        {tab === "raw" && <EntryRaw entry={entry} />}
      </div>
    </>
  );
}

function taskLauncher(events: TraceViewEvent[], taskName: string): TraceViewEvent | undefined {
  // 旧页面 traceweb.html 的 starters：attrs.task_id 指向任务的事件；有多条时取最后一条。
  let hit: TraceViewEvent | undefined;
  for (const e of events) {
    const tid = (e.attrs ?? {}).task_id;
    if (typeof tid === "string" && tid === taskName) hit = e;
  }
  return hit;
}

function taskEventOf(events: TraceViewEvent[], taskId: string): TraceViewEvent | undefined {
  // 旧页面的 tasks：任务事件的名字就是任务 id。
  return events.find((e) => e.kind === "task" && e.name === taskId);
}

function EventDetail({ sessionId, event, events }: { sessionId: string; event: TraceViewEvent; events: TraceViewEvent[] }) {
  const attrs = event.attrs ?? {};
  const child = (["child_session_id", "agent_session_id", "session_id"] as const).map((k) => attrs[k]).find((v): v is string => typeof v === "string" && !!v);
  // 后台任务与启动它的调用之间的双向链接（attrs.task_id <-> task 事件名）。
  const launcher = event.kind === "task" ? taskLauncher(events, event.name) : undefined;
  const taskId = typeof attrs.task_id === "string" ? attrs.task_id : "";
  const task = taskId ? taskEventOf(events, taskId) : undefined;
  const jump = (targetId: number) => (e: React.MouseEvent) => {
    e.preventDefault();
    selectEvent(sessionId, targetId);
    document.getElementById(`row-${targetId}`)?.scrollIntoView?.({ block: "center" });
  };
  return (
    <div className="min-h-0 flex-1 overflow-auto p-4 text-[13px]">
      <dl className="mb-3 grid grid-cols-[80px_1fr] gap-y-1.5 text-xs">
        <dt className="text-ink-3">kind</dt>
        <dd className="font-mono">{event.kind}</dd>
        <dt className="text-ink-3">name</dt>
        <dd className="font-mono">{event.name}</dd>
        {event.status && (
          <>
            <dt className="text-ink-3">status</dt>
            <dd>{event.status}</dd>
          </>
        )}
        <dt className="text-ink-3">时间</dt>
        <dd>{fullTime(event.start)}</dd>
        <dt className="text-ink-3">耗时</dt>
        <dd className="font-mono">{fmtMs(event.duration_ms)}</dd>
        {event.ttft_ms ? (
          <>
            <dt className="text-ink-3">TTFT</dt>
            <dd className="font-mono">{fmtMs(event.ttft_ms)}</dd>
          </>
        ) : null}
        {event.kind === "model" && (
          <>
            <dt className="text-ink-3">tokens</dt>
            <dd className="font-mono">
              入 {event.input_tokens ?? 0} · 缓存 {event.cache_read_tokens ?? 0} · 出 {event.output_tokens ?? 0}
            </dd>
          </>
        )}
      </dl>
      {(launcher || task) && (
        <div className="mb-3 flex flex-wrap gap-3 text-xs">
          {launcher && (
            <a href={sessionHash(sessionId, "timeline", { ev: String(launcher.id) })} onClick={jump(launcher.id)} className="text-accent hover:underline">
              {zh.conversation.jumpLauncher}
            </a>
          )}
          {task && (
            <a href={sessionHash(sessionId, "timeline", { ev: String(task.id) })} onClick={jump(task.id)} className="text-accent hover:underline">
              {zh.inspector.jumpTask}
            </a>
          )}
        </div>
      )}
      {event.error && <pre className="mb-3 rounded-ctl border border-fail/40 bg-fail-soft p-3 font-mono text-xs whitespace-pre-wrap text-fail">{event.error}</pre>}
      {(event.entries ?? []).length > 0 && (
        <>
          <p className="mb-1 text-xs text-ink-3">关联条目</p>
          <div className="mb-3 flex flex-wrap gap-1.5">
            {(event.entries ?? []).map((seq) => (
              <Button key={seq} size="xs" variant="outline" onClick={() => selectEntry(sessionId, seq)}>
                #{seq}
              </Button>
            ))}
          </div>
        </>
      )}
      {child && (
        <>
          <p className="mb-1 text-xs text-ink-3">{zh.inspector.childSession}</p>
          <a href={sessionHash(child, "conversation")} className="mb-3 inline-block font-mono text-xs text-accent hover:underline">
            {child}
          </a>
        </>
      )}
      <p className="mb-1 text-xs text-ink-3">{zh.inspector.attributes}</p>
      <pre className="rounded-ctl border border-border bg-sunken p-3 font-mono text-xs whitespace-pre-wrap">{JSON.stringify(attrs, null, 2)}</pre>
    </div>
  );
}

export function Inspector({
  sessionId,
  selection,
  onClose,
}: {
  sessionId: string;
  selection: InspectorSelection;
  onClose: () => void;
}) {
  const traceQ = useTrace(sessionId, {});
  const entries = traceQ.data?.entries ?? [];
  const events = traceQ.data?.events ?? [];
  const entry = useMemo(
    () => (selection.kind === "entry" ? entries.find((e) => e.seq === Number(selection.id)) : undefined),
    [entries, selection],
  );
  const event = useMemo(
    () => (selection.kind === "event" ? events.find((e) => String(e.id) === selection.id) : undefined),
    [events, selection],
  );

  const title = entry ? `${entry.tool || entry.type} #${entry.seq}` : event ? `${event.kind} · ${event.name}` : zh.inspector.notFound;

  return (
    <aside aria-label={zh.inspector.title} className="flex h-full min-h-0 flex-col border-l border-border bg-card">
      <div className="flex items-center gap-2 border-b border-border px-4 py-3">
        {entry?.tool && toolIcon(entry.tool)}
        <b className="min-w-0 flex-1 truncate font-mono text-[13px]">{title}</b>
        {entry && (
          <Badge tone={entry.is_error ? "fail" : "done"}>
            {entry.is_error ? zh.conversation.statusFail : zh.conversation.statusOk}
          </Badge>
        )}
        <button type="button" aria-label={zh.inspector.close} onClick={onClose} className="grid size-7 place-items-center rounded-ctl text-ink-2 hover:bg-muted">
          <X className="size-4" />
        </button>
      </div>
      {traceQ.isLoading && <p className="p-4 text-xs text-ink-3">{zh.loading}</p>}
      {entry && <EntryTabs sessionId={sessionId} entry={entry} />}
      {!entry && event && <EventDetail sessionId={sessionId} event={event} events={events} />}
      {!entry && !event && !traceQ.isLoading && <p className="p-4 text-xs text-ink-3">{zh.inspector.notFound}</p>}
    </aside>
  );
}
