import { afterEach, describe, expect, it, vi } from "vitest";
import { act, renderHook } from "@testing-library/react";
import {
  DELIVERY_TIMEOUT_MS,
  canTakeoverHost,
  composerKind,
  deliveryEntryMatches,
  isDeliverComposer,
  isWebComposer,
  matchDeliveryEntries,
  mergeDelta,
  normalizeSendResponse,
  reconcileLiveTools,
  reconcileStreaming,
  returnedSteerTexts,
  turnActive,
  upsertLiveTool,
  useDeliveryPlaceholders,
  type LiveTool,
  type StreamingMessage,
} from "./chat";
import type { Entry, HostField, HostKind } from "./types";

afterEach(() => {
  vi.useRealTimers();
});

describe("composer mode", () => {
  it("maps every host kind and the locked state", () => {
    const host = (kind: HostKind, extra: Record<string, unknown> = {}): HostField => ({ kind, ...extra }) as HostField;
    expect(composerKind("none")).toBe("none");
    expect(composerKind("web_self")).toBe("web_self");
    expect(composerKind(host("chat", { pid: 1, deliverable: true }))).toBe("chat");
    expect(composerKind(host("web_other", { pid: 2 }))).toBe("web_other");
    expect(composerKind(host("acp", { pid: 3 }))).toBe("acp");
    expect(composerKind("none", true)).toBe("locked");
    expect(composerKind(host("chat"), true)).toBe("locked");

    expect(isWebComposer("none")).toBe(true);
    expect(isWebComposer("web_self")).toBe(true);
    expect(isWebComposer("chat")).toBe(false);
    expect(isDeliverComposer("chat")).toBe(true);
    expect(isDeliverComposer("web_other")).toBe(true);
    expect(isDeliverComposer("acp")).toBe(true);
    expect(isDeliverComposer("web_self")).toBe(false);
  });

  it("only offers takeover for idle chat and web_other hosts, never acp", () => {
    expect(canTakeoverHost({ kind: "chat", pid: 1, takeoverable: true })).toBe(true);
    expect(canTakeoverHost({ kind: "web_other", pid: 2, takeoverable: true })).toBe(true);
    expect(canTakeoverHost({ kind: "chat", pid: 1, takeoverable: false })).toBe(false);
    expect(canTakeoverHost({ kind: "acp", pid: 3, takeoverable: true })).toBe(false);
    expect(canTakeoverHost("web_self")).toBe(false);
    expect(canTakeoverHost("none")).toBe(false);
  });

  it("detects an active turn from state or host frontend state", () => {
    expect(turnActive({ phase: "turn" })).toBe(true);
    expect(turnActive({ phase: "waiting" })).toBe(true);
    expect(turnActive({ phase: "idle" })).toBe(false);
    expect(turnActive(undefined, { kind: "chat", frontend: { phase: "turn" } })).toBe(true);
    expect(turnActive({ phase: "idle" }, { kind: "chat", frontend: { phase: "turn" } })).toBe(false);
  });
});

describe("send response normalization", () => {
  it("keeps web dispositions and carries message_id and queue_full", () => {
    expect(normalizeSendResponse({ disposition: "returned", queue_full: true }, "web_self")).toEqual({
      disposition: "returned",
      messageId: undefined,
      queueFull: true,
      delivered: false,
    });
    expect(normalizeSendResponse({ disposition: "steered", message_id: "m1" }, "web_self")).toEqual({
      disposition: "steered",
      messageId: "m1",
      queueFull: false,
      delivered: false,
    });
  });

  it("treats delivery-shaped responses (queued/steered) as delivered", () => {
    expect(normalizeSendResponse({ queued: true, steered: false, message_id: "abc" }, "chat")).toEqual({
      disposition: "queued",
      messageId: "abc",
      queueFull: false,
      delivered: true,
    });
    expect(normalizeSendResponse({ queued: false, steered: true, message_id: "def" }, "web_other")).toEqual({
      disposition: "steered",
      messageId: "def",
      queueFull: false,
      delivered: true,
    });
  });
});

