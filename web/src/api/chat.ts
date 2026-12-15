// 对话与投递的前端领域逻辑（纯函数 + 一个投递占位 hook）：
// - 输入框按宿主切换的模式判断；
// - 逐字输出（delta）按 message_id 归并、落库条目到达后替换；
// - 实时工具行的 upsert 与落库后的清理；
// - 投递响应归一化（网页会话的 disposition 与投递的 queued/steered 两种形状）；
// - 投递占位（120s 超时）与 `[来自 web]` 前缀匹配替换；
// - notice 里的退回文字提取。

import { useCallback, useEffect, useRef, useState } from "react";
import type { Entry, FrontendState, HostField, PendingItem, SendMessageResponse, ToolPayload } from "./types";
import { hostInfo, hostKind } from "./types";

// ---------- 输入框模式 ----------

export type ComposerKind = "none" | "web_self" | "chat" | "web_other" | "acp" | "locked";

/** 当前输入框应走的模式：锁被占（发送得 session_busy）优先于宿主种类。 */
export function composerKind(host: HostField | undefined | null, locked = false): ComposerKind {
  if (locked) return "locked";
  const k = hostKind(host);
  if (k === "none" || k === "web_self" || k === "chat" || k === "web_other" || k === "acp") return k;
  // 开发假数据里可能出现 locked，按锁被占处理
  if ((k as string) === "locked") return "locked";
  return "none";
}

/** 在本页跑回合（或续接后在本页跑）的模式。 */
export function isWebComposer(kind: ComposerKind): boolean {
  return kind === "none" || kind === "web_self";
}

/** 向运行中会话投递的模式（chat / web_other / acp）。 */
export function isDeliverComposer(kind: ComposerKind): boolean {
  return kind === "chat" || kind === "web_other" || kind === "acp";
}

/** 只有 chat 与 web_other 且对方空闲时可“接到网页”；ACP 不提供。 */
export function canTakeoverHost(host: HostField | undefined | null): boolean {
  if (!host) return false;
  const k = hostKind(host);
  if (k !== "chat" && k !== "web_other") return false;
  const h = hostInfo(host);
  return h.takeoverable !== false;
}

/** 回合进行中（含等回答与等停止）时为 true：决定显示“插话”与“停止”。 */
export function turnActive(state: FrontendState | undefined, host?: HostField | undefined | null): boolean {
  const phase = state?.phase ?? hostInfo(host).frontend?.phase;
  return phase === "turn" || phase === "waiting" || phase === "stop_wait";
}

// ---------- 发送响应归一化 ----------

export type SendDisposition = "steered" | "returned" | "started" | "queued";

export interface SendOutcome {
  disposition: SendDisposition;
  messageId?: string;
  queueFull: boolean;
  /** 投递模式（chat/web_other/acp）：页面显示“已送达，等待回合”占位。 */
  delivered: boolean;
}

/**
 * 归一化 POST messages 的 200 响应：
 * - 本页会话（T14）：`{disposition, message_id?, queue_full?}`；
 * - 投递（T15）：`{queued, steered, message_id}`，没有 disposition。
 */
export function normalizeSendResponse(raw: SendMessageResponse | undefined, kind: ComposerKind): SendOutcome {
  const r = raw ?? {};
  let disposition: SendDisposition;
  if (r.disposition) disposition = r.disposition;
  else if (r.steered) disposition = "steered";
  else if (r.queued) disposition = "queued";
  else if (isDeliverComposer(kind)) disposition = "queued";
  else disposition = "started";
  return {
    disposition,
    messageId: r.message_id,
    queueFull: !!r.queue_full,
    delivered: isDeliverComposer(kind),
  };
}

// ---------- 逐字输出（delta） ----------

export interface StreamingMessage {
  messageId: string;
  reasoning: string;
  text: string;
}

export interface DeltaPayloadLike {
  message_id: string;
  kind: "text" | "reasoning";
  text: string;
}

/** 按 message_id 归并逐字增量：同一条消息的思考与正文分别累加，保持出现顺序。 */
export function mergeDelta(list: StreamingMessage[], delta: DeltaPayloadLike): StreamingMessage[] {
  if (!delta || !delta.message_id) return list;
  const idx = list.findIndex((m) => m.messageId === delta.message_id);
  if (idx < 0) {
    return [
      ...list,
      {
        messageId: delta.message_id,
        reasoning: delta.kind === "reasoning" ? delta.text : "",
        text: delta.kind === "text" ? delta.text : "",
      },
    ];
  }
  const out = [...list];
  const cur = out[idx];
  out[idx] =
    delta.kind === "reasoning"
      ? { ...cur, reasoning: cur.reasoning + delta.text }
      : { ...cur, text: cur.text + delta.text };
  return out;
}

/** 条目携带的 message_id（顶层或 raw 里）。 */
export function entryMessageId(e: Entry): string | undefined {
  if (e.message_id) return e.message_id;
  const raw = e.raw;
  if (raw && typeof raw === "object") {
    const m = (raw as Record<string, unknown>).message_id;
    if (typeof m === "string" && m) return m;
  }
  return undefined;
}

/** 落库的 assistant/tool 条目到达后，从逐字区移除对应 message_id 的消息。 */
export function reconcileStreaming(list: StreamingMessage[], entries: Entry[]): StreamingMessage[] {
  if (!list.length || !entries.length) return list;
  const landed = new Set<string>();
  for (const e of entries) {
    if (e.type !== "assistant" && e.type !== "tool") continue;
    const id = entryMessageId(e);
    if (id) landed.add(id);
  }
  if (!landed.size) return list;
  const out = list.filter((m) => !landed.has(m.messageId));
  return out.length === list.length ? list : out;
}

// ---------- 实时工具行 ----------

