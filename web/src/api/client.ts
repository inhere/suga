// API 客户端：所有 /api/* 请求带 Bearer token，错误统一为 ApiError；
// 401 清 token 并通知页面显示“访问凭据已失效”。

import { clearToken, getToken } from "./token";

export class ApiError extends Error {
  readonly status: number;
  readonly code: string;

  constructor(status: number, code: string, message: string) {
    super(message || code);
    this.name = "ApiError";
    this.status = status;
    this.code = code;
  }
}

type Listener = () => void;

let unauthorized = false;
const unauthorizedListeners = new Set<Listener>();

export function isUnauthorized(): boolean {
  return unauthorized;
}

export function subscribeUnauthorized(fn: Listener): () => void {
  unauthorizedListeners.add(fn);
  return () => unauthorizedListeners.delete(fn);
}

export function resetUnauthorized(): void {
  if (!unauthorized) return;
  unauthorized = false;
  unauthorizedListeners.forEach((fn) => fn());
}

function markUnauthorized(): void {
  clearToken();
  unauthorized = true;
  unauthorizedListeners.forEach((fn) => fn());
}

/** 供流（fetch 直读 SSE）遇到 401 时调用：清 token 并通知页面。 */
export function reportUnauthorized(): void {
  markUnauthorized();
}

export interface RequestOptions extends Omit<RequestInit, "body"> {
  body?: unknown;
  /** 测试注入；默认用全局 fetch。 */
  fetchImpl?: typeof fetch;
}

interface ErrorEnvelope {
  error?: { code?: string; message?: string };
}

async function parseError(res: Response): Promise<{ code: string; message: string }> {
  let code = "internal";
  let message = res.statusText || `HTTP ${res.status}`;
  try {
    const text = await res.text();
    if (text) {
      const data = JSON.parse(text) as ErrorEnvelope;
      if (data.error?.code) code = data.error.code;
      if (data.error?.message) message = data.error.message;
      else if (!data.error?.code) message = text;
    }
  } catch {
    // 非 JSON 错误体：保留 statusText
  }
  return { code, message };
}

/** 通用 GET/POST JSON 请求；成功返回解析后的 JSON。 */
export async function api<T>(path: string, opts: RequestOptions = {}): Promise<T> {
  const { body, fetchImpl, ...init } = opts;
  const headers = new Headers(init.headers);
  const token = getToken();
  if (token) headers.set("Authorization", `Bearer ${token}`);

  let encoded: BodyInit | undefined;
  if (body !== undefined) {
    headers.set("Content-Type", "application/json");
    encoded = JSON.stringify(body);
  }

  const doFetch = fetchImpl ?? fetch;
  const res = await doFetch(path, { ...init, headers, body: encoded });

  if (res.status === 401) {
    markUnauthorized();
    const { code, message } = await parseError(res);
    throw new ApiError(401, code === "internal" ? "unauthorized" : code, message);
  }
  if (!res.ok) {
    const { code, message } = await parseError(res);
    throw new ApiError(res.status, code, message);
  }
  if (res.status === 204) return undefined as T;
  const text = await res.text();
  if (!text) return undefined as T;
  return JSON.parse(text) as T;
}

/** GET 辅助，拼查询串（跳过 undefined/null/空串）。 */
export function buildQuery(params: Record<string, unknown>): string {
  const sp = new URLSearchParams();
  for (const [k, v] of Object.entries(params)) {
    if (v === undefined || v === null || v === "") continue;
    sp.set(k, String(v));
  }
  const s = sp.toString();
  return s ? `?${s}` : "";
}

export function apiGet<T>(path: string, params?: object, opts?: RequestOptions): Promise<T> {
  return api<T>(`${path}${params ? buildQuery(params as Record<string, unknown>) : ""}`, { ...opts, method: "GET" });
}

export function apiPost<T>(path: string, body?: unknown, opts?: RequestOptions): Promise<T> {
  return api<T>(path, { ...opts, method: "POST", body });
}
