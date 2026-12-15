import { afterEach, describe, expect, it } from "vitest";
import { act, render, screen, waitFor } from "@testing-library/react";
import { QueryClientProvider } from "@tanstack/react-query";
import { StreamingTurn } from "./StreamingTurn";
import { SessionPage } from "@/routes/session";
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

describe("StreamingTurn", () => {
  it("renders streaming reasoning, text with cursor and live tool statuses", () => {
    render(
      <StreamingTurn
        streaming={[{ messageId: "m1", reasoning: "先看实现", text: "你好世界" }]}
        tools={[
          { callId: "c1", name: "shell_exec", argsSummary: "go test ./...", status: "running" },
          { callId: "c2", name: "read_file", argsSummary: "README.md", status: "ok", durationMs: 2100 },
          { callId: "c3", name: "edit_file", status: "error", durationMs: 30 },
        ]}
      />,
    );
    expect(screen.getByText("思考中 · 约 1 tokens")).toBeTruthy();
    expect(screen.getByText("先看实现")).toBeTruthy();
    expect(screen.getByText("你好世界")).toBeTruthy();
    expect(screen.getByLabelText("正在生成")).toBeTruthy();
    expect(screen.getByText("go test ./...")).toBeTruthy();
    expect(screen.getByText("运行中")).toBeTruthy();
    expect(screen.getByText("成功")).toBeTruthy();
    expect(screen.getByText("2.1s")).toBeTruthy();
    expect(screen.getByText("失败")).toBeTruthy();
  });

  it("merges deltas by message_id and replaces the streaming area with the landed entry", async () => {
    const info: SessionInfo = {
      id: "s1",
      title: "逐字会话",
      cwd: "/work/demo",
      status: "open",
      origin: "web",
      created_at: "2026-12-14T00:00:00Z",
      updated_at: "2026-12-14T01:00:00Z",
      turns: 0,
      usage: { calls: 0, input_tokens: 0, output_tokens: 0, cache_read_tokens: 0, cache_write_tokens: 0, cost_usd: 0 },
      issue_count: 0,
      host: { kind: "web_self", deliverable: false, takeoverable: false, frontend: { phase: "turn" } },
    };
    let stream: ReturnType<typeof sseResponse> | null = null;
    mockFetch((url, init) => {
      const u = new URL(url, "http://localhost");
      if (u.pathname === "/api/sessions/s1") return info;
      if (u.pathname === "/api/sessions/s1/entries") return { entries: [] };
      if (u.pathname === "/api/sessions/s1/events") return { events: [] };
      if (u.pathname === "/api/sessions/s1/issues") return { issues: [], counts: {}, total: 0 };
      if (u.pathname === "/api/sessions/s1/stream") {
        stream = sseResponse([], { signal: init?.signal ?? undefined });
        return stream.response;
      }
      return undefined;
    });
    const client = createTestQueryClient();
    render(
      <QueryClientProvider client={client}>
        <SessionPage sessionId="s1" view="conversation" />
      </QueryClientProvider>,
    );
    expect(await screen.findByText("逐字会话")).toBeTruthy();
    await waitFor(() => expect(stream).not.toBeNull());

    act(() => {
      stream!.push(sseFrame("delta", { message_id: "m1", kind: "reasoning", text: "先想" }));
      stream!.push(sseFrame("delta", { message_id: "m1", kind: "text", text: "你" }));
      stream!.push(sseFrame("delta", { message_id: "m1", kind: "text", text: "好" }));
    });
    expect(await screen.findByText("你好")).toBeTruthy();
    expect(screen.getByText("先想")).toBeTruthy();

    act(() => {
      stream!.push(sseFrame("tool", { call_id: "c1", name: "shell_exec", args_summary: "go test", status: "running" }));
    });
    expect(await screen.findByText("运行中")).toBeTruthy();
    act(() => {
      stream!.push(sseFrame("tool", { call_id: "c1", name: "shell_exec", status: "ok", duration_ms: 2100 }));
    });
    expect(await screen.findByText("成功")).toBeTruthy();
    expect(screen.getByText("2.1s")).toBeTruthy();

    // 条目落库后，用正文与逐字区内容对应，逐字区被落库条目替换（Go 的 entryDTO 没有 message_id）
    act(() => {
      stream!.push(
        sseFrame("entries", {
          entries: [
            {
              seq: 7,
              turn_id: "t1",
              type: "assistant",
              created_at: "2026-12-14T10:00:00Z",
              content: "你好",
            },
            {
              seq: 8,
              turn_id: "t1",
              type: "tool",
              created_at: "2026-12-14T10:00:01Z",
              tool: "shell_exec",
              call_id: "c1",
              content: "ok",
            },
          ],
        }),
      );
    });
    expect(await screen.findByText("你好")).toBeTruthy();
    await waitFor(() => expect(screen.queryByTestId("streaming-turn")).toBeNull());
  });
});
