# 宿主核心二期实施计划 Draft 0.1 评审：standards 轴第 1 轮

- 评审对象：[宿主核心二期实施计划](../../plans/2026-12-14-session-host-core-phase2-plan.md)，Draft 0.1，提交 `9706e8d6`
- 依据：[设计 Approved 0.3](../../design/2026-12-14-session-host-core-phase2-design.md)、仓库 `AGENTS.md`、工作区 `docs/rules/local-rules.md`、规范载荷（plan-contract、plan-closure、plan 模板 1.3.1、SR1407、SR1409、GR104/GR108）
- 范围：Standards/Governance 轴（计划合同、分层与包归属、文件行数、重复实现、执行纪律与回滚）；行为语义归 spec 轴，不扩大范围
- 思考模式：`RIGOROUS`；只读评审
- validator：`idevstd script validate_document --kind plan` 结果 `ok: true, errors: []`
- LR001：计划未出现本机工作区绝对路径

## 结论：PASS

没有 `CORE_BLOCKING`。计划合同的必需结构都有：workspace baseline、Capability Discovery 三表、`host_or_non_offline_action=REQUIRED`、人工 Gate（外部动作逐项列出）、可追溯性表、完成 Gate、每个任务的文件/动作/验证/完成标准/依赖、统一运行目录、基线回放、fail-closed 条件、回滚点。分层守卫允许新增的依赖方向。下面有 8 条 `CORE_CORRECTIVE`，建议在 0.2 中修订，修订后只需核对改动部分。

核对结果摘要：

- 分层：`internal/host/layering_test.go` 的禁止清单只有 chat、acpserver、cli、wiring、lineedit、pump、termtext、clipboardimage。`internal/i18n` 不 import 任何 suga 内部包（`go list` 已确认），所以 `host → internal/i18n` 被允许。`host` 已经 import `internal/hooks`，迁入的门不会新增方向。`wiring` 已经 import `hooks`、`config`、`i18n`，`OpenSession` 收进 hooks 客户端、空闲设置、`wiring.ModelOption` 都不会违反 `internal/wiring/layering_test.go`（不依赖 chat）。`pkg/agentcore/layering_test.go` 不受影响。
- 行数：`chat_turn.go` 519 行、`chat_loop.go` 295 行，迁移后会变小。`host/session.go` 428 行，`turn.go` 385 行；`loop.go` 和 `run_turn.go` 分成两个文件承接约 800 行原逻辑，不会超过 1000 行。`hooks/hooks.go` 619 行，加 `WithDir` 后仍在限内。超限风险主要在新测试文件上，见 P2G-2。
- 重复实现：CAP-02 写明删除 chat 原文件，T03 写明 `cli/run.go` 不再直接 `NewTaskManager`，T04 写明 chat 不再 `Bind`。主体上不会留两份逻辑；剩下的缺口见 P2G-4、P2G-5。

## 发现

### P2G-1 任务内的包级验证与 SR1407/plan-contract 的放置规则不一致

- 分级：CORE_CORRECTIVE
- 证据：
  - plan-contract 要求“任务验证写最小 focused 命令（单个用例/站点）；包级/全量检查放在波次末或完成 Gate 各一次（SR1407）”。
  - 计划 `:111` 写“T02–T06 每步跑容器 focused 与相关包测试”。
  - 以下任务内的验证是包级：T02 完成标准 `go test ./internal/cli/`（`:213`）、T03 `go test ./internal/cli/`（`:225`）、T07 `go test -race ./internal/chat/ ./internal/host/`（`:269`）。
  - T07 在两平台跑全量 ptye2e（`:269`）；T09 再跑一次两平台全量 ptye2e（`:285`）。
- 影响：重复的包级和全量运行会拉长每个子 agent 任务，而且与合同写法不一致。T07 是切换点，在这里跑两平台全量有理由（`:300` 回滚依据），但计划没有写出这个例外。
- 建议：
  - T02、T03 改为 `-run` 现有 chat/run 分发测试（GR110）这类 focused 命令。
  - 包级 `go test ./internal/cli/ ./internal/wiring/ ./internal/hooks/` 放到波次 A 末，与容器全量 ptye2e 一起跑。
  - T07 的两平台全量写成“切换点例外（理由：`:300` 不合并判定）”，`:111` 同步改写。

