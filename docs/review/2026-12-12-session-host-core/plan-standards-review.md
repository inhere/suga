# suga 宿主核心抽取实施计划 Draft 0.1 评审：standards/治理轴第 1 轮

- 评审对象：`docs/plans/2026-12-12-session-host-core-plan.md`，Draft 0.1，提交 `48b71518`；对应设计 0.4（`e0ae3ca3`）
- 轴：Standards/Governance；思考模式 `RIGOROUS`；只读
- 对照：plan 合同（`inhere-doc-workflow/references/plan-contract.md`）、Plan Closure 合同、严谨规划核心合同、plan 模板 1.3.1；SR1403/SR1405/SR1407/SR1409/SR1410；GR104、GR107–GR110、SR2002、SR2004；仓库 `AGENTS.md`
- 核对过的代码：
  - `internal/chat/{ask,chat_input,chat}.go`
  - `internal/personal/process/process.go`
  - `internal/wiring/{runtime,chat_approver}.go`、`internal/wiring/*guard.go`、`internal/wiring/memory_runtime.go`
  - `internal/personal/{runner,runner_finish}.go`
  - `internal/cli/send.go`
  - `test/ptye2e` 的测试函数名（共 92 个）
  - 计划里每个“纯移动”任务列出的符号是否都在源文件中（已逐个 grep）

## 总体判断

- 合同要求的内容基本齐全：
  - 严谨模式、核心目标、scope freeze、review budget、停止条件都已声明（`:16-20`）；
  - 完成定义可观察（`:22-28`）；
  - `host_or_non_offline_action=REQUIRED` 恰好出现一次（`:43`），理由是主机 job 与发版；
  - 输入与批准证据引用了用户原话（`:48`）；
  - Capability Discovery 三表齐全，`NM-01` 与 `CAP-01` 关联闭合，复用层级论证成立（`:53-75`）；
  - workspace baseline 有 Git root、branch、HEAD、status、dirty 归属、依赖与 expected paths（`:79-84`）；
  - fail-closed 条件具体（`:92-97`）；
  - 人工 Gate 收敛为计划批准、执行请求、发版外部动作、Semantic Amendment 四项（`:373-378`），与合同的最小集合一致；
  - 24 个任务都有文件、动作、验证、完成标准、依赖五项；
  - 计划 401 行，远低于 1200 行，不需要拆分。
- 范围：没有超出设计 S1–S7。设计中的非目标没有一项混入，延后项与剩余工作（`:401`）一致。
- 纯移动任务 T01–T04 列出的符号都在对应源文件里；T03、T04 的行数估算与 `Open`（`runtime.go:400-952`）、`New`/`Run`/`turnHooks` 的实际跨度相符。
- 阻断点只有一处：T05 给出的 `ErrAskCancelled` 新定义去掉了对 `context.Canceled` 的包装，会把“审批时按 Ctrl-C”的回合从“已取消”变成“失败”（HP-1）。

## 发现

### HP-1 CORE_BLOCKING（BUG）：T05 的 `ErrAskCancelled` 定义丢掉了 `context.Canceled` 包装

- 证据：
  - 计划 `:147` 写 `tools.ErrAskCancelled = errors.New("确认被取消")`，并称“文案不变”。
  - 现有定义是 `fmt.Errorf("确认被取消: %w", context.Canceled)`（`internal/chat/ask.go:16`），注释写明“wraps context.Canceled so the runner records the turn as cancelled”。设计 0.4 的 S2 第 1 步也只说“移到 tools、文案保持”，没有说可以改语义。
  - 判定回合是否被取消的位置是 `internal/personal/runner_finish.go:91`：`canceled := ctx.Err() != nil || errors.Is(runErr, context.Canceled)`。chat 在审批提问时按 Ctrl-C 并不会取消回合 ctx，完全靠 `errors.Is(..., context.Canceled)` 判定。
  - 改成 `errors.New` 后，这类回合的状态会从 cancelled 变成 failed，trace 与终端状态行都会变化。这违反用户可见结果 1（“chat 行为不变”）。T21 第 3 步 ACP 客户端取消也映射到这个错误，ACP 回合的 `StopReason` 会从 `cancelled` 变成错误。
  - 这个改动在 T05 的“纯迁移”验证里抓不到：`:150` 只跑包级单测和守卫反向验证。
