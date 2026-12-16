// 会话实时流：fetch + ReadableStream 逐行解析 SSE（浏览器 EventSource 不能带 Bearer 头）。
// 游标是 SSE 的 id 字段 "<seq>.<event id>"；断线退避 1s/2s/5s，之后翻倍最多 30s；
// 页面切到后台（document.hidden）时断开，回到前台立即重连；自动刷新关掉时不连。

import { reportUnauthorized } from "./client";
import { ApiError } from "./client";
import { getToken } from "./token";
import type {
  DeltaPayload,
  EntriesStreamPayload,
  Entry,
  EventsStreamPayload,
  NoticePayload,
  PendingPayload,
  SessionEvent,
  SessionStreamPayload,
  SSEEvent,
  StreamCursor,
  ToolPayload,
  TraceTimelineRow,
  TurnPayload,
} from "./types";

// ---------- SSE 解析 ----------

/**
 * 增量 SSE 解析器：feed 可以收到任意切分的文本片段（可能一行不完整、可能一次多事件）。
 * 支持 CRLF/LF、多行 data、注释行（: 开头）、id/event 字段；空行派发事件。
 */
export class SSEParser {
  private buffer = "";
  private event: string | undefined;
  private id: string | undefined;
  private dataLines: string[] = [];

  feed(chunk: string): SSEEvent[] {
    this.buffer += chunk;
    const out: SSEEvent[] = [];
    let idx: number;
    while ((idx = this.buffer.indexOf("\n")) >= 0) {
      let line = this.buffer.slice(0, idx);
      this.buffer = this.buffer.slice(idx + 1);
      if (line.endsWith("\r")) line = line.slice(0, -1);
      const ev = this.processLine(line);
      if (ev) out.push(ev);
    }
    return out;
  }

  /** 流结束时把最后一行与未以空行结尾的事件补发出来。 */
  flush(): SSEEvent[] {
    const out: SSEEvent[] = [];
    if (this.buffer.length > 0) {
      let line = this.buffer;
      this.buffer = "";
      if (line.endsWith("\r")) line = line.slice(0, -1);
      const ev = this.processLine(line);
      if (ev) out.push(ev);
    }
    const last = this.dispatch();
    if (last) out.push(last);
    return out;
  }

  private processLine(line: string): SSEEvent | null {
    if (line === "") return this.dispatch();
    if (line.startsWith(":")) return null; // 注释
    const colon = line.indexOf(":");
    let field: string;
    let value: string;
    if (colon < 0) {
      field = line;
      value = "";
    } else {
      field = line.slice(0, colon);
      value = line.slice(colon + 1);
      if (value.startsWith(" ")) value = value.slice(1);
    }
    switch (field) {
      case "event":
        this.event = value;
        break;
      case "data":
        this.dataLines.push(value);
        break;
      case "id":
        this.id = value;
        break;
      case "retry":
        // 服务端不依赖客户端 retry，忽略
        break;
      default:
        break;
    }
    return null;
  }

  private dispatch(): SSEEvent | null {
    const hasData = this.dataLines.length > 0;
    const event = this.event;
    const id = this.id;
    const data = this.dataLines.join("\n");
    this.event = undefined;
    this.id = undefined;
    this.dataLines = [];
    if (!hasData && !event && !id) return null;
    const ev: SSEEvent = { data };
    if (event !== undefined) ev.event = event;
    if (id !== undefined) ev.id = id;
    return ev;
  }
}

// ---------- 游标与退避 ----------

export function parseCursor(id: string | undefined | null): StreamCursor | null {
  if (!id) return null;
  const dot = id.indexOf(".");
  if (dot <= 0) return null;
  const seq = Number(id.slice(0, dot));
  const event = Number(id.slice(dot + 1));
  if (!Number.isFinite(seq) || !Number.isFinite(event) || seq < 0 || event < 0) return null;
  return { seq, event };
}

export function formatCursor(c: StreamCursor): string {
  return `${c.seq}.${c.event}`;
}

// 退避序列：1s、2s、5s、10s、20s，之后封顶 30s。
const BACKOFF_STEPS = [1000, 2000, 5000, 10_000, 20_000];
const BACKOFF_MAX = 30_000;

export function nextBackoffMs(attempt: number): number {
  if (attempt < 0) return BACKOFF_STEPS[0];
  if (attempt < BACKOFF_STEPS.length) return BACKOFF_STEPS[attempt];
  return BACKOFF_MAX;
}

// ---------- 流客户端 ----------

export type StreamStatus = "connecting" | "open" | "reconnecting" | "closed" | "unauthorized";

