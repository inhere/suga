import { afterEach, describe, expect, it, vi } from "vitest";
import { fireEvent, screen, waitFor } from "@testing-library/react";
import { Inspector } from "./Inspector";
import { routeFetch, renderWithQuery } from "@/test/helpers";
import { resetUi } from "@/layout/ui-store";
import { fullTime } from "@/lib/time";
import type { TraceView } from "@/api/types";

afterEach(() => {
  resetUi();
  vi.restoreAllMocks();
});

const trace: TraceView = {
  session: {
    id: "s1",
    title: "t",
    cwd: "/work",
    status: "open",
    created_at: "2026-12-14T00:00:00Z",
    updated_at: "2026-12-14T00:00:00Z",
  },
  events: [
    {
      id: 9,
      turn_id: "t1",
      kind: "tool",
      name: "shell_exec",
      status: "error",
      start: "2026-12-14T10:00:00Z",
      duration_ms: 1500,
      error: "exit status 2",
      attrs: { call_id: "c1", exit_code: 2 },
      entries: [7],
    },
  ],
  entries: [
    {
      seq: 7,
      turn_id: "t1",
      type: "tool",
      time: "2026-12-14T10:00:00Z",
      tool: "shell_exec",
      args: { command: "go test ./..." },
      content: "short",
      is_error: true,
    },
  ],
  analysis: {} as TraceView["analysis"],
};

function setup() {
  const big = "a".repeat(220 * 1024);
  return routeFetch({
    "/api/sessions/s1/trace": () => trace,
    "/api/sessions/s1/entries/7/body": () => ({ seq: 7, type: "tool", created_at: "2026-12-14T10:00:00Z", content: big, full_len: 230000 }),
  });
}

import { useUi } from "@/layout/ui-store";

function Harness({ initial }: { initial: Parameters<typeof Inspector>[0]["selection"] }) {
  const sel = useUi((s) => s.selected) ?? initial;
  return <Inspector sessionId="s1" selection={sel} onClose={() => {}} />;
}

describe("Inspector", () => {
  it("shows args/result/raw tabs; loads body on demand and appends 64KB chunks over 200KB", async () => {
    const fetchMock = setup();
    renderWithQuery(<Inspector sessionId="s1" selection={{ sessionId: "s1", kind: "entry", id: "7" }} onClose={() => {}} />);
    expect(await screen.findByText(/"command": "go test \.\/\.\.\."/)).toBeTruthy();
    expect(fetchMock.calls.some((c) => c.url.includes("/body"))).toBe(false);

    fireEvent.click(screen.getByRole("tab", { name: "结果" }));
    await waitFor(() => expect(fetchMock.calls.some((c) => c.url === "/api/sessions/s1/entries/7/body")).toBe(true));
    const pre = await waitFor(() => {
      const els = [...document.querySelectorAll("pre")];
      const el = els.find((e) => (e.textContent ?? "").startsWith("aaa"));
      expect(el).toBeTruthy();
      return el!;
    });
    expect((pre.textContent ?? "").length).toBe(64 * 1024);
    expect(screen.getByText(/已显示 64\.0 KB，全文共 224\.6 KB/)).toBeTruthy();

    fireEvent.click(screen.getByRole("button", { name: "再显示 64KB" }));
    expect((pre.textContent ?? "").length).toBe(128 * 1024);

    fireEvent.click(screen.getByRole("tab", { name: "原始 JSON" }));
    expect(screen.getByText(/"tool": "shell_exec"/)).toBeTruthy();
  });

  it("shows event attrs and linked entries when an event is selected", async () => {
    setup();
    renderWithQuery(<Harness initial={{ sessionId: "s1", kind: "event", id: "9" }} />);
    expect(await screen.findByText("exit status 2")).toBeTruthy();
    expect(screen.getByText(fullTime("2026-12-14T10:00:00Z"))).toBeTruthy();
    expect(screen.getByText(/"exit_code": 2/)).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "#7" }));
    expect(await screen.findByRole("tab", { name: "参数" })).toBeTruthy();
  });
});