### P2G-2 GR104 验收没有进入计划，新测试文件有超过 1000 行的风险

- 分级：CORE_CORRECTIVE
- 证据：
  - 设计验收 `:324` 写“GR104：`chat_turn.go`、`chat_loop.go` 变小；新文件各 ≤1000 行”。
  - 计划完成定义（`:26-33`）、可追溯性表（`:309-322`）、T07 完成标准（`:270`，只写“行数下降”）都没有 GR104 或行数检查。
  - `.gofer/workflows/suga-verify.yaml` 只有 race、ci-sim、fmt/vet/staticcheck、windows、smoke，没有行数检查，所以 T09 的 suga-verify 拦不住超限。
  - T01 把未覆盖的基线都写进一个新文件 `chat_host_char2_test.go`（`:195`）。一期的 `chat_host_char_test.go` 只覆盖 5 组就已经 556 行，12 项里未覆盖的部分放进一个文件很可能超过 1000 行。
  - T06 的 `run_turn_test.go` 要覆盖 14 类场景（`:257`），也有同样的风险。
  - GR104 是 lint error 级，`**/*.go` 也包括测试文件。
- 影响：一条已批准的设计验收无法追溯到任何任务；超限只能在评审时靠人眼发现。
- 建议：
  - 完成定义第 5 项和 T09 验证加上 `idevstd lint`（或按 GR104 `max_lines` 检查本次改动的 `.go` 文件），可追溯性表加一行“GR104 → T07、T09”。
  - T01、T06 写明测试文件超过 1000 行时按基线组拆分（例如 `chat_host_char2_*_test.go`）。

### P2G-3 设计要求的守卫清单扩充没有进入任何任务

- 分级：CORE_CORRECTIVE
- 证据：设计 `:187` 写“`internal/host/layering_test.go` 的禁止清单不变，另加 `internal/web`”。计划没有出现 `internal/web`，T04 的文件清单（`:231`）和其他任务也没有 `internal/host/layering_test.go`。
- 影响：这是已批准设计里的一项分层守卫要求，没有归属任务，也不在可追溯性表中。`internal/web` 目前不存在，等 web 落地时 host 可能被反向依赖而没有守卫拦截。
- 建议：在 T04（host 新增 i18n 依赖的同一任务）的文件中加入 `internal/host/layering_test.go`，动作写“禁止清单加 `internal/web`”。验证写 `go test ./internal/host/ -run 'TestNoFrontendImports|TestNoChatTransitiveDependency'`。

### P2G-4 T04 的门迁移漏列了会受影响的测试和文件，有留下两份测试辅助代码的风险

- 分级：CORE_CORRECTIVE
- 证据：
  - T04 的文件（`:231`）只写了“删除 `internal/chat/hooks_gate.go` 及其测试迁到 host”。
  - chat 包里还有一处测试直接调用 `newToolGate`：`internal/chat/hooks_multi_test.go:234`（`gate := newToolGate(sugahooks.GateOf(client), sink, nil)`）。删除门以后，这个测试无法编译。
  - 门的测试实际有两个文件：`hooks_gate_test.go`（162 行）和 `hooks_gate_texts_test.go`（57 行）。
  - T04 动作 4 引用 `chat/ask.go:24-37`（`:236`），但 `internal/chat/ask.go` 不在文件清单里；设计 `:183` 要求 `chatAsker` 改为 chat 的 `Frontend.Ask` 实现。
- 影响：子 agent 最可能的补救是在 chat 测试里另写一份门或辅助代码，形成 host 与 chat 两份实现，违反 CAP-02“删除 chat 原文件”的去重承诺。
- 建议：
  - T04 的文件加上 `internal/chat/hooks_multi_test.go`、`internal/chat/hooks_gate_texts_test.go`、`internal/chat/ask.go`。
  - 动作写明 `hooks_multi_test.go` 里依赖门的用例迁到 `internal/host`（或改为经 `host.Open` 装门），chat 包里不保留 `newToolGate`、`gateTestClient` 等副本。
  - 完成标准加上 `grep -rn newToolGate internal/chat` 为空。

