import type { Project, Session, SessionMeta } from "./types";
import type {
  Entry,
  EntryBody,
  EntryPage,
  EnvView,
  Issue,
  IssueCategory,
  IssueReport,
  SessionEvent,
  SessionHost,
  SessionInfo,
  SessionListItem,
  TimelineResponse,
  TraceAnalysis,
  TraceTimelineKind,
  TraceTimelineRow,
  TraceView,
  TraceViewEntry,
  TraceViewEvent,
} from "@/api/types";
import { buildRich, buildSmall } from "./rich";

// 开发假数据的唯一标记：正式构建在 import.meta.env.DEV 为 false 时不打包本模块，产物中不含它。
export const DEV_MOCK_MARKER = "__SUGA_DEV_MOCK__";
export const projects: Project[] = [
  { id: "p1", cwd: "~/work/demo-api" },
  { id: "p2", cwd: "~/work/acme-shop" },
  { id: "p3", cwd: "~/work/notes-cli" },
];

const M = "sonnet-5";
const meta = (m: Partial<SessionMeta> & Pick<SessionMeta, "id" | "title" | "project" | "status">): SessionMeta => ({
  short: m.id.replace("s", "sg-") + "k", origin: "chat", host: "none", updated: "刚刚", model: M, ...m,
});

export const sessionMetas: SessionMeta[] = [
  meta({ id: "s01", title: "给 config list 每行末尾加上 source", project: "p1", status: "done", origin: "web", host: "web_self", updated: "3 分钟前" }),
  meta({ id: "s02", title: "迁移订单查询到新索引", project: "p1", status: "running", host: "chat", hostPid: 41230, hostBusy: true, updated: "刚刚" }),
  meta({ id: "s03", title: "清理未使用的 feature flag", project: "p1", status: "need", origin: "web", host: "web_self", hasPending: true, updated: "12 分钟前" }),
  meta({ id: "s04", title: "评测 prompt 缓存命中率", project: "p1", status: "done", origin: "run", host: "locked", updated: "1 小时前" }),
  meta({ id: "s05", title: "审查 config get 的输出路径", project: "p1", status: "done", origin: "agent", parent: "s01", updated: "3 分钟前" }),
  meta({ id: "s06", title: "补 /healthz 的集成测试", project: "p1", status: "fail", origin: "acp", host: "acp", hostPid: 38812, updated: "昨天" }),
  meta({ id: "s07", title: "购物车金额舍入问题", project: "p2", status: "fail", updated: "2 小时前" }),
  meta({ id: "s08", title: "升级支付 SDK 到 v3", project: "p2", status: "running", origin: "web", host: "web_other", hostPid: 41877, updated: "5 分钟前" }),
  meta({ id: "s09", title: "商品列表分页重构", project: "p2", status: "done", updated: "昨天" }),
  meta({ id: "s10", title: "搜索接口超时排查", project: "p2", status: "done", origin: "sdk", updated: "3 天前" }),
  meta({ id: "s11", title: "读取 CSV 时的编码探测", project: "p3", status: "done", updated: "昨天" }),
  meta({ id: "s12", title: "增加 export --format yaml", project: "p3", status: "done", origin: "run", updated: "4 天前" }),
  meta({ id: "s13", title: "修复标签补全的崩溃", project: "p3", status: "fail", updated: "5 天前" }),
  meta({ id: "s14", title: "梳理 README 的安装步骤", project: "p3", status: "done", origin: "agent", parent: "s12", updated: "4 天前" }),
];

// 会话列表上的数字：错误事件数 / 子 agent 数（用内容算，不手写）
export function getSession(id: string): Session | undefined {
  const m = sessionMetas.find((x) => x.id === id);
  if (!m) return undefined;
  if (id.startsWith("n")) return { meta: m, turns: [] }; // 网页新建的会话：只有逐字输出的回合
  if (id === "s01") return { meta: m, turns: buildRich() };
  if (id === "s02") return { meta: m, turns: buildSmall(m.title, false, true) };
  return { meta: m, turns: buildSmall(m.title, m.status === "fail") };
}

export function errorCount(id: string): number {
  const s = getSession(id);
  if (!s) return 0;
  let n = 0;
  for (const t of s.turns) for (const it of t.items) {
    if ((it.kind === "tool" || it.kind === "model" || it.kind === "hook" || it.kind === "misc" || it.kind === "agent") && (it as { status: string }).status === "error") n++;
  }
  return n;
}
export const childCount = (id: string) => sessionMetas.filter((m) => m.parent === id).length;

