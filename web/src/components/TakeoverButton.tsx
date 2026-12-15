import { useState } from "react";
import { useQueryClient } from "@tanstack/react-query";
import { ArrowRightLeft } from "lucide-react";
import { ApiError } from "@/api/client";
import { canTakeoverHost } from "@/api/chat";
import { takeoverSession } from "@/api/query";
import type { HostField } from "@/api/types";
import { errorMessage, zh } from "@/i18n/zh";
import { Button } from "@/components/ui/button";

// “接到网页”按钮（设计“屏幕与组件”2 与“接到网页”）：
// 只在 host 为 chat 或 web_other 且对方空闲（takeoverable）时显示；ACP 不提供。
// 点击后需确认，再 POST /takeover；成功后刷新会话头，BUSY 时显示“终端正在运行回合，结束后再接”。

export interface TakeoverButtonProps {
  sessionId: string;
  host: HostField | undefined;
  onDone?: () => void;
}

export function TakeoverButton(props: TakeoverButtonProps) {
  // 不显示时不进入内部组件，也就不会在无 QueryClient 的宿主里调用 useQueryClient
  if (!canTakeoverHost(props.host)) return null;
  return <TakeoverButtonInner {...props} />;
}

function TakeoverButtonInner({ sessionId, onDone }: TakeoverButtonProps) {
  const qc = useQueryClient();
  const [confirming, setConfirming] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  async function doTakeover() {
    if (busy) return;
    setBusy(true);
    setError(null);
    try {
      await takeoverSession(sessionId);
      setConfirming(false);
      void qc.invalidateQueries({ queryKey: ["session", sessionId] });
      void qc.invalidateQueries({ queryKey: ["sessions"] });
      onDone?.();
    } catch (e) {
      const err = e as ApiError;
      setError(errorMessage(err?.code, err?.message));
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="inline-flex flex-col items-end gap-1">
      {confirming ? (
        <div role="group" aria-label={zh.takeover.button} className="flex flex-wrap items-center justify-end gap-1.5 text-xs text-ink-2">
          <span>{zh.takeover.hint}</span>
          <Button size="xs" variant="warn" disabled={busy} onClick={() => void doTakeover()}>
            {zh.takeover.confirm}
          </Button>
          <Button size="xs" variant="ghost" onClick={() => setConfirming(false)}>
            {zh.takeover.cancel}
          </Button>
        </div>
      ) : (
        <Button size="sm" variant="outline" onClick={() => setConfirming(true)}>
          <ArrowRightLeft />
          {zh.takeover.button}
        </Button>
      )}
      {error && (
        <p role="alert" className="max-w-[320px] text-right text-xs text-fail">
          {error}
        </p>
      )}
    </div>
  );
}
