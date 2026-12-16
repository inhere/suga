import { afterEach, describe, expect, it } from "vitest";
import { fireEvent, screen, waitFor } from "@testing-library/react";
import { Issues } from "./Issues";
import { getUiState, resetUi } from "@/layout/ui-store";
import { renderWithQuery, routeFetch } from "@/test/helpers";
import { api } from "@/test/contract";

afterEach(() => {
  resetUi();
  window.location.hash = "";
});

function setup() {
  return routeFetch({
    "/api/sessions/s-main-0001/issues": () => api.issues,
    "/api/sessions/s-main-0001/events": () => api.events,
  });
}

describe("Issues contract (Go fixture)", () => {
  it("renders all five Go fixture issue categories with grouping, counts and details", async () => {
    setup();
    renderWithQuery(<Issues sessionId="s-main-0001" />);
    expect(await screen.findByText("provider 500")).toBeTruthy();
    expect(document.body.textContent).not.toContain("[object");
    expect(screen.getByText("retries=1")).toBeTruthy();
    expect(screen.getByText("exit code 2")).toBeTruthy();
    expect(screen.getByText("denied by policy")).toBeTruthy();
    expect(screen.getByText("boom line")).toBeTruthy();
    expect(screen.getAllByText("工具失败").length).toBeGreaterThan(0);
    expect(screen.getAllByText(/模型调用失败/).length).toBeGreaterThan(0);
    expect(screen.getAllByText(/拒绝/).length).toBeGreaterThan(0);
    // Tool failures group merges tool_failed and shell_exit rows.
    const toolGroup = screen.getByRole("region", { name: "工具失败" });
    expect(toolGroup.textContent).toContain("shell_exec");
    expect(toolGroup.textContent).toContain("退出码 2");
    // Counts come from the Go IssueReport, not recomputed in JS.
    expect(screen.getByRole("heading", { name: /模型重试/ })).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: /模型重试/ }));
    expect(screen.queryByText("provider 500")).toBeNull();
    expect(screen.getByText(/重试 1 次/)).toBeTruthy();
  });

  it("jumps to timeline with ?ev= and to conversation turn", async () => {
    setup();
    renderWithQuery(<Issues sessionId="s-main-0001" />);
    await screen.findByText("provider 500");
    const buttons = screen.getAllByRole("button", { name: "在时间线中查看" });
    fireEvent.click(buttons[0]);
    expect(getUiState().selected).toMatchObject({ sessionId: "s-main-0001", kind: "event" });
    expect(window.location.hash).toContain("#/s/s-main-0001/timeline?ev=");
    const conv = screen.getAllByRole("button", { name: "在对话中查看" });
    fireEvent.click(conv[0]);
    await waitFor(() => expect(getUiState().focusTurn?.sessionId).toBe("s-main-0001"));
    expect(window.location.hash).toBe("#/s/s-main-0001/conversation");
  });

  it("renders the empty Go fixture as the empty state without [object ...]", async () => {
    routeFetch({
      "/api/sessions/s-empty-0001/issues": () => api.empty_issues,
      "/api/sessions/s-empty-0001/events": () => api.empty_events,
    });
    renderWithQuery(<Issues sessionId="s-empty-0001" />);
    expect(await screen.findByText("这个会话没有记录到错误。")).toBeTruthy();
    expect(document.body.textContent).not.toContain("[object");
  });
});
