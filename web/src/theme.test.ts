import { afterEach, describe, expect, it, vi } from "vitest";
import { getStoredThemeMode, initTheme, resolveTheme, themeStorageKey } from "./theme";

function stubMatchMedia(prefersDark: boolean) {
  const listeners: Array<() => void> = [];
  const mql = {
    matches: prefersDark,
    media: "(prefers-color-scheme: dark)",
    onchange: null,
    addEventListener: (_: string, cb: () => void) => listeners.push(cb),
    removeEventListener: (_: string, cb: () => void) => {
      const i = listeners.indexOf(cb);
      if (i >= 0) listeners.splice(i, 1);
    },
    addListener: () => {},
    removeListener: () => {},
    dispatchEvent: () => false,
  };
  window.matchMedia = vi.fn(() => mql) as unknown as typeof window.matchMedia;
  return { mql, listeners };
}

describe("theme", () => {
  afterEach(() => {
    document.documentElement.removeAttribute("data-theme");
    document.documentElement.style.colorScheme = "";
  });

  it("follows prefers-color-scheme by default", () => {
    const root = document.createElement("div");
    stubMatchMedia(true);
    const c1 = initTheme({ win: window, root, port: "4100" });
    expect(c1.getMode()).toBe("system");
    expect(c1.getResolved()).toBe("dark");
    expect(root.dataset.theme).toBe("dark");
    c1.dispose();

    stubMatchMedia(false);
    const c2 = initTheme({ win: window, root, port: "4100" });
    expect(c2.getResolved()).toBe("light");
    expect(root.dataset.theme).toBe("light");
    c2.dispose();
    expect(getStoredThemeMode("4100")).toBe("system");
  });

  it("applies manual dark/light switching and persists it per port", () => {
    const root = document.createElement("div");
    stubMatchMedia(false); // 系统是浅色
    const c = initTheme({ win: window, root, port: "4100" });
    expect(root.dataset.theme).toBe("light");
    c.setMode("dark");
    expect(c.getMode()).toBe("dark");
    expect(root.dataset.theme).toBe("dark");
    expect(window.localStorage.getItem(themeStorageKey("4100"))).toBe("dark");
    c.dispose();

    // 重新打开同端口：仍是手动深色，不跟随系统浅色
    const again = initTheme({ win: window, root, port: "4100" });
    expect(again.getResolved()).toBe("dark");
    // 换端口：回到默认（跟随系统浅色）
    const otherPort = initTheme({ win: window, root, port: "4200" });
    expect(otherPort.getMode()).toBe("system");
    expect(otherPort.getResolved()).toBe("light");
    again.dispose();
    otherPort.dispose();
  });

  it("resolves system/dark/light without DOM", () => {
    expect(resolveTheme("system", true)).toBe("dark");
    expect(resolveTheme("system", false)).toBe("light");
    expect(resolveTheme("dark", false)).toBe("dark");
    expect(resolveTheme("light", true)).toBe("light");
  });
});
