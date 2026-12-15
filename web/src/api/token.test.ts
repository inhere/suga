import { describe, expect, it, vi } from "vitest";
import {
  captureTokenFromHash,
  clearToken,
  getToken,
  portOf,
  setToken,
  tokenStorageKey,
  type TokenWindow,
} from "./token";

function makeWindow(hash: string, port = "41234") {
  const store = new Map<string, string>();
  const replaceState = vi.fn();
  const win: TokenWindow = {
    location: { hash, pathname: "/", search: "", port, protocol: "http:" },
    history: { replaceState },
    localStorage: {
      getItem: (k) => store.get(k) ?? null,
      setItem: (k, v) => {
        store.set(k, v);
      },
      removeItem: (k) => {
        store.delete(k);
      },
    },
  };
  return { win, store, replaceState };
}

describe("token", () => {
  it("reads t from the hash query, stores it by port and strips only t", () => {
    const { win, store, replaceState } = makeWindow("#/s/s01/timeline?t=secret-token&ev=42", "41234");
    const got = captureTokenFromHash(win);
    expect(got).toBe("secret-token");
    expect(store.get("suga.token.41234")).toBe("secret-token");
    expect(win.location.hash).toBe("#/s/s01/timeline?t=secret-token&ev=42");
    expect(replaceState).toHaveBeenCalledTimes(1);
    expect(replaceState.mock.calls[0][2]).toBe("/#/s/s01/timeline?ev=42");
    expect(getToken(win)).toBe("secret-token");
  });

  it("strips t leaving a clean hash when it was the only query", () => {
    const { win, replaceState } = makeWindow("#/?t=abc", "5001");
    expect(captureTokenFromHash(win)).toBe("abc");
    expect(replaceState.mock.calls[0][2]).toBe("/#/");
  });

  it("returns null and does not touch storage or history without t", () => {
    const { win, store, replaceState } = makeWindow("#/s/s01/conversation?ev=7", "41234");
    expect(captureTokenFromHash(win)).toBeNull();
    expect(store.size).toBe(0);
    expect(replaceState).not.toHaveBeenCalled();
  });

  it("keys tokens by port and clears only that port", () => {
    const a = makeWindow("#/", "1111");
    const b = makeWindow("#/", "2222");
    setToken("ta", a.win);
    setToken("tb", b.win);
    expect(getToken(a.win)).toBe("ta");
    expect(getToken(b.win)).toBe("tb");
    clearToken(a.win);
    expect(getToken(a.win)).toBeNull();
    expect(getToken(b.win)).toBe("tb");
    expect(tokenStorageKey("80")).toBe("suga.token.80");
    expect(portOf(a.win)).toBe("1111");
  });
});
