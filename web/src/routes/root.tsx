import { useEffect, useRef, useState, useSyncExternalStore } from "react";
import { isUnauthorized, subscribeUnauthorized } from "@/api/client";
import { zh } from "@/i18n/zh";
import DevSwitcher from "@/__fixtures__/dev/DevSwitcher";
import { Shell } from "@/layout/Shell";
import type { HostKind } from "@/api/types";

// 根布局：401 失效提示、三栏壳（src/layout/Shell.tsx）与 DEV 开发切换器。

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
      <Shell />
      {import.meta.env.DEV && (
        <DevSwitcher host={devHost} onHostChange={setDevHost} simBusy={simBusy} onSimBusyChange={setSimBusy} />
      )}
    </>
  );
}
