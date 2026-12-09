<!-- template_id: plan; template_version: 1.3.1 -->
# 监督者流程实施计划

> 状态：Draft 0.1 / 待人工计划批准

## 修订记录

| 版本 | 日期 | 作者 | 摘要 |
|---|---|---|---|
| 0.1 | 2026-12-09 | Claude | 初稿，消费已批准设计 0.4 |

> 仅语义变化递增版本；纯 identity/provenance/元数据纠正沿用原版本，并在 Git/进度记录中留痕。

- 思考模式：RIGOROUS。
- 核心目标：按设计 0.4 交付四项改动：
  - 工具描述三处措辞；
  - 内置定义嵌入二进制并在启动时释放；
  - `--agent` 接受 `.md` 路径；
  - worker 改动清单带退出码。
- scope freeze：只做设计 0.4 的范围。设计“非目标”的各项不做：运行时阶段强制、内置来源、预算、价格、评测。
- 暴露度：Full（同设计）。
- review budget：两轴一轮，建 ledger；有 `CORE_BLOCKING` 时修订后一轮闭合确认。
- 停止条件：第 2 轮仍有 `CORE_BLOCKING` 时交用户决定。

## 目标与完成定义

1. `agent` 工具描述按设计方案 1 改三处措辞，新增文字 ≤400 字符，测试断言同步。
2. `config/agents/` 有 `architect`、`coder`、`reviewer`、`supervisor` 四个定义，经 `config/embed.go` 嵌入。
   - 启动时释放到 `$SUGA_HOME/agents/`：首次写入；升级时替换未被改过的；用户改过或用户自己的同名文件不动；失败只告警。
   - 加载定义列表的地方（`--agent`、`agent ls`、ACP）都先释放。
   - 仓库 `.suga/agents/` 移除。
3. `suga chat|run --agent path/to/x.md` 可用：相对路径按当前目录解析；会话 meta 记录绝对路径；`--resume` 按路径加载；文件被删时报错。文件路径定义不进入派发列表。
4. worker 改动清单的命令行带退出码，规则按设计方案 3。
5. 主机真实模型抽查一次，结果按设计的通过标准判定并记入 issue。
6. 检查全部通过：
   - 容器：`go vet ./...`、`go test -race -count=1 ./...`、staticcheck v0.8.2；
   - 主机 Windows：`go test -count=1 ./...`。
   - 不 push、不发版。

## 范围、排除项与授权

- 范围：suga 仓库（Git root `inhere-tools/suga`）：
  - `pkg/agentcore/tools/native/agent.go`、`agent_worker.go` 及其测试；
  - `internal/wiring/worker_changes.go`，新增 `internal/wiring/builtin_agents.go` 及测试；
  - `internal/agentdef/`、`internal/cli/agent_flag.go` 及测试；
  - `config/agents/`、`config/embed.go`、`.suga/agents/`（移除）；
  - `internal/cli/testdata/manifest_*.golden.json`；
  - README.md、README.zh-CN.md、CHANGELOG.md（未发布一节）。
- 排除：设计非目标；ACP 的定义选择逻辑（只随释放多出内置定义）；`agentdef` 的查找目录。
- 授权：
  - 本地提交为默认授权。
  - 本计划批准后才实施，批准即授权 T5 的一次真实模型抽查（主机，用户默认配置）。
  - push、发版另行授权。
- `host_or_non_offline_action=REQUIRED`

## 输入与批准证据

- 设计：`docs/design/2026-12-09-supervisor-flow-design.md` 0.4，状态行记录用户 2026-12-09 批准原话。
- 设计评审：`docs/review/2026-12-09-supervisor-flow/`（两轴两轮，`review-ledger.json`）。0.3、0.4 为未复核修订，已在 Gate 披露。

## Capability Discovery

### Capability decisions

