<!-- template_id: plan; template_version: 1.3.1 -->
# 监督者流程实施计划

> 状态：Approved 0.3（用户 2026-12-09：“批准监督者流程计划 0.3，开始实施”；0.3 为第 2 轮两轴 PASS 后的未复核修订）

## 修订记录

| 版本 | 日期 | 作者 | 摘要 |
|---|---|---|---|
| 0.1 | 2026-12-09 | Claude | 初稿，消费已批准设计 0.4 |
| 0.2 | 2026-12-09 | Claude | 第 1 轮修订（standards BLOCKED、spec PASS）：<br>- 抽查授权写明次数、总量、超时与失败处理（PM-1）；<br>- 释放只在会话启动、`agent ls`、ACP 三个入口，manifest 等只读诊断不写盘，`TestManifestNoDefinitions` 不变（P-1、PM-7）；<br>- 受影响测试列全，T2 验证改为包级（P-2、PM-6）；<br>- T4 含 schema 基线（P-3）；<br>- 并行任务各用独立 worktree（PM-3）；<br>- 新接口签名、错误归属、路径归一化与比较规则、meta 字段（PM-4、P-5）；<br>- 启动行显示路径（PM-5）；<br>- 退出码记录有界（PM-8）；<br>- 临时文件非 `.md` 后缀（P-6）；<br>- 帮助文本与空列表提示（P-7）；<br>- 回滚写明残留文件的清理（PM-2）；<br>- 波次末加 `make smoke-go` |
| 0.3 | 2026-12-09 | Claude | 第 2 轮两轴均 PASS 后的**未复核修订**（均为 user_visible: false）：<br>- 释放按 SUGA_HOME 路径幂等，不用进程级 once（R2-P-1、R2-PM-1）；<br>- T1 挤掉最晚的 0，全部非 0 时丢弃后来者并写明偏离（R2-P-2、R2-PM-4）；<br>- T4 保留旧基线、另存新基线（R2-P-3）；<br>- fail-closed 补测试隔离 SUGA_HOME（R2-PM-2）；<br>- T5 临时配置清理（R2-PM-3）；<br>- 运行目录与共用 helper（R2-PM-5） |

> 仅语义变化递增版本；纯 identity/provenance/元数据纠正沿用原版本，并在 Git/进度记录中留痕。

- 思考模式：RIGOROUS。
- 核心目标：按设计 0.4 交付四项改动：
  - 工具描述三处措辞；
  - 内置定义嵌入二进制并在启动时释放；
  - `--agent` 接受 `.md` 路径；
  - worker 改动清单带退出码。
- scope freeze：只做设计 0.4 的范围。设计“非目标”的各项不做：运行时阶段强制、内置来源、预算、价格、评测。
- 暴露度：Full（同设计）。
- review budget：两轴一轮，建 ledger；第 1 轮有 `CORE_BLOCKING`，修订后做第 2 轮闭合确认。
- 停止条件：第 2 轮仍有 `CORE_BLOCKING` 时交用户决定。

## 目标与完成定义

1. `agent` 工具描述按设计方案 1 改三处措辞，新增文字 ≤400 字符，测试与 schema 基线同步。
2. 内置定义：
   - `config/agents/` 有 `architect`、`coder`、`reviewer`、`supervisor` 四个定义，经 `config/embed.go` 嵌入；
   - 会话启动（`chat`、`run`）、`agent ls`、ACP 加载定义时释放到 `$SUGA_HOME/agents/`，规则同内置 skill；
   - 只读诊断（`inspect manifest` 等）不释放；
   - 仓库 `.suga/agents/` 移除。
3. `suga chat|run --agent path/to/x.md`：
   - 相对路径按进程当前目录解析；
   - 启动行显示 `agent <name> (file <绝对路径>) model …`；
   - 会话 meta 记录绝对路径，`--resume` 按路径加载，文件被删时报错；
   - 文件路径定义不进入派发列表。
4. worker 改动清单的命令行带退出码，规则按设计方案 3，记录条数有上界。
5. 主机真实模型抽查，结果按设计的通过标准判定并记入 issue。
6. 检查全部通过，不 push、不发版：
   - 容器：`go vet ./...`、`go test -race -count=1 ./...`、staticcheck v0.8.2、`make smoke-go`；
   - 主机 Windows：`go test -count=1 ./...`、`make smoke-go`。

