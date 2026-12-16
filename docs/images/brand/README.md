# suga 品牌资源

<p>
  <img src="png/suga-logo-horizontal-1200.png" alt="suga" width="360">
</p>

- 符号「内核」：小写 s 由上下两段圆弧组成，绕中心 180° 旋转对称，在中段断开；断口里是一颗琥珀色的点——agent 的内核驱动着会话这条线。
- 几何（512 网格）：弧半径 86、笔宽 64、圆头；内核点半径 36；弧端圆头外缘与点之间留 14，断口角按弦长公式解出，两处等宽；起笔角 −20°。
- 字标：Noto Sans CJK SC Bold 的 Latin 字形，字距 −6/240，已转曲（文件里只有路径，不依赖字体）。
- 配色：
  - 靛蓝 `#4D52C9`（浅色背景），浅靛蓝 `#8F93F5`（深色背景）——与 suga web 两套主题的强调色一致；
  - 琥珀 `#F2A93B`（内核点，深浅背景通用）；
  - 字标墨色 `#14162B`（浅色背景）/ `#E8E9F7`（深色背景）。
- 图标：靛蓝实底圆角方 + 白色 s + 琥珀内核，专供 16–48px 与应用图标。

文件：

| 文件 | 用途 |
|---|---|
| `suga-mark.svg` / `suga-mark-dark.svg` | 符号，浅色 / 深色背景 |
| `suga-mark-mono.svg` | 单色符号（`currentColor`，内核点同色） |
| `suga-wordmark.svg` | 字标（`currentColor`，紧贴墨迹的 viewBox） |
| `suga-logo-horizontal.svg` / `-dark.svg` | 横版组合，浅色 / 深色背景 |
| `suga-logo-horizontal-mono.svg` | 单色横版组合（`currentColor`） |
| `suga-icon.svg` | 应用图标与 favicon 源 |
| `png/` | 图标 PNG 512–16、符号 PNG 1024–64、横版 PNG（浅/深）1200/2400、favicon.ico（16/32/48）、favicon.svg、apple-touch-icon（180，直角满底）、android-chrome 192/512、site.webmanifest |

最小尺寸：图标 16px；单独符号 ≥ 24px；横版组合 ≥ 140px 宽。符号四周留白至少为内核点直径。

生成：`scripts/brand/build_brand.js`（需要 `npm i @resvg/resvg-js` 与系统字体 Noto Sans CJK SC Bold），改参数后执行 `node scripts/brand/build_brand.js docs/images/brand` 重新导出全部文件。

未做商标检索；商用注册前建议单独做一次近似检索。
