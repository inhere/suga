<!-- template_id: plan; template_version: 1.3.1 -->
# agent 工具按次指定子 agent 模型 实施计划

> 状态：Draft 0.1 / 待人工计划批准；issue `suga-kdv1`

## 修订记录

| 版本 | 日期 | 作者 | 摘要 |
|---|---|---|---|
| 0.1 | 2026-11-29 | Claude | 初稿：按已批准设计 0.3 拆为 T1–T3 |

> 仅语义变化递增版本；纯 identity/provenance/元数据纠正沿用原版本，并在 Git/进度记录中留痕。

**思考与范围声明**
- 思考模式：`RIGOROUS`。
- 核心目标：落实设计 0.3：`agent` 工具加可选 `model`（enum、精确匹配），子 agent 按 per-call > `agents.model` > 启动模型取模型并复用父 runtime 的 fallback/compact，fork 带 `model` 报错，tool meta / trace / 任务 Label 记实际模型，`:tasks` 与页脚按需显示。
- scope freeze：设计 0.3 的 D1–D10 与“验证”；不含设计非目标（fork、默认跟随 `:model`、按模型的上限、新 provider）。
- 扩围策略：`DEFER_OR_REQUEST`；review budget：Full 档两轴计划评审，第 1 轮全 PASS 即止；停止条件：无开放 `CORE_BLOCKING`。
- 暴露度：Full（设计 D10）。

## 目标与完成定义

1. 可选模型集 ≥2 时 `agent` 工具 schema 有 `model` enum（启动时排序、进程内不变）；未知值、fork 带 `model` 返回 Go error。
2. 子 Runner 的 provider、凭据、窗口、价格、输出上限随所选模型；fallback/compact 与父 runtime 相同。
3. tool meta、trace attr、任务 Label 有 `model`；`:tasks` 仅按次传入时带 `[<ref>]`；页脚仅与默认不同时带模型名。
4. 设计“验证”全部落到测试并通过，反向验证 R1–R10 均可编译且对应用例失败；README 与 CHANGELOG 写明用法。

## 范围、排除项与授权

- 范围：`pkg/agentcore/tools/native/agent.go`、`agent_test.go`；`internal/wiring/subagent.go`、`subagent_test.go`、`runtime.go`、`manifest.go`；`internal/personal/observe.go`、`trace.go` 及其测试；`internal/chat/chat_commands.go`、`chat_commands_test.go`；`internal/cli/subagent_test.go`；README.md、CHANGELOG「未发布」。
- 排除：设计非目标；改 i18n 文案、`ResolveModel`、`:model`；新增配置键；发版、推送、安装。
- 授权：本计划批准只授权进入实施请求；当前执行请求将覆盖：主机建 worktree `.worktrees/kdv1`（分支 `feat/agent-model-param`）、其上本地提交、rebase 与合并到本地 main；不含 push、tag、发版、安装。
- `host_or_non_offline_action=REQUIRED`：主机建 worktree 与合并（gofer exec job）；T1 sonnet 子 agent、T2 `gofer job -a suga` 调用模型 provider（联网、产生费用）；主机 Windows 测试。均不推送、不发布。

## 输入与批准证据

- 设计：`docs/design/2026-11-29-agent-model-param-design.md` Draft 0.3，批准记录提交 `e73a8eda`。
- 批准原话（2026-11-29）：“批准 suga 子 agent 指定模型设计 0.3（接受未复核修订），开始写计划”；Q1–Q3 选 A（设计 D8–D10）。
- 设计评审：`docs/review/2026-11-29-agent-model-param/`（1 轮两轴 PASS，KF1–KF5、KS1–KS3 已在 0.3 处理，未复核）。

## Capability Discovery

### Capability decisions

| capability_id | required_capability | searched_candidates | direct_reuse | thin_adapter_or_owner_extension | decision | proven_gap | duplication_and_lifecycle_risk |
|---|---|---|---|---|---|---|---|
| CAP-01 | 可选模型集与精确匹配 | `configuredModelOptions`、`rt.modelSpecs`、`SwitchableModelSpecs` | 是 | 把同一 ref 列表与 map 传给工具与 `subAgents` | DIRECT_REUSE | none | 与 `:model` 同源，无第二份列表 |
| CAP-02 | 子 Runner 换模型 | `subAgents.assemble`、`loadRuntimeSettings` | 是 | 既有 owner 内抽 `childModels` | OWNER_EXTENSION | none | 无 |
| CAP-03 | 显示与 trace | `agentResult` meta、`agentAttrKeys`、`agentTraceParts`、`tasks.Reporter.Label`、`chatTaskLine`、`agentFooter` | 是 | 各加一字段或一分支 | OWNER_EXTENSION | none | 无 |

