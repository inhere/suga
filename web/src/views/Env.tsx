import { useMemo, useState } from "react";
import { CircleCheck, CircleX } from "lucide-react";
import { useEnv, useEvents } from "@/api/query";
import type { EnvView, SessionEvent } from "@/api/types";
import { zh } from "@/i18n/zh";
import { fmtTok } from "@/lib/format";
import { cn } from "@/lib/utils";

// 环境视图：旧页面“本机环境”标签原样迁移。
// 与会话记录的核对结果、主模型、工具与参数 schema、skills、规则文件、hooks、MCP 服务器、记忆后端。

type Rec = Record<string, unknown>;

function rec(v: unknown): Rec {
  return v && typeof v === "object" && !Array.isArray(v) ? (v as Rec) : {};
}

function arr(v: unknown): unknown[] {
  return Array.isArray(v) ? v : [];
}

function str(v: unknown): string {
  return typeof v === "string" ? v : v == null ? "" : String(v);
}

function lastEvent(events: SessionEvent[], kind: string): SessionEvent | undefined {
  for (let i = events.length - 1; i >= 0; i--) if (events[i].kind === kind) return events[i];
  return undefined;
}

interface CheckRow {
  item: string;
  then: string;
  now: string;
  same: boolean;
  note?: string;
}

/** 与会话记录核对：会话最后一回合的 turn_context/context 与本机当前配置。 */
export function envChecks(events: SessionEvent[], env: EnvView): CheckRow[] {
  const e = env as Rec;
  const tc = rec(lastEvent(events, "turn_context")?.attrs);
  const ctx = rec(lastEvent(events, "context")?.attrs);
  const m = rec(e.manifest);
  const models = rec(m.models);
  const main = rec(models.main);
  const rules = rec(e.rules);
  const rows: CheckRow[] = [];
  const add = (item: string, then: unknown, now: unknown, note?: string) => {
    const t = then == null || then === "" ? "-" : String(then);
    const n = now == null || now === "" ? "-" : String(now);
    rows.push({ item, then: t, now: n, same: t === n, note });
  };
  add("suga 版本", tc.version, m.version);
  add("主模型", tc.provider && tc.model ? `${tc.provider}/${tc.model}` : tc.model, main.provider && main.model ? `${main.provider}/${main.model}` : main.model);
  const ruleHashThen = typeof tc.rules_hash === "string" ? tc.rules_hash.slice(0, 12) : "";
  const ruleHashNow = typeof rules.hash === "string" ? rules.hash.slice(0, 12) : "";
  add("规则哈希", ruleHashThen, ruleHashNow, "规则文件或内容变了就不同");
  if (Array.isArray(ctx.tool_names)) {
    const writeTool = new Set(arr(m.tools).map((t) => rec(t)).filter((t) => t.needs_allow_write === true).map((t) => str(t.name)));
    const nowTools = arr(e.tools).map((t) => rec(t)).map((t) => str(t.name)).filter((n) => tc.mode === "allow_write" || !writeTool.has(n));
    const thenSet = new Set((ctx.tool_names as unknown[]).map(str));
    const nowSet = new Set(nowTools);
    const gone = [...thenSet].filter((n) => !nowSet.has(n));
    const added = [...nowSet].filter((n) => !thenSet.has(n));
    const notes = [
      gone.length ? `会话有、本机无：${gone.join(", ")}（MCP 工具要运行时才有）` : "",
      added.length ? `本机多出：${added.join(", ")}` : "",
    ].filter(Boolean);
    rows.push({
      item: `工具（${tc.mode === "allow_write" ? "可写" : "只读"}模式）`,
      then: `${thenSet.size} 个`,
      now: `${nowSet.size} 个`,
      same: gone.length === 0 && added.length === 0,
      note: notes.join("；") || undefined,
    });
  }
  const st = rec(e.skills_stats);
  if (ctx.skills_total != null) {
    add(
      "skills（描述/名称/预载/共）",
      `${str(ctx.skills_listed || 0)}/${str(ctx.skills_named || 0)}/${str(ctx.skills_preloaded || 0)}/${str(ctx.skills_total)}`,
      `${str(st.listed || 0)}/${str(st.named || 0)}/${str(st.preloaded || 0)}/${str(st.total || 0)}`,
    );
  }
  return rows;
}

