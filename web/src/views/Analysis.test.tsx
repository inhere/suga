import { describe, expect, it } from "vitest";
import { screen } from "@testing-library/react";
import { AnalysisView } from "./Analysis";
import { routeFetch, renderWithQuery } from "@/test/helpers";
import type { TraceAnalysis, TraceView } from "@/api/types";

const analysis: TraceAnalysis = {
  model_calls: 3,
  tool_calls: 2,
  parallel_steps: 1,
  max_calls_per_step: 2,
  input_tokens: 5000,
  cache_read_tokens: 4000,
  output_tokens: 300,
  model_ms: 4000,
  tool_ms: 2100,
  reasoning_chars: 100,
  text_chars: 500,
  tools: { shell_exec: 1, edit_file: 1 },
  tool_errors: { edit_file: 1 },
  rereads: [{ name: "a.go", count: 2 }],
  reads_after_write: 1,
  edits_per_file: [{ name: "a.go", count: 1 }],
  shell_runs: 1,
  shell_failures: 0,
  repeated_commands: [{ name: "go test", count: 1 }],
  test_runs: 1,
  test_runs_after_pass: 0,
  explore_steps: 1,
  write_to_green_steps: 2,
  after_green_steps: 0,
  edit_steps: 1,
  single_edit_steps: 1,
  shell_stderr_exit0: 1,
  spills: 0,
  minimized: 0,
  folds: 0,
  uncached_input_tokens: 1000,
  uncached_fresh: 800,
  uncached_rebuilt: { rules: 200 },
  uncached_provider: 0,
  prefix_breaks: { compaction: 1 },
  failed_attempts: 1,
  prefix_reused_tokens: 4000,
  prefix_reuse_rate: 0.8,
  prefix_reuse_read_tokens: 3200,
  compactions: 1,
  retries: 2,
  retry_wait_ms: 2400,
  background_tasks: 1,
  background_ms: 90000,
  watch_tasks: 1,
  watch_runs: 2,
  watch_changes: 1,
  stop_hooks: 1,
  background_overlap_ms: 1000,
  task_waits: 1,
  task_wait_ms: 500,
  immediate_waits: 0,
  slowest: [{ step: 2, duration_ms: 3800, output_tokens: 200, tool_calls: 1 }],
  agent_calls: 1,
  agent_steps: 2,
  agent_tool_calls: 3,
  agent_input_tokens: 1000,
  agent_cache_read_tokens: 500,
  agent_output_tokens: 100,
  agent_cost_usd: 0.01,
  agent_ms: 4000,
  agent_stops: { completed: 1 },
};

const trace: TraceView = {
  session: { id: "s1", title: "t", cwd: "/work", status: "open", created_at: "2026-12-14T00:00:00Z", updated_at: "2026-12-14T00:00:00Z" },
  events: [{ id: 1, turn_id: "t1", kind: "model", name: "m", status: "ok", start: "2026-12-14T10:00:00Z", duration_ms: 100, attrs: { cost_usd: 0.02 } }],
  entries: [],
  analysis,
};

describe("AnalysisView", () => {
  it("lists all analysis groups and tool failure rates", async () => {
    routeFetch({ "/api/sessions/s1/trace": () => trace });
    renderWithQuery(<AnalysisView sessionId="s1" />);
    expect(await screen.findByText("回合")).toBeTruthy();
    expect(screen.getByText("模型")).toBeTruthy();
    expect(screen.getByText("等待")).toBeTruthy();
    expect(screen.getByText("子 agent")).toBeTruthy();
    expect(screen.getByText("费用")).toBeTruthy();
    expect(screen.getByText("失败尝试")).toBeTruthy();
    expect(screen.getByText("重试等待")).toBeTruthy();
    // 工具表：edit_file 1 次调用 1 次失败 100%
    const row = screen.getByText("edit_file").closest("tr")!;
    expect(row.textContent).toContain("100%");
    expect(screen.getByText(/失败尝试包含“没有报告用量”的尝试，与问题数的口径不同/)).toBeTruthy();
    expect(screen.getByText("$0.020")).toBeTruthy();
  });
});
