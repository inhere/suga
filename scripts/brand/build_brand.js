// suga 品牌资源生成（定稿 B1「内核」）：符号、字标（转曲）、横版组合、图标、favicon 与各尺寸 PNG。
// 用法：node build_brand.js <输出目录> [预览图 png 路径]
// 依赖：npm i @resvg/resvg-js；系统字体 Noto Sans CJK SC Bold（字标转曲用，产物里只有路径）。
const fs = require("fs");
const path = require("path");
const { Resvg } = require("@resvg/resvg-js");

const OUT = path.resolve(process.argv[2] || path.join(__dirname, "brand"));
const PNG = path.join(OUT, "png");
fs.mkdirSync(PNG, { recursive: true });

// ---- 配色 ----
const C = {
  indigo: "#4D52C9", // 浅色背景上的符号；与 suga web 浅色主题 --accent 一致
  indigoL: "#8F93F5", // 深色背景上的符号；与 suga web 深色主题 --accent 一致
  amber: "#F2A93B", // 内核点
  ink: "#14162B", // 浅色背景上的字标
  inkL: "#E8E9F7", // 深色背景上的字标
};

// ---- 符号几何（512 网格）：上下两弧绕内核点 180° 旋转对称，断口按弦长公式等宽 ----
const G = { cx: 256, cy: 256, R: 86, w: 64, rd: 36, gap: 14, term: -20 };
const rad = (d) => (d * Math.PI) / 180;
const pt = (cx, cy, r, d) => [cx + r * Math.cos(rad(d)), cy + r * Math.sin(rad(d))];
const f = (n) => Number(n.toFixed(2));

function markParts(g = G) {
  const need = g.rd + g.w / 2 + g.gap;
  const gapDeg = (2 * Math.asin(Math.min(need / (2 * g.R), 1)) * 180) / Math.PI;
  const tc = [g.cx, g.cy - g.R];
  const bc = [g.cx, g.cy + g.R];
  const ts = pt(...tc, g.R, g.term);
  const te = pt(...tc, g.R, -270 + gapDeg);
  const bs = pt(...bc, g.R, -90 + gapDeg);
  const be = pt(...bc, g.R, g.term + 180);
  const bigT = g.term - (-270 + gapDeg) > 180 ? 1 : 0;
  const bigB = g.term + 180 - (-90 + gapDeg) > 180 ? 1 : 0;
  return {
    arcs: `M ${f(ts[0])} ${f(ts[1])} A ${g.R} ${g.R} 0 ${bigT} 0 ${f(te[0])} ${f(te[1])} ` +
      `M ${f(bs[0])} ${f(bs[1])} A ${g.R} ${g.R} 0 ${bigB} 1 ${f(be[0])} ${f(be[1])}`,
    // 墨迹外框：两弧外缘 ± 半笔宽
    box: { x: g.cx - g.R - g.w / 2, y: g.cy - 2 * g.R - g.w / 2, w: 2 * g.R + g.w, h: 4 * g.R + g.w },
  };
}

function markBody(arcColor, dotColor, g = G) {
  const { arcs } = markParts(g);
  return `<path d="${arcs}" fill="none" stroke="${arcColor}" stroke-width="${g.w}" stroke-linecap="round"/>` +
    `<circle cx="${g.cx}" cy="${g.cy}" r="${g.rd}" fill="${dotColor}"/>`;
}

const svg = (vb, body, title, extra = "") =>
  `<svg xmlns="http://www.w3.org/2000/svg" viewBox="${vb}" role="img"${extra}>\n  <title>${title}</title>\n  ${body}\n</svg>\n`;

