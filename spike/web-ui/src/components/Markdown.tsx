import { memo } from "react";
import { Streamdown } from "streamdown";
import { code } from "@/lib/highlight";

// 流式 markdown（Streamdown）：未闭合的代码块、列表、表格按未完成状态补全，不整段重解析。
// 安全：不渲染原始 HTML（skipHtml）；不使用 dangerouslySetInnerHTML。
function MarkdownImpl({ text, streaming = false }: { text: string; streaming?: boolean }) {
  return (
    <Streamdown className="md" mode={streaming ? "streaming" : "static"} isAnimating={streaming} skipHtml controls={{ code: { copy: true, download: false }, table: false }} plugins={{ code }}>
      {text}
    </Streamdown>
  );
}
export const Markdown = memo(MarkdownImpl);
