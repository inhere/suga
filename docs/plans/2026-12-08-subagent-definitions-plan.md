<!-- template_id: plan; template_version: 1.3.1 -->
# 子 agent 使用 agent 定义（suga-fuqg 第二期）实施计划

> 状态：Draft 0.1 / 待人工计划批准

## 修订记录

| 版本 | 日期 | 作者 | 摘要 |
|---|---|---|---|
| 0.1 | 2026-12-08 | Claude | 初稿，消费已批准设计 0.3（Q1=A） |

> 仅语义变化递增版本；纯 identity/provenance/元数据纠正沿用原版本，并在 Git/进度记录中留痕。

- 思考模式：RIGOROUS。
- 核心目标：实现设计 0.3：`agent` 工具可选参数 `agent` 按名派发定义；能力 = 内置类型上限 ∩ 主会话定义白名单 ∩ 被派发定义白名单；提示词、模型按设计优先级；schema、manifest、`agent ls`、Meta、trace、页脚一致。
- scope freeze：只做设计 0.3 范围；不做 `fork` 用定义、定义 `thinking` 对子 agent 生效、新定义字段、ACP 会话级缓存。
- 暴露度：Full（同设计）。review budget：两轴独立评审，ledger schema 2.2.0，第 1 轮全 PASS 即止；报告在 `docs/review/2026-12-08-subagent-definitions-plan/`。

## 目标与完成定义

1. 有可派发定义时，`agent` 工具 schema 多一个参数 `agent`（enum 与描述同一组，按名排序前 20 个，description 截到 120 字符）；无可派发定义时 schema 与 `suga manifest` 输出与改动前逐字相同。
2. 派发：`Dispatch` 中按名找到定义 → 复核可派发 → `agentdef.Resolve(def, agentdef.Flags{})` → 工具 = 类型上限 −disabled ∩ 主定义白名单 ∩ 被派发定义白名单；`read_only`+`worker`、`fork`+`agent`、交集为空、未知名都在起子会话前以工具错误返回。
3. 模型：调用参数 `model` > 定义 `model` > `agents.model` > 父模型；定义 `model` 按可切换集合 `Ref()` 归一化后校验。子会话 `AgentPrompt` = 定义正文。
4. 子会话 Meta `agent`（结构同第一期 `{name, source}`）、trace 子 agent 事件 attr `agent`、报告页脚显示 `<type> · <name>`。
5. `suga agent ls` 文本对不可派发定义加原因列，`--json` 加 `dispatch_error`（空 = 可派发）；`--no-project-rules` 时项目定义不可派发（原因写明）。
6. chat/run 不带 `--agent` 也加载 `Dispatch`；ACP 每回合加载；manifest 命令同样填入。
7. 容器 `go test -race ./...`、staticcheck、`make smoke-go`，主机 Windows `go test ./...`、`make smoke-go` 通过；真实 provider 一轮派发与 ACP probe 一轮派发；合入 main、主机安装；不 push、不发版。

## 范围、排除项与授权

- 范围：suga 仓库（Git root `inhere-tools/suga`）：`pkg/agentcore/tools/native/agent.go`（参数、schema、页脚）、`internal/wiring`（`agent_options.go`、新 `subagent_def.go`、`subagent.go`、`subagent_worker.go`、`runtime.go` 仅接线、`manifest.go`）、`internal/personal/subagent.go`（Meta、`ChildRequest.Agent`）与 `observe.go` attr 列表、`internal/cli`（`agent_flag.go`、`acp.go`、`agent.go`、manifest 命令）、`test/ptye2e`、`README*.md`、`CHANGELOG.md`。
- 排除：push、发版；设计 deferred 各项；gofer、xhen 改动。
- 授权：本地提交为默认授权；push 与发版需用户另行授权；主机 job 只做建 worktree、构建、测试、真实探测、合并、`make install`，以及合入后删除本计划的 worktree 与分支（既有收尾流程）。
- `host_or_non_offline_action=REQUIRED`

## 输入与批准证据

- 设计：`docs/design/2026-12-08-subagent-definitions-design.md` Draft 0.3，用户 2026-12-08 原话“批准 fuqg 第二期设计 0.3（Q1=A）”。
- 设计评审：`docs/review/2026-12-08-subagent-definitions/`（两轮，ledger PASS；0.3 为第 2 轮后的未复核修订，已在 Gate 披露）。
- 第一期：设计/计划 `2026-12-07-agent-definition-files-*`（v0.64.0 已发布）。