| capability_id | required_capability | searched_candidates | direct_reuse | thin_adapter_or_owner_extension | decision | proven_gap | duplication_and_lifecycle_risk |
|---|---|---|---|---|---|---|---|
| CAP-01 | 内嵌文件启动时释放到 SUGA_HOME，保护用户改动 | `internal/wiring/builtin_skills.go`（`releaseBuiltinSkills`、`builtinMarker`、`hashBytes`、`readBuiltinMarker`、临时目录加重命名）；`skills/embed.go`；`config/embed.go` | 部分：哈希、标记格式、原子写入可复用 | 同包新增 `builtin_agents.go`，按文件判断（skill 按目录），复用哈希与标记结构，不复制判断代码 | OWNER_EXTENSION | none | 与 skill 释放共用 helper，单一 owner `internal/wiring` |
| CAP-02 | 按文件路径加载一个定义 | `agentdef.Parse(path, data)`（`def.go:95`）、`Load`/`Find`（`load.go`）、`loadAgent`（`agent_flag.go`） | 是：`Parse` 已按路径与内容解析 | `agentdef` 增加 `LoadFile(path)`，内部 `os.ReadFile` + `Parse`，来源 `file` | OWNER_EXTENSION | none | 无 |
| CAP-03 | 命令退出码 | `res.Metadata["exit_code"]`（`code_exec.go:409`）、`changesRegistry.ExecuteTool`（`worker_changes.go`） | 是 | `record` 增加结果参数 | OWNER_EXTENSION | none | 无 |

### New module candidates

| candidate_id | capability_id | proposed_module | searched_candidates | direct_reuse_gap | thin_adapter_or_owner_extension_gap | proven_gap | unique_owner_and_lifecycle | deletion_or_merge_handling |
|---|---|---|---|---|---|---|---|---|
| NONE | none | none | none | none | none | none | none | none |

### Rejected new tools

| rejected_candidate | capability_id | deletion_test_and_reason |
|---|---|---|
| NONE | none | none |

## 前置检查与 fail-closed 条件

- workspace baseline（计划提交时）：
  - Git root `inhere-tools/suga`，branch `main`，HEAD 为本计划所在提交，`git status --short` 为空；
  - 实施基线以建 worktree 时 main HEAD 为准，记入 progress。
- 运行目录：
  - worktree `.worktrees/sv`（分支 `feat/supervisor`，主机 `tmp/next-b/mkwt.ps1` 建）。
  - 容器 Go 命令前加 `TMPDIR=/tmp/sgotmp GOWORK=off`。
  - git 每条命令用 `--git-dir/--work-tree` 前缀，不 export。
  - 所有 gofer job 带 `--plan <本批 plan>`。
- expected paths/symbols：
  - `agent.go` `Description`（后台、报告两句）、`agent_worker.go` `workerDescription`；
  - `worker_changes.go` `workerChanges.record/Text/Fill`、`changesRegistry.ExecuteTool`、`maxShellListed`；
  - `builtin_skills.go` `builtinMarker`、`hashBytes`、`readBuiltinMarker`；
  - `config/embed.go` `Files`；
  - `agentdef` `Parse`、`Load`、`Find`、`Source`/`SourceProject`/`SourceUser`；
  - `agent_flag.go` `agentRoots`、`loadAgent`、`resumeAgent`、`applyAgent`；`wiring.SessionAgent`、`AgentOptions{Name,Source}`；
  - `manifest_definition_test.go` `TestManifestNoDefinitions`；`agent_test.go` `TestExampleAgentDefinitions`（读 `.suga/agents`）。
- 已知连带影响：内置定义释放后，任何会话的派发列表都有 4 个定义。
  - `TestManifestNoDefinitions` 的前提（无定义时 schema 与基线逐字相同）不再成立。
  - T2 把它改为“只有内置定义时”的 golden，并在测试注释写明原因。
- fail-closed：
  - 并行任务的暂存区出现非本任务文件时停，不提交。
  - 测试里不得带 GIT_DIR 环境变量。
  - T5 抽查单次运行提示量超过 2M 即停，交用户。

## 波次与依赖

- 波次 1，三个任务并行，文件不重叠：
  - T1（suga，opencode-go/deepseek-v4.1-flash）：`internal/wiring/worker_changes*`；
  - T2（sonnet）：`config/`、`.suga/agents/`、`internal/wiring/builtin_agents*`、`agentRoots`、manifest golden、README 定义一节；
  - T4（suga，command-code/deepseek-v4.1-flash）：`pkg/agentcore/tools/native/agent*.go`。
- 波次 2：T3（sonnet）`--agent` 路径。与 T2 同改 `agent_flag.go` 与 README，故在 T2 之后。
- 波次末：容器 `go vet ./...`、`go test -race -count=1 ./...`、staticcheck；主机 Windows `go test -count=1 ./...`。
- 波次 3（我）：T5 真实模型抽查、CHANGELOG、合入。

## 任务

### T1 worker 改动清单带退出码

