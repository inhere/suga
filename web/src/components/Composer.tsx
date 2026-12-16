import { useEffect, useRef, useState, type ReactNode } from "react";
import { useQueryClient } from "@tanstack/react-query";
import { CircleStop, Send, SquarePen } from "lucide-react";
import { ApiError } from "@/api/client";
import { stopSession, sendMessage } from "@/api/query";
import { composerKind, isDeliverComposer, isWebComposer, normalizeSendResponse, turnActive, type ComposerKind } from "@/api/chat";
import type { FrontendState, HostField, SendMode } from "@/api/types";
import { errorMessage, zh } from "@/i18n/zh";
import { cn } from "@/lib/utils";
import { Button } from "@/components/ui/button";
import { Textarea } from "@/components/ui/textarea";

// 输入框（设计“屏幕与组件”10）：按会话头的宿主切换行为——
// none/web_self 在网页里跑回合；chat/web_other 投递给运行中会话；acp 投递并提示由客户端处理；
// 锁被占（发送得 session_busy 或显式 locked）显示锁定提示。回合中网页会话显示“插话”与“停止”（停止需确认）。
// 回车发送、Shift+回车换行；失败文字留在输入框；returned 提示且不回填；input_busy 提示且不清空。

export interface ComposerProps {
  sessionId: string;
  host?: HostField;
  state?: FrontendState;
  origin?: string;
  /** 会话锁被未登记的进程占着（suga run 回合中）。 */
  locked?: boolean;
  /** `steer_returned` notice 交回的文字（nonce 变化时放回输入框）。 */
  restoreText?: { nonce: number; text: string } | null;
  /** 投递模式发送成功后回调：页面据此显示“已送达，等待回合”占位。 */
  onDelivered?: (text: string, messageId?: string) => void;
  /** 测试或宿主扩展用的附加类名。 */
  className?: string;
}

