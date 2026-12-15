import type { Host, Origin, OptCategory, Status, TurnSrc } from "./types";

// 文案字典（设计：文案集中在 i18n 里，一期中文；原型只集中了枚举类标签，其余句子直接写在组件里）
export const statusLabel: Record<Status, string> = { running: "运行中", need: "等你回答", done: "完成", fail: "失败" };
export const originLabel: Record<Origin, string> = { chat: "chat", run: "run", acp: "acp", agent: "agent", sdk: "sdk", web: "web" };
export const hostLabel: Record<Host, string> = {
  none: "无宿主", web_self: "网页（本页）", chat: "终端 chat", web_other: "另一个 suga web", acp: "ACP", locked: "被其他进程占用",
};
export const srcLabel: Record<TurnSrc, string> = {
  keyboard: "键盘", send: "suga send", task: "后台任务", followup: "排队的消息", stop_hook: "Stop hook", prompt: "prompt",
};
// Question.Options 的 Label 是 i18n 键，前端翻译；颜色按 Category
export const optLabel: Record<string, string> = {
  "approval.allow_once": "允许一次",
  "approval.allow_always": "总是允许",
  "approval.reject_once": "拒绝一次",
  "approval.reject_always": "总是拒绝",
  "persist.project": "写入项目规则文件",
  "persist.user": "写入用户规则文件",
  "persist.session": "只存在本会话（默认）",
};
export const optVariant: Record<OptCategory, "allow" | "reject" | "choice"> = {
  allow_once: "allow", allow_always: "allow", reject_once: "reject", reject_always: "reject", choice: "choice",
};
