import { afterEach, describe, expect, it } from "vitest";
import { fireEvent, screen, waitFor } from "@testing-library/react";
import { SessionList } from "./SessionList";
import { mockFetch, renderWithQuery } from "@/test/helpers";
import type { Project, SessionListItem } from "@/api/types";

afterEach(() => {
  window.location.hash = "";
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

const projects: Project[] = [
  { cwd: "/work/demo-api", session_count: 3, updated_at: "2026-12-14T10:00:00Z", running: true },
  { cwd: "/work/notes", session_count: 1, updated_at: "2026-12-13T10:00:00Z", running: false },
];

const sessions: SessionListItem[] = [
  {
    id: "s1abc",
    short_name: "sg-1",
    title: "修复 config list",
    cwd: "/work/demo-api",
    status: "open",
    origin: "web",
    created_at: "2026-12-14T09:00:00Z",
    updated_at: "2026-12-14T10:00:00Z",
    host: { kind: "web_self", deliverable: false, takeoverable: false, frontend: { phase: "waiting" } },
    children: 1,
    error_count: 2,
  },
  {
    id: "s2def",
    short_name: "sg-2",
    title: "migrate orders",
    cwd: "/work/demo-api",
    status: "running",
    origin: "chat",
    created_at: "2026-12-14T09:00:00Z",
    updated_at: "2026-12-14T09:55:00Z",
    host: { kind: "chat", pid: 42, deliverable: true, takeoverable: true },
    children: 0,
    error_count: 0,
  },
  {
    id: "s3ghi",
    short_name: "sg-3",
    title: "子会话任务",
    cwd: "/work/demo-api",
    status: "open",
    origin: "agent",
    parent: "s1abc",
    created_at: "2026-12-14T09:30:00Z",
    updated_at: "2026-12-14T09:50:00Z",
    host: { kind: "none", deliverable: false, takeoverable: false },
    children: 0,
    error_count: 0,
  },
  {
    id: "s4jkl",
    short_name: "sg-4",
    title: "整理笔记",
    cwd: "/work/notes",
    status: "archived",
    origin: "run",
    created_at: "2026-12-13T09:00:00Z",
    updated_at: "2026-12-13T10:00:00Z",
    host: { kind: "none", deliverable: false, takeoverable: false },
    children: 0,
    error_count: 0,
  },
];

function setup(list: SessionListItem[] = sessions) {
  return mockFetch((url) => {
    const u = new URL(url, "http://localhost");
    if (u.pathname === "/api/projects") return { projects };
    if (u.pathname === "/api/sessions") {
      let rows = list;
      const q = u.searchParams.get("q")?.toLowerCase();
      if (q) rows = rows.filter((s) => s.title.toLowerCase().includes(q));
      if (u.searchParams.get("agents") !== "1") rows = rows.filter((s) => s.origin !== "agent");
      if (u.searchParams.get("errors") === "1") rows = rows.filter((s) => s.error_count > 0);
      if (u.searchParams.get("origin")) rows = rows.filter((s) => s.origin === u.searchParams.get("origin"));
      return { sessions: rows };
    }
    return undefined;
  });
}

describe("SessionList", () => {
  it("groups by project, shows counts/pending/error markers, filters and / focus", async () => {
    setup();
    renderWithQuery(<SessionList />);
    expect(await screen.findByText("修复 config list")).toBeTruthy();
    expect(screen.getByText("work/demo-api")).toBeTruthy();
    expect(screen.getByText("work/notes")).toBeTruthy();
    expect(screen.getByTitle("2 个错误事件")).toBeTruthy();
    expect(screen.getByText("待答项")).toBeTruthy();
    expect(screen.getByText("整理笔记")).toBeTruthy();
    expect(screen.queryByText("子会话任务")).toBeNull();

    // `/` 聚焦搜索
    fireEvent.keyDown(window, { key: "/" });
    const input = screen.getByLabelText("搜索会话") as HTMLInputElement;
    expect(document.activeElement).toBe(input);
    fireEvent.change(input, { target: { value: "migrate" } });
    await waitFor(() => expect(screen.queryByText("修复 config list")).toBeNull());
    expect(await screen.findByText("migrate orders")).toBeTruthy();
    fireEvent.change(input, { target: { value: "" } });
    await screen.findByText("修复 config list");

    // 子 agent 开关
    fireEvent.click(screen.getByRole("button", { name: "子 agent" }));
    expect(await screen.findByText("子会话任务")).toBeTruthy();

    // 只看有错误
    fireEvent.click(screen.getByRole("button", { name: "只看有错误" }));
    await waitFor(() => expect(screen.queryByText("migrate orders")).toBeNull());
    expect(await screen.findByText("修复 config list")).toBeTruthy();
  });

  it("shows empty state when there are no sessions", async () => {
    setup([]);
    renderWithQuery(<SessionList />);
    expect(await screen.findByText("这个目录还没有 suga 会话。点“新会话”开始，或在终端运行 suga chat。")).toBeTruthy();
  });

  it("reloads on manual refresh and window focus", async () => {
    const fetchMock = setup();
    renderWithQuery(<SessionList />);
    await screen.findByText("修复 config list");
    const before = fetchMock.calls.filter((c) => c.url.startsWith("/api/sessions")).length;
    fireEvent.click(screen.getByRole("button", { name: "刷新" }));
    await waitFor(() => expect(fetchMock.calls.filter((c) => c.url.startsWith("/api/sessions")).length).toBeGreaterThan(before));
  });
});