// 待答项的初始数据：s03 有一个等人的写工具审批
export const env = {
  model: "sonnet-5（主）· haiku-5（整理）",
  checks: [{ label: "与会话记录核对", ok: true, note: "模型、工具集、审批档位一致" }, { label: "规则文件", ok: true, note: "2 个文件已加载" }, { label: "MCP 服务器", ok: false, note: "docs-search 启动失败（超时）" }],
  tools: [["read_file", "path: string"], ["edit_file", "path, old_string, new_string"], ["shell_exec", "command, timeout_ms?, background?"], ["grep", "pattern, path?"], ["agent", "prompt, agent?"]],
  skills: ["go-testing", "release-notes"],
  rules: ["~/work/demo-api/.suga/rules.yaml", "~/.suga/rules.yaml"],
  hooks: ["PreToolUse · deny-vendor-write", "PostToolUse · gofmt", "Stop · verify-tests"],
  mcp: [["docs-search", "失败"], ["issue-tracker", "已连接 · 7 个工具"]],
  memory: "文件后端 · 12 条",
};

// 新建会话（对话框）：直接追加到列表，由调用方 bump store 触发刷新
let created = 0;
export function addSession(title: string, project: string, model: string): SessionMeta {
  const m = meta({ id: `n${++created}`, title: title.slice(0, 40) || "新会话", project, status: "running", origin: "web", host: "web_self", model, updated: "刚刚" });
  sessionMetas.unshift(m);
  return m;
}

/** 供 DEV + ?mock=1 动态加载后使用：返回整套假数据并保留标记，同时接管 /api 请求供页面开发。 */
export function installDevMock() {
  installFetchMock();
  return { marker: DEV_MOCK_MARKER, projects, sessions: sessionMetas, getSession, env, addSession };
}

// ---------- 开发模式 API 假数据适配：把原型的会话/条目数据转换成真实 API 形状 ----------

const NOW = Date.now();
const isoAt = (hoursAgo: number) => new Date(NOW - hoursAgo * 3600_000).toISOString();

function cwdOf(m: SessionMeta): string {
  return projects.find((p) => p.id === m.project)?.cwd ?? projects[0].cwd;
}

// hostDTO：Go 的字段是 kind/pid?/state?/deliverable/takeoverable；frontend 阶段供页面演示待答项状态。
function hostFieldOf(m: SessionMeta): SessionHost {
  switch (m.host) {
    case "web_self":
      return {
        kind: "web_self",
        deliverable: false,
        takeoverable: false,
        frontend: { phase: m.hasPending ? "waiting" : m.status === "running" ? "turn" : "idle" },
      };
    case "chat":
      return {
        kind: "chat",
        pid: m.hostPid,
        deliverable: true,
        takeoverable: !m.hostBusy,
        frontend: { phase: m.hostBusy ? "turn" : "idle" },
      };
    case "web_other":
      return { kind: "web_other", pid: m.hostPid, deliverable: true, takeoverable: true };
    case "acp":
      return { kind: "acp", pid: m.hostPid, deliverable: true, takeoverable: false };
    default:
      return { kind: "none", deliverable: false, takeoverable: false };
  }
}

function updatedAtOf(id: string): string {
  const idx = Math.max(0, sessionMetas.findIndex((m) => m.id === id));
  return isoAt(idx * 0.3 + 0.01);
}

function sessionInfoOf(id: string): SessionInfo | undefined {
  const m = sessionMetas.find((x) => x.id === id);
  const ses = getSession(id);
  if (!m || !ses) return undefined;
  const createdAt = isoAt(12);
  return {
    id: m.id,
    short_name: m.short,
    title: m.title,
    cwd: cwdOf(m),
    status: m.status === "running" ? "running" : "open",
    origin: m.origin,
    parent: m.parent,
    created_at: createdAt,
    updated_at: updatedAtOf(id),
    turns: ses.turns.length,
    model: m.model,
    usage: usageOf(ses),
    issue_count: issuesOf(id).total,
    host: hostFieldOf(m),
  };
}