- 建议：
  - 定义照原样迁移：`var ErrAskCancelled = fmt.Errorf("确认被取消: %w", context.Canceled)`。
  - T05 的验证加一条 focused 用例：`errors.Is(tools.ErrAskCancelled, context.Canceled)` 为真；并跑现有的 worker 取消用例（`chat_approver_worker_test.go`、`worker_judge_test.go`）。

### HP-2 CORE_CORRECTIVE：GR109 在可追溯性里写了“Warn 日志断言”，但没有任务真正定义这些测试或实现

- 证据：
  - 可追溯性 `:395` 写“GR109 写路径 → T08、T15、T21，对应失败路径单测（Warn 日志断言）”。
  - 但 T08 的验证（`:183`）、T15 的验证（`:267`）都没有失败路径或 Warn 断言；T21 第 4 步（`:334`）有实现动作，没有对应验证。
  - 设计 GR109 表中的以下几行没有落到任何任务：
    - “ACP 登记失败：写日志，会话照常打开（不可投递），以 Notice 告知”（T19 未提）；
    - “回执发送失败写 Warn”；
    - “判死清理删除失败写 Warn”（T08 动作 5 未提）；
    - `MarkSessionUsedInteractively` 失败。
- 建议：把设计 GR109 表的每一行分配到具体任务的“动作”，并在该任务的“验证”里写出对应的失败注入用例（例如登记目录不可写时 ACP 会话仍能打开，并发出 `register_failed` Notice；断开的客户端只记一条 Warn）。可追溯性表随之改为逐行对应。

### HP-3 CORE_CORRECTIVE：几处验证命令或完成标准查不出东西，结论会是空的

- 证据：
  - T22（`:343`）的 `go test -tags ptye2e ./test/ptye2e/ -run 'Run'`：ptye2e 的 92 个测试函数名里没有一个含 `Run`，`go test` 会报 “no tests to run” 并以 0 退出。设计 S7 的验收“ptye2e run 类不变”也就没有实际用例。`suga run` 的端到端调用其实散在 `chat_tasks_test.go:70`、`chat_resume_test.go` 等文件里。
  - T17 的完成标准（`:293`）`grep -n "personalprocess\.\|hooks.Call" internal/chat/*.go` 只剩“前端呈现相关”：chat 导入 hooks 时用的别名是 `sugahooks`（15 个文件），`hooks.Call` 匹配不到任何东西；“只剩前端呈现相关”也无法机械判断。
  - T07 的文件说明（`:164`）把行号对调了：`chat_approver.go:485` 是 `outsideQuestion`（目录外访问），`:553` 是 `questionFor`（写审批）。
- 建议：
  - T22 写出具体用例名（例如 `TestChatTasks...` 中 `suga run` 退出杀任务的那一个），或新增一个以 `Run` 命名的 ptye2e 场景，并写明期望“至少运行 1 个测试”；
  - T17 改为可机械检查的条件，例如 `go list -f '{{.Imports}}' ./internal/chat` 不再含 `internal/hooks`，并列出 `internal/personal/process` 在 chat 中允许保留的符号（如 `ImageRef`）；
  - T07 更正行号。

### HP-4 CORE_CORRECTIVE：`host.Open` 的选项在几个任务之间不一致

- 证据：
  - T15（`:263`）给出的 `OpenOptions` 字段是 `Runner, SessionID/From/New, Kind, Interactive, Takeover, Register, HoldLock, Hooks, Tasks, Idle...`。
  - T22（`:342`）却用 `Claim=false`，T15 里没有这个字段；T19（`:308`）用了 `Hooks=nil`。
  - 续开检查（claim）是开关项还是隐含在 `Register` 里，T15 没写；`...` 也不是确定的签名。
  - 合同要求：新增的、会被其他任务调用的函数，要写出签名、返回格式、错误类型与归一化顺序。
