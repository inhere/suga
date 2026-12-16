// 会话列表过滤条件：默认最近 3 天、隐藏 run 会话、全部来源、不含子 agent、不过滤错误。
// 过滤条件保存在 localStorage，键按端口区分（与主题偏好同一规则）。

import { currentPort } from "@/theme";

export const ACTIVE_WITHIN_OPTIONS = ["3d", "7d", "30d", "all"] as const;
export type ActiveWithin = (typeof ACTIVE_WITHIN_OPTIONS)[number];

export const LIST_ORIGINS = ["all", "chat", "web", "run", "acp", "agent", "sdk"] as const;
export type ListOrigin = (typeof LIST_ORIGINS)[number];

export interface ListFilterState {
  activeWithin: ActiveWithin;
  showRun: boolean;
  origin: ListOrigin;
  agents: boolean;
  onlyErrors: boolean;
}

export const DEFAULT_LIST_FILTER: ListFilterState = {
  activeWithin: "3d",
  showRun: false,
  origin: "all",
  agents: false,
  onlyErrors: false,
};

/** 活跃时间选项对应的 active_within 查询参数（全部 = 不传）。 */
export function activeWithinParam(v: ActiveWithin): string | undefined {
  switch (v) {
    case "3d":
      return "72h";
    case "7d":
      return "168h";
    case "30d":
      return "720h";
    default:
      return undefined;
  }
}

export const LIST_FILTER_KEY = "suga.list.filter";

/** 按端口区分过滤设置的存储键（与 themeStorageKey 一致）。 */
export function listFilterStorageKey(port: string = currentPort()): string {
  return `${LIST_FILTER_KEY}.${port}`;
}

export function isDefaultListFilter(f: ListFilterState): boolean {
  return (
    f.activeWithin === DEFAULT_LIST_FILTER.activeWithin &&
    f.showRun === DEFAULT_LIST_FILTER.showRun &&
    f.origin === DEFAULT_LIST_FILTER.origin &&
    f.agents === DEFAULT_LIST_FILTER.agents &&
    f.onlyErrors === DEFAULT_LIST_FILTER.onlyErrors
  );
}

/** /api/projects 与 /api/sessions 共用的过滤参数（缺省 = 后端现行为）。 */
export function listFilterQuery(f: ListFilterState): { active_within?: string; hide_run?: boolean } {
  return {
    active_within: activeWithinParam(f.activeWithin),
    hide_run: f.showRun ? undefined : true,
  };
}

function isOrigin(v: unknown): v is ListOrigin {
  return typeof v === "string" && (LIST_ORIGINS as readonly string[]).includes(v);
}

function isActiveWithin(v: unknown): v is ActiveWithin {
  return typeof v === "string" && (ACTIVE_WITHIN_OPTIONS as readonly string[]).includes(v);
}

/** 读保存的过滤设置；没有或字段非法时按默认值补齐。 */
export function getStoredListFilter(port: string = currentPort()): ListFilterState {
  try {
    const raw = window.localStorage.getItem(listFilterStorageKey(port));
    if (raw) {
      const v = JSON.parse(raw) as Partial<Record<keyof ListFilterState, unknown>>;
      return {
        activeWithin: isActiveWithin(v.activeWithin) ? v.activeWithin : DEFAULT_LIST_FILTER.activeWithin,
        showRun: typeof v.showRun === "boolean" ? v.showRun : DEFAULT_LIST_FILTER.showRun,
        origin: isOrigin(v.origin) ? v.origin : DEFAULT_LIST_FILTER.origin,
        agents: typeof v.agents === "boolean" ? v.agents : DEFAULT_LIST_FILTER.agents,
        onlyErrors: typeof v.onlyErrors === "boolean" ? v.onlyErrors : DEFAULT_LIST_FILTER.onlyErrors,
      };
    }
  } catch {
    // localStorage 不可用或内容损坏时按默认处理
  }
  return { ...DEFAULT_LIST_FILTER };
}

export function setStoredListFilter(f: ListFilterState, port: string = currentPort()): void {
  try {
    window.localStorage.setItem(listFilterStorageKey(port), JSON.stringify(f));
  } catch {
    // 忽略存储失败
  }
}