// 流载荷形状按 Go 的 streamEntriesPayload / streamEventsPayload / streamSessionPayload；
// 内存事件（delta/tool/turn/pending/notice）按设计约定。
export interface StreamPayloads {
  entries: EntriesStreamPayload | Entry[];
  events: EventsStreamPayload | SessionEvent[];
  session: SessionStreamPayload;
  ping: unknown;
  delta: DeltaPayload;
  tool: ToolPayload;
  turn: TurnPayload;
  pending: PendingPayload;
  notice: NoticePayload;
}

export interface SessionStreamOptions {
  sessionId: string;
  sinceSeq?: number;
  afterId?: number;
  autoRefresh?: boolean;
  onEvent: (event: string, payload: unknown, raw: SSEEvent) => void;
  onStatus?: (status: StreamStatus) => void;
  onCursor?: (cursor: StreamCursor) => void;
  fetchImpl?: typeof fetch;
  doc?: Pick<Document, "hidden" | "addEventListener" | "removeEventListener">;
  wait?: (ms: number, signal: AbortSignal) => Promise<void>;
  signal?: AbortSignal;
}

export interface StreamController {
  stop(): void;
  setAutoRefresh(enabled: boolean): void;
  reconnect(): void;
  getCursor(): StreamCursor | null;
}

function defaultWait(ms: number, signal: AbortSignal): Promise<void> {
  return new Promise((resolve) => {
    if (signal.aborted) {
      resolve();
      return;
    }
    const timer = setTimeout(() => {
      signal.removeEventListener("abort", onAbort);
      resolve();
    }, ms);
    const onAbort = () => {
      clearTimeout(timer);
      resolve();
    };
    signal.addEventListener("abort", onAbort, { once: true });
  });
}

function waitUntilVisible(doc: Pick<Document, "hidden" | "addEventListener" | "removeEventListener">): Promise<void> {
  if (!doc.hidden) return Promise.resolve();
  return new Promise((resolve) => {
    const onChange = () => {
      if (!doc.hidden) {
        doc.removeEventListener("visibilitychange", onChange);
        resolve();
      }
    };
    doc.addEventListener("visibilitychange", onChange);
  });
}

/**
 * 建立会话流：成功连接时持续读取事件；正常结束或失败都按退避重连（除非 stopped/隐藏/关闭自动刷新）。
 * 游标来自每个事件的 id（"<seq>.<event id>"），重连时带 since_seq 与 after_id。
 * 没有传入 sinceSeq/afterId 且还没收到带 id 的事件时不带游标：服务端从当前末尾开始只推新内容。
 * 带 0 会让服务端从头补发整个会话（大会话数 MB），并把全部回合并进对话。
 */
