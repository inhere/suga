import { afterEach, describe, expect, it, vi } from "vitest";
import { act, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { PendingCards } from "./PendingCards";
import { mockFetch } from "@/test/helpers";
import type { PendingItem } from "@/api/types";

afterEach(() => {
  vi.useRealTimers();
  document.title = "";
});

function apiError(status: number, code: string, message = code): Response {
  return new Response(JSON.stringify({ error: { code, message } }), {
    status,
    headers: { "Content-Type": "application/json" },
  });
}

const approval: PendingItem = {
  qid: "q-1",
  call_id: "c1",
  kind: "tool_approval",
  tool: "shell_exec",
  prompt: "允许执行 go test ./...？",
  details: "命令来自工作区",
  args: { command: "go test ./..." },
  options: [
    { reply: "allow_once", label: "approval.allow_once", category: "allow_once", default: true },
    { reply: "allow_always", label: "approval.allow_always", category: "allow_always" },
    { reply: "reject_once", label: "approval.reject_once", category: "reject_once" },
    { reply: "reject_always", label: "approval.reject_always", category: "reject_always" },
  ],
};

const rulePersist: PendingItem = {
  qid: "q-2",
  call_id: "c1",
  kind: "rule_persist",
  tool: "shell_exec",
  prompt: "这条规则写到哪里？",
  options: [
    { reply: "persist_project", label: "persist.project", category: "choice" },
    { reply: "persist_user", label: "persist.user", category: "choice" },
    { reply: "", label: "persist.session", category: "choice", default: true },
  ],
};

describe("PendingCards", () => {
  it("renders buttons from Options with category colors and sends the default option on Enter", async () => {
    const fetchMock = mockFetch((url, init) => {
      if (url === "/api/sessions/s1/pending/q-1" && init?.method === "POST") return new Response(null, { status: 204 });
      return undefined;
    });
    render(<PendingCards sessionId="s1" items={[approval]} />);

    expect(screen.getByText("工具审批")).toBeTruthy();
    expect(screen.getByText("允许执行 go test ./...？")).toBeTruthy();
    expect(screen.getByText("命令来自工作区")).toBeTruthy();
    const allow = screen.getByRole("button", { name: "允许一次" });
    const reject = screen.getByRole("button", { name: "拒绝一次" });
    expect(allow.className).toContain("bg-done-soft");
    expect(reject.className).toContain("bg-fail-soft");
    expect(allow.getAttribute("title")).toBe("默认");

    const card = screen.getByRole("group", { name: "shell_exec" });
    fireEvent.keyDown(card, { key: "Enter" });
    await waitFor(() => expect(fetchMock.calls.filter((c) => c.method === "POST")).toHaveLength(1));
    expect(fetchMock.calls[0].url).toBe("/api/sessions/s1/pending/q-1");
    expect(fetchMock.calls[0].body).toEqual({ reply: "allow_once" });
    await waitFor(() => expect(screen.queryByRole("group", { name: "shell_exec" })).toBeNull());
  });

  it("shows the second rule_persist card after always-allow and accepts an empty reply", async () => {
    const fetchMock = mockFetch((url, init) => {
      if (url.startsWith("/api/sessions/s1/pending/") && init?.method === "POST") return new Response(null, { status: 204 });
      return undefined;
    });
    const { rerender } = render(<PendingCards sessionId="s1" items={[approval]} />);
    fireEvent.click(screen.getByRole("button", { name: "总是允许" }));
    await waitFor(() => expect(fetchMock.calls.filter((c) => c.method === "POST")).toHaveLength(1));
    expect(fetchMock.calls[0].body).toEqual({ reply: "allow_always" });
    await waitFor(() => expect(screen.queryByRole("group", { name: "shell_exec" })).toBeNull());

    // 第二步：宿主在“总是允许”后另发 rule_persist 问题，页面显示为第二张卡片
    rerender(<PendingCards sessionId="s1" items={[approval, rulePersist]} />);
    expect(screen.getByText("规则落盘")).toBeTruthy();
    const card = screen.getByText("这条规则写到哪里？").closest("section") as HTMLElement;
    fireEvent.keyDown(card, { key: "Enter" });
    await waitFor(() => expect(fetchMock.calls.filter((c) => c.method === "POST")).toHaveLength(2));
    expect(fetchMock.calls[1].url).toBe("/api/sessions/s1/pending/q-2");
    expect(fetchMock.calls[1].body).toEqual({ reply: "" });
  });

  it("labels sub-agent sources and shows cancelled cards as cancelled", () => {
    render(
      <PendingCards
        sessionId="s1"
        items={[
          { ...approval, qid: "q-a", source: "修复解析器" },
          { ...approval, qid: "q-b", state: "cancelled" },
        ]}
      />,
    );
    expect(screen.getByText("子 agent：修复解析器")).toBeTruthy();
    expect(screen.getByText("已取消")).toBeTruthy();
    // 已取消的卡片不再提供按钮
    expect(screen.getAllByRole("button", { name: "允许一次" })).toHaveLength(1);
  });

  it("shows '已在另一个标签回答' on 409 answered and collapses after 2s", async () => {
    vi.useFakeTimers();
    mockFetch((url, init) => {
      if (url === "/api/sessions/s1/pending/q-1" && init?.method === "POST") return apiError(409, "answered", "already answered");
      return undefined;
    });
    render(<PendingCards sessionId="s1" items={[approval]} />);
    fireEvent.click(screen.getByRole("button", { name: "允许一次" }));
    await act(async () => {
      await Promise.resolve();
      await Promise.resolve();
    });
    expect(screen.getByText("已在另一个标签回答")).toBeTruthy();
    expect(screen.queryByRole("button", { name: "允许一次" })).toBeNull();

    act(() => {
      vi.advanceTimersByTime(2000);
    });
    expect(screen.queryByText("已在另一个标签回答")).toBeNull();
  });

  it("puts a dot in the browser tab title while a pending question is open", () => {
    document.title = "suga web";
    const { rerender } = render(<PendingCards sessionId="s1" items={[approval]} />);
    expect(document.title).toBe("● suga web");
    rerender(<PendingCards sessionId="s1" items={[]} />);
    expect(document.title).toBe("suga web");
  });
});
