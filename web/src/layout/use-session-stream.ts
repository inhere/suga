import { useEffect, useState } from "react";
import { useQueryClient } from "@tanstack/react-query";
import { connectSessionStream, streamEntriesOf, streamEventsOf, type StreamStatus } from "@/api/stream";
import { queryKeys } from "@/api/query";
import {
  mergeDelta,
  reconcileLiveTools,
  reconcileStreaming,
  upsertLiveTool,
  type LiveTool,
  type NoticeItem,
  type StreamingMessage,
} from "@/api/chat";
import type {
  DeltaPayload,
  Entry,
  FrontendState,
  HostField,
  NoticePayload,
  PendingItem,
  PendingPayload,
  PendingViewState,
  SessionEvent,
  SessionInfo,
  SessionStreamPayload,
  ToolPayload,
  TurnPayload,
} from "@/api/types";

// 会话实时流 hook：按游标连接 /stream，把 entries/events 合并为增量，
// 把 session 事件里的 host/state、pending 事件里的待答项、delta 逐字区、
// tool 实时工具行与 notice 暴露给会话页。
// events 事件到达时使 issues/timeline 与会话头（问题徽标）失效（运行中的问题列表随流更新），按
// AGGREGATE_REFRESH_MS 限频；trace 是整会话的大载荷，只在回合结束时刷新。

// 两次聚合重取（issues/timeline）之间的最短间隔：首个事件立即重取，窗口内的后续事件合并为窗口末尾的一次。
export const AGGREGATE_REFRESH_MS = 5000;

export function mergeBySeq(base: Entry[], extra: Entry[]): Entry[] {
  const m = new Map<number, Entry>();
  for (const e of base) m.set(e.seq, e);
  for (const e of extra) m.set(e.seq, e);
  return [...m.values()].sort((a, b) => a.seq - b.seq);
}

export function mergeByID(base: SessionEvent[], extra: SessionEvent[]): SessionEvent[] {
  const m = new Map<number, SessionEvent>();
  for (const e of base) m.set(e.id, e);
  for (const e of extra) m.set(e.id, e);
  return [...m.values()].sort((a, b) => a.id - b.id);
}

export function upsertPending(list: PendingItem[], item: Partial<PendingItem> & { qid: string }): PendingItem[] {
  const idx = list.findIndex((p) => p.qid === item.qid);
  if (idx < 0) return [...list, item as PendingItem];
  const out = [...list];
  out[idx] = { ...out[idx], ...item };
  return out;
}

/** 内存 session 事件只带 state：把其中的头部字段合并进已有会话头。 */
export function sessionHeaderPatch(state: FrontendState | undefined): Partial<SessionInfo> | undefined {
  if (!state) return undefined;
  const patch: Partial<SessionInfo> = {};
  if (state.session_id) patch.id = state.session_id;
  if (state.title !== undefined) patch.title = state.title;
  if (state.model !== undefined) patch.model = state.model;
  if (state.cwd !== undefined) patch.cwd = state.cwd;
  return Object.keys(patch).length > 0 ? patch : undefined;
}

/** 把流的 pending 帧归一成页面状态：answered 结束帧来自别的标签或本标签，卡片显示“已在另一个标签回答”。 */
export function pendingFrameUpdate(p: PendingPayload): Partial<PendingItem> & { qid: string } {
  if (p.state === "answered") {
    return { qid: p.qid, state: "other_tab" as PendingViewState, answer: p.answer };
  }
  return { ...p, qid: p.qid };
}

export interface SessionStreamState {
  status: StreamStatus;
  liveEntries: Entry[];
  liveEvents: SessionEvent[];
  host?: HostField;
  state?: FrontendState;
  pending: PendingItem[];
  streaming: StreamingMessage[];
  liveTools: LiveTool[];
  notices: NoticeItem[];
}

