import { useEffect, useRef, useState } from "react";
import { CornerDownLeft, Square } from "lucide-react";
import type { Host, SessionMeta } from "@/types";
import { isActive, sendMessage, stopTurn } from "@/live";
import { useStore } from "@/store";
import { cn } from "@/lib/utils";
import { Button } from "@/components/ui/button";
import { Textarea } from "@/components/ui/textarea";

// 输入框按 host 切换（设计“总体方案”的表与“屏幕与组件”10）
const hostHint: Record<Host, string> = {
  none: "没有宿主：发送后由本页接过来继续这个会话（在网页里跑回合）。",
  web_self: "本页托管这个会话：回合进行中“发送”排队、“插话”进入当前回合。",
  chat: "审批在终端那边处理；接到网页可在这里回答。",
  web_other: "审批在另一个 suga web 的页面里处理；接到网页可在这里回答。",
  acp: "消息排到它的下一个 prompt；审批由拉起它的客户端处理。",
  locked: "这个会话正被其他进程使用（例如 suga run 回合中），现在只能查看。发送会返回“会话正被其他进程使用”。",
};

export function Composer({ meta, host }: { meta: SessionMeta; host: Host }) {
  const sid = meta.id;
  const live = useStore((s) => s.live[sid]);
  const [text, setText] = useState("");
  const [mode, setMode] = useState<"follow_up" | "steer">("follow_up");
  const [err, setErr] = useState("");
  const [info, setInfo] = useState("");
  const [busy, setBusy] = useState(false);
  const [confirmStop, setConfirmStop] = useState(false);
  const ta = useRef<HTMLTextAreaElement>(null);
  const active = host === "web_self" && isActive(sid) && !!live;
  useEffect(() => { setErr(""); setInfo(""); setConfirmStop(false); }, [sid, host]);

  const send = async (m: "follow_up" | "steer") => {
    if (!text.trim() || busy) return;
    setBusy(true); setErr(""); setInfo("");
    const r = await sendMessage(sid, host, text.trim(), m);
    setBusy(false);
    if (r.ok) { setText(""); setInfo(r.info ?? ""); } else setErr(r.error ?? "发送失败"); // 失败时消息留在输入框
    ta.current?.focus();
  };
  const remote = host === "chat" || host === "web_other" || host === "acp";
  const label = remote ? "发送给运行中的会话" : "发送";
  const histWarn = (meta.origin === "run" || meta.origin === "acp") && host === "none";

  return (
    <div className="border-t border-border bg-background px-6 pt-2.5 pb-3.5 max-md:px-3">
      <div className="flex max-w-[1100px] items-end gap-2">
        <Textarea ref={ta} aria-label="消息输入框" rows={1} value={text} onChange={(e) => setText(e.target.value)} className="max-h-44 flex-1"
          placeholder={active ? "回合进行中：发送排队，或插话进入当前回合" : remote ? "发送一条消息给运行中的会话…" : "继续对话…"}
          onKeyDown={(e) => { if (e.key === "Enter" && !e.shiftKey && !e.nativeEvent.isComposing) { e.preventDefault(); void send(active ? "follow_up" : mode); } }} />
        {remote && (
          <div role="group" aria-label="投递模式" className="inline-flex overflow-hidden rounded-ctl border border-border">
            {(["follow_up", "steer"] as const).map((m) => (
              <button key={m} type="button" aria-pressed={mode === m} onClick={() => setMode(m)} className={cn("h-8 px-2.5 text-xs", mode === m ? "bg-muted text-foreground" : "text-ink-2")}>{m === "follow_up" ? "排队" : "插话"}</button>
            ))}
          </div>
        )}
        {active ? (
          <>
            <Button variant="outline" disabled={!text.trim() || busy} onClick={() => void send("steer")}>插话</Button>
            <Button disabled={!text.trim() || busy} onClick={() => void send("follow_up")}>排队发送</Button>
            {confirmStop
              ? <><Button variant="reject" onClick={() => { stopTurn(sid); setConfirmStop(false); }}>确认停止</Button><Button variant="ghost" onClick={() => setConfirmStop(false)}>取消</Button></>
              : <Button variant="reject" onClick={() => setConfirmStop(true)}><Square className="size-3" />停止</Button>}
          </>
        ) : (
          <Button disabled={!text.trim() || busy} onClick={() => void send(mode)}>{busy ? "发送中…" : label}<CornerDownLeft className="size-3.5 opacity-70" /></Button>
        )}
      </div>
      <div className="mt-1.5 flex flex-wrap gap-x-3 gap-y-0.5 text-xs text-ink-3" aria-live="polite">
        <span>{hostHint[host]}</span>
        {histWarn && <span className="text-need">续接后在空闲释放前，后台 run 会拿不到这个会话。</span>}
        <span>回车发送，Shift+回车换行</span>
        {info && <span className="text-done">{info}</span>}
        {err && <span role="alert" className="text-fail">{err}</span>}
      </div>
    </div>
  );
}