## Capability Discovery

### Capability decisions

| capability_id | required_capability | searched_candidates | direct_reuse | thin_adapter_or_owner_extension | decision | proven_gap | duplication_and_lifecycle_risk |
|---|---|---|---|---|---|---|---|
| CAP-01 | 定义加载与校验 | `agentdef.Load/Check`、`internal/cli` 的 `agentRoots`/`agentChecks`（`agent_flag.go`） | 是 | 无条件加载拆成小函数，`applyAgent` 继续只管主会话定义 | DIRECT_REUSE | none | 不在 wiring 重做加载 |
| CAP-02 | 只收窄解析 | `agentdef.Resolve` | 是 | 空 Flags 调用 | DIRECT_REUSE | none | 无 |
| CAP-03 | 工具收窄 | `restrictToAllowed`（`internal/wiring/agent_options.go`）、`subAgents.toolRegistry`（`subagent.go:356-375`）、`subagent_worker.go:347` | 是 | 在现有调用后再调一次 | DIRECT_REUSE | none | 无 |
| CAP-04 | 模型校验与选择 | `childModels`（`subagent.go:308-330`）、`modelSpecs`、`sortedModelRefs` | 部分 | `childModels` 增一个定义模型入参 | OWNER_EXTENSION | none | 与 per-call `model` 同一校验 |
| CAP-05 | 子会话提示词 | `personal.Config.AgentPrompt`（`runner.go:98-101`） | 是 | 子 runner 构造时填入 | DIRECT_REUSE | none | 无 |
| CAP-06 | CLI 分发测试 | `runCLI`（`internal/cli/stats_export_test.go:60`） | 是 | 无 | DIRECT_REUSE | none | 无 |

### New module candidates

| candidate_id | capability_id | proposed_module | searched_candidates | direct_reuse_gap | thin_adapter_or_owner_extension_gap | proven_gap | unique_owner_and_lifecycle | deletion_or_merge_handling |
|---|---|---|---|---|---|---|---|---|
| NONE | none | none | none | none | none | none | none | none |

### Rejected new tools

| rejected_candidate | capability_id | deletion_test_and_reason |
|---|---|---|
| NONE | none | none |

## 前置检查与 fail-closed 条件

- 基线：main `9dc3d96c` 之后（含设计 0.3 批准提交），工作树只有 tracker 改动；实施在主机建的 worktree `.worktrees/sd`（分支 `feat/sd`）进行，容器内 git 按单条命令前缀 `--git-dir`/`--work-tree`，不 export。
- expected symbols：`native.AgentRequest`、`AgentTool.SetModels`、`agentFooter`（`agent.go:291`）、`AgentOptions`、`subAgents.toolRegistry/childModels/assemble/assembleWorker`、`personal.ChildRequest`、`agentAttrKeys`（`observe.go:560`）、`personalOptions.applyAgent`（`agent_flag.go:96`）。
- fail-closed：`runtime.go` 超过 1000 行、`pkg/agentcore/layering_test.go` 失败、无定义时 schema golden 不等，任一出现即停在该任务修正，不进入下一任务。
- 实施中发现需要改设计 0.3 未列的外部接口（新配置键、新定义字段、改 ACP 协议）为 Semantic Amendment，停止回到 Gate。

## 波次与依赖

- 波次 1（sonnet 子 agent，核心）：T1 → T2。
- 波次 2（suga，cmdc/oc-go 交替）：T3（依赖 T2）、T4（依赖 T3）。
- 波次 3（我）：T5（依赖 T1–T4）。

## 任务

### T1 `agent` 工具参数、schema 与页脚（pkg/agentcore）

- 文件: `pkg/agentcore/tools/native/agent.go`、`agent_test.go`（必要时 `agent_worker.go`）。
- 动作: `AgentRequest` 加 `Agent string`；新增 `type AgentChoice struct{ Name, Description string }` 与 `func (t *AgentTool) SetDefinitions(choices []AgentChoice)`（拷贝、按 Name 排序、截前 20、description 截 120 字符）；有 choices 时 schema 加 `agent`（`type: string`、`enum`），描述末尾逐行 `name: description`，超 20 个时提示 `suga agent ls`；解析参数时 `fork`+`agent` 返回错误；`AgentReport` 加 `Agent string`，`agentFooter` 在有定义时显示 `<type> · <name>`。不 import `internal/*`。
- 验证: `go test -count=1 -run 'TestAgent' ./pkg/agentcore/tools/native/`；golden 用例：未调用 `SetDefinitions` 时 `Schema()` 与 `Description()` 的 JSON 与改动前提交上生成的值逐字相等（在基线提交上先生成 golden）。反向验证：删掉 `fork`+`agent` 检查后对应用例失败。
- 完成标准: 上述用例与 `go test ./pkg/agentcore/...`（含 `layering_test.go`）通过。
- 依赖: 无。
- 推荐执行者: sonnet 子 agent。

