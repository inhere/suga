import { getState, setState, type LiveTurn, type Seg } from "./store";
import type { Host, Pending, QOption } from "./types";

// 逐字输出与待答项的模拟：定时器按“思考 → 正文 → 工具 → 审批 → 正文”的剧本推进。
// 真实实现里这些来自流的 delta / tool / pending 事件，原型只演示界面行为。
const sleep = (ms: number) => new Promise((r) => setTimeout(r, ms));
class Cancel extends Error {}

interface Ctl { cancelled: boolean; steers: string[]; queue: string[]; waiters: Map<string, (r: string | null) => void> }
const ctls = new Map<string, Ctl>(); // 每个会话一个当前回合的控制块

const THINK = "用户要在 config list 的每行末尾带上来源。先确认现有实现里 Entry 是否已有 Source 字段，再决定是改格式化函数还是改数据结构。改动应该很小：只动输出格式，测试期望同步。";
const PART_A = "我先看一下 `config list` 当前的输出实现。";
const PART_B = "读完了，现状如下：\n\n- 每行只输出 `key = value`\n- `Entry.Source` 已经有，只是没有打印\n- 表格模式缺少这一列\n\n我先改文本模式的格式化函数：";
const PART_C = "改好了，核心改动如下：\n\n```go\nfunc formatEntry(e Entry) string {\n\treturn e.Key + \" = \" + e.Value + \" (\" + e.Source + \")\"\n}\n```\n\n三种输出模式的效果：\n\n| 模式 | 示例 | 备注 |\n|---|---|---|\n| 文本 | `log.level = info (default)` | 来源在行末 |\n| JSON | `{\"source\":\"user\"}` | 新增字段 |\n| 表格 | `KEY  VALUE  SOURCE` | 新增一列 |\n\n接下来可以跑一遍测试确认。";
const PART_REJECT = "好的，我没有修改文件。如果你想先看改动再决定，我可以把补丁贴出来。";

const DIFF = `--- a/internal/cli/config_list.go
+++ b/internal/cli/config_list.go
@@ -18,7 +18,7 @@
 func formatEntry(e Entry) string {
-	return e.Key + " = " + e.Value
+	return e.Key + " = " + e.Value + " (" + e.Source + ")"
 }`;

export const approvalOptions: QOption[] = [
  { reply: "y", label: "approval.allow_once", category: "allow_once", def: true },
  { reply: "a", label: "approval.allow_always", category: "allow_always" },
  { reply: "n", label: "approval.reject_once", category: "reject_once" },
  { reply: "N", label: "approval.reject_always", category: "reject_always" },
];
const persistOptions: QOption[] = [
  { reply: "project", label: "persist.project", category: "choice" },
  { reply: "user", label: "persist.user", category: "choice" },
  { reply: "", label: "persist.session", category: "choice", def: true }, // Reply 为空串是合法回答
];

let qn = 0;
const patchLive = (sid: string, id: string, fn: (l: LiveTurn) => void) =>
  setState((s) => ({ live: { ...s.live, [sid]: (s.live[sid] ?? []).map((l) => (l.id === id ? (fn(l), { ...l, segs: [...l.segs] }) : l)) } }));
const patchPending = (sid: string, qid: string, p: Partial<Pending>) =>
  setState((s) => ({ pendings: { ...s.pendings, [sid]: (s.pendings[sid] ?? []).map((q) => (q.qid === qid ? { ...q, ...p } : q)) } }));

// 发出待答项并等回答；allow/reject_always 之后按配置再出 rule_persist 第二张卡片
export async function ask(sid: string, base: Omit<Pending, "qid" | "state">): Promise<string | null> {
  const ctl = ctls.get(sid) ?? { cancelled: false, steers: [], queue: [], waiters: new Map() };
  ctls.set(sid, ctl);
  const qid = `q-${++qn}`;
  setState((s) => ({ pendings: { ...s.pendings, [sid]: [...(s.pendings[sid] ?? []), { ...base, qid, state: "open" }] } }));
  const reply = await new Promise<string | null>((res) => ctl.waiters.set(qid, res));
  if (reply === null) { patchPending(sid, qid, { state: "cancelled" }); return null; }
  const opt = base.options.find((o) => o.reply === reply);
  patchPending(sid, qid, { state: "answered", answer: opt?.label });
  scheduleDrop(sid, qid);
  if (base.kind === "tool_approval" && (opt?.category === "allow_always" || opt?.category === "reject_always")) {
    await ask(sid, {
      kind: "rule_persist", tool: base.tool, prompt: "要把这条规则写到哪里？",
      details: `规则：${opt.category === "allow_always" ? "允许" : "拒绝"} ${base.tool} 写入 internal/cli/**`, options: persistOptions,
    });
  }
  return reply;
}
function scheduleDrop(sid: string, qid: string) {
  setTimeout(() => setState((s) => ({ pendings: { ...s.pendings, [sid]: (s.pendings[sid] ?? []).filter((q) => q.qid !== qid || q.state === "open") } })), 2600);
}

