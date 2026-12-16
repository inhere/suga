import { afterEach, describe, expect, it } from "vitest";
import { act, render, screen, waitFor } from "@testing-library/react";
import { QueryClientProvider } from "@tanstack/react-query";
import { SessionPage } from "./session";
import { createTestQueryClient, mockFetch, sseFrame, sseResponse } from "@/test/helpers";
import { resetUi } from "@/layout/ui-store";
import type { SessionInfo } from "@/api/types";

afterEach(() => {
  resetUi();
  window.matchMedia = ((query: string) => ({
    matches: false,
    media: query,
    onchange: null,
    addListener: () => {},
    removeListener: () => {},
    addEventListener: () => {},
    removeEventListener: () => {},
    dispatchEvent: () => false,
  })) as unknown as typeof window.matchMedia;
});

const session: SessionInfo = {
  id: "s1",
  short_name: "sg-1",
  title: "运行中的会话",
  cwd: "/work/demo",
  status: "open",
  created_at: "2026-12-14T00:00:00Z",
  updated_at: "2026-12-14T01:00:00Z",
  turns: 0,
  usage: { calls: 0, input_tokens: 0, output_tokens: 0, cache_read_tokens: 0, cache_write_tokens: 0, cost_usd: 0 },
  issue_count: 0,
  host: { kind: "web_self", deliverable: false, takeoverable: false, frontend: { phase: "turn" } },
};

function renderPage(view: "conversation" | "issues" = "conversation", client = createTestQueryClient()) {
  return render(
    <QueryClientProvider client={client}>
      <SessionPage sessionId="s1" view={view} />
    </QueryClientProvider>,
  );
}

function setup(issuesTotalRef: { value: number }) {
  let stream: ReturnType<typeof sseResponse> | null = null;
  const fetchMock = mockFetch((url, init) => {
    const u = new URL(url, "http://localhost");
    if (u.pathname === "/api/sessions/s1") return { ...session, issue_count: issuesTotalRef.value };
    if (u.pathname === "/api/sessions/s1/issues") {
      const n = issuesTotalRef.value;
      return {
        issues: Array.from({ length: n }, (_, i) => ({
          category: "tool_failed",
          session_id: "s1",
          turn_id: "t1",
          event_ids: [100 + i],
          count: 1,
          object: "shell_exec",
          first_line: "boom",
          at: "2026-12-14T10:00:00Z",
        })),
        counts: { tool_failed: n },
        total: n,
      };
    }
    if (u.pathname === "/api/sessions/s1/entries") return { entries: [] };
    if (u.pathname === "/api/sessions/s1/events") return { events: [] };
    if (u.pathname === "/api/sessions/s1/stream") {
      stream = sseResponse([], { signal: init?.signal ?? undefined });
      return stream.response;
    }
    return undefined;
  });
  return { getStream: () => stream, fetchMock };
}

describe("SessionPage stream updates", () => {
  it("updates the issue badge from stream events and flashes once", async () => {
    const total = { value: 1 };
    const { getStream } = setup(total);
    renderPage();
    expect(await screen.findByLabelText("问题 1")).toBeTruthy();
    await waitFor(() => expect(getStream()).not.toBeNull());

    total.value = 2;
    act(() => {
      getStream()!.push(
        sseFrame(
          "events",
          {
            events: [{ id: 501, session_id: "s1", turn_id: "t1", kind: "tool", name: "shell_exec", status: "error", started_at: "2026-12-14T10:01:00Z", duration_ms: 10, error: "boom" }],
            timeline: [],
          },
          "0.2",
        ),
      );
    });
    const updated = await screen.findByLabelText("问题 2");
    expect(updated.className).toContain("flash");
  });

  it("does not flash when prefers-reduced-motion is set", async () => {
    window.matchMedia = ((query: string) => ({
      matches: query.includes("prefers-reduced-motion"),
      media: query,
      onchange: null,
      addListener: () => {},
      removeListener: () => {},
      addEventListener: () => {},
      removeEventListener: () => {},
      dispatchEvent: () => false,
    })) as unknown as typeof window.matchMedia;
    const total = { value: 0 };
    const { getStream } = setup(total);
    renderPage();
    expect(await screen.findByText("运行中的会话")).toBeTruthy();
    await waitFor(() => expect(getStream()).not.toBeNull());

    total.value = 1;
    act(() => {
      getStream()!.push(
        sseFrame(
          "events",
          {
            events: [{ id: 601, session_id: "s1", turn_id: "t1", kind: "tool", name: "shell_exec", status: "error", started_at: "2026-12-14T10:01:00Z", duration_ms: 10, error: "boom" }],
            timeline: [],
          },
          "0.2",
        ),
      );
    });
    const badge = await screen.findByLabelText("问题 1");
    expect(badge.className).not.toContain("flash");
  });

  it("does not request issues on open and loads them only when the issues view opens", async () => {
    const total = { value: 3 };
    const { fetchMock, getStream } = setup(total);
    const client = createTestQueryClient();
    const { rerender } = renderPage("conversation", client);
    expect(await screen.findByLabelText("问题 3")).toBeTruthy();
    await waitFor(() => expect(getStream()).not.toBeNull());
    const paths = () => fetchMock.calls.map((c) => new URL(c.url, "http://localhost").pathname);
    expect(paths()).not.toContain("/api/sessions/s1/issues");
    // 其他视图按需挂载：对话视图不会预取环境视图的数据
    expect(paths()).not.toContain("/api/sessions/s1/env");

    rerender(
      <QueryClientProvider client={client}>
        <SessionPage sessionId="s1" view="issues" />
      </QueryClientProvider>,
    );
    await waitFor(() => expect(paths()).toContain("/api/sessions/s1/issues"));
  });

  it("renders a run-origin session with a read-only hint instead of the composer", async () => {
    let stream: ReturnType<typeof sseResponse> | null = null;
    mockFetch((url, init) => {
      const u = new URL(url, "http://localhost");
      if (u.pathname === "/api/sessions/s1") return { ...session, origin: "run", issue_count: 0 };
      if (u.pathname === "/api/sessions/s1/entries") return { entries: [] };
      if (u.pathname === "/api/sessions/s1/events") return { events: [] };
      if (u.pathname === "/api/sessions/s1/stream") {
        stream = sseResponse([], { signal: init?.signal ?? undefined });
        return stream.response;
      }
      return undefined;
    });
    renderPage();
    expect(await screen.findByText("run 会话只读")).toBeTruthy();
    expect(screen.queryByPlaceholderText("继续对话…")).toBeNull();
    expect(screen.queryByRole("button", { name: "发送" })).toBeNull();
    await waitFor(() => expect(stream).not.toBeNull());
  });
});