- 文件: `internal/wiring/worker_changes.go`、新建 `internal/wiring/worker_changes_test.go`。
- 动作:
  - `record(call, res)`：shell 调用记录（命令, 退出码），退出码取 `res.Metadata["exit_code"]`（int 或 float64，缺失写 `?`）。
  - `Text()` 写 `- $ <cmd> (exit N)`。
  - 超出 `maxShellListed` 时保留全部非 0，再按执行顺序补足 0；输出按执行顺序；末行 `- ... and N more command(s)` 的 N 为省略条数；`shellRuns` 不变。
  - 未运行（`IsError`、err）的调用仍不记录。
- 验证（运行目录 `.worktrees/sv`）: `go test -count=1 -run 'TestWorkerChanges' ./internal/wiring/`。用例：
  - 退出码 0、非 0、-1（超时）；
  - `IsError` 不列出；
  - 35 条中有 3 条非 0 时 3 条都在且按执行顺序、`... and 5 more`。
  - 反向验证：`Text` 不输出退出码时用例失败。
- 完成标准: 用例通过；原有 worker 用例（`./internal/wiring/` 全包）通过。
- 依赖: 无。
- 推荐执行者: suga（opencode-go/deepseek-v4.1-flash）。

### T2 内置定义嵌入与释放

- 文件:
  - `git mv .suga/agents/{architect,coder,reviewer}.md config/agents/`，新增 `config/agents/supervisor.md`；
  - `config/embed.go` 新增 `//go:embed agents` 的 `Agents embed.FS`；
  - 新 `internal/wiring/builtin_agents.go` 及 `builtin_agents_test.go`；
  - 必要时从 `builtin_skills.go` 提出共用 helper（不改其行为）；
  - `internal/cli/agent_flag.go` `agentRoots`；
  - `internal/cli/testdata/manifest_*.golden.json` 与 `manifest_definition_test.go` 注释；
  - `internal/cli/agent_test.go` `TestExampleAgentDefinitions`（改读嵌入的 `config.Agents`，断言 4 个定义、`reviewer` 只读、`supervisor` 不收窄）；
  - README.md、README.zh-CN.md 定义一节。
- 动作:
  - `ReleaseBuiltinAgents(sugaHome, version string, src fs.FS) error`：逐个 `.md` 判断，规则按设计方案 2。
    - 标记文件 `$SUGA_HOME/agents/.suga-builtin.json`，格式 `{"version": "...", "files": {"<name>.md": "<sha256>"}}`。
    - 写入用同目录临时文件加重命名；标记最后写。
  - `agentRoots` 在返回前调用释放，失败只 `slog.Warn`。
  - `supervisor.md`：
    - 工具不收窄；`description` ≤120 字符；
    - 正文按设计“关键流程”写四个阶段与核对规则；
    - 开头写“项目规则（AGENTS.md 等）与用户指定的流程优先，本流程只补它们没有规定的部分”；
    - 写明被派为子 agent 时只完成交给它的任务、不套用流程。
  - README 改查找与示例的说明：内置定义的来源与释放规则、如何覆盖（同名项目定义、改用户目录文件）。
- 验证: `go test -count=1 -run 'TestReleaseBuiltinAgents|TestManifestNoDefinitions|TestAgentList|TestExampleAgentDefinitions' ./internal/wiring/ ./internal/cli/`。
  - 用例：首次写入、升级替换未改文件、用户改过不动、无标记的同名用户文件不动、目录不可写只告警、Windows 路径。
  - `suga agent ls --json` 经 `app.Run` 列出 4 个内置定义（GR110）。
  - 反向验证：去掉“用户改过不动”的哈希比对，对应用例失败。
- 完成标准: 用例通过；`git ls-files .suga/agents` 为空；四个定义的 `description` ≤120 字符（测试断言）。
- 依赖: 无。
- 推荐执行者: sonnet 子 agent。

### T3 `--agent` 接受定义文件路径