// ---- 字标：Noto Sans CJK SC Bold 的 Latin 字形，经 resvg 转曲，viewBox 紧贴墨迹 ----
function wordmarkPath() {
  const src = `<svg xmlns="http://www.w3.org/2000/svg" width="1200" height="400"><text x="40" y="280" ` +
    `font-family="Noto Sans CJK SC" font-weight="700" font-size="240" letter-spacing="-6">suga</text></svg>`;
  const r = new Resvg(src, { font: { loadSystemFonts: true } });
  const bbox = r.getBBox();
  const out = r.toString();
  const ds = [...out.matchAll(/ d="([^"]+)"/g)].map((m) => m[1]);
  if (!ds.length || !bbox) throw new Error("wordmark outline failed (font missing?)");
  return { d: ds.join(" "), bbox };
}

const word = wordmarkPath();
const wb = word.bbox;
const wordBody = (color) =>
  `<path transform="translate(${f(-wb.x)} ${f(-wb.y)})" fill="${color}" d="${word.d}"/>`;

// ---- 横版组合：符号墨迹框高 H，字标高按比例，竖直居中，间距按 H ----
function horizontal(arc, dot, ink) {
  const mb = markParts().box;
  const H = mb.h; // 408
  const wordH = H * 0.6; // 字标（含 g 的降部）高度
  const k = wordH / wb.height;
  const gap = H * 0.22;
  const wordW = wb.width * k;
  const W = mb.w + gap + wordW;
  // 字标视觉中心略高于几何中心（降部在下），下移 4% 让 x 高度区对准内核点
  const wy = (H - wordH) / 2 + H * 0.06;
  const body =
    `<g transform="translate(${f(-mb.x)} ${f(-mb.y)})">${markBody(arc, dot)}</g>` +
    `<g transform="translate(${f(mb.w + gap)} ${f(wy)}) scale(${f(k)})">${wordBody(ink)}</g>`;
  return { vb: `0 0 ${f(W)} ${f(H)}`, body, W, H };
}

// ---- 图标：实底圆角方 + 白色符号 + 琥珀内核 ----
const iconBody = (rx = 116) =>
  `<rect width="512" height="512" rx="${rx}" fill="${C.indigo}"/>` +
  `<g transform="translate(256 256) scale(0.72) translate(-256 -256)">${markBody("#FFFFFF", C.amber)}</g>`;

// ---- 写 SVG ----
const files = {};
const put = (name, content) => {
  files[name] = content;
  fs.writeFileSync(path.join(OUT, name), content);
};
put("suga-mark.svg", svg("0 0 512 512", markBody(C.indigo, C.amber), "suga mark"));
put("suga-mark-dark.svg", svg("0 0 512 512", markBody(C.indigoL, C.amber), "suga mark (dark background)"));
put("suga-mark-mono.svg", svg("0 0 512 512", markBody("currentColor", "currentColor"), "suga mark (single color)"));
put("suga-wordmark.svg", svg(`0 0 ${f(wb.width)} ${f(wb.height)}`, wordBody("currentColor"), "suga wordmark"));
for (const [name, arc, ink] of [
  ["suga-logo-horizontal.svg", C.indigo, C.ink],
  ["suga-logo-horizontal-dark.svg", C.indigoL, C.inkL],
  ["suga-logo-horizontal-mono.svg", "currentColor", "currentColor"],
]) {
  const h = horizontal(arc, arc === "currentColor" ? "currentColor" : C.amber, ink);
  put(name, svg(h.vb, h.body, "suga"));
}
put("suga-icon.svg", svg("0 0 512 512", iconBody(), "suga app icon"));