function usageOf(ses: Session): SessionInfo["usage"] {
  let calls = 0,
    input = 0,
    output = 0,
    cache = 0,
    cacheWrite = 0,
    cost = 0;
  for (const t of ses.turns)
    for (const it of t.items) {
      if (it.kind === "model") {
        calls += 1;
        input += it.inTok;
        output += it.outTok;
        cache += it.cacheTok;
        cost += it.cost;
      }
    }
  return {
    calls,
    input_tokens: input,
    output_tokens: output,
    cache_read_tokens: cache,
    cache_write_tokens: cacheWrite,
    cost_usd: cost,
  };
}

interface BuiltSession {
  entries: Entry[];
  events: TraceViewEvent[];
  modelsByTurn: Map<string, { inTok: number; tok: number; cost: number; reasoningChars: number; textChars: number; retries: number; retryWait: number; failed: number; ttft: number; calls: number }>;
}

const built = new Map<string, BuiltSession>();

function firstLine(s: string): string {
  return (s ?? "").split("\n")[0] ?? "";
}

function buildSession(id: string): BuiltSession | undefined {
  const cached = built.get(id);
  if (cached) return cached;
  const ses = getSession(id);
  if (!ses) return undefined;
  let seq = 0;
  let evID = 0;
  const entries: Entry[] = [];
  const events: TraceViewEvent[] = [];
  const modelsByTurn = new Map<string, { inTok: number; tok: number; cost: number; reasoningChars: number; textChars: number; retries: number; retryWait: number; failed: number; ttft: number; calls: number }>();
  const t0 = NOW - 3 * 3600_000;
  let clock = t0;
  const at = () => {
    clock += 5000;
    return new Date(clock).toISOString();
  };
  const addEvent = (ev: Omit<TraceViewEvent, "id" | "start"> & { start?: string }): TraceViewEvent => {
    const full: TraceViewEvent = { ...ev, id: ++evID, start: ev.start ?? at() };
    events.push(full);
    return full;
  };

  ses.turns.forEach((turn, ti) => {
    const tid = `t${turn.n}`;
    const turnStart = at();
    let turnMs = 0;
    modelsByTurn.set(tid, { inTok: 0, tok: 0, cost: 0, reasoningChars: 0, textChars: 0, retries: 0, retryWait: 0, failed: 0, ttft: 0, calls: 0 });
    const mt = modelsByTurn.get(tid)!;
    const userSeq = ++seq;
    entries.push({
      seq: userSeq,
      turn_id: tid,
      type: "user",
      created_at: turnStart,
      content: turn.input.text,
      steer: turn.input.src === "followup" ? true : undefined,
      notice: turn.input.src === "task" ? true : undefined,
    });

    for (const it of turn.items) {
      switch (it.kind) {
        case "model": {
          mt.calls++;
          mt.inTok += it.inTok;
          mt.tok += it.outTok;
          mt.cost += it.cost;
          mt.ttft += it.ttft;
          mt.retries += it.retries ?? 0;
          mt.retryWait += it.retryWaitMs ?? 0;
          if (it.status === "error") mt.failed++;
          turnMs += it.ms;
          addEvent({
            turn_id: tid,
            kind: "model",
            name: it.model,
            status: it.status,
            start: at(),
            duration_ms: it.ms,
            ttft_ms: it.ttft,
            input_tokens: it.inTok,
            output_tokens: it.outTok,
            cache_read_tokens: it.cacheTok,
            error: it.error,
            attrs: {
              attempt: it.attempt,
              retries: it.retries,
              retry_wait_ms: it.retryWaitMs,
              retry_reason: it.retryReason,
              fallback: it.fallback,
              cost_usd: it.cost,
            },
          });
          break;
        }
        case "think": {
          mt.reasoningChars += it.text.length;
          turnMs += it.ms;
          entries.push({ seq: ++seq, turn_id: tid, type: "assistant", created_at: at(), reasoning: it.text });
          break;
        }
        case "reply": {
          mt.textChars += it.text.length;
          entries.push({ seq: ++seq, turn_id: tid, type: "assistant", created_at: at(), content: it.text });
          break;
        }
        case "tool": {
          const callID = `c${seq + 1}`;
          const eSeq = ++seq;
          let args: Record<string, unknown> = { arg: it.args };
          try {
            args = JSON.parse(it.argsFull) as Record<string, unknown>;
          } catch {
            // 保留摘要参数
          }
          const isErr = it.status === "error";
          entries.push({
            seq: eSeq,
            turn_id: tid,
            type: "tool",
            created_at: at(),
            tool: it.name,
            call_id: callID,
            args,
            content: it.result,
            is_error: isErr,
            full_len: it.fullLen,
            truncated: (it.fullLen ?? 0) > it.result.length,
          });
          turnMs += it.ms + (it.waitMs ?? 0);
          addEvent({
            turn_id: tid,
            kind: "tool",
            name: it.name,
            status: it.status === "running" ? "running" : isErr ? "error" : "ok",
            start: at(),
            duration_ms: it.ms,
            error: isErr ? it.error ?? firstLine(it.result) : undefined,
            attrs: { call_id: callID, approval_wait_ms: it.waitMs, approval: it.approval, exit_code: it.exitCode, background: it.background },
            entries: [eSeq],
          });
          break;
        }
        case "agent": {
          const eSeq = ++seq;
          entries.push({
            seq: eSeq,
            turn_id: tid,
            type: "tool",
            created_at: at(),
            tool: "agent",
            call_id: `c${eSeq}`,
            args: { title: it.title },
            content: it.summary,
            is_error: it.status === "error",
          });
          turnMs += it.ms;
          addEvent({
            turn_id: tid,
            kind: "tool",
            name: "agent",
            status: it.status,
            start: at(),
            duration_ms: it.ms,
            attrs: { child_session_id: it.child },
            entries: [eSeq],
          });
          break;
        }
        case "task":
          addEvent({ turn_id: tid, kind: "task", name: "task", status: it.status, start: at(), duration_ms: it.ms, attrs: { arg: it.detail, kind: "watch" } });
          break;
        case "hook":
          addEvent({ turn_id: tid, kind: "hook", name: it.name, status: it.status, start: at(), duration_ms: it.ms, error: it.error });
          break;
        case "denial":
          addEvent({ turn_id: tid, kind: "denial", name: it.tool, status: "error", start: at(), duration_ms: 0, error: it.error, attrs: { arg: it.tool } });
          break;
        case "interrupt":
          addEvent({ turn_id: tid, kind: "tool_interrupted", name: it.tool, status: "error", start: at(), duration_ms: 0, error: it.reason, attrs: { call_id: it.tool } });
          break;
        case "injected": {
          const eSeq = ++seq;
          entries.push({ seq: eSeq, turn_id: tid, type: "user", created_at: at(), content: `[${it.label}] ${it.text}`, steer: it.tone === "steer" });
          if (it.tone === "steer") addEvent({ turn_id: tid, kind: "steer", name: it.label, status: "ok", start: at(), duration_ms: 0, attrs: { source: it.label }, entries: [eSeq] });
          break;
        }
        case "divider": {
          const eSeq = ++seq;
          entries.push({ seq: eSeq, turn_id: tid, type: it.type, created_at: at(), content: it.detail, raw: { summary: it.detail } });
          if (it.type === "compaction") addEvent({ turn_id: tid, kind: "compaction", name: "compaction", status: "ok", start: at(), duration_ms: 0, attrs: { reason: "context" }, entries: [eSeq] });
          break;
        }
        case "misc":
          addEvent({ turn_id: tid, kind: it.ev.startsWith("memory") ? "memory_write" : it.ev, name: it.name, status: it.status, start: at(), duration_ms: it.ms, error: it.error });
          break;
        default:
          break;
      }
    }
    addEvent({
      turn_id: tid,
      kind: "turn",
      name: "turn",
      status: turn.status === "ok" ? "completed" : turn.status === "cancelled" ? "cancelled" : turn.status === "running" ? "running" : "failed",
      start: turnStart,
      duration_ms: Math.max(turnMs, 1),
      attrs: { source: turn.input.src },
      entries: [userSeq],
    });
  });
  const res: BuiltSession = { entries, events, modelsByTurn };
  built.set(id, res);
  return res;
}

