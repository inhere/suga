import type { Entry, TraceEvent } from "@/api/types";
import type { ToolView } from "@/components/ToolRow";

// 把 API 的 entries 与 events 组装成对话视图的回合块：
// - entries 按 turn_id 分组（无 turn_id 的条目如压缩、handoff 作为分隔块）；
// - turn 状态/来源/耗时取自 turn 事件；
// - tool 条目与 tool 事件按 call_id / entries 关联，补上耗时、审批等待、退出码与子会话；
// - 每回合的模型失败/重试标记来自 model 事件；
// - 回合脊线的耗时条来自模型/工具/子 agent 事件与审批等待。

export interface UserInputView {
  seq: number;
  text: string;
  label?: string;
  tone?: "web" | "steer" | "sess" | "notice";
}

export interface ThinkView {
  seq: number;
  text: string;
  ms?: number;
}

export interface ReplyView {
  seq: number;
  text: string;
}

export interface DividerView {
  seq: number;
  kind: string;
  label: string;
  detail: string;
}

export interface AgentView {
  seq: number;
  name: string;
  title: string;
  summary: string;
  childId?: string;
  durationMs?: number;
  isError?: boolean;
}

export type ConversationItem =
  | ({ type: "tool" } & ToolView)
  | ({ type: "reply" } & ReplyView)
  | ({ type: "think" } & ThinkView)
  | ({ type: "divider" } & DividerView)
  | ({ type: "agent" } & AgentView)
  | ({ type: "injected" } & UserInputView);

export interface SpineBar {
  id: string;
  kind: "model" | "tool" | "approval" | "agent";
  name: string;
  startMs: number;
  durMs: number;
  status: "ok" | "error" | "running";
}

export interface ModelIssues {
  fail: number;
  retry: number;
  waitMs: number;
}

export interface ConversationTurn {
  key: string;
  turnId?: string;
  /** 1-based 回合序号；无 turn_id 的分隔块为 0。 */
  index: number;
  status: "ok" | "error" | "cancelled" | "running";
  start?: string;
  durationMs: number;
  source?: string;
  input?: UserInputView;
  items: ConversationItem[];
  modelIssues: ModelIssues;
  bars: SpineBar[];
}

function sortedEntries(entries: Entry[]): Entry[] {
  return [...entries].sort((a, b) => a.seq - b.seq);
}

function argsSummary(args: unknown): string {
  if (args === undefined || args === null) return "";
  if (typeof args === "string") return args;
  try {
    const s = JSON.stringify(args);
    return s.length > 160 ? `${s.slice(0, 160)}…` : s;
  } catch {
    return String(args);
  }
}

function strField(obj: unknown, keys: string[]): string | undefined {
  if (!obj || typeof obj !== "object") return undefined;
  const rec = obj as Record<string, unknown>;
  for (const k of keys) {
    const v = rec[k];
    if (typeof v === "string" && v) return v;
  }
  return undefined;
}

function numField(obj: unknown, keys: string[]): number | undefined {
  if (!obj || typeof obj !== "object") return undefined;
  const rec = obj as Record<string, unknown>;
  for (const k of keys) {
    const v = rec[k];
    if (typeof v === "number" && Number.isFinite(v)) return v;
  }
  return undefined;
}

function attrsOf(e: TraceEvent | undefined): Record<string, unknown> {
  return (e?.attrs ?? {}) as Record<string, unknown>;
}

/** 把 turn 事件的 status 值映射为界面三态。 */
export function mapTurnStatus(status: string | undefined): ConversationTurn["status"] {
  switch ((status ?? "").toLowerCase()) {
    case "failed":
    case "error":
      return "error";
    case "cancelled":
    case "canceled":
      return "cancelled";
    case "running":
    case "in_progress":
      return "running";
    default:
      return "ok";
  }
}

/** turn_id -> 1-based 回合号（按 turn 事件出现顺序），供问题视图与时间线显示“回合 N”。 */
export function turnNumbers(events: TraceEvent[]): Map<string, number> {
  const m = new Map<string, number>();
  let n = 0;
  for (const e of [...events].sort((a, b) => a.id - b.id)) {
    if (e.kind === "turn" && e.turn_id && !m.has(e.turn_id)) {
      n += 1;
      m.set(e.turn_id, n);
    }
  }
  return m;
}

function matchToolEvent(entry: Entry, toolEvents: TraceEvent[]): TraceEvent | undefined {
  // 先按 call_id 匹配
  if (entry.call_id) {
    const byCall = toolEvents.find((e) => attrsOf(e).call_id === entry.call_id || e.name === entry.tool && attrsOf(e).call_id === entry.call_id);
    if (byCall) return byCall;
  }
  // 再按事件关联的条目 seq
  const bySeq = toolEvents.find((e) => (e.entries ?? []).includes(entry.seq));
  if (bySeq) return bySeq;
  return undefined;
}

