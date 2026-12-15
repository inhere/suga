import { render, type RenderOptions, type RenderResult } from "@testing-library/react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import type { ReactElement, ReactNode } from "react";
import { vi } from "vitest";

// 组件测试助手：每次渲染独立 QueryClient（不重试、不聚焦重取），并安装可路由的 fetch 替身。

export function createTestQueryClient(): QueryClient {
  return new QueryClient({
    defaultOptions: {
      queries: { retry: false, refetchOnWindowFocus: false, staleTime: 0 },
      mutations: { retry: false },
    },
  });
}

export function renderWithQuery(ui: ReactElement, opts?: RenderOptions & { client?: QueryClient }): RenderResult & { client: QueryClient } {
  const client = opts?.client ?? createTestQueryClient();
  const wrapper = ({ children }: { children: ReactNode }) => <QueryClientProvider client={client}>{children}</QueryClientProvider>;
  const result = render(ui, { wrapper, ...opts });
  return { ...result, client };
}

export type FetchHandler = (url: string, init?: RequestInit) => unknown | Promise<unknown> | Response;

export interface FetchCall {
  url: string;
  method: string;
  body?: unknown;
}

function jsonResponse(data: unknown, status = 200): Response {
  return new Response(JSON.stringify(data), { status, headers: { "Content-Type": "application/json" } });
}

/** 安装 fetch 替身：按完整 URL（含查询串）调用 handler；返回 undefined 视为 404。 */
export function mockFetch(handler: FetchHandler): { calls: FetchCall[]; fn: ReturnType<typeof vi.fn> } {
  const calls: FetchCall[] = [];
  const fn = vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
    const url = typeof input === "string" ? input : input instanceof URL ? input.toString() : input.url;
    const method = (init?.method ?? "GET").toUpperCase();
    let body: unknown;
    if (typeof init?.body === "string") {
      try {
        body = JSON.parse(init.body);
      } catch {
        body = init.body;
      }
    }
    calls.push({ url, method, body });
    const out = await handler(url, init);
    if (out instanceof Response) return out;
    if (out === undefined) return jsonResponse({ error: { code: "not_found", message: "not found" } }, 404);
    return jsonResponse(out);
  });
  vi.stubGlobal("fetch", fn);
  return { calls, fn };
}

/** 按 pathname 匹配的简单路由替身（查询串忽略，但完整 URL 记录在 calls 里）。 */
export function routeFetch(routes: Record<string, (url: string, init?: RequestInit) => unknown | Promise<unknown>>): ReturnType<typeof mockFetch> {
  return mockFetch((url, init) => {
    const path = url.split("?")[0];
    const exact = routes[path];
    if (exact) return exact(url, init);
    // 前缀匹配：/api/sessions/{id}/... 可用主键 "/api/sessions/" 前的手工顺序
    for (const [key, fn] of Object.entries(routes)) {
      if (key.endsWith("*") && path.startsWith(key.slice(0, -1))) return fn(url, init);
    }
    return undefined;
  });
}

/** 生成一个可逐帧推送的 SSE Response 替身，用于流测试。 */
export function sseResponse(frames: string[], opts: { close?: boolean; signal?: AbortSignal } = {}): { response: Response; push: (frame: string) => void; close: () => void } {
  const encoder = new TextEncoder();
  let controller!: ReadableStreamDefaultController<Uint8Array>;
  let closed = false;
  const safeClose = () => {
    if (closed) return;
    closed = true;
    try {
      controller.close();
    } catch {
      // 已关闭
    }
  };
  const stream = new ReadableStream<Uint8Array>({
    start(c) {
      controller = c;
      for (const f of frames) c.enqueue(encoder.encode(f));
      if (opts.close) safeClose();
      opts.signal?.addEventListener("abort", safeClose, { once: true });
    },
  });
  return {
    response: new Response(stream, { status: 200, headers: { "Content-Type": "text/event-stream" } }),
    push: (frame: string) => {
      if (!closed) controller.enqueue(encoder.encode(frame));
    },
    close: safeClose,
  };
}

export const sseFrame = (event: string, data: unknown, id?: string): string =>
  `${id ? `id: ${id}\n` : ""}event: ${event}\ndata: ${JSON.stringify(data)}\n\n`;
