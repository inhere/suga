import { afterEach, describe, expect, it, vi } from "vitest";
import { act, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { QueryClientProvider } from "@tanstack/react-query";
import { Composer } from "./Composer";
import { SessionPage } from "@/routes/session";
import { createTestQueryClient, mockFetch, renderWithQuery, sseFrame, sseResponse } from "@/test/helpers";
import { resetUi } from "@/layout/ui-store";
import type { HostField, SessionHost, SessionInfo } from "@/api/types";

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

function apiError(status: number, code: string, message = code): Response {
  return new Response(JSON.stringify({ error: { code, message } }), {
    status,
    headers: { "Content-Type": "application/json" },
  });
}

const textarea = (placeholder: string) => screen.getByPlaceholderText(placeholder) as HTMLTextAreaElement;

describe("Composer", () => {
  it("switches placeholder and hint by host kind (none/web_self/chat/web_other/acp/locked)", () => {
    const { rerender } = renderWithQuery(<Composer sessionId="s1" host="none" />);
    expect(screen.getByPlaceholderText("发送消息，在网页里续接会话…")).toBeTruthy();
    expect(screen.getByText("这个会话当前没有宿主，发送后会在网页里续接并运行回合。")).toBeTruthy();

    rerender(<Composer sessionId="s1" host="web_self" />);
    expect(screen.getByPlaceholderText("继续对话…")).toBeTruthy();
    expect(screen.queryByText("审批在那边处理；接到网页可在这里回答")).toBeNull();

    rerender(<Composer sessionId="s1" host={{ kind: "chat", pid: 42, deliverable: true, takeoverable: true }} />);
    expect(screen.getByPlaceholderText("发送给运行中的会话")).toBeTruthy();
    expect(screen.getByText("审批在那边处理；接到网页可在这里回答")).toBeTruthy();

    rerender(<Composer sessionId="s1" host={{ kind: "web_other", pid: 7, deliverable: true, takeoverable: true }} />);
    expect(screen.getByText("审批在那边处理；接到网页可在这里回答")).toBeTruthy();

    rerender(<Composer sessionId="s1" host={{ kind: "acp", pid: 9, deliverable: true, takeoverable: true }} />);
    expect(screen.getByText("消息排到它的下一个 prompt；审批由拉起它的客户端处理")).toBeTruthy();
    expect(screen.queryByText("审批在那边处理；接到网页可在这里回答")).toBeNull();

    rerender(<Composer sessionId="s1" host="none" locked />);
    expect(screen.getByText("这个会话正被其他进程使用，稍后再试。")).toBeTruthy();
  });

  it("sends on Enter, keeps Shift+Enter newline, keeps text on failure and on input_busy", async () => {
    let reply: Response | object = apiError(409, "input_busy", "busy");
    const fetchMock = mockFetch((url, init) => {
      if (url === "/api/sessions/s1/messages" && init?.method === "POST") return reply;
      return undefined;
    });
    renderWithQuery(<Composer sessionId="s1" host="web_self" />);
    const box = textarea("继续对话…");

    fireEvent.change(box, { target: { value: "第一行" } });
    fireEvent.keyDown(box, { key: "Enter", shiftKey: true });
    expect(box.value).toBe("第一行");
    expect(fetchMock.calls.filter((c) => c.method === "POST")).toHaveLength(0);

    fireEvent.change(box, { target: { value: "帮我改一下" } });
    fireEvent.keyDown(box, { key: "Enter" });
    expect(await screen.findByText("正在处理上一条输入，请稍后再发")).toBeTruthy();
    expect(box.value).toBe("帮我改一下");

    reply = { disposition: "started" };
    fireEvent.click(screen.getByRole("button", { name: "发送" }));
    await waitFor(() => expect(box.value).toBe(""));
    const posts = fetchMock.calls.filter((c) => c.method === "POST");
    expect(posts).toHaveLength(2);
    expect(posts[1].body).toEqual({ text: "帮我改一下", mode: "follow_up" });
  });

  it("keeps text on session_busy and shows the locked hint", async () => {
    mockFetch((url, init) => {
      if (url === "/api/sessions/s1/messages" && init?.method === "POST") return apiError(409, "session_busy", "locked");
      return undefined;
    });
    renderWithQuery(<Composer sessionId="s1" host="none" />);
    const box = textarea("发送消息，在网页里续接会话…");
    fireEvent.change(box, { target: { value: "留着" } });
    fireEvent.click(screen.getByRole("button", { name: "发送" }));
    expect(await screen.findByText("这个会话正被其他进程使用，稍后再试")).toBeTruthy();
    expect(box.value).toBe("留着");
  });

  it("clears text and shows a notice for returned without restoring; steered clears too", async () => {
    let reply: object = { disposition: "returned", queue_full: true };
    mockFetch((url, init) => {
      if (url === "/api/sessions/s1/messages" && init?.method === "POST") return reply;
      return undefined;
    });
    renderWithQuery(<Composer sessionId="s1" host="web_self" state={{ phase: "turn" }} />);
    const box = textarea("继续对话…");
    fireEvent.change(box, { target: { value: "回合结束后运行" } });
    fireEvent.click(screen.getByRole("button", { name: "发送" }));
    expect(await screen.findByText("排队已满：这条会在本回合结束后运行")).toBeTruthy();
    expect(box.value).toBe("");

    reply = { disposition: "steered" };
    fireEvent.change(box, { target: { value: "插话" } });
    fireEvent.click(screen.getByRole("button", { name: "插话" }));
    await waitFor(() => expect(box.value).toBe(""));
    expect(await screen.findByText("已插入当前回合")).toBeTruthy();
  });

  it("restores text from a steer_returned notice without sending", () => {
    const { rerender } = renderWithQuery(<Composer sessionId="s1" host="web_self" restoreText={null} />);
    rerender(<Composer sessionId="s1" host="web_self" restoreText={{ nonce: 1, text: "退回的插话" }} />);
    expect(textarea("继续对话…").value).toBe("退回的插话");
    rerender(<Composer sessionId="s1" host="web_self" restoreText={{ nonce: 1, text: "退回的插话" }} />);
    expect(textarea("继续对话…").value).toBe("退回的插话");
  });

  it("requires confirmation before stopping an active turn", async () => {
    const fetchMock = mockFetch((url, init) => {
      if (url === "/api/sessions/s1/stop" && init?.method === "POST") return { stopped: true };
      return undefined;
    });
    renderWithQuery(<Composer sessionId="s1" host="web_self" state={{ phase: "turn" }} />);
    expect(screen.getByRole("button", { name: "插话" })).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "停止" }));
    expect(screen.getByRole("alertdialog", { name: "停止当前回合？" })).toBeTruthy();
    expect(fetchMock.calls.filter((c) => c.url.endsWith("/stop"))).toHaveLength(0);

    fireEvent.click(screen.getByRole("button", { name: "确认停止" }));
    await waitFor(() => expect(fetchMock.calls.filter((c) => c.url.endsWith("/stop"))).toHaveLength(1));
    await waitFor(() => expect(screen.queryByRole("alertdialog", { name: "停止当前回合？" })).toBeNull());
  });

  it("warns before sending to a historical acp session and sends after confirming", async () => {
    const fetchMock = mockFetch((url, init) => {
      if (url === "/api/sessions/s1/messages" && init?.method === "POST") return { disposition: "started" };
      return undefined;
    });
    renderWithQuery(<Composer sessionId="s1" host="none" origin="acp" />);
    const box = textarea("发送消息，在网页里续接会话…");
    fireEvent.change(box, { target: { value: "继续" } });
    fireEvent.keyDown(box, { key: "Enter" });
    expect(screen.getByText(/这是由 acp 记录的历史会话/)).toBeTruthy();
    expect(fetchMock.calls.filter((c) => c.method === "POST")).toHaveLength(0);

    fireEvent.click(screen.getByRole("button", { name: "仍然发送" }));
    await waitFor(() => expect(fetchMock.calls.filter((c) => c.method === "POST")).toHaveLength(1));
  });

  it("renders run sessions as read-only without input or send controls", () => {
    mockFetch(() => undefined);
    renderWithQuery(<Composer sessionId="s1" host="none" origin="run" />);
    expect(screen.getByText("run 会话只读")).toBeTruthy();
    expect(screen.queryByPlaceholderText("发送消息，在网页里续接会话…")).toBeNull();
    expect(screen.queryByRole("button", { name: "发送" })).toBeNull();
    expect(screen.queryByRole("button", { name: "插话" })).toBeNull();
    expect(screen.queryByRole("button", { name: "停止" })).toBeNull();
  });

  it("delivers to a running chat host and reports the placeholder", async () => {
    const onDelivered = vi.fn();
    const fetchMock = mockFetch((url, init) => {
      if (url === "/api/sessions/s1/messages" && init?.method === "POST") return { queued: true, steered: false, message_id: "mid-1" };
      return undefined;
    });
    renderWithQuery(
      <Composer sessionId="s1" host={{ kind: "chat", pid: 42, deliverable: true, takeoverable: true }} onDelivered={onDelivered} />,
    );
    const box = textarea("发送给运行中的会话");
    fireEvent.change(box, { target: { value: "发给终端" } });
    fireEvent.click(screen.getByRole("button", { name: "发送" }));
    await waitFor(() => expect(onDelivered).toHaveBeenCalledWith("发给终端", "mid-1"));
    expect(box.value).toBe("");
    expect(fetchMock.calls.find((c) => c.method === "POST")?.body).toEqual({ text: "发给终端", mode: "follow_up" });
  });
});

