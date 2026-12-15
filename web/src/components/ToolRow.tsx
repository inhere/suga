import { useState } from "react";
import { useQueryClient } from "@tanstack/react-query";
import { Ban, ChevronDown, ChevronRight, CircleCheck, CircleX, FilePen, FileText, LoaderCircle, Search, SquareTerminal, Wrench } from "lucide-react";
import { getEntryBody, queryKeys } from "@/api/query";
import { zh } from "@/i18n/zh";
import { fmtMs, kb } from "@/lib/format";
import { cn } from "@/lib/utils";
import { selectEntry } from "@/layout/ui-store";
import { Badge } from "@/components/ui/badge";

// 工具行的展示模型：由对话模型（conversation-model.ts）从 entry + tool event 组装。
export interface ToolView {
  seq: number;
  name: string;
  argsText: string;
  result: string;
  isError: boolean;
  fullLen?: number;
  stub?: boolean;
  durationMs?: number;
  waitMs?: number;
  exitCode?: number;
  running?: boolean;
}

export function toolIcon(name: string) {
  if (name === "read_file" || name === "file_read") return <FileText className="size-3.5 text-k-read" />;
  if (name === "edit_file" || name === "write_file" || name === "file_edit" || name === "file_write") return <FilePen className="size-3.5 text-k-write" />;
  if (name === "shell_exec") return <SquareTerminal className="size-3.5 text-k-shell" />;
  if (name === "grep" || name === "file_grep" || name === "file_search") return <Search className="size-3.5 text-k-read" />;
  return <Wrench className="size-3.5 text-k-mark" />;
}

const PREVIEW_BYTES = 4096;

/** 字节安全的前 4KB 截断（按字符近似，避免截断代理对）。 */
export function previewText(text: string, limit = PREVIEW_BYTES): string {
  if (text.length <= limit) return text;
  return text.slice(0, limit);
}

/**
 * 工具行：图标、名称、参数摘要（Mono 截断）、状态、耗时。
 * 点击行在检查器里打开；行内展开前 4KB；失败行红色左边线并显示错误首行；
 * “展开全文”打开检查器并通过 /entries/{seq}/body 拉全文。
 */
export function ToolRow({ sessionId, tool }: { sessionId: string; tool: ToolView }) {
  const qc = useQueryClient();
  const [open, setOpen] = useState(false);
  const failed = tool.isError || (tool.exitCode ?? 0) !== 0;
  const result = tool.result ?? "";
  const first = result.split("\n")[0] ?? "";
  const fullLen = tool.fullLen ?? result.length;
  const big = tool.stub || tool.fullLen !== undefined && tool.fullLen > result.length || result.length > PREVIEW_BYTES;
  const statusText = tool.running ? zh.conversation.statusRunning : failed ? zh.conversation.statusFail : zh.conversation.statusOk;

  const openFull = () => {
    // 先请求全文（进入 TanStack Query 缓存），再选中检查器条目；检查器直接读缓存。
    void qc.prefetchQuery({ queryKey: queryKeys.body(sessionId, tool.seq), queryFn: () => getEntryBody(sessionId, tool.seq) });
    selectEntry(sessionId, tool.seq);
  };

  return (
    <div id={`item-${tool.seq}`} className={cn("my-0.5 rounded-ctl border border-transparent", failed && "border-l-2 border-l-fail", "hover:border-border hover:bg-card")}>
      <div className="flex items-center gap-2 px-2 py-1">
        <button
          type="button"
          aria-label={open ? zh.conversation.collapseResult : zh.conversation.expandResult}
          aria-expanded={open}
          onClick={() => setOpen(!open)}
          className="grid size-5 place-items-center text-ink-3 hover:text-foreground"
        >
          {open ? <ChevronDown className="size-3.5" /> : <ChevronRight className="size-3.5" />}
        </button>
        <button
          type="button"
          onClick={() => selectEntry(sessionId, tool.seq)}
          aria-label={`${tool.name}，${statusText}，${fmtMs(tool.durationMs ?? 0)}`}
          className="grid min-w-0 flex-1 grid-cols-[18px_auto_minmax(0,1fr)_auto_auto] items-center gap-2 text-left"
        >
          {toolIcon(tool.name)}
          <span className="font-mono text-xs">{tool.name}</span>
          <span className="truncate font-mono text-xs text-ink-3">{tool.argsText}</span>
          <span className="flex items-center gap-1 text-xs">
            {tool.waitMs ? <Badge tone="need">{zh.conversation.approvalWait(fmtMs(tool.waitMs))}</Badge> : null}
            {tool.running ? (
              <LoaderCircle className="size-3.5 pulse text-run" />
            ) : failed ? (
              <>
                <CircleX className="size-3.5 text-fail" />
                <span className="text-fail">{tool.exitCode ? zh.conversation.exitCode(tool.exitCode) : zh.conversation.statusFail}</span>
              </>
            ) : (
              <CircleCheck className="size-3.5 text-done" />
            )}
          </span>
          <span className="font-mono text-xs text-ink-3">{fmtMs(tool.durationMs ?? 0)}</span>
        </button>
      </div>
      {failed && !open && <div className="truncate px-9 pb-1 font-mono text-xs text-fail">{first}</div>}
      {open && (
        <div className="px-9 pb-2">
          <pre className={cn("max-h-56 overflow-auto rounded-ctl border border-border bg-sunken p-2.5 font-mono text-xs leading-relaxed whitespace-pre-wrap", big && "mask-b-from-70%")}>
            {previewText(result, PREVIEW_BYTES) || zh.conversation.noOutput}
          </pre>
          <div className="mt-1 flex items-center gap-3 text-xs text-ink-3">
            <span>{zh.conversation.first4KB}</span>
            {big && (
              <button type="button" className="text-accent hover:underline" onClick={openFull}>
                {zh.conversation.expandFull(kb(fullLen))}
              </button>
            )}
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
      <span className="text-fail">{icon === "deny" ? zh.conversation.denied : zh.conversation.interrupted}</span>
      <span className="truncate text-ink-2">{text}</span>
    </div>
  );
}
