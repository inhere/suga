import path from "node:path";
import react from "@vitejs/plugin-react";
import tailwindcss from "@tailwindcss/vite";
import { defineConfig } from "vite";

// 产物走 HTTP 同源加载（由 internal/web 提供），不是 file://：
// 不用 IIFE/单文件，路由懒加载按页面分包到 web/dist。
export default defineConfig({
  base: "/",
  plugins: [react(), tailwindcss()],
  resolve: { alias: { "@": path.resolve(import.meta.dirname, "src") } },
  build: {
    outDir: "dist",
    chunkSizeWarningLimit: 3000,
  },
});