// ---------- 与 SessionPage 的接入 ----------

function sessionInfo(host: SessionHost): SessionInfo {
  return {
    id: "s1",
    short_name: "sg-1",
    title: "网页会话",
    cwd: "/work/demo",
    status: "open",
    origin: "web",
    created_at: "2026-12-14T00:00:00Z",
    updated_at: "2026-12-14T01:00:00Z",
    turns: 0,
    usage: { calls: 0, input_tokens: 0, output_tokens: 0, cache_read_tokens: 0, cache_write_tokens: 0, cost_usd: 0 },
    issue_count: 0,
    host,
  };
}

function renderSessionPage(info: SessionInfo) {
  let stream: ReturnType<typeof sseResponse> | null = null;
  const fetchMock = mockFetch((url, init) => {
    const u = new URL(url, "http://localhost");
    if (u.pathname === "/api/sessions/s1") return info;
    if (u.pathname === "/api/sessions/s1/entries") return { entries: [] };
    if (u.pathname === "/api/sessions/s1/events") return { events: [] };
    if (u.pathname === "/api/sessions/s1/issues") return { issues: [], counts: {}, total: 0 };
    if (u.pathname === "/api/sessions/s1/stream") {
      stream = sseResponse([], { signal: init?.signal ?? undefined });
      return stream.response;
    }
    if (u.pathname === "/api/sessions/s1/messages" && init?.method === "POST") {
      return { queued: true, steered: false, message_id: "d1" };
    }
    return undefined;
  });
  const client = createTestQueryClient();
  render(
    <QueryClientProvider client={client}>
      <SessionPage sessionId="s1" view="conversation" />
    </QueryClientProvider>,
  );
  return { fetchMock, getStream: () => stream };
}

