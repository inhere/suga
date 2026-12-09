# 监督者流程实施计划：standards/治理轴评审（闭合确认）

- 对象：`docs/plans/2026-12-09-supervisor-flow-plan.md`（Draft 0.2）
- 提交：42c7edb7
- 轴：standards
- 轮次：2

## 第 1 轮发现的处理

| ID | 结果 |
|---|---|
| PM-1 授权次数与上限 | 闭合：至多 2 次，单次 ≤2M、合计 ≤4M、20 分钟超时，报错不计次数且最多再跑 1 次，任一上限触发即停交用户，Gate 与授权一致。剩余小项见 R2-PM-3 |
| PM-2 回滚说明 | 闭合：写明残留文件与清理方法，README 承载 |
| PM-3 共用 worktree | 闭合：T1/T2/T4 各自独立 worktree，T3 在 `sv` 顺序，波次后合并 |
| PM-4 接口签名与归一化 | 基本闭合：`ReleaseBuiltinAgents`、`EnsureBuiltinAgents`、`record`、`IsPath`、`LoadFile`、meta 的 `path` 键、归一化顺序、Windows 比较都已写明。共用 helper 仍无签名，列入 R2-PM-5 |
| PM-5 启动行显示路径 | 闭合：目标 3 与 T3 动作、验证都含启动行 |
| PM-6 测试隔离与影响面 | 部分闭合：调用点与受影响测试已列全，T2 验证改为包级。引入新问题 R2-PM-1、R2-PM-2 |
| PM-7 基线回放 | 闭合：manifest 不释放，`TestManifestNoDefinitions` 与 golden 不改；新增的 `agent ls` 用例经 `app.Run` |
| PM-8 记录上界 | 闭合：上限 30、规则与两个 35 条用例明确。剩余偏差见 R2-PM-4 |

核对属实的路径与符号：`agent_options.go`、`runtime_methods.go`（`SessionAgent`）、`agent_def_test.go` 的 `TestAgentSchemaBaseline` 与 `SUGA_GOLDEN_WRITE`、基线 json、`writeAgentListing`、`acpAgents`、`run.go` 都存在。

## CORE_BLOCKING

无。

## CORE_CORRECTIVE

### R2-PM-1 `EnsureBuiltinAgents` 用 `sync.Once` 会让测试依赖执行顺序（user_visible_effect: false）

证据：T2 写“进程内只执行一次（`sync.Once`）”。`ResolveSugaHome` 每次读 `SUGA_HOME` 环境变量，cli 测试大量用 `t.Setenv("SUGA_HOME", 临时目录)`，同一进程里 home 会变。Once 之后，只有第一个用例的 home 会被释放，后面的用例（含“`agent ls` 列出 4 个内置定义”）拿不到内置定义，结果取决于用例顺序和 `-run` 子集。

改法：按解析出的 home 记已释放（`map[string]struct{}` 加互斥），或每次调用都释放（判断本身幂等，开销是一次 stat 与读标记）。验证里加一个用例：同一进程两个不同 home 都被释放。

### R2-PM-2 缺少“测试不得写真实家目录”的 fail-closed（user_visible_effect: false）

证据：0.1 里我提出的该项，0.2 的 fail-closed 只剩“暂存区非本任务文件”和“T5 上限”。调用点改为 `applyAgent`、会话装配、`agent ls`、ACP 之后，凡是没设 `SUGA_HOME` 的 cli、ptye2e 用例都会向 `~/.suga/agents` 写文件。

改法：fail-closed 增加“任何测试发现真实 `$HOME/.suga/agents` 或标记文件被写入即停”；T2 完成标准加“`go test ./internal/cli/` 前后真实家目录 `.suga/agents` 无变化”，波次末在主机检查一次。

## SUGGESTION

### R2-PM-3 T5 配置副本与“只读、不打印密钥”的说明

T5 写“用临时 SUGA_HOME（复制默认配置，结束即删）”，授权里写“只读，不打印密钥”。建议写明：复制的 `.env` 不进 `tmp/suga-sv/` 之外的任何位置，结束后确认已删除；写进 `suga-q864` 评论的 trace 摘要只含工具名与路径，不含请求头与环境变量。

### R2-PM-4 T1 全部为非 0 时丢弃新命令，与设计“保留全部非 0”有偏差

设计 0.4 写“保留全部非 0 的命令”。计划为了有界，在 30 条全是非 0 时丢弃之后的非 0。这是合理的取舍，但属于对设计的收窄。建议在 T1 里一句话点明（属设计未覆盖的边界，省略数照常计入），并在 CHANGELOG 里不做承诺。

### R2-PM-5 波次末命令的运行目录与共用 helper 签名

- 波次末的容器与主机检查没写运行目录（应为合并后的 `.worktrees/sv`）。
- “必要时从 `builtin_skills.go` 提出共用 helper”仍无签名；建议实施时在 progress 里记录实际函数名与签名（按 Operational Discovery 处理即可，不阻断）。

## 结论

PASS（无 CORE_BLOCKING；R2-PM-1、R2-PM-2 为 CORE_CORRECTIVE，修订后由实施前自检确认，不需要第 3 轮）。
