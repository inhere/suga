import { Archive, CircleCheck, CircleX, Hand, LoaderCircle } from "lucide-react";
import { statusLabel } from "@/i18n/zh";
import { cn } from "@/lib/utils";

// 状态：颜色 + 图标 + 文字（状态不只靠颜色）。覆盖会话列表与会话头的全部状态。
export type UiStatus = "running" | "need" | "idle" | "done" | "fail" | "archived";

const cfg: Record<UiStatus, { Icon: typeof CircleX; cls: string }> = {
  running: { Icon: LoaderCircle, cls: "text-run" },
  need: { Icon: Hand, cls: "text-need" },
  idle: { Icon: CircleCheck, cls: "text-ink-3" },
  done: { Icon: CircleCheck, cls: "text-done" },
  fail: { Icon: CircleX, cls: "text-fail" },
  archived: { Icon: Archive, cls: "text-ink-3" },
};

export function normalizeStatus(status: string | undefined | null): UiStatus {
  switch (status) {
    case "running":
      return "running";
    case "need":
    case "waiting":
      return "need";
    case "archived":
      return "archived";
    case "fail":
    case "failed":
    case "error":
      return "fail";
    case "done":
    case "completed":
      return "done";
    default:
      return "idle";
  }
}

export function StatusIcon({ status, className }: { status: string; className?: string }) {
  const s = normalizeStatus(status);
  const { Icon, cls } = cfg[s];
  return <Icon aria-label={statusLabel(s)} className={cn("size-3.5 shrink-0", cls, s === "running" && "pulse", className)} />;
}

export function StatusPill({ status }: { status: string }) {
  const s = normalizeStatus(status);
  const bg = {
    running: "bg-run-soft text-run",
    need: "bg-need-soft text-need",
    idle: "bg-muted text-ink-2",
    done: "bg-done-soft text-done",
    fail: "bg-fail-soft text-fail",
    archived: "bg-muted text-ink-3",
  }[s];
  return (
    <span className={cn("inline-flex items-center gap-1.5 rounded-full px-2.5 py-0.5 text-xs whitespace-nowrap", bg)}>
      <StatusIcon status={s} className="size-3" />
      {statusLabel(s)}
    </span>
  );
}
