import { useEffect, useId, useState, type FormEvent } from "react";
import { ApiError } from "@/api/client";
import { useCreateSession, useInfo, useProjects } from "@/api/query";
import { sessionHash, projectLabel } from "@/layout/nav";
import { errorMessage, zh } from "@/i18n/zh";
import { cn } from "@/lib/utils";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent } from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { Textarea } from "@/components/ui/textarea";

// 新会话对话框（设计“屏幕与组件”14）：
// 目录（从已知项目选或输入绝对路径）、模型（/api/info 列出的模型，默认配置默认值）、
// 审批档位（与 suga chat 同一组取值，默认配置默认值）、第一条消息；发出即 POST /api/sessions 并跳到该会话。

export interface NewSessionProps {
  open: boolean;
  onClose: () => void;
  /** 默认目录（当前浏览的项目）。 */
  defaultCwd?: string;
  /** 创建成功后回调；不传时跳到新会话的对话视图。 */
  onCreated?: (id: string) => void;
}

export function NewSession({ open, onClose, defaultCwd, onCreated }: NewSessionProps) {
  const infoQ = useInfo();
  const projectsQ = useProjects();
  const create = useCreateSession();
  const info = infoQ.data;
  const projects = projectsQ.data ?? [];
  const ids = useId();
  const [cwd, setCwd] = useState(defaultCwd ?? "");
  const [model, setModel] = useState("");
  const [approval, setApproval] = useState("");
  const [text, setText] = useState("");
  const [error, setError] = useState<string | null>(null);

  // 打开时补齐默认目录（当前浏览的项目，或启动目录）
  useEffect(() => {
    if (!open) return;
    setCwd((prev) => prev || defaultCwd || projects[0]?.cwd || info?.start_dir || "");
  }, [open, defaultCwd, projects, info?.start_dir]);

  function submit(e?: FormEvent) {
    e?.preventDefault();
    if (create.isPending) return;
    const c = cwd.trim();
    const t = text.trim();
    if (!c) {
      setError(zh.newSession.cwdRequired);
      return;
    }
    if (!t) {
      setError(zh.newSession.textRequired);
      return;
    }
    setError(null);
    create.mutate(
      { cwd: c, model: model || undefined, approval: approval || undefined, text: t },
      {
        onSuccess: (res) => {
          const id = res?.id;
          setText("");
          setModel("");
          setApproval("");
          onClose();
          if (!id) return;
          if (onCreated) onCreated(id);
          else window.location.hash = sessionHash(id, "conversation");
        },
        onError: (err) => {
          const e2 = err as ApiError;
          setError(errorMessage(e2?.code, e2?.message || zh.newSession.failed));
        },
      },
    );
  }

  return (
    <Dialog
      open={open}
      onOpenChange={(o: boolean) => {
        if (!o) onClose();
      }}
    >
      <DialogContent title={zh.newSession.title}>
        <form className="grid gap-3" onSubmit={submit}>
          <div className="grid gap-1">
            <label htmlFor={`${ids}-cwd`} className="text-xs text-ink-2">
              {zh.newSession.cwd}
            </label>
            <Input
              id={`${ids}-cwd`}
              aria-label={zh.newSession.cwd}
              placeholder={zh.newSession.cwdPlaceholder}
              list={`${ids}-projects`}
              value={cwd}
              onChange={(e) => setCwd(e.target.value)}
              autoComplete="off"
            />
            <datalist id={`${ids}-projects`}>
              {projects.map((p) => (
                <option key={p.cwd} value={p.cwd}>
                  {projectLabel(p.cwd)}
                </option>
              ))}
            </datalist>
            {projects.length > 0 && (
              <div className="mt-1 flex flex-wrap gap-1.5">
                {projects.map((p) => (
                  <button
                    key={p.cwd}
                    type="button"
                    title={p.cwd}
                    onClick={() => setCwd(p.cwd)}
                    className={cn(
                      "rounded-full border px-2 py-0.5 text-xs",
                      cwd === p.cwd ? "border-transparent bg-accent-soft text-foreground" : "border-border text-ink-2 hover:text-foreground",
                    )}
                  >
                    {projectLabel(p.cwd)}
                  </button>
                ))}
              </div>
            )}
          </div>
          <div className="grid grid-cols-2 gap-3 max-md:grid-cols-1">
            <div className="grid gap-1">
              <label htmlFor={`${ids}-model`} className="text-xs text-ink-2">
                {zh.newSession.model}
              </label>
              <select
                id={`${ids}-model`}
                aria-label={zh.newSession.model}
                value={model}
                onChange={(e) => setModel(e.target.value)}
                className="h-8 rounded-ctl border border-border bg-sunken px-2 text-[13px] text-foreground"
              >
                <option value="">{zh.newSession.modelDefault(info?.default_model ?? "")}</option>
                {(info?.models ?? []).map((m) => (
                  <option key={m} value={m}>
                    {m}
                  </option>
                ))}
              </select>
            </div>
            <div className="grid gap-1">
              <label htmlFor={`${ids}-approval`} className="text-xs text-ink-2">
                {zh.newSession.approval}
              </label>
              <select
                id={`${ids}-approval`}
                aria-label={zh.newSession.approval}
                value={approval}
                onChange={(e) => setApproval(e.target.value)}
                className="h-8 rounded-ctl border border-border bg-sunken px-2 text-[13px] text-foreground"
              >
                <option value="">{zh.newSession.approvalDefault}</option>
                {(info?.approvals ?? []).map((a) => (
                  <option key={a} value={a}>
                    {a}
                  </option>
                ))}
              </select>
            </div>
          </div>
          <div className="grid gap-1">
            <label htmlFor={`${ids}-text`} className="text-xs text-ink-2">
              {zh.newSession.firstMessage}
            </label>
            <Textarea
              id={`${ids}-text`}
              aria-label={zh.newSession.firstMessage}
              placeholder={zh.newSession.firstMessagePlaceholder}
              value={text}
              onChange={(e) => setText(e.target.value)}
              rows={3}
            />
          </div>
          {error && (
            <p role="alert" className="text-xs text-fail">
              {error}
            </p>
          )}
          <div className="flex justify-end gap-2">
            <Button type="button" size="sm" variant="ghost" onClick={onClose}>
              {zh.cancel}
            </Button>
            <Button type="submit" size="sm" disabled={create.isPending}>
              {create.isPending ? zh.newSession.submitting : zh.newSession.submit}
            </Button>
          </div>
        </form>
      </DialogContent>
    </Dialog>
  );
}
