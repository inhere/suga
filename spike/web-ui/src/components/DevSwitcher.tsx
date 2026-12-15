import { useState } from "react";
import { Wrench } from "lucide-react";
import type { Host } from "@/types";
import { hostLabel } from "@/i18n";
import { setState, useStore } from "@/store";

const hosts: Host[] = ["none", "web_self", "chat", "web_other", "acp", "locked"];

// 开发用切换器（页面角落）：切当前会话的 host，观察输入框、提示与“接到网页”的变化；并可强制 409 input_busy
export function DevSwitcher({ sid, host }: { sid?: string; host?: Host }) {
  const [open, setOpen] = useState(false);
  const busy = useStore((s) => s.simBusy);
  return (
    <div className="fixed bottom-3 left-3 z-30 text-xs max-md:right-3 max-md:bottom-28 max-md:left-auto">
      {open ? (
        <div className="grid w-60 gap-2 rounded-panel border border-border bg-popover p-3 shadow-xl">
          <div className="flex items-center"><b>开发 · 模拟宿主</b><button className="ml-auto text-ink-3 hover:text-foreground" onClick={() => setOpen(false)} aria-label="收起开发面板">×</button></div>
          <label className="grid gap-1">当前会话的 host
            <select disabled={!sid} value={host ?? "none"} onChange={(e) => sid && setState((s) => ({ hostOverride: { ...s.hostOverride, [sid]: e.target.value as Host } }))} className="h-7 rounded-ctl border border-border bg-sunken px-1.5 text-foreground">
              {hosts.map((h) => <option key={h} value={h}>{h === "locked" ? "锁被占（session_busy）" : `${h} · ${hostLabel[h]}`}</option>)}
            </select>
          </label>
          <label className="flex items-center gap-2"><input type="checkbox" className="accent-[var(--accent)]" checked={busy} onChange={(e) => setState({ simBusy: e.target.checked })} />下次发送返回 409 input_busy</label>
          <p className="text-ink-3">web_self 下点“发送”可看逐字输出与审批卡片；回合结束后约 2.5 秒的收尾窗口内发送也会得到 input_busy。</p>
        </div>
      ) : (
        <button onClick={() => setOpen(true)} className="flex h-8 items-center gap-1.5 rounded-full border border-border bg-popover px-3 text-ink-2 shadow-lg hover:text-foreground"><Wrench className="size-3.5" />开发</button>
      )}
    </div>
  );
}