export interface LiveTool {
  callId: string;
  name: string;
  argsSummary?: string;
  status: string;
  durationMs?: number;
}

/** 按 call_id 归并流里的 tool 事件（开始/结束覆盖状态与耗时）。 */
export function upsertLiveTool(list: LiveTool[], p: ToolPayload | undefined): LiveTool[] {
  if (!p || !p.call_id) return list;
  const idx = list.findIndex((t) => t.callId === p.call_id);
  const prev = idx >= 0 ? list[idx] : undefined;
  const next: LiveTool = {
    callId: p.call_id,
    name: p.name || prev?.name || "tool",
    argsSummary: p.args_summary ?? prev?.argsSummary,
    status: p.status ?? prev?.status ?? "running",
    durationMs: p.duration_ms ?? prev?.durationMs,
  };
  if (idx < 0) return [...list, next];
  const out = [...list];
  out[idx] = next;
  return out;
}

/** 对应的 tool 条目落库后移除实时工具行（以落库条目为准）。 */
export function reconcileLiveTools(list: LiveTool[], entries: Entry[]): LiveTool[] {
  if (!list.length || !entries.length) return list;
  const landed = new Set<string>();
  for (const e of entries) {
    if (e.type === "tool" && e.call_id) landed.add(e.call_id);
  }
  if (!landed.size) return list;
  const out = list.filter((t) => !landed.has(t.callId));
  return out.length === list.length ? list : out;
}

// ---------- notice ----------

export interface NoticeItem {
  key: number;
  kind: string;
  params?: Record<string, unknown>;
  text?: string;
}

/** `steer_returned` notice 里带回输入框的文字（params.texts 或 params.text）。 */
export function returnedSteerTexts(notice: { kind?: string; params?: Record<string, unknown> } | undefined): string[] {
  if (!notice || notice.kind !== "steer_returned") return [];
  const p = notice.params ?? {};
  if (Array.isArray(p.texts)) return p.texts.filter((t): t is string => typeof t === "string" && t.length > 0);
  if (typeof p.text === "string" && p.text) return [p.text];
  return [];
}

// ---------- 待答项 ----------

export function isPendingOpen(p: PendingItem | undefined): boolean {
  return !!p && (!p.state || p.state === "open");
}

// ---------- 投递占位 ----------

export const DELIVERY_TIMEOUT_MS = 120_000;
const DELIVERY_PREFIX = "[来自 web]";

export interface DeliveryPlaceholder {
  key: string;
  text: string;
  messageId?: string;
  status: "waiting" | "timeout";
}

/** 新条目是否为这条投递落库后的 user 条目（`[来自 web]` 前缀 + 正文相同，或 message_id 相同）。 */
export function deliveryEntryMatches(entry: Entry, p: Pick<DeliveryPlaceholder, "text" | "messageId">): boolean {
  if (entry.type !== "user") return false;
  if (p.messageId) {
    const mid = entryMessageId(entry);
    if (mid && mid === p.messageId) return true;
  }
  const content = entry.content ?? "";
  if (!content.startsWith(DELIVERY_PREFIX)) return false;
  const body = content.slice(DELIVERY_PREFIX.length).replace(/^\s/, "");
  return body === p.text;
}

/** 用新的条目匹配并替换投递占位；返回仍未匹配的占位与已匹配的列表。 */
export function matchDeliveryEntries(
  list: DeliveryPlaceholder[],
  entries: Entry[],
): { remaining: DeliveryPlaceholder[]; matched: DeliveryPlaceholder[] } {
  if (!list.length || !entries.length) return { remaining: list, matched: [] };
  const remaining: DeliveryPlaceholder[] = [];
  const matched: DeliveryPlaceholder[] = [];
  for (const p of list) {
    if (entries.some((e) => deliveryEntryMatches(e, p))) matched.push(p);
    else remaining.push(p);
  }
  return matched.length ? { remaining, matched } : { remaining: list, matched: [] };
}

let deliveryKeySeq = 0;

/** 投递占位管理：发送后显示“已送达，等待回合”，匹配到落库条目即移除，120s 未出现标记超时。 */
export function useDeliveryPlaceholders(): {
  placeholders: DeliveryPlaceholder[];
  add: (text: string, messageId?: string) => DeliveryPlaceholder;
  resolve: (entries: Entry[]) => void;
} {
  const [placeholders, setPlaceholders] = useState<DeliveryPlaceholder[]>([]);
  const timers = useRef(new Map<string, ReturnType<typeof setTimeout>>());

  useEffect(() => {
    const m = timers.current;
    return () => {
      m.forEach((t) => clearTimeout(t));
      m.clear();
    };
  }, []);

  const add = useCallback((text: string, messageId?: string): DeliveryPlaceholder => {
    const key = `delivery-${++deliveryKeySeq}`;
    const item: DeliveryPlaceholder = { key, text, messageId, status: "waiting" };
    setPlaceholders((prev) => [...prev, item]);
    const timer = setTimeout(() => {
      timers.current.delete(key);
      setPlaceholders((prev) => prev.map((p) => (p.key === key && p.status === "waiting" ? { ...p, status: "timeout" } : p)));
    }, DELIVERY_TIMEOUT_MS);
    timers.current.set(key, timer);
    return item;
  }, []);

  const resolve = useCallback((entries: Entry[]) => {
    if (!entries.length) return;
    setPlaceholders((prev) => {
      if (!prev.length) return prev;
      const { remaining, matched } = matchDeliveryEntries(prev, entries);
      if (!matched.length) return prev;
      for (const m of matched) {
        const t = timers.current.get(m.key);
        if (t) clearTimeout(t);
        timers.current.delete(m.key);
      }
      return remaining;
    });
  }, []);

  return { placeholders, add, resolve };
}
