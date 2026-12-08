# 子 agent 使用 agent 定义 实施计划评审（规范/治理轴）

- 对象：`docs/plans/2026-12-08-subagent-definitions-plan.md` Draft 0.1（消费设计 0.3）
- 提交：b6f7056f
- 轴：standards
- 轮次：1
- 思考模式：RIGOROUS；依据：idev-std 规范包（payload LakvNKiD… + delta 8GMae09D…：plan-contract、plan-closure、plan 模板）、`AGENTS.md`

## 结论摘要

| 级别 | 数量 |
|---|---|
| CORE_BLOCKING | 1 |
| CORE_CORRECTIVE | 7 |
| SUGGESTION | 6 |

已满足：模板 1.3.1 结构完整；思考模式/scope freeze/review budget 有声明；修订记录；`host_or_non_offline_action=REQUIRED` 恰一处；输入与批准证据含用户原话；Capability Discovery 三表与 `NONE` sentinel 合法；fail-closed 条件；波次；每任务五项齐全；回滚与恢复点；人工 Gate；完成 Gate 含 ≤8 行总结；T1 golden 在基线提交生成（基线回放）；ptye2e 新场景 + 反向验证、真实 provider、ACP probe、Windows 主机测试均已列入（AGENTS.md「验证」）；`pkg/agentcore` 不 import `internal/*` 已写明（T1）。范围除 PM-1 外与设计 0.3 一致，未见超出设计的功能。

## CORE_BLOCKING

### PM-1 漏掉设计批准的“chat 进度行显示定义名”（MISSING_FUNCTION）

- 规则：plan-contract「从核心目标/验收与决策到每个任务的 exact 可追溯性」；SR1408（计划不得收窄已批准范围）。
- 证据：设计 0.3 scope freeze（第 17 行）把“chat 进度行与报告页脚的定义名”列为对外接口面；背景用户可见结果（第 31 行）“trace 与 chat 进度行显示子 agent 用了哪个定义”；方案 5（第 67 行）“chat 进度行与报告页脚显示 `explore · reviewer`”。计划目标 4（第 24 行）只写“报告页脚”；范围（第 31 行）不含 `internal/chat`；T4 只断言页脚。现状 `internal/chat/render_agents.go:134-139,231-237` 进度/状态行只用 `description`（及 task Summary `"agent: "+description`，`pkg/agentcore/tools/native/agent.go:363`），不含类型或定义名，不改 `internal/chat` 或 Summary 就无法满足。可追溯表第 148 行“方案 5 记录”声称已覆盖，实际未覆盖。
- 影响：按计划实施会交付少于已批准设计的用户可见结果，且可追溯表掩盖了这一缺口。
- 处理：二选一——① 新增任务/扩展 T1+T4：进度行（前台 `agentProgress` 与后台 task Summary 两条路径）显示 `<type> · <name>`，范围加 `internal/chat/render_agents.go`（及 Summary 生成处），T4 ptye2e 用屏幕模型断言进度行；属终端渲染改动，须进 `make smoke-go`。② 若要不做，按 Semantic Amendment 回到设计 Gate 由用户确认 deferred。

## CORE_CORRECTIVE

### PM-2 manifest“无定义逐字不变 / 有定义一致”无验证（user_visible_effect: false）

- 规则：plan-contract（每任务验证命令/证据）；GR110；设计验收要点第 120 行“无定义时 schema 与 manifest 逐字不变”。
- 证据：目标 1 写了 `suga manifest` 逐字相同；T2 改 `internal/wiring/manifest.go:620-631`，T3 改 `internal/cli/manifest.go:25`，但两任务验证均无 manifest 用例；可追溯表第 144 行只列“T1 golden、T3 schema 用例”。T1 golden 只覆盖 `AgentTool.Schema()/Description()`，不覆盖 manifest 组装与 CLI 分发。
- 处理：T3 增加经 `runCLI` 分发的 `inspect manifest --json` 用例：无定义时与基线输出逐字相等（基线回放），有定义时 agent 工具 schema 含 `agent` enum；写入可追溯表。

### PM-3 `agent ls` 的 `--no-project-rules` 语义不可执行/可能新增接口（user_visible_effect: true）

- 规则：plan-contract（会被调用的 CLI 须写清签名与语义，消除实施歧义）；scope freeze。
- 证据：目标 5 与 T3 写“`--no-project-rules` 时项目定义不可派发（原因写明）”放在 `agent ls` 语境；但 `--no-project-rules` 只在 `internal/cli/run.go:301`（chat/run），`suga agent ls`（`internal/cli/agent.go:69`）只有 `--json`。设计 0.3 的接口面只给 chat/run 的 `--no-project-rules` 增加含义，未给 `agent ls` 增加开关。
- 影响：实施者可能给 `agent ls` 新增 flag（超出设计接口面），或写出无从触发的分支。
- 处理：明确 `agent ls` 不加开关、只按默认（项目定义可派发）判定；`--no-project-rules` 的效果只在 chat/run 的 `Dispatch` 过滤里验证（T3 已有用例）。若确要 ls 支持，按 Semantic Amendment 处理。

### PM-4 验证命令未写运行目录，T5 命令不具体（user_visible_effect: false）

- 规则：plan-contract「命令写明运行目录（相对 Git root）」；AGENTS.md「Windows 行为经 gofer exec job」「ACP 用 `scripts/acpprobe/acp_probe.py`」。
- 证据：T1–T4 的 `go test` 均未写在 `.worktrees/sd`（相对 Git root `inhere-tools/suga`）还是主仓库运行；容器内 git 前缀方式写了，测试运行目录没写。T5 的主机 Windows `go test ./...`/`make smoke-go` 未给 gofer job 形式与 `--cwd`；真实 provider 探测“`suga run` … 让模型派发 reviewer 一次”无具体命令、定义文件内容与提示；`acp_probe.py` 无参数。
- 处理：每条命令前标注运行目录（如 `cwd=.worktrees/sd`）；T5 写出 `gofer job run … --cwd inhere-tools/suga/.worktrees/sd -- go test ./...`、`suga run` 与 `acp_probe.py` 的具体参数及 trace 检查命令。