// 页面点按钮：reply 必须是某个选项的 Reply（服务端校验），其余 400
export function answerPending(sid: string, qid: string, reply: string) {
  const ctl = ctls.get(sid);
  const q = (getState().pendings[sid] ?? []).find((x) => x.qid === qid);
  if (!q || q.state !== "open" || !q.options.some((o) => o.reply === reply)) return;
  ctl?.waiters.get(qid)?.(reply);
  ctl?.waiters.delete(qid);
}

async function typeInto(ctl: Ctl, full: string, apply: (s: string) => void) {
  for (let i = 0; i <= full.length; i += 3) {
    if (ctl.cancelled) throw new Cancel();
    apply(full.slice(0, Math.min(i, full.length)));
    await sleep(26);
  }
  apply(full);
}

async function script(sid: string, lt: LiveTurn, ctl: Ctl) {
  const p = (fn: (l: LiveTurn) => void) => patchLive(sid, lt.id, fn);
  const pushText = (): number => { let idx = -1; p((l) => { l.segs.push({ t: "text", text: "" }); idx = l.segs.length - 1; }); return idx; };
  const writeText = (idx: number) => (s: string) => p((l) => { (l.segs[idx] as Extract<Seg, { t: "text" }>).text = s; });
  const t0 = Date.now();
  // 1. 思考：逐字
  await typeInto(ctl, THINK, (s) => p((l) => { l.think = s; l.thinkMs = Date.now() - t0; }));
  // 2. 正文第一段
  p((l) => { l.phase = "replying"; });
  let i = pushText();
  await typeInto(ctl, PART_A, writeText(i));
  // 3. 工具：运行 -> 完成
  p((l) => { l.phase = "tool"; l.segs.push({ t: "tool", id: "lt1", name: "read_file", args: "internal/cli/config_list.go", status: "running", ms: 0 }); });
  const ts = Date.now();
  const tick = setInterval(() => p((l) => { const s = l.segs.find((x) => x.t === "tool" && x.id === "lt1"); if (s && s.t === "tool" && s.status === "running") s.ms = Date.now() - ts; }), 100);
  await sleep(1400);
  clearInterval(tick);
  if (ctl.cancelled) throw new Cancel();
  p((l) => { const s = l.segs.find((x) => x.t === "tool" && x.id === "lt1"); if (s && s.t === "tool") { s.status = "ok"; s.ms = 1400; } });
  // 4. 正文第二段
  p((l) => { l.phase = "replying"; });
  i = pushText();
  await typeInto(ctl, PART_B, writeText(i));
  // 5. 写工具审批
  p((l) => { l.phase = "waiting"; l.segs.push({ t: "tool", id: "lt2", name: "edit_file", args: "internal/cli/config_list.go", status: "running", ms: 0, note: "等待审批" }); });
  const reply = await ask(sid, {
    kind: "tool_approval", tool: "edit_file", prompt: "edit_file 想修改 internal/cli/config_list.go，是否允许？",
    details: "工作目录 ~/work/demo-api · 审批档位 normal", args: '{ "path": "internal/cli/config_list.go", "old_string": "…", "new_string": "…" }', diff: DIFF, options: approvalOptions,
  });
  if (reply === null || ctl.cancelled) throw new Cancel();
  const allowed = approvalOptions.find((o) => o.reply === reply)?.category.startsWith("allow");
  p((l) => { const s = l.segs.find((x) => x.t === "tool" && x.id === "lt2"); if (s && s.t === "tool") { s.status = allowed ? "ok" : "denied"; s.ms = 35; s.note = allowed ? "已允许" : "已拒绝"; } l.phase = "replying"; });
  // 6. 最后一段：代码块、表格逐步补全
  i = pushText();
  await typeInto(ctl, allowed ? PART_C : PART_REJECT, writeText(i));
}

async function quickScript(sid: string, lt: LiveTurn, ctl: Ctl) {
  const p = (fn: (l: LiveTurn) => void) => patchLive(sid, lt.id, fn);
  await typeInto(ctl, "这是一条排队的消息，上一回合结束后立即开始。", (s) => p((l) => { l.think = s; }));
  p((l) => { l.phase = "replying"; l.segs.push({ t: "text", text: "" }); });
  await typeInto(ctl, `收到：“${lt.user.slice(0, 40)}”。我会接着处理。`, (s) => p((l) => { (l.segs[0] as Extract<Seg, { t: "text" }>).text = s; }));
}

export function isActive(sid: string): boolean {
  const l = getState().live[sid];
  const last = l?.[l.length - 1];
  return !!last && last.phase !== "done" && last.phase !== "cancelled";
}

