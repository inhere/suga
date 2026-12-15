import { useParams } from "@tanstack/react-router";
import { Copy } from "lucide-react";
import { useEntryBody } from "@/api/query";
import { zh } from "@/i18n/zh";
import { kb } from "@/lib/format";
import { bodyHash, sessionHash } from "@/layout/nav";
import { Button } from "@/components/ui/button";

export function BodyPage({ sessionId, seq }: { sessionId: string; seq: number }) {
  const bodyQ = useEntryBody(sessionId, seq);
  const data = bodyQ.data;
  const text = data?.content || data?.reasoning || "";
  const copy = () => {
    try {
      void navigator.clipboard?.writeText(text)?.catch(() => {});
    } catch {
      // 忽略
    }
  };
  return (
    <main id="main" tabIndex={-1} className="mx-auto max-w-[1100px] p-6 max-md:p-3">
      <div className="mb-3 flex flex-wrap items-center gap-2">
        <a href={sessionHash(sessionId, "conversation")} className="text-xs text-accent hover:underline">
          {zh.viewsExtra.backToSession}
        </a>
        <h1 className="m-0 text-base font-semibold">{zh.viewsExtra.bodyTitle(String(seq))}</h1>
        {data?.full_len !== undefined && <span className="font-mono text-xs text-ink-3">{kb(data.full_len)}</span>}
        {data?.truncated && <span className="text-xs text-need">{zh.viewsExtra.bodyTruncated}</span>}
        <span className="flex-1" />
        <Button size="sm" variant="ghost" onClick={copy} disabled={!text}>
          <Copy />
          {zh.copy}
        </Button>
      </div>
      {bodyQ.isLoading && <p className="text-sm text-ink-3">{zh.loading}</p>}
      {bodyQ.isError && <p className="text-sm text-fail">{(bodyQ.error as Error)?.message || zh.errors.internal}</p>}
      {data && (
        <pre className="rounded-panel border border-border bg-sunken p-3 font-mono text-sm leading-relaxed whitespace-pre-wrap">{text || zh.conversation.noOutput}</pre>
      )}
    </main>
  );
}

// 路由参数版本（TanStack Router 懒加载路由组件调用）
export function BodyRouteContent() {
  const { id, seq } = useParams({ strict: false }) as { id?: string; seq?: string };
  if (!id || !seq) return <p className="p-6 text-sm text-ink-3">{zh.errors.not_found}</p>;
  return <BodyPage sessionId={id} seq={Number(seq)} />;
}

export function bodyLink(id: string, seq: number | string): string {
  return bodyHash(id, seq);
}