## 范围、排除项与授权

- 范围：suga 仓库（Git root `inhere-tools/suga`），各任务“文件”所列路径，另加 README.md、README.zh-CN.md、CHANGELOG.md（`## 未发布`）。
- 排除：
  - 设计非目标；
  - ACP 的定义选择逻辑（只随释放多出内置定义）；
  - `agentdef` 的查找目录；
  - manifest 等只读诊断的输出（不释放，按磁盘现状列出）。
- 授权：
  - 本地提交为默认授权。
  - 本计划批准后才实施。批准同时授权 T5 的真实模型抽查，范围如下：
    - 至多 2 次运行：首次，加一次调整措辞后的复测；
    - 主机用户默认配置（`%USERPROFILE%\.suga` 的 `config.yaml` 与 `.env`，只读，不打印密钥）；
    - 单次提示量 ≤2M、超时 20 分钟，两次合计 ≤4M；
    - 运行报错（provider、网络）记下原因，不计入次数，最多再跑 1 次；
    - 任一上限触发即停，交用户。
  - push、发版另行授权。
- `host_or_non_offline_action=REQUIRED`

## 输入与批准证据

- 设计：`docs/design/2026-12-09-supervisor-flow-design.md` 0.4，状态行记录用户 2026-12-09 批准原话。
- 设计评审：`docs/review/2026-12-09-supervisor-flow/`（两轴两轮，`review-ledger.json`）。0.3、0.4 为未复核修订，已在 Gate 披露。

## Capability Discovery

### Capability decisions

| capability_id | required_capability | searched_candidates | direct_reuse | thin_adapter_or_owner_extension | decision | proven_gap | duplication_and_lifecycle_risk |
|---|---|---|---|---|---|---|---|
| CAP-01 | 内嵌文件释放到 SUGA_HOME，保护用户改动 | `internal/wiring/builtin_skills.go`（`releaseBuiltinSkills`、`builtinMarker`、`hashBytes`、`readBuiltinMarker`、临时文件加重命名）；`skills/embed.go`；`config/embed.go` | 部分：哈希、标记格式、原子写入可复用 | 同包新增 `builtin_agents.go`，按文件判断（skill 按目录），复用哈希与标记结构，不复制判断代码 | OWNER_EXTENSION | none | 与 skill 释放共用 helper，单一 owner `internal/wiring` |
| CAP-02 | 按文件路径加载一个定义 | `agentdef.Parse(path, data)`（`def.go:95`，要求头部 `name` 等于文件名主干）、`Load`/`Find`（`load.go`）、`loadAgent`（`agent_flag.go`） | 是：`Parse` 已按路径与内容解析 | `agentdef` 增加 `LoadFile`，来源 `file` | OWNER_EXTENSION | none | 无 |
| CAP-03 | 命令退出码 | `res.Metadata["exit_code"]`（`code_exec.go:409`，int）、`changesRegistry.ExecuteTool`（`worker_changes.go`） | 是 | `record` 增加结果参数 | OWNER_EXTENSION | none | 无 |

### New module candidates

| candidate_id | capability_id | proposed_module | searched_candidates | direct_reuse_gap | thin_adapter_or_owner_extension_gap | proven_gap | unique_owner_and_lifecycle | deletion_or_merge_handling |
|---|---|---|---|---|---|---|---|---|
| NONE | none | none | none | none | none | none | none | none |

### Rejected new tools

| rejected_candidate | capability_id | deletion_test_and_reason |
|---|---|---|
| NONE | none | none |

## 前置检查与 fail-closed 条件

- workspace baseline（计划 0.1 提交时）：Git root `inhere-tools/suga`，branch `main`，HEAD `4c29e285`，`git status --short` 为空（评审报告随下一次提交入库）。实施基线以建 worktree 时 main HEAD 为准，记入 progress。
- worktree（主机 `tmp/next-b/mkwt.ps1` 建，都从同一基线分出）：
  - `.worktrees/sv`（`feat/supervisor`，T2、T3 顺序进行，最终合入分支）；
  - `.worktrees/sv1`（`feat/sv-exit`，T1）；
  - `.worktrees/sv4`（`feat/sv-desc`，T4）。
  - 波次 1 结束后，我在 `sv` 里 `git merge` 合入 `feat/sv-exit` 与 `feat/sv-desc`。
