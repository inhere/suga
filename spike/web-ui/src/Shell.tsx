import { useEffect } from "react";
import { Outlet, useLocation, useParams } from "@tanstack/react-router";
import { useBreakpoint } from "@/lib/media";
import { cn } from "@/lib/utils";
import { setState, useStore } from "@/store";
import { getSession } from "@/data/mock";
import { SessionList } from "@/components/SessionList";
import { Inspector } from "@/components/Inspector";
import { DevSwitcher } from "@/components/DevSwitcher";
import { TooltipProvider } from "@/components/ui/tooltip";

// 三栏布局：桌面（≥1200）左 280 / 中 自适应 / 右 380（选中时出现）；
// 中等宽度左栏变抽屉、检查器变覆盖层；手机单列：项目/会话 → 详情，检查器变底部面板。
export function Shell() {
  const bp = useBreakpoint();
  const loc = useLocation();
  const { id } = useParams({ strict: false }) as { id?: string };
  const collapsed = useStore((s) => s.leftCollapsed);
  const drawer = useStore((s) => s.drawerOpen);
  const sel = useStore((s) => s.selected);
  const pendings = useStore((s) => s.pendings);
  const onIndex = loc.pathname === "/" || loc.pathname === "";
  const session = sel && sel.sid === id ? getSession(sel.sid) : undefined;
  const anyPending = Object.values(pendings).some((l) => l.some((p) => p.state === "open"));

  useEffect(() => { document.title = `${anyPending ? "● " : ""}suga web 原型`; }, [anyPending]);
  useEffect(() => {
    const f = (e: KeyboardEvent) => { if (e.key === "Escape") setState({ selected: null, drawerOpen: false }); };
    window.addEventListener("keydown", f);
    return () => window.removeEventListener("keydown", f);
  }, []);

  const showList = bp === "desktop" ? !collapsed : bp === "mobile" ? onIndex : false;
  const showMain = bp !== "mobile" || !onIndex;
  const closeDrawer = () => setState({ drawerOpen: false });

  return (
    <TooltipProvider delay={200}>
      <a href="#main" className="sr-only focus:not-sr-only focus:fixed focus:z-50 focus:bg-card focus:p-2" onClick={(e) => { e.preventDefault(); document.getElementById("main")?.focus(); }}>跳到主内容</a>
      <div className="flex h-dvh overflow-hidden">
        {showList && <div className={cn("shrink-0 border-r border-border", bp === "mobile" ? "w-full" : "w-[280px]")}><SessionList onPick={closeDrawer} onCollapse={bp === "desktop" ? () => setState({ leftCollapsed: true }) : undefined} /></div>}
        {bp === "tablet" && drawer && (
          <>
            <div className="fixed inset-0 z-40 bg-black/50" onClick={closeDrawer} />
            <div className="fixed inset-y-0 left-0 z-50 w-[300px] border-r border-border shadow-2xl"><SessionList onPick={closeDrawer} /></div>
          </>
        )}
        {showMain && <div className="min-w-0 flex-1"><Outlet /></div>}
        {onIndex && bp !== "mobile" && null}
        {session && sel && (
          bp === "desktop"
            ? <div className="w-[380px] shrink-0"><Inspector session={session} selId={sel.id} onClose={() => setState({ selected: null })} /></div>
            : <div className={cn("fixed z-40 shadow-2xl", bp === "mobile" ? "inset-x-0 bottom-0 h-[62dvh] rounded-t-panel border-t border-border" : "inset-y-0 right-0 w-[380px]")}><Inspector session={session} selId={sel.id} onClose={() => setState({ selected: null })} /></div>
        )}
      </div>
      {onIndex && bp === "mobile" && <DevSwitcher />}
    </TooltipProvider>
  );
}
