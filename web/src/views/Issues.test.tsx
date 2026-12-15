import { afterEach, describe, expect, it } from "vitest";
import { fireEvent, screen, waitFor } from "@testing-library/react";
import { Issues } from "./Issues";
import { routeFetch, renderWithQuery } from "@/test/helpers";
import { getUiState, resetUi } from "@/layout/ui-store";
import type { IssueReport, SessionEvent } from "@/api/types";

afterEach(() => {
  resetUi();
  window.location.hash = "";
});

const report: IssueReport = {
  issues: [
    {
      category: "tool_failed",
      session_id: "s1",
      turn_id: "t1",
      event_ids: [10],
      count: 1,
      object: "edit_file",
      first_line: "old_string not found",
      at: "2026-12-14T10:00:00Z",
    },
    {
      category: "shell_exit",
      session_id: "s1",
      turn_id: "t2",
      event_ids: [20, 21],
      count: 2,
      object: "shell_exec",
      first_line: "exit status 2",
      exit_code: 2,
      at: "2026-12-14T10:01:00Z",
    },
    {
      category: "model_retry",
      session_id: "s1",
      turn_id: "t1",
      event_ids: [30],
      count: 1,
      object: "sonnet-5",
      first_line: "retries=2",
      retry_wait_ms: 2400,
      retry_reason: "overloaded",
      at: "2026-12-14T10:02:00Z",
    },
  ],
  counts: { tool_failed: 1, shell_exit: 2, model_retry: 1 },
  total: 4,
};

const events: SessionEvent[] = [
  { id: 1, turn_id: "t1", kind: "turn", name: "turn", status: "completed", started_at: "2026-12-14T10:00:00Z", duration_ms: 1000 },
  { id: 2, turn_id: "t2", kind: "turn", name: "turn", status: "failed", started_at: "2026-12-14T10:01:00Z", duration_ms: 1000 },
];

function setup() {
  return routeFetch({
    "/api/sessions/s1/issues": () => report,
    "/api/sessions/s1/events": () => ({ events }),
  });
}

describe("Issues", () => {
  it("groups by display category and filters by category", async () => {
    setup();
    renderWithQuery(<Issues sessionId="s1" />);
    expect(await screen.findByText("old_string not found")).toBeTruthy();
    expect(screen.getByText("exit status 2")).toBeTruthy();
    expect(screen.getByText("retries=2")).toBeTruthy();
    // 工具失败组同时包含 tool_failed 与 shell_exit
    const toolGroup = screen.getByRole("region", { name: "工具失败" });
    expect(toolGroup.textContent).toContain("edit_file");
    expect(toolGroup.textContent).toContain("shell_exec");
    expect(toolGroup.textContent).toContain("退出码 2");
    expect(screen.getByRole("heading", { name: /模型重试/ })).toBeTruthy();

    fireEvent.click(screen.getByRole("button", { name: /模型重试/ }));
    expect(screen.queryByText("old_string not found")).toBeNull();
    expect(screen.getByText("retries=2")).toBeTruthy();
    expect(screen.getByText(/重试 2 次/)).toBeTruthy();
  });

  it("jumps to timeline with ?ev= and selects the event; jogs conversation turn", async () => {
    setup();
    renderWithQuery(<Issues sessionId="s1" />);
    await screen.findByText("old_string not found");
    const buttons = screen.getAllByRole("button", { name: "在时间线中查看" });
    fireEvent.click(buttons[0]);
    expect(getUiState().selected).toEqual({ sessionId: "s1", kind: "event", id: "10" });
    expect(window.location.hash).toContain("#/s/s1/timeline?ev=10");

    const conv = screen.getAllByRole("button", { name: "在对话中查看" });
    fireEvent.click(conv[0]);
    await waitFor(() => expect(getUiState().focusTurn).toEqual({ sessionId: "s1", turnId: "t1" }));
    expect(window.location.hash).toBe("#/s/s1/conversation");
  });

  it("shows empty state when no issues", async () => {
    routeFetch({
      "/api/sessions/s1/issues": () => ({ issues: [], counts: {}, total: 0 }),
      "/api/sessions/s1/events": () => ({ events: [] }),
    });
    renderWithQuery(<Issues sessionId="s1" />);
    expect(await screen.findByText("这个会话没有记录到错误。")).toBeTruthy();
  });

  it("requests with_agents=1 when include agents is checked", async () => {
    const fetchMock = setup();
    renderWithQuery(<Issues sessionId="s1" />);
    await screen.findByText("old_string not found");
    fireEvent.click(screen.getByLabelText("含子 agent 会话"));
    await waitFor(() => expect(fetchMock.calls.some((c) => c.url.includes("/issues?with_agents=1"))).toBe(true));
  });
});
