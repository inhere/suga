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
  SessionEvent,
  SessionInfo,
  SessionStreamPayload,
  ToolPayload,
  TurnPayload,
} from "@/api/types";

// 会话实时流 hook：按游标连接 /stream，把 entries/events 合并为增量，
// 把 session 事件里的 host/state、pending 事件里的待答项、delta 逐字区、
// tool 实时工具行与 notice 暴露给会话页。
// events 事件到达时使 issues/timeline/trace 查询失效（运行中的问题列表随流更新）。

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
    const ctrl = connectSessionStream({
      sessionId,
      autoRefresh: true,
      onStatus: (s) => setStatus(s),
      onEvent: (name, payload) => {
        switch (name) {
          case "session": {
            const p = (payload ?? {}) as SessionStreamPayload;
            // 页面阶段以 session 事件的 State 为准；没有顶层 host 时回退到 session.host
            if (p.host !== undefined) setHost(p.host);
            else if (p.session?.host !== undefined) setHost(p.session.host);
            if (p.state !== undefined) setState(p.state);
            if (p.session) {
              qc.setQueryData<SessionInfo>(queryKeys.session(sessionId), (old) => ({ ...(old ?? ({} as SessionInfo)), ...p.session }));
            }
            if (p.pending_sessions || p.session) {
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
              // 问题列表与时间线来自服务端聚合：流里出现新事件后重新拉取
              void qc.invalidateQueries({ queryKey: ["issues", sessionId] });
              void qc.invalidateQueries({ queryKey: ["timeline", sessionId] });
              void qc.invalidateQueries({ queryKey: ["trace", sessionId] });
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
              setPending((prev) => upsertPending(prev, p));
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
              void qc.invalidateQueries({ queryKey: queryKeys.session(sessionId) });
            }
            break;
          }
          case "notice": {
            const p = payload as NoticePayload | undefined;
            if (p && p.kind) {
              setNotices((prev) => [...prev.slice(-49), { key: Date.now() + Math.random(), kind: p.kind, params: p.params, text: p.text }]);
            }
            break;
          }
          default:
            break;
        }
      },
    });
    return () => ctrl.stop();
  }, [sessionId, autoRefresh, qc]);

  return { status, liveEntries, liveEvents, host, state, pending, streaming, liveTools, notices };
}
