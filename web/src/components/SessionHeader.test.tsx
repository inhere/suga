import { afterEach, describe, expect, it, vi } from "vitest";
import { act, render, screen } from "@testing-library/react";
import { IssueBadge, SessionHeader } from "./SessionHeader";
import { resetUi } from "@/layout/ui-store";
import type { SessionInfo } from "@/api/types";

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

describe("IssueBadge", () => {
  it("updates with new issues and flashes once", async () => {
    vi.useRealTimers();
    const { rerender } = render(<IssueBadge sessionId="s1" total={1} />);
    const badge = screen.getByLabelText("问题 1");
    expect(badge.className).not.toContain("flash");

    rerender(<IssueBadge sessionId="s1" total={2} />);
    const updated = screen.getByLabelText("问题 2");
    expect(updated.className).toContain("flash");
    expect(updated.getAttribute("data-flash")).toBe("true");

    // 同一总数再渲染不再闪
    await act(async () => {
      await new Promise((r) => setTimeout(r, 1050));
    });
    expect(screen.getByLabelText("问题 2").className).not.toContain("flash");
    rerender(<IssueBadge sessionId="s1" total={2} />);
    expect(screen.getByLabelText("问题 2").className).not.toContain("flash");
  });

  it("does not flash when prefers-reduced-motion is set", () => {
    window.matchMedia = ((query: string) => ({
      matches: query.includes("prefers-reduced-motion"),
      media: query,
      onchange: null,
      addListener: () => {},
      removeListener: () => {},
      addEventListener: () => {},
      removeEventListener: () => {},
      dispatchEvent: () => false,
    })) as unknown as typeof window.matchMedia;
    const { rerender } = render(<IssueBadge sessionId="s1" total={0} />);
    rerender(<IssueBadge sessionId="s1" total={1} />);
    const badge = screen.getByLabelText("问题 1");
    expect(badge.className).not.toContain("flash");
  });
});

describe("SessionHeader", () => {
  const base: SessionInfo = {
    id: "s1",
    short_name: "sg-1",
    title: "修复 config list",
    cwd: "/work/demo",
    status: "open",
    created_at: "2026-12-14T00:00:00Z",
    updated_at: "2026-12-14T01:00:00Z",
    turns: 3,
    model: "sonnet-5",
    usage: {
      calls: 2,
      input_tokens: 1200,
      output_tokens: 300,
      cache_read_tokens: 0,
      cache_write_tokens: 0,
      cost_usd: 0.012,
    },
    issue_count: 2,
    host: { kind: "web_self", deliverable: false, takeoverable: false, frontend: { phase: "turn" } },
    parent: "p0",
  };

  it("renders host, phase, stats, views, parent link and issue badge", () => {
    render(<SessionHeader session={base} view="conversation" issuesTotal={2} host={base.host} state={{ phase: "turn" }} bp="desktop" />);
    expect(screen.getByText("修复 config list")).toBeTruthy();
    expect(screen.getByText("3 回合")).toBeTruthy();
    expect(screen.getByText(/网页（本页）/)).toBeTruthy();
    expect(screen.getAllByText(/运行中/).length).toBeGreaterThan(0);
    expect(screen.getByLabelText("问题 2")).toBeTruthy();
    expect(screen.getByText(/返回父会话/)).toBeTruthy();
    expect(screen.getByText("时间线")).toBeTruthy();
    expect(screen.getByTitle("suga chat --resume sg-1")).toBeTruthy();
  });
});