describe("streaming deltas", () => {
  it("merges deltas by message_id keeping reasoning and text separate", () => {
    let list: StreamingMessage[] = [];
    list = mergeDelta(list, { message_id: "m1", kind: "reasoning", text: "先看" });
    list = mergeDelta(list, { message_id: "m1", kind: "reasoning", text: "实现" });
    list = mergeDelta(list, { message_id: "m1", kind: "text", text: "你好" });
    list = mergeDelta(list, { message_id: "m2", kind: "text", text: "第二条" });
    list = mergeDelta(list, { message_id: "m1", kind: "text", text: "世界" });
    expect(list).toEqual([
      { messageId: "m1", reasoning: "先看实现", text: "你好世界" },
      { messageId: "m2", reasoning: "", text: "第二条" },
    ]);
  });

  it("removes streaming messages replaced by landed entries with the same message_id", () => {
    const list: StreamingMessage[] = [
      { messageId: "m1", reasoning: "", text: "你好" },
      { messageId: "m2", reasoning: "", text: "还在流" },
    ];
    const landed: Entry[] = [
      { seq: 1, type: "assistant", time: "2026-12-14T10:00:00Z", content: "你好", message_id: "m1" },
    ];
    expect(reconcileStreaming(list, landed)).toEqual([{ messageId: "m2", reasoning: "", text: "还在流" }]);
    // 条目没有 message_id 时不动逐字区
    expect(reconcileStreaming(list, [{ seq: 2, type: "assistant", time: "2026-12-14T10:00:01Z", content: "x" }])).toBe(list);
  });
});

describe("live tools", () => {
  it("upserts by call_id and removes tools once landed", () => {
    let tools: LiveTool[] = [];
    tools = upsertLiveTool(tools, { call_id: "c1", name: "shell_exec", args_summary: "go test", status: "running" });
    tools = upsertLiveTool(tools, { call_id: "c1", name: "shell_exec", status: "ok", duration_ms: 2100 });
    expect(tools).toEqual([{ callId: "c1", name: "shell_exec", argsSummary: "go test", status: "ok", durationMs: 2100 }]);
    expect(reconcileLiveTools(tools, [{ seq: 3, type: "tool", time: "2026-12-14T10:00:00Z", tool: "shell_exec", call_id: "c1" }])).toEqual([]);
  });
});

describe("notices", () => {
  it("extracts returned steer texts from steer_returned notices only", () => {
    expect(returnedSteerTexts({ kind: "steer_returned", params: { texts: ["别动 vendor", "先跑测试"] } })).toEqual([
      "别动 vendor",
      "先跑测试",
    ]);
    expect(returnedSteerTexts({ kind: "steer_returned", params: { text: "单条" } })).toEqual(["单条"]);
    expect(returnedSteerTexts({ kind: "task_finished" })).toEqual([]);
  });
});

describe("delivery placeholders", () => {
  it("matches entries by [来自 web] prefix and identical text or by message_id", () => {
    const p = { text: "发给终端的话", messageId: undefined };
    expect(deliveryEntryMatches({ seq: 1, type: "user", time: "", content: "[来自 web] 发给终端的话" }, p)).toBe(true);
    expect(deliveryEntryMatches({ seq: 1, type: "user", time: "", content: "[来自 web] 别的内容" }, p)).toBe(false);
    expect(deliveryEntryMatches({ seq: 1, type: "assistant", time: "", content: "[来自 web] 发给终端的话" }, p)).toBe(false);
    expect(deliveryEntryMatches({ seq: 1, type: "user", time: "", content: "[来自 web] 换了正文", message_id: "mid" }, { text: "x", messageId: "mid" })).toBe(true);

    const list = [
      { key: "a", text: "发给终端的话", status: "waiting" as const },
      { key: "b", text: "另一条", status: "waiting" as const },
    ];
    const entries: Entry[] = [{ seq: 3, type: "user", time: "", content: "[来自 web] 发给终端的话" }];
    const { remaining, matched } = matchDeliveryEntries(list, entries);
    expect(matched.map((m) => m.key)).toEqual(["a"]);
    expect(remaining.map((m) => m.key)).toEqual(["b"]);
  });

  it("marks a placeholder as missing after 120s and replaces it when the entry arrives", () => {
    vi.useFakeTimers();
    const { result } = renderHook(() => useDeliveryPlaceholders());

    act(() => {
      result.current.add("第一条");
    });
    expect(result.current.placeholders).toHaveLength(1);
    expect(result.current.placeholders[0].status).toBe("waiting");

    act(() => {
      vi.advanceTimersByTime(DELIVERY_TIMEOUT_MS);
    });
    expect(result.current.placeholders[0].status).toBe("timeout");

    act(() => {
      result.current.add("第二条", "msg-2");
      result.current.add("第三条");
    });
    act(() => {
      result.current.resolve([{ seq: 9, type: "user", time: "", content: "[来自 web] 第二条", message_id: "msg-2" }]);
    });
    expect(result.current.placeholders.map((p) => p.text)).toEqual(["第一条", "第三条"]);

    act(() => {
      result.current.resolve([{ seq: 10, type: "user", time: "", content: "[来自 web] 第三条" }]);
    });
    expect(result.current.placeholders.map((p) => p.text)).toEqual(["第一条"]);
  });
});