function timelineKindOf(e: TraceViewEvent): TraceTimelineKind {
  switch (e.kind) {
    case "turn":
    case "turn_input":
      return "turn";
    case "model":
      return "model";
    case "tool":
      return e.name === "agent" ? "agent" : "tool";
    case "denial":
    case "tool_interrupted":
      return "denial";
    case "task":
      return "task";
    case "compaction":
    case "plan":
    case "handoff":
    case "rewind":
      return "context";
    case "schedule":
      return "schedule";
    case "hook":
      return "hook";
    case "steer":
      return "steer";
    case "memory_write":
    case "memory_denied":
      return "memory";
    default:
      return "other";
  }
}

function timelineOf(id: string): TimelineResponse {
  const b = buildSession(id)!;
  const rows: TraceTimelineRow[] = b.events.map((e) => ({
    kind: timelineKindOf(e),
    event_id: e.id,
    session_id: id,
    turn_id: e.turn_id,
    event_kind: e.kind,
    name: e.name,
    status: e.status,
    error: e.error ? firstLine(e.error) : undefined,
    source: e.kind === "turn" || e.kind === "steer" ? (e.attrs?.source as string | undefined) : undefined,
    started_at: e.start,
    duration_ms: e.duration_ms,
    ttft_ms: e.ttft_ms,
    wait_ms: (e.attrs?.approval_wait_ms as number | undefined) ?? undefined,
    issue: e.status === "error" || !!e.error,
    retry: e.kind === "model" && Number(e.attrs?.retries ?? 0) > 0,
    attrs: e.attrs,
    entry_seqs: e.entries,
  }));
  rows.sort((a, b) => Date.parse(a.started_at) - Date.parse(b.started_at) || a.event_id - b.event_id);
  const modelRows = rows.filter((r) => r.kind === "model");
  const toolRows = rows.filter((r) => r.kind === "tool" || r.kind === "agent");
  const slow = [...toolRows].sort((a, c) => c.duration_ms - a.duration_ms)[0];
  const summary = {
    turns: rows.filter((r) => r.kind === "turn").length,
    model_calls: modelRows.length,
    tool_calls: toolRows.length,
    approval_wait_ms: rows.reduce((n, r) => n + (r.wait_ms ?? 0), 0),
    tool_errors: toolRows.filter((r) => r.issue).length,
    model_errors: modelRows.filter((r) => r.status === "error").length,
    retries: modelRows.filter((r) => r.retry).length,
    slowest_tool: slow?.name ?? "",
    slowest_tool_ms: slow?.duration_ms ?? 0,
    cost_usd: modelRows.reduce((n, r) => n + Number(r.attrs?.cost_usd ?? 0), 0),
  };
  return { rows, summary };
}

