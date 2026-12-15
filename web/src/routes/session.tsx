import { useEffect, useRef } from "react";
import { useParams, useSearch } from "@tanstack/react-router";
import { useQueryClient } from "@tanstack/react-query";
import { useIssues, useSession } from "@/api/query";
import { hostInfo, type HostField, type NoticePayload } from "@/api/types";
import { returnedSteerTexts, useDeliveryPlaceholders } from "@/api/chat";
import { zh } from "@/i18n/zh";
import { useBreakpoint } from "@/lib/media";
import { useUi } from "@/layout/ui-store";
import { useSessionStream } from "@/layout/use-session-stream";
import { isViewName, type ViewName } from "@/layout/nav";
import { SessionHeader } from "@/components/SessionHeader";
import { Conversation } from "@/components/Conversation";
import { Composer } from "@/components/Composer";
import { PendingCards } from "@/components/PendingCards";
import { DeliveryPlaceholders, StreamingTurn } from "@/components/StreamingTurn";
import { Timeline } from "@/views/Timeline";
import { Issues } from "@/views/Issues";
import { ContextView } from "@/views/Context";
import { AnalysisView } from "@/views/Analysis";
import { EnvView } from "@/views/Env";

// 会话详情路由（#/s/$id/$view）：会话头 + 当前视图；实时流（自动刷新打开时）驱动条目/事件增量、
// 宿主与阶段状态，并在 events 事件到达时刷新问题与时间线。
// 对话视图底部是待答项卡片 + 输入框（T18）；逐字区与投递占位在落库条目/匹配到达后替换。

function noticeLine(n: NoticePayload & { key?: number }): string {
  if (n.text) return n.text;
  return zh.chat.notice[n.kind] ?? n.kind;
}

export default function SessionRoute() {
  const { id, view } = useParams({ strict: false }) as { id?: string; view?: string };
  const search = useSearch({ strict: false }) as { ev?: string };
  if (!id) return <p className="p-6 text-sm text-ink-3">{zh.errors.not_found}</p>;
  const v: ViewName = isViewName(view) ? view : "conversation";
  return <SessionPage sessionId={id} view={v} ev={search?.ev} />;
}

export function SessionPage({ sessionId, view, ev }: { sessionId: string; view: ViewName; ev?: string }) {
  const bp = useBreakpoint();
  const qc = useQueryClient();
  const sessionQ = useSession(sessionId);
  const issuesQ = useIssues(sessionId, false);
  const autoRefresh = useUi((s) => s.autoRefresh);
  const stream = useSessionStream(sessionId, autoRefresh);
  const scroller = useRef<HTMLDivElement>(null);
  const delivery = useDeliveryPlaceholders();

  const session = sessionQ.data;
  const host: HostField | undefined = stream.host ?? session?.host;
  // 页面阶段以 stream 里 session 事件的 State 为准
  const state = stream.state ?? hostInfo(session?.host).frontend;

  // 投递占位：新条目里有 [来自 web] 前缀且正文相同（或 message_id 相同）时替换占位
  useEffect(() => {
    delivery.resolve(stream.liveEntries);
  }, [stream.liveEntries, delivery.resolve]);

  // steer_returned notice 交回的文字：取最近一条
  let restoreText: { nonce: number; text: string } | null = null;
  for (let i = stream.notices.length - 1; i >= 0; i--) {
    const n = stream.notices[i];
    const texts = returnedSteerTexts(n);
    if (texts.length) {
      restoreText = { nonce: n.key, text: texts.join("\n") };
      break;
    }
  }

  // 对话视图：流来新条目/逐字/工具行时滚到底
  const streamingChars = stream.streaming.reduce((n, m) => n + m.reasoning.length + m.text.length, 0);
  const combo = `${stream.liveEntries.length}:${stream.liveEvents.length}:${streamingChars}:${stream.liveTools.length}:${delivery.placeholders.length}`;
  useEffect(() => {
    if (view === "conversation" && scroller.current) scroller.current.scrollTop = scroller.current.scrollHeight;
  }, [view, combo]);

  if (sessionQ.isLoading) return <p className="p-6 text-sm text-ink-3">{zh.loading}</p>;
  if (sessionQ.isError || !session) {
    return (
      <main id="main" className="p-6 text-sm text-ink-2">
        <p className="text-fail">{(sessionQ.error as Error)?.message || zh.errors.not_found}</p>
      </main>
    );
  }

  const refresh = () => {
    void qc.invalidateQueries({ queryKey: ["session", sessionId] });
    void qc.invalidateQueries({ queryKey: ["entries", sessionId] });
    void qc.invalidateQueries({ queryKey: ["events", sessionId] });
    void qc.invalidateQueries({ queryKey: ["issues", sessionId] });
    void qc.invalidateQueries({ queryKey: ["timeline", sessionId] });
    void qc.invalidateQueries({ queryKey: ["trace", sessionId] });
    void qc.invalidateQueries({ queryKey: ["env", sessionId] });
  };

  return (
    <div className="flex h-full min-h-0 flex-col">
      <SessionHeader
        session={session}
        view={view}
        issuesTotal={issuesQ.data?.total ?? 0}
        host={host ?? "none"}
        state={state}
        bp={bp}
        onRefresh={refresh}
      />
      <div ref={scroller} className="min-h-0 flex-1 overflow-auto" tabIndex={-1}>
        <main id="main" tabIndex={-1} className="mx-auto w-full max-w-[1100px]">
          {view === "conversation" && (
            <>
              <Conversation sessionId={sessionId} extraEntries={stream.liveEntries} extraEvents={stream.liveEvents} />
              <StreamingTurn streaming={stream.streaming} tools={stream.liveTools} />
              <DeliveryPlaceholders items={delivery.placeholders} />
            </>
          )}
          {view === "timeline" && <Timeline sessionId={sessionId} ev={ev} />}
          {view === "issues" && <Issues sessionId={sessionId} />}
          {view === "context" && <ContextView sessionId={sessionId} />}
          {view === "analysis" && <AnalysisView sessionId={sessionId} />}
          {view === "env" && <EnvView sessionId={sessionId} />}
        </main>
      </div>
      {view === "conversation" && (
        <div className="shrink-0">
          {stream.notices.length > 0 && (
            <div className="max-h-24 overflow-auto border-t border-border bg-card/60 px-4 py-1.5 text-xs text-ink-3 max-md:px-3">
              {stream.notices.map((n) => (
                <div key={n.key} role="status" data-notice={n.kind}>
                  {noticeLine(n)}
                </div>
              ))}
            </div>
          )}
          <PendingCards sessionId={sessionId} items={stream.pending} />
          <Composer
            sessionId={sessionId}
            host={host}
            state={state}
            origin={session.origin}
            restoreText={restoreText}
            onDelivered={(text, messageId) => delivery.add(text, messageId)}
          />
        </div>
      )}
    </div>
  );
}