// ---- 渲染 PNG ----
function renderTo(svgText, width, file, background) {
  const opts = { fitTo: { mode: "width", value: width }, font: { loadSystemFonts: true } };
  if (background) opts.background = background;
  const png = new Resvg(svgText, opts).render().asPng();
  fs.writeFileSync(path.join(PNG, file), png);
  return png;
}
const icoPngs = {};
for (const s of [16, 32, 48, 64, 128, 256, 512]) {
  const png = renderTo(files["suga-icon.svg"], s, `suga-icon-${s}.png`);
  if (s <= 48) icoPngs[s] = png;
}
for (const s of [64, 128, 256, 512, 1024]) renderTo(files["suga-mark.svg"], s, `suga-mark-${s}.png`);
for (const s of [1200, 2400]) {
  renderTo(files["suga-logo-horizontal.svg"], s, `suga-logo-horizontal-${s}.png`);
  renderTo(files["suga-logo-horizontal-dark.svg"], s, `suga-logo-horizontal-dark-${s}.png`);
}
// apple-touch-icon：iOS 自己切圆角，用直角满底
const squareIcon = svg("0 0 512 512", iconBody(0), "suga app icon");
renderTo(squareIcon, 180, "apple-touch-icon.png");
renderTo(files["suga-icon.svg"], 192, "android-chrome-192x192.png");
renderTo(files["suga-icon.svg"], 512, "android-chrome-512x512.png");
fs.writeFileSync(path.join(PNG, "favicon.svg"), files["suga-icon.svg"]);

// favicon.ico：内嵌 PNG（16/32/48）的 ICO 容器
function ico(pngs) {
  const sizes = Object.keys(pngs).map(Number).sort((a, b) => a - b);
  const header = Buffer.alloc(6 + 16 * sizes.length);
  header.writeUInt16LE(0, 0);
  header.writeUInt16LE(1, 2);
  header.writeUInt16LE(sizes.length, 4);
  let offset = header.length;
  sizes.forEach((s, i) => {
    const e = 6 + 16 * i;
    header.writeUInt8(s >= 256 ? 0 : s, e);
    header.writeUInt8(s >= 256 ? 0 : s, e + 1);
    header.writeUInt8(0, e + 2);
    header.writeUInt8(0, e + 3);
    header.writeUInt16LE(1, e + 4);
    header.writeUInt16LE(32, e + 6);
    header.writeUInt32LE(pngs[s].length, e + 8);
    header.writeUInt32LE(offset, e + 12);
    offset += pngs[s].length;
  });
  return Buffer.concat([header, ...sizes.map((s) => pngs[s])]);
}
fs.writeFileSync(path.join(PNG, "favicon.ico"), ico(icoPngs));
fs.writeFileSync(
  path.join(PNG, "site.webmanifest"),
  JSON.stringify({
    name: "suga", short_name: "suga",
    icons: [
      { src: "android-chrome-192x192.png", sizes: "192x192", type: "image/png" },
      { src: "android-chrome-512x512.png", sizes: "512x512", type: "image/png" },
    ],
    theme_color: C.indigo, background_color: "#FFFFFF", display: "standalone",
  }, null, 2) + "\n",
);

// 预览板（不入库）：浅/深背景上的横版组合与图标
const prev = (bg, logo, iconSizes) => {
  const h = horizontal(...logo);
  let x = 40;
  const icons = iconSizes.map((s) => {
    const el = `<svg x="${x}" y="${200 + (64 - s) / 2}" width="${s}" height="${s}" viewBox="0 0 512 512">${iconBody()}</svg>`;
    x += s + 24;
    return el;
  }).join("");
  return `<rect width="900" height="300" fill="${bg}"/>` +
    `<svg x="40" y="40" width="${f((h.W / h.H) * 120)}" height="120" viewBox="${h.vb}">${h.body}</svg>${icons}`;
};
const board = `<svg xmlns="http://www.w3.org/2000/svg" width="900" height="600">` +
  `<g>${prev("#FFFFFF", [C.indigo, C.amber, C.ink], [64, 32, 16])}</g>` +
  `<g transform="translate(0 300)">${prev("#12142A", [C.indigoL, C.amber, C.inkL], [64, 32, 16])}</g></svg>`;
if (process.argv[3]) {
  fs.writeFileSync(process.argv[3], new Resvg(board, { font: { loadSystemFonts: true } }).render().asPng());
}
console.log("brand ->", OUT, "wordmark", f(wb.width), "x", f(wb.height));