- 运行方式：
  - 任务验证命令的运行目录为各自 worktree 根（相对 Git root）。
  - 容器 Go 命令前加 `TMPDIR=/tmp/sgotmp GOWORK=off`。
  - git 每条命令用 `--git-dir/--work-tree` 前缀，不 export，测试命令不带 GIT_DIR。
  - 所有 gofer job 带 `--plan <本批 plan>`。
- expected paths/symbols：
  - `agent.go` `Description`、`agent_worker.go` `workerDescription`；`agent_def_test.go` `TestAgentSchemaBaseline` 与 `testdata/agent_schema_baseline_76ac0236.json`；
  - `worker_changes.go` `workerChanges.record/Text/Fill`、`changesRegistry.ExecuteTool`、`maxShellListed`；
  - `builtin_skills.go` `builtinMarker`、`hashBytes`、`readBuiltinMarker`；`config/embed.go` `Files`；
  - `agentdef` `Parse`、`Load`、`Find`、`Source`/`SourceProject`/`SourceUser`；
  - `agent_flag.go` `agentRoots`、`loadAgent`、`loadDispatchable`、`resumeAgent`、`applyAgent`；`run.go` `--agent` 帮助；`agent.go` `writeAgentListing` 空列表提示；`acp_agent.go` `acpAgents`；
  - `wiring.AgentOptions.Meta`（`{"name","source"}`）、`wiring.SessionAgent`；
  - 受影响测试：`TestAgentList`、`TestAgentListDispatch`、`TestRunAgentDispatch`、`TestACPAgentDispatch`、`acp_agent_test.go`（期望 `{"coder"}` 处）、`TestExampleAgentDefinitions`、`test/ptye2e` 中依赖派发列表的场景。
- fail-closed：
  - 暂存区出现非本任务文件时停，不提交。
  - 测试不得写真实的 `~/.suga`：凡经过释放入口的测试都用 `t.Setenv("SUGA_HOME", t.TempDir())`；发现写入真实目录即停。
  - T5 触发授权中的任一上限即停。

## 波次与依赖

- 波次 1，三个任务并行，各用独立 worktree：
  - T1（suga，opencode-go/deepseek-v4.1-flash）；
  - T2（sonnet）；
  - T4（suga，command-code/deepseek-v4.1-flash）。
- 合并：我把 `feat/sv-exit`、`feat/sv-desc` 合入 `feat/supervisor`。
- 波次 2：T3（sonnet，`sv`）。它与 T2 同改 `agent_flag.go`、README，所以在 T2 之后。
- 波次末（运行目录 `.worktrees/sv`，合并之后）：
  - 容器：`go vet ./...`、`go test -race -count=1 ./...`、staticcheck、`make smoke-go`；
  - 主机 Windows：`go test -count=1 ./...`、`make smoke-go`。
- 波次 3（我）：T5。

## 任务

### T1 worker 改动清单带退出码

- 文件: `internal/wiring/worker_changes.go`、新建 `internal/wiring/worker_changes_test.go`。
- 动作:
  - 签名 `func (c *workerChanges) record(call agentcore.ToolCall, res *agentcore.ToolResult)`；`changesRegistry.ExecuteTool` 照旧只在 `err == nil && res != nil && !res.IsError` 时调用。
  - shell 记录改为 `shellRun{cmd string; exit string}`：退出码取 `res.Metadata["exit_code"]`（int；缺失写 `?`）。
  - 存储有界，最多 `maxShellListed`（30）条：
    - 满时新命令非 0，挤掉最晚的一条 0（保留的 0 是最早执行的，与设计“按执行顺序补足”一致）；
    - 全部都是非 0 时丢弃新命令。这是对设计“保留全部非 0”的有意偏离：存储须有上界，省略数仍计入末行。
    - 被丢弃的计入省略数；`shellRuns` 照常计每次运行。
  - `Text()` 按执行顺序输出 `- $ <cmd> (exit N)`；末行 `- ... and N more command(s)`，N 为省略数。
