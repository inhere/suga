# 监督者流程设计评审（spec 轴，第 2 轮）

提交 700a45ec；轴=spec；轮次=2；对象 Draft 0.2。只读评审，未改代码。

## 第 1 轮项闭合情况

- S-1 闭合：内置来源改为 deferred（设计 L67），示例定义进入派发列表已写明（L68、L83、L105）。仍属“已知后果”，见 R2-S-3。
- S-2 闭合：不再改 agentdef；改点缩为 `.suga/agents/supervisor.md` 加 README。L67 列出的 deferred 理由与 load.go:50-62 一致。
- S-3 部分闭合：退出码取自 `Metadata["exit_code"]`（L87）核实正确（code_exec.go:409）；非 0 不置 IsError 也核实（code_exec.go 无 IsError 赋值）。但“工具报错”的描述有误，见 R2-S-1。
- S-4 闭合：测试文件、固定前缀、golden 只含工具名（L77-78）、≤400 字符均已写；golden 实测不含描述。
- S-5 闭合：软约束、验收命令原文入清单、cwd/worktree 建议均已写（L138、L146，agent_worker.go:28-31 已有该建议）。
- S-6 基本闭合：量化标准、反向验证已写；agent ls 断言因不再有内置来源而不再需要。

## CORE_BLOCKING

无。

## CORE_CORRECTIVE

### R2-S-1 “工具报错（如超时、被拒）”的举例与代码不符，`(error)` 的语义会误导（user_visible_effect: true）

- 证据：
  - shell 超时返回的是正常结果（code_exec.go:372-376，status 为 timeout，退出码取 ProcessState，被杀时为 -1），不是 IsError。所以超时会以 `(exit -1)` 进清单，不是 `(error)`。设计 L87 把超时归为不进清单有误。
  - 真正走 `err != nil` 或 `IsError` 的是审批被拒、参数校验失败、ctx 取消（code_exec.go:373-374 返回 `nil, ctx.Err()`）。这些命令没有真正运行。worker_changes.go 的 `changesRegistry` 注释明确它“只计真正运行过的调用”，且已有 `denied` 计数。把被拒的命令列为 `- $ cmd (error)`，监督者会当成“跑了但失败”，并且 `shellRuns` 会多计。
- 改法：二选一并写进方案 3 与验收。
  - 只列真正运行的 shell（带 exit N），被拒仍只进 denied 计数；若坚持列“报错”，用 `(not run)` 或 `(denied)`，且不计入 `shellRuns`。
  - 修正 L87 与 D4 中超时的归类：超时是 `(exit -1)`，用例补“超时”。
  - 监督者正文的核对规则同步：`exit 0` 才算通过，`(not run)` 视为未验证。

### R2-S-2 “非 0 优先保留”需要改数据结构，设计没说顺序与计数口径（user_visible_effect: true）

- 证据：`shells []string` 只存已脱敏的字符串，按到达顺序，满 30 条即丢弃（worker_changes.go:25-30、80-84）。优先保留需要存退出码并在满时替换，或全部记录后输出时截断。设计没有写明：
  - 输出顺序保持时间序还是失败项置前；
  - 被丢弃的非 0 项是否仍可见；
  - “... and N more”行的口径（L111 说计数不变）。
- 改法：写一句：内部不设 30 上限，`Text()` 输出时选 30 条（先取全部非 0 与报错项，剩余名额按时间序补足），输出仍按时间序，并追加“其中 K 条非 0 被保留”。用例对应 L188。

## SUGGESTION

### R2-S-3 supervisor 进入派发列表的后果可在示例正文里自我防护

派给子 agent 时，`agent_prompt` 会载入监督者正文，子 agent 可能再派 worker。设计 L105 承认但未缓解。建议正文开头加一句“若你是被派出的子 agent，忽略以下流程，只做派发提示里的任务”，成本为一行。该防护属软约束，抽查中可观察。

### R2-S-4 Q1/Q2 覆盖合理

Q1（描述是否全局）与 Q2（交付方式）正是需用户定的两点，推荐项合理。可在 Q1=B 处注明“B 无法覆盖普通会话的评测发现，D2 的目标只能部分达成”，让取舍更明确。

### R2-S-5 抽查标准的边界

“读调用路径集合是清单文件集合的子集”：最后一个 worker 之后的 `update_plan`、README 等无关读会使它失败，也允许没读任何文件的空集合通过。建议加“且至少读了一个清单文件，或核对只用了清单与 diff”，并说明读 diff 的 shell 调用不算读文件。

## 统计

CORE_BLOCKING 0；CORE_CORRECTIVE 2（R2-S-1、R2-S-2）；SUGGESTION 3（R2-S-3–S-5）。

## 结论：PASS

无 CORE_BLOCKING。两条 CORE_CORRECTIVE 建议在写实施计划前改进设计文本，不阻断。
