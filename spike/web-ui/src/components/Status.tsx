import { CircleCheck, CircleX, Hand, LoaderCircle } from "lucide-react";
import type { Status } from "@/types";
import { statusLabel } from "@/i18n";
import { cn } from "@/lib/utils";

// 状态：颜色 + 图标 + 文字（状态不只靠颜色）
const cfg: Record<Status, { Icon: typeof CircleX; cls: string }> = {
  running: { Icon: LoaderCircle, cls: "text-run" },
  need: { Icon: Hand, cls: "text-need" },
  done: { Icon: CircleCheck, cls: "text-done" },
  fail: { Icon: CircleX, cls: "text-fail" },
};

export function StatusIcon({ status, className }: { status: Status; className?: string }) {
  const { Icon, cls } = cfg[status];
  return <Icon aria-label={statusLabel[status]} className={cn("size-3.5 shrink-0", cls, status === "running" && "pulse", className)} />;
}

export function StatusPill({ status }: { status: Status }) {
  const bg = { running: "bg-run-soft text-run", need: "bg-need-soft text-need", done: "bg-done-soft text-done", fail: "bg-fail-soft text-fail" }[status];
  return (
    <span className={cn("inline-flex items-center gap-1.5 rounded-full px-2.5 py-0.5 text-xs whitespace-nowrap", bg)}>
      <StatusIcon status={status} className="size-3" />
      {statusLabel[status]}
    </span>
  );
}