- 验证（运行目录 `.worktrees/sv1`）: `go test -count=1 -run 'TestWorkerChanges' ./internal/wiring/`。用例：
  - 0、非 0、-1；缺失 `exit_code`；
  - 35 条含 3 条非 0：3 条都在、顺序正确、`... and 5 more`；
  - 35 条全非 0：前 30 条、`... and 5 more`；
  - 先 30 条 0、后 2 条非 0：保留前 28 条 0 与 2 条非 0、`... and 2 more`。
  - 反向验证：`Text` 不输出退出码时用例失败。
- 完成标准: 用例通过；`main` 上原有 `./internal/wiring/` 用例在波次末全量中通过。
- 依赖: 无。
- 推荐执行者: suga（opencode-go/deepseek-v4.1-flash）。

### T2 内置定义嵌入与释放

- 文件:
  - `git mv .suga/agents/{architect,coder,reviewer}.md config/agents/`；新增 `config/agents/supervisor.md`；
  - `config/embed.go`：新增 `//go:embed agents` 的 `var Agents embed.FS`；
  - 新 `internal/wiring/builtin_agents.go`、`builtin_agents_test.go`；必要时从 `builtin_skills.go` 提出共用 helper（行为不变）；
  - `internal/cli/agent_flag.go`、`internal/cli/agent.go`（`agent ls`）、`internal/cli/acp_agent.go`、`internal/cli/run.go`（`--agent` 帮助）；
  - 受影响测试（见前置检查）及 `TestExampleAgentDefinitions`（改读 `config.Agents`）；
  - README.md、README.zh-CN.md 定义一节。
- 动作:
  - `func ReleaseBuiltinAgents(sugaHome, version string, src fs.FS) error`（`internal/wiring`）：
    - 逐个 `*.md` 独立判断：不存在则写；标记记录的哈希与现文件一致且内嵌内容不同则替换；其余不动。
    - 标记文件 `$SUGA_HOME/agents/.suga-builtin.json`，内容 `{"version":"…","files":{"<name>.md":"<sha256>"}}`，最后写。
    - 写入用同目录临时文件 `.<name>.<rand>.tmp`（不以 `.md` 结尾）加重命名。
    - 释放判断写成不碰文件系统的纯函数，便于测试（GR108）。
    - 错误由调用方记 `slog.Warn`，归 `internal/wiring`。
  - `func EnsureBuiltinAgents()`（`internal/wiring`）：解析 SUGA_HOME 后调用释放；按 SUGA_HOME 绝对路径记录本进程已释放过的目录（`sync.Map`），同一目录只释放一次，测试中切换 SUGA_HOME 时新目录照常释放；失败只告警。
  - 共用 helper：从 `builtin_skills.go` 提出的函数保持原签名（`hashBytes(data []byte) string`、`readBuiltinMarker(dir string) (builtinMarker, bool)`），只移动、不改行为。
  - 调用点：
    - `applyAgent` 开头（覆盖 `chat`、`run` 的 `--agent` 与随后的 `loadDispatchable`）；
    - 不带 `--agent` 时会话装配派发列表之前；
    - `agent ls`；`acpAgents`；ACP 装配派发列表处（`acp.go:116`）。
    - `inspect manifest`（`manifest.go:32`）不调用。
    - `agentRoots`、`loadDispatchable` 本身不写盘。
  - `supervisor.md`：
    - 工具不收窄；`description` ≤120 字符；
    - 正文按设计“关键流程”写四个阶段与核对规则；
    - 开头写“项目规则（AGENTS.md 等）与用户指定的流程优先，本流程只补它们没有规定的部分”；
    - 写明被派为子 agent 时只完成交给它的任务、不套用流程。
  - `run.go` 的 `--agent` 帮助与 `agent ls` 空列表提示改为新的来源说明（`$SUGA_HOME/agents` 含内置定义）。
  - README 改查找与示例的说明：内置定义的来源、释放规则、覆盖方式（改用户目录文件、同名项目定义）、残留清理。
