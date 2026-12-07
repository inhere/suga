# agent 定义文件实施计划 — 规格/可执行性评审（第 2 轮）

- 评审轴：Spec/Executability
- 轮次：2（confirmation）
- 候选：4b428520（docs/plans/2026-12-07-agent-definition-files-plan.md，Draft 0.2）
- 结论：PASS（无 CORE_BLOCKING；P-1 已关闭；3 条 CORE_CORRECTIVE；2 条 SUGGESTION）
- 方式：只读，`git diff 08ee7cf8 4b428520` 对照主仓库 main（HEAD 5f14d1ce，wiring/cli/personal/acpserver 与 4b428520 相同）。

## 第 1 轮发现核对

- P-1 关闭：`removeDisabledTools(reg)`（tools_disabled.go:58）是最终一遍；runtime.go:507/509 两种构建（含 runtime_build.go:297 只读 CLI+MCP）都进入 `capabilities.Registry`，runtime.go:641 之后再无注册（仅 :937 Get），故 :641 加白名单即覆盖 late 工具与两条 MCP 路径。子 agent 与 fork 共用 `toolRegistry`（subagent.go:220→:367），worker 在 subagent_worker.go:344，计划两处均挂过滤。行数：993 + ①1 + ②0 + ③2 = 996，与上限相等，超出有纯移动回退（`runtime_helpers.go` 不存在，可新建）。
- P-2 基本关闭（白名单子测试与反向验证可证伪），只读子测试见 P2-1。
- P-3 关闭：segment.go :49/:82/:113/:237/:287/:373-415/:471、context_event.go:65、trace.go:647、trace_transcript.go:315、runtime.go :684/:852 与代码一致。
- P-4 关闭：签名、`state.mode`、Meta 写入时点、model select 优先、load/resume 恢复 read_only 均已写明。
- P-5 关闭：顺序 guardResumeCwd → 加载 → Resolve → `opts.ReadOnly=true`，与 run.go:137-147、runtime.go:331 的 `!opts.ReadOnly` 派生一致。
- P-6 关闭（T2 对比表覆盖主会话、两条 MCP、子 agent、worker）。P-7、P-8 关闭。

## 发现

### P2-1 CORE_CORRECTIVE / BUG — 只读冒烟子测试与 `--allow-write` 冲突规则自相矛盾
- 证据：T5（plan:122）chat 以 `--allow-write` 启动并带 `--agent reviewer`（`read_only: true`）；T1（plan:88）与 T2 完成标准要求“`--allow-write` 遇定义只读报错”（design:78）。照写该子测试在启动即报错，“启动行含 `agent reviewer (project`”无法成立；反向验证（去掉 `opts.ReadOnly = true`）也因冲突检查仍报错而测不到只读传递。
- 修法：只读子测试改由家目录 `tools.allow_write: true` 建立写基线（chat 专属，runtime.go:325-331，`--read-only` 仍胜出），不带 `--allow-write`；对照子测试用同一配置；白名单子测试可保留 `--allow-write`（定义非只读，不冲突）。
- user_visible_effect: false

### P2-2 CORE_CORRECTIVE — runtime_build.go:326 的改写不可编译且多余
- 证据：plan:73 ② 写 `runtime_build.go:326` 改为 `removeDisabledTools(reg, opts.Agent.Tools)`；该行在 `buildPersonalCLICapabilitiesWithExtras`（runtime_build.go:297）内，作用域无 `opts`。其结果随后经 runtime.go:641 再过滤，白名单在此处不需要。
- 修法：:326 与 tools_disabled.go:50 传 `nil`（不加白名单），写明 runtime.go:641 是主会话唯一的白名单最终点；对比表测试照旧覆盖只读 CLI 的 MCP 路径。
- user_visible_effect: false

### P2-3 CORE_CORRECTIVE — 子 agent/worker 的白名单来源未写，行数预算零余量
- 证据：subagent.go:353 `toolRegistry` 与 subagent_worker.go:314 `assembleWorker` 是 `*subAgents` 方法，只能从结构体字段取白名单；计划未写 `subAgents` 新字段与 runtime.go:568 构造处赋值，① – ③ 清单也未计入。新起一行即 997 > 996，触发移动回退。
- 修法：T2 写明 `subAgents` 加 `agentTools []string`（subagent.go），在 runtime.go:568 现有字面量行尾追加 `agentTools: opts.Agent.Tools`（同行改写，计入清单 ④，净 0 行）。
- user_visible_effect: false

### P2-4 SUGGESTION — 白名单不含 `agent` 时 chat 的 `:bg` 仍可起 fork
- runtime.go:898 `StartFork: newStartFork(runner, forkTool)` 直接持有 `forkTool`，不经注册表；从注册表删 `agent` 只挡模型调用。未超出基线（不变量成立），但与 design:79“不注册 agent 工具”的字面不同；README 写明或在白名单不含 `agent` 时不传 StartFork。
- user_visible_effect: true

### P2-5 SUGGESTION — ACP 签名参数类型
- `OpenRuntime` 定义在 acpserver（server.go:83），acpserver 现不 import wiring；T4 写 `agent wiring.AgentOptions` 会让协议层依赖装配层。改用 `agentdef` 的类型或 acpserver 自有的小结构，由 cli/acp.go 转为 `wiring.Options.Agent`。
- user_visible_effect: false
