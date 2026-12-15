import { afterEach, describe, expect, it, vi } from "vitest";
import { ApiError, api, apiGet, isUnauthorized, resetUnauthorized, subscribeUnauthorized } from "./client";
import { clearToken, getToken, setToken } from "./token";

describe("api client", () => {
  afterEach(() => {
    resetUnauthorized();
    clearToken();
  });

  it("sends the Bearer token and parses JSON responses", async () => {
    setToken("tok-123");
    const fetchImpl = vi.fn(async (_url: string | URL | Request, init?: RequestInit) => {
      const headers = new Headers(init?.headers);
      expect(headers.get("Authorization")).toBe("Bearer tok-123");
      return new Response(JSON.stringify({ version: "0.1.0" }), { status: 200 });
    });
    const data = await api<{ version: string }>("/api/info", { fetchImpl: fetchImpl as unknown as typeof fetch });
    expect(data.version).toBe("0.1.0");
    expect(fetchImpl).toHaveBeenCalledTimes(1);
  });

  it("turns an error envelope into ApiError with status, code and message", async () => {
    setToken("tok-123");
    const fetchImpl = vi.fn(async () =>
      new Response(JSON.stringify({ error: { code: "queue_full", message: "queue is full" } }), { status: 429 }),
    );
    let err: unknown;
    try {
      await apiGet("/api/sessions/s1/messages", undefined, { fetchImpl: fetchImpl as unknown as typeof fetch });
    } catch (e) {
      err = e;
    }
    expect(err).toBeInstanceOf(ApiError);
    expect((err as ApiError).status).toBe(429);
    expect((err as ApiError).code).toBe("queue_full");
    expect((err as ApiError).message).toBe("queue is full");
  });

  it("on 401 clears the token and notifies subscribers", async () => {
    setToken("stale-token");
    const listener = vi.fn();
    const off = subscribeUnauthorized(listener);
    const fetchImpl = vi.fn(async () =>
      new Response(JSON.stringify({ error: { code: "unauthorized", message: "missing or invalid token" } }), {
        status: 401,
      }),
    );
    await expect(
      apiGet("/api/info", undefined, { fetchImpl: fetchImpl as unknown as typeof fetch }),
    ).rejects.toMatchObject({ status: 401, code: "unauthorized" });
    expect(getToken()).toBeNull();
    expect(isUnauthorized()).toBe(true);
    expect(listener).toHaveBeenCalledTimes(1);
    off();
  });

  it("posts JSON bodies", async () => {
    const fetchImpl = vi.fn(async (_url: string | URL | Request, init?: RequestInit) => {
      expect(init?.method).toBe("POST");
      expect(new Headers(init?.headers).get("Content-Type")).toBe("application/json");
      expect(init?.body).toBe(JSON.stringify({ text: "hi", mode: "follow_up" }));
      return new Response(JSON.stringify({ disposition: "started" }), { status: 200 });
    });
    const res = await api<{ disposition: string }>("/api/sessions/s1/messages", {
      method: "POST",
      body: { text: "hi", mode: "follow_up" },
      fetchImpl: fetchImpl as unknown as typeof fetch,
    });
    expect(res.disposition).toBe("started");
  });
});