describe("SessionPage chat wiring", () => {
  it("takes the page phase from the stream session State, shows pending cards and restores steer_returned text", async () => {
    const { getStream } = renderSessionPage(sessionInfo({ kind: "web_self", deliverable: false, takeoverable: false, frontend: { phase: "idle" } }));
    expect(await screen.findByText("网页会话")).toBeTruthy();
    await waitFor(() => expect(getStream()).not.toBeNull());
    expect(screen.queryByRole("button", { name: "停止" })).toBeNull();

    act(() => {
      getStream()!.push(sseFrame("session", { state: { phase: "turn" } }));
    });
    expect(await screen.findByRole("button", { name: "停止" })).toBeTruthy();

    act(() => {
      getStream()!.push(sseFrame("session", { state: { phase: "idle" } }));
    });
    await waitFor(() => expect(screen.queryByRole("button", { name: "停止" })).toBeNull());

    act(() => {
      getStream()!.push(sseFrame("notice", { kind: "steer_returned", params: { texts: ["退回的插话"] } }));
    });
    await waitFor(() => expect(textarea("继续对话…").value).toBe("退回的插话"));

    act(() => {
      getStream()!.push(
        sseFrame("pending", {
          qid: "q-1",
          call_id: "c1",
          kind: "tool_approval",
          tool: "shell_exec",
          prompt: "允许执行这个命令？",
          options: [
            { reply: "allow", label: "approval.allow_once", category: "allow_once", default: true },
            { reply: "reject", label: "approval.reject_once", category: "reject_once" },
          ],
        }),
      );
    });
    expect(await screen.findByText("允许执行这个命令？")).toBeTruthy();
    expect(screen.getByRole("group", { name: "shell_exec" })).toBeTruthy();
  });

  it("replaces a delivery placeholder with the landed [来自 web] entry", async () => {
    const { getStream } = renderSessionPage(sessionInfo({ kind: "chat", pid: 42, deliverable: true, takeoverable: true }));
    expect(await screen.findByText("网页会话")).toBeTruthy();
    await waitFor(() => expect(getStream()).not.toBeNull());

    const box = textarea("发送给运行中的会话");
    fireEvent.change(box, { target: { value: "发给终端" } });
    fireEvent.click(screen.getByRole("button", { name: "发送" }));
    expect(await screen.findByText("已送达，等待回合")).toBeTruthy();

    act(() => {
      getStream()!.push(sseFrame("entries", {
        entries: [
          { seq: 5, turn_id: "t1", type: "user", created_at: "2026-12-14T10:00:00Z", content: "[来自 web] 发给终端" },
        ],
      }));
    });
    await waitFor(() => expect(screen.queryByText("已送达，等待回合")).toBeNull());
    expect(await screen.findByText("发给终端")).toBeTruthy();
  });
});
