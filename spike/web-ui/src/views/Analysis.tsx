import type { Session } from "@/types";
import { analyze } from "@/derive";
import { fmtCost, fmtMs, fmtTok } from "@/lib/format";
import { cn } from "@/lib/utils";

function Group({ title, rows, note }: { title: string; rows: [string, React.ReactNode][]; note?: string }) {
  return (
    <section className="rounded-panel border border-border bg-card p-3.5">
      <h3 className="m-0 mb-2 text-[13px] font-semibold">{title}</h3>
      <dl className="m-0 grid grid-cols-[1fr_auto] gap-x-4 gap-y-1 text-[13px]">
        {rows.map(([k, v]) => <div key={k} className="contents"><dt className="text-ink-2">{k}</dt><dd className="m-0 text-right font-mono">{v}</dd></div>)}
      </dl>
      {note && <p className="mt-2 text-xs text-ink-3">{note}</p>}
    </section>
  );
}

// 分析视图（简化版）：回合、模型、工具、等待、子 agent、费用；工具按调用数与失败率并排
export function AnalysisView({ session }: { session: Session }) {
  const a = analyze(session);
  return (
    <div className="grid gap-3 px-6 py-4 max-md:px-3 lg:grid-cols-2">
      <Group title="回合" rows={[["回合数", a.turns], ["总耗时", fmtMs(a.dur)], ["思考耗时", fmtMs(a.thinkMs)]]} />
      <Group title="模型" rows={[["模型调用", a.models], ["平均 TTFT", fmtMs(a.avgTtft)], ["输入 / 缓存 / 输出", `${fmtTok(a.inTok)} / ${fmtTok(a.cacheTok)} / ${fmtTok(a.outTok)}`],
        ["失败尝试", <span key="f" className={a.failed ? "text-fail" : ""}>{a.failed}</span>], ["重试次数", <span key="r" className={a.retries ? "text-need" : ""}>{a.retries}</span>], ["重试等待", fmtMs(a.retryWait)]]}
        note="失败尝试包含“没有报告用量”的尝试，与问题数口径不同，不声称两者相等。" />
      <Group title="等待" rows={[["审批等待合计", fmtMs(a.wait)]]} />
      <Group title="子 agent 与任务" rows={[["子 agent", a.agents], ["后台任务", a.tasks]]} />
      <Group title="费用" rows={[["总费用", fmtCost(a.cost)], ["口径", "model 事件 attrs.cost_usd"]]} />
      <section className="rounded-panel border border-border bg-card p-3.5 lg:col-span-2">
        <h3 className="m-0 mb-2 text-[13px] font-semibold">工具</h3>
        <table className="w-full text-[13px]">
          <thead><tr className="text-left text-xs text-ink-3"><th className="py-1 font-normal">工具</th><th className="text-right font-normal">调用数</th><th className="text-right font-normal">失败数</th><th className="text-right font-normal">失败率</th><th className="text-right font-normal">总耗时</th></tr></thead>
          <tbody>
            {a.tools.map((t) => (
              <tr key={t.name} className="border-t border-border">
                <td className="py-1 font-mono text-xs">{t.name}</td><td className="text-right font-mono">{t.calls}</td>
                <td className={cn("text-right font-mono", t.fails > 0 && "text-fail")}>{t.fails}</td>
                <td className={cn("text-right font-mono", t.fails > 0 && "text-fail")}>{Math.round((t.fails / t.calls) * 100)}%</td>
                <td className="text-right font-mono text-ink-2">{fmtMs(t.ms)}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </section>
    </div>
  );
}
