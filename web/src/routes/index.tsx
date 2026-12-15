import { zh } from "@/i18n/zh";

// 会话浏览器路由（#/）的占位骨架；T17 换成真实项目分组、搜索与筛选。
export default function IndexRoute() {
  return (
    <main id="main" className="p-4">
      <h1 className="text-lg font-semibold">{zh.appTitle}</h1>
      <p className="text-sm text-ink-2">{zh.loading}</p>
    </main>
  );
}
