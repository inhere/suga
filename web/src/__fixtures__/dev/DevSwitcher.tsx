import { useState } from "react";
import { Wrench } from "lucide-react";
import type { HostKind } from "@/api/types";
import { hostLabel } from "@/i18n/zh";

// 开发用切换器：只在 import.meta.env.DEV 下由根路由渲染（正式构建不出现）。
// 切换当前会话的 host 与“下次发送返回 409 input_busy”，用于本地演示宿主分支。

const hosts: HostKind[] = ["none", "web_self", "chat", "web_other", "acp"];

export interface DevSwitcherProps {
  host: HostKind;
  onHostChange: (host: HostKind) => void;
  simBusy: boolean;
  onSimBusyChange: (busy: boolean) => void;
}

export default function DevSwitcher({ host, onHostChange, simBusy, onSimBusyChange }: DevSwitcherProps) {
  const [open, setOpen] = useState(false);
  return (
    <div className="fixed bottom-3 left-3 z-30 text-xs max-md:right-3 max-md:bottom-28 max-md:left-auto">
      {open ? (
        <div className="grid w-60 gap-2 rounded-panel border border-border bg-popover p-3 shadow-xl">
          <div className="flex items-center">
            <b>开发 · 模拟宿主</b>
            <button className="ml-auto text-ink-3 hover:text-foreground" onClick={() => setOpen(false)} aria-label="收起开发面板">
              ×
            </button>
          </div>
          <label className="grid gap-1">
            当前会话的 host
            <select
              value={host}
              onChange={(e) => onHostChange(e.target.value as HostKind)}
              className="h-7 rounded-ctl border border-border bg-sunken px-1.5 text-foreground"
            >
              {hosts.map((h) => (
                <option key={h} value={h}>
                  {h} · {hostLabel(h)}
                </option>
              ))}
            </select>
          </label>
          <label className="flex items-center gap-2">
            <input
              type="checkbox"
              className="accent-[var(--accent)]"
              checked={simBusy}
              onChange={(e) => onSimBusyChange(e.target.checked)}
            />
            下次发送返回 409 input_busy
          </label>
        </div>
      ) : (
        <button
          onClick={() => setOpen(true)}
          className="flex h-8 items-center gap-1.5 rounded-full border border-border bg-popover px-3 text-ink-2 shadow-lg hover:text-foreground"
        >
          <Wrench className="size-3.5" />
          开发
        </button>
      )}
    </div>
  );
}