### P2G-5 会话目录有三处入口，没有定唯一来源；设计要求的“agent 定义按 Dir 加载”没有 owner

- 分级：CORE_CORRECTIVE
- 证据：
  - 计划接口中 `SessionSpec` 同时有 `Dir` 和 `Options`（含 `Workspace`/`RuleCWD`）（`:168-172`），T03 动作 2 写“`Dir` 非空时设 `Options.Workspace = RuleCWD = Dir`”（`:221`），没有规定两者同时给了且不一致时怎么处理。
  - `host.OpenOptions.Dir`（`:155`）由调用方另外传入，而 `OpenSession` 返回的 `wiring.Session` 不含 Dir。同一个目录要在两处各传一次。
  - 设计 `:244` 写“`SessionSpec.Dir` 非空时：……agent 定义按 `Dir` 加载”。计划 T03 动作 3（`:222`）只把 `applyAgent` 的目录改为参数，chat、run 传 `effectiveWorkspace()`；`OpenSession` 不加载 agent 定义，T08（`:277`）也不验证 agent 定义目录。
  - CAP-04（`:64`）写“不新增同义字段”。
- 影响：以后的使用方（web）可能出现工具与审批用一个目录、宿主 cwd/登记用另一个目录，或 agent 定义仍按进程目录加载，而且没有测试能发现。这与设计“审批边界与工具目录一致”的不变量冲突，也违反 GR108“装配只装配、单一来源”的意图。
- 建议：
  - 规定 `SessionSpec.Dir` 是唯一来源：`Dir` 非空且 `Options.Workspace`/`RuleCWD` 非空并且不同时，`OpenSession` 返回错误。
  - `wiring.Session` 暴露 `Dir`（或返回给 `host.OpenOptions` 用的值），调用方从这里取。
  - agent 定义按 `Dir` 加载写明归属：要么在 `OpenSession` 内完成，要么写成调用方契约，并在 T08 加一条断言。

### P2G-6 设计列出的反向验证有两项没有落到具体任务

- 分级：CORE_CORRECTIVE
- 证据：
  - 设计 `:323` 的反向验证清单包括“`SetBusy`（基线 7）”和“push 标志（基线 1）”。
  - 计划中，T04（`:237`）只覆盖门、`CanAsk`、ID；T05（`:249`）只覆盖打断；T06（`:257`）的 push 只在宿主测试层；T08（`:277`）只覆盖目录相关项。
  - T09（`:284`）只写“汇总反向验证表”。
  - `SetBusy` 由 T07 删除和迁移（`:267`），基线 7、基线 1 的 ptye2e 反向验证没有执行任务。
- 影响：完成定义第 5 项（`:32`）要求“反向验证表每项都确认过”，但有两项没有执行者和时点。如果到 T09 才发现缺失，需要回头改 T07 已合并的代码。
- 建议：在 T07 的验证中加入“去掉宿主 `SetBusy` 调用 → 基线 7 失败；去掉 push 标志对 held 的处理 → 基线 1 失败，恢复后通过”。T09 只负责汇总。

### P2G-7 进度记录位置不确定，没有接入 gofer plan

- 分级：CORE_CORRECTIVE
- 证据：
  - T01 写“12 项映射表写进进度”（`:197`、`:200`），T09 写“进度记录（本计划“进度”一节或 issue 评论）”（`:283`），`:328` 写 COMPLETE 总结“在进度写”。计划里没有“进度”一节，也没有指定哪个 issue。
  - `AGENTS.md:4`、`:13` 要求进度用 `gofer plan` / `gofer issue` 跟踪；plan-closure 要求 progress record 单独记录 task 状态、验证结果和原子提交。
  - 计划没有写创建 gofer plan 与 todo，也没有写派发 job 时带 `--plan`。