### New module candidates

| candidate_id | capability_id | proposed_module | searched_candidates | direct_reuse_gap | thin_adapter_or_owner_extension_gap | proven_gap | unique_owner_and_lifecycle | deletion_or_merge_handling |
|---|---|---|---|---|---|---|---|---|
| NONE | none | none | none | none | none | none | none | none |

### Rejected new tools

| rejected_candidate | capability_id | deletion_test_and_reason |
|---|---|---|
| NONE | none | none |

characterization：改变行为，不声称等价，不做基线回放。未传 `model` 时的现有行为由现有用例不改即过保证：`TestAgentTool`、`agent_fork_test.go`、`TestSubAgentModel` 原子用例、`TestRunWithSubAgent`、`TestRunWithFork`；页脚未变（`ModelChanged=false`）。

## 前置检查与 fail-closed 条件

- workspace baseline（0.1 写作时）：Git root `/d/work/inhere/my-tools-dev/inhere-tools/suga`；branch `main`；HEAD `e73a8eda`；`git status --short` 为空；`git worktree list` 只有主仓库。expected symbols：`AgentTool.Schema`、`Execute`、`AgentRequest`、`AgentReport`、`agentResult`、`agentFooter`、`startAgentTask`、`subAgents.assemble`、`subAgents.build`、`RunAgent`、`configuredModelOptions`、`agentAttrKeys`、`agentTraceParts`、`chatTaskLine`、`loadManifest`。实施开始时重新记录 HEAD 与 status。
- 进度跟踪：`gofer plan create --title "suga 子 agent 指定模型实施" --project my-tools-dev --desc "仓库 inhere-tools/suga；计划 docs/plans/2026-11-29-agent-model-param-plan.md"`，再 `gofer plan add-todo <plan-id> "T1 …" --cwd inhere-tools/suga --after prev` 建 T1–T3；执行者 job 挂到对应 todo。
- worktree：主机 `gofer job run -p my-tools-dev -a exec --runner local --sync -- pwsh -File tmp/xhen-p1/wt-repo.ps1 -Repo inhere-tools/suga -Name kdv1 -Branch feat/agent-model-param`。容器内不 `git worktree add/prune`。
- 执行环境：
  - T1：sonnet 子 agent 在容器内工作于 `.worktrees/kdv1`；git 命令只用单条前缀 `GIT_DIR=<主仓库>/.git/worktrees/kdv1 GIT_WORK_TREE=.`，不 export，不与测试同一命令；测试带 `-race`，`TMPDIR=/tmp/gofer-gotmp`。
  - T2：`gofer job run -p my-tools-dev -a suga --model opencode-go/deepseek-v4.1-flash --runner local --cwd inhere-tools/suga/.worktrees/kdv1 --timeout 5400 --sync`，Windows 主机，测试不带 `-race`。
- 任务书约束（每个任务都写）：只改本任务文件；不删注释、不重排无关代码；不用 web_fetch；可改 go.mod/go.sum（预期不改）；遵守 GR104、GR108、GR109 与 `pkg/agentcore` 不依赖 `internal/*`；只暂存本任务文件，提交前核对 `git diff --cached --name-only`；禁用 `git stash`、`git reset`、`git checkout -- <他人路径>`；首个提交不晚于开始后 20 分钟；`--sync`，不起空等后台任务。断言用 `github.com/gookit/goutil/x/assert`，多用例 `t.Run`（SR2002）。
- 反向验证写法：临时改动必须可编译，输出含对应断言失败且不含 `[build failed]`，恢复后写进提交说明。
- fail-closed：`go build ./...`、focused 测试或反向验证不符预期即停止，按实施发现四类记录；遇到他人改动停止。不新增第三方依赖。

## 波次与依赖

| 波次 | 任务 | 说明 |
|---|---|---|
| W1 | T1（核心） | 参数、enum、校验；子 Runner 换模型与 fallback 复用；接线 |
| W2 | T2 | 显示、trace、GR110 跨 provider、文档 |
| W3 | T3 | rebase、全量、主机 Windows、合并（我执行） |

