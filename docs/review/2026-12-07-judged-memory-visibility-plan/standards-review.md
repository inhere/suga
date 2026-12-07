# 判断放行的记忆可见化实施计划 · 规范/治理评审（第 1 轮）

- 评审轴：Standards/Governance
- 轮次：1
- 候选：731f7250（`docs/plans/2026-12-07-judged-memory-visibility-plan.md`，Draft 0.1）
- 结论：**PASS**（无 CORE_BLOCKING；2 条 CORE_CORRECTIVE，4 条 SUGGESTION）

## 核对结果

- 计划合同：`validate_document --kind plan` 结果 `ok: true`；模板 1.3.1 首行保留；思考模式 RIGOROUS、scope freeze、review budget（ledger 2.2.0，第 1 轮全 PASS 即止）、修订记录、`host_or_non_offline_action=REQUIRED` 唯一、Capability Discovery 三表与 `NONE` sentinel、波次、每任务文件/动作/验证/完成标准/依赖、回滚与恢复点、人工 Gate（计划批准、执行请求、外部动作）、可追溯性、完成 Gate 与 ≤8 行完成总结均在。
- 暴露度 Full 与设计一致（公开 tag `v0.63.0`）；两轴独立评审合规。
- 批准证据：设计 0.2 批准原话与 issue `suga-i8fd` 一致；计划自身标注待批，未自授权实施。
- GR108：状态在 `internal/personal`，wiring 只在判断与 `memoryHost` 处调用；`go list` 已证 personal 不导入 wiring/chat。
- GR110：`runCLI` 经 `newCLI(…).RunWithArgs(args)` 真实分发（`internal/cli/stats_export_test.go:60`）。
- SR2002/SR2003：任务书约束写明 goutil 断言、`t.Run`、capp 参数声明。
- 验证与合入：容器 `go test -race ./...`、staticcheck、`make smoke-go`，主机 Windows `go test ./...` 与 `make smoke-go`；`-F <绝对路径>` 合并并查 is-ancestor；CHANGELOG 已发布小节与最新 tag 逐字核对（`[未发布]` 在 `CHANGELOG.md:5`，最新 tag `v0.63.0`）；主机 `make install`；不 push、不发版。
- worktree：`.worktrees/jv` 由主机 `tmp/suga-nb/mkwt.ps1`（存在）创建；容器不建不 prune；git 用 `--git-dir` 参数而非导出 `GIT_DIR`；Go 测试 `TMPDIR=/tmp/sgotmp`。
- GR104（各改动文件现行行数）：`chat.go` 962、`render.go` 873、`render_memory.go` 29、`personal/memory.go` 114、`memory_judge.go` 152、`memory_runtime.go` 294、`cli/memory.go` 277、`chat_memory_judge_test.go` 188；`personal/runner.go` 999（见 PM-1）。

## 发现

### PM-1 CORE_CORRECTIVE · GR104 文件规模
- 证据：T1“`Runner` 持有一个实例”需要在 `Runner`（`internal/personal/runner.go:434`）加字段并在 `New`（`:468`）初始化；该文件现 999 行，加字段、注释与初始化必超 1000 行。计划只点名 `chat.go` 的行数约束，实施到 T1 即触发 fail-closed“先拆分”。
- 修法：T1 写明落点不在 `runner.go`，例如把 `judgedMemory` 挂在 `recorder`（`observe.go:78`，626 行，已承载同类会话状态 `taint`），或拆出 `runner.go` 的一段再加；文件清单同步。
- user_visible_effect：false

### PM-2 CORE_CORRECTIVE · Capability Discovery 漏搜
- 证据：CAP-05 的 searched_candidates 未列 `internal/cli/stats.go:50` 的 `parseSince`（`<n>h|<n>d`）与 `runStats` 的 `WithAgents` 用法；T4 写“接受 Go duration 或 `Nd`”，按计划合同“直接复用 → owner 扩展”顺序应先复用该函数，否则出现第二个 `--since` 解析器（SR1403）。
- 修法：CAP-05 补入 `parseSince`，决定为 DIRECT_REUSE（需要 Go duration 时在该函数内扩展，`inspect stats` 一并受益）。
- user_visible_effect：false

### PM-3 SUGGESTION · 新函数签名
- 证据：计划合同要求跨任务调用的函数写出签名；T1 的四个导出方法只给参数名，未给类型与返回值。CAP-03 写“`RecordMemoryEvent` 增加可选附加属性”，T1 实际把逻辑放在函数内部、签名不变，两处表述不一致。
- 修法：写出 `ClearJudgedPending(session string)`、`SetJudgedPending(session, scopeKind, title, fp string)`、`MatchJudgedWrite(session, scopeKind, id, fp string) bool`、`JudgedMemory(session, scopeKind, id string) bool`（须与 `rendererOptions.JudgedMemory` 类型一致才能直接赋值）；CAP-03 改为“签名不变，内部查表”。
- user_visible_effect：false

### PM-4 SUGGESTION · GR109 Record 返回值
- 证据：`memoryHost.Record` 现为 `return h.prov.Record(...)`；T2 在此插入 Match 调用但未写与错误返回的关系。
- 修法：写明 Match 无论 `prov.Record` 成败都调用，原错误原样返回，不被覆盖或吞掉。
- user_visible_effect：false

### PM-5 SUGGESTION · GR108 指纹算法归属
- 证据：T2 让 wiring 计算指纹（清洗 + `Fingerprint`），是一小段业务规则留在装配层。
- 修法：可改为 `SetJudgedPending` 接收标题与正文、在 personal 内按共用清洗函数计算；保持现方案时注释写明与 `Governed` 第 2–3 步同源。
- user_visible_effect：false

### PM-6 SUGGESTION · 可追溯性与基线
- 证据：可追溯性表未列 D3（只读 trace，不查后端）；workspace baseline 写“main HEAD 为本计划提交”，未写具体提交号与分支状态。
- 修法：D3 行指向 T4（`ListEvents` 只读用例）；基线写明 `main@731f7250` 与开工时 `git status` 归属。
- user_visible_effect：false
