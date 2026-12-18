import { afterEach, describe, expect, it } from "vitest";
import { fireEvent, screen, waitFor } from "@testing-library/react";
import { Inspector } from "./Inspector";
import { renderWithQuery, routeFetch } from "@/test/helpers";
import { getUiState, resetUi } from "@/layout/ui-store";
import { api } from "@/test/contract";
import type { EventDetail, TraceViewEvent } from "@/api/types";

afterEach(() => resetUi());

// 事件详情接口的 Go fixture 覆盖 event 6；其它事件由 Go trace fixture 的事件字段
// 派生同样的接口形状，这样旧 trace 检查里的全部事件仍走新的检查器路径。
function eventDetailOf(ev: TraceViewEvent, all: TraceViewEvent[]): EventDetail {
  let launcherId: number | undefined;
  if (ev.kind === "task") {
    for (const e of all) {
      const tid = (e.attrs ?? {}).task_id;
      if (typeof tid === "string" && tid === ev.name) launcherId = e.id;
    }
  }
  let taskEventId: number | undefined;
  const taskId = typeof ev.attrs?.task_id === "string" ? ev.attrs.task_id : "";
  if (taskId) {
    const task = all.find((e) => e.kind === "task" && e.name === taskId);
    if (task) taskEventId = task.id;
  }
  return {
    id: ev.id,
    turn_id: ev.turn_id,
    kind: ev.kind,
    name: ev.name,
    status: ev.status,
    started_at: ev.start,
    duration_ms: ev.duration_ms,
    ttft_ms: ev.ttft_ms,
    input_tokens: ev.input_tokens,
    output_tokens: ev.output_tokens,
    cache_read_tokens: ev.cache_read_tokens,
    cache_write_tokens: ev.cache_write_tokens,
    error: ev.error,
    attrs: ev.attrs,
    entries: ev.entries,
    launcher_id: launcherId,
    task_event_id: taskEventId,
  };
}

function setup() {
  const session = "/api/sessions/s-main-0001";
  return routeFetch({
    [`${session}/entries/*`]: (url) => {
      const seq = Number(url.split("?")[0].split("/").pop());
      if (seq === api.entry_detail.seq) return api.entry_detail;
      return api.entries.entries.find((e) => e.seq === seq) ?? api.entry_detail;
    },
    [`${session}/events/*`]: (url) => {
      const id = Number(url.split("?")[0].split("/").pop());
      if (id === api.event_detail.id) return api.event_detail;
      const ev = api.trace.events.find((e) => e.id === id);
      return ev ? eventDetailOf(ev, api.trace.events) : undefined;
    },
    [`${session}/entries/${api.entry_body.seq}/body`]: () => api.entry_body,
  });
}

