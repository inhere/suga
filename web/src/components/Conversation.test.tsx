import { afterEach, describe, expect, it, vi } from "vitest";
import { fireEvent, screen, waitFor } from "@testing-library/react";
import { Conversation, collectTurnIds } from "./Conversation";
import { mockFetch, routeFetch, renderWithQuery } from "@/test/helpers";
import { resetUi } from "@/layout/ui-store";
import { clockTime } from "@/lib/time";
import type { Entry, SessionEvent } from "@/api/types";

afterEach(() => resetUi());

const entries: Entry[] = [
  { seq: 1, turn_id: "t1", type: "user", created_at: "2026-12-14T10:00:00Z", content: "[来自 web] 改一下 config list" },
  { seq: 2, turn_id: "t1", type: "assistant", created_at: "2026-12-14T10:00:01Z", reasoning: "先看看实现", content: "好的，我先看。" },
  {
    seq: 3,
    turn_id: "t1",
    type: "tool",
    created_at: "2026-12-14T10:00:02Z",
    tool: "shell_exec",
    call_id: "c1",
    args: { command: "go test ./..." },
    content: "boom\nsecond line",
    is_error: true,
    full_len: 20000,
    truncated: true,
  },
  { seq: 4, turn_id: "t1", type: "assistant", created_at: "2026-12-14T10:00:05Z", content: "完成了。" },
  { seq: 5, turn_id: "t1", type: "compaction", created_at: "2026-12-14T10:00:06Z", raw: { summary: "压缩了 12 条消息" } },
];

const events: SessionEvent[] = [
  // turn 事件时间故意早于用户条目，验证回合时间取条目的 created_at（Go entryDTO 的时间字段）
  { id: 1, turn_id: "t1", kind: "turn", name: "turn", status: "completed", started_at: "2026-12-14T09:58:00Z", duration_ms: 7000, attrs: { source: "send" } },
  { id: 2, turn_id: "t1", kind: "model", name: "sonnet-5", status: "error", started_at: "2026-12-14T10:00:00Z", duration_ms: 900, attrs: { attempt: 1 } },
  { id: 3, turn_id: "t1", kind: "model", name: "sonnet-5", status: "ok", started_at: "2026-12-14T10:00:01Z", duration_ms: 2000, attrs: { retries: 1, retry_wait_ms: 2400 } },
  {
    id: 4,
    turn_id: "t1",
    kind: "tool",
    name: "shell_exec",
    status: "error",
    started_at: "2026-12-14T10:00:02Z",
    duration_ms: 100,
    attrs: { call_id: "c1", approval_wait_ms: 4100, exit_code: 1 },
  },
];

