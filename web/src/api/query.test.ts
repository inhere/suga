import { afterEach, describe, expect, it, vi } from "vitest";
import { getEvents } from "./query";
import { mockFetch } from "@/test/helpers";
import type { SessionEvent } from "./types";

afterEach(() => vi.unstubAllGlobals());

const event = (id: number): SessionEvent => ({
  id,
  kind: "turn",
  name: "turn",
  status: "completed",
  started_at: "2026-12-14T10:00:00Z",
  duration_ms: 1,
});

describe("getEvents turn_ids", () => {
  it("passes turn_ids as a comma-separated query parameter", async () => {
    const fetchMock = mockFetch(() => ({ events: [event(1)] }));
    const res = await getEvents("s1", { turn_ids: ["t1", "t2"] });
    expect(res).toHaveLength(1);
    const u = new URL(fetchMock.calls[0].url, "http://localhost");
    expect(u.pathname).toBe("/api/sessions/s1/events");
    expect(u.searchParams.get("turn_ids")).toBe("t1,t2");
  });

  it("chunks more than 200 turn ids and merges the responses", async () => {
    const ids = Array.from({ length: 205 }, (_, i) => `t${i}`);
    const fetchMock = mockFetch((url) => {
      const u = new URL(url, "http://localhost");
      const count = u.searchParams.get("turn_ids")!.split(",").length;
      return { events: count === 200 ? [event(2), event(1)] : [event(3)] };
    });
    const res = await getEvents("s1", { turn_ids: ids });
    expect(fetchMock.calls).toHaveLength(2);
    const counts = fetchMock.calls.map((c) => new URL(c.url, "http://localhost").searchParams.get("turn_ids")!.split(",").length);
    expect(counts).toEqual([200, 5]);
    expect(res.map((e) => e.id)).toEqual([1, 2, 3]);
  });
});