### PM-5 包级检查放在任务完成标准内，无波次末检查（user_visible_effect: false）

- 规则：SR1407；plan-contract「任务验证写最小 focused 命令；包级/全量检查放在波次末或完成 Gate 各一次」。
- 证据：T1 完成标准 `go test ./pkg/agentcore/...`、T2 `go test -race ./internal/wiring/... ./internal/personal/...` 与 `go vet ./...`、T3 `go test -race ./internal/cli/... ./internal/acpserver/...`；而“波次与依赖”未设波次末检查。T1 与 T2 同属波次 1，T1 的包级运行处于波次中途。
- 处理：任务完成标准只留 focused 用例（T1 的分层守卫可用 `-run TestLayering` 之类单站点）；在波次 1、2 末各列一次包级命令，T5 保留全量。

### PM-6 workspace baseline 不完整（user_visible_effect: false）

- 规则：plan-contract / plan-closure「workspace baseline：Git root、branch、HEAD、status、dirty/untracked 归属、preserved unrelated dirty paths…不得用通用摘要替代」。
- 证据：第 69 行“main `9dc3d96c` 之后”不是确切 HEAD（计划候选已在 b6f7056f）；“工作树只有 tracker 改动”与实际不符：另有 untracked `.gofer/tracker/memories-archive.jsonl`；未写 dirty 归属（是否属本计划）与保留路径；未写 `feat/sd` 从哪个提交建出；`git worktree list` 还有 prunable 的 `.worktrees/t0`，与新 worktree 无冲突但应列为保留项。
- 处理：补确切基线 HEAD、`git status --short` 原样、每个 dirty/untracked 的归属与“保留不动”声明、worktree 起点提交。

### PM-7 可追溯表不是 exact（user_visible_effect: false）

- 规则：plan-contract「从核心目标/验收与决策/需求到每个任务及其验证的 exact 可追溯性」。
- 证据：第 150 行“验收要点 | T1–T5 | 各任务验证”为汇总式；设计决策 Q2=A（`--agent X` 主会话可派发 Y，受 X 白名单约束）、D1–D3、“失败作为工具错误不中断主回合”、“恢复会话时重新加载”、“ACP 文件不变 schema 逐字相同”均无对应行与具体用例。T2 列了“主定义白名单交集”，但没有 `--agent X` + 派发 Y 的端到端/分发用例。
- 处理：按设计条目逐行列任务与具体用例名；补 Q2=A 用例（T3 经 `runCLI` 带 `--agent X` 的 run，断言子 agent 工具表 ⊆ X∩Y）与工具错误不中断回合的用例；无法覆盖的写明替代证据。

### PM-8 `DispatchError`/`FilterDispatch` 合同欠缺（user_visible_effect: false）

- 规则：plan-contract「被其他任务调用的函数写出签名、返回格式、错误类型与文案归属、输入归一化顺序」；memory「计划新机制先核实」。
- 证据：T2 给出签名，但：`parentTools` 为 nil/空时含义（`agent ls` 调用时没有主会话定义）未定义；“读可切换模型集”的来源与读取失败时返回什么未写（函数返回 `string`，配置读错误如何表达）；文案“若该包无 i18n 则英文”是可核实事实却留成条件——`internal/wiring/chat_approver.go:18` 已 import `internal/i18n`。T3 由 suga 执行，条件式描述易产生分歧。
- 处理：写明 nil = 不受主会话限制；模型集由调用方传入或说明读取失败的返回；按已核实事实确定文案走 i18n（或明确沿用第一期 `agent ls` 英文）。

## SUGGESTION

- PM-9 Capability decisions 缺“可派发判定”一行：`DispatchError/FilterDispatch` 是三处共用的新导出函数（新文件 `subagent_def.go`），应作为 `OWNER_EXTENSION`（owner=`internal/wiring`）列 CAP；CAP-01 的 decision 写 `DIRECT_REUSE` 但同时“拆成小函数”，宜改 `OWNER_EXTENSION`。
- PM-10 GR108：交集/只读+worker/模型校验属于业务判定，放在 wiring 与“装配只装配”有张力；设计 0.3 已批准此归属，计划内可要求 `subagent_def.go` 保持纯函数、不在 `runtime.go` 内联逻辑，后续若增长再迁到领域包。
- PM-11 GR104：`runtime.go` 现 996 行，只余 4 行余量；建议计划预先指定把接线辅助放进 `subagent_def.go`（`runtime.go` 只加一次调用），避免实施中触发 fail-closed 停止。
- PM-12 范围清单（第 31 行）未列 `docs/usage/gofer-personal-agent.md`（T4 使用）与 `internal/acpserver`（T3 完成标准及可能的 ACP 用例位置）；expected paths 是 planning evidence，但宜一致。
- PM-13 命令名：实际是 `suga inspect manifest`（`internal/cli/manifest.go:21-23`），目标 1 写 `suga manifest`，宜更正。
- PM-14 人工 Gate：plan-contract 要求计划批准之外还需“当前执行请求”，第 137 行宜写明；T3/T4 派给 suga 的任务书宜带上 AGENTS.md 的测试写法（`goutil/x/assert`、同方法 `t.Run`、关键逻辑注释）与 idevstd/分层约束。

## 结论

BLOCKED（PM-1 一条 CORE_BLOCKING；修订后补一轮确认。PM-3 标了 user_visible_effect: true）
