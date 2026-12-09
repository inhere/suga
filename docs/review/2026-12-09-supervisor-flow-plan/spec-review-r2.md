# 监督者流程实施计划：spec 轴第 2 轮（闭合确认）

- 对象：`docs/plans/2026-12-09-supervisor-flow-plan.md` Draft 0.2，提交 42c7edb7
- 轴：spec；轮次：2；只读，未改代码、未提交。
- 结果：CORE_BLOCKING 0；CORE_CORRECTIVE 3；SUGGESTION 0。

## 第 1 轮闭合情况

- P-1 闭合（调用点已核对）：
  - `chat`、`run` 共用 `run.go:186 applyAgent`、`run.go:192 setDispatch`，是唯二的会话入口；不带 `--agent` 时靠 `setDispatch` 前的释放覆盖，计划已写。
  - ACP 为 `acp.go:77 acpAgents` 与 `acp.go:116 loadDispatchable`，均列入；`agent ls` 为 `agent.go:62`。
  - `manifest.go:32` 是 `loadDispatchable` 唯一的只读调用者，不释放。
  - `TestManifestNoDefinitions` 不必改 golden：`manifestIsolatedWorkspace` 用自己的临时 SUGA_HOME。`manifest_test.go`、`manifest_t10_test.go`、`preferred_tools_manifest_test.go` 都经 `manifestCLIEnv` 用独立 SUGA_HOME，不会被 TestMain 共享目录里先前测试释放的文件污染。
- P-2 闭合：受影响测试已列全，T2 验证改为包级。
- P-3 部分闭合：T4 已纳入 schema 基线，处理方式见 R2-P-3。
- P-4 闭合：golden 不改，Windows golden 问题消失。
- P-5 闭合（可行）：`Meta()`（agent_options.go:35）加 `path` 键，旧会话无该键；`SessionAgent`（runtime_methods.go:188）有 `path` 返回路径，否则返回名；`resumeAgent` 已有“名等于记录值”的结构，改成归一化比较即可；ACP 读的是 `name` 键，不受影响。
- P-6、P-7 闭合：临时文件 `.<name>.<rand>.tmp`；`run.go`、`agent.go` 已列入。
- T1 有界存储：规则可执行，但与设计不一致，见 R2-P-2。
- 独立 worktree 合并：T1（`wiring/worker_changes*`）、T4（`native/agent*`）与 T2（`config/`、`wiring/builtin_agents*`、`cli/*`）文件互不重叠，向 `sv` 合并无冲突点；T3 在合并后进行，成立。

## 发现

### R2-P-1 CORE_CORRECTIVE（user_visible_effect: false）：`EnsureBuiltinAgents` 用进程级 `sync.Once` 会让测试和多 SUGA_HOME 场景拿不到释放

- 证据：计划 T2：“`EnsureBuiltinAgents()` ……进程内只执行一次（`sync.Once`）”。`internal/cli` 的测试在同一进程里反复 `t.Setenv("SUGA_HOME", …)`（如 `adddir_test.go:37`、`acp_agent_test.go:120/199/244/268`、`cli_test.go:33/118`）。`Once` 只在第一次调用时释放到当时的 SUGA_HOME，之后各测试的新目录都不会被释放。计划要求的“`agent ls --json` 列出 4 个内置定义”和受影响测试里“期望含内置定义”会随测试顺序时有时无。
- 改法：去掉进程级 `Once`；按解析后的 SUGA_HOME 路径做幂等（如 `map[home]struct{}` 加互斥锁），或不缓存、靠释放函数自身的“哈希一致则只读不写”快路径。测试用不同 SUGA_HOME 各自释放，加一个用例：同进程切换两个 SUGA_HOME 都能释放。

### R2-P-2 CORE_CORRECTIVE（user_visible_effect: false）：T1 有界存储的淘汰方向与设计 0.4 不一致

- 证据：设计方案 3：“超出时保留全部非 0 的命令，再按执行顺序补足 0 的命令”，即保留最早的 0。计划 T1：“满时新命令非 0，挤掉最早的一条 0”，结果保留的是较晚的 0。35 条含 3 条非 0 的用例两种规则都能得到 `... and 5 more`，用例测不出差异。
- 改法：满时新命令非 0 → 挤掉已存的最晚的一条 0（保持前 N 个 0 的执行顺序）；新命令是 0 且已满 → 丢弃新命令；全是非 0 且已满 → 丢弃新命令（计划已写）。加用例：先 30 条 0，再 2 条非 0，断言留下前 28 条 0 与 2 条非 0，且输出按执行顺序。

### R2-P-3 CORE_CORRECTIVE（user_visible_effect: false）：T4 “新旧基线比较”原地重写基线文件后无从比较

- 证据：计划 T4：“用 `SUGA_GOLDEN_WRITE` 重写基线文件；新增断言：新旧基线除各 `description` 外逐字相同”。基线文件原地重写后旧内容不在工作树里，测试读不到“旧基线”；`TestAgentSchemaBaseline`（`agent_def_test.go:44`）当前也是与该文件逐字比较。
- 改法：保留 `agent_schema_baseline_76ac0236.json` 不动，新增 `agent_schema_<本批>.json` 记录新描述；`TestAgentSchemaBaseline` 改为：新文件与当前输出逐字相同；新旧文件去掉 `description` 后逐字相同；每个变体描述长度差 ≤400。

## 结论

无 CORE_BLOCKING；三条修正都在计划文字层面，可随批准后的实施一并落入，或再改一版计划。

PASS