### T2 派发校验、收窄与接线（internal/wiring、internal/personal）

- 文件: `internal/wiring/agent_options.go`、新 `internal/wiring/subagent_def.go`（+ `_test.go`）、`subagent.go`、`subagent_worker.go`、`runtime.go`（仅接线）、`manifest.go`；`internal/personal/subagent.go`、`observe.go`。
- 动作:
  - `AgentOptions` 加 `Dispatch []agentdef.Definition`；`ManifestOptions` 加 `Dispatch []agentdef.Definition`。
  - `subagent_def.go` 导出 `func DispatchError(def agentdef.Definition, parentTools []string) string`（空 = 可派发；读可切换模型集，校验：`Check` 已由 cli 做过的不重复；定义 model 归一化后在集合内；对 explore、research、worker 至少一个类型的交集非空，只读定义不计 worker），与 `func FilterDispatch(defs []agentdef.Definition, parentTools []string) []agentdef.Definition`。错误文案中文/英文走现有 i18n 目录（若该包无 i18n 则英文，与第一期 `agent ls` 错误一致）。
  - 派发路径：`RunAgent`/`runWorker` 在 `req.Agent != ""` 时按名找定义 → `DispatchError` 复核 → `agentdef.Resolve(def, agentdef.Flags{})` → `read_only`+`worker` 拒绝 → 本次类型交集为空拒绝；`toolRegistry`/`assembleWorker` 在 `restrictToAllowed(…, s.agentTools)` 后再 `restrictToAllowed(…, eff.Tools)`；`childModels` 新增定义模型入参（优先级见目标 3）；子 runner `AgentPrompt` = `eff.Prompt`；`ChildRequest` 加 `Agent` 写 Meta `agent`（`{name, source}`）；`agentAttrKeys` 加 `agent`；`AgentReport.Agent` 回填。
  - `runtime.go`：`opts.Agent.Dispatch` 经 `FilterDispatch` 后交给 `subAgents` 与 `agentTool.SetDefinitions`（只加接线行，验收 ≤1000 行）；`manifest.go:620-631` 同样处理。
- 验证: `go test -count=1 -run 'Dispatch|SubAgent' ./internal/wiring/`；用例覆盖交集、只读+worker、空交集、未知名、模型优先级与归一化、主会话 `--model` 不改写定义模型、Meta/attr；反向验证：去掉被派发定义的 `restrictToAllowed` 后收窄用例失败。`wc -l internal/wiring/runtime.go` ≤1000。
- 完成标准: `go test -race -count=1 ./internal/wiring/... ./internal/personal/...` 通过，`go vet ./...` 无输出。
- 依赖: T1。
- 推荐执行者: sonnet 子 agent。

### T3 cli 加载、ACP、manifest 与 `agent ls`

- 文件: `internal/cli/agent_flag.go`、`acp.go`、`agent.go`、`manifest.go`（`internal/cli/manifest.go:25`）及对应测试。
- 动作: chat/run 无条件加载定义列表（新小函数，`applyAgent` 的主会话部分仍以 `--agent` 为条件），`NoProjectRules` 时去掉项目定义，填 `opts.Agent.Dispatch`；ACP 在 `acp.go:77` 之后、`if agent != nil` 之外填；manifest 命令填 `ManifestOptions.Dispatch`；`agent ls` 调 `wiring.DispatchError` 输出原因列与 JSON `dispatch_error`（`--no-project-rules` 的项目定义原因写明）。
- 验证: 经 `runCLI` 分发：`agent ls --json` 含 `dispatch_error`；不带 `--agent` 的 `run` 用假 provider 记录请求，工具 schema 含 `agent` 参数；`--no-project-rules` 时不含项目定义；ACP 一个用例：prompt 的工具 schema 含定义。`go test -count=1 ./internal/cli/ -run 'Agent'`。
- 完成标准: `go test -race -count=1 ./internal/cli/... ./internal/acpserver/...` 通过。
- 依赖: T2。
- 推荐执行者: suga（cmdc deepseek-v4.1-flash）。

