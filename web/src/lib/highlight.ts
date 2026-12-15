import type { CodeHighlighterPlugin } from "streamdown";
import { createHighlighterCoreSync } from "shiki/core";
import { createJavaScriptRegexEngine } from "shiki/engine/javascript";
import go from "shiki/langs/go.mjs";
import ts from "shiki/langs/typescript.mjs";
import bash from "shiki/langs/bash.mjs";
import json from "shiki/langs/json.mjs";
import diff from "shiki/langs/diff.mjs";
import yaml from "shiki/langs/yaml.mjs";
import dark from "shiki/themes/github-dark.mjs";
import light from "shiki/themes/github-light.mjs";

// Shiki 按需：只打进用到的 6 个语言与 2 个主题；正则引擎用 JavaScript 版（不用 WASM，满足 CSP）。
// 同步创建，Streamdown 在逐字输出时每次更新都能立刻拿到高亮结果，不闪。
const hl = createHighlighterCoreSync({
  themes: [dark, light],
  langs: [go, ts, bash, json, diff, yaml],
  engine: createJavaScriptRegexEngine(),
});
const ALIAS: Record<string, string> = { sh: "bash", shell: "bash", zsh: "bash", js: "typescript", javascript: "typescript", tsx: "typescript", yml: "yaml", golang: "go" };
const SUPPORTED = ["go", "typescript", "bash", "json", "diff", "yaml"];

// 深浅色：token 同时带 --shiki-dark / --shiki-light 两个变量，由 CSS 按 data-theme 选择（styles/tokens.css）
export const code: CodeHighlighterPlugin = {
  name: "shiki",
  type: "code-highlighter",
  getSupportedLanguages: () => SUPPORTED,
  getThemes: () => ["github-light", "github-dark"],
  supportsLanguage: (l) => SUPPORTED.includes(ALIAS[l] ?? l),
  highlight({ code, language }) {
    const lang = ALIAS[language] ?? language;
    if (!SUPPORTED.includes(lang)) return null;
    const r = hl.codeToTokens(code, { lang, themes: { light: "github-light", dark: "github-dark" }, defaultColor: false });
    return { tokens: r.tokens, fg: "inherit", bg: "transparent" };
  },
};
