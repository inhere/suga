import { describe, expect, it } from "vitest";
import { screen } from "@testing-library/react";
import { ContextView } from "./Context";
import { routeFetch, renderWithQuery } from "@/test/helpers";
import { clockTime } from "@/lib/time";
import type { TraceView } from "@/api/types";

const trace: TraceView = {
  session: { id: "s1", title: "t", cwd: "/work", status: "open", created_at: "2026-12-14T00:00:00Z", updated_at: "2026-12-14T00:00:00Z" },
  events: [
    { id: 1, turn_id: "t1", kind: "turn", name: "turn", status: "completed", start: "2026-12-14T10:00:00Z", duration_ms: 1000 },
    {
      id: 2,
      turn_id: "t1",
      kind: "context",
      name: "context",
      status: "ok",
      start: "2026-12-14T10:00:00Z",
      duration_ms: 0,
      attrs: { system: 1000, tools: 2000, history: 500, input: 100, est_tokens: 4000, tools_count: 2, tool_names: ["read_file", "shell_exec"], skills_total: 5, skills_listed: 3 },
    },
    {
      id: 3,
      turn_id: "t1",
      kind: "model",
      name: "sonnet-5",
      status: "ok",
      start: "2026-12-14T10:00:01Z",
      duration_ms: 2000,
      input_tokens: 1000,
      cache_read_tokens: 600,
      output_tokens: 200,
    },
  ],
  entries: [
    { seq: 1, turn_id: "t1", type: "user", time: "2026-12-14T10:00:00Z", content: "把 source 放到行末" },
    {
      seq: 2,
      turn_id: "t1",
      type: "compaction",
      time: "2026-12-14T10:00:00Z",
      raw: { reason: "budget", summary: "保留摘要", context: { system: "系统提示原文" } },
    },
  ],
  analysis: {} as TraceView["analysis"],
};

describe("ContextView", () => {
  it("renders context composition bars, model call bars, user entries and segment text", async () => {
    routeFetch({ "/api/sessions/s1/trace": () => trace });
    renderWithQuery(<ContextView sessionId="s1" />);
    expect(await screen.findByText("每回合上下文组成（首次请求，字符）")).toBeTruthy();
    expect(screen.getAllByText(/工具定义/).length).toBeGreaterThan(0);
    expect(screen.getByText(/约 4\.0k tokens/)).toBeTruthy();
    expect(screen.getAllByText(/入 1\.0k · 缓存 600 · 出 200/).length).toBeGreaterThan(0);
    expect(await screen.findByText(/把 source 放到行末/)).toBeTruthy();
    expect(screen.getByText(new RegExp(`回合 1.*${clockTime("2026-12-14T10:00:00Z")}.*用户输入`))).toBeTruthy();
    expect(screen.getByText(/保留摘要/)).toBeTruthy();
  });
});