export function Composer({
  sessionId,
  host,
  state,
  origin,
  locked,
  restoreText,
  onDelivered,
  className,
}: ComposerProps) {
  const qc = useQueryClient();
  const [text, setText] = useState("");
  const [sending, setSending] = useState(false);
  const [error, setError] = useState<{ code: string; message: string } | null>(null);
  const [notice, setNotice] = useState<string | null>(null);
  const [confirmStop, setConfirmStop] = useState(false);
  const [stopping, setStopping] = useState(false);
  const [originWarn, setOriginWarn] = useState(false);
  const originOk = useRef(false);
  const lastRestore = useRef(0);

  const busyLocked = locked || error?.code === "session_busy";
  const kind: ComposerKind = composerKind(host, busyLocked);
  const active = turnActive(state, host);
  const webMode = isWebComposer(kind);
  const deliverMode = isDeliverComposer(kind);
  const needsOriginConfirm = webMode && origin === "acp";

  // steer_returned：把退回的文字放回输入框（不触发重复发送）
  useEffect(() => {
    if (!restoreText || !restoreText.text) return;
    if (lastRestore.current === restoreText.nonce) return;
    lastRestore.current = restoreText.nonce;
    setText((prev) => (prev ? `${prev}\n${restoreText.text}` : restoreText.text));
  }, [restoreText]);

  // run 会话只读：不显示输入框与发送按钮，改为一行提示
  if (origin === "run") {
    return (
      <div className={cn("border-t border-border bg-background px-4 py-3 max-md:px-3", className)}>
        <p role="note" className="text-xs text-ink-3">
          {zh.chat.runReadOnly}
        </p>
      </div>
    );
  }

  const placeholder =
    kind === "none"
      ? zh.chat.placeholderResume
      : kind === "web_self"
        ? zh.chat.placeholderWeb
        : zh.chat.placeholderDeliver;

  const hint =
    kind === "locked"
      ? zh.chat.lockedHint
      : kind === "acp"
        ? zh.chat.acpHint
        : kind === "chat" || kind === "web_other"
          ? zh.chat.deliverHint
          : kind === "none"
            ? zh.chat.resumeHint
            : null;

  async function send(mode: SendMode, skipOrigin = false) {
    if (!text.trim() || sending) return;
    if (needsOriginConfirm && !originOk.current && !skipOrigin) {
      setOriginWarn(true);
      return;
    }
    setOriginWarn(false);
    setSending(true);
    setError(null);
    setNotice(null);
    const outgoing = text;
    try {
      const raw = await sendMessage(sessionId, { text: outgoing, mode });
      const out = normalizeSendResponse(raw, kind);
      if (deliverMode) {
        setText("");
        onDelivered?.(outgoing, out.messageId);
      } else if (out.disposition === "returned") {
        // 回合没收下但会在本回合结束后运行：提示，不放回输入框（避免同一条执行两次）
        setText("");
        setNotice(out.queueFull ? zh.chat.returnedQueueFull : zh.chat.returned);
      } else if (out.disposition === "steered") {
        setText("");
        setNotice(zh.chat.steered);
      } else {
        setText("");
      }
      originOk.current = false;
    } catch (e) {
      // 失败文字留在输入框，下方显示错误原因
      const err = e as ApiError;
      const code = err?.code ?? "internal";
      setError({ code, message: err?.message ?? String(e) });
      if (code === "host_changed") {
        void qc.invalidateQueries({ queryKey: ["session", sessionId] });
      }
    } finally {
      setSending(false);
    }
  }

  async function doStop() {
    if (stopping) return;
    setStopping(true);
    setError(null);
    try {
      await stopSession(sessionId);
      setConfirmStop(false);
      void qc.invalidateQueries({ queryKey: ["session", sessionId] });
    } catch (e) {
      const err = e as ApiError;
      setError({ code: err?.code ?? "internal", message: err?.message ?? String(e) });
    } finally {
      setStopping(false);
    }
  }

  const onKeyDown = (e: React.KeyboardEvent<HTMLTextAreaElement>) => {
    if (e.key === "Enter" && !e.shiftKey && !e.nativeEvent.isComposing) {
      e.preventDefault();
      void send("follow_up");
    }
  };

  const errorText = error ? errorMessage(error.code, error.message) : null;

  return (
    <div className={cn("border-t border-border bg-background px-4 pt-2.5 pb-3 max-md:px-3", className)}>
      {originWarn && (
        <div role="alert" className="mb-2 flex flex-wrap items-center gap-2 rounded-ctl border border-need/50 bg-need-soft px-3 py-1.5 text-xs text-ink-2">
          <span className="min-w-0 flex-1">{zh.chat.originWarn(origin ?? "")}</span>
          <Button
            size="xs"
            variant="warn"
            onClick={() => {
              originOk.current = true;
              void send("follow_up", true);
            }}
          >
            {zh.chat.sendAnyway}
          </Button>
          <Button size="xs" variant="ghost" onClick={() => setOriginWarn(false)}>
            {zh.chat.cancel}
          </Button>
        </div>
      )}
      {notice && (
        <p role="status" className="mb-1.5 text-xs text-ink-2">
          {notice}
        </p>
      )}
      {confirmStop && (
        <div role="alertdialog" aria-label={zh.chat.stopConfirmHint} className="mb-2 flex flex-wrap items-center gap-2 rounded-ctl border border-fail/40 bg-fail-soft px-3 py-1.5 text-xs">
          <span className="flex-1 text-ink-2">{zh.chat.stopConfirmHint}</span>
          <Button size="xs" variant="reject" disabled={stopping} onClick={() => void doStop()}>
            {zh.chat.confirmStop}
          </Button>
          <Button size="xs" variant="ghost" onClick={() => setConfirmStop(false)}>
            {zh.chat.cancel}
          </Button>
        </div>
      )}
      <div className="flex items-end gap-2">
        <Textarea
          aria-label={zh.conversation.you}
          placeholder={placeholder}
          value={text}
          onChange={(e) => setText(e.target.value)}
          onKeyDown={onKeyDown}
          rows={2}
          className="min-h-[46px] flex-1"
        />
        <div className="flex flex-col gap-1.5">
          <div className="flex items-center gap-1.5">
            <Button
              size="sm"
              disabled={sending || !text.trim()}
              onClick={() => void send("follow_up")}
            >
              <Send />
              {sending ? zh.chat.sending : zh.chat.send}
            </Button>
            {active && kind !== "locked" && (
              <Button
                size="sm"
                variant="outline"
                disabled={sending || !text.trim()}
                onClick={() => void send("steer")}
              >
                <SquarePen />
                {zh.chat.steer}
              </Button>
            )}
            {webMode && active && (
              <Button
                size="sm"
                variant="outline"
                aria-label={zh.chat.stop}
                onClick={() => setConfirmStop(true)}
              >
                <CircleStop />
                {zh.chat.stop}
              </Button>
            )}
          </div>
        </div>
      </div>
      {errorText && (
        <p role="alert" className="mt-1.5 text-xs text-fail">
          {errorText}
        </p>
      )}
      {hint && <p className="mt-1.5 text-xs text-ink-3">{hint}</p>}
    </div>
  );
}

/** 会话页底部使用的输入区（待答项卡片上方由页面自行排列）。 */
export function ComposerBar(props: ComposerProps & { before?: ReactNode }) {
  return (
    <div className="shrink-0">
      {props.before}
      <Composer {...props} />
    </div>
  );
}
