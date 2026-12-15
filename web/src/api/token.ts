// token 从 hash 查询串读取（#/s/<id>?t=<token>），存到 localStorage（键名带端口）后
// 用 history.replaceState 从地址栏去掉，避免留在历史与 Referer 里。
// 用 localStorage 而不是 sessionStorage：同源新标签（子会话、纯文本页）能共用。

const TOKEN_KEY_PREFIX = "suga.token";

export interface TokenWindow {
  location: Pick<Location, "hash" | "pathname" | "search" | "port" | "protocol">;
  history: Pick<History, "replaceState">;
  localStorage: Pick<Storage, "getItem" | "setItem" | "removeItem">;
}

function defaultWindow(): TokenWindow {
  return window as unknown as TokenWindow;
}

export function portOf(win: TokenWindow = defaultWindow()): string {
  if (win.location.port) return win.location.port;
  return win.location.protocol === "https:" ? "443" : "80";
}

export function tokenStorageKey(port?: string): string {
  return `${TOKEN_KEY_PREFIX}.${port ?? portOf()}`;
}

export function getToken(win: TokenWindow = defaultWindow()): string | null {
  try {
    return win.localStorage.getItem(tokenStorageKey(portOf(win)));
  } catch {
    return null;
  }
}

export function setToken(token: string, win: TokenWindow = defaultWindow()): void {
  try {
    win.localStorage.setItem(tokenStorageKey(portOf(win)), token);
  } catch {
    // 存储不可用时只在本页内存里用（调用方由 capture 返回 token）
  }
}

export function clearToken(win: TokenWindow = defaultWindow()): void {
  try {
    win.localStorage.removeItem(tokenStorageKey(portOf(win)));
  } catch {
    // 忽略
  }
}

/**
 * 从 hash 的查询部分取 t：存 localStorage 并去掉 t，保留路由路径与其他查询（如 ev）。
 * 没有 t 时返回 null，不改地址与存储。hash 形状：#/path?t=...&ev=...
 */
export function captureTokenFromHash(win: TokenWindow = defaultWindow()): string | null {
  const hash = win.location.hash;
  if (!hash) return null;
  const raw = hash.startsWith("#") ? hash.slice(1) : hash;
  const q = raw.indexOf("?");
  if (q < 0) return null;
  const path = raw.slice(0, q);
  const params = new URLSearchParams(raw.slice(q + 1));
  const token = params.get("t");
  if (!token) return null;

  setToken(token, win);
  params.delete("t");
  const rest = params.toString();
  const newHash = `#${path}${rest ? `?${rest}` : ""}`;
  const url = `${win.location.pathname}${win.location.search}${newHash}`;
  try {
    win.history.replaceState(null, "", url);
  } catch {
    // replaceState 不可用时忽略（地址栏会留着 t，但功能可用）
  }
  return token;
}
