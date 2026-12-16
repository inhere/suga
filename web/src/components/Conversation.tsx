import { useEffect, useMemo, useRef, useState } from "react";
import { Brain, Clock, GitBranch, Link2, Workflow } from "lucide-react";
import { useEntriesInfinite, useEvents } from "@/api/query";
import type { Entry, EventsParams, SessionEvent } from "@/api/types";
import { zh } from "@/i18n/zh";
import { fmtMs } from "@/lib/format";
import { cn } from "@/lib/utils";
import { useUi, selectEntry, setUi } from "@/layout/ui-store";
import { sessionHash } from "@/layout/nav";
import { buildConversation, type ConversationItem, type ConversationTurn, type UserInputView } from "@/components/conversation-model";
import { DeniedRow, ToolRow } from "@/components/ToolRow";
import { Markdown } from "@/components/Markdown";
import { Badge } from "@/components/ui/badge";

// 对话视图：按回合分块，左侧回合脊线 + 按真实耗时比例的细条（模型/工具/审批等待/子 agent）。
// 数据来自 /entries（向前分页，首屏最近 5 回合、按 next_before_seq 加载更早）与
// /events?turn_ids=（只取已加载回合的事件，回合状态、模型失败与重试、工具耗时），再加流来的增量。

const TURNS_PER_PAGE = 5;
const EMPTY_ENTRIES: Entry[] = [];
const EMPTY_EVENTS: SessionEvent[] = [];
const EMPTY_EVENT_PARAMS: EventsParams = {};

/** 已加载条目里的回合 id 去重（按条目 seq 顺序，即时间顺序）。 */
export function collectTurnIds(entries: Entry[]): string[] {
  const seen = new Set<string>();
  const ids: string[] = [];
  for (const e of entries) {
    if (e.turn_id && !seen.has(e.turn_id)) {
      seen.add(e.turn_id);
      ids.push(e.turn_id);
    }
  }
  return ids;
}

/** 最近的纵向滚动祖先（会话页的滚动容器）；没有则回退到页面滚动元素。 */
function findScrollParent(node: HTMLElement | null): HTMLElement | null {
  let el = node?.parentElement ?? null;
  while (el) {
    const oy = getComputedStyle(el).overflowY;
    if (oy === "auto" || oy === "scroll") return el;
    el = el.parentElement;
  }
  return (document.scrollingElement as HTMLElement | null) ?? document.documentElement;
}

function mergeEntries(base: Entry[], extra: Entry[]): Entry[] {
  const m = new Map<number, Entry>();
  for (const e of base) m.set(e.seq, e);
  for (const e of extra) if (!m.has(e.seq)) m.set(e.seq, e);
  return [...m.values()].sort((a, b) => a.seq - b.seq);
}

function mergeEvents(base: SessionEvent[], extra: SessionEvent[]): SessionEvent[] {
  const m = new Map<number, SessionEvent>();
  for (const e of base) m.set(e.id, e);
  for (const e of extra) if (!m.has(e.id)) m.set(e.id, e);
  return [...m.values()].sort((a, b) => a.id - b.id);
}

function UserMsg({ input, anchor }: { input: UserInputView; anchor?: boolean }) {
  const m = input.text.match(/^\[(来自[^\]]+)\]\s*/);
  const label = input.label ?? m?.[1];
  const body = m ? input.text.slice(m[0].length) : input.text;
  const tone = input.tone ?? (input.label === "插话" ? "steer" : input.label === "后台任务通知" ? "notice" : "web");
  return (
    <div id={anchor ? `input-${input.seq}` : undefined} className="my-1.5 max-w-[72ch] rounded-panel border border-border bg-card px-3 py-2">
      <div className="flex items-center gap-2 text-xs text-ink-3">
        {zh.conversation.you}
        {label && <Badge tone={tone === "steer" ? "need" : tone === "notice" ? "muted" : tone === "sess" ? "muted" : "accent"}>{label}</Badge>}
      </div>
      <div className="whitespace-pre-wrap">{body}</div>
    </div>
  );
}

function Think({ text, ms }: { text: string; ms?: number }) {
  const [open, setOpen] = useState(false);
  return (
    <details className="my-1 text-[13px] text-ink-3" open={open} onToggle={(e) => setOpen((e.target as HTMLDetailsElement).open)}>
      <summary className="inline-flex cursor-pointer list-none items-center gap-1.5 hover:text-foreground">
        <Brain className="size-3.5" />
        {ms ? zh.conversation.thinkingWithTime(fmtMs(ms)) : zh.conversation.thinking}
      </summary>
      <div className="mt-1 ml-1 max-w-[72ch] border-l-2 border-border py-1 pl-3 whitespace-pre-wrap">{text}</div>
    </details>
  );
}