- 验证（运行目录 `.worktrees/sv`）: `go test -count=1 ./internal/wiring/ ./internal/cli/`（包级，受影响用例多）。用例：
  - 首次写入、升级替换未改文件、用户改过不动、无标记的同名用户文件不动、标记损坏不动、目录不可写只告警、崩溃残留的 `.tmp` 不被 `agentdef.Load` 读入；
  - `suga agent ls --json` 经 `app.Run` 列出 4 个内置定义（GR110）；
  - `suga inspect manifest --json` 不在 SUGA_HOME 写文件，`TestManifestNoDefinitions` 不改 golden 通过；
  - 四个定义的 `description` ≤120 字符。
  - 反向验证：去掉“用户改过不动”的哈希比对，对应用例失败。
- 完成标准: 上述通过；`git ls-files .suga/agents` 为空；受影响测试的期望改为含内置定义，每处在提交说明里列出。
- 依赖: 无。
- 推荐执行者: sonnet 子 agent。

### T3 `--agent` 接受定义文件路径

- 文件: `internal/agentdef/def.go`（`SourceFile = "file"`）、`internal/agentdef/load.go` 及测试、`internal/wiring/agent_options.go`、`internal/wiring/runtime_methods.go`（`SessionAgent`）、`internal/cli/agent_flag.go`、`internal/cli/agent_test.go`、README.md、README.zh-CN.md。
- 动作:
  - `func IsPath(v string) bool`：以 `.md` 结尾或含 `/`、`\` 时为 true。
  - `func LoadFile(path string) (Definition, error)`：
    - 要求绝对路径；`os.ReadFile` 后调用 `Parse`，头部 `name` 须等于文件名主干（沿用 `Parse` 规则）；
    - 返回 `Source{Kind: SourceFile, Path: path}`；
    - 错误文案 `agent file <path>: <原因>`，归 `agentdef`。
  - 归一化顺序：`IsPath` → `filepath.Abs`（进程当前目录）→ `filepath.Clean` → `LoadFile` → `Check` → `Resolve`。`loadAgent` 按 `IsPath` 分支。
  - meta：`AgentOptions` 增加 `Path string`；`Meta()` 在 `Path` 非空时加 `"path"` 键（`{"name","source","path"}`，旧会话无此键）。`SessionAgent` 有 `path` 时返回路径，否则返回名。
  - `resumeAgent`：
    - 记录值与 `--agent` 都是路径时，归一化后比较，Windows 用 `strings.EqualFold`；
    - 名与路径混用视为不一致，沿用现有错误文案；
    - 记录为路径而 `--agent` 为空时，按路径加载。
  - 启动行沿用 `eff.Source.String()`，即 `file <绝对路径>`。
  - 文件路径定义不加入 `loadDispatchable`（天然成立，加用例守住）。
  - ACP 不改：ACP 的定义选择按名，路径会话在 ACP 中按现有“名不在列表”处理。
- 验证（运行目录 `.worktrees/sv`）: `go test -count=1 -run 'TestLoadFile|TestIsPath|TestAgentPath|TestAgentResume' ./internal/agentdef/ ./internal/cli/`。用例：
  - 相对与绝对路径；`.md` 与含分隔符的判定；`name` 不等于文件名报错；
  - 经 `app.Run([]string{"run","--agent","x/y.md",...})` 用假模型启动，检查启动行与 meta（GR110）；
  - `--resume` 按路径加载；文件删除后恢复报错；名路径混用报错；不进派发列表。
  - 反向验证：`resumeAgent` 不认路径时，恢复用例失败。
- 完成标准: 用例通过；README 写明用法与恢复规则。
- 依赖: T2。
- 推荐执行者: sonnet 子 agent。

### T4 工具描述三处措辞

- 文件: `pkg/agentcore/tools/native/agent.go`、`agent_worker.go`、`agent_test.go`、`agent_worker_test.go`、`agent_def_test.go`、新增 `testdata/agent_schema_baseline_supervisor.json`。
- 动作:
  - 按设计方案 1 改后台、报告、worker 三处英文措辞，新增文字合计 ≤400 字符。
  - 描述仍只依赖类型开关（固定前缀约束，`docs/research/2026-10-23-fixed-prefix-tools-report.md`）。
  - 测试断言新句子。
  - schema 基线：
    - 保留 `testdata/agent_schema_baseline_76ac0236.json` 不动，用 `SUGA_GOLDEN_WRITE` 另存新基线 `testdata/agent_schema_baseline_supervisor.json`，`agentGoldenFile` 指向新文件；
    - 新增断言：新旧两个基线文件除各 `description` 外逐字相同，描述长度差 ≤400；
    - 测试注释写明本次有意改变描述。
- 验证（运行目录 `.worktrees/sv4`）: `go test -count=1 -run 'TestAgentTool$|TestAgentWorkerSchema|TestAgentSchemaBaseline' ./pkg/agentcore/tools/native/`。反向验证：去掉后台一句的新措辞，断言失败。
- 完成标准: 用例通过；`pkg/agentcore/layering_test.go` 在波次末全量中通过。
- 依赖: 无。
- 推荐执行者: suga（command-code/deepseek-v4.1-flash）。

### T5 真实模型抽查、CHANGELOG 与合入（我）

- 文件: `CHANGELOG.md`（`## 未发布`）；抽查输出在 WP `tmp/suga-sv/`，不入库。
- 动作:
  - 主机在 `sv` worktree 构建二进制。在 `git archive f1676ff` 解出的临时目录里，用临时 SUGA_HOME（复制默认配置的 `config.yaml` 与 `.env`，不打印、不入库；运行结束后由同一脚本删除整个临时目录，并在日志里确认已删除）运行 `suga run --agent supervisor`，提示词用 `repo-fix-glob` 的问题描述，超时 20 分钟。
  - 导出 trace，按设计通过标准判定：
    - 实施阶段派了至少一个 worker；
    - 最后一个 worker 结束后，父会话读调用的路径集合 ⊆ 改动清单文件集合。
  - 不过时，只调整 `supervisor.md` 措辞再测一次（Corrective，记 progress）。仍不过，按设计回到用户。
  - CHANGELOG 写四项改动；标注工具描述是可单独回滚的行为变更；写明内置定义会释放到用户目录。
  - 合入：先提交 tracker，再在主机合并，确认 `merge_rc=0`、`is_ancestor=0`、CHANGELOG 已发布小节与 `v0.64.0` 一致，然后单独清理三个 worktree 与分支。