## 任务

### T1 参数、校验与子 Runner 模型装配（D1–D5、D9）【核心】

- 文件: `pkg/agentcore/tools/native/agent.go`、`agent_test.go`；`internal/wiring/subagent.go`、`subagent_test.go`、`runtime.go`、`manifest.go`。T2 也改 `agent.go`，共享文件负责人为 T1，T2 只在 T1 提交之后追加。
- 动作（签名为合同）:
  - native：`func (t *AgentTool) SetModels(refs []string)` 复制保存；`AgentRequest.Model string`；`AgentReport` 增 `Model string`、`ModelChanged bool`。`Schema` 在 `len(models) >= 2` 时加 `"model": {"type":"string","enum":models,"description":"Model for this sub-agent; omit for the default sub-agent model. Not for type fork."}`。`Execute` 在 type 校验（`agent.go:179`）之后、`Scope()` 之前：`model` 去空白；非空且 type 为 fork → `errors.New("agent: model cannot be used with type fork (a fork runs on this session's model to reuse its cache)")`；非空且不在 `models` → `fmt.Errorf("agent: model %q is not configured; choose one of: %s", model, strings.Join(models, ", "))`（全部列出）。`agentResult` meta 在 `rep.Model != ""` 时加 `"model"`。
  - wiring：`subAgents` 增 `modelSpecs map[string]appconfig.ModelSpec`；新 `func (s *subAgents) childModels(perCall string) (runtimeSettings, bool, error)`：`rs` 按 `s.mainModel` 加载（fallback/compact 同父 runtime）；默认 spec = `agents.model` 非空时 `appconfig.ResolveModel(s.settings.Model, providers, rs.models.Main.Provider.ID)`（失败前缀 `agents.model:`），否则 `rs.models.Main`；`perCall` 非空时取 `s.modelSpecs[perCall]`（缺失报 `agent model: %q is not configured`）；`rs.models.Main` 置为所选 spec；返回 `changed = 所选.Ref() != 默认.Ref()`。`assemble(kind, seed, perCall)` 非 fork 走 `childModels`，fork 分支不变；`build(kind)` 传 `""`。`RunAgent` 传 `req.Model`，填 `rep.Model = rs.models.Main.Ref()`、`rep.ModelChanged`。
  - 装配：`runtime.go:558` 构造 `subAgents` 时传 `modelSpecs`，并 `forkTool.SetModels(<modelOptions 的 Ref() 列表>)`；`manifest.go:614` 用 `configuredModelOptions(opts.Model)` 的 ref 同样 `SetModels`。
- 验证: worktree 根 `go build ./...`；`TMPDIR=/tmp/gofer-gotmp go test -race ./pkg/agentcore/tools/native -run 'TestAgentTool|TestAgentModel' -count=1`：新 `TestAgentModel` ①两次 `Schema()` 的 enum 相同且顺序同 `SetModels` 入参；②0 或 1 个模型时无 `model` 属性；③未知值返回 Go error，文案含全部可选名；④fork + model 返回 Go error，假 `SubAgents` 的 `Scope` 调用计数为 0；⑤合法值时 `RunAgent` 收到 `req.Model`，meta `model` 为报告的 `Model`。`go test -race ./internal/wiring -run 'TestSubAgentModel' -count=1`：扩展子用例⑥per-call > `agents.model` > 启动模型（第二个 provider `other`，models `m1`、`gpt-4o-mini`，`api_key` 不同）；⑦裸 `fallback_models: [gpt-4o-mini]` 在 per-call `other/m1` 时 `rs.models.Fallbacks[0].Ref()=="openai/gpt-4o-mini"`；⑧未知 per-call 前缀 `agent model:`，坏 `agents.model` 前缀 `agents.model:`；⑨`changed` 在所选等于默认时为 false。`go test ./pkg/agentcore -run TestLayering -count=1`。反向验证：R1 `Execute` 不查成员，③失败；R2 fork 检查挪到 `Scope()` 之后，④失败；R3 `childModels` 忽略 `perCall`，⑥失败；R4 改回 `loadRuntimeSettings(perCall)`，⑦失败；R5 `len(models) >= 1` 即暴露，②失败；R6 错误前缀统一为 `agents.model:`，⑧失败。
- 完成标准: 用例通过；现有用例判定不变；R1–R6 记录在提交说明。
- 依赖: 无。
- 推荐执行者: sonnet 子 agent（容器，`-race`）。

