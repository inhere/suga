import { afterEach, describe, expect, it } from "vitest";
import { act, render, screen, waitFor } from "@testing-library/react";
import { QueryClientProvider } from "@tanstack/react-query";
import { SessionPage } from "./session";
import { createTestQueryClient, mockFetch, sseFrame, sseResponse } from "@/test/helpers";
import { resetUi } from "@/layout/ui-store";
import { api, chat, env, frameOf, framesOf, stream } from "@/test/contract";
import type { StreamFixtureFrame } from "@/test/contract";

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

function renderContractSession(view: "conversation" | "timeline" = "conversation", opts: { streamDelayMs?: number } = {}) {
  let streamRead: ReturnType<typeof sseResponse> | null = null;
  const fetchMock = mockFetch((url, init) => {
    const u = new URL(url, "http://localhost");
    const p = u.pathname;
    if (p === "/api/sessions/s-main-0001") return api.session;
    if (p === "/api/sessions/s-main-0001/entries") return api.entries;
    if (p === "/api/sessions/s-main-0001/events") return api.events;
    if (p === "/api/sessions/s-main-0001/issues") return api.issues;
    if (p === "/api/sessions/s-main-0001/timeline") return api.timeline;
    if (p === "/api/sessions/s-main-0001/trace") return api.trace;
    if (p === "/api/sessions/s-main-0001/env") return env;
    if (p.startsWith("/api/sessions/s-main-0001/entries/") && p.endsWith("/body")) return api.entry_body;
    if (p === "/api/sessions/s-main-0001/stream") {
      const open = () => {
        streamRead = sseResponse([], { signal: init?.signal ?? undefined });
        return streamRead.response;
      };
      // 延迟连上：模拟页面先取到条目、流后连上的顺序
      if (opts.streamDelayMs) return new Promise<Response>((r) => setTimeout(() => r(open()), opts.streamDelayMs));
      return open();
    }
    if (p === "/api/sessions/s-main-0001/messages" && init?.method === "POST") return chat.message_started;
    if (p === "/api/sessions/s-main-0001/stop" && init?.method === "POST") return chat.stop_idle;
    return undefined;
  });
  const client = createTestQueryClient();
  render(
    <QueryClientProvider client={client}>
      <SessionPage sessionId="s-main-0001" view={view} />
    </QueryClientProvider>,
  );
  return { fetchMock, getStream: () => streamRead };
}

function push(getStream: () => ReturnType<typeof sseResponse> | null, f: StreamFixtureFrame) {
  act(() => {
    getStream()!.push(sseFrame(f.event, f.data, f.id));
  });
}

