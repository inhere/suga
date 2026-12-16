import { describe, expect, it } from "vitest";
import { screen } from "@testing-library/react";
import { ContextView } from "./Context";
import { renderWithQuery, routeFetch } from "@/test/helpers";
import { api } from "@/test/contract";
import type { TraceView } from "@/api/types";

describe("Context contract (Go fixture)", () => {
  it("renders context composition, tool names, model calls, user notices/steer and compaction text without [object ...]", async () => {
    routeFetch({ "/api/sessions/s-main-0001/trace": () => api.trace });
    renderWithQuery(<ContextView sessionId="s-main-0001" />);
    expect(await screen.findByText("每回合上下文组成（首次请求，字符）")).toBeTruthy();
    expect(document.body.textContent).not.toContain("[object");

    // Old check: context renders and tool definitions are named.
    expect(screen.getAllByText(/工具定义/).length).toBeGreaterThan(0);
    expect(screen.getByText(/shell_exec/)).toBeTruthy();
    expect(screen.getByText(/file_read/)).toBeTruthy();
    expect(screen.getByText(/约 4\.0k tokens/)).toBeTruthy();

    // Old check: task notices are labelled, not shown as person input.
    expect(screen.getAllByText(/后台任务通知/).length).toBeGreaterThanOrEqual(2);
    expect(screen.getByText(/t1 ended/)).toBeTruthy();
    expect(screen.getByText(/t2 \(watch\) reports: run 5/)).toBeTruthy();
    // Old check: person input labelled 用户输入; steering message labelled 插话.
    expect(screen.getAllByText(/用户输入/).length).toBeGreaterThan(0);
    expect(screen.getByText(/插话/)).toBeTruthy();
    expect(screen.getByText(/only change the README/)).toBeTruthy();
    // Compaction / segment text is rendered from raw JSON.
    expect(screen.getByText(/保留摘要/)).toBeTruthy();
  });

  it("falls back to the tools the session called for old context records without tool_names", async () => {
    const trace = structuredClone(api.trace) as TraceView;
    for (const ev of trace.events) {
      if (ev.kind === "context" && ev.attrs) delete ev.attrs.tool_names;
    }
    routeFetch({ "/api/sessions/s-main-0001/trace": () => trace });
    renderWithQuery(<ContextView sessionId="s-main-0001" />);
    expect(await screen.findByText("每回合上下文组成（首次请求，字符）")).toBeTruthy();
    expect(screen.getByText(/没有工具名单（旧记录）；本会话调用过的工具：/)).toBeTruthy();
    // The tools called in the session come from its tool/denial events.
    expect(screen.getByText(/agent/)).toBeTruthy();
    expect(document.body.textContent).not.toContain("[object");
  });

  it("renders the empty Go trace fixture without [object ...]", async () => {
    routeFetch({ "/api/sessions/s-empty-0001/trace": () => api.empty_trace });
    renderWithQuery(<ContextView sessionId="s-empty-0001" />);
    expect(await screen.findByText(/这个会话没有 context 事件/)).toBeTruthy();
    expect(document.body.textContent).not.toContain("[object");
  });
});
