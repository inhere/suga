import { describe, expect, it } from "vitest";
import {
  SSEParser,
  connectSessionStream,
  formatCursor,
  nextBackoffMs,
  parseCursor,
  type StreamController,
} from "./stream";
import { setToken } from "./token";

const tick = () => new Promise<void>((r) => setTimeout(r, 0));

function sseResponse(chunks: string[]): Response {
  const enc = new TextEncoder();
  const body = new ReadableStream<Uint8Array>({
    start(controller) {
      for (const ch of chunks) controller.enqueue(enc.encode(ch));
      controller.close();
    },
  });
  return new Response(body, { status: 200, headers: { "Content-Type": "text/event-stream" } });
}

const visibleDoc = {
  hidden: false,
  addEventListener: () => {},
  removeEventListener: () => {},
} as unknown as Pick<Document, "hidden" | "addEventListener" | "removeEventListener">;

describe("SSE parser", () => {
  it("parses events split across chunks and multiple events in one chunk", () => {
    const p = new SSEParser();
    const out = [
      ...p.feed("id: 5.9\nevent: entries\ndata: [{\"seq\":1"),
      ...p.feed("}]\n\n: comment line\n\nevent: ping\ndata: {}\n\n"),
    ];
    expect(out).toHaveLength(2);
    expect(out[0]).toEqual({ id: "5.9", event: "entries", data: '[{"seq":1}]' });
    expect(out[1]).toEqual({ event: "ping", data: "{}" });
  });

  it("joins multi-line data and handles CRLF", () => {
    const p = new SSEParser();
    const out = p.feed("event: delta\r\ndata: {\"text\":\r\ndata: \"hi\"}\r\n\r\n");
    expect(out).toEqual([{ event: "delta", data: '{"text":\n"hi"}' }]);
  });

  it("flushes a trailing event without a blank line", () => {
    const p = new SSEParser();
    expect(p.feed("event: notice\ndata: ok")).toEqual([]);
    expect(p.flush()).toEqual([{ event: "notice", data: "ok" }]);
  });
});

describe("cursor", () => {
  it("parses and formats '<seq>.<event id>'", () => {
    expect(parseCursor("12.34")).toEqual({ seq: 12, event: 34 });
    expect(formatCursor({ seq: 12, event: 34 })).toBe("12.34");
    expect(parseCursor("bad")).toBeNull();
    expect(parseCursor("")).toBeNull();
    expect(parseCursor("a.b")).toBeNull();
  });
});

describe("backoff", () => {
  it("follows 1s, 2s, 5s and caps at 30s", () => {
    expect([0, 1, 2, 3, 4, 5, 6, 10].map(nextBackoffMs)).toEqual([
      1000, 2000, 5000, 10_000, 20_000, 30_000, 30_000, 30_000,
    ]);
  });
});

describe("stream client", () => {
  it("updates the cursor from event ids and reconnects with since_seq/after_id", async () => {
    setToken("stream-token");
    const urls: string[] = [];
    let call = 0;
    const fetchImpl = async (input: string | URL | Request, init?: RequestInit) => {
      urls.push(String(input));
      expect(new Headers(init?.headers).get("Authorization")).toBe("Bearer stream-token");
      call++;
      if (call === 1) return sseResponse(["event: entries\ndata: []\n\n", "id: 5.7\nevent: entries\ndata: []\n\n"]);
      throw new Error("network down");
    };
    const seen: string[] = [];
    const cursor = { seq: 0, event: 0 };
    let controller: StreamController;
    let resolveWait: (() => void) | null = null;
    const waits: number[] = [];
    controller = connectSessionStream({
      sessionId: "s1",
      doc: visibleDoc,
      fetchImpl: fetchImpl as unknown as typeof fetch,
      wait: (ms) => {
        waits.push(ms);
        return new Promise<void>((resolve) => {
          resolveWait = resolve;
        });
      },
      onEvent: (name, _payload, raw) => seen.push(`${name}:${raw.id ?? ""}`),
      onCursor: (c) => {
        cursor.seq = c.seq;
        cursor.event = c.event;
      },
    });
    // 等第一次连接读完并进入退避等待
    for (let i = 0; i < 10 && waits.length === 0; i++) await tick();
    // 首次连接不带游标：服务端从当前末尾开始，不补发整个会话
    expect(urls[0]).toBe("/api/sessions/s1/stream");
    expect(seen).toEqual(["entries:", "entries:5.7"]);
    expect(cursor).toEqual({ seq: 5, event: 7 });
    expect(waits).toEqual([1000]);

    resolveWait!();
    for (let i = 0; i < 10 && urls.length < 2; i++) await tick();
    expect(urls[1]).toBe("/api/sessions/s1/stream?since_seq=5&after_id=7");
    controller.stop();
  });

  it("retries with the 1s, 2s, 5s backoff sequence while failing", async () => {
    const waits: number[] = [];
    const resolvers: Array<() => void> = [];
    let controller: StreamController;
    controller = connectSessionStream({
      sessionId: "s2",
      doc: visibleDoc,
      fetchImpl: (() => Promise.reject(new Error("down"))) as unknown as typeof fetch,
      wait: (ms) => {
        waits.push(ms);
        return new Promise<void>((resolve) => resolvers.push(resolve));
      },
      onEvent: () => {},
    });
    for (let i = 0; i < 10 && waits.length < 1; i++) await tick();
    expect(waits).toEqual([1000]);
    resolvers.shift()!();
    for (let i = 0; i < 10 && waits.length < 2; i++) await tick();
    expect(waits).toEqual([1000, 2000]);
    resolvers.shift()!();
    for (let i = 0; i < 10 && waits.length < 3; i++) await tick();
    expect(waits).toEqual([1000, 2000, 5000]);
    controller.stop();
  });

  it("stops reconnecting when stopped and when auto refresh is off", async () => {
    const waits: number[] = [];
    const controller = connectSessionStream({
      sessionId: "s3",
      doc: visibleDoc,
      autoRefresh: false,
      fetchImpl: (() => Promise.reject(new Error("down"))) as unknown as typeof fetch,
      wait: (ms) => {
        waits.push(ms);
        return Promise.resolve();
      },
      onEvent: () => {},
    });
    for (let i = 0; i < 5; i++) await tick();
    expect(waits).toEqual([]);
    controller.stop();
  });

  it("clears the token and stops on a 401 stream response", async () => {
    setToken("expired");
    const statuses: string[] = [];
    const controller = connectSessionStream({
      sessionId: "s4",
      doc: visibleDoc,
      fetchImpl: (async () => new Response("unauthorized", { status: 401 })) as unknown as typeof fetch,
      wait: () => Promise.resolve(),
      onEvent: () => {},
      onStatus: (s) => statuses.push(s),
    });
    for (let i = 0; i < 5; i++) await tick();
    expect(window.localStorage.getItem("suga.token.3000")).toBeNull();
    expect(statuses).toContain("unauthorized");
    controller.stop();
  });
});