const SHOWN_LABEL: Record<string, string> = { listed: "列出描述", named: "仅名称", preloaded: "预载正文", counted: "仅计数" };
const SHOWN_KEYS: { key: string; label: string }[] = [
  { key: "check", label: "与会话记录核对" },
  { key: "model", label: "模型" },
  { key: "tools", label: "工具" },
  { key: "skills", label: "Skills" },
  { key: "rules", label: "规则" },
  { key: "hooks", label: "Hooks" },
  { key: "mcp", label: "MCP 服务器" },
  { key: "memory", label: "记忆" },
];

function Sec({ title, children }: { title: string; children: React.ReactNode }) {
  return (
    <section className="mb-4">
      <h3 className="m-0 mb-1.5 text-[13px] font-semibold">{title}</h3>
      {children}
    </section>
  );
}

export function EnvView({ sessionId }: { sessionId: string }) {
  const envQ = useEnv(sessionId);
  const eventsQ = useEvents(sessionId, {});
  const [sel, setSel] = useState<string>("check");
  const events = eventsQ.data ?? [];
  const checks = useMemo(() => (envQ.data ? envChecks(events, envQ.data) : []), [events, envQ.data]);

  if (envQ.isLoading) return <p className="p-6 text-sm text-ink-3">{zh.loading}</p>;
  if (envQ.isError) return <p className="p-6 text-sm text-fail">读取本机环境失败：{(envQ.error as Error)?.message || zh.errors.internal}</p>;
  const env = (envQ.data ?? {}) as Rec;
  const m = rec(env.manifest);
  const models = rec(m.models);
  const main = rec(models.main);
  const tools = arr(env.tools).map(rec);
  const skills = arr(env.skills).map(rec);
  const skillStats = rec(env.skills_stats);
  const rules = rec(env.rules);
  const ruleFiles = arr(rules.files).map(rec);
  const hooks = rec(env.hooks);
  const mcp = arr(env.mcp_servers).map(rec);
  const memory = arr(m.memory).map(rec);
  const hasShape = env.manifest !== undefined;

  const select = (key: string) => setSel(key);
  const item = (key: string, label: string, cls?: string) => (
    <li key={key}>
      <button
        type="button"
        aria-pressed={sel === key}
        onClick={() => select(key)}
        title={label}
        className={cn("block w-full truncate rounded-ctl px-2 py-1 text-left text-xs hover:bg-muted", sel === key ? "bg-accent-soft text-foreground" : "text-ink-2", cls)}
      >
        {label}
      </button>
    </li>
  );
  const selectedToolName = sel.startsWith("tool:") ? sel.slice(5) : "";
  const selectedSkillName = sel.startsWith("skill:") ? sel.slice(6) : "";
  const selectedMcpId = sel.startsWith("mcp:") ? sel.slice(4) : "";

  return (
    <div className="grid grid-cols-[220px_minmax(0,1fr)] gap-4 px-6 py-4 max-md:grid-cols-1 max-md:px-3">
      <nav aria-label="环境目录" className="min-w-0 rounded-panel border border-border bg-card p-2">
        <ul className="m-0 grid list-none gap-0.5 p-0">
          {SHOWN_KEYS.map((k) => item(k.key, k.key === "tools" ? `工具（${tools.length}）` : k.key === "skills" ? `Skills（描述 ${str(skillStats.listed || 0)} · 共 ${str(skillStats.total || 0)}）` : k.key === "mcp" ? `MCP（${mcp.length}）` : k.key === "rules" ? `规则（${ruleFiles.filter((f) => f.exists).length} 个文件）` : k.label))}
          {skills.map((s) => item(`skill:${str(s.name)}`, `${str(s.name)} · ${SHOWN_LABEL[str(s.shown)] || str(s.shown)}`))}
          {tools.map((t) => item(`tool:${str(t.name)}`, str(t.name), "font-mono"))}
          {mcp.map((s) => item(`mcp:${str(s.id)}`, `${str(s.id)} · ${str(s.command)}`, "font-mono"))}
        </ul>
      </nav>
      <div className="min-w-0">
        {!hasShape && (
          <Sec title="本机环境（原始数据）">
            <pre className="rounded-ctl border border-border bg-sunken p-3 font-mono text-xs whitespace-pre-wrap">{JSON.stringify(env, null, 2)}</pre>
          </Sec>
        )}
        {sel === "check" && hasShape && (
          <Sec title="与会话记录核对（会话最后一回合 vs 本机现在）">
            <div className="overflow-auto">
              <table className="w-full text-xs">
                <thead>
                  <tr className="text-left text-ink-3">
                    <th className="py-1 font-normal">项目</th>
                    <th className="font-normal">会话</th>
                    <th className="font-normal">本机</th>
                    <th className="font-normal">结果</th>
                  </tr>
                </thead>
                <tbody>
                  {checks.map((r) => (
                    <tr key={r.item} className="border-t border-border">
                      <td className="py-1 pr-2">{r.item}</td>
                      <td className="font-mono">{r.then}</td>
                      <td className="font-mono">{r.now}</td>
                      <td className={cn("font-mono", r.same ? "text-done" : "text-fail")}>
                        {r.same ? "一致" : `不同${r.note ? `：${r.note}` : ""}`}
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
            <p className="mt-2 text-xs text-ink-3">工作区：{str(env.workspace) || "—"}</p>
          </Sec>
        )}
        {sel === "model" && hasShape && (
          <Sec title="模型">
            <pre className="rounded-ctl border border-border bg-sunken p-3 font-mono text-xs whitespace-pre-wrap">{JSON.stringify(models, null, 2)}</pre>
          </Sec>
        )}
        {sel === "tools" && hasShape && (
          <Sec title={`工具（${tools.length}）`}>
            <ul className="m-0 grid list-none gap-1 p-0">
              {tools.map((t) => (
                <li key={str(t.name)} className="rounded-ctl border border-border bg-card px-2.5 py-1.5 text-xs">
                  <span className="font-mono font-semibold">{str(t.name)}</span>
                  {t.description ? <span className="ml-2 text-ink-2">{str(t.description)}</span> : null}
                </li>
              ))}
            </ul>
          </Sec>
        )}
        {sel.startsWith("tool:") && hasShape && (
          <ToolDetail name={selectedToolName} tools={tools} manifestTools={arr(m.tools).map(rec)} />
        )}
        {sel === "skills" && hasShape && (
          <Sec title="注入上下文的 skills 段">
            <p className="mb-1 text-xs text-ink-3">
              skills 描述 {str(skillStats.listed || 0)} · 仅名称 {str(skillStats.named || 0)} · 预载 {str(skillStats.preloaded || 0)} / 共 {str(skillStats.total || 0)}
            </p>
            <pre className="rounded-ctl border border-border bg-sunken p-3 font-mono text-xs whitespace-pre-wrap">{str(env.skills_text) || "（无）"}</pre>
          </Sec>
        )}
        {sel.startsWith("skill:") && hasShape && <SkillDetail name={selectedSkillName} skills={skills} />}
        {sel === "rules" && hasShape && (
          <Sec title={`规则（rules.file = ${str(rules.file) || "-"}）`}>
            {rules.error ? <pre className="mb-2 rounded-ctl border border-fail/40 bg-fail-soft p-2 font-mono text-xs text-fail">{str(rules.error)}</pre> : null}
            <ul className="m-0 mb-2 grid list-none gap-1 p-0 text-xs">
              {ruleFiles.map((f) => (
                <li key={str(f.path)} className="font-mono">
                  {f.exists ? `${fmtTok(Number(f.bytes) || 0)} 字节` : "不存在"} · {str(f.path)}
                </li>
              ))}
            </ul>
            <h3 className="m-0 mb-1.5 text-[13px] font-semibold">合并后的规则文本</h3>
            <pre className="rounded-ctl border border-border bg-sunken p-3 font-mono text-xs whitespace-pre-wrap">{str(rules.text) || "（无）"}</pre>
          </Sec>
        )}
        {sel === "hooks" && hasShape && (
          <Sec title="Hooks（仅 chat 运行）">
            <dl className="m-0 grid grid-cols-[80px_1fr] gap-y-1 text-xs">
              <dt className="text-ink-3">状态</dt>
              <dd>{hooks.enabled ? "启用" : hooks.off ? "SUGA_HOOKS=off 关闭" : "未配置"}</dd>
              {hooks.error ? (
                <>
                  <dt className="text-ink-3">错误</dt>
                  <dd className="text-fail">{str(hooks.error)}</dd>
                </>
              ) : null}
            </dl>
            <pre className="mt-2 rounded-ctl border border-border bg-sunken p-3 font-mono text-xs whitespace-pre-wrap">{str(hooks.config) || "（无 hooks 配置）"}</pre>
          </Sec>
        )}
        {sel === "mcp" && hasShape && (
          <Sec title={`MCP 服务器（${mcp.length}）`}>
            <ul className="m-0 grid list-none gap-1 p-0 text-xs">
              {mcp.map((s) => (
                <li key={str(s.id)} className="font-mono">
                  {str(s.id)} · {str(s.command)} {arr(s.args).map(str).join(" ")}
                </li>
              ))}
            </ul>
            <p className="mt-2 text-xs text-ink-3">工具列表需要启动服务后才有，这里不启动。</p>
          </Sec>
        )}
        {sel.startsWith("mcp:") && hasShape && <McpDetail id={selectedMcpId} mcp={mcp} />}
        {sel === "memory" && hasShape && (
          <Sec title="记忆后端">
            <pre className="rounded-ctl border border-border bg-sunken p-3 font-mono text-xs whitespace-pre-wrap">
              {JSON.stringify({ memory, write_policy: m.write_policy, taint: m.taint, output: m.output }, null, 2)}
            </pre>
          </Sec>
        )}
      </div>
    </div>
  );
}

function ToolDetail({ name, tools, manifestTools }: { name: string; tools: Rec[]; manifestTools: Rec[] }) {
  const t = tools.find((x) => str(x.name) === name);
  const meta = manifestTools.find((x) => str(x.name) === name);
  if (!t) return <p className="text-xs text-ink-3">未找到工具 {name}</p>;
  return (
    <Sec title={`工具 ${name}`}>
      {t.description ? <p className="mb-2 text-xs">{str(t.description)}</p> : null}
      <h3 className="m-0 mb-1.5 text-[13px] font-semibold">属性</h3>
      <pre className="mb-2 rounded-ctl border border-border bg-sunken p-3 font-mono text-xs whitespace-pre-wrap">{JSON.stringify(meta ?? {}, null, 2)}</pre>
      <h3 className="m-0 mb-1.5 text-[13px] font-semibold">参数 schema</h3>
      <pre className="rounded-ctl border border-border bg-sunken p-3 font-mono text-xs whitespace-pre-wrap">{JSON.stringify(t.input_schema ?? {}, null, 2)}</pre>
    </Sec>
  );
}

function SkillDetail({ name, skills }: { name: string; skills: Rec[] }) {
  const s = skills.find((x) => str(x.name) === name);
  if (!s) return <p className="text-xs text-ink-3">未找到 skill {name}</p>;
  return (
    <Sec title={`skill ${name}`}>
      <dl className="m-0 mb-2 grid grid-cols-[80px_1fr] gap-y-1 text-xs">
        <dt className="text-ink-3">呈现</dt>
        <dd>{SHOWN_LABEL[str(s.shown)] || str(s.shown)}</dd>
        <dt className="text-ink-3">位置</dt>
        <dd>{s.workspace ? "工作区" : "用户"}</dd>
        <dt className="text-ink-3">文件</dt>
        <dd className="font-mono break-all">{str(s.path)}</dd>
      </dl>
      <p className="text-xs">{str(s.description)}</p>
    </Sec>
  );
}

function McpDetail({ id, mcp }: { id: string; mcp: Rec[] }) {
  const s = mcp.find((x) => str(x.id) === id);
  if (!s) return <p className="text-xs text-ink-3">未找到 MCP 服务器 {id}</p>;
  return (
    <Sec title={`MCP ${id}`}>
      <dl className="m-0 grid grid-cols-[80px_1fr] gap-y-1 text-xs">
        <dt className="text-ink-3">命令</dt>
        <dd className="font-mono">{str(s.command)}</dd>
        <dt className="text-ink-3">参数</dt>
        <dd className="font-mono">{arr(s.args).map(str).join(" ")}</dd>
        <dt className="text-ink-3">环境变量</dt>
        <dd className="font-mono">{arr(s.env_keys).map(str).join(", ")}</dd>
      </dl>
      <p className="mt-2 text-xs text-ink-3">工具列表需要启动服务后才有，这里不启动。</p>
    </Sec>
  );
}
