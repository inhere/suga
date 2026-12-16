import { describe, expect, it } from "vitest";
import { fireEvent, screen } from "@testing-library/react";
import { Inspector } from "./Inspector";
import { renderWithQuery, routeFetch } from "@/test/helpers";
import { api } from "@/test/contract";

function setup() {
  return routeFetch({
    "/api/sessions/s-main-0001/trace": () => api.trace,
    [`/api/sessions/s-main-0001/entries/${api.entry_body.seq}/body`]: () => api.entry_body,
  });
}

describe("Inspector contract (Go fixture)", () => {
  it("renders every Go trace event detail without [object ...]", async () => {
    setup();
    for (const ev of api.trace.events) {
      const { unmount } = renderWithQuery(
        <Inspector sessionId="s-main-0001" selection={{ sessionId: "s-main-0001", kind: "event", id: String(ev.id) }} onClose={() => {}} />,
      );
      await screen.findAllByText(ev.kind);
      expect(document.body.textContent).not.toContain("[object");
      unmount();
    }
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

  it("loads the full entry body from the Go body fixture", async () => {
    setup();
    const seq = String(api.entry_body.seq);
    renderWithQuery(<Inspector sessionId="s-main-0001" selection={{ sessionId: "s-main-0001", kind: "entry", id: seq }} onClose={() => {}} />);
    expect(await screen.findByRole("tab", { name: "参数" })).toBeTruthy();
    fireEvent.click(screen.getByRole("tab", { name: "结果" }));
    expect((await screen.findAllByText(/boom line/)).length).toBeGreaterThan(0);
    expect(document.body.textContent).not.toContain("[object");
  });
});
