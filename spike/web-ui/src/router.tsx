import { createHashHistory, createRootRoute, createRoute, createRouter, redirect } from "@tanstack/react-router";
import { Shell } from "@/Shell";
import { SessionPage } from "@/views/SessionPage";

// hash 路由：file:// 下也能用。#/s/<id>/<view>，时间线支持 ?ev=<事件 id> 定位
const root = createRootRoute({ component: Shell });
const index = createRoute({
  getParentRoute: () => root, path: "/",
  // 桌面与平板默认打开示例会话；手机停在列表
  beforeLoad: () => { if (window.innerWidth >= 768) throw redirect({ to: "/s/$id/$view", params: { id: "s01", view: "conversation" } }); },
  component: () => null,
});
const sessionBare = createRoute({
  getParentRoute: () => root, path: "/s/$id",
  beforeLoad: ({ params }) => { throw redirect({ to: "/s/$id/$view", params: { id: params.id, view: "conversation" } }); },
});
const session = createRoute({
  getParentRoute: () => root, path: "/s/$id/$view",
  validateSearch: (s: Record<string, unknown>): { ev?: string } => ({ ev: typeof s.ev === "string" ? s.ev : undefined }),
  component: SessionPage,
});

export const router = createRouter({ routeTree: root.addChildren([index, sessionBare, session]), history: createHashHistory() });
declare module "@tanstack/react-router" { interface Register { router: typeof router } }