function issuesOf(id: string): IssueReport {
  const b = buildSession(id)!;
  const issues: Issue[] = [];
  const counts: Partial<Record<IssueCategory, number>> = {};
  const merged = new Map<string, Issue>();
  const add = (cat: IssueCategory, i: Omit<Issue, "category" | "count" | "event_ids">, evID: number, merge = false) => {
    counts[cat] = (counts[cat] ?? 0) + 1;
    if (merge) {
      const key = `${cat}|${i.turn_id}|${i.object}|${i.first_line}`;
      const ex = merged.get(key);
      if (ex) {
        const ids = ex.event_ids ?? [];
        ids.push(evID);
        ex.event_ids = ids;
        ex.count = ids.length;
        return;
      }
    }
    const issue: Issue = { ...i, category: cat, count: 1, event_ids: [evID] };
    if (merge) merged.set(`${cat}|${i.turn_id}|${i.object}|${i.first_line}`, issue);
    issues.push(issue);
  };
  for (const e of b.events) {
    const base = { session_id: id, turn_id: e.turn_id, at: e.start };
    if (e.kind === "tool") {
      if (e.status === "error") add("tool_failed", { ...base, object: e.name, first_line: firstLine(e.error ?? "") }, e.id, true);
      else if (e.name === "shell_exec" && Number(e.attrs?.exit_code ?? 0) !== 0)
        add("shell_exit", { ...base, object: e.name, first_line: `exit=${e.attrs?.exit_code}`, exit_code: Number(e.attrs?.exit_code) }, e.id, true);
    } else if (e.kind === "model") {
      if (e.status === "error") add("model_failed", { ...base, object: e.name, first_line: firstLine(e.error ?? ""), attempt: Number(e.attrs?.attempt ?? 1), fallback: !!e.attrs?.fallback }, e.id);
      if (Number(e.attrs?.retries ?? 0) > 0)
        add("model_retry", { ...base, object: e.name, first_line: `retries=${e.attrs?.retries}`, retry_wait_ms: Number(e.attrs?.retry_wait_ms ?? 0), retry_reason: String(e.attrs?.retry_reason ?? "") }, e.id);
    } else if (e.kind === "denial") add("denial", { ...base, object: e.name, first_line: firstLine(e.error ?? "") }, e.id);
    else if (e.kind === "tool_interrupted") add("interrupted", { ...base, object: e.name, first_line: firstLine(e.error ?? "") }, e.id);
    else if ((e.kind === "hook" || e.kind === "schedule" || e.kind === "memory_write") && e.status === "error") add("other", { ...base, object: `${e.kind}/${e.name}`, first_line: firstLine(e.error ?? "error") }, e.id);
  }
  issues.sort((a, c) => Date.parse(a.at) - Date.parse(c.at));
  return { issues, counts, total: Object.values(counts).reduce((n, v) => n + (v ?? 0), 0) };
}