### T4 端到端冒烟与文档

- 文件: `test/ptye2e/chat_agent_dispatch_test.go`（新）、`README.md`、`README.zh-CN.md`、`docs/usage/gofer-personal-agent.md`（ACP 一句）、`CHANGELOG.md`。
- 动作: 冒烟：工作区放只读 `reviewer` 与白名单不含 `file_grep` 的定义；假模型调用 `agent{type: explore, agent: reviewer}`，断言屏幕页脚含 `explore · reviewer`、trace 子 agent 事件 attr `agent`、子 agent 请求的工具表不含写工具与被排除工具、子 agent 系统提示词含定义正文；`worker`+只读定义被拒；反向验证一次（去掉被派发定义收窄，冒烟失败）。文档：README 中英“Agent 定义”节补“子 agent 派发”（用法、能力上限、`--no-project-rules`、thinking 不生效、ACP 每回合加载）；CHANGELOG `[未发布]` 新增一条。
- 验证: `go test -tags ptye2e -count=1 -run 'TestChatAgentDispatch' -timeout 30m ./test/ptye2e/`；回合结束用 `waitTurnEnd`，行内容用屏幕模型。
- 完成标准: 冒烟通过且反向验证记录在汇报中；文档不改已发布小节。
- 依赖: T3。
- 推荐执行者: suga（oc-go deepseek-v4.1-flash）。

### T5 全量验证、真实探测、合并、安装

- 文件: 无新文件（主机脚本在 WP `tmp/`）。
- 动作: 容器 `go test -race ./...`、staticcheck、`make smoke-go`；主机 Windows `go test ./...`、`make smoke-go`；真实 provider：`suga run` 在含 reviewer 定义的临时工作区让模型派发 reviewer 一次，`suga inspect trace --json` 核对 attr `agent` 与子 agent 工具表；ACP：`acp_probe.py` 一轮同样派发；主机合并 `feat/sd`（先提交 tracker，确认 `merge_rc=0`、`is_ancestor=0` 后再单独清理），核对 CHANGELOG 已发布小节与 tag v0.64.0 一致，`make install`。
- 验证: 各命令输出；真实探测记录 trace 片段；做不到时记 `UNVERIFIED_REAL_ENV` 并说明。
- 完成标准: 全部通过，issue 评论与 plan todo 记录结果。
- 依赖: T1–T4。

## 回滚与恢复

- 每个任务独立提交；任一任务失败时在 worktree 内 revert 该任务提交。合入后问题用 revert 合并提交恢复；无持久格式变化。
- 恢复点：每个任务的最后提交；进度记在 plan `plan-2612081114-4e179b` 的 T04 todo 评论。

## 人工 Gate

- 本计划批准后才开始 T1。
- push、发版需用户另行授权（本计划不包含）。

## 可追溯性

| 设计条目 | 任务 | 验证 |
|---|---|---|
| 方案 1 参数、schema、截断、无定义逐字不变 | T1、T2（接线）、T3 | T1 golden、T3 schema 用例 |
| 方案 2 能力上限与拒绝条件 | T1（fork）、T2 | T2 单测、T4 冒烟、T5 真实探测 |
| 方案 3 提示词与模型、thinking 不生效 | T2、T4（文档） | T2 单测、T4 冒烟 |
| 方案 4 加载时点（chat/run 无条件、ACP、manifest、`--no-project-rules`） | T3 | T3 分发用例、T5 ACP probe |
| 方案 5 记录与 `agent ls` | T1（页脚）、T2（Meta/attr）、T3（ls） | T2、T3、T4 |
| 安全：只收窄、项目定义信任前提 | T2、T3 | T2 反向验证、T4 反向验证 |
| 验收要点（ptye2e、真实 provider、ACP、GR110、行数、分层） | T1–T5 | 各任务验证 |

## 完成 Gate 与剩余工作

- 完成：T1–T5 完成标准满足，`suga-fuqg` 评论记录第二期结果，plan todo T04 置 done；在 progress 写 ≤8 行完成总结。
- 剩余：子 agent 价值评测（`suag-cwyp`，本批 T06）在合入后进行；设计 deferred 各项保持 deferred。
