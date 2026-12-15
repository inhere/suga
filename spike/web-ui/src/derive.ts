import type { Item, Session, Turn } from "./types";
import { getSession } from "./data/mock";

// 时间线归类、问题列表、统计：都从同一份回合条目派生（设计里在 internal/personal 计算，原型在前端算）

export type RowType = "turn" | "model" | "tool" | "approval" | "denial" | "agent" | "task" | "context" | "schedule" | "hook" | "inject" | "memory" | "other";
export const rowTypeLabel: Record<RowType, string> = {
  turn: "回合", model: "模型调用", tool: "工具", approval: "审批等待", denial: "拒绝与中断", agent: "子 agent", task: "后台任务",
  context: "压缩与上下文", schedule: "整理与调度", hook: "hook", inject: "插话与投递", memory: "记忆", other: "其他",
};

export interface TRow {
  id: string; // 事件 id；检查器与 ?ev= 都用它
  itemId: string; // 对应条目 id（对话里的工具行）
  turn: number;
  type: RowType;
  name: string;
  detail: string;
  start: number; // 会话内毫秒偏移
  dur: number;
  ttft?: number;
  waitMs?: number;
  status: "ok" | "error" | "running";
  retry?: boolean;
  depth: number;
  child?: string; // agent 行的子会话
  src?: string; // turn_input 来源
  cost?: number;
  item?: Item;
}

export function itemDur(it: Item): number {
  switch (it.kind) {
    case "think": case "tool": case "model": case "agent": case "hook": case "misc": case "task": return it.ms;
    default: return 0;
  }
}

const GAP = 25000; // 回合之间的间隔（用户阅读与输入）

// 一个回合在会话时间轴上的起点与总时长（任务并发，不推进游标）
export function turnSpans(turns: Turn[]) {
  let cursor = 0;
  return turns.map((t) => {
    const start = cursor;
    let c = start;
    for (const it of t.items) {
      if (it.kind === "tool" && it.waitMs) c += it.waitMs;
      if (it.kind !== "task") c += itemDur(it);
    }
    cursor = c + GAP;
    return { start, dur: Math.max(c - start, 1) };
  });
}