function analysisOf(id: string): TraceAnalysis {
  const b = buildSession(id)!;
  const ses = getSession(id)!;
  const tools: Record<string, number> = {};
  const toolErrors: Record<string, number> = {};
  let modelCalls = 0,
    toolCalls = 0,
    input = 0,
    cache = 0,
    output = 0,
    modelMs = 0,
    toolMs = 0,
    reasoning = 0,
    text = 0,
    failed = 0,
    retries = 0,
    retryWait = 0,
    agents = 0,
    agentMs = 0;
  for (const t of ses.turns)
    for (const it of t.items) {
      if (it.kind === "model") {
        modelCalls++;
        input += it.inTok;
        cache += it.cacheTok;
        output += it.outTok;
        modelMs += it.ms;
        if (it.status === "error") failed++;
        retries += it.retries ?? 0;
        retryWait += it.retryWaitMs ?? 0;
      } else if (it.kind === "tool") {
        toolCalls++;
        tools[it.name] = (tools[it.name] ?? 0) + 1;
        if (it.status === "error") toolErrors[it.name] = (toolErrors[it.name] ?? 0) + 1;
        toolMs += it.ms;
      } else if (it.kind === "think") reasoning += it.text.length;
      else if (it.kind === "reply") text += it.text.length;
      else if (it.kind === "agent") {
        agents++;
        agentMs += it.ms;
      }
    }
  const base: TraceAnalysis = {
    model_calls: modelCalls,
    tool_calls: toolCalls,
    parallel_steps: 0,
    max_calls_per_step: 1,
    input_tokens: input,
    cache_read_tokens: cache,
    output_tokens: output,
    model_ms: modelMs,
    tool_ms: toolMs,
    reasoning_chars: reasoning,
    text_chars: text,
    tools,
    tool_errors: toolErrors,
    reads_after_write: 0,
    shell_runs: tools["shell_exec"] ?? 0,
    shell_failures: toolErrors["shell_exec"] ?? 0,
    test_runs: 0,
    test_runs_after_pass: 0,
    explore_steps: 0,
    write_to_green_steps: 0,
    after_green_steps: 0,
    edit_steps: 0,
    single_edit_steps: 0,
    shell_stderr_exit0: 0,
    spills: 0,
    minimized: 0,
    folds: 0,
    uncached_input_tokens: input - cache,
    uncached_fresh: 0,
    uncached_provider: 0,
    failed_attempts: failed,
    prefix_reused_tokens: cache,
    prefix_reuse_rate: input > 0 ? cache / input : 0,
    prefix_reuse_read_tokens: cache,
    compactions: ses.turns.filter((t) => t.items.some((i) => i.kind === "divider" && i.type === "compaction")).length,
    retries,
    retry_wait_ms: retryWait,
    background_tasks: ses.turns.reduce((n, t) => n + t.items.filter((i) => i.kind === "task").length, 0),
    background_ms: 0,
    watch_tasks: 0,
    watch_runs: 0,
    watch_changes: 0,
    stop_hooks: 0,
    background_overlap_ms: 0,
    task_waits: 0,
    task_wait_ms: 0,
    immediate_waits: 0,
    agent_calls: agents,
    agent_steps: 0,
    agent_tool_calls: 0,
    agent_input_tokens: 0,
    agent_cache_read_tokens: 0,
    agent_output_tokens: 0,
    agent_cost_usd: 0,
    agent_ms: agentMs,
  };
  return base;
}

