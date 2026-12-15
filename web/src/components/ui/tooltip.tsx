import * as React from "react";
import { Tooltip as TooltipPrimitive } from "@base-ui/react/tooltip";

export const TooltipProvider = TooltipPrimitive.Provider;

// 悬停提示：用于脊线节点的“模型调用失败 1 次，重试 2 次”等
export function Tip({ text, children }: { text: string; children: React.ReactElement }) {
  return (
    <TooltipPrimitive.Root>
      <TooltipPrimitive.Trigger render={children} />
      <TooltipPrimitive.Portal>
        <TooltipPrimitive.Positioner sideOffset={6}>
          <TooltipPrimitive.Popup className="z-[60] max-w-xs rounded-ctl border border-border bg-popover px-2.5 py-1.5 text-xs text-popover-foreground shadow-lg">
            {text}
          </TooltipPrimitive.Popup>
        </TooltipPrimitive.Positioner>
      </TooltipPrimitive.Portal>
    </TooltipPrimitive.Root>
  );
}
