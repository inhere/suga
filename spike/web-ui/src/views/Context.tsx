import type { Session } from "@/types";
import { fmtTok } from "@/lib/format";

// 上下文视图（简化版）：每回合一条上下文组成条 + 每次模型调用的输入/缓存/输出柱。
// 分类沿用旧页面；各段占比是按回合序号造的假数据。
const segs = [
  { k: "系统提示", w: 12, c: "var(--accent)" }, { k: "工具定义", w: 14, c: "var(--read)" }, { k: "环境", w: 3, c: "var(--mark)" },
  { k: "规则", w: 4, c: "var(--write)" }, { k: "记忆索引", w: 3, c: "var(--agent)" }, { k: "skills", w: 4, c: "var(--shell)" },
  { k: "追加提示", w: 2, c: "var(--model)" }, { k: "延迟工具", w: 2, c: "var(--run)" }, { k: "交接摘要", w: 0, c: "var(--need)" },
  { k: "历史", w: 0, c: "var(--ink-3)" }, { k: "hook 注入", w: 1, c: "var(--fail)" }, { k: "本轮输入", w: 2, c: "var(--done)" },
];

export function ContextView({ session }: { session: Session }) {
  return (
    <div className="px-6 py-4 max-md:px-3">
      <div className="mb-4 flex flex-wrap gap-x-4 gap-y-1 text-xs text-ink-2">
        {segs.map((s) => <span key={s.k} className="inline-flex items-center gap-1.5"><i className="size-2.5 rounded-sm" style={{ background: s.c }} />{s.k}</span>)}
      </div>
      <ol className="m-0 grid list-none gap-4 p-0">
        {session.turns.map((t, ti) => {
          const calls = t.items.filter((i) => i.kind === "model");
          const ws = segs.map((s) => (s.k === "交接摘要" ? (ti >= 3 ? 8 : 0) : s.k === "历史" ? ti * 9 + 2 : s.w));
          const sum = ws.reduce((a, b) => a + b, 0);
          const maxTok = Math.max(...calls.map((c) => c.kind === "model" ? c.inTok + c.cacheTok + c.outTok : 0), 1);
          return (
            <li key={t.n} className="rounded-panel border border-border bg-card p-3">
              <div className="mb-2 flex items-baseline gap-2 text-[13px]"><b>回合 {t.n}</b><span className="truncate text-ink-3">{t.input.text.slice(0, 50)}</span></div>
              <div className="flex h-3.5 overflow-hidden rounded" role="img" aria-label={`回合 ${t.n} 上下文组成`}>
                {segs.map((s, i) => ws[i] > 0 && <span key={s.k} title={`${s.k} ${Math.round((ws[i] / sum) * 100)}%`} style={{ width: `${(ws[i] / sum) * 100}%`, background: s.c }} />)}
              </div>
              <div className="mt-2.5 grid gap-1">
                {calls.map((c) => c.kind === "model" && (
                  <div key={c.id} className="grid grid-cols-[110px_minmax(0,1fr)_150px] items-center gap-2 text-xs max-md:grid-cols-1">
                    <span className="font-mono text-ink-3">{c.model}{c.status === "error" ? " · 失败" : ""}</span>
                    <div className="flex h-2.5 overflow-hidden rounded-sm bg-sunken" style={{ width: `${((c.inTok + c.cacheTok + c.outTok) / maxTok) * 100}%` }}>
                      <i style={{ flex: c.inTok, background: "var(--run)" }} /><i style={{ flex: c.cacheTok, background: "var(--done)" }} /><i style={{ flex: c.outTok, background: "var(--model)" }} />
                    </div>
                    <span className="font-mono text-ink-3">入 {fmtTok(c.inTok)} · 缓存 {fmtTok(c.cacheTok)} · 出 {fmtTok(c.outTok)}</span>
                  </div>
                ))}
              </div>
              <details className="mt-2 text-xs text-ink-2"><summary className="cursor-pointer">回合输入与分段原文</summary><p className="mt-1 whitespace-pre-wrap">{t.input.text}</p><p className="mt-1 text-ink-3">（原型：分段原文用假数据省略）</p></details>
            </li>
          );
        })}
      </ol>
    </div>
  );
}