// eventDTO（/events 与流 events）：started_at + session_id，没有关联条目列表。
function sessionEventOf(id: string, e: TraceViewEvent): SessionEvent {
  return {
    id: e.id,
    session_id: id,
    turn_id: e.turn_id,
    kind: e.kind,
    name: e.name,
    status: e.status,
    started_at: e.start,
    duration_ms: e.duration_ms,
    ttft_ms: e.ttft_ms,
    input_tokens: e.input_tokens,
    output_tokens: e.output_tokens,
    cache_read_tokens: e.cache_read_tokens,
    cache_write_tokens: e.cache_write_tokens,
    error: e.error,
    attrs: e.attrs,
  };
}

// traceEntry（TraceView.entries）：时间字段是 time，没有 truncated/full_len。
function traceEntryOf(e: Entry): TraceViewEntry {
  return {
    seq: e.seq,
    turn_id: e.turn_id,
    type: e.type,
    time: e.created_at,
    role: e.role,
    content: e.content,
    reasoning: e.reasoning,
    call_id: e.call_id,
    tool: e.tool,
    args: e.args,
    is_error: e.is_error,
    batch: e.batch,
    notice: e.notice,
    steer: e.steer,
    raw: e.raw,
  };
}

function traceOf(id: string): TraceView | undefined {
  const info = sessionInfoOf(id);
  const b = buildSession(id);
  if (!info || !b) return undefined;
  return {
    session: { id: info.id, title: info.title, cwd: info.cwd, status: info.status, created_at: info.created_at, updated_at: info.updated_at },
    events: b.events,
    entries: b.entries.map(traceEntryOf),
    analysis: analysisOf(id),
  };
}

function envOf(): EnvView {
  return {
    workspace: projects[0].cwd,
    manifest: {
      version: "v0.69.0-mock",
      models: { main: { provider: "mock", model: "sonnet-5" } },
      tools: [
        { name: "shell_exec", needs_allow_write: true },
        { name: "read_file", needs_allow_write: false },
        { name: "edit_file", needs_allow_write: true },
      ],
      memory: [{ scope: "project", backend: "file" }],
      write_policy: "ask",
    },
    tools: [
      { name: "read_file", description: "读取文件", input_schema: { type: "object", properties: { path: { type: "string" } } } },
      { name: "edit_file", description: "修改文件", input_schema: { type: "object", properties: { path: { type: "string" }, old_string: { type: "string" }, new_string: { type: "string" } } } },
      { name: "shell_exec", description: "执行命令", input_schema: { type: "object", properties: { command: { type: "string" }, timeout_ms: { type: "number" }, background: { type: "boolean" } } } },
    ],
    skills: env.skills,
    skills_stats: { listed: env.skills.length, named: 0, preloaded: 0, total: env.skills.length },
    skills_text: `skills:\n${env.skills.join("\n")}`,
    rules: { file: "AGENTS.md", files: [
      { path: `${projects[0].cwd}/AGENTS.md`, exists: true, bytes: 128 },
      { path: `${projects[0].cwd}/CLAUDE.md`, exists: false, bytes: 0 },
    ], text: "# 项目规则（mock）", hash: "0000000000000000" },
    hooks: { enabled: true, off: false, config: env.hooks.join("\n") },
    mcp_servers: env.mcp.map(([id]) => ({ id, command: id === "docs-search" ? "docs-mcp" : "issue-mcp", args: ["--stdio"], env_keys: [] })),
  };
}

function json(data: unknown, status = 200): Response {
  return new Response(JSON.stringify(data), { status, headers: { "Content-Type": "application/json" } });
}

function listSessions(url: URL): SessionListItem[] {
  const q = (url.searchParams.get("q") ?? "").toLowerCase();
  const status = url.searchParams.get("status");
  const origin = url.searchParams.get("origin");
  const agents = url.searchParams.get("agents") === "1";
  const errors = url.searchParams.get("errors") === "1";
  let metas = sessionMetas.filter((m) => {
    if (!agents && m.origin === "agent") return false;
    if (origin && m.origin !== origin) return false;
    if (errors && !errorCount(m.id)) return false;
    if (q && !(m.title.toLowerCase().includes(q) || m.id.startsWith(q) || m.short.startsWith(q))) return false;
    return true;
  });
  if (status) {
    metas = metas.filter((m) => {
      const s = m.status === "running" ? "running" : m.status === "need" ? "need" : m.status === "done" || m.status === "fail" ? "idle" : "idle";
      return s === status;
    });
  }
  return metas.map((m) => ({
    id: m.id,
    short_name: m.short,
    title: m.title,
    cwd: cwdOf(m),
    status: m.status === "running" ? "running" : "open",
    origin: m.origin,
    parent: m.parent,
    created_at: isoAt(12),
    updated_at: updatedAtOf(m.id),
    host: hostFieldOf(m),
    children: childCount(m.id),
    error_count: errorCount(m.id),
  }));
}