- 建议：在 T15 给出完整的 `OpenOptions` 字段表（含 `Claim`，或写明 claim 由 `Register` 隐含）和错误类型清单，T19、T22 引用同一组字段名。

### HP-5 CORE_CORRECTIVE：等价声明的基线回放只覆盖了波次 B

- 证据：
  - plan 合同要求：验收声称行为等价时，验证要有基线回放。T11（`:221`）为 S5 做了完整回放（`git archive 3ca87b03`、两平台）。
  - 波次 A 也有等价声明：T05“文案不变”、T07“终端审批 ptye2e 不变”、T09“行为与现在一致”。它们依赖的都是已有测试，没有新增 characterization。HP-1 正是这种缺口的实例：现有用例没有断言“审批 Ctrl-C 的回合状态是 cancelled”。
  - T21 的 `tool_call` 快照“先在基线录快照”（`:335`）方向对，但没写基线 commit 和录制方式。
- 建议：
  - T05 加一条 characterization：审批时取消，回合状态为 cancelled；worker 提问取消按拒绝处理。在 `3ca87b03` 上回放通过。
  - T21 写明快照的基线 commit 与录制命令（与 T11 同一套 `git archive` 流程）。
  - 无法回放的用例按合同列出并给替代证据。

### HP-6 SUGGESTION：验证粒度与运行目录

- 证据：
  - 合同要求任务验证写最小 focused 命令，包级/全量检查放到波次末，并写明运行目录（相对 Git root）。大多数任务的验证是包级 `go test ./internal/xxx/`；只有 T01 写了运行目录（`:115`）。环境变量 `TMPDIR=/tmp/sgotmp GOWORK=off` 只在前置检查里出现一次（`:89`）。
  - 纯移动的判定（`:95`）用“删除行与新增行之差只来自文件头”，人工判断容易出错。
- 建议：
  - 在“前置检查”加一行“所有命令在 Git root `inhere-tools/suga` 运行，环境 `TMPDIR=/tmp/sgotmp GOWORK=off`”；
  - 纯移动任务的验证改用 `git diff --color-moved=zebra --color-moved-ws=allow-indentation-change` 或 `git diff -M --stat`，配合 `go doc -all` 前后对比导出符号；
  - 包级测试保留在纯移动任务中是合理的（移动影响整包），可在任务里注明这是例外理由。

### HP-7 SUGGESTION：worker 五层的 `Kind` 要逐层验证；文档范围的措辞要一致

- 证据：
  - T07 把 worker 提问作为一个出处（`:446` 的 `workerQuestion`），但它承载 origin、danger、outside、trash、policy 五层，`Kind` 与 `Options` 要按层区分。验证写的是“每个出处一个单测”，可能只测了一层。
  - 范围（`:32`）写“README 中 ACP 行为说明”，T24（`:360`）实际改的是 `docs/usage/gofer-personal-agent.md`。
- 建议：T07 的验证写明“worker 五层各一个用例”。范围与 T24 统一成同一个文档路径。

### HP-8 SUGGESTION：acpprobe 读真实凭据，在授权边界里说清楚

- 证据：T23（`:351`）用 `scripts/acpprobe` 跑真实模型；按 `AGENTS.md`，它读取真实 `config.yaml` 与 `.env`，但不复制。计划的授权边界（`:36-41`）没有提到这一点。
- 建议：在授权边界加一句：“acpprobe 只按现有方式读取本机凭据调用 provider，不新增或改变 Secret 处理，不属于真实 Secret 动作 Gate”。这样“人工 Gate”一节不缺项的理由就有据可查。

## 结论

- CORE_BLOCKING：1 条（HP-1，BUG：`ErrAskCancelled` 丢掉 `context.Canceled` 包装，审批取消的回合会被记为失败）。
- CORE_CORRECTIVE：4 条（HP-2～HP-5）。
- SUGGESTION：3 条（HP-6～HP-8）。

BLOCKED
