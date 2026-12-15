import { readFileSync } from "node:fs";
import path from "node:path";
import { describe, expect, it } from "vitest";

// 对比度检查脚本：从 tokens.css 解析深色（:root）与浅色（[data-theme="light"]）变量，
// 断言正文/次级文字与背景的 WCAG 对比度 ≥ 4.5:1（设计“视觉方向”）。

function parseTokens(css: string, selector: string): Record<string, string> {
  const start = css.indexOf(selector);
  expect(start, `selector ${selector} present`).toBeGreaterThanOrEqual(0);
  const open = css.indexOf("{", start);
  const close = css.indexOf("}", open);
  const block = css.slice(open + 1, close);
  const out: Record<string, string> = {};
  for (const m of block.matchAll(/(--[a-z0-9-]+)\s*:\s*(#[0-9a-fA-F]{3,8})/g)) {
    out[m[1]] = m[2].toLowerCase();
  }
  return out;
}

function channel(v: number): number {
  const c = v / 255;
  return c <= 0.03928 ? c / 12.92 : Math.pow((c + 0.055) / 1.055, 2.4);
}

function luminance(hex: string): number {
  let h = hex.replace("#", "");
  if (h.length === 3) h = h.split("").map((x) => x + x).join("");
  const r = parseInt(h.slice(0, 2), 16);
  const g = parseInt(h.slice(2, 4), 16);
  const b = parseInt(h.slice(4, 6), 16);
  return 0.2126 * channel(r) + 0.7152 * channel(g) + 0.0722 * channel(b);
}

function contrast(a: string, b: string): number {
  const la = luminance(a);
  const lb = luminance(b);
  const hi = Math.max(la, lb);
  const lo = Math.min(la, lb);
  return (hi + 0.05) / (lo + 0.05);
}

const css = readFileSync(path.resolve(process.cwd(), "src/styles/tokens.css"), "utf8");
const dark = parseTokens(css, ":root");
const light = { ...dark, ...parseTokens(css, '[data-theme="light"]') };

describe("tokens.css contrast", () => {
  it.each([
    ["dark", dark],
    ["light", light],
  ])("%s theme: ink and ink-2 on bg/surface/sunken are at least 4.5:1", (_name, tokens) => {
    for (const fg of ["--ink", "--ink-2"]) {
      for (const bg of ["--bg", "--surface", "--sunken"]) {
        const ratio = contrast(tokens[fg], tokens[bg]);
        expect(ratio, `${fg} ${tokens[fg]} on ${bg} ${tokens[bg]} = ${ratio.toFixed(2)}`).toBeGreaterThanOrEqual(4.5);
      }
    }
  });

  it("light theme overrides the design token table", () => {
    const rawLight = parseTokens(css, '[data-theme="light"]');
    for (const key of ["--bg", "--surface", "--sunken", "--line", "--ink", "--ink-2", "--ink-3", "--accent", "--run", "--need", "--done", "--fail"]) {
      expect(rawLight[key], `${key} overridden in light`).toMatch(/^#[0-9a-f]{6}$/);
    }
    expect(dark["--bg"]).toBe("#12141c");
    expect(rawLight["--bg"]).toBe("#f3f4f8");
    expect(dark["--accent"]).toBe("#8f93f5");
    expect(rawLight["--accent"]).toBe("#4d52c9");
  });

  it("has a light foreground for the need status button", () => {
    expect(contrast(dark["--on-need"], dark["--need"])).toBeGreaterThanOrEqual(4.5);
    expect(contrast(light["--on-need"], light["--need"])).toBeGreaterThanOrEqual(4.5);
  });
});
