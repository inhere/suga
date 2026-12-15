import { useState } from "react";
import { Brain, Clock } from "lucide-react";
import type { DeliveryPlaceholder, LiveTool, StreamingMessage } from "@/api/chat";
import { zh } from "@/i18n/zh";
import { fmtMs } from "@/lib/format";
import { cn } from "@/lib/utils";
import { Markdown } from "@/components/Markdown";
import { Badge } from "@/components/ui/badge";

// 逐字回复区（设计“屏幕与组件”11）：宿主是本页时，正在生成的回复与思考显示在当前回合末尾。
// 逐字输出按 message_id 归并；落库条目到达（entries 事件）后由落库条目替换（hook 里 reconcile）。
// 工具行状态从“运行中”实时变为完成或失败，带计时。

function estimateTokens(text: string): number {
  return Math.max(1, Math.ceil(text.length / 4));
}

function Cursor() {
  return (
    <span aria-label={zh.chat.streamingCursor} className="pulse ml-0.5 inline-block h-4 w-1.5 rounded-sm bg-accent align-text-bottom">
      ▍
    </span>
  );
}

function StreamMessage({ msg }: { msg: StreamingMessage }) {
  const [open, setOpen] = useState(false);
  const hasReasoning = msg.reasoning.length > 0;
  const reasoningTokens = estimateTokens(msg.reasoning);
  return (
    <div data-message-id={msg.messageId} className="my-2 max-w-[72ch]">
      {hasReasoning && (
        <details
          className="my-1 text-[13px] text-ink-3"
          open={open}
          onToggle={(e) => setOpen((e.target as HTMLDetailsElement).open)}
        >
          <summary className="inline-flex cursor-pointer list-none items-center gap-1.5 hover:text-foreground">
            <Brain className="size-3.5" />
            {open ? zh.chat.thinkingStream : zh.chat.thinkingStreamTokens(reasoningTokens)}
          </summary>
          <div className="mt-1 ml-1 border-l-2 border-border py-1 pl-3 whitespace-pre-wrap">
            {msg.reasoning}
            {!msg.text && <Cursor />}
          </div>
        </details>
      )}
      {msg.text && (
        <div className="my-2">
          <Markdown text={msg.text} />
          <Cursor />
        </div>
      )}
    </div>
  );
}

function LiveToolRow({ tool }: { tool: LiveTool }) {
  const statusText =
    tool.status === "ok"
      ? zh.chat.liveTool.ok
      : tool.status === "error"
        ? zh.chat.liveTool.error
        : tool.status === "denied"
          ? zh.chat.liveTool.denied
          : zh.chat.liveTool.running;
  const tone = tool.status === "error" ? "fail" : tool.status === "ok" ? "done" : tool.status === "denied" ? "fail" : "run";
  return (
    <li className={cn("my-1 flex items-center gap-2 rounded-ctl border border-border bg-card px-2.5 py-1.5 text-[13px]", tool.status === "error" && "border-l-[3px] border-l-fail")}>
      <span className="font-mono font-semibold">{tool.name}</span>
      {tool.argsSummary && <span className="min-w-0 flex-1 truncate font-mono text-xs text-ink-3">{tool.argsSummary}</span>}
      <Badge tone={tone}>{statusText}</Badge>
      {tool.durationMs !== undefined && <span className="font-mono text-xs text-ink-3">{fmtMs(tool.durationMs)}</span>}
    </li>
  );
}

export function StreamingTurn({ streaming, tools }: { streaming: StreamingMessage[]; tools: LiveTool[] }) {
  if (!streaming.length && !tools.length) return null;
  return (
    <div className="px-6 pb-4 max-md:px-3" data-testid="streaming-turn">
      {tools.length > 0 && (
        <ul aria-label={zh.timeline.kind.tool} className="list-none p-0">
          {tools.map((t) => (
            <LiveToolRow key={t.callId} tool={t} />
          ))}
        </ul>
      )}
      {streaming.map((m) => (
        <StreamMessage key={m.messageId} msg={m} />
      ))}
    </div>
  );
}

/** 投递占位：发送后显示“已送达，等待回合”，匹配条目后由页面移除，120s 未出现标“未在记录中出现”。 */
export function DeliveryPlaceholders({ items }: { items: DeliveryPlaceholder[] }) {
  if (!items.length) return null;
  return (
    <div className="px-6 pb-2 max-md:px-3">
      {items.map((p) => (
        <div key={p.key} role="status" className="my-1.5 flex max-w-[72ch] items-center gap-2 rounded-panel border border-dashed border-border px-3 py-1.5 text-xs text-ink-3">
          <Clock className="size-3 shrink-0" />
          <span>{p.status === "timeout" ? zh.chat.deliveredMissing : zh.chat.deliveredWaiting}</span>
        </div>
      ))}
    </div>
  );
}
