import { useEffect, useState } from "react";

// 手机 <768 单列；中等 768–1199 抽屉；桌面 ≥1200 三栏
export type Bp = "mobile" | "tablet" | "desktop";
const calc = (): Bp => (window.innerWidth >= 1200 ? "desktop" : window.innerWidth >= 768 ? "tablet" : "mobile");
export function useBreakpoint(): Bp {
  const [bp, setBp] = useState<Bp>(calc);
  useEffect(() => {
    const f = () => setBp(calc());
    window.addEventListener("resize", f);
    return () => window.removeEventListener("resize", f);
  }, []);
  return bp;
}
