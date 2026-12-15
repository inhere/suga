import { useEffect, useMemo, useRef } from "react";
import { useParams } from "@tanstack/react-router";
import { getSession } from "@/data/mock";
import { useStore } from "@/store";
import { useBreakpoint } from "@/lib/media";
import { Conversation } from "@/components/Conversation";
import { Composer } from "@/components/Composer";
import { PendingCards } from "@/components/PendingCards";
import { SessionHeader } from "@/components/SessionHeader";
import { DevSwitcher } from "@/components/DevSwitcher";
import { Timeline } from "@/views/Timeline";
import { Issues } from "@/views/Issues";
import { ContextView } from "@/views/Context";
import { AnalysisView } from "@/views/Analysis";
import { EnvView } from "@/views/Env";

export function SessionPage() {
  const { id, view } = useParams({ strict: false }) as { id: string; view: string };
  const bp = useBreakpoint();
  useStore((s) => s.rev);
  const session = useMemo(() => getSession(id), [id]);
  const override = useStore((s) => s.hostOverride[id]);
  const live = useStore((s) => s.live[id]);
  const delivered = useStore((s) => s.delivered[id]);
  const scroller = useRef<HTMLDivElement>(null);
  const lastLen = live?.[live.length - 1]?.segs.map((s) => (s.t === "text" ? s.text.length : 1)).join(",");
  // 对话视图：新内容到来时滚到底
  useEffect(() => {
    if (view === "conversation" && scroller.current) scroller.current.scrollTop = scroller.current.scrollHeight;
  }, [id, view, lastLen, live?.length, delivered?.length, live?.[live.length - 1]?.think.length]);

  if (!session) return <div className="grid h-full place-items-center text-ink-3">找不到这个会话。</div>;
  const host = override ?? session.meta.host;
  return (
    <div className="flex h-full min-h-0 flex-col">
      <SessionHeader session={session} host={host} view={view} bp={bp} />
      <div ref={scroller} className="min-h-0 flex-1 overflow-auto" tabIndex={-1}>
        <main className="mx-auto max-w-[1100px]" id="main">
          {view === "conversation" && <Conversation session={session} />}
          {view === "timeline" && <Timeline session={session} />}
          {view === "issues" && <Issues session={session} />}
          {view === "context" && <ContextView session={session} />}
          {view === "analysis" && <AnalysisView session={session} />}
          {view === "env" && <EnvView />}
        </main>
      </div>
      <PendingCards sid={id} />
      <Composer meta={session.meta} host={host} />
      <DevSwitcher sid={id} host={host} />
    </div>
  );
}
