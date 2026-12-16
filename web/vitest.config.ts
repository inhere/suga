import path from "node:path";
import react from "@vitejs/plugin-react";
import { defineConfig } from "vitest/config";

// vitest 使用 jsdom；组件测试不加载 Tailwind 产物，只依赖语义变量与 DOM。
export default defineConfig({
  plugins: [react()],
  resolve: { alias: { "@": path.resolve(import.meta.dirname, "src") } },
  test: {
    environment: "jsdom",
    setupFiles: ["./src/test/setup.ts"],
    include: ["src/**/*.test.{ts,tsx}"],
    restoreMocks: true,
    // 每个用例文件都会建一个 jsdom；限制并发 worker 数，避免容器 4GiB 内存上限下起 30+ 个 worker 被 OOM。
    maxWorkers: 4,
  },
});