export function connectSessionStream(opts: SessionStreamOptions): StreamController {
  let stopped = false;
  let autoRefresh = opts.autoRefresh ?? true;
  let cursor: StreamCursor | null =
    opts.sinceSeq !== undefined || opts.afterId !== undefined ? { seq: opts.sinceSeq ?? 0, event: opts.afterId ?? 0 } : null;
  let attempt = 0;
  let active: AbortController | null = null;
  let waitAbort: AbortController | null = null;
  let running = false;
  const doc = opts.doc ?? document;
  const wait = opts.wait ?? defaultWait;
  const fetchImpl = opts.fetchImpl ?? fetch;

  const signalAbort = (c: AbortController | null) => {
    if (c) c.abort();
  };

  const onVisibility = () => {
    if (doc.hidden) {
      signalAbort(active);
      signalAbort(waitAbort);
    }
    // 回到前台由 waitUntilVisible 唤醒循环
  };
  doc.addEventListener?.("visibilitychange", onVisibility);

  const handleRaw = (raw: SSEEvent) => {
    if (raw.id) {
      const next = parseCursor(raw.id);
      if (next) {
        cursor = next;
        opts.onCursor?.(next);
      }
    }
    const name = raw.event || "message";
    if (!raw.data) {
      opts.onEvent(name, undefined, raw);
      return;
    }
    let payload: unknown = raw.data;
    try {
      payload = JSON.parse(raw.data);
    } catch {
      // 非 JSON 数据按原文交回
    }
    opts.onEvent(name, payload, raw);
  };

  const buildUrl = () => {
    const base = `/api/sessions/${encodeURIComponent(opts.sessionId)}/stream`;
    if (!cursor) return base;
    const q = new URLSearchParams();
    q.set("since_seq", String(cursor.seq));
    q.set("after_id", String(cursor.event));
    return `${base}?${q.toString()}`;
  };

  const readOnce = async (abort: AbortController): Promise<void> => {
    const headers: Record<string, string> = { Accept: "text/event-stream" };
    const token = getToken();
    if (token) headers.Authorization = `Bearer ${token}`;
    const res = await fetchImpl(buildUrl(), { headers, signal: abort.signal });
    if (res.status === 401) {
      reportUnauthorized();
      opts.onStatus?.("unauthorized");
      stopped = true;
      throw new ApiError(401, "unauthorized", "access token expired");
    }
    if (!res.ok) {
      const text = await res.text().catch(() => "");
      throw new ApiError(res.status, "stream_failed", text || res.statusText);
    }
    if (!res.body) throw new ApiError(res.status, "stream_failed", "response has no body");
    attempt = 0;
    opts.onStatus?.("open");
    const reader = res.body.getReader();
    const decoder = new TextDecoder();
    const parser = new SSEParser();
    try {
      for (;;) {
        const { value, done } = await reader.read();
        if (done) break;
        if (value) {
          const chunk = decoder.decode(value, { stream: true });
          for (const ev of parser.feed(chunk)) handleRaw(ev);
        }
      }
      for (const ev of parser.flush()) handleRaw(ev);
    } finally {
      try {
        reader.releaseLock();
      } catch {
        // 忽略
      }
    }
  };

  const loop = async () => {
    if (running) return;
    running = true;
    try {
      while (!stopped && autoRefresh) {
        if (opts.signal?.aborted) break;
        if (doc.hidden) {
          await waitUntilVisible(doc);
          if (stopped || !autoRefresh) break;
          attempt = 0;
          continue;
        }
        opts.onStatus?.("connecting");
        const abort = new AbortController();
        active = abort;
        const onOuterAbort = () => abort.abort();
        opts.signal?.addEventListener("abort", onOuterAbort, { once: true });
        try {
          await readOnce(abort);
        } catch {
          // 失败或中断都在下面统一按状态决定重连
        } finally {
          opts.signal?.removeEventListener("abort", onOuterAbort);
          if (active === abort) active = null;
        }
        if (stopped || !autoRefresh) break;
        if (opts.signal?.aborted) break;
        if (doc.hidden) {
          // 隐藏导致的中断不算失败，等回到前台
          await waitUntilVisible(doc);
          if (stopped || !autoRefresh) break;
          attempt = 0;
          continue;
        }
        const delay = nextBackoffMs(attempt++);
        opts.onStatus?.("reconnecting");
        const waitAbortCtrl = new AbortController();
        waitAbort = waitAbortCtrl;
        await wait(delay, waitAbortCtrl.signal);
        if (waitAbort === waitAbortCtrl) waitAbort = null;
      }
    } finally {
      running = false;
      if (stopped || !autoRefresh) opts.onStatus?.("closed");
    }
  };

  const start = () => {
    if (stopped || running || !autoRefresh) return;
    void loop();
  };
  start();

  return {
    stop() {
      if (stopped) return;
      stopped = true;
      signalAbort(active);
      signalAbort(waitAbort);
      doc.removeEventListener?.("visibilitychange", onVisibility);
      opts.onStatus?.("closed");
    },
    setAutoRefresh(enabled: boolean) {
      if (autoRefresh === enabled) return;
      autoRefresh = enabled;
      if (!enabled) {
        signalAbort(active);
        signalAbort(waitAbort);
        opts.onStatus?.("closed");
      } else if (!stopped) {
        attempt = 0;
        start();
      }
    },
    reconnect() {
      if (stopped) return;
      attempt = 0;
      signalAbort(active);
      signalAbort(waitAbort);
      start();
    },
    getCursor() {
      return cursor;
    },
  };
}

/** 把 events 流载荷（Go 形状 {events, timeline}，或旧数组形态）归一成数组。 */
export function streamEventsOf(payload: unknown): { events: SessionEvent[]; timeline: TraceTimelineRow[] } {
  if (Array.isArray(payload)) return { events: payload as SessionEvent[], timeline: [] };
  const p = payload as { events?: SessionEvent[]; timeline?: TraceTimelineRow[] } | undefined;
  return { events: p?.events ?? [], timeline: p?.timeline ?? [] };
}

/** 把 entries 流载荷（Go 形状 {entries}，或旧数组形态）归一成数组。 */
export function streamEntriesOf(payload: unknown): Entry[] {
  if (Array.isArray(payload)) return payload as Entry[];
  const p = payload as { entries?: Entry[] } | undefined;
  return p?.entries ?? [];
}
