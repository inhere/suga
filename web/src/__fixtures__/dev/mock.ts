import type { Project, Session, SessionMeta } from "./types";
import { buildRich, buildSmall } from "./rich";

// 开发假数据的唯一标记：正式构建在 import.meta.env.DEV 为 false 时不打包本模块，产物中不含它。
export const DEV_MOCK_MARKER = "__SUGA_DEV_MOCK__";
export const projects: Project[] = [
  { id: "p1", path: "~/work/demo-api", name: "work/demo-api" },
  { id: "p2", path: "~/work/acme-shop", name: "work/acme-shop" },
  { id: "p3", path: "~/work/notes-cli", name: "work/notes-cli" },
];

const M = "sonnet-5";
const meta = (m: Partial<SessionMeta> & Pick<SessionMeta, "id" | "title" | "project" | "status">): SessionMeta => ({
  short: m.id.replace("s", "sg-") + "k", origin: "chat", host: "none", updated: "刚刚", model: M, ...m,
});

export const sessionMetas: SessionMeta[] = [
  meta({ id: "s01", title: "给 config list 每行末尾加上 source", project: "p1", status: "done", origin: "web", host: "web_self", updated: "3 分钟前" }),
  meta({ id: "s02", title: "迁移订单查询到新索引", project: "p1", status: "running", host: "chat", hostPid: 41230, hostBusy: true, updated: "刚刚" }),
  meta({ id: "s03", title: "清理未使用的 feature flag", project: "p1", status: "need", origin: "web", host: "web_self", hasPending: true, updated: "12 分钟前" }),
  meta({ id: "s04", title: "评测 prompt 缓存命中率", project: "p1", status: "done", origin: "run", host: "locked", updated: "1 小时前" }),
  meta({ id: "s05", title: "审查 config get 的输出路径", project: "p1", status: "done", origin: "agent", parent: "s01", updated: "3 分钟前" }),
  meta({ id: "s06", title: "补 /healthz 的集成测试", project: "p1", status: "fail", origin: "acp", host: "acp", hostPid: 38812, updated: "昨天" }),
  meta({ id: "s07", title: "购物车金额舍入问题", project: "p2", status: "fail", updated: "2 小时前" }),
  meta({ id: "s08", title: "升级支付 SDK 到 v3", project: "p2", status: "running", origin: "web", host: "web_other", hostPid: 41877, updated: "5 分钟前" }),
  meta({ id: "s09", title: "商品列表分页重构", project: "p2", status: "done", updated: "昨天" }),
  meta({ id: "s10", title: "搜索接口超时排查", project: "p2", status: "done", origin: "sdk", updated: "3 天前" }),
  meta({ id: "s11", title: "读取 CSV 时的编码探测", project: "p3", status: "done", updated: "昨天" }),
  meta({ id: "s12", title: "增加 export --format yaml", project: "p3", status: "done", origin: "run", updated: "4 天前" }),
  meta({ id: "s13", title: "修复标签补全的崩溃", project: "p3", status: "fail", updated: "5 天前" }),
  meta({ id: "s14", title: "梳理 README 的安装步骤", project: "p3", status: "done", origin: "agent", parent: "s12", updated: "4 天前" }),
];

// 会话列表上的数字：错误事件数 / 子 agent 数（用内容算，不手写）
export function getSession(id: string): Session | undefined {
  const m = sessionMetas.find((x) => x.id === id);
  if (!m) return undefined;
  if (id.startsWith("n")) return { meta: m, turns: [] }; // 网页新建的会话：只有逐字输出的回合
  if (id === "s01") return { meta: m, turns: buildRich() };
  if (id === "s02") return { meta: m, turns: buildSmall(m.title, false, true) };
  return { meta: m, turns: buildSmall(m.title, m.status === "fail") };
}

export function errorCount(id: string): number {
  const s = getSession(id);
  if (!s) return 0;
  let n = 0;
  for (const t of s.turns) for (const it of t.items) {
    if ((it.kind === "tool" || it.kind === "model" || it.kind === "hook" || it.kind === "misc" || it.kind === "agent") && (it as { status: string }).status === "error") n++;
  }
  return n;
}
export const childCount = (id: string) => sessionMetas.filter((m) => m.parent === id).length;

// 待答项的初始数据：s03 有一个等人的写工具审批
export const env = {
  model: "sonnet-5（主）· haiku-5（整理）",
  checks: [{ label: "与会话记录核对", ok: true, note: "模型、工具集、审批档位一致" }, { label: "规则文件", ok: true, note: "2 个文件已加载" }, { label: "MCP 服务器", ok: false, note: "docs-search 启动失败（超时）" }],
  tools: [["read_file", "path: string"], ["edit_file", "path, old_string, new_string"], ["shell_exec", "command, timeout_ms?, background?"], ["grep", "pattern, path?"], ["agent", "prompt, agent?"]],
  skills: ["go-testing", "release-notes"],
  rules: ["~/work/demo-api/.suga/rules.yaml", "~/.suga/rules.yaml"],
  hooks: ["PreToolUse · deny-vendor-write", "PostToolUse · gofmt", "Stop · verify-tests"],
  mcp: [["docs-search", "失败"], ["issue-tracker", "已连接 · 7 个工具"]],
  memory: "文件后端 · 12 条",
};

// 新建会话（对话框）：直接追加到列表，由调用方 bump store 触发刷新
let created = 0;
export function addSession(title: string, project: string, model: string): SessionMeta {
  const m = meta({ id: `n${++created}`, title: title.slice(0, 40) || "新会话", project, status: "running", origin: "web", host: "web_self", model, updated: "刚刚" });
  sessionMetas.unshift(m);
  return m;
}

/** 供 DEV + ?mock=1 动态加载后使用：返回整套假数据并保留标记。 */
export function installDevMock() {
  return { marker: DEV_MOCK_MARKER, projects, sessions: sessionMetas, getSession, env, addSession };
}
