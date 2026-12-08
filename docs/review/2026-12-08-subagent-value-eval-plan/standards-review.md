# 子 agent 价值评测实施计划：规范/治理轴评审

- 对象：`docs/plans/2026-12-08-subagent-value-eval-plan.md`（Draft 0.1）
- 提交：11cc8c0b
- 轴：standards
- 轮次：1
- 规范来源：IDEV-STD payload（plan-contract、plan-closure、plan 模板 1.3.1、SR1405/SR1407/SR1409、GR104/GR110）、suga `AGENTS.md`、已批准设计 0.4

## 合同逐项核对

| 项 | 结果 |
|---|---|
| 模板头、状态 Draft 0.1、修订记录 | 符合 |
| 思考模式、核心目标、scope freeze、review budget、停止条件 | 有；停止条件散在“前置检查”和“人工 Gate”，可接受 |
| 目标/完成定义、范围/排除/授权 | 有；`host_or_non_offline_action=REQUIRED` 恰一处，位置在“范围、排除项与授权”内 |
| Capability Discovery 三个三级标题与列名 | 与模板逐列一致；`NONE` sentinel 行齐全；CAP-01..04 唯一。同包新文件 `subagent_metrics.go` 按“既有 owner 扩展”处理合理（设计“代码组织”已允许，未新增 Module，且为避免 `main.go` 逼近 1000 行，符合 GR104） |
| 任务：文件/动作/验证/完成标准/依赖，运行目录 | 有；T1、T2 命令写明运行目录与 focused `-run`；波次末给出包级 vet/race 与 Windows 检查（SR1407） |
| 反向验证、GR110 | T1 含反向验证与经 `run([]string{...})` 入口的测试，符合 |
| 回滚与恢复点、人工 Gate | 有 |
| 可追溯性 | 设计条目到任务到验证大体对应，见 PM-5 |
| scope freeze（不改 suga 本体） | 排除项明确；D3 校验命令见 PM-5 |
| 引用的 ref（`f1676ff`、`6f792b6`、`v0.64.0`） | 已在仓库核实存在 |

## 发现

### PM-1 CORE_CORRECTIVE（user_visible_effect: false）CAP-01 的检索证据引用有误

证据：CAP-01 写“`runCmd(... "inspect","trace",sid,"--json")` 已用于 `firstMainCall`（`scripts/eval/trace.go:21`）”。核对：`firstMainCall` 只接收已取得的 trace 字节；取父 trace 的 `runCmd` 在 `scripts/eval/main.go:438`（`runTask` 内已取一次）与 `probe.go:155`。这使“直接复用”这一层的证明指错位置，且漏掉“父 trace 字节已在 `runTask` 里取到，可直接传给新解析函数”这一更小的复用路径；子会话 trace 才需要新增取数。属于 `CAPABILITY_REUSE_UNPROVEN` 类问题（复用证据不闭合），不影响选择结论。

改法：searched_candidates 改为 `main.go:438`（父 trace 已取）、`probe.go:155`（同类取数）、`trace.go` 的 `firstMainCall`/`providerFaultMs`（只解析字节）；thin_adapter_or_owner_extension 写明“父 trace 复用 `runTask` 已取字节；仅子会话 trace 新增同样的 `runCmd` 调用”。

### PM-2 CORE_CORRECTIVE（user_visible_effect: false）workspace baseline 与计划提交不一致且不完整

证据：baseline 写“计划提交时，branch `main`：HEAD `1491367e`”。1491367e 是设计 0.4 的提交；计划所在提交是 11cc8c0b（其后还有 87825ef5），所以“计划提交时的 HEAD”写错。合同还要求 baseline 含 in-scope dirty/untracked 分类、preserved unrelated dirty paths、expected paths/symbols：现只有一句“`git status --short` 为空”，且没有说明工作区根（`my-tools-dev`）有别的未提交改动与本计划无关（Git root 是 suga，可明说“不受影响”）。

改法：baseline 改为“Git root `inhere-tools/suga`，branch `main`，HEAD `11cc8c0b`（计划提交），`git status --short` 为空（可复核时重取），in-scope dirty：无；expected paths/symbols：`scripts/eval/{main.go(runTask:318, parseStats), trace.go, compare.go, task.go(loadTask), variant_test.go(TestVariantEndToEnd:241)}`”；保留“实施基线以建 worktree 时 main HEAD 为准”。

