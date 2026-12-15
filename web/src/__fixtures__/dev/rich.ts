import type { Item, Turn, TurnSrc } from "./types";

// 内容丰富的会话（s01）：多回合、工具成功与失败、模型重试、审批等待、插话、后台任务、子 agent、压缩。
// 只用虚构占位名。条目 id 由 build 统一生成。
type Raw = Item extends infer I ? (I extends { id: string } ? Omit<I, "id"> : never) : never;
type RawTurn = { n: number; status: Turn["status"]; start: string; input: { text: string; src: TurnSrc; merged?: number }; items: Raw[] };

const M = "sonnet-5";
const mc = (ms: number, ttft: number, inTok: number, cacheTok: number, outTok: number, x: Partial<Extract<Raw, { kind: "model" }>> = {}): Raw => ({
  kind: "model", model: M, ms, ttft, inTok, cacheTok, outTok, cost: (inTok * 3 + outTok * 15) / 1e6 + cacheTok * 0.3 / 1e6, status: "ok", ...x,
});

const goTest = `--- FAIL: TestConfigList (0.00s)
    config_list_test.go:41: unexpected output:
        got:  "log.level = info\\n"
        want: "log.level = info (default)\\n"
FAIL
FAIL	example.com/demo-api/internal/cli	0.021s
FAIL`;

const longOut = Array.from({ length: 60 }, (_, i) => `ok  	example.com/demo-api/internal/pkg${i}	0.0${i % 9 + 1}s`).join("\n");

