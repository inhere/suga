import { describe, expect, it } from "vitest";
import { screen } from "@testing-library/react";
import { BodyPage } from "./Body";
import { routeFetch, renderWithQuery } from "@/test/helpers";

describe("BodyPage", () => {
  it("loads the full entry body with the API client and shows truncated marker", async () => {
    const fetchMock = routeFetch({
      "/api/sessions/s1/entries/9/body": () => ({ seq: 9, type: "tool", created_at: "2026-12-14T10:00:00Z", content: "完整正文内容", full_len: 4000000, truncated: true }),
    });
    renderWithQuery(<BodyPage sessionId="s1" seq={9} />);
    expect(await screen.findByText("完整正文内容")).toBeTruthy();
    expect(screen.getByText("内容已截断（超过上限）")).toBeTruthy();
    expect(fetchMock.calls.some((c) => c.url === "/api/sessions/s1/entries/9/body")).toBe(true);
  });

  it("shows body load error", async () => {
    routeFetch({});
    renderWithQuery(<BodyPage sessionId="s2" seq={1} />);
    expect(await screen.findByText(/not found|找不到/)).toBeTruthy();
  });
});
