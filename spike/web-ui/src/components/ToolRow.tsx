import { useState } from "react";
import { Ban, ChevronDown, ChevronRight, CircleCheck, CircleX, FilePen, FileText, LoaderCircle, Search, SquareTerminal, Wrench } from "lucide-react";
import type { ToolCall } from "@/types";
import { fmtMs, kb } from "@/lib/format";
import { cn } from "@/lib/utils";
import { setState, useStore } from "@/store";
import { Badge } from "@/components/ui/badge";

export function toolIcon(name: string) {
  if (name === "read_file") return <FileText className="size-3.5 text-k-read" />;
  if (name === "edit_file" || name === "write_file") return <FilePen className="size-3.5 text-k-write" />;
  if (name === "shell_exec") return <SquareTerminal className="size-3.5 text-k-shell" />;
  if (name === "grep") return <Search className="size-3.5 text-k-read" />;
  return <Wrench className="size-3.5 text-k-mark" />;
}

// 工具行：图标、名称、参数摘要（Mono 截断）、状态、耗时。点击在检查器里打开；展开看前 4KB；失败的红色左边线并显示错误首行。
export function ToolRow({ sid, t }: { sid: string; t: ToolCall }) {
  const sel = useStore((s) => s.selected);
  const [open, setOpen] = useState(false);
  const failed = t.status === "error" || (t.exitCode ?? 0) !== 0;
  const selected = sel?.sid === sid && sel.id === t.id;
  const first = (t.error ?? t.result).split("\n")[0];
  const lines = t.result.split("\n").length;
  const big = (t.fullLen ?? 0) > 4096 || lines > 24;
  return (
    <div id={`item-${t.id}`} className={cn("my-0.5 rounded-ctl border border-transparent", failed && "border-l-2 border-l-fail", selected ? "border-accent/40 bg-accent-soft" : "hover:border-border hover:bg-card")}>
      <div className="flex items-center gap-2 px-2 py-1">
        <button type="button" aria-label={open ? "收起结果" : "展开结果"} aria-expanded={open} onClick={() => setOpen(!open)} className="grid size-5 place-items-center text-ink-3 hover:text-foreground">
          {open ? <ChevronDown className="size-3.5" /> : <ChevronRight className="size-3.5" />}
        </button>
        <button type="button" onClick={() => setState({ selected: { sid, id: t.id } })} aria-label={`${t.name}，${t.status === "ok" && !failed ? "成功" : failed ? "失败" : "运行中"}，${fmtMs(t.ms)}`} className="grid min-w-0 flex-1 grid-cols-[18px_auto_minmax(0,1fr)_auto_auto] items-center gap-2 text-left">
          {toolIcon(t.name)}
          <span className="font-mono text-xs">{t.name}</span>
          <span className="truncate font-mono text-xs text-ink-3">{t.args}</span>
          <span className="flex items-center gap-1 text-xs">
            {t.waitMs ? <Badge tone="need">审批 {fmtMs(t.waitMs)}</Badge> : null}
            {t.status === "running" ? <LoaderCircle className="size-3.5 pulse text-run" /> : failed ? <><CircleX className="size-3.5 text-fail" /><span className="text-fail">{t.exitCode ? `退出码 ${t.exitCode}` : "失败"}</span></> : <CircleCheck className="size-3.5 text-done" />}
          </span>
          <span className="font-mono text-xs text-ink-3">{fmtMs(t.ms)}</span>
        </button>
      </div>
      {failed && !open && <div className="truncate px-9 pb-1 font-mono text-xs text-fail">{first}</div>}
      {open && (
        <div className="px-9 pb-2">
          <pre className={cn("max-h-56 overflow-auto rounded-ctl border border-border bg-sunken p-2.5 font-mono text-xs leading-relaxed whitespace-pre-wrap", big && "mask-b-from-70%")}>{t.result || "（无输出）"}</pre>
          <div className="mt-1 flex items-center gap-3 text-xs text-ink-3">
            <span>前 4KB</span>
            {big && <button type="button" className="text-accent hover:underline" onClick={() => setState({ selected: { sid, id: t.id } })}>展开全文（共 {kb(t.fullLen ?? t.result.length)}）</button>}
          </div>
        </div>
      )}
    </div>
  );
}

export function DeniedRow({ tool, text, icon = "deny" }: { tool: string; text: string; icon?: "deny" | "stop" }) {
  return (
    <div className="my-0.5 flex items-center gap-2 rounded-ctl border-l-2 border-l-fail bg-fail-soft/40 px-3 py-1 text-xs">
      <Ban className="size-3.5 text-fail" />
      <span className="font-mono">{tool}</span>
      <span className="text-fail">{icon === "deny" ? "被拒绝" : "被中断"}</span>
      <span className="truncate text-ink-2">{text}</span>
    </div>
  );
}
