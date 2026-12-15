import { useState } from "react";
import { useNavigate } from "@tanstack/react-router";
import { addSession, projects } from "@/data/mock";
import { setState } from "@/store";
import { startTurn } from "@/live";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogTrigger } from "@/components/ui/dialog";
import { Textarea } from "@/components/ui/textarea";

const sel = "h-8 w-full rounded-ctl border border-border bg-sunken px-2 text-[13px] text-foreground";

// 新会话对话框：目录、模型、审批档位、第一条消息；发出即创建会话并开始回合（模拟）
export function NewSession({ children, onCreated }: { children: React.ReactElement; onCreated?: () => void }) {
  const [open, setOpen] = useState(false);
  const [dir, setDir] = useState("p1");
  const [model, setModel] = useState("sonnet-5");
  const [approval, setApproval] = useState("normal");
  const [text, setText] = useState("");
  const nav = useNavigate();
  const submit = () => {
    if (!text.trim()) return;
    const m = addSession(text, dir, model);
    setState((s) => ({ rev: s.rev + 1 }));
    void startTurn(m.id, text);
    setOpen(false); setText(""); onCreated?.();
    void nav({ to: "/s/$id/$view", params: { id: m.id, view: "conversation" } });
  };
  return (
    <Dialog open={open} onOpenChange={setOpen}>
      <DialogTrigger render={children} />
      <DialogContent title="新会话">
        <div className="grid gap-3 text-[13px]">
          <label className="grid gap-1">目录
            <select className={sel} value={dir} onChange={(e) => setDir(e.target.value)}>{projects.map((p) => <option key={p.id} value={p.id}>{p.path}</option>)}</select>
            <span className="text-xs text-ink-3">也可输入已存在的绝对路径（原型里只列已知项目）</span>
          </label>
          <div className="grid grid-cols-2 gap-3">
            <label className="grid gap-1">模型
              <select className={sel} value={model} onChange={(e) => setModel(e.target.value)}><option>sonnet-5</option><option>haiku-5</option></select>
            </label>
            <label className="grid gap-1">审批档位
              <select className={sel} value={approval} onChange={(e) => setApproval(e.target.value)}><option>normal</option><option>strict</option><option>auto-edit</option></select>
            </label>
          </div>
          <label className="grid gap-1">第一条消息
            <Textarea autoFocus rows={4} value={text} onChange={(e) => setText(e.target.value)} placeholder="发出即创建会话并开始回合" />
          </label>
          <div className="flex justify-end gap-2"><Button variant="outline" onClick={() => setOpen(false)}>取消</Button><Button disabled={!text.trim()} onClick={submit}>创建并发送</Button></div>
        </div>
      </DialogContent>
    </Dialog>
  );
}
