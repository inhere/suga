import { zh } from "@/i18n/zh";

// 会话列表路由（#/）：桌面与平板的中间栏在没有选中会话时显示的提示；手机宽度下由 Shell 显示列表。
export default function IndexRoute() {
  return (
    <main id="main" tabIndex={-1} className="grid h-full place-items-center p-6">
      <div className="max-w-md text-center">
        <h1 className="m-0 mb-2 text-xl font-semibold">{zh.appTitle}</h1>
        <p className="m-0 text-sm text-ink-2">{zh.selectSessionHint}</p>
      </div>
    </main>
  );
}
