import { afterEach, describe, expect, it } from "vitest";
import { fireEvent, screen, waitFor } from "@testing-library/react";
import { Timeline } from "./Timeline";
import { getUiState, resetUi } from "@/layout/ui-store";
import { renderWithQuery, routeFetch } from "@/test/helpers";
import { api } from "@/test/contract";

afterEach(() => resetUi());

function setup(ev?: string) {
  const fetchMock = routeFetch({
    "/api/sessions/s-main-0001/timeline": () => api.timeline,
    "/api/sessions/sess_child1/timeline": () => api.empty_timeline,
  });
  renderWithQuery(<Timeline sessionId="s-main-0001" ev={ev} />);
  return fetchMock;
}

describe("Timeline contract (Go fixture)", () => {
  it("renders summary, task/watch/hook/agent rows and their attributes without [object ...]", async () => {
    setup();
    expect(await screen.findByText("t1")).toBeTruthy();
    const list = screen.getByRole("list", { name: "时间线" });
    expect(list.textContent).not.toContain("[object");

    // Summary from TraceTimelineSummarize/Go fixture.
    const summaryValue = (label: string) => {
      const el = screen.getAllByText(label).find((x) => x.parentElement?.className.includes("min-w-24"));
      expect(el).toBeTruthy();
      return el!.nextElementSibling?.textContent ?? "";
    };
    expect(summaryValue("回合")).toBe("2");
    expect(summaryValue("模型调用")).toBe("3");
    expect(summaryValue("工具调用")).toBe("6");
    expect(summaryValue("审批等待")).toBe("4.1s");
    expect(summaryValue("模型错误 / 重试")).toBe("1 / 1");
    expect(summaryValue("最慢的工具")).toBe("shell_exec 3.8s");
    expect(summaryValue("总费用")).toBe("$1.00");

    // Old traceweb check: a background task row named by its task id (with kind 后台任务).
    const taskRow = screen.getByRole("listitem", { name: /后台任务 t1/ });
    expect(taskRow.textContent).toContain("1.2s");
    // Old check: task row sits at the task start, before the later wait row.
    const items: Element[] = Array.from(list.querySelectorAll("li"));
    const waitRow = items.find((li) => li.textContent?.includes("审批 4.1s"));
    expect(waitRow).toBeTruthy();
    expect(items.indexOf(taskRow)).toBeLessThan(items.indexOf(waitRow!));

    // Watch / Stop hook / sub-agent rows are present with their kind labels.
    expect(screen.getByRole("listitem", { name: /后台任务 t2/ })).toBeTruthy();
    expect(screen.getByRole("listitem", { name: /后台任务 t3/ })).toBeTruthy();
    expect(screen.getAllByRole("listitem", { name: /子 agent agent/ })).toHaveLength(2);
    expect(screen.getByRole("listitem", { name: /子 agent t4/ })).toBeTruthy();

    // Old checks about watch summaries / sub-agent descriptions / stop hook summary:
    // search matches the Go row attrs (arg etc.).
    const search = screen.getByLabelText("搜索时间线");
    for (const [needle, rowText] of [
      ["go vet", "t2"],
      ["Stop hook", "t3"],
      ["find the callers", "agent"],
      ["survey the deps", "t4"],
    ] as const) {
      fireEvent.change(search, { target: { value: needle } });
      expect(screen.getByText(rowText)).toBeTruthy();
    }
  });

  it("filters by type, errors, retries, slow calls, wait and search", async () => {
    setup();
    await screen.findByText("t1");

    fireEvent.click(screen.getByRole("button", { name: "只看错误" }));
    expect(screen.getByText("gpt-x")).toBeTruthy();
    expect(screen.queryByText("t1")).toBeNull();

    fireEvent.click(screen.getByRole("button", { name: "只看错误" }));
    fireEvent.click(screen.getByRole("button", { name: "只看重试" }));
    expect(screen.getByText("gpt-x")).toBeTruthy();
    expect(screen.queryByText("t1")).toBeNull();

    fireEvent.click(screen.getByRole("button", { name: "只看重试" }));
    fireEvent.click(screen.getByRole("button", { name: "只看慢调用（≥2s）" }));
    expect(screen.getByText("t2")).toBeTruthy();
    expect(screen.queryByText("t1")).toBeNull();

    fireEvent.click(screen.getByRole("button", { name: "只看慢调用（≥2s）" }));
    fireEvent.click(screen.getByRole("button", { name: "只看等待" }));
    expect(screen.getByText("shell_exec")).toBeTruthy();
    expect(screen.queryByText("t1")).toBeNull();

    fireEvent.click(screen.getByRole("button", { name: "只看等待" }));
    fireEvent.change(screen.getByLabelText("搜索时间线"), { target: { value: "survey the deps" } });
    expect(screen.getByText("t4")).toBeTruthy();
    expect(screen.queryByText("t1")).toBeNull();

    fireEvent.change(screen.getByLabelText("搜索时间线"), { target: { value: "" } });
    fireEvent.click(screen.getByRole("button", { name: "工具" }));
    expect(screen.getAllByText("shell_exec")).toHaveLength(3);
    expect(screen.queryByText("t1")).toBeNull();
  });

  it("expands a sub-agent row and loads its child timeline", async () => {
    const fetchMock = setup();
    await screen.findByText("t1");
    fireEvent.click(screen.getByRole("button", { name: "展开子 agent 事件" }));
    await waitFor(() =>
      expect(fetchMock.calls.some((c) => c.url.startsWith("/api/sessions/sess_child1/timeline"))).toBe(true),
    );
    expect(screen.getByRole("button", { name: "收起子 agent 事件" })).toBeTruthy();
  });

  it("selects the event from ?ev= and opens the inspector selection", async () => {
    setup("4");
    await screen.findByText("t1");
    await waitFor(() => expect(getUiState().selected).toEqual({ sessionId: "s-main-0001", kind: "event", id: "4" }));
  });

  it("links background tasks and their launching calls in both directions", async () => {
    setup();
    await screen.findByText("t1");
    const hrefsOf = (name: string) =>
      screen
        .getAllByRole("link", { name })
        .map((a) => a.getAttribute("href"))
        .sort();
    // 任务行 -> 启动它的调用：t1->6, t2(watch)->17, t4(agent task)->8；Stop hook t3 没有启动行。
    expect(hrefsOf("跳到启动它的调用")).toEqual([
      "#/s/s-main-0001/timeline?ev=17",
      "#/s/s-main-0001/timeline?ev=6",
      "#/s/s-main-0001/timeline?ev=8",
    ]);
    // 启动行 -> 后台任务：shell_exec 6->t1(9), shell_exec 17->t2(10), agent 8->t4(12)。
    expect(hrefsOf("跳到后台任务")).toEqual([
      "#/s/s-main-0001/timeline?ev=10",
      "#/s/s-main-0001/timeline?ev=12",
      "#/s/s-main-0001/timeline?ev=9",
    ]);

    const launcherLink = screen.getAllByRole("link", { name: "跳到启动它的调用" }).find((a) => a.getAttribute("href")?.endsWith("ev=17"));
    expect(launcherLink).toBeTruthy();
    fireEvent.click(launcherLink!);
    expect(getUiState().selected).toEqual({ sessionId: "s-main-0001", kind: "event", id: "17" });

    const taskLink = screen.getAllByRole("link", { name: "跳到后台任务" }).find((a) => a.getAttribute("href")?.endsWith("ev=9"));
    expect(taskLink).toBeTruthy();
    fireEvent.click(taskLink!);
    expect(getUiState().selected).toEqual({ sessionId: "s-main-0001", kind: "event", id: "9" });
  });

  it("renders the empty fixture with the empty-filter state and no [object ...]", async () => {
    routeFetch({ "/api/sessions/s-empty-0001/timeline": () => api.empty_timeline });
    renderWithQuery(<Timeline sessionId="s-empty-0001" />);
    expect(await screen.findByText("没有符合筛选的事件。")).toBeTruthy();
    expect(document.body.textContent).not.toContain("[object");
  });
});
