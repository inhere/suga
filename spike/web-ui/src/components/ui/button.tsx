import { Button as ButtonPrimitive } from "@base-ui/react/button";
import { cva, type VariantProps } from "class-variance-authority";
import { cn } from "@/lib/utils";

// shadcn/ui（Base UI 底座）Button。颜色全部取语义变量（index.css 映射到 tokens），不写死色值。
export const buttonVariants = cva(
  "inline-flex shrink-0 items-center justify-center gap-1.5 rounded-ctl border border-transparent text-[13px] font-medium whitespace-nowrap transition-colors duration-150 outline-none select-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-1 focus-visible:ring-offset-background disabled:pointer-events-none disabled:opacity-45 [&_svg]:pointer-events-none [&_svg]:shrink-0 [&_svg:not([class*='size-'])]:size-3.5",
  {
    variants: {
      variant: {
        default: "bg-primary text-primary-foreground hover:brightness-110",
        outline: "border-border bg-card text-foreground/80 hover:text-foreground hover:border-line-strong",
        ghost: "text-muted-foreground hover:bg-muted hover:text-foreground",
        allow: "bg-done-soft text-done border-done/40 hover:brightness-125",
        reject: "bg-fail-soft text-fail border-fail/40 hover:brightness-125",
        choice: "bg-muted text-foreground border-border hover:border-line-strong",
        warn: "bg-need text-[#231700] font-semibold hover:brightness-110",
      },
      size: { default: "h-8 px-3", sm: "h-7 px-2.5 text-xs", xs: "h-6 px-2 text-xs", icon: "size-8", "icon-sm": "size-7" },
    },
    defaultVariants: { variant: "default", size: "default" },
  },
);

export function Button({ className, variant, size, ...props }: ButtonPrimitive.Props & VariantProps<typeof buttonVariants>) {
  return <ButtonPrimitive data-slot="button" className={cn(buttonVariants({ variant, size }), className)} {...props} />;
}
