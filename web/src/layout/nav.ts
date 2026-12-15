// hash 路由小工具：页面内部用普通 <a href="#/..."> 与 window.location.hash 导航，
// 不依赖 Router 上下文，便于组件单测；正式应用里由 TanStack Router 的 hash history 接住 hashchange。

export const VIEWS = ["conversation", "timeline", "issues", "context", "analysis", "env"] as const;
export type ViewName = (typeof VIEWS)[number];

export function isViewName(v: string | undefined): v is ViewName {
  return !!v && (VIEWS as readonly string[]).includes(v);
}

export function sessionHash(id: string, view: ViewName, params?: Record<string, string | undefined>): string {
  const base = `#/s/${encodeURIComponent(id)}/${view}`;
  if (!params) return base;
  const sp = new URLSearchParams();
  for (const [k, v] of Object.entries(params)) if (v) sp.set(k, v);
  const q = sp.toString();
  return q ? `${base}?${q}` : base;
}

export function bodyHash(id: string, seq: number | string): string {
  return `#/s/${encodeURIComponent(id)}/body/${seq}`;
}

/** 解析当前 hash 路径与查询串：#/s/<id>/<view>?ev=12 -> { pathname: "/s/<id>/<view>", query: {ev:"12"} } */
export function parseHash(hash: string): { pathname: string; query: Record<string, string> } {
  const raw = hash.startsWith("#") ? hash.slice(1) : hash;
  const q = raw.indexOf("?");
  const pathname = q >= 0 ? raw.slice(0, q) : raw;
  const query: Record<string, string> = {};
  if (q >= 0) {
    const sp = new URLSearchParams(raw.slice(q + 1));
    sp.forEach((v, k) => {
      query[k] = v;
    });
  }
  return { pathname: pathname || "/", query };
}

/** 从当前 hash 读取查询参数（如 ?ev=、?mock=1）。 */
export function currentHashQuery(): Record<string, string> {
  if (typeof window === "undefined") return {};
  return parseHash(window.location.hash).query;
}

export function hashQueryValue(key: string): string | undefined {
  return currentHashQuery()[key];
}

/** 跳到指定 hash（浏览器会给 # 后内容编码，这里保持原文以便 Router 解析）。 */
export function navigateHash(hash: string): void {
  if (typeof window === "undefined") return;
  if (!hash.startsWith("#")) hash = `#${hash}`;
  window.location.hash = hash;
}

/** 项目分组名：取目录最后两级（设计“会话浏览器”）。 */
export function projectLabel(path: string): string {
  const parts = path.replace(/\\/g, "/").replace(/\/+$/, "").split("/").filter(Boolean);
  if (parts.length === 0) return path;
  return parts.slice(-2).join("/");
}
