import { useEffect, useState, useSyncExternalStore } from "react";
import { Outlet } from "@tanstack/react-router";
import { isUnauthorized, subscribeUnauthorized } from "@/api/client";
import { zh } from "@/i18n/zh";
import DevSwitcher from "@/__fixtures__/dev/DevSwitcher";
import type { HostKind } from "@/api/types";

// 根布局（T16 最小骨架）：提供 Outlet、401 失效提示与 DEV 开发切换器。
// 三栏布局、会话列表与检查器由 T17 的 src/layout/** 替换本组件中的呈现部分。

function useUnauthorized(): boolean {
  return useSyncExternalStore(subscribeUnauthorized, isUnauthorized, () => false);
}

export default function RootLayout() {
  const unauthorized = useUnauthorized();
  const [devHost, setDevHost] = useState<HostKind>("none");
  const [simBusy, setSimBusy] = useState(false);

  useEffect(() => {
    document.title = zh.appTitle;
  }, []);

  return (
    <>
      {unauthorized && (
        <div role="alert" className="border-b border-fail/40 bg-fail-soft px-4 py-2 text-sm text-fail">
          {zh.authInvalid}
        </div>
      )}
      <Outlet />
      {import.meta.env.DEV && (
        <DevSwitcher host={devHost} onHostChange={setDevHost} simBusy={simBusy} onSimBusyChange={setSimBusy} />
      )}
    </>
  );
}
