import { memo } from "react";
import { Streamdown, defaultRehypePlugins, type Components } from "streamdown";
import { code } from "@/lib/highlight";

// 流式 markdown（Streamdown）：逐字输出时未闭合的代码块、列表、表格按未完成状态显示。
// 安全：不使用原始 HTML 注入；在 rehypeRaw 之前把原始 HTML 节点降为纯文本（不渲染 <script>/<img onerror>）；
// 自定义 a/img 组件只放行同源与 http/https，图片只允许同源，外部图片不加载（显示占位文字）。

const ALLOWED_SCHEMES = /^(https?:)?\/\//i;

/** 判断 URL 是否允许作为链接：相对路径、同源或 http/https。 */
export function safeLinkUrl(raw: string | undefined | null): string | null {
  if (!raw) return null;
  const url = raw.trim();
  if (!url) return null;
  if (url.startsWith("#") || url.startsWith("/") || url.startsWith("./") || url.startsWith("../")) {
    // 协议相对 //host 是外部地址，仍按 http/https 处理但不允许 javascript:
    return url.startsWith("//") ? `https:${url}` : url;
  }
  if (ALLOWED_SCHEMES.test(url)) {
    try {
      const u = new URL(url.startsWith("//") ? `https:${url}` : url);
      return u.protocol === "http:" || u.protocol === "https:" ? u.toString() : null;
    } catch {
      return null;
    }
  }
  // 其它协议（javascript:、data:、vbscript:、file: 等）一律拒绝
  if (/^[a-z][a-z0-9+.-]*:/i.test(url)) return null;
  return url;
}

/** 图片 URL：只放行同源（相对路径与当前 origin 的 http/https），外部图片返回 null。 */
export function safeImageUrl(raw: string | undefined | null): string | null {
  if (!raw) return null;
  const url = raw.trim();
  if (!url) return null;
  if (url.startsWith("#") || url.startsWith("/") || url.startsWith("./") || url.startsWith("../")) {
    if (url.startsWith("//")) return null;
    return url;
  }
  if (/^(https?:)?\/\//i.test(url)) {
    try {
      const u = new URL(url.startsWith("//") ? `https:${url}` : url);
      if (typeof window !== "undefined" && u.origin === window.location.origin) return u.toString();
      return null;
    } catch {
      return null;
    }
  }
  if (/^[a-z][a-z0-9+.-]*:/i.test(url)) return null;
  return url;
}

/** 传给 Streamdown 的 urlTransform（仅文档与测试用）：key 为 src 时按图片规则，其余按链接规则。 */
export function safeUrlTransform(url: string, key: string): string {
  if (key === "src") return safeImageUrl(url) ?? "";
  return safeLinkUrl(url) ?? "";
}

/** 把所有 raw（原始 HTML）节点转成纯文本，避免渲染原始 HTML。 */
interface HastNode {
  type?: string;
  value?: string;
  children?: HastNode[];
}
function rehypeRawToText() {
  return (tree: HastNode) => {
    const walk = (node: HastNode) => {
      if (!node.children) return;
      const next: HastNode[] = [];
      for (const child of node.children) {
        if (child.type === "raw") {
          next.push({ type: "text", value: child.value ?? "" });
          continue;
        }
        walk(child);
        next.push(child);
      }
      node.children = next;
    };
    walk(tree);
  };
}

const components: Components = {
  a({ href, children, node: _node, ...props }) {
    const safe = safeLinkUrl(href);
    if (!safe) return <span>{children}</span>;
    const external = /^https?:\/\//i.test(safe);
    return (
      <a href={safe} {...props} {...(external ? { target: "_blank", rel: "noopener noreferrer" } : {})}>
        {children}
      </a>
    );
  },
  img({ src, alt, node: _node, ...props }) {
    const safe = safeImageUrl(src);
    if (!safe) {
      return (
        <span data-external-image="blocked" className="inline-flex items-center rounded-chip border border-border px-1.5 font-mono text-xs text-ink-3">
          {alt || "图片未加载"}
        </span>
      );
    }
    return <img src={safe} alt={alt ?? ""} {...props} />;
  },
};

function MarkdownImpl({ text, streaming = false }: { text: string; streaming?: boolean }) {
  return (
    <Streamdown
      className="md"
      mode={streaming ? "streaming" : "static"}
      isAnimating={streaming}
      rehypePlugins={[rehypeRawToText, ...Object.values(defaultRehypePlugins)]}
      components={components}
      controls={{ code: { copy: true, download: false }, table: false }}
      plugins={{ code }}
    >
      {text}
    </Streamdown>
  );
}

export const Markdown = memo(MarkdownImpl);
