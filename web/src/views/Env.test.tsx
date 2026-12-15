import { describe, expect, it } from "vitest";
import { fireEvent, screen } from "@testing-library/react";
import { EnvView } from "./Env";
import { routeFetch, renderWithQuery } from "@/test/helpers";
import type { EnvView as EnvData, SessionEvent } from "@/api/types";

const env: EnvData = {
  workspace: "/work/demo",
  manifest: {
    version: "v0.69.0",
    models: { main: { provider: "openai", model: "gpt-5" } },
    tools: [{ name: "shell_exec", needs_allow_write: true }],
    memory: [{ scope: "project", backend: "file" }],
    write_policy: "ask",
  },
  tools: [
    { name: "shell_exec", description: "run a shell command", input_schema: { type: "object", properties: { command: { type: "string" } } } },
    { name: "read_file", description: "read a file", input_schema: {} },
  ],
  skills: [{ name: "go-testing", description: "run tests", path: "/skills/go-testing", workspace: true, shown: "listed" }],
  skills_stats: { listed: 1, named: 0, preloaded: 0, total: 1 },
  skills_text: "go-testing: run tests",
  rules: { file: "AGENTS.md", files: [{ path: "/work/demo/AGENTS.md", exists: true, bytes: 120 }], text: "rules text", hash: "9999999999997890" },
  hooks: { enabled: true, off: false, config: "PreToolUse: []" },
  mcp_servers: [{ id: "docs", command: "docs-mcp", args: ["--stdio"], env_keys: ["DOCS_TOKEN"] }],
};

const events: SessionEvent[] = [
  {
    id: 1,
    turn_id: "t1",
    kind: "turn_context",
    name: "turn_context",
    status: "ok",
    started_at: "2026-12-14T10:00:00Z",
    duration_ms: 0,
    attrs: { version: "v0.69.0", provider: "openai", model: "gpt-5", rules_hash: "abcdef1234567899", mode: "allow_write" },
  },
  {
    id: 2,
    turn_id: "t1",
    kind: "context",
    name: "context",
    status: "ok",
    started_at: "2026-12-14T10:00:01Z",
    duration_ms: 0,
    attrs: { tool_names: ["shell_exec", "read_file"], skills_total: 1, skills_listed: 1, skills_named: 0, skills_preloaded: 0 },
  },
];

function setup() {
  return routeFetch({
    "/api/sessions/s1/env": () => env,
    "/api/sessions/s1/events": () => ({ events }),
  });
}

describe("EnvView", () => {
  it("shows checks, tools, skills, rules, hooks, MCP and memory sections", async () => {
    setup();
    renderWithQuery(<EnvView sessionId="s1" />);
    expect(await screen.findByText("与会话记录核对（会话最后一回合 vs 本机现在）")).toBeTruthy();
    // 规则哈希不同
    expect(screen.getByText(/不同：规则文件或内容变了就不同/)).toBeTruthy();
    expect(screen.getByText("工作区：/work/demo")).toBeTruthy();

    fireEvent.click(screen.getByRole("button", { name: "工具（2）" }));
    expect(screen.getByText("run a shell command")).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "shell_exec" }));
    expect(screen.getByText("参数 schema")).toBeTruthy();
    expect(screen.getByText(/"command"/)).toBeTruthy();

    fireEvent.click(screen.getByRole("button", { name: "规则（1 个文件）" }));
    expect(screen.getByText(/合并后的规则文本/)).toBeTruthy();
    expect(screen.getByText("rules text")).toBeTruthy();

    fireEvent.click(screen.getByRole("button", { name: "Hooks" }));
    expect(screen.getByText("PreToolUse: []")).toBeTruthy();

    fireEvent.click(screen.getByRole("button", { name: "MCP（1）" }));
    expect(screen.getByText(/docs · docs-mcp --stdio/)).toBeTruthy();
  });

  it("falls back to raw JSON when the env shape is unknown", async () => {
    routeFetch({
      "/api/sessions/s1/env": () => ({ anything: { nested: 1 } }),
      "/api/sessions/s1/events": () => ({ events: [] }),
    });
    renderWithQuery(<EnvView sessionId="s1" />);
    expect(await screen.findByText("本机环境（原始数据）")).toBeTruthy();
    expect(screen.getByText(/"nested": 1/)).toBeTruthy();
  });
});