describe("Session stream contract (Go fixture)", () => {
  it("merges the Go stream frames through the real parser/UI: entries, events, session, deltas, tools, turns", async () => {
    const { getStream } = renderContractSession();
    expect(await screen.findByText("Fix parser bug")).toBeTruthy();
    await waitFor(() => expect(getStream()).not.toBeNull());

    // Backlog frames from the stream handler: entries, events and the full session payload.
    for (const f of stream.frames.slice(0, 3)) push(getStream, f);
    // Replaying the same entries/events frames (cursor reconnect) must not duplicate rows.
    push(getStream, stream.frames[0]);
    push(getStream, stream.frames[1]);
    await waitFor(() => expect(screen.getByPlaceholderText("继续对话…")).toBeTruthy());
    expect(screen.getByText("网页（本页）", { exact: false })).toBeTruthy();
    expect(screen.getAllByText("hello")).toHaveLength(1);

    // Deltas (reasoning + text) and a live tool running -> ok.
    for (const f of framesOf("delta")) push(getStream, f);
    expect(await screen.findByTestId("streaming-turn")).toBeTruthy();
    expect(await screen.findByText(/正在修复解析器/)).toBeTruthy();
    const tools = framesOf("tool");
    push(getStream, tools[0]);
    expect(await screen.findByText("运行中")).toBeTruthy();
    push(getStream, tools[1]);
    expect(await screen.findByText("成功")).toBeTruthy();
    expect(screen.getByText("2.1s")).toBeTruthy();

    // turn_input (normal + injected) and turn_end clear the streaming area.
    const turns = framesOf("turn");
    push(getStream, turns[0]);
    push(getStream, turns[1]);
    push(getStream, turns[2]);
    await waitFor(() => expect(screen.queryByTestId("streaming-turn")).toBeNull());
    expect(document.body.textContent).not.toContain("[object");

    // Long text / stub from the entries fixture: expand shows the "展开全文" action.
    const stubRow = document.getElementById(`item-${api.entry_body.seq}`);
    expect(stubRow).toBeTruthy();
    expect(stubRow!.textContent).not.toContain("[object");
  });

  it("merges the memory-only session {state} event into the existing header and updates phase", async () => {
    const { getStream } = renderContractSession();
    expect(await screen.findByText("Fix parser bug")).toBeTruthy();
    await waitFor(() => expect(getStream()).not.toBeNull());
    const sessions = framesOf("session");
    push(getStream, sessions[0]); // full streamSessionPayload
    await waitFor(() => expect(screen.getByText("2 回合")).toBeTruthy());
    expect(screen.getByText(/<TMP>\/proj/)).toBeTruthy();

    push(getStream, sessions[1]); // memory liveSession {state}
    expect((await screen.findAllByText("Fix parser bug（新标题）")).length).toBeGreaterThan(0);
    // Existing header fields survive the merge (turns / cwd / usage...)
    expect(screen.getByText("2 回合")).toBeTruthy();
    expect(screen.getByText(/<TMP>\/proj/)).toBeTruthy();
    // phase waiting: header shows the phase and the composer offers stop
    expect(screen.getAllByText(/等你回答/).length).toBeGreaterThan(0);
    expect(screen.getByRole("button", { name: "停止" })).toBeTruthy();
  });

  it("renders notice frames by kind (no text) and restores steer_returned text", async () => {
    const { getStream } = renderContractSession();
    expect(await screen.findByText("Fix parser bug")).toBeTruthy();
    await waitFor(() => expect(getStream()).not.toBeNull());
    push(getStream, framesOf("session")[0]);
    const notices = framesOf("notice");
    push(getStream, notices[0]);
    expect(await screen.findByText("后台任务已结束")).toBeTruthy();
    push(getStream, notices[1]);
    expect(await screen.findByText("进程登记失败")).toBeTruthy();
    push(getStream, notices[2]);
    expect(await screen.findByText("插话已退回")).toBeTruthy();
    await waitFor(() => expect((screen.getByPlaceholderText("继续对话…") as HTMLTextAreaElement).value).toBe("别动 vendor\n先跑测试"));
    // Go notices carry no text field; the UI must not render a raw placeholder.
    expect(document.body.textContent).not.toContain("[object");
  });

  it("dedupes the same pending qid on reconnect and maps answered/cancelled end frames", async () => {
    const { getStream } = renderContractSession();
    expect(await screen.findByText("Fix parser bug")).toBeTruthy();
    await waitFor(() => expect(getStream()).not.toBeNull());
    push(getStream, framesOf("session")[0]);
    const pendings = framesOf("pending");

    // Open frame delivered twice (reconnect replay): only one card.
    push(getStream, pendings[0]);
    push(getStream, pendings[0]);
    expect(await screen.findByText("允许执行 go test ./...？")).toBeTruthy();
    expect(screen.getAllByRole("group", { name: "shell_exec" })).toHaveLength(1);
    expect(screen.getByText("go test ./...")).toBeTruthy();
    expect(screen.getByText("需要写权限")).toBeTruthy();
    expect(screen.getByRole("button", { name: "允许一次" })).toBeTruthy();
    expect(screen.getByRole("button", { name: "总是允许" })).toBeTruthy();

    // answered end frame {qid,state:answered,answer} -> "已在另一个标签回答"
    push(getStream, pendings[1]);
    expect(await screen.findByText("已在另一个标签回答")).toBeTruthy();
    expect(screen.queryByRole("button", { name: "允许一次" })).toBeNull();

    // rule_persist second card, then cancelled end frame {qid,state:cancelled}
    push(getStream, pendings[2]);
    expect(await screen.findByText("规则落盘")).toBeTruthy();
    expect(screen.getByText("这条规则写到哪里？")).toBeTruthy();
    push(getStream, pendings[3]);
    expect(await screen.findByText("已取消")).toBeTruthy();
    expect(screen.queryByRole("button", { name: "写入项目规则文件" })).toBeNull();
    expect(document.body.textContent).not.toContain("[object");
  });

  it("refreshes the open timeline on stream events and keeps the auto-refresh switch (old auto-refresh check)", async () => {
    const { fetchMock, getStream } = renderContractSession("timeline");
    expect(await screen.findByText("t1")).toBeTruthy();
    await waitFor(() => expect(getStream()).not.toBeNull());
    const timelineCalls = () => fetchMock.calls.filter((c) => c.url === "/api/sessions/s-main-0001/timeline").length;
    const before = timelineCalls();
    expect(screen.getByRole("checkbox", { name: "自动刷新" })).toHaveProperty("checked", true);
    push(getStream, stream.frames[1]); // events frame from the Go fixture
    await waitFor(() => expect(timelineCalls()).toBeGreaterThan(before));
    expect(screen.getByText("t1")).toBeTruthy();
    expect(document.body.textContent).not.toContain("[object");
  });
  it("coalesces aggregate refetches on a burst of stream events", async () => {
    const { fetchMock, getStream } = renderContractSession("timeline");
    expect(await screen.findByText("t1")).toBeTruthy();
    await waitFor(() => expect(getStream()).not.toBeNull());
    const calls = (url: string) => fetchMock.calls.filter((c) => c.url === url).length;
    const timelineURL = "/api/sessions/s-main-0001/timeline";
    const headerURL = "/api/sessions/s-main-0001";
    const before = calls(timelineURL);
    const headerBefore = calls(headerURL);
    push(getStream, stream.frames[1]);
    await waitFor(() => expect(calls(timelineURL)).toBe(before + 1));
    await waitFor(() => expect(calls(headerURL)).toBe(headerBefore + 1));
    // 同一限频窗口内的后续事件不再立即重取（时间线与会话头都只重取一次）
    push(getStream, stream.frames[1]);
    push(getStream, stream.frames[1]);
    await new Promise((r) => setTimeout(r, 50));
    expect(calls(timelineURL)).toBe(before + 1);
    expect(calls(headerURL)).toBe(headerBefore + 1);
  });
  it("opens the stream without a cursor and catches up the loaded page once it is open", async () => {
    const { fetchMock, getStream } = renderContractSession("conversation", { streamDelayMs: 150 });
    await waitFor(() => expect(getStream()).not.toBeNull());
    const streamCall = fetchMock.calls.find((c) => new URL(c.url, "http://localhost").pathname === "/api/sessions/s-main-0001/stream");
    // 不带 since_seq/after_id：服务端只推连上之后的新内容，不会把整个会话并进对话
    expect(streamCall?.url).toBe("/api/sessions/s-main-0001/stream");
    // 条目在流连上之前已取到；连上后重取一次，补上这段空档里落库的内容
    const path = (c: { url: string }) => new URL(c.url, "http://localhost").pathname;
    const entriesCalls = () => fetchMock.calls.filter((c) => path(c) === "/api/sessions/s-main-0001/entries").length;
    await waitFor(() => expect(entriesCalls()).toBe(2));
  });
});