### PM-3 CORE_CORRECTIVE（user_visible_effect: true）真实模型运行的授权边界缺总量上限与 T4 自身的停止条件

证据：计划把“批准即授权 T3、T4 的真实模型调用”写进授权（符合设计 Gate 之后的计划级授权，且明确了主机与 `--config-from`）。但可执行的停止条件只有两处：单次运行提示量 > 2M、`usage_gap`“普遍超过 1%”。问题：
1. T4 本身没有停止条件，也没有总量上限。设计估算 48 次（追加 `on-hint` 为 60 次）、15–50M 提示量；对应的真实费用在批准时没有披露上限，运行中也无处停下，属于不可逆的外部花费动作。
2. “普遍超过 1%”不可判定（多少次算普遍）。
3. T4 写“运行器错误重跑一次”，该重跑的次数/花费没有计入上限。

改法：在“授权”与 T4 中写：
- 总量上限（例如累计提示量 60M 或用户可接受的费用额度，数字由用户在批准时确认），超过即停，汇报后再决定；
- T3 的 `usage_gap` 判据改为可判定形式（如“任一运行 > 1% 且同 variant 超过一半运行 > 1%”即停）；T4 每个任务完成后复查累计提示量与上述阈值再启动下一个任务；
- 重跑计入总量；
- 批准请求的关键语句里点名“主机真实模型运行，累计上限 X”（SR1411）。

### PM-4 CORE_CORRECTIVE（user_visible_effect: false）波次 1 的“文件不重叠”与任务文件清单矛盾，缺共享文件负责人

证据：波次 1 说“T1 与 T2 并行（文件不重叠：T1 改 `.go`，T2 只加 `testdata/tasks/`、`variants/`）”。但 T1 与 T2 的文件清单都列了 `scripts/eval/README.md`；T2 的验证新增 `task_test.go`（`.go` 文件）并要求 `go test ./scripts/eval/` 编译同包，而 T1 同时在改同包 `main.go`/`compare.go`，同一 worktree 下 T1 半成品会让 T2 的测试编译失败。模板要求多任务共用文件时指定唯一负责人。

改法：二选一并写入计划：
- 把 `README.md` 与 `task_test.go` 的共享负责人定为 T1（或 T2），另一任务只经其合并；T2 的加载测试改到波次末运行，或让 T2 用独立 worktree 并在波次末合并后再跑 `TestValueEvalTasksLoad`；
- 把“文件不重叠”改为与清单一致的说法。

### PM-5 SUGGESTION 可追溯性与 scope 校验的小缺口

- D3 的校验写“`git diff --stat` 只含 `scripts/eval/`、`docs/`”，但 T5 还会提交 `.gofer/tracker`（合并前提交 tracker）。改为“只含 `scripts/eval/`、`docs/`、`.gofer/tracker/`，不含 `cmd/`、`internal/`、`pkg/`”，避免校验自相矛盾。
- 可追溯表缺一行：设计 4 的“成本阈值 / 缺价格 `cost_usd=0` 改比提示量”→ T3 已写，但表里没列；GR110 与反向验证（设计“范围”中的 `compare` 真实分发测试）→ T1，也建议各加一行。
- T5 对“方案 5 判据”的验证只写“可追溯到 results.jsonl”，可补一条“分级结论用的阈值（30%、1.2 倍、范围不重叠）逐条在报告中列出计算过程”，以便复核。

### PM-6 SUGGESTION 命令细节

- T3/T4 命令使用 `%USERPROFILE%\.suga`（Windows cmd 写法）与 `go run`，而“前置检查”说评测在主机 worktree 根运行；建议注明 shell 类型（cmd 或 PowerShell），避免按 bash 执行出错。
- T2 在任务目录新增 `VERIFY.md`：确认 `loadTask` 不会把非 yaml 文件当作错误（`task.go:132` 起）；若有风险，放到 `docs/` 或报告附录。

## 结论

CORE_BLOCKING：0。CORE_CORRECTIVE：4（PM-1、PM-2、PM-4 为 user_visible_effect: false；PM-3 为 true，因为它改变真实评测的授权边界与花费上限）。SUGGESTION：2（PM-5、PM-6）。

计划结构、三表语法、`host_or_non_offline_action`、focused 验证与波次末检查、回滚恢复均符合合同，与“不改 suga 本体”一致。需修订的是检索证据引用、baseline 事实、真实模型运行的总量上限与可判定停止条件、并行任务的文件归属；均为改文字，PM-3 需用户在批准时确认上限数字。

PASS
