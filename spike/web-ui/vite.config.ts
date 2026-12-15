import path from "node:path";
import react from "@vitejs/plugin-react";
import tailwindcss from "@tailwindcss/vite";
import { defineConfig, type Plugin } from "vite";

// file:// 下 Chrome 不允许加载 type=module / crossorigin 的脚本。
// 产物是单文件 IIFE：这里把 index.html 里的 module/crossorigin 去掉，并把脚本挪到 body 末尾
// （classic script 在 body 末尾执行时 #root 已存在）。
function fileProtocolHtml(): Plugin {
  return {
    name: "suga-file-html",
    enforce: "post",
    apply: "build",
    transformIndexHtml(html) {
      let script = "";
      html = html.replace(/<script type="module"[^>]*><\/script>\s*/g, (m) => {
        script = m.replace(' type="module"', "").replace(" crossorigin", "");
        return "";
      });
      html = html.replace(/ crossorigin/g, "");
      return html.replace("</body>", `${script}</body>`);
    },
  };
}

export default defineConfig({
  base: "./",
  plugins: [react(), tailwindcss(), fileProtocolHtml()],
  resolve: { alias: { "@": path.resolve(__dirname, "src") } },
  build: {
    chunkSizeWarningLimit: 3000,
    modulePreload: false,
    // 单文件 IIFE：不产生动态 import 分块（分块在 file:// 下会被拦截）
    rolldownOptions: { output: { format: "iife", inlineDynamicImports: true } },
  },
});
