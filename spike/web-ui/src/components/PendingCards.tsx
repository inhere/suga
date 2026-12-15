import { useEffect } from "react";
import { Hand, ShieldQuestion } from "lucide-react";
import type { Pending } from "@/types";
import { optLabel, optVariant } from "@/i18n";
import { answerPending } from "@/live";
import { useStore } from "@/store";
import { Button } from "@/components/ui/button";

// 待答项卡片：选项逐项取自 Question.Options（Label 是 i18n 键，Category 决定颜色，Default 项是回车默认）。没有“拒绝并说明”。
function DiffView({ diff }: { diff: string }) {
  return (
    <pre className="my-2 max-h-48 overflow-auto rounded-ctl border border-border bg-sunken p-2.5 font-mono text-xs leading-relaxed" aria-label="变更预览">
      {diff.split("\n").map((l, i) => (
        <div key={i} className={l.startsWith("+") && !l.startsWith("+++") ? "bg-done-soft text-done" : l.startsWith("-") && !l.startsWith("---") ? "bg-fail-soft text-fail" : l.startsWith("@@") ? "text-run" : "text-ink-2"}>{l || " "}</div>
      ))}
    </pre>
  );
}

function Card({ sid, p }: { sid: string; p: Pending }) {
  const title = p.kind === "rule_persist" ? "规则要写到哪里？" : `${p.tool ?? "工具"} 需要你的确认`;
  const def = p.options.find((o) => o.def);
  const done = p.state !== "open";
  const resolved = {
    answered: `已回答：${optLabel[p.answer ?? ""] ?? p.answer ?? ""}`, other_tab: "已在另一个标签回答", cancelled: "已取消（回合停止、会话关闭或被接管）", open: "",
  }[p.state];
  // 回车 = 默认项
  useEffect(() => {
    if (done) return;
    const f = (e: KeyboardEvent) => {
      const t = e.target as HTMLElement;
      if (e.key === "Enter" && def && !/TEXTAREA|BUTTON|INPUT|SELECT/.test(t.tagName)) { e.preventDefault(); answerPending(sid, p.qid, def.reply); }
    };
    window.addEventListener("keydown", f);
    return () => window.removeEventListener("keydown", f);
  }, [done, def, sid, p.qid]);
  return (
    <div role="group" aria-label={title} className={done ? "rounded-panel border border-border bg-card px-4 py-2 text-[13px] text-ink-2" : "rounded-panel border border-need/55 bg-need-soft px-4 py-3"}>
      <div className="flex items-center gap-2 font-semibold">
        {p.kind === "rule_persist" ? <ShieldQuestion className="size-4 text-need" /> : <Hand className="size-4 text-need" />}
        {done ? <span className="font-normal">{title} · {resolved}</span> : title}
        {p.source && <span className="rounded bg-card px-1.5 text-xs font-normal text-ink-2">子 agent：{p.source}</span>}
        {!done && <span className="ml-auto rounded bg-card px-1.5 font-mono text-[11px] font-normal text-ink-3">{p.kind} · {p.qid}</span>}
      </div>
      {!done && (
        <>
          <p className="mt-1 text-[13px]">{p.prompt}</p>
          {p.details && <p className="text-xs text-ink-2">{p.details}</p>}
          {p.args && <pre className="my-2 overflow-auto rounded-ctl border border-border bg-sunken p-2 font-mono text-xs break-all whitespace-pre-wrap">{p.args}</pre>}
          {p.diff && <DiffView diff={p.diff} />}
          <div className="mt-2 flex flex-wrap gap-2">
            {p.options.map((o) => (
              <Button key={o.label} variant={optVariant[o.category]} autoFocus={o.def} onClick={() => answerPending(sid, p.qid, o.reply)}>
                {optLabel[o.label] ?? o.label}{o.def && <kbd className="ml-1">Enter</kbd>}
              </Button>
            ))}
          </div>
        </>
      )}
    </div>
  );
}

export function PendingCards({ sid }: { sid: string }) {
  const list = useStore((s) => s.pendings[sid]) ?? [];
  if (!list.length) return null;
  return <div className="mx-6 mb-2 grid max-w-[1100px] gap-2 max-md:mx-3" aria-live="polite">{list.map((p) => <Card key={p.qid} sid={sid} p={p} />)}</div>;
}
