import {
  createHashHistory,
  createRootRoute,
  createRoute,
  createRouter,
  lazyRouteComponent,
  redirect,
} from "@tanstack/react-router";
import RootLayout from "./root";

// hash 路由：由 suga web 的静态页按 #/ 路径切换；三块路由各自懒加载分包：
// #/（会话列表）、#/s/<id>/<view>（会话详情，搜索参数 ?ev= 用于时间线定位）、
// #/s/<id>/body/<seq>（纯文本全文）。
const root = createRootRoute({ component: RootLayout });

const index = createRoute({
  getParentRoute: () => root,
  path: "/",
  component: lazyRouteComponent(() => import("./index")),
});

const sessionBare = createRoute({
  getParentRoute: () => root,
  path: "/s/$id",
  beforeLoad: ({ params }) => {
    throw redirect({ to: "/s/$id/$view", params: { id: params.id, view: "conversation" } });
  },
});

const session = createRoute({
  getParentRoute: () => root,
  path: "/s/$id/$view",
  validateSearch: (s: Record<string, unknown>): { ev?: string } => ({
    ev: typeof s.ev === "string" ? s.ev : undefined,
  }),
  component: lazyRouteComponent(() => import("./session")),
});

const body = createRoute({
  getParentRoute: () => root,
  path: "/s/$id/body/$seq",
  component: lazyRouteComponent(() => import("./body")),
});

const routeTree = root.addChildren([index, sessionBare, session, body]);

export const router = createRouter({ routeTree, history: createHashHistory() });

declare module "@tanstack/react-router" {
  interface Register {
    router: typeof router;
  }
}