export async function startTurn(sid: string, text: string, quick = false) {
  const ctl: Ctl = { cancelled: false, steers: [], queue: ctls.get(sid)?.queue ?? [], waiters: new Map() };
  ctls.set(sid, ctl);
  const lt: LiveTurn = { id: `lv${Date.now()}`, user: text, steers: [], think: "", thinkMs: 0, phase: "thinking", segs: [] };
  setState((s) => ({ live: { ...s.live, [sid]: [...(s.live[sid] ?? []), lt] } }));
  try {
    await (quick ? quickScript(sid, lt, ctl) : script(sid, lt, ctl));
    patchLive(sid, lt.id, (l) => { l.phase = "done"; });
  } catch (e) {
    if (!(e instanceof Cancel)) throw e;
    // 停止：回合记为 cancelled，未送达的插话退回
    patchLive(sid, lt.id, (l) => { l.phase = "cancelled"; l.segs.forEach((s) => { if (s.t === "tool" && s.status === "running") { s.status = "error"; s.note = "已中断"; } }); });
    if (ctl.steers.length) setState((s) => ({ notice: { ...s.notice, [sid]: `插话已退回：“${ctl.steers[0]}”` } }));
  }
  // 收尾窗口：此时再发送得到 409 input_busy
  setState((s) => ({ wrapUntil: { ...s.wrapUntil, [sid]: Date.now() + 2500 } }));
  await sleep(2500);
  const next = ctl.queue.shift();
  if (next && !ctl.cancelled) void startTurn(sid, next, true);
}

export function stopTurn(sid: string) {
  const ctl = ctls.get(sid);
  if (!ctl) return;
  ctl.cancelled = true;
  ctl.queue.length = 0;
  ctl.waiters.forEach((r) => r(null)); // 回合取消：待答项变为“已取消”
}

export interface SendResult { ok: boolean; error?: string; info?: string }

// 按 host 分流发送（设计：POST /messages 按 host 决定行为）
export async function sendMessage(sid: string, host: Host, text: string, mode: "follow_up" | "steer"): Promise<SendResult> {
  const st = getState();
  if (host === "locked") return { ok: false, error: "这个会话正被其他进程使用，稍后再试（409 session_busy）" };
  if (host === "none") {
    setState((s) => ({ hostOverride: { ...s.hostOverride, [sid]: "web_self" } })); // 无宿主：本页接过来并开始回合
    void startTurn(sid, text);
    return { ok: true };
  }
  if (host === "web_self") {
    const ctl = ctls.get(sid);
    if (isActive(sid)) {
      if (mode === "steer") { ctl?.steers.push(text); patchLive(sid, getState().live[sid].at(-1)!.id, (l) => { l.steers.push(text); }); return { ok: true, info: "已插入当前回合（steered）" }; }
      if ((ctl?.queue.length ?? 0) >= 20) return { ok: false, error: "排队已满（429 queue_full）" };
      ctl?.queue.push(text);
      return { ok: true, info: `已排队，本回合结束后运行（队列 ${ctl?.queue.length}）` };
    }
    if (st.simBusy || Date.now() < (st.wrapUntil[sid] ?? 0)) return { ok: false, error: "正在处理上一条输入，请稍后再发（409 input_busy）" };
    void startTurn(sid, text);
    return { ok: true };
  }
  // chat / web_other / acp：经 socket 投递，先放占位消息，之后被落库的 [来自 web] 条目替换
  const id = `d${Date.now()}`;
  setState((s) => ({ delivered: { ...s.delivered, [sid]: [...(s.delivered[sid] ?? []), { id, text, state: "waiting" }] } }));
  setTimeout(() => setState((s) => ({ delivered: { ...s.delivered, [sid]: (s.delivered[sid] ?? []).map((d) => (d.id === id ? { ...d, state: "arrived" } : d)) } })), 1600);
  return { ok: true };
}

export function takeover(sid: string, busy?: boolean): Promise<SendResult> {
  if (busy) return Promise.resolve({ ok: false, error: "终端正在运行回合，结束后再接（409 takeover_busy）" });
  return new Promise((res) => setTimeout(() => {
    setState((s) => ({ hostOverride: { ...s.hostOverride, [sid]: "web_self" }, notice: { ...s.notice, [sid]: "已接到网页：终端 chat 已显示“这个会话已被接管”并退出。" } }));
    res({ ok: true });
  }, 700));
}

// s03 的初始待答项：一个等人的写工具审批（本进程网页会话，琥珀点）
export function seedPending() {
  void ask("s03", {
    kind: "tool_approval", tool: "shell_exec", prompt: "shell_exec 想执行 `rm flags/legacy.yaml`，是否允许？",
    details: "工作目录 ~/work/demo-api · 审批档位 normal", args: '{ "command": "rm flags/legacy.yaml" }', options: approvalOptions,
  });
}
