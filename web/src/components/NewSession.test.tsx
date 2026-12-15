import { describe, expect, it, vi } from "vitest";
import { fireEvent, screen, waitFor } from "@testing-library/react";
import { NewSession } from "./NewSession";
import { mockFetch, renderWithQuery } from "@/test/helpers";

function setup(createResult: { id: string } = { id: "n1" }) {
  return mockFetch((url, init) => {
    const u = new URL(url, "http://localhost");
    if (u.pathname === "/api/info") {
      return {
        version: "v0.69.0",
        suga_home: "~/.suga",
        start_dir: "/work/demo",
        lang: "zh",
        models: ["sonnet-5", "haiku-5"],
        default_model: "sonnet-5",
        approvals: ["normal", "strict"],
      };
    }
    if (u.pathname === "/api/projects") {
      return {
        projects: [
          { cwd: "/work/demo", session_count: 1, updated_at: "2026-12-14T10:00:00Z", running: false },
          { cwd: "/work/notes", session_count: 2, updated_at: "2026-12-13T10:00:00Z", running: false },
        ],
      };
    }
    if (u.pathname === "/api/sessions" && init?.method === "POST") return createResult;
    return undefined;
  });
}

describe("NewSession", () => {
  it("fills cwd/model/approval from the dialog and posts the first message", async () => {
    const fetchMock = setup();
    const onClose = vi.fn();
    const onCreated = vi.fn();
    renderWithQuery(<NewSession open onClose={onClose} defaultCwd="/work/demo" onCreated={onCreated} />);

    await screen.findByRole("option", { name: "haiku-5" });
    const cwd = screen.getByLabelText("目录") as HTMLInputElement;
    expect(cwd.value).toBe("/work/demo");
    expect((screen.getByLabelText("模型") as HTMLSelectElement).options[0].text).toBe("配置默认（sonnet-5）");
    expect((screen.getByLabelText("审批档位") as HTMLSelectElement).options.length).toBe(3);

    fireEvent.change(screen.getByLabelText("模型"), { target: { value: "haiku-5" } });
    fireEvent.change(screen.getByLabelText("审批档位"), { target: { value: "strict" } });
    fireEvent.change(screen.getByLabelText("第一条消息"), { target: { value: "开始吧" } });
    fireEvent.click(screen.getByRole("button", { name: "开始会话" }));

    await waitFor(() => expect(onCreated).toHaveBeenCalledWith("n1"));
    expect(onClose).toHaveBeenCalled();
    const post = fetchMock.calls.find((c) => c.method === "POST");
    expect(post?.url).toBe("/api/sessions");
    expect(post?.body).toEqual({ cwd: "/work/demo", model: "haiku-5", approval: "strict", text: "开始吧" });
  });

  it("defaults to the configured model/approval, lets a known project be picked and omits empty optionals", async () => {
    const fetchMock = setup({ id: "n2" });
    const onCreated = vi.fn();
    renderWithQuery(<NewSession open onClose={() => {}} onCreated={onCreated} />);

    await screen.findByRole("option", { name: "haiku-5" });
    const cwd = screen.getByLabelText("目录") as HTMLInputElement;
    await waitFor(() => expect(cwd.value).toBe("/work/demo"));
    fireEvent.click(screen.getByRole("button", { name: "work/notes" }));
    expect(cwd.value).toBe("/work/notes");
    fireEvent.change(screen.getByLabelText("第一条消息"), { target: { value: "第一条" } });
    fireEvent.click(screen.getByRole("button", { name: "开始会话" }));

    await waitFor(() => expect(onCreated).toHaveBeenCalledWith("n2"));
    const post = fetchMock.calls.find((c) => c.method === "POST");
    expect(post?.body).toEqual({ cwd: "/work/notes", text: "第一条" });
  });

  it("validates that the first message is not empty", async () => {
    const fetchMock = setup();
    renderWithQuery(<NewSession open onClose={() => {}} defaultCwd="/work/demo" />);
    await screen.findByRole("option", { name: "haiku-5" });
    fireEvent.click(screen.getByRole("button", { name: "开始会话" }));
    expect(await screen.findByText("请输入第一条消息")).toBeTruthy();
    expect(fetchMock.calls.filter((c) => c.method === "POST")).toHaveLength(0);
  });
});
