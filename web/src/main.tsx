import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import { QueryClientProvider } from "@tanstack/react-query";
import { RouterProvider } from "@tanstack/react-router";
import "./styles/tokens.css";
import { router } from "@/routes/router";
import { queryClient } from "@/api/query";
import { captureTokenFromHash } from "@/api/token";
import { initTheme } from "@/theme";

// 启动顺序：先从地址 hash 取 token 并从地址栏去掉 → 应用主题 → 挂载路由。
// 开发模式且 ?mock=1 时动态加载假数据（正式构建中该分支被去掉，产物不含开发假数据标记）。
captureTokenFromHash();
initTheme();

async function loadDevMockIfRequested(): Promise<void> {
  if (!import.meta.env.DEV) return;
  const search = new URLSearchParams(window.location.search);
  const hash = window.location.hash;
  const qi = hash.indexOf("?");
  const hashSearch = new URLSearchParams(qi >= 0 ? hash.slice(qi + 1) : "");
  if (search.get("mock") !== "1" && hashSearch.get("mock") !== "1") return;
  const mock = await import("@/__fixtures__/dev/mock");
  const data = mock.installDevMock();
  window.dispatchEvent(new CustomEvent("suga:dev-mock", { detail: data }));
}

if (import.meta.env.DEV) {
  void loadDevMockIfRequested();
}

createRoot(document.getElementById("root")!).render(
  <StrictMode>
    <QueryClientProvider client={queryClient}>
      <RouterProvider router={router} />
    </QueryClientProvider>
  </StrictMode>,
);