function Divider({ label, detail }: { label: string; detail: string }) {
  const [open, setOpen] = useState(false);
  return (
    <div className="my-3">
      <button
        type="button"
        aria-expanded={open}
        onClick={() => setOpen(!open)}
        className="flex w-full items-center gap-3 text-xs text-ink-3 hover:text-foreground"
      >
        <span className="h-px flex-1 border-t border-dashed border-line-strong" />
        {label}
        <span className="h-px flex-1 border-t border-dashed border-line-strong" />
      </button>
      {open && <p className="mx-auto mt-1 max-w-[72ch] text-center text-xs whitespace-pre-wrap text-ink-2">{detail}</p>}
    </div>
  );
}

function Item({ sessionId, it }: { sessionId: string; it: ConversationItem }) {
  switch (it.type) {
    case "think":
      return <Think text={it.text} ms={it.ms} />;
    case "tool":
      return <ToolRow sessionId={sessionId} tool={it} />;
    case "reply":
      return (
        <div className="my-2">
          <Markdown text={it.text} />
        </div>
      );
    case "injected":
      return <UserMsg input={it} />;
    case "divider":
      if (it.kind === "denial" || it.kind === "tool_interrupted") {
        return <DeniedRow tool={it.label} text={it.detail} icon={it.kind === "denial" ? "deny" : "stop"} />;
      }
      return <Divider label={it.label} detail={it.detail} />;
    case "agent":
      return (
        <div className="my-2 max-w-[72ch] rounded-ctl border border-l-[3px] border-border border-l-k-agent bg-card px-3 py-2">
          <div className="flex items-center gap-2 text-[13px]">
            <Workflow className="size-3.5 text-k-agent" />
            <b>{zh.conversation.subAgent}</b>
            <span className="truncate">{it.title}</span>
            <span className="ml-auto font-mono text-xs text-ink-3">{fmtMs(it.durationMs ?? 0)}</span>
          </div>
          {it.summary && <p className="my-1 text-[13px] text-ink-2">{it.summary}</p>}
          {it.childId && (
            <a href={sessionHash(it.childId, "conversation")} className="inline-flex items-center gap-1 text-xs text-accent hover:underline">
              <GitBranch className="size-3" />
              {zh.conversation.openChild}
            </a>
          )}
        </div>
      );
    default:
      return null;
  }
}

function Spine({ turn, first }: { turn: ConversationTurn; first: boolean }) {
  const total = Math.max(
    turn.durationMs,
    ...turn.bars.map((b) => b.startMs + b.durMs),
    1,
  );
  const status = turn.status;
  const ring = status === "error" || status === "cancelled" ? "border-fail" : status === "running" ? "border-run" : "border-done";
  const mark = turn.modelIssues.fail > 0 ? "bg-fail" : turn.modelIssues.retry > 0 ? "bg-need" : "";
  const issueText = zh.header.modelIssues(turn.modelIssues.fail, turn.modelIssues.retry, (turn.modelIssues.waitMs / 1000).toFixed(1));
  return (
    <div className={cn("spine-line relative", first && "[&::before]:top-[18px]")}>
      <span className={cn("absolute top-3.5 left-2 grid size-4 place-items-center rounded-full border-2 bg-background", ring)}>
        {status === "running" && <span className="pulse size-1.5 rounded-full bg-run" />}
      </span>
      {mark && (
        <span
          tabIndex={0}
          role="img"
          aria-label={turn.modelIssues.fail > 0 ? zh.conversation.modelFailMark : zh.conversation.modelRetryMark}
          title={issueText}
          className={cn("absolute top-[18px] left-[27px] size-2 rounded-full", mark)}
        />
      )}
      <div className="absolute top-9 left-[10px] w-[44px]">
        {turn.bars.map((r) => {
          const left = Math.min((r.startMs / total) * 36, 34);
          const w = Math.max(2, Math.min((r.durMs / total) * 36, 44 - left));
          const col = r.status === "error" ? "bg-fail" : r.kind === "approval" ? "bg-need" : r.kind === "model" ? "bg-k-model" : r.kind === "agent" ? "bg-k-agent" : "bg-k-read";
          return <i key={r.id} title={`${r.name} ${fmtMs(r.durMs)}`} className={cn("mb-[3px] block h-1 rounded-sm", col)} style={{ marginLeft: left, width: w }} />;
        })}
      </div>
    </div>
  );
}