- 验证: 抽查结论与 trace 摘要写进 `suga-q864` 评论；合并后容器 `go test -count=1 ./internal/... ./pkg/...` 通过。
- 完成标准: 合入 main；`suga-q864` 关闭。
- 依赖: T1–T4 与波次末检查。

## 回滚与恢复

- 每个任务独立提交，可单独 revert。
- T2 回滚后，已释放到 `$SUGA_HOME/agents/` 的 4 个文件与标记文件会留下，继续出现在派发列表。清理方法（README 写明）：
  - 删除标记文件里列出、且未被改过的文件，再删标记文件；
  - 改过的文件由用户决定。
- 恢复点：每个任务的最后提交。中断时按任务粒度重派，进度记在本批 gofer plan 的 todo 评论。

## 人工 Gate

- 本计划批准后才开始 T1；批准同时授权 T5 的真实模型抽查（次数与上限见“授权”）。
- T5 触发上限，或两次都不过时，回到用户。
- push、发版另行授权。

## 可追溯性

| 设计条目 | 任务 | 验证 |
|---|---|---|
| 方案 1 / D2 / D7 工具描述 | T4 | 描述断言、schema 基线与长度差 |
| 方案 2 / D5 内置定义与释放 | T2 | `TestReleaseBuiltinAgents`、`agent ls` 分发测试、manifest 不写盘 |
| `supervisor` 正文、项目规则优先 | T2 | 正文审查、T5 抽查 |
| 方案 2b / D6 `--agent` 路径 | T3 | `TestLoadFile`、`TestAgentPath`、`TestAgentResume` |
| 方案 3 / D4 退出码 | T1 | `TestWorkerChanges` |
| D3 抽查与通过标准 | T5 | trace 判定记录 |
| 受影响项目 xhen | T4、T5 | CHANGELOG 行为变更说明 |

## 完成 Gate 与剩余工作

- 完成：T1–T5 完成标准满足。
- 剩余：设计非目标保持 deferred；`suga-bzjn`、`suga-glut`、`suga-vsim` 不在本批。
