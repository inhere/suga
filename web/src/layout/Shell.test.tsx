import { afterEach, describe, expect, it, vi } from "vitest";
import { act, fireEvent, screen } from "@testing-library/react";
import { Shell } from "./Shell";
import { routeFetch, renderWithQuery } from "@/test/helpers";
import { resetUi, setUi } from "@/layout/ui-store";

// 仅替换 Outlet：Shell 的布局逻辑不依赖真实路由，断点用 jsdom 的 innerWidth 控制。
vi.mock("@tanstack/react-router", () => ({
  Outlet: () => <div>OUTLET</div>,
}));

function setWidth(w: number) {
  Object.defineProperty(window, "innerWidth", { writable: true, configurable: true, value: w });
  fireEvent(window, new Event("resize"));
}

function setHash(h: string) {
  window.location.hash = h;
  window.dispatchEvent(new HashChangeEvent("hashchange"));
}

afterEach(() => {
  resetUi();
  window.location.hash = "";
});

describe("Shell layout breakpoints", () => {
  it("desktop shows sidebar and main; tablet hides sidebar and shows drawer; mobile single column", async () => {
    routeFetch({
      "/api/projects": () => ({ projects: [] }),
      "/api/sessions": () => ({ sessions: [] }),
    });
    Object.defineProperty(window, "innerWidth", { writable: true, configurable: true, value: 1400 });
    window.location.hash = "#/s/s1/conversation";
    renderWithQuery(<Shell />);

    // 桌面三栏：左栏 + 主内容
    expect(screen.getByRole("navigation", { name: "会话浏览器" })).toBeTruthy();
    expect(screen.getByText("OUTLET")).toBeTruthy();

    // 中等宽度：左栏隐藏，打开抽屉后显示
    act(() => setWidth(900));
    expect(screen.queryByRole("navigation", { name: "会话浏览器" })).toBeNull();
    expect(screen.getByText("OUTLET")).toBeTruthy();
    act(() => setUi({ drawerOpen: true }));
    expect(screen.getByRole("navigation", { name: "会话浏览器" })).toBeTruthy();

    // 手机：会话详情页只显示详情；首页只显示列表
    act(() => {
      setUi({ drawerOpen: false });
      setWidth(500);
    });
    expect(screen.getByText("OUTLET")).toBeTruthy();
    expect(screen.queryByRole("navigation", { name: "会话浏览器" })).toBeNull();
    act(() => setHash("#/"));
    expect(screen.getByRole("navigation", { name: "会话浏览器" })).toBeTruthy();
    expect(screen.queryByText("OUTLET")).toBeNull();
  });

  it("Escape closes the inspector selection", async () => {
    routeFetch({
      "/api/projects": () => ({ projects: [] }),
      "/api/sessions": () => ({ sessions: [] }),
      "/api/sessions/s1/trace": () => ({ session: {}, events: [], entries: [], analysis: {} }),
    });
    setWidth(1400);
    window.location.hash = "#/s/s1/conversation";
    renderWithQuery(<Shell />);
    act(() => setUi({ selected: { sessionId: "s1", kind: "event", id: "5" } }));
    expect(screen.getByLabelText("检查器")).toBeTruthy();
    fireEvent.keyDown(window, { key: "Escape" });
    expect(screen.queryByLabelText("检查器")).toBeNull();
  });
});