describe("Conversation", () => {
  it("renders turns, spine, thinking, tool failure first line, model issue marker and divider", async () => {
    routeFetch({
      "/api/sessions/s1/entries": () => ({ entries, next_before_seq: 0 }),
      "/api/sessions/s1/events": () => ({ events }),
    });
    renderWithQuery(<Conversation sessionId="s1" />);
    expect(await screen.findByText(/改一下 config list/)).toBeTruthy();
    expect(screen.getByText(clockTime("2026-12-14T10:00:00Z"))).toBeTruthy();
    expect(screen.getByText("来自 web")).toBeTruthy();
    expect(await screen.findByText("思考 900ms")).toBeTruthy();
    expect(screen.getByText("好的，我先看。")).toBeTruthy();
    expect(screen.getByText("boom")).toBeTruthy();
    expect(screen.getByText("审批 4.1s")).toBeTruthy();
    expect(screen.getByText("上下文已压缩")).toBeTruthy();
    expect(screen.getByLabelText("模型调用有失败").getAttribute("title")).toBe("模型调用失败 1 次，重试 1 次，等待 2.4s");
    expect(screen.getByText("完成了。")).toBeTruthy();

    // 展开分隔标记看摘要
    fireEvent.click(screen.getByRole("button", { name: /上下文已压缩/ }));
    expect(screen.getByText("压缩了 12 条消息")).toBeTruthy();
  });

  it("scrolls to the focused turn from the issues view", async () => {
    const scrollIntoView = vi.fn();
    Element.prototype.scrollIntoView = scrollIntoView;
    routeFetch({
      "/api/sessions/s1/entries": () => ({ entries, next_before_seq: 0 }),
      "/api/sessions/s1/events": () => ({ events }),
    });
    const { setUi } = await import("@/layout/ui-store");
    setUi({ focusTurn: { sessionId: "s1", turnId: "t1" } });
    renderWithQuery(<Conversation sessionId="s1" />);
    await waitFor(() => expect(scrollIntoView).toHaveBeenCalled());
  });

  it("requests five turns first and events only for loaded turn_ids (deduped)", async () => {
    const pageEntries: Entry[] = [
      { seq: 1, turn_id: "t1", type: "user", created_at: "2026-12-14T10:00:00Z", content: "[来自 web] 第一问" },
      { seq: 2, turn_id: "t1", type: "assistant", created_at: "2026-12-14T10:00:01Z", content: "第一答" },
      { seq: 3, turn_id: "t1", type: "assistant", created_at: "2026-12-14T10:00:02Z", content: "补充" },
      { seq: 4, turn_id: "t2", type: "user", created_at: "2026-12-14T10:01:00Z", content: "[来自 web] 第二问" },
    ];
    const fetchMock = routeFetch({
      "/api/sessions/s1/entries": () => ({ entries: pageEntries, next_before_seq: 0 }),
      "/api/sessions/s1/events": () => ({ events }),
    });
    renderWithQuery(<Conversation sessionId="s1" />);
    expect(await screen.findByText(/第一问/)).toBeTruthy();
    expect(collectTurnIds([...pageEntries, pageEntries[0]])).toEqual(["t1", "t2"]);

    await waitFor(() => expect(fetchMock.calls.some((c) => c.url.startsWith("/api/sessions/s1/events"))).toBe(true));
    const entriesUrl = new URL(fetchMock.calls.find((c) => c.url.startsWith("/api/sessions/s1/entries"))!.url, "http://localhost");
    expect(entriesUrl.searchParams.get("turns")).toBe("5");
    const eventsUrl = new URL(fetchMock.calls.find((c) => c.url.startsWith("/api/sessions/s1/events"))!.url, "http://localhost");
    expect(eventsUrl.searchParams.get("turn_ids")).toBe("t1,t2");
  });

  it("loads an earlier page via next_before_seq, keeps the scroll position and widens turn_ids", async () => {
    const recent: Entry[] = [
      { seq: 11, turn_id: "t2", type: "user", created_at: "2026-12-14T10:01:00Z", content: "[来自 web] 最近一问" },
      { seq: 12, turn_id: "t2", type: "assistant", created_at: "2026-12-14T10:01:01Z", content: "最近一答" },
    ];
    const earlier: Entry[] = [
      { seq: 1, turn_id: "t1", type: "user", created_at: "2026-12-14T10:00:00Z", content: "[来自 web] 更早一问" },
      { seq: 2, turn_id: "t1", type: "assistant", created_at: "2026-12-14T10:00:01Z", content: "更早一答" },
    ];
    let scrollerHeight = 100;
    const fetchMock = mockFetch((url) => {
      const u = new URL(url, "http://localhost");
      if (u.pathname === "/api/sessions/s1/entries") {
        if (u.searchParams.get("before_seq") === "10") {
          scrollerHeight = 300;
          return { entries: earlier, next_before_seq: 0 };
        }
        return { entries: recent, next_before_seq: 10 };
      }
      if (u.pathname === "/api/sessions/s1/events") return { events: [] };
      return undefined;
    });
    renderWithQuery(
      <div data-testid="scroller" style={{ overflowY: "auto" }}>
        <Conversation sessionId="s1" />
      </div>,
    );
    expect(await screen.findByText(/最近一问/)).toBeTruthy();
    const scroller = screen.getByTestId("scroller");
    Object.defineProperty(scroller, "scrollHeight", { get: () => scrollerHeight, configurable: true });
    scroller.scrollTop = 50;

    const loadEarlier = screen.getByRole("button", { name: "显示更早的对话" });
    fireEvent.click(loadEarlier);
    expect(await screen.findByText(/更早一问/)).toBeTruthy();
    await waitFor(() => expect(scroller.scrollTop).toBe(250));
    expect(screen.queryByRole("button", { name: "显示更早的对话" })).toBeNull();

    const entriesCalls = fetchMock.calls.filter((c) => c.url.startsWith("/api/sessions/s1/entries"));
    expect(entriesCalls).toHaveLength(2);
    expect(new URL(entriesCalls[1].url, "http://localhost").searchParams.get("before_seq")).toBe("10");
    expect(new URL(entriesCalls[1].url, "http://localhost").searchParams.get("turns")).toBe("5");
    await waitFor(() => {
      const eventCalls = fetchMock.calls.filter((c) => c.url.startsWith("/api/sessions/s1/events"));
      expect(new URL(eventCalls[eventCalls.length - 1].url, "http://localhost").searchParams.get("turn_ids")).toBe("t1,t2");
    });
  });
});