function dividerOf(entry: Entry): DividerView | null {
  const raw = (entry.raw ?? {}) as Record<string, unknown>;
  const labelFor: Record<string, string> = {
    compaction: "上下文已压缩",
    plan: "计划更新",
    handoff: "分段交接",
    rewind: "回退（rewind）",
    context_update: "上下文变化",
  };
  if (!(entry.type in labelFor)) return null;
  const detail =
    typeof raw.summary === "string"
      ? raw.summary
      : typeof raw.explanation === "string"
        ? raw.explanation
        : typeof entry.content === "string"
          ? entry.content
          : JSON.stringify(raw);
  return { seq: entry.seq, kind: entry.type, label: labelFor[entry.type], detail };
}

/**
 * 组装对话回合列表。extraEntries/extraEvents 来自流的增量，按 seq/id 去重合并。
 */
export function buildConversation(entries: Entry[], events: TraceEvent[]): ConversationTurn[] {
  const sortedEv = [...events].sort((a, b) => a.id - b.id);
  const turnEv = new Map<string, TraceEvent>();
  const modelEvents = new Map<string, TraceEvent[]>();
  const toolEvents = new Map<string, TraceEvent[]>();
  for (const e of sortedEv) {
    if (!e.turn_id) continue;
    if (e.kind === "turn") {
      turnEv.set(e.turn_id, e);
    } else if (e.kind === "model") {
      modelEvents.set(e.turn_id, [...(modelEvents.get(e.turn_id) ?? []), e]);
    } else if (e.kind === "tool") {
      toolEvents.set(e.turn_id, [...(toolEvents.get(e.turn_id) ?? []), e]);
    }
  }

  const groups: { key: string; turnId?: string; entries: Entry[] }[] = [];
  for (const entry of sortedEntries(entries)) {
    const tid = entry.turn_id || "";
    const last = groups[groups.length - 1];
    if (tid && last && last.turnId === tid) {
      last.entries.push(entry);
      continue;
    }
    if (!tid && last && last.turnId === undefined && last.key.startsWith("sep-")) {
      last.entries.push(entry);
      continue;
    }
    const key = tid || `sep-${entry.seq}`;
    groups.push({ key, turnId: tid || undefined, entries: [entry] });
  }

  let turnIndex = 0;
  const usedModelEvents = new Set<number>();
  const out: ConversationTurn[] = [];
  for (const g of groups) {
    const idx = g.turnId ? ++turnIndex : 0;
    const ev = g.turnId ? turnEv.get(g.turnId) : undefined;
    const mEvs = g.turnId ? (modelEvents.get(g.turnId) ?? []) : [];
    const tEvs = g.turnId ? (toolEvents.get(g.turnId) ?? []) : [];
    const turn: ConversationTurn = {
      key: g.key,
      turnId: g.turnId,
      index: idx,
      status: mapTurnStatus(ev?.status),
      start: g.entries[0]?.time ?? ev?.start,
      durationMs: ev?.duration_ms ?? 0,
      source: strField(attrsOf(ev), ["source", "input_source"]),
      items: [],
      modelIssues: { fail: 0, retry: 0, waitMs: 0 },
      bars: [],
    };

    for (const e of mEvs) {
      if (e.status === "error") turn.modelIssues.fail += 1;
      const retries = numField(attrsOf(e), ["retries"]) ?? 0;
      if (retries > 0) {
        turn.modelIssues.retry += retries;
        turn.modelIssues.waitMs += numField(attrsOf(e), ["retry_wait_ms"]) ?? 0;
      }
    }

    // 先按时间排事件，给脊线画耗时条（模型、工具、子 agent 与审批等待）
    const turnStart = Date.parse(g.entries[0]?.time ?? ev?.start ?? "") || 0;
    const allEvs = sortedEv.filter((e) => e.turn_id === g.turnId && ["model", "tool", "task", "denial", "tool_interrupted"].includes(e.kind));
    const bars: SpineBar[] = [];
    for (const e of allEvs) {
      const a = attrsOf(e);
      const started = Date.parse(e.start) || turnStart;
      const off = Math.max(0, started - turnStart);
      const waitMs = numField(a, ["approval_wait_ms"]) ?? 0;
      if (e.kind === "tool" && e.name === "agent") {
        bars.push({ id: `e${e.id}`, kind: "agent", name: e.name, startMs: off, durMs: e.duration_ms, status: e.status === "error" ? "error" : "ok" });
        continue;
      }
      if (e.kind === "tool") {
        if (waitMs > 0) bars.push({ id: `e${e.id}-wait`, kind: "approval", name: e.name, startMs: Math.max(0, off - waitMs), durMs: waitMs, status: "ok" });
        bars.push({ id: `e${e.id}`, kind: "tool", name: e.name, startMs: off, durMs: e.duration_ms, status: e.status === "error" ? "error" : "ok" });
      } else if (e.kind === "model") {
        bars.push({ id: `e${e.id}`, kind: "model", name: e.name, startMs: Math.max(0, off - (numField(a, ["retry_wait_ms"]) ?? 0)), durMs: e.duration_ms + (numField(a, ["retry_wait_ms"]) ?? 0), status: e.status === "error" ? "error" : "ok" });
      } else if (e.kind === "task") {
        bars.push({ id: `e${e.id}`, kind: "tool", name: e.name, startMs: off, durMs: e.duration_ms, status: e.status === "error" ? "error" : "ok" });
      }
    }
    turn.bars = bars;

    let consumedInput = false;
    const usedToolEvents = new Set<number>();
    for (const entry of g.entries) {
      const t = entry.type;
      if (t === "user") {
        const rawText = entry.content ?? "";
        const m = rawText.match(/^\[(来自[^\]]+)\]\s*/);
        const label = entry.steer ? "插话" : entry.notice ? "后台任务通知" : m?.[1];
        const tone = entry.notice ? "notice" : entry.steer ? "steer" : m ? "web" : undefined;
        if (!consumedInput && !entry.steer && !entry.notice) {
          consumedInput = true;
          turn.input = { seq: entry.seq, text: rawText, label, tone };
        } else {
          turn.items.push({ type: "injected", seq: entry.seq, text: rawText, label, tone });
        }
        continue;
      }
      if (t === "assistant") {
        if (entry.reasoning) {
          // 思考时长取该回合尚未匹配的模型调用耗时（模型调用包含思考与输出）
          const modelEv = mEvs.find((e) => !usedModelEvents.has(e.id));
          if (modelEv) usedModelEvents.add(modelEv.id);
          turn.items.push({ type: "think", seq: entry.seq, text: entry.reasoning, ms: modelEv?.duration_ms });
        }
        if (entry.content) turn.items.push({ type: "reply", seq: entry.seq, text: entry.content });
        continue;
      }
      if (t === "tool") {
        const ev = matchToolEvent(entry, tEvs.filter((e) => !usedToolEvents.has(e.id))) ?? tEvs.find((e) => !usedToolEvents.has(e.id) && e.name === entry.tool);
        if (ev) usedToolEvents.add(ev.id);
        const a = attrsOf(ev);
        const name = entry.tool || ev?.name || "tool";
        const exitCode = numField(a, ["exit_code"]);
        const waitMs = numField(a, ["approval_wait_ms"]);
        const isAgent = name === "agent" || (ev?.kind === "tool" && ev?.name === "agent");
        if (isAgent) {
          const summary = (entry.content ?? "").split("\n")[0] ?? "";
          turn.items.push({
            type: "agent",
            seq: entry.seq,
            name,
            title: strField(entry.raw, ["title", "prompt"]) ?? argsSummary(entry.args).slice(0, 80),
            summary,
            childId: strField(a, ["child_session_id", "session_id", "agent_session_id"]),
            durationMs: ev?.duration_ms,
            isError: entry.is_error || ev?.status === "error",
          });
          continue;
        }
        const tool: ToolView = {
          seq: entry.seq,
          name,
          argsText: argsSummary(entry.args),
          result: entry.content ?? "",
          isError: !!entry.is_error || ev?.status === "error",
          fullLen: entry.full_len,
          stub: entry.truncated,
          durationMs: ev?.duration_ms,
          waitMs,
          exitCode,
          running: ev?.status === "running",
        };
        turn.items.push({ type: "tool", ...tool });
        continue;
      }
      if (t === "denial" || t === "tool_interrupted") {
        turn.items.push({
          type: "divider",
          seq: entry.seq,
          kind: t,
          label: t === "denial" ? "拒绝" : "中断",
          detail: entry.content ?? "",
        });
        continue;
      }
      const div = dividerOf(entry);
      if (div) turn.items.push({ type: "divider", ...div });
    }
    // 拒绝与中断在后端只记事件（没有对应条目）：补成对话里的分隔行
    for (const e of sortedEv) {
      if (e.turn_id !== g.turnId) continue;
      if (e.kind !== "denial" && e.kind !== "tool_interrupted") continue;
      turn.items.push({
        type: "divider",
        seq: -e.id,
        kind: e.kind,
        label: e.kind === "denial" ? "拒绝" : "中断",
        detail: e.error || e.name,
      });
    }
    out.push(turn);
  }
  return out;
}

/** 返回某个回合的对话内定位锚点 id。 */
export function turnAnchorId(turnId: string): string {
  return `turn-${turnId}`;
}
