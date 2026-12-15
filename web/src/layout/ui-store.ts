import { useSyncExternalStore } from "react";

// 界面偏好与检查器选中项（跨路由、跨布局共享）：
// 左栏折叠、平板抽屉、自动刷新开关、检查器选中（条目 seq 或事件 id）、对话定位的回合。
export type InspectorSelection =
  | { sessionId: string; kind: "entry"; id: string }
  | { sessionId: string; kind: "event"; id: string };

export interface FocusTurn {
  sessionId: string;
  turnId: string;
}

export interface UiState {
  leftCollapsed: boolean;
  drawerOpen: boolean;
  autoRefresh: boolean;
  selected: InspectorSelection | null;
  focusTurn: FocusTurn | null;
}

const initial: UiState = {
  leftCollapsed: false,
  drawerOpen: false,
  autoRefresh: true,
  selected: null,
  focusTurn: null,
};

let state: UiState = initial;
const subs = new Set<() => void>();

export const getUiState = (): UiState => state;

export function setUi(patch: Partial<UiState> | ((s: UiState) => Partial<UiState>)): void {
  state = { ...state, ...(typeof patch === "function" ? patch(state) : patch) };
  subs.forEach((fn) => fn());
}

export function resetUi(): void {
  state = initial;
  subs.forEach((fn) => fn());
}

export function useUi<T>(selector: (s: UiState) => T): T {
  return useSyncExternalStore(
    (cb) => {
      subs.add(cb);
      return () => subs.delete(cb);
    },
    () => selector(state),
    () => selector(initial),
  );
}

/** 打开检查器并选中条目（seq 以字符串保存，与 URL ?ev= 一致）。 */
export function selectEntry(sessionId: string, seq: number | string): void {
  setUi({ selected: { sessionId, kind: "entry", id: String(seq) } });
}

/** 打开检查器并选中事件行（event_id 或 timeline 行 id）。 */
export function selectEvent(sessionId: string, id: number | string): void {
  setUi({ selected: { sessionId, kind: "event", id: String(id) } });
}

export function clearSelection(): void {
  setUi({ selected: null });
}
