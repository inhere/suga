import { afterEach, describe, expect, it } from "vitest";
import { fireEvent, screen, waitFor } from "@testing-library/react";
import { ToolRow } from "./ToolRow";
import { mockFetch, renderWithQuery } from "@/test/helpers";
import { getUiState, resetUi } from "@/layout/ui-store";

afterEach(() => resetUi());

describe("ToolRow", () => {
  it("previews 4KB and 展开全文 requests the body endpoint and selects the inspector entry", async () => {
    const big = "x".repeat(5000);
    const { calls } = mockFetch((url) => {
      if (url.includes("/api/sessions/s1/entries/7/body")) return { seq: 7, content: "full body", full_len: 300000 };
      return undefined;
    });
    renderWithQuery(
      <ToolRow
        sessionId="s1"
        tool={{ seq: 7, name: "shell_exec", argsText: "go test ./...", result: big, isError: false, fullLen: 300000, stub: true, durationMs: 2100 }}
      />,
    );
    fireEvent.click(screen.getByRole("button", { name: "展开结果" }));
    const pre = screen.getByText(big.slice(0, 100), { exact: false });
    expect((pre.textContent ?? "").length).toBe(4096);

    fireEvent.click(screen.getByRole("button", { name: /展开全文/ }));
    await waitFor(() => {
      expect(calls.some((c) => c.url === "/api/sessions/s1/entries/7/body" || c.url.startsWith("/api/sessions/s1/entries/7/body"))).toBe(true);
    });
    expect(getUiState().selected).toEqual({ sessionId: "s1", kind: "entry", id: "7" });
  });

  it("shows error first line in red for failed tool", () => {
    renderWithQuery(
      <ToolRow
        sessionId="s1"
        tool={{ seq: 8, name: "edit_file", argsText: "a.go", result: "old_string not found\nmore", isError: true, durationMs: 30 }}
      />,
    );
    expect(screen.getByText("old_string not found")).toBeTruthy();
    expect(screen.getByText("失败")).toBeTruthy();
  });
});