export function useSessionStream(sessionId: string | undefined, autoRefresh: boolean): SessionStreamState {
  const qc = useQueryClient();
  const [status, setStatus] = useState<StreamStatus>("closed");
  const [liveEntries, setLiveEntries] = useState<Entry[]>([]);
  const [liveEvents, setLiveEvents] = useState<SessionEvent[]>([]);
  const [host, setHost] = useState<HostField | undefined>(undefined);
  const [state, setState] = useState<FrontendState | undefined>(undefined);
  const [pending, setPending] = useState<PendingItem[]>([]);
  const [streaming, setStreaming] = useState<StreamingMessage[]>([]);
  const [liveTools, setLiveTools] = useState<LiveTool[]>([]);
  const [notices, setNotices] = useState<NoticeItem[]>([]);

  // 切换会话时清空上一个会话的增量
  useEffect(() => {
    setLiveEntries([]);
    setLiveEvents([]);
    setHost(undefined);
    setState(undefined);
    setPending([]);
    setStreaming([]);
    setLiveTools([]);
    setNotices([]);
  }, [sessionId]);

  useEffect(() => {
    if (!sessionId || !autoRefresh) {
      setStatus("closed");
      return;
    }
    // 大会话的 timeline/issues/问题计数是整会话聚合（数 MB、数百毫秒），回合中事件密集时不能每帧都重取
    let lastAggregate = 0;
    let aggregateTimer: ReturnType<typeof setTimeout> | null = null;
    const refreshAggregates = () => {
      const run = () => {
        lastAggregate = Date.now();
        aggregateTimer = null;
        void qc.invalidateQueries({ queryKey: queryKeys.session(sessionId) });
        void qc.invalidateQueries({ queryKey: ["issues", sessionId] });
        void qc.invalidateQueries({ queryKey: ["timeline", sessionId] });
      };
      const wait = lastAggregate + AGGREGATE_REFRESH_MS - Date.now();
      if (wait <= 0) {
        run();
        return;
      }
      if (!aggregateTimer) aggregateTimer = setTimeout(run, wait);
    };
    const ctrl = connectSessionStream({
      sessionId,
      autoRefresh: true,
      onStatus: (s) => {
        setStatus(s);
        // 流（重）连上时补一次：页面加载到连上之间、或断线期间落库的条目与事件由查询重取补齐，
        // 流本身只推连上之后的新内容（首次连接不带游标）
        if (s === "open") {
          void qc.invalidateQueries({ queryKey: ["entries", sessionId] });
          void qc.invalidateQueries({ queryKey: ["events", sessionId] });
        }
      },
      onEvent: (name, payload) => {
        switch (name) {
          case "session": {
            const p = (payload ?? {}) as Partial<SessionStreamPayload> & { state?: FrontendState };
            // 页面阶段以 session 事件的 State 为准；没有顶层 host 时回退到 session.host
            if (p.host !== undefined) setHost(p.host);
            else if (p.session?.host !== undefined) setHost(p.session.host);
            if (p.state !== undefined) setState(p.state);
            // 完整头部直接合并；内存 session 事件只有 state，取其中的标题/模型/目录合并进已有头部
            const patch = p.session ?? sessionHeaderPatch(p.state);
            if (patch) {
              qc.setQueryData<SessionInfo>(queryKeys.session(sessionId), (old) => ({ ...(old ?? ({} as SessionInfo)), ...patch }));
            }
            if (p.pending_sessions !== undefined || p.session) {
              void qc.invalidateQueries({ queryKey: ["sessions"] });
            }
            break;
          }
          case "entries": {
            const incoming = streamEntriesOf(payload);
            if (incoming.length) {
              setLiveEntries((prev) => mergeBySeq(prev, incoming));
              setStreaming((prev) => reconcileStreaming(prev, incoming));
              setLiveTools((prev) => reconcileLiveTools(prev, incoming));
            }
            break;
          }
          case "events": {
            const incoming = streamEventsOf(payload).events;
            if (incoming.length) {
              setLiveEvents((prev) => mergeByID(prev, incoming));
              // 问题列表、时间线与问题徽标来自服务端聚合：流里出现新事件后限频重新拉取；
              // trace 在回合结束时刷新
              refreshAggregates();
            }
            break;
          }
          case "delta": {
            const p = payload as DeltaPayload | undefined;
            if (p && p.message_id) setStreaming((prev) => mergeDelta(prev, p));
            break;
          }
          case "tool": {
            const p = payload as ToolPayload | undefined;
            if (p) setLiveTools((prev) => upsertLiveTool(prev, p));
            break;
          }
          case "pending": {
            const p = payload as PendingPayload | undefined;
            if (p && p.qid) {
              setPending((prev) => upsertPending(prev, pendingFrameUpdate(p)));
              void qc.invalidateQueries({ queryKey: ["sessions"] });
            }
            break;
          }
          case "turn": {
            const p = (payload ?? {}) as TurnPayload;
            if (p.kind === "turn_end") {
              // 回合结束、条目落库：逐字区与实时工具行由落库条目替换
              setStreaming([]);
              setLiveTools([]);
              void qc.invalidateQueries({ queryKey: ["entries", sessionId] });
              void qc.invalidateQueries({ queryKey: ["events", sessionId] });
              void qc.invalidateQueries({ queryKey: ["issues", sessionId] });
              void qc.invalidateQueries({ queryKey: ["timeline", sessionId] });
              void qc.invalidateQueries({ queryKey: ["trace", sessionId] });
              void qc.invalidateQueries({ queryKey: queryKeys.session(sessionId) });
            }
            break;
          }
          case "notice": {
            const p = payload as NoticePayload | undefined;
            if (p && p.kind) {
              setNotices((prev) => [...prev.slice(-49), { key: Date.now() + Math.random(), kind: p.kind, params: p.params, failure: p.failure }]);
            }
            break;
          }
          default:
            break;
        }
      },
    });
    return () => {
      if (aggregateTimer) clearTimeout(aggregateTimer);
      ctrl.stop();
    };
  }, [sessionId, autoRefresh, qc]);

  return { status, liveEntries, liveEvents, host, state, pending, streaming, liveTools, notices };
}