### T2 显示、trace、GR110 与文档（D6、设计“验证”GR110）

- 文件: `pkg/agentcore/tools/native/agent.go`（`agentFooter`、`startAgentTask`）、`agent_test.go`；`internal/personal/observe.go`、`observe_test.go`、`trace.go`、`trace_test.go`；`internal/chat/chat_commands.go`、`chat_commands_test.go`；`internal/cli/subagent_test.go`；README.md（第 155 行一句）；CHANGELOG「未发布」。
- 动作:
  - `agentFooter`：`rep.ModelChanged` 时在 `]` 前追加 ` · <rep.Model>`。`startAgentTask` 的 Run 开头 `req.Model != ""` 时 `r.Label("model_param", req.Model)`，结束时 `rep.Model != ""` 则 `r.Label("model", rep.Model)`；Summary 不变。
  - `agentAttrKeys` 加 `"model"`；`agentTraceParts` 在 `type=` 后加 `model=<ref>`。
  - `chatTaskLine`：`item.Labels["model_param"]` 非空时 summary 值追加 ` [<ref>]`（经 `termtext.Clean`），i18n 不变。
  - GR110：`TestRunWithSubAgent` 加一个子场景（新配置、第二个 httptest 服务器作 provider `other`，带自己的 `api_key`）：父脚本调 `agent` 带 `"model":"other/m1"`，经 `RunPersonalCLI(ctx, "run", ...)`。
  - 文档：README 一句（按次 `model`，只能选 `:model` 可选集，fork 不可用）；CHANGELOG 记用法、优先级、fallback 复用的行为差异、公开 API（`SetModels`、`AgentRequest.Model`、`AgentReport.Model/ModelChanged`）。
- 验证: worktree 根 `go build ./...`；`go test ./pkg/agentcore/tools/native -run 'TestAgentTool|TestAgentModel|TestAgentFooter' -count=1`（页脚：`ModelChanged=false` 时与旧文本相同，true 时含 ref；后台任务：传 `model` 时 Labels 有 `model_param` 与 `model`，未传时只有 `model`）；`go test ./internal/chat -run TestBuildChatTasksModel -count=1`（新用例：有 `model_param` 的行含 `[other/m1]`，只有 `model` 的行不含）；`go test ./internal/personal -run 'TestTraceAgentLines|TestObserveAgentModelAttr' -count=1`（新 `TestObserveAgentModelAttr`：agent tool 事件保留 meta `model`；`TestTraceAgentLines` 加一条含 `model=`）；`go test ./internal/cli -run 'TestRunWithSubAgent|TestRunWithFork' -count=1`：子请求打到第二服务器、`Authorization` 带其 key、请求体 `model` 为 `m1`、第一服务器未收到子请求，父看到的页脚含 `other/m1`，trace 工具事件 `model=="other/m1"`；`grep -n "model" README.md` 第 155 行附近有新句；`git diff -U0 main -- CHANGELOG.md` 只在「未发布」内。反向验证：R7 页脚无条件追加，`ModelChanged=false` 用例失败；R8 `:tasks` 改读 Label `model`，只有 `model` 的行断言失败；R9 `agentAttrKeys` 去掉 `model`，observe 与 GR110 attr 断言失败；R10 `childModels` 只换 `Model` 不换 `Provider`，GR110 端点与 key 断言失败。
- 完成标准: 用例通过；现有 `TestRunWithSubAgent` 断言不变；R7–R10 记录在提交说明。
- 依赖: T1。
- 推荐执行者: `opencode-go/deepseek-v4.1-flash`（suga job，主机）。

### T3 rebase、全量验证与合并（我执行）

