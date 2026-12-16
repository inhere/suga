import { describe, expect, it } from "vitest";
import { fireEvent, screen } from "@testing-library/react";
import { EnvView } from "./Env";
import { renderWithQuery, routeFetch } from "@/test/helpers";
import { env, api } from "@/test/contract";

describe("Env contract (Go fixture)", () => {
  it("renders the local environment fixture without [object ...] and lists its tools", async () => {
    routeFetch({
      "/api/sessions/s-main-0001/env": () => env,
      "/api/sessions/s-main-0001/events": () => api.events,
    });
    renderWithQuery(<EnvView sessionId="s-main-0001" />);
    expect(await screen.findByText("与会话记录核对（会话最后一回合 vs 本机现在）")).toBeTruthy();
    expect(document.body.textContent).not.toContain("[object");

    // The env check table compares the last turn_context/context with the env fixture.
    expect(document.body.textContent).toContain("工作区：/work/demo");
    expect(screen.getByText("规则哈希")).toBeTruthy();
    expect(screen.getByText(/不同：规则文件或内容变了就不同/)).toBeTruthy();

    // Old check: the env tab lists the tools.
    expect(screen.getByRole("button", { name: "工具（2）" })).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "工具（2）" }));
    expect(screen.getByText("read a file")).toBeTruthy();
    expect(screen.getByText("run a shell command")).toBeTruthy();

    // Tool detail shows schema and manifest metadata.
    fireEvent.click(screen.getByRole("button", { name: "shell_exec" }));
    expect(screen.getByText("参数 schema")).toBeTruthy();
    expect(screen.getByText(/"command"/)).toBeTruthy();

    fireEvent.click(screen.getByRole("button", { name: "规则（1 个文件）" }));
    expect(screen.getByText("rules text")).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "Hooks" }));
    expect(screen.getByText("PreToolUse: []")).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "MCP（1）" }));
    expect(screen.getByText(/docs · docs-mcp --stdio/)).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "记忆" }));
    expect(screen.getByText(/memory_write/)).toBeTruthy();
  });

  it("renders the empty / unknown env shape as raw JSON without [object ...]", async () => {
    routeFetch({
      "/api/sessions/s-empty-0001/env": () => ({ anything: { nested: 1 } }),
      "/api/sessions/s-empty-0001/events": () => api.empty_events,
    });
    renderWithQuery(<EnvView sessionId="s-empty-0001" />);
    expect(await screen.findByText("本机环境（原始数据）")).toBeTruthy();
    expect(screen.getByText(/"nested": 1/)).toBeTruthy();
    expect(document.body.textContent).not.toContain("[object");
  });
});
