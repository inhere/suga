# suga web 原型（spike/web-ui）

suga web 界面的可运行原型：React 19 + Vite + Tailwind v4 + shadcn/ui（Base UI）+ TanStack Router（hash）+ Streamdown。
全部为假数据，不接后端；用来确认界面与技术栈，设计见 `docs/design/2026-12-11-suga-web-design.md`。

## 构建与打开

```bash
pnpm install
pnpm build          # 产物 dist/index.html，单文件 IIFE，可直接双击（file://）打开
pnpm dev            # 开发服务器
```

页面右下角的“开发”下拉用来切换输入框的宿主（none / web_self / chat / web_other / acp / 锁被占）。

## 状态

原型阶段，本期（suga web 一期）完成后删除本目录。