export function buildRows(s: Session, depth = 0, base = 0, idPrefix = ""): TRow[] {
  const rows: TRow[] = [];
  const spans = turnSpans(s.turns);
  s.turns.forEach((t, ti) => {
    const sp = spans[ti];
    let c = base + sp.start;
    rows.push({ id: `${idPrefix}turn-${t.n}`, itemId: "", turn: t.n, type: "turn", name: `回合 ${t.n}`, detail: t.input.text.slice(0, 60), start: c, dur: sp.dur, status: t.status === "ok" ? "ok" : t.status === "running" ? "running" : "error", depth, src: t.input.src });
    for (const it of t.items) {
      const id = idPrefix + it.id;
      const mk = (r: Partial<TRow> & Pick<TRow, "type" | "name">): TRow => ({ id, itemId: it.id, turn: t.n, detail: "", start: c, dur: 0, status: "ok", depth, item: it, ...r });
      switch (it.kind) {
        case "model":
          rows.push(mk({ type: "model", name: it.model, detail: `输入 ${it.inTok} · 缓存 ${it.cacheTok} · 输出 ${it.outTok}${it.attempt ? ` · 第 ${it.attempt} 次尝试` : ""}${it.error ? ` · ${it.error}` : ""}`, dur: it.ms, ttft: it.ttft, status: it.status, retry: !!it.retries, cost: it.cost }));
          c += it.ms; break;
        case "think": c += it.ms; break;
        case "tool":
          if (it.waitMs) { rows.push(mk({ id: `${id}~w`, type: "approval", name: `审批等待 · ${it.name}`, detail: it.approval ?? "", dur: it.waitMs })); c += it.waitMs; }
          rows[rows.push(mk({ type: "tool", name: it.name, detail: it.args, dur: it.ms, status: it.status === "running" ? "running" : it.status === "error" || (it.exitCode ?? 0) !== 0 ? "error" : "ok", waitMs: it.waitMs })) - 1].start = c;
          c += it.ms; break;
        case "agent":
          rows.push(mk({ type: "agent", name: `agent · ${it.title}`, detail: it.summary, dur: it.ms, status: it.status, child: it.child }));
          c += it.ms; break;
        case "task": rows.push(mk({ type: "task", name: `任务 · ${it.name}`, detail: it.detail, dur: it.ms, status: it.status })); break;
        case "hook": rows.push(mk({ type: "hook", name: it.name, dur: it.ms, status: it.status, detail: it.error ?? "" })); c += it.ms; break;
        case "denial": rows.push(mk({ type: "denial", name: `拒绝 · ${it.tool}`, detail: it.error, status: "error", dur: 400 })); break;
        case "interrupt": rows.push(mk({ type: "denial", name: `中断 · ${it.tool}`, detail: it.reason, status: "error", dur: 400 })); break;
        case "injected": rows.push(mk({ type: "inject", name: it.tone === "steer" ? "插话" : "投递", detail: `[${it.label}] ${it.text}`, dur: 400 })); break;
        case "divider": rows.push(mk({ type: "context", name: it.label, detail: it.detail, dur: 400 })); break;
        case "misc":
          rows.push(mk({ type: it.ev === "schedule" ? "schedule" : it.ev.startsWith("memory") ? "memory" : "other", name: it.name, dur: it.ms, status: it.status, detail: it.error ?? it.ev })); c += it.ms; break;
        default: break;
      }
    }
    // 取消或失败且没有 interrupt 条目的回合，单独记一条
    if ((t.status === "cancelled" || t.status === "error") && !t.items.some((x) => x.kind === "interrupt")) {
      rows.push({ id: `${idPrefix}turn-${t.n}-end`, itemId: "", turn: t.n, type: "denial", name: `回合 ${t.n} ${t.status === "cancelled" ? "被取消" : "失败"}`, detail: "", start: c, dur: 400, status: "error", depth });
    }
  });
  return rows;
}

export function totalDur(s: Session): number {
  const sp = turnSpans(s.turns);
  const last = sp[sp.length - 1];
  return last ? last.start + last.dur : 1;
}

// ---------- 问题 ----------
export type IssueCat = "tool" | "model" | "retry" | "denial" | "interrupt" | "other";
export const issueCatLabel: Record<IssueCat, string> = { tool: "工具失败", model: "模型调用失败", retry: "模型重试", denial: "拒绝", interrupt: "中断", other: "其他" };

export interface Issue {
  key: string; cat: IssueCat; turn: number; subject: string; first: string; count: number; ms?: number; exit?: number;
  rowIds: string[]; // 时间线行 id（第一条用于跳转）
  itemIds: string[];
  sub?: string; // 子会话标题
  extra?: string;
}