function handleApi(url: URL, init?: RequestInit): Response | Promise<Response> | undefined {
  const p = url.pathname;
  const method = (init?.method ?? "GET").toUpperCase();
  if (p === "/api/info") return json({ version: "v0.69.0-mock", suga_home: "~/.suga", start_dir: projects[0].cwd, lang: "zh", models: ["sonnet-5", "haiku-5"], default_model: "sonnet-5", approvals: ["normal", "strict", "auto-edit"] });
  if (p === "/api/projects") return json({ projects: projects.map((pr, i) => ({ cwd: pr.cwd, session_count: sessionMetas.filter((m) => m.project === pr.id).length, updated_at: isoAt(i * 0.3), running: sessionMetas.some((m) => m.project === pr.id && m.status === "running") })) });
  if (p === "/api/sessions" && method === "GET") return json({ sessions: listSessions(url) });
  const m = p.match(/^\/api\/sessions\/([^/]+)(?:\/(.*))?$/);
  if (!m) return undefined;
  const id = decodeURIComponent(m[1]);
  const rest = m[2] ?? "";
  if (rest === "") return json(sessionInfoOf(id) ?? { error: { code: "not_found", message: "session not found" } }, sessionInfoOf(id) ? 200 : 404);
  if (rest === "entries") {
    const b = buildSession(id);
    if (!b) return json({ error: { code: "not_found", message: "session not found" } }, 404);
    const since = Number(url.searchParams.get("since_seq") ?? 0);
    const page: EntryPage = { entries: since > 0 ? b.entries.filter((e) => e.seq > since) : b.entries };
    return json(page);
  }
  const body = rest.match(/^entries\/(\d+)\/body$/);
  if (body) {
    const b = buildSession(id);
    const entry = b?.entries.find((e) => e.seq === Number(body[1]));
    if (!entry) return json({ error: { code: "not_found", message: "entry not found" } }, 404);
    const out: EntryBody = { ...entry, truncated: false };
    return json(out);
  }
  if (rest === "events") {
    const b = buildSession(id);
    if (!b) return json({ error: { code: "not_found", message: "session not found" } }, 404);
    const after = Number(url.searchParams.get("after_id") ?? 0);
    const rows = (after > 0 ? b.events.filter((e) => e.id > after) : b.events).map((e) => sessionEventOf(id, e));
    return json({ events: rows });
  }
  if (rest === "timeline") {
    if (!buildSession(id)) return json({ error: { code: "not_found", message: "session not found" } }, 404);
    return json(timelineOf(id));
  }
  if (rest === "issues") {
    if (!buildSession(id)) return json({ error: { code: "not_found", message: "session not found" } }, 404);
    return json(issuesOf(id));
  }
  if (rest === "trace") {
    const t = traceOf(id);
    return t ? json(t) : json({ error: { code: "not_found", message: "session not found" } }, 404);
  }
  if (rest === "env") return json(envOf());
  if (rest === "stream") {
    // 开发假数据不推送增量：返回一个保持打开的 SSE 流，避免退避重连刷屏。
    const stream = new ReadableStream<Uint8Array>({ start() {} });
    return new Response(stream, { status: 200, headers: { "Content-Type": "text/event-stream" } });
  }
  return json({ error: { code: "not_found", message: "not found" } }, 404);
}

let fetchInstalled = false;
function installFetchMock(): void {
  if (fetchInstalled || typeof window === "undefined") return;
  fetchInstalled = true;
  const orig = window.fetch.bind(window);
  window.fetch = (input: RequestInfo | URL, init?: RequestInit): Promise<Response> => {
    const raw = typeof input === "string" ? input : input instanceof URL ? input.toString() : input.url;
    if (raw.startsWith("/api/")) {
      const res = handleApi(new URL(raw, window.location.origin), init);
      if (res) return Promise.resolve(res);
    }
    return orig(input, init);
  };
}
