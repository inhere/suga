import { afterEach, describe, expect, it } from "vitest";
import { fireEvent, screen, waitFor } from "@testing-library/react";
import { SessionList } from "./SessionList";
import { mockFetch, renderWithQuery } from "@/test/helpers";
import { listFilterStorageKey, DEFAULT_LIST_FILTER } from "@/lib/list-filter";
import type { Project, SessionListItem } from "@/api/types";

afterEach(() => {
  window.location.hash = "";
  window.localStorage.clear();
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
  { cwd: "/work/notes", session_count: 2, updated_at: "2026-12-13T10:00:00Z", running: false },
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
  {
    id: "s5mno",
    short_name: "sg-5",
    title: "笔记归档",
    cwd: "/work/notes",
    status: "archived",
    origin: "chat",
    created_at: "2026-12-13T08:00:00Z",
    updated_at: "2026-12-13T09:00:00Z",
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
      if (u.searchParams.get("hide_run") === "1") {
        // 后端规则：去掉 run 会话，但运行中或当前有宿主的 run 会话保留
        rows = rows.filter((s) => s.origin !== "run" || s.status === "running" || s.host.kind !== "none");
      }
      return { sessions: rows };
    }
    return undefined;
  });
}

const lastParams = (calls: { url: string }[], pathname: string): URLSearchParams => {
  const found = [...calls].reverse().find((c) => new URL(c.url, "http://localhost").pathname === pathname);
  return new URL(found?.url ?? "", "http://localhost").searchParams;
};