describe("Inspector contract (Go fixture)", () => {
  it("renders every Go trace event detail without [object ...] and never requests the full trace", async () => {
    const fetchMock = setup();
    for (const ev of api.trace.events) {
      const { unmount } = renderWithQuery(
        <Inspector sessionId="s-main-0001" selection={{ sessionId: "s-main-0001", kind: "event", id: String(ev.id) }} onClose={() => {}} />,
      );
      await screen.findAllByText(ev.kind);
      expect(document.body.textContent).not.toContain("[object");
      unmount();
    }
    expect(fetchMock.calls.some((c) => c.url.includes("/trace"))).toBe(false);
  });

  it("renders the real Go event detail fixture with its attrs and task link", async () => {
    setup();
    const { unmount } = renderWithQuery(
      <Inspector sessionId="s-main-0001" selection={{ sessionId: "s-main-0001", kind: "event", id: String(api.event_detail.id) }} onClose={() => {}} />,
    );
    expect(await screen.findByText(/"task_id": "t1"/)).toBeTruthy();
    expect(screen.getByRole("link", { name: "跳到后台任务" })).toBeTruthy();
    unmount();
  });

  it("preserves task/watch/agent attributes for the old trace checks", async () => {
    setup();
    // Watch task t2: runs/changes/kind are in the event attrs.
    const { unmount } = renderWithQuery(
      <Inspector sessionId="s-main-0001" selection={{ sessionId: "s-main-0001", kind: "event", id: "10" }} onClose={() => {}} />,
    );
    expect(await screen.findByText(/"runs": 5/)).toBeTruthy();
    expect(screen.getByText(/"changes": 2/)).toBeTruthy();
    expect(screen.getByText(/"kind": "watch"/)).toBeTruthy();
    unmount();

    // Starting shell_exec keeps its task_id (old check: the launcher links to the task).
    const shell = renderWithQuery(
      <Inspector sessionId="s-main-0001" selection={{ sessionId: "s-main-0001", kind: "event", id: "6" }} onClose={() => {}} />,
    );
    expect(await screen.findByText(/"task_id": "t1"/)).toBeTruthy();
    expect(screen.getByText(/"approval_wait_ms": 4100/)).toBeTruthy();
    shell.unmount();

    // The watch's shell_exec keeps task_id t2 (old check: links to the watch as a watch).
    const watchShell = renderWithQuery(
      <Inspector sessionId="s-main-0001" selection={{ sessionId: "s-main-0001", kind: "event", id: "17" }} onClose={() => {}} />,
    );
    expect(await screen.findByText(/"task_id": "t2"/)).toBeTruthy();
    expect(screen.getByText(/"arg": "command=go vet/)).toBeTruthy();
    watchShell.unmount();

    const agentTask = renderWithQuery(
      <Inspector sessionId="s-main-0001" selection={{ sessionId: "s-main-0001", kind: "event", id: "12" }} onClose={() => {}} />,
    );
    expect(await screen.findByText(/"steps": 7/)).toBeTruthy();
    expect(screen.getByText(/"arg": "agent: survey the deps"/)).toBeTruthy();
    agentTask.unmount();
  });

  it("shows sub-agent steps/tokens/stop and links to the child session (old detail check)", async () => {
    setup();
    const { container } = renderWithQuery(
      <Inspector sessionId="s-main-0001" selection={{ sessionId: "s-main-0001", kind: "event", id: "7" }} onClose={() => {}} />,
    );
    expect(await screen.findByText(/"steps": 12/)).toBeTruthy();
    expect(screen.getByText(/"input_tokens": 85000/)).toBeTruthy();
    expect(screen.getByText(/"output_tokens": 3000/)).toBeTruthy();
    expect(screen.getByText(/"stop": "final"/)).toBeTruthy();
    expect(screen.getByText("子会话")).toBeTruthy();
    const link = container.querySelector('a[href="#/s/sess_child1/conversation"]');
    expect(link).toBeTruthy();
  });

  it("jumps between a background task and its launching call in both directions", async () => {
    setup();
    // [事件 id, 链接文案, 点击后选中的事件 id]；没有对应关系的事件不显示链接。
    const cases: [string, string | null, string | null][] = [
      ["9", "跳到启动它的调用", "6"], // task t1 <- shell_exec 6
      ["6", "跳到后台任务", "9"],
      ["10", "跳到启动它的调用", "17"], // watch t2 <- shell_exec 17
      ["17", "跳到后台任务", "10"],
      ["12", "跳到启动它的调用", "8"], // 后台子 agent t4 <- agent 8
      ["8", "跳到后台任务", "12"],
      ["11", null, null], // Stop hook 任务没有启动行
      ["16", null, null], // 普通 shell_exec 不启动后台任务
    ];
    for (const [id, label, target] of cases) {
      resetUi();
      const { unmount } = renderWithQuery(
        <Inspector sessionId="s-main-0001" selection={{ sessionId: "s-main-0001", kind: "event", id }} onClose={() => {}} />,
      );
      await waitFor(() => expect(screen.getByText("属性")).toBeTruthy());
      if (label) {
        const link = screen.getByRole("link", { name: label });
        fireEvent.click(link);
        expect(getUiState().selected).toEqual({ sessionId: "s-main-0001", kind: "event", id: target });
      } else {
        expect(screen.queryByRole("link", { name: "跳到启动它的调用" })).toBeNull();
        expect(screen.queryByRole("link", { name: "跳到后台任务" })).toBeNull();
      }
      unmount();
    }
  });

  it("loads the inspector entry preview and the full body from the Go fixtures", async () => {
    const fetchMock = setup();
    const seq = String(api.entry_body.seq);
    renderWithQuery(<Inspector sessionId="s-main-0001" selection={{ sessionId: "s-main-0001", kind: "entry", id: seq }} onClose={() => {}} />);
    expect(await screen.findByRole("tab", { name: "参数" })).toBeTruthy();
    expect(fetchMock.calls.some((c) => c.url === `/api/sessions/s-main-0001/entries/${seq}`)).toBe(true);
    expect(fetchMock.calls.some((c) => c.url.includes("/trace"))).toBe(false);
    fireEvent.click(screen.getByRole("tab", { name: "结果" }));
    expect((await screen.findAllByText(/boom line/)).length).toBeGreaterThan(0);
    expect(document.body.textContent).not.toContain("[object");
    expect(fetchMock.calls.some((c) => c.url === `/api/sessions/s-main-0001/entries/${seq}/body`)).toBe(true);
  });
});
