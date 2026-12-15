import { cva, type VariantProps } from "class-variance-authority";
import { cn } from "@/lib/utils";

const badge = cva("inline-flex items-center gap-1 rounded-chip px-1.5 text-[11px] leading-5 whitespace-nowrap", {
  variants: {
    tone: {
      muted: "border border-border text-ink-2",
      accent: "bg-accent-soft text-accent",
      run: "bg-run-soft text-run",
      need: "bg-need-soft text-need",
      done: "bg-done-soft text-done",
      fail: "bg-fail-soft text-fail",
      mono: "border border-border font-mono text-ink-2",
    },
  },
  defaultVariants: { tone: "muted" },
});

export function Badge({ className, tone, ...props }: React.ComponentProps<"span"> & VariantProps<typeof badge>) {
  return <span className={cn(badge({ tone }), className)} {...props} />;
}
