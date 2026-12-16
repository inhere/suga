import { describe, expect, it, vi } from "vitest";
import { fireEvent, screen, waitFor } from "@testing-library/react";
import { normalizeSendResponse } from "@/api/chat";
import type { PendingItem } from "@/api/types";
import { NewSession } from "@/components/NewSession";
import { PendingCards } from "@/components/PendingCards";
import { renderWithQuery, routeFetch } from "@/test/helpers";
import { api, chat, frameOf } from "@/test/contract";

describe("chat fixture contract", () => {
  it("normalizes every Go chat response fixture through normalizeSendResponse", () => {
    expect(normalizeSendResponse(chat.message_started, "web_self")).toMatchObject({ disposition: "started", delivered: false });
    expect(normalizeSendResponse(chat.message_queued, "web_self")).toMatchObject({ disposition: "queued", delivered: false });
    expect(normalizeSendResponse(chat.message_steered, "web_self")).toMatchObject({
      disposition: "steered",
      messageId: chat.message_steered.message_id,
      delivered: false,
    });
    expect(normalizeSendResponse(chat.message_returned, "web_self")).toMatchObject({
      disposition: "returned",
      queueFull: true,
      delivered: false,
    });
    expect(normalizeSendResponse(chat.deliver_queued, "chat")).toMatchObject({ disposition: "queued", delivered: true });
    expect(normalizeSendResponse(chat.deliver_steered, "web_other")).toMatchObject({ disposition: "steered", delivered: true });
  });

  it("creates a session from the Go info/projects/create fixtures through NewSession", async () => {
    const onCreated = vi.fn();
    const fetchMock = routeFetch({
      "/api/info": () => api.info,
      "/api/projects": () => api.projects,
      "/api/sessions": (url, init) => {
        if (url === "/api/sessions" && init?.method === "POST") return chat.create_session;
        return undefined;
      },
    });
    renderWithQuery(<NewSession open onClose={() => {}} defaultCwd={api.session.cwd} onCreated={onCreated} />);
    expect(await screen.findByText("新会话")).toBeTruthy();
    await waitFor(() => expect((screen.getByLabelText("模型") as HTMLSelectElement).options.length).toBeGreaterThan(1));
    const modelSelect = screen.getByLabelText("模型") as HTMLSelectElement;
    expect(Array.from(modelSelect.options).map((o) => o.value)).toContain("gpt-x");
    const approvalSelect = screen.getByLabelText("审批档位") as HTMLSelectElement;
    expect(Array.from(approvalSelect.options).map((o) => o.value)).toContain("auto");
    fireEvent.change(screen.getByLabelText("第一条消息"), { target: { value: "hello" } });
    fireEvent.click(screen.getByRole("button", { name: "开始会话" }));
    await waitFor(() => expect(onCreated).toHaveBeenCalledWith(chat.create_session.id));
    const post = fetchMock.calls.find((c) => c.method === "POST" && c.url === "/api/sessions");
    expect(post?.body).toMatchObject({ cwd: api.session.cwd, text: "hello" });
  });

  it("answers a pending card with the Go answer_pending response", async () => {
    const open = frameOf("pending").data as {
      qid: string;
      state: "open";
      call_id?: string;
      kind: "tool_approval";
      tool?: string;
      details?: string[];
      source?: string;
      prompt: string;
      options: { reply: string; label: string; category: string; default?: boolean }[];
    };
    const fetchMock = routeFetch({
      [`/api/sessions/s-main-0001/pending/${open.qid}`]: (url, init) => {
        if (init?.method === "POST") return chat.answer_pending;
        return undefined;
      },
    });
    renderWithQuery(<PendingCards sessionId="s-main-0001" items={[open as unknown as PendingItem]} />);
    fireEvent.click(screen.getByRole("button", { name: "允许一次" }));
    await waitFor(() => expect(fetchMock.calls.filter((c) => c.method === "POST")).toHaveLength(1));
    expect(fetchMock.calls[0].body).toEqual({ reply: "allow_once" });
    await waitFor(() => expect(screen.queryByRole("group", { name: "shell_exec" })).toBeNull());
  });
});