const raw: RawTurn[] = [
  {
    n: 1, status: "ok", start: "14:02", input: { text: "把 `config list` 的输出改成每行末尾带 source（来源），比如 `log.level = info (default)`。先看看现在的实现。", src: "keyboard" },
    items: [
      mc(2100, 640, 5200, 0, 180),
      { kind: "think", ms: 8200, tokens: 420, text: "需要先找到 config list 的实现。大概率在 internal/cli 下。先 grep 一下 list 子命令，再读文件，确认 Entry 里有没有 Source 字段，避免重复计算来源。" },
      { kind: "tool", name: "grep", args: "config_list internal/cli", argsFull: '{\n  "pattern": "config_list",\n  "path": "internal/cli"\n}', status: "ok", ms: 120, result: "internal/cli/config_list.go:12:func runConfigList(\ninternal/cli/config_list_test.go:9:func TestConfigList(" },
      { kind: "tool", name: "read_file", args: "internal/cli/config_list.go", argsFull: '{\n  "path": "internal/cli/config_list.go"\n}', status: "ok", ms: 45, result: Array.from({ length: 40 }, (_, i) => `${i + 1}\t// line ${i + 1} of config_list.go`).join("\n"), fullLen: 18400 },
      mc(3400, 520, 9800, 5200, 410),
      { kind: "tool", name: "shell_exec", args: "go test ./internal/cli/...", argsFull: '{\n  "command": "go test ./internal/cli/...",\n  "timeout_ms": 120000\n}', status: "ok", ms: 2100, exitCode: 1, result: goTest },
      { kind: "reply", text: "现状：`runConfigList` 每行只输出 `key = value`，`Entry.Source` 已经有，只是没打印。现有测试 `TestConfigList` 因此会在改完之后需要同步更新期望。\n\n下一步我会改格式化函数并更新测试。" },
    ],
  },
  {
    n: 2, status: "ok", start: "14:05", input: { text: "改吧。", src: "keyboard" },
    items: [
      mc(1800, 480, 11200, 9800, 160),
      { kind: "tool", name: "edit_file", args: "internal/cli/config_list.go", argsFull: '{\n  "path": "internal/cli/config_list.go",\n  "old_string": "fmt.Sprintf(\\"%s = %s\\", e.Key, e.Value)",\n  "new_string": "fmt.Sprintf(\\"%s = %s (%s)\\", e.Key, e.Value, e.Source)"\n}', status: "error", ms: 30, waitMs: 6200, approval: "tool_approval · 允许一次", error: "old_string not found in internal/cli/config_list.go", result: "错误：old_string 在文件中没有匹配（可能是空白或换行不同）。" },
      mc(900, 0, 11600, 9800, 0, { status: "error", attempt: 1, error: "provider 529: overloaded", retries: 0 }),
      mc(2600, 710, 11600, 9800, 220, { attempt: 2, retries: 1, retryWaitMs: 2400, retryReason: "overloaded" }),
      { kind: "tool", name: "edit_file", args: "internal/cli/config_list.go", argsFull: '{\n  "path": "internal/cli/config_list.go",\n  "old_string": "return key + \\" = \\" + e.Value",\n  "new_string": "return key + \\" = \\" + e.Value + \\" (\\" + e.Source + \\")\\""\n}', status: "ok", ms: 35, waitMs: 3100, approval: "tool_approval · 允许一次", result: "已修改 internal/cli/config_list.go（1 处）" },
      { kind: "tool", name: "shell_exec", args: "go test ./internal/cli/...", argsFull: '{\n  "command": "go test ./internal/cli/..."\n}', status: "ok", ms: 3800, exitCode: 0, result: longOut, fullLen: 520000 },
      { kind: "reply", text: "已改为 `key = value (source)`，测试通过。\n\n#### 改动\n\n- `internal/cli/config_list.go`：格式化函数追加来源\n- `internal/cli/config_list_test.go`：期望值同步\n\n```go\nreturn key + \" = \" + e.Value + \" (\" + e.Source + \")\"\n```" },
    ],
  },
  {
    n: 3, status: "ok", start: "14:11", input: { text: "[来自 web] 顺便把 `config get` 也检查一下，输出格式要保持一致。", src: "send" },
    items: [
      mc(2300, 590, 12500, 11600, 190),
      { kind: "agent", child: "s05", title: "审查 config get 的输出路径", summary: "config get 只输出裸值，不带来源；属于预期行为，建议不改，仅在 --verbose 下追加 source。", ms: 24800, status: "ok" },
      { kind: "task", name: "watch", detail: "go test ./... -run Config -count=1（每 30 秒）", ms: 90000, status: "ok", launchedBy: "t3-3" },
      { kind: "tool", name: "shell_exec", args: "go test ./... -run Config -count=1", argsFull: '{\n  "command": "go test ./... -run Config -count=1",\n  "background": true\n}', status: "ok", ms: 80, background: true, result: "已在后台启动任务 task-7" },
      { kind: "hook", name: "PostToolUse · gofmt", ms: 310, status: "ok" },
      { kind: "divider", type: "compaction", label: "上下文已压缩", detail: "压缩了回合 1–2 的 38 条消息，保留 6 条原文与摘要（约 41k → 9k token）。" },
      { kind: "reply", text: "`config get` 只输出裸值，我没有改它。子 agent 的结论是：不带来源属于预期行为，只在 `--verbose` 下追加。后台已经起了一个监视任务跑配置相关测试。" },
    ],
  },
  {
    n: 4, status: "cancelled", start: "14:19", input: { text: "清掉构建产物再跑一遍。", src: "keyboard" },
    items: [
      { kind: "injected", label: "插话", text: "别动 vendor 目录。", tone: "steer" },
      mc(2000, 520, 9100, 8200, 150),
      { kind: "denial", tool: "shell_exec", error: "rm -rf build/ vendor/ 被拒绝：包含受保护目录 vendor/" },
      mc(1700, 430, 9300, 8200, 130),
      { kind: "tool", name: "shell_exec", args: "rm -rf build/", argsFull: '{\n  "command": "rm -rf build/"\n}', status: "ok", ms: 90, waitMs: 4100, approval: "danger · 允许一次", result: "" },
      { kind: "interrupt", tool: "shell_exec", reason: "回合被取消（用户停止）" },
    ],
  },
  {
    n: 5, status: "ok", start: "14:27", input: { text: "后台任务 task-7 已结束：2 个包通过，1 个包失败。", src: "task" },
    items: [
      mc(2200, 560, 10800, 10100, 260),
      { kind: "tool", name: "read_file", args: "internal/store/config_store_test.go", argsFull: '{\n  "path": "internal/store/config_store_test.go"\n}', status: "error", ms: 20, error: "file not found", result: "错误：文件不存在：internal/store/config_store_test.go" },
      { kind: "tool", name: "read_file", args: "internal/store/config_test.go", argsFull: '{\n  "path": "internal/store/config_test.go"\n}', status: "ok", ms: 25, result: "package store\n\nfunc TestConfigRoundTrip(t *testing.T) {\n\t// …\n}" },
      { kind: "tool", name: "read_file", args: "internal/store/config_store_test.go", argsFull: '{\n  "path": "internal/store/config_store_test.go"\n}', status: "error", ms: 18, error: "file not found", result: "错误：文件不存在：internal/store/config_store_test.go" },
      { kind: "reply", text: "失败的是 `internal/store` 里一个与本次改动无关的用例（依赖本机时区）。我没有改它。" },
    ],
  },
  {
    n: 6, status: "ok", start: "14:33", input: { text: "好，记一下：这个项目的测试要在 UTC 下跑。", src: "followup", merged: 2 },
    items: [
      mc(1600, 390, 6200, 5800, 90),
      { kind: "misc", ev: "memory_write", name: "写入记忆：项目约定", ms: 120, status: "ok" },
      { kind: "misc", ev: "schedule", name: "空闲整理（2 条记忆合并）", ms: 3400, status: "ok" },
      { kind: "reply", text: "已记下：demo-api 的测试在 UTC 下运行。" },
    ],
  },
];

export function buildRich(): Turn[] {
  return raw.map((t) => ({ ...t, items: t.items.map((it, i) => ({ ...it, id: `t${t.n}-${i}` }) as Item) }));
}

// 子 agent 会话 s05 与几个简单会话共用的小内容
export function buildSmall(title: string, withError = false, running = false): Turn[] {
  const items: Raw[] = [
    mc(1900, 500, 4000, 0, 140),
    { kind: "tool", name: "read_file", args: "README.md", argsFull: '{\n  "path": "README.md"\n}', status: "ok", ms: 30, result: "# demo\n\n示例项目说明……" },
    ...(withError ? [{ kind: "tool", name: "shell_exec", args: "make lint", argsFull: '{\n  "command": "make lint"\n}', status: "error", ms: 1800, error: "exit status 2", result: "lint: 3 problems" } as Raw] : []),
    ...(running ? [{ kind: "tool", name: "shell_exec", args: "go build ./...", argsFull: '{\n  "command": "go build ./..."\n}', status: "running", ms: 4200, result: "" } as Raw] : [{ kind: "reply", text: `完成：${title}。` } as Raw]),
  ];
  const t: RawTurn = { n: 1, status: running ? "running" : withError ? "error" : "ok", start: "13:40", input: { text: title, src: "keyboard" }, items };
  return [{ ...t, items: t.items.map((it, i) => ({ ...it, id: `t1-${i}` }) as Item) }];
}