- 文件: 无代码改动；主机脚本与合并说明放 `tmp/suga-kdv1/`。
- 动作:
  - rebase：main 有新提交时由主机 job `git -C inhere-tools/suga/.worktrees/kdv1 rebase main`，之后再跑全量。
  - 容器内 worktree 根：`TMPDIR=/tmp/gofer-gotmp go test -race ./...`、`go run honnef.co/go/tools/cmd/staticcheck@2026.2.1 ./...`。不跑 ptye2e：本次不改终端交互（AGENTS.md 只对 chat 输入/渲染等要求）。
  - 主机 Windows（gofer exec job，只写 `tmp/`）：worktree 根 `go test ./...`。
  - 复核 R1–R10：抽查提交说明里的失败输出，亲自重跑 R4 与 R10。
  - 真实复现：不做。provider 协议路径不变（子 Runner 仍经 `buildMainProviderWithEstimate`），跨 provider 的端点、凭据与模型字段由 T1 ⑥⑦ 与 T2 GR110 接线测试覆盖（设计“验证”同结论）。
  - 合并前核对（fail-closed）：主机 job `git -C inhere-tools/suga branch --show-current` 为 `main`、`status --short` 为空，记录合并前 `rev-parse HEAD`；不用 `host-merge.ps1`（吞 git 报错，memory `host-merge-script-silent-fail`），主机 job 直接 `git -C inhere-tools/suga -c user.name=inhere -c user.email=in.798@qq.com merge --no-ff -F D:/work/inhere/my-tools-dev/tmp/suga-kdv1/merge-msg.txt feat/agent-model-param`，`-F` 用绝对路径（`git -C` 改变相对路径基准），保留完整输出，再 `merge-base --is-ancestor feat/agent-model-param main` 退出码 0。
- 验证: 以上命令全部通过。
- 完成标准: 全绿并合并到本地 main；issue `suga-kdv1` 评论附验证结果。
- 依赖: T2。

## 回滚与恢复

- 每个任务至少一个提交且 `go build ./...` 通过，恢复点为各任务提交；合并前改动只在 worktree 分支。
- 合并后回滚：revert 合并提交（恢复点为 T3 记录的合并前 main HEAD）；无持久数据、无配置键。
- 风险：
  - 最大风险：T1 `childModels` 换 Main 后 provider 与凭据没有一起换（或 fallback 仍按所选 provider 重解析），子请求发到错误端点或带错 key；由 T1 ⑥⑦、T2 GR110 端点/key 断言与 R4、R10 兜住，T3 亲自重跑两项。
  - `agents.model` 指向另一 provider 时裸 fallback 不再改绑（设计已披露）；CHANGELOG 写明。
  - 主线并发：其他会话在 main 提交 tracker；T3 rebase 后跑全量。

## 人工 Gate

1. 计划批准（评审后），同时指定执行者：建议 T1（核心）sonnet 子 agent（容器），T2 `opencode-go/deepseek-v4.1-flash`（主机），T3 由我执行。仪式成本：设计评审 1 轮两轴（报告 82 + 88 = 170 行，ledger 251 行），设计 123 行（含批准记录）；计划 0.1 为 160 行。
2. 当前执行请求：你指示开始实施；覆盖建 worktree 分支 `feat/agent-model-param`、rebase 与合并到本地 main，不含 push。
3. 外部动作 Gate：push、tag、发版、安装均需你另行逐项批准。

## 可追溯性

| 设计条目 | 任务 | 验证 |
|---|---|---|
| D1（可选模型集、精确匹配、全部列出） | T1 | ③⑤ + R1 |
| D2（enum、启动时生成、<2 不暴露、描述含 fork 不可用） | T1 | ①② + R5 |
| D3、D9（优先级、per-call 覆盖） | T1 | ⑥ + R3 |
| D4（fork 在 `Scope()` 前报错） | T1 | ④ + R2 |
| D5（只换 Main、复用 fallback/compact、错误前缀） | T1、T2 | ⑦⑧、GR110 端点/key + R4、R6、R10 |
| D6（meta/trace/Label、`:tasks` 后缀、页脚条件） | T1、T2 | ⑤⑨、T2 页脚/任务/`:tasks`/trace 用例 + R7–R9 |
| D7、D8、D10（无开关、不跟随 `:model`、Full） | — | 无代码；CHANGELOG 记行为 |
| GR110 + 跨 provider | T2 | `TestRunWithSubAgent` 子场景 |
| 全量（`-race`、staticcheck、Windows）与合并 | T3 | 全量命令、`merge-base --is-ancestor` |

## 完成 Gate 与剩余工作

- 完成条件：T1–T3 完成标准全部满足、合并到本地 main，issue `suga-kdv1` 评论附验证结果后关闭；gofer plan 的 todo 全部 done，plan 置 done。
- 进入 `COMPLETE` 时写 ≤8 行完成总结（主旨、状态、自主决策、提交数与区间、耗时、剩余项），并按 plan-closure 做一次 retrospective 判定与提示。
- 剩余：发版与推送待你授权；deferred：默认模型跟随 `:model`（另登记 issue，由监督会话登记）。