function TurnBlock({ sessionId, turn, first }: { sessionId: string; turn: ConversationTurn; first: boolean }) {
  const statusBadge =
    turn.status === "cancelled" ? (
      <Badge tone="fail">{zh.conversation.cancelled}</Badge>
    ) : turn.status === "error" ? (
      <Badge tone="fail">{zh.conversation.failed}</Badge>
    ) : turn.status === "running" ? (
      <Badge tone="run">{zh.conversation.running}</Badge>
    ) : null;
  return (
    <section aria-label={zh.conversation.turnAria(turn.index)} id={turn.turnId ? `turn-${turn.turnId}` : undefined} className="grid grid-cols-[64px_minmax(0,1fr)]">
      <Spine turn={turn} first={first} />
      <div className="min-w-0 border-b border-border/60 pt-2.5 pb-4">
        {turn.index > 0 && (
          <div className="mb-1.5 flex items-baseline gap-2.5 text-[13px] text-ink-3">
            <b className="font-semibold text-ink-2">{zh.conversation.turn(turn.index)}</b>
            {turn.start && <span>{new Date(turn.start).toLocaleTimeString("zh-CN", { hour: "2-digit", minute: "2-digit", hour12: false })}</span>}
            {turn.source && turn.source !== "keyboard" && <Badge tone="muted">{turn.source}</Badge>}
            {statusBadge}
            {turn.status !== "running" && turn.durationMs > 0 && <span className="ml-auto font-mono text-xs">{fmtMs(turn.durationMs)}</span>}
          </div>
        )}
        {turn.input && <UserMsg input={turn.input} anchor />}
        {turn.items.map((it) => (
          <Item key={`${it.type}-${it.seq}`} sessionId={sessionId} it={it} />
        ))}
      </div>
    </section>
  );
}

export function Conversation({
  sessionId,
  extraEntries = EMPTY_ENTRIES,
  extraEvents = EMPTY_EVENTS,
}: {
  sessionId: string;
  extraEntries?: Entry[];
  extraEvents?: SessionEvent[];
}) {
  const entriesQ = useEntriesInfinite(sessionId, TURNS_PER_PAGE);
  const pages = entriesQ.data?.pages ?? [];
  const baseEntries = useMemo(() => pages.flatMap((p) => p.entries ?? []), [pages]);
  const entries = useMemo(() => mergeEntries(baseEntries, extraEntries), [baseEntries, extraEntries]);
  // 事件只取已加载条目的回合；加载更早一页后回合 id 集合随之扩大
  const turnIds = useMemo(() => collectTurnIds(entries), [entries]);
  const eventsQ = useEvents(sessionId, turnIds.length ? { turn_ids: turnIds } : EMPTY_EVENT_PARAMS, { enabled: turnIds.length > 0 });
  const focusTurn = useUi((s) => s.focusTurn);
  const events = mergeEvents(eventsQ.data ?? [], extraEvents);
  const turns = useMemo(() => buildConversation(entries, events), [entries, events]);
  const rootRef = useRef<HTMLDivElement>(null);
  const anchorRef = useRef<{ el: HTMLElement; height: number; top: number } | null>(null);

  // 加载更早一页前后记录/恢复滚动位置，避免顶部插入内容时阅读位置跳动
  const loadEarlier = () => {
    const el = findScrollParent(rootRef.current);
    if (el) anchorRef.current = { el, height: el.scrollHeight, top: el.scrollTop };
    void entriesQ.fetchNextPage();
  };
  useEffect(() => {
    const a = anchorRef.current;
    if (!a || entriesQ.isFetchingNextPage) return;
    a.el.scrollTop = a.top + (a.el.scrollHeight - a.height);
    anchorRef.current = null;
  }, [entriesQ.isFetchingNextPage, entriesQ.data]);

  useEffect(() => {
    if (!focusTurn || focusTurn.sessionId !== sessionId) return;
    const el = document.getElementById(`turn-${focusTurn.turnId}`);
    if (!el) return;
    el.scrollIntoView?.({ block: "center" });
    setUi({ focusTurn: null });
  }, [focusTurn, sessionId, turns.length]);

  if (entriesQ.isLoading && turns.length === 0) return <p className="p-6 text-sm text-ink-3">{zh.loading}</p>;
  if (entriesQ.isError && turns.length === 0) {
    return <p className="p-6 text-sm text-fail">{(entriesQ.error as Error)?.message || zh.errors.internal}</p>;
  }
  return (
    <div ref={rootRef} className="px-6 pt-2 pb-8 max-md:px-3">
      {entriesQ.hasNextPage && (
        <div className="mb-3 flex justify-center">
          <button
            type="button"
            onClick={loadEarlier}
            disabled={entriesQ.isFetchingNextPage}
            className="rounded-ctl border border-border bg-card px-3 py-1 text-xs text-ink-2 hover:bg-muted hover:text-foreground disabled:opacity-60"
          >
            {entriesQ.isFetchingNextPage ? zh.loading : zh.conversation.loadEarlier}
          </button>
        </div>
      )}
      {turns.length === 0 && <p className="py-10 text-center text-ink-3">{zh.conversation.empty}</p>}
      {turns.map((t, i) => (
        <TurnBlock key={t.key} sessionId={sessionId} turn={t} first={i === 0} />
      ))}
    </div>
  );
}

// 供任务行等场景跳回工具条目：选中检查器并滚动到行。
export function jumpToTool(sessionId: string, seq: number): void {
  selectEntry(sessionId, seq);
  document.getElementById(`item-${seq}`)?.scrollIntoView?.({ block: "center" });
}
