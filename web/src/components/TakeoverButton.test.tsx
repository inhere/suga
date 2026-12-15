import { describe, expect, it, vi } from "vitest";
import { fireEvent, screen, waitFor } from "@testing-library/react";
import { TakeoverButton } from "./TakeoverButton";
import { mockFetch, renderWithQuery } from "@/test/helpers";
import type { HostField } from "@/api/types";

function apiError(status: number, code: string, message = code): Response {
  return new Response(JSON.stringify({ error: { code, message } }), {
    status,
    headers: { "Content-Type": "application/json" },
  });
}

describe("TakeoverButton", () => {
  it("is hidden for acp/web_self/none and busy chat hosts, shown for idle chat and web_other", () => {
    const cases: { host: HostField; shown: boolean }[] = [
      { host: { kind: "acp", pid: 3, deliverable: true, takeoverable: true }, shown: false },
      { host: { kind: "web_self", deliverable: false, takeoverable: false }, shown: false },
      { host: "none", shown: false },
      { host: { kind: "chat", pid: 1, deliverable: true, takeoverable: false }, shown: false },
      { host: { kind: "chat", pid: 1, deliverable: true, takeoverable: true }, shown: true },
      { host: { kind: "web_other", pid: 2, deliverable: true, takeoverable: true }, shown: true },
    ];
    for (const c of cases) {
      const { unmount } = renderWithQuery(<TakeoverButton sessionId="s1" host={c.host} />);
      const btn = screen.queryByRole("button", { name: "接到网页" });
      expect(!!btn).toBe(c.shown);
      unmount();
    }
  });

  it("confirms before POSTing takeover and calls onDone on success", async () => {
    const fetchMock = mockFetch((url, init) => {
      if (url === "/api/sessions/s1/takeover" && init?.method === "POST") return { host: { kind: "web_self" } };
      return undefined;
    });
    const onDone = vi.fn();
    renderWithQuery(<TakeoverButton sessionId="s1" host={{ kind: "chat", pid: 42, deliverable: true, takeoverable: true }} onDone={onDone} />);

    fireEvent.click(screen.getByRole("button", { name: "接到网页" }));
    expect(screen.getByRole("button", { name: "确认接到网页" })).toBeTruthy();
    expect(fetchMock.calls.filter((c) => c.method === "POST")).toHaveLength(0);

    fireEvent.click(screen.getByRole("button", { name: "确认接到网页" }));
    await waitFor(() => expect(onDone).toHaveBeenCalled());
    expect(fetchMock.calls.filter((c) => c.url === "/api/sessions/s1/takeover")).toHaveLength(1);
  });

  it("shows the takeover_busy hint when the terminal is running a turn", async () => {
    mockFetch((url, init) => {
      if (url === "/api/sessions/s1/takeover" && init?.method === "POST") return apiError(409, "takeover_busy", "terminal busy");
      return undefined;
    });
    renderWithQuery(<TakeoverButton sessionId="s1" host={{ kind: "chat", pid: 42, deliverable: true, takeoverable: true }} />);
    fireEvent.click(screen.getByRole("button", { name: "接到网页" }));
    fireEvent.click(screen.getByRole("button", { name: "确认接到网页" }));
    expect(await screen.findByText("终端正在运行回合，结束后再接")).toBeTruthy();
  });
});
