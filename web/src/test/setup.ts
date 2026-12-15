import { cleanup } from "@testing-library/react";
import { afterEach } from "vitest";

// 每个用例后卸载 React 树并清空本地存储，避免用例间串状态。
afterEach(() => {
  cleanup();
  try {
    window.localStorage.clear();
  } catch {
    // 忽略
  }
});

// jsdom 没有 matchMedia：补一个默认返回“非深色”的替身，需要时用例自行覆盖。
if (typeof window !== "undefined" && typeof window.matchMedia !== "function") {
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
}
