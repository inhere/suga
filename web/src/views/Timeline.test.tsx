import { afterEach, describe, expect, it } from "vitest";
import { fireEvent, screen, waitFor } from "@testing-library/react";
import { Timeline } from "./Timeline";
import { routeFetch, renderWithQuery } from "@/test/helpers";
import { getUiState, resetUi } from "@/layout/ui-store";
import type { TimelineResponse } from "@/api/types";

afterEach(() => resetUi());

const timeline: TimelineResponse = {
  rows: [
    {
      kind: "model",
      event_id: 10,
      session_id: "s1",
      turn_id: "t1",
      event_kind: "model",
      name: "model-bad",
      status: "error",
      error: "provider 529",
      started_at: "2026-12-14T10:00:00Z",
      duration_ms: 900,
      issue: true,
    },
    {
      kind: "model",
      event_id: 11,
      session_id: "s1",
      turn_id: "t1",
      event_kind: "model",
      name: "model-retry",
      status: "ok",
      started_at: "2026-12-14T10:00:01Z",
      duration_ms: 2600,
      retry: true,
      attrs: { retries: 1, retry_wait_ms: 2400 },
    },
    {
      kind: "tool",
      event_id: 12,
      session_id: "s1",
      turn_id: "t1",
      event_kind: "tool",
      name: "shell_exec",
      status: "ok",
      started_at: "2026-12-14T10:00:04Z",
      duration_ms: 3800,
      wait_ms: 4100,
      attrs: { arg: "go test ./...", approval_wait_ms: 4100 },
    },
    {
      kind: "turn",
      event_id: 13,
      session_id: "s1",
      turn_id: "t1",
      event_kind: "turn",
      name: "turn",
      status: "completed",
      source: "keyboard",
      started_at: "2026-12-14T10:00:00Z",
      duration_ms: 7000,
    },
  ],
  summary: {
    turns: 1,
    model_calls: 2,
    tool_calls: 1,
    approval_wait_ms: 4100,
    tool_errors: 0,
    model_errors: 1,
    retries: 1,
    slowest_tool: "shell_exec",
    slowest_tool_ms: 3800,
    cost_usd: 0.02,
  },
};

function setup(ev?: string) {
  const fetchMock = routeFetch({
    "/api/sessions/s1/timeline": () => timeline,
  });
  renderWithQuery(<Timeline sessionId="s1" ev={ev} />);
  return fetchMock;
}

describe("Timeline", () => {
  it("renders summary and rows, filters by errors/retries/slow/wait and text", async () => {
    setup();
    expect(await screen.findByText("model-bad")).toBeTruthy();
    expect(screen.getByText("model-retry")).toBeTruthy();
    expect(screen.getByText("shell_exec")).toBeTruthy();

    fireEvent.click(screen.getByRole("button", { name: "只看错误" }));
    expect(screen.getByText("model-bad")).toBeTruthy();
    expect(screen.queryByText("model-retry")).toBeNull();
    expect(screen.queryByText("shell_exec")).toBeNull();

    fireEvent.click(screen.getByRole("button", { name: "只看错误" }));
    fireEvent.click(screen.getByRole("button", { name: "只看重试" }));
    expect(screen.getByText("model-retry")).toBeTruthy();
    expect(screen.queryByText("model-bad")).toBeNull();
    expect(screen.queryByText("shell_exec")).toBeNull();

    fireEvent.click(screen.getByRole("button", { name: "只看重试" }));
    fireEvent.click(screen.getByRole("button", { name: "只看慢调用（≥2s）" }));
    expect(screen.getByText("shell_exec")).toBeTruthy();
    expect(screen.getByText("model-retry")).toBeTruthy();
    expect(screen.queryByText("model-bad")).toBeNull();

    fireEvent.click(screen.getByRole("button", { name: "只看慢调用（≥2s）" }));
    fireEvent.click(screen.getByRole("button", { name: "只看等待" }));
    expect(screen.getByText("shell_exec")).toBeTruthy();
    expect(screen.queryByText("model-bad")).toBeNull();

    fireEvent.click(screen.getByRole("button", { name: "只看等待" }));
    fireEvent.change(screen.getByLabelText("搜索时间线"), { target: { value: "go test" } });
    expect(screen.getByText("shell_exec")).toBeTruthy();
    expect(screen.queryByText("model-bad")).toBeNull();
  });

  it("selects the event from ?ev= and opens the inspector", async () => {
    setup("12");
    await screen.findByText("shell_exec");
    await waitFor(() => expect(getUiState().selected).toEqual({ sessionId: "s1", kind: "event", id: "12" }));
  });

  it("filters by row type chips", async () => {
    setup();
    await screen.findByText("shell_exec");
    fireEvent.click(screen.getByRole("button", { name: "工具" }));
    expect(screen.getByText("shell_exec")).toBeTruthy();
    expect(screen.queryByText("model-bad")).toBeNull();
    expect(screen.queryByText("model-retry")).toBeNull();
    expect(screen.getByRole("list", { name: "时间线" }).querySelectorAll("li").length).toBe(1);
  });
});
