import { CircleCheck, CircleX } from "lucide-react";
import { env } from "@/data/mock";

function Sec({ title, children }: { title: string; children: React.ReactNode }) {
  return <section className="rounded-panel border border-border bg-card p-3.5"><h3 className="m-0 mb-2 text-[13px] font-semibold">{title}</h3>{children}</section>;
}
const mono = "font-mono text-xs";

// 环境视图（简化版）：与会话记录的核对、主模型、工具 schema、skills、规则、hooks、MCP 服务器、记忆后端
export function EnvView() {
  return (
    <div className="grid gap-3 px-6 py-4 max-md:px-3 lg:grid-cols-2">
      <Sec title="与会话记录核对">
        <ul className="m-0 grid list-none gap-1 p-0 text-[13px]">
          {env.checks.map((c) => <li key={c.label} className="flex items-center gap-2">{c.ok ? <CircleCheck className="size-3.5 text-done" aria-label="通过" /> : <CircleX className="size-3.5 text-fail" aria-label="未通过" />}{c.label}<span className="text-xs text-ink-3">{c.note}</span></li>)}
        </ul>
      </Sec>
      <Sec title="主模型"><p className={mono}>{env.model}</p></Sec>
      <Sec title="工具与参数 schema"><ul className="m-0 grid list-none gap-0.5 p-0">{env.tools.map(([n, s]) => <li key={n} className={mono}><b>{n}</b> <span className="text-ink-3">({s})</span></li>)}</ul></Sec>
      <Sec title="skills 与规则文件"><p className={mono}>{env.skills.join(" · ")}</p><ul className="m-0 mt-1 list-none p-0">{env.rules.map((r) => <li key={r} className={mono}>{r}</li>)}</ul></Sec>
      <Sec title="hooks"><ul className="m-0 list-none p-0">{env.hooks.map((h) => <li key={h} className={mono}>{h}</li>)}</ul></Sec>
      <Sec title="MCP 服务器"><ul className="m-0 list-none p-0">{env.mcp.map(([n, s]) => <li key={n} className={mono}>{n} <span className={s === "失败" ? "text-fail" : "text-done"}>· {s}</span></li>)}</ul></Sec>
      <Sec title="记忆后端"><p className={mono}>{env.memory}</p></Sec>
    </div>
  );
}