- 文件: `internal/agentdef/load.go`（或新 `file.go`）及测试、`internal/agentdef/def.go`（`SourceFile`）、`internal/cli/agent_flag.go`、`internal/cli/agent_test.go`、README.md、README.zh-CN.md。
- 动作:
  - `agentdef.IsPath(v string) bool`：以 `.md` 结尾或含 `/`、`\`。
  - `agentdef.LoadFile(path string) (Definition, error)`：
    - 绝对路径；`os.ReadFile` 后调用 `Parse`；
    - `Source{Kind: SourceFile, Path: <abs>}`；
    - 错误文案“agent file <path>: …”，归 `agentdef`。
  - `applyAgent`/`loadAgent`：值为路径时先 `filepath.Abs`（相对当前目录），走 `LoadFile`，再按现有 `Check`/`Resolve`。
  - 会话 meta 记录绝对路径（`AgentOptions` 记录值改用调用方给的引用：名或绝对路径）。
  - `resumeAgent` 比较记录值与 `--agent`：路径按绝对路径比较。
  - 文件路径定义不加入 `loadDispatchable`。
- 验证: `go test -count=1 -run 'TestLoadFile|TestAgentPath' ./internal/agentdef/ ./internal/cli/`。用例：
  - 相对与绝对路径；`.md` 与含分隔符的判定；头部错误报错；
  - 经 `app.Run([]string{"run","--agent","x/y.md",...})` 用假模型启动并检查 meta（GR110）；
  - `--resume` 按路径加载；文件删除后恢复报错；不进派发列表。
  - 反向验证：`resumeAgent` 不认路径时，恢复用例失败。
- 完成标准: 用例通过；README 写明用法与恢复规则。
- 依赖: T2（同改 `agent_flag.go`、README）。
- 推荐执行者: sonnet 子 agent。

### T4 工具描述三处措辞

- 文件: `pkg/agentcore/tools/native/agent.go`、`agent_worker.go`、`agent_test.go`、`agent_worker_test.go`。
- 动作:
  - 按设计方案 1 改后台、报告、worker 三处英文措辞。
  - 新增文字合计 ≤400 字符；描述仍只依赖类型开关（固定前缀约束，`docs/research/2026-10-23-fixed-prefix-tools-report.md`）。
  - 测试断言新句子。
- 验证: `go test -count=1 -run 'TestAgentTool$|TestAgentWorkerSchema' ./pkg/agentcore/tools/native/`；测试计算改前后描述长度差 ≤400。
- 完成标准: 用例通过；`pkg/agentcore/layering_test.go` 通过。
- 依赖: 无。
- 推荐执行者: suga（command-code/deepseek-v4.1-flash）。

### T5 真实模型抽查、CHANGELOG 与合入（我）

- 文件: `CHANGELOG.md`（`## 未发布`）；抽查输出在 WP `tmp/suga-sv/`，不入库。
- 动作:
  - 主机构建 worktree 二进制，在 `git archive f1676ff` 解出的临时目录里运行 `suga run --agent supervisor`，提示词用 `repo-fix-glob` 任务的问题描述。
  - 导出 trace，按设计通过标准判定：
    - 实施阶段派了至少一个 worker；
    - 最后一个 worker 结束后，父会话读调用的路径集合 ⊆ 改动清单文件集合。
  - 不过时只调整措辞再测一次（属 Corrective，记 progress）；仍不过，按 Q1=B 收窄需回到用户。
  - CHANGELOG 写四项改动，标注工具描述是可单独回滚的行为变更。
  - 先提交 tracker，再在主机合并：`merge_rc=0`、`is_ancestor=0`，CHANGELOG 已发布小节与 `v0.64.0` 一致，然后单独清理。
- 验证: 抽查结论与 trace 摘要写进 `suga-q864` 评论；合并后容器 `go test -count=1 ./internal/... ./pkg/...` 通过。
- 完成标准: 合入 main；`suga-q864` 关闭。
- 依赖: T1–T4 与波次末检查。

## 回滚与恢复

- 每个任务独立提交，可单独 revert。
- T2 回滚会让已释放到用户目录的文件留下；它们没有被改过时，下次升级会按标记替换，不需手动处理。
- 恢复点：每个任务的最后提交。中断时按任务粒度重派，进度记在本批 gofer plan 的 todo 评论。

## 人工 Gate

- 本计划批准后才开始 T1；批准同时授权 T5 的一次真实模型抽查。
- T5 抽查两次都不过时回到用户。
- push、发版另行授权。

## 可追溯性

| 设计条目 | 任务 | 验证 |
|---|---|---|
| 方案 1 / D2 / D7 工具描述 | T4 | 描述断言与长度差 |
| 方案 2 / D5 内置定义与释放 | T2 | `TestReleaseBuiltinAgents`、`agent ls` 分发测试 |
| `supervisor` 正文、项目规则优先 | T2 | 正文审查、T5 抽查 |
| 方案 2b / D6 `--agent` 路径 | T3 | `TestLoadFile`、`TestAgentPath` |
| 方案 3 / D4 退出码 | T1 | `TestWorkerChanges` |
| D3 抽查与通过标准 | T5 | trace 判定记录 |
| 受影响项目 xhen | T4 | CHANGELOG 行为变更说明 |

## 完成 Gate 与剩余工作

- 完成：T1–T5 完成标准满足。
- 剩余：设计非目标保持 deferred；`suga-bzjn`、`suga-glut`、`suga-vsim` 不在本批。
