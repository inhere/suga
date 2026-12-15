// 原型的数据模型（假数据用；字段按设计文档的 API 与事件口径取名）

export type Status = "running" | "need" | "done" | "fail";
export type Origin = "chat" | "run" | "acp" | "agent" | "sdk" | "web";
// 会话头的 host：none 无宿主；web_self 本页；chat 终端；web_other 另一个 suga web；acp；locked = 打开时才发现锁被占（suga run）
export type Host = "none" | "web_self" | "chat" | "web_other" | "acp" | "locked";
export type TurnSrc = "keyboard" | "send" | "task" | "followup" | "stop_hook" | "prompt";

export interface Project { id: string; path: string; name: string }

export interface SessionMeta {
  id: string;
  short: string;
  title: string;
  project: string;
  status: Status;
  origin: Origin;
  host: Host;
  hostPid?: number;
  hostBusy?: boolean; // 终端 chat 正在跑回合（接到网页会被拒）
  updated: string; // 相对时间文案
  model: string;
  parent?: string;
  hasPending?: boolean; // 本进程网页会话有待答项（琥珀点）
}

// ---- 一个回合里按序发生的东西：同一份数据既画对话，也派生时间线与问题 ----
export interface ModelCall {
  kind: "model";
  id: string;
  model: string;
  ms: number;
  ttft: number;
  inTok: number; cacheTok: number; outTok: number;
  cost: number;
  status: "ok" | "error";
  attempt?: number; retries?: number; retryWaitMs?: number; retryReason?: string; fallback?: string;
  error?: string;
}
export interface ToolCall {
  kind: "tool";
  id: string;
  name: string;
  args: string; // 参数摘要
  argsFull: string; // 参数全文（JSON）
  status: "ok" | "error" | "running";
  ms: number;
  result: string; // 结果前 4KB（预览）
  fullLen?: number; // 全文字节数；大于预览时显示“展开全文”
  error?: string;
  exitCode?: number;
  waitMs?: number; // 审批等待
  approval?: string; // 审批来源
  background?: boolean;
}
export interface Think { kind: "think"; id: string; ms: number; tokens: number; text: string }
export interface Reply { kind: "reply"; id: string; text: string }
export interface Injected { kind: "injected"; id: string; label: string; text: string; tone: "web" | "steer" | "sess" }
export interface AgentCall { kind: "agent"; id: string; child: string; title: string; summary: string; ms: number; status: "ok" | "error" }
export interface Divider { kind: "divider"; id: string; label: string; detail: string; type: "compaction" | "handoff" | "plan" | "rewind" }
export interface Task { kind: "task"; id: string; name: string; detail: string; ms: number; status: "ok" | "error" | "running"; launchedBy?: string }
export interface Hook { kind: "hook"; id: string; name: string; ms: number; status: "ok" | "error"; error?: string }
export interface Denial { kind: "denial"; id: string; tool: string; error: string }
export interface Interrupt { kind: "interrupt"; id: string; tool: string; reason: string }
export interface Misc { kind: "misc"; id: string; ev: string; name: string; ms: number; status: "ok" | "error"; error?: string } // schedule、memory、local_command、config…

export type Item = ModelCall | ToolCall | Think | Reply | Injected | AgentCall | Divider | Task | Hook | Denial | Interrupt | Misc;

export interface Turn {
  n: number;
  status: "ok" | "error" | "cancelled" | "running";
  start: string; // 钟表时间
  input: { text: string; src: TurnSrc; merged?: number };
  items: Item[];
}

export interface Session { meta: SessionMeta; turns: Turn[] }

// ---- 待答项（tools.Question） ----
export type OptCategory = "allow_once" | "allow_always" | "reject_once" | "reject_always" | "choice";
export interface QOption { reply: string; label: string; category: OptCategory; def?: boolean }
export interface Pending {
  qid: string;
  kind: "tool_approval" | "rule_persist" | "outside_dir" | "danger" | "external_origin" | "trash_overflow" | "memory_write";
  tool?: string;
  source?: string; // 子 agent 名
  prompt: string;
  details?: string;
  args?: string;
  diff?: string;
  options: QOption[];
  state: "open" | "answered" | "other_tab" | "cancelled";
  answer?: string;
}