export function buildIssues(s: Session, withAgents: boolean): Issue[] {
  const out = new Map<string, Issue>();
  const add = (i: Omit<Issue, "key" | "count" | "rowIds" | "itemIds">, rowId: string, itemId: string) => {
    const key = `${i.cat}|${i.turn}|${i.subject}|${i.first}`; // 同回合同工具同错误首行合并
    const ex = out.get(key);
    if (ex) { ex.count++; ex.rowIds.push(rowId); ex.itemIds.push(itemId); }
    else out.set(key, { ...i, key, count: 1, rowIds: [rowId], itemIds: [itemId] });
  };
  const scan = (ses: Session, prefix: string, sub?: string) => {
    for (const t of ses.turns) {
      for (const it of t.items) {
        const rid = prefix + it.id;
        switch (it.kind) {
          case "tool":
            if (it.status === "error") add({ cat: "tool", turn: t.n, subject: it.name, first: (it.error ?? it.result).split("\n")[0], ms: it.ms, sub }, rid, it.id);
            else if ((it.exitCode ?? 0) !== 0) add({ cat: "tool", turn: t.n, subject: it.name, first: `退出码 ${it.exitCode}`, ms: it.ms, exit: it.exitCode, sub, extra: it.args }, rid, it.id);
            break;
          case "model":
            if (it.status === "error") add({ cat: "model", turn: t.n, subject: it.model, first: it.error ?? "", extra: `第 ${it.attempt ?? 1} 次尝试${it.fallback ? " · 已降级" : ""}`, sub }, rid, it.id);
            if ((it.retries ?? 0) > 0) add({ cat: "retry", turn: t.n, subject: it.model, first: `重试 ${it.retries} 次`, extra: `等待 ${((it.retryWaitMs ?? 0) / 1000).toFixed(1)}s · ${it.retryReason ?? ""}`, sub }, rid, it.id);
            break;
          case "denial": add({ cat: "denial", turn: t.n, subject: it.tool, first: it.error, sub }, rid, it.id); break;
          case "interrupt": add({ cat: "interrupt", turn: t.n, subject: it.tool, first: it.reason, sub }, rid, it.id); break;
          case "hook": case "misc": if (it.status === "error") add({ cat: "other", turn: t.n, subject: it.kind === "hook" ? it.name : it.ev, first: it.error ?? "error", sub }, rid, it.id); break;
          default: break;
        }
      }
    }
  };
  scan(s, "");
  if (withAgents) {
    for (const t of s.turns) for (const it of t.items) {
      if (it.kind === "agent") { const c = getSession(it.child); if (c) scan(c, `${it.child}:`, c.meta.title); }
    }
  }
  return [...out.values()].sort((a, b) => a.turn - b.turn);
}

// 问题数：合并前条数；错误事件数：status=error 的事件条数（两个口径不同，设计“问题与错误”）
export const issueTotal = (list: Issue[]) => list.reduce((n, i) => n + i.count, 0);

// ---------- 分析 ----------
export function analyze(s: Session) {
  const tools = new Map<string, { calls: number; fails: number; ms: number }>();
  let models = 0, failed = 0, retries = 0, retryWait = 0, inTok = 0, cacheTok = 0, outTok = 0, cost = 0, wait = 0, agents = 0, tasks = 0, thinkMs = 0, ttftSum = 0;
  for (const t of s.turns) for (const it of t.items) {
    if (it.kind === "tool") {
      const r = tools.get(it.name) ?? { calls: 0, fails: 0, ms: 0 };
      r.calls++; r.ms += it.ms; if (it.status === "error") r.fails++;
      tools.set(it.name, r); wait += it.waitMs ?? 0;
    } else if (it.kind === "model") {
      models++; inTok += it.inTok; cacheTok += it.cacheTok; outTok += it.outTok; cost += it.cost; ttftSum += it.ttft;
      if (it.status === "error") failed++;
      retries += it.retries ?? 0; retryWait += it.retryWaitMs ?? 0;
    } else if (it.kind === "agent") agents++;
    else if (it.kind === "task") tasks++;
    else if (it.kind === "think") thinkMs += it.ms;
  }
  return { turns: s.turns.length, models, failed, retries, retryWait, inTok, cacheTok, outTok, cost, wait, agents, tasks, thinkMs, avgTtft: models ? ttftSum / models : 0, tools: [...tools.entries()].map(([name, v]) => ({ name, ...v })).sort((a, b) => b.calls - a.calls), dur: totalDur(s) };
}

// 一个回合在模型调用上的失败 / 重试数（脊线节点旁的小标）
export function turnModelIssues(t: Turn) {
  let fail = 0, retry = 0, wait = 0;
  for (const it of t.items) if (it.kind === "model") { if (it.status === "error") fail++; retry += it.retries ?? 0; wait += it.retryWaitMs ?? 0; }
  return { fail, retry, wait };
}
