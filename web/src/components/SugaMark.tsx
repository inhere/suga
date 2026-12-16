// suga 符号「内核」：两段圆弧组成的 s 绕琥珀色内核点旋转对称（定稿几何见 docs/images/brand/README.md）。
// 弧线用当前主题的强调色（浅色 #4D52C9 / 深色 #8F93F5），内核点固定琥珀色；viewBox 紧贴墨迹。
export function SugaMark({ className }: { className?: string }) {
  return (
    <svg viewBox="138 52 236 408" className={className} aria-hidden="true" focusable="false">
      <path
        d="M 336.81 140.59 A 86 86 0 1 0 183.92 216.91 M 328.08 295.09 A 86 86 0 1 1 175.19 371.41"
        fill="none"
        stroke="var(--accent)"
        strokeWidth={64}
        strokeLinecap="round"
      />
      <circle cx={256} cy={256} r={36} fill="#F2A93B" />
    </svg>
  );
}
