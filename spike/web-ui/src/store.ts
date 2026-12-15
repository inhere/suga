import { useSyncExternalStore } from "react";
import type { Host, Pending } from "./types";

// 极简外部 store（useSyncExternalStore）：UI 偏好、检查器选中项、开发用宿主覆盖、逐字输出与待答项。
export type Seg =
  | { t: "text"; text: string }
  | { t: "tool"; id: string; name: string; args: string; status: "running" | "ok" | "error" | "denied"; ms: number; note?: string };

export interface LiveTurn {
  id: string;
  user: string;
  steers: string[];
  think: string;
  thinkMs: number;
  phase: "thinking" | "replying" | "tool" | "waiting" | "done" | "cancelled";
  segs: Seg[];
}
export interface Delivered { id: string; text: string; state: "waiting" | "arrived" | "lost" }

export interface State {
  theme: "dark" | "light";
  leftCollapsed: boolean;
  drawerOpen: boolean;
  autoRefresh: boolean;
  selected: { sid: string; id: string } | null; // 检查器选中项：条目 id 或事件行 id
  hostOverride: Record<string, Host>; // 开发切换器
  simBusy: boolean; // 开发：下一次发送返回 409 input_busy
  live: Record<string, LiveTurn[]>;
  wrapUntil: Record<string, number>; // 回合收尾窗口（输入独占锁的 wrapping 状态）
  pendings: Record<string, Pending[]>;
  delivered: Record<string, Delivered[]>;
  notice: Record<string, string>; // 会话头下的系统提示
  rev: number; // 会话列表变化（新建会话）
}

const initial: State = {
  theme: (typeof localStorage !== "undefined" && (localStorage.getItem("suga.theme") as "dark" | "light")) || "dark",
  leftCollapsed: false, drawerOpen: false, autoRefresh: true, selected: null, hostOverride: {}, simBusy: false,
  live: {}, wrapUntil: {}, pendings: {}, delivered: {}, notice: {}, rev: 0,
};

let state: State = initial;
const subs = new Set<() => void>();
export const getState = () => state;
export function setState(p: Partial<State> | ((s: State) => Partial<State>)) {
  state = { ...state, ...(typeof p === "function" ? p(state) : p) };
  subs.forEach((f) => f());
}
export function useStore<T>(sel: (s: State) => T): T {
  return useSyncExternalStore((cb) => (subs.add(cb), () => subs.delete(cb)), () => sel(state));
}

export function setTheme(theme: "dark" | "light") {
  document.documentElement.dataset.theme = theme;
  try { localStorage.setItem("suga.theme", theme); } catch { /* 忽略 */ }
  setState({ theme });
}
