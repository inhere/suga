import { useEffect, useState } from "react";
import { Outlet } from "@tanstack/react-router";
import { useBreakpoint } from "@/lib/media";
import { clearSelection, getUiState, setUi, useUi } from "@/layout/ui-store";
import { parseHash } from "@/layout/nav";
import { SessionList } from "@/components/SessionList";
import { Inspector } from "@/components/Inspector";
import { TooltipProvider } from "@/components/ui/tooltip";
import { zh } from "@/i18n/zh";

// 三栏布局：桌面（≥1200）左 280 / 中 自适应 / 右检查器 380（选中时出现）；
// 中等宽度（768–1199）左栏变抽屉、检查器变覆盖层；手机（<768）单列：列表 → 详情，检查器变底部面板。
// body 纯文本全文路由独占页面，不显示侧栏与检查器。

function useHashPathname(): string {
  const [path, setPath] = useState(() => (typeof window === "undefined" ? "/" : parseHash(window.location.hash).pathname));
  useEffect(() => {
    const onHash = () => setPath(parseHash(window.location.hash).pathname);
    window.addEventListener("hashchange", onHash);
    return () => window.removeEventListener("hashchange", onHash);
  }, []);
  return path;
}

export function Shell() {
  const bp = useBreakpoint();
  const pathname = useHashPathname();
  const collapsed = useUi((s) => s.leftCollapsed);
  const drawer = useUi((s) => s.drawerOpen);
  const selected = useUi((s) => s.selected);
  const isBody = /^\/s\/[^/]+\/body\//.test(pathname);
  const onDetail = pathname.startsWith("/s/") && !isBody;

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") {
        if (getUiState().selected) clearSelection();
        setUi({ drawerOpen: false });
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, []);

  if (isBody) {
    return (
      <TooltipProvider delay={200}>
        <div className="min-h-dvh">
          <Outlet />
        </div>
      </TooltipProvider>
    );
  }

  const showSidebar = bp === "desktop" ? !collapsed : false;
  const showMobileList = bp === "mobile" && !onDetail;
  const showMain = bp !== "mobile" || onDetail;
  const closeDrawer = () => setUi({ drawerOpen: false });

  const list = <SessionList onPick={closeDrawer} onCollapse={bp === "desktop" ? () => setUi({ leftCollapsed: true }) : undefined} />;

  return (
    <TooltipProvider delay={200}>
      <a
        href="#main"
        className="sr-only focus:not-sr-only focus:fixed focus:z-50 focus:bg-card focus:p-2"
        onClick={(e) => {
          e.preventDefault();
          document.getElementById("main")?.focus();
        }}
      >
        跳到主内容
      </a>
      <div className="flex h-dvh overflow-hidden">
        {bp === "desktop" && showSidebar && (
          <div className="w-[280px] shrink-0 border-r border-border">
            {list}
          </div>
        )}
        {bp === "desktop" && collapsed && (
          <div className="w-10 shrink-0 border-r border-border bg-card">
            <button
              type="button"
              aria-label={zh.list.expand}
              onClick={() => setUi({ leftCollapsed: false })}
              className="m-1.5 grid size-7 place-items-center rounded-ctl text-ink-2 hover:bg-muted"
            >
              »
            </button>
          </div>
        )}
        {bp === "tablet" && drawer && (
          <>
            <div className="fixed inset-0 z-40 bg-black/50" onClick={closeDrawer} aria-hidden="true" />
            <div className="fixed inset-y-0 left-0 z-50 w-[300px] border-r border-border shadow-2xl">{list}</div>
          </>
        )}
        {showMobileList && <div className="w-full">{list}</div>}
        {showMain && <div className="flex min-w-0 flex-1 flex-col overflow-hidden"><Outlet /></div>}
        {selected && bp === "desktop" && (
          <div className="w-[380px] shrink-0">
            <Inspector sessionId={selected.sessionId} selection={selected} onClose={clearSelection} />
          </div>
        )}
        {selected && bp === "tablet" && (
          <div className="fixed inset-y-0 right-0 z-40 w-[380px] shadow-2xl">
            <Inspector sessionId={selected.sessionId} selection={selected} onClose={clearSelection} />
          </div>
        )}
        {selected && bp === "mobile" && (
          <div className="fixed inset-x-0 bottom-0 z-40 h-[62dvh] rounded-t-panel border-t border-border shadow-2xl">
            <Inspector sessionId={selected.sessionId} selection={selected} onClose={clearSelection} />
          </div>
        )}
      </div>
    </TooltipProvider>
  );
}