- 影响：implementation-discovery 四类记录、基线映射表、反向验证表、COMPLETE 总结都没有确定的落点。监督会话和子 agent 可能各写一处。
- 建议：
  - 在“前置检查”中写明：批准后建一个 gofer plan，T01–T10 各建一个 todo（`--cwd inhere-tools/suga`）；派 job 时带 `--plan`。
  - 进度、discovery、映射表写成 `suga-g7rp` 的 issue 评论（或 gofer plan todo 备注），选定一处。

### P2G-8 子 agent 任务书约束缺少分层、行数和测试写法

- 分级：CORE_CORRECTIVE
- 证据：`:94` 的任务书约束只有：不做无关重排、不删注释、不用 `web_fetch`、不改 go.mod/go.sum、`--sync`。仓库强制规范没有写进任务书：
  - 分层守卫（`AGENTS.md:10`，以及 `internal/host`、`internal/wiring` 的 `layering_test.go`）；
  - 单文件 ≤1000 行（`AGENTS.md:40`、GR104）；
  - 测试用 `github.com/gookit/goutil/x/assert`、同一方法多用例用 `t.Run`（`AGENTS.md:48-49`）；
  - GR108 装配只装配、GR109 不吞写入错误（设计 `:298` 明确要求迁移时不得改为忽略）。
- 影响：子 agent 只看任务书和局部代码。迁移 22 步回合与门测试时，容易改成标准库断言、把回合拆散塞进单个大文件，或者在 `OpenSession` 里内联业务判断。这些问题要到审查才能发现。
- 建议：`:94` 加一行：“遵守 `AGENTS.md` 分层（host 不得 import chat/cli/wiring 等守卫清单）、单文件 ≤1000 行、测试用 goutil assert 与 `t.Run`、GR108/GR109；提交前跑 `go test ./internal/host/ ./internal/wiring/ -run 'TestNo|TestChatAndACP'`”。监督审查清单（`:93`）同样加上分层、包归属、重复实现三项。

### P2G-9 Windows 主机命令没有写 `--cwd`；workspace baseline 需在执行前刷新

- 分级：SUGGESTION
- 证据：
  - `:91` 和 `:200` 写“Windows 主机经 gofer exec job 跑同一命令”，没有写 `--cwd`（相对项目根的 worktree 路径，例如 `inhere-tools/suga/.worktrees/h2-T07`），也没有写基线回放目录在主机上的位置。
  - `:83` 的 HEAD 是计划编写时的 `e7f4cefb`，当前 HEAD 是 `9706e8d6`。
- 建议：写出 gofer job 的完整形态（`--runner local --sync --cwd <worktree 相对路径>`）。执行请求到达时，在进度中重新记录一次 HEAD、`git status --short` 和 worktree 列表。

### P2G-10 合并与回滚细节可再明确

- 分级：SUGGESTION
- 证据：`:93` 写在主机合并并确认 `merge_rc=0`、`is_ancestor=0`；`:299-301` 写恢复点为上一个任务的合并提交。缺少以下几点：
  - 合并前先提交 tracker 变更；
  - 合并后发现回归时用 `git revert -m 1 <merge>`，不用 reset（`:90` 已禁止 reset，但回滚节没有写替代做法）；
  - 改业务工作区的主机合并 job 是否走 `--hold`，还是由计划批准覆盖。
- 建议：在“回滚与恢复”中补这三句。

### P2G-11 T08 放在 internal/cli 可以接受，但可考虑放在 wiring 的外部测试包

- 分级：SUGGESTION
- 证据：
  - T08（`:275`）的理由是“cli 可同时 import wiring 与 host”。
  - `wiring` 不 import `host`，`host` 也不 import `wiring`，所以 `package wiring_test` 同样可以 import 两者而不形成循环。
  - 被测对象是 `wiring.OpenSession` 加 `host.Open`，不涉及 cli 代码。`internal/cli` 已有 84 个测试文件。
- 建议：保留在 cli 也不违反守卫。如果改放 `internal/wiring/session_dir_test.go`（`package wiring_test`），测试会与被测装配放在一起，并且需要在 `:275` 写明不在 `package wiring` 内部，以免被 `TestNoChatDependency` 之外的规则误判。