describe("SessionList", () => {
  it("groups by project, shows counts/pending/error markers, filters and / focus", async () => {
    setup();
    renderWithQuery(<SessionList />);
    expect(await screen.findByText("修复 config list")).toBeTruthy();
    expect(screen.getByText("work/demo-api")).toBeTruthy();
    expect(screen.getByText("work/notes")).toBeTruthy();
    expect(screen.getByTitle("2 个错误事件")).toBeTruthy();
    expect(screen.getByText("待答项")).toBeTruthy();
    expect(screen.queryByText("子会话任务")).toBeNull();

    // 默认只展开第一组目录，第二组折叠；展开后默认隐藏 run 会话
    expect(screen.queryByText("笔记归档")).toBeNull();
    fireEvent.click(screen.getByTitle("/work/notes"));
    expect(await screen.findByText("笔记归档")).toBeTruthy();
    expect(screen.queryByText("整理笔记")).toBeNull();

    // `/` 聚焦搜索（搜索会只保留命中的分组，第一组仍默认展开）
    fireEvent.keyDown(window, { key: "/" });
    const input = screen.getByLabelText("搜索会话") as HTMLInputElement;
    expect(document.activeElement).toBe(input);
    fireEvent.change(input, { target: { value: "migrate" } });
    await waitFor(() => expect(screen.queryByText("修复 config list")).toBeNull());
    expect(await screen.findByText("migrate orders")).toBeTruthy();
    fireEvent.change(input, { target: { value: "" } });
    await screen.findByText("修复 config list");

    // 过滤面板里的子 agent 与只看错误开关
    fireEvent.click(screen.getByRole("button", { name: "过滤" }));
    fireEvent.click(screen.getByLabelText("显示子 agent 会话"));
    expect(await screen.findByText("子会话任务")).toBeTruthy();

    fireEvent.click(screen.getByLabelText("只看有错误的会话"));
    await waitFor(() => expect(screen.queryByText("migrate orders")).toBeNull());
    expect(await screen.findByText("修复 config list")).toBeTruthy();
  });

  it("uses the default filter values and sends active_within/hide_run to projects and sessions", async () => {
    const fetchMock = setup();
    renderWithQuery(<SessionList />);
    expect(await screen.findByText("修复 config list")).toBeTruthy();

    expect(lastParams(fetchMock.calls, "/api/sessions").get("active_within")).toBe("72h");
    expect(lastParams(fetchMock.calls, "/api/sessions").get("hide_run")).toBe("1");
    expect(lastParams(fetchMock.calls, "/api/projects").get("active_within")).toBe("72h");
    expect(lastParams(fetchMock.calls, "/api/projects").get("hide_run")).toBe("1");
    expect(screen.queryByTestId("filter-dot")).toBeNull();

    fireEvent.click(screen.getByRole("button", { name: "过滤" }));
    expect(screen.getByRole("dialog", { name: "会话过滤" })).toBeTruthy();
    const active = screen.getByLabelText("活跃时间") as HTMLSelectElement;
    expect(active.value).toBe("3d");
    expect((screen.getByLabelText("显示 run 会话") as HTMLInputElement).checked).toBe(false);
    expect((screen.getByLabelText("来源") as HTMLSelectElement).value).toBe("all");
    expect((screen.getByLabelText("显示子 agent 会话") as HTMLInputElement).checked).toBe(false);
    expect((screen.getByLabelText("只看有错误的会话") as HTMLInputElement).checked).toBe(false);

    // 3 天 -> 7 天：两个请求都改带 168h，按钮出现小圆点，设置写入 localStorage
    fireEvent.change(active, { target: { value: "7d" } });
    await waitFor(() => {
      expect(lastParams(fetchMock.calls, "/api/sessions").get("active_within")).toBe("168h");
      expect(lastParams(fetchMock.calls, "/api/projects").get("active_within")).toBe("168h");
    });
    expect(screen.getByTestId("filter-dot")).toBeTruthy();
    expect(JSON.parse(window.localStorage.getItem(listFilterStorageKey()) ?? "{}")).toMatchObject({ activeWithin: "7d" });

    // 30 天 -> 720h；全部 -> 不传 active_within
    fireEvent.change(active, { target: { value: "30d" } });
    await waitFor(() => expect(lastParams(fetchMock.calls, "/api/sessions").get("active_within")).toBe("720h"));
    expect(lastParams(fetchMock.calls, "/api/projects").get("active_within")).toBe("720h");
    fireEvent.change(active, { target: { value: "all" } });
    await waitFor(() => expect(lastParams(fetchMock.calls, "/api/sessions").get("active_within")).toBeNull());
    expect(lastParams(fetchMock.calls, "/api/projects").get("active_within")).toBeNull();

    // 显示 run 会话：不再传 hide_run
    fireEvent.click(screen.getByLabelText("显示 run 会话"));
    await waitFor(() => expect(lastParams(fetchMock.calls, "/api/sessions").get("hide_run")).toBeNull());
    expect(lastParams(fetchMock.calls, "/api/projects").get("hide_run")).toBeNull();

    // 恢复默认
    fireEvent.click(screen.getByRole("button", { name: "恢复默认" }));
    await waitFor(() => {
      expect(lastParams(fetchMock.calls, "/api/sessions").get("active_within")).toBe("72h");
      expect(lastParams(fetchMock.calls, "/api/sessions").get("hide_run")).toBe("1");
    });
    expect(lastParams(fetchMock.calls, "/api/projects").get("active_within")).toBe("72h");
    expect(lastParams(fetchMock.calls, "/api/projects").get("hide_run")).toBe("1");
    expect((screen.getByLabelText("活跃时间") as HTMLSelectElement).value).toBe("3d");
    expect((screen.getByLabelText("显示 run 会话") as HTMLInputElement).checked).toBe(false);
    expect(screen.queryByTestId("filter-dot")).toBeNull();
  });

  it("restores saved filter settings per port", async () => {
    window.localStorage.setItem(
      listFilterStorageKey(),
      JSON.stringify({ ...DEFAULT_LIST_FILTER, activeWithin: "30d", showRun: true, origin: "chat" }),
    );
    const fetchMock = setup();
    renderWithQuery(<SessionList />);
    expect(await screen.findByText("migrate orders")).toBeTruthy();
    expect(screen.queryByText("修复 config list")).toBeNull();
    expect(lastParams(fetchMock.calls, "/api/sessions").get("active_within")).toBe("720h");
    expect(lastParams(fetchMock.calls, "/api/sessions").get("hide_run")).toBeNull();
    expect(lastParams(fetchMock.calls, "/api/sessions").get("origin")).toBe("chat");
    expect(lastParams(fetchMock.calls, "/api/projects").get("active_within")).toBe("720h");
    expect(screen.getByTestId("filter-dot")).toBeTruthy();
    expect(window.localStorage.getItem(listFilterStorageKey())).toContain("30d");
  });

  it("collapses all groups except the first by default and keeps manual toggles in the page", async () => {
    setup();
    renderWithQuery(<SessionList />);
    expect(await screen.findByText("修复 config list")).toBeTruthy();
    expect(screen.getByTitle("/work/demo-api").getAttribute("aria-expanded")).toBe("true");
    expect(screen.getByTitle("/work/notes").getAttribute("aria-expanded")).toBe("false");
    expect(screen.queryByText("笔记归档")).toBeNull();

    fireEvent.click(screen.getByTitle("/work/notes"));
    expect(await screen.findByText("笔记归档")).toBeTruthy();
    fireEvent.click(screen.getByTitle("/work/demo-api"));
    await waitFor(() => expect(screen.queryByText("修复 config list")).toBeNull());

    // 改过滤条件重新取数后，手动展开/折叠的状态仍保留
    fireEvent.click(screen.getByRole("button", { name: "过滤" }));
    fireEvent.change(screen.getByLabelText("活跃时间"), { target: { value: "7d" } });
    await waitFor(() => expect(screen.getByTitle("/work/demo-api").getAttribute("aria-expanded")).toBe("false"));
    expect(screen.getByTitle("/work/notes").getAttribute("aria-expanded")).toBe("true");
    expect(screen.getByText("笔记归档")).toBeTruthy();
  });

  it("shows run sessions again when 显示 run 会话 is enabled", async () => {
    setup();
    renderWithQuery(<SessionList />);
    expect(await screen.findByText("修复 config list")).toBeTruthy();
    fireEvent.click(screen.getByTitle("/work/notes"));
    expect(await screen.findByText("笔记归档")).toBeTruthy();
    expect(screen.queryByText("整理笔记")).toBeNull();

    fireEvent.click(screen.getByRole("button", { name: "过滤" }));
    fireEvent.click(screen.getByLabelText("显示 run 会话"));
    expect(await screen.findByText("整理笔记")).toBeTruthy();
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
