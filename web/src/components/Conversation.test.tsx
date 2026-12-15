import { afterEach, describe, expect, it, vi } from "vitest";
import { fireEvent, screen, waitFor } from "@testing-library/react";
import { Conversation } from "./Conversation";
import { routeFetch, renderWithQuery } from "@/test/helpers";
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
    expect(screen.getByText("思考 900ms")).toBeTruthy();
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
});
