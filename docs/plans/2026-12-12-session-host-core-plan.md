<!-- template_id: plan; template_version: 1.3.1 -->
# suga 宿主核心抽取 实施计划

> 状态：Draft 0.3 / 已批准（用户 2026-12-12），待执行请求
>
> 跟踪：issue `suga-5ih1`

## 修订记录

| 版本 | 日期 | 作者 | 摘要 |
|---|---|---|---|
| 0.1 | 2026-12-12 | Claude | 初稿：按设计 0.4 的 S1–S7 拆为三个波次 24 个任务，对应三次发版 |
| 0.2 | 2026-12-12 | Claude | 第 1 轮两轴 BLOCKED 后修订：<br>- `ErrAskCancelled` 保留 `%w context.Canceled` 包装并加 characterization（HP-1、PL-1）；<br>- 波次 B 重排：chat 前端适配与 Notice 文案提前到 T13，回合中 Close 的 exiting 语义移到 T16，每步中间态 chat 不变（PL-2）；<br>- 持有表过渡期语义、undo 持锁闭包改签名、T17 的 ctx 凭据清单（PL-3）；<br>- `host.Open` 完整选项与按回合 Runner 工厂、run 与 ACP 的差异参数（HP-4、PL-8、PL-10）；<br>- 波次 A 的等价声明补 characterization 与基线回放，T21 `tool_call` 基线快照录制方式（HP-5）；<br>- GR109 写路径逐行分到任务并有 Warn 断言（HP-2）；<br>- ptye2e 过滤按实际测试名、关键步骤跑全量；修正行号、文件位置、`-a suga-acp`、行数目标；补 ACP `MessageID`、登记失败 Notice、PromptResponse 映射回归（HP-3、PL-4–PL-14）；<br>- 统一运行目录与环境、纯移动判定、acpprobe 凭据说明（HP-6–HP-8） |
| 0.3 | 2026-12-12 | Claude | 第 2 轮两轴 PASS 后的纠正修订（未复核）：<br>- 回合中 `Close` 只标记并取消、立即返回，退出序列在会话 goroutine 执行（PR2-1）；<br>- `OpenOptions` 加 `Mode`、`BeforeClaim` 回调，`NewTitle` 改为显式值（PR2-2）；<br>- `InputSource` 加键盘错误通道与 Ack 握手，点名必过用例（PR2-3）；<br>- 前端退出钩子与 T15 期间的临时 steer 接口（PR2-4）；<br>- T23 命令更正、锁释放检查不调模型（PR2-5）；<br>- 持有表按 (root, id) 作键、超时可注入（PR2-6）；<br>- `delivery_images.go` 归入 T14；纯移动判定方法；波次 B 中间步的平台约定；措辞（HG-R2-1–4） |

> 仅语义变化递增版本；纯 identity/provenance/元数据纠正沿用原版本，并在 Git/进度记录中留痕。

## 目标与完成定义

思考模式：`RIGOROUS`。核心目标：把 chat 的非界面宿主职责下沉为 `internal/host`，chat、ACP、run 改为它的前端，终端 chat 行为不变，ACP 会话获得登记、投递、插话、持锁与续开检查（设计 [2026-12-12-session-host-core-design.md](../design/2026-12-12-session-host-core-design.md) 0.4，以下简称“设计”）。

scope freeze：只实施设计“范围与非目标”列出的 S1–S7；设计的非目标（web、SDK 宿主、审批策略统一、ACP hooks、事件序号与续读、参数流式、多前端、异步审批）不进入本计划。扩围一律 `DEFER_OR_REQUEST`。

review budget：两轴（spec、standards）独立评审，ledger 2.2.0；第 2 轮起仍有 `CORE_BLOCKING` 时停下交用户。停止条件：评审 PASS 后请求人工计划批准；实施中出现 `Semantic Amendment` 即停。

完成定义：

1. 波次 A（S1–S4）、B（S5）、C（S6–S7）各自的波次 Gate 全部通过，每个波次对应一次发版（设计 Q1，用户已确认）；发版本身需另行授权。
2. 终端 chat：全量 ptye2e 在 Linux 与 Windows 主机均通过，characterization 用例在基线与改动后都通过。
3. ACP：单测覆盖设计 S6 的验收；`scripts/acpprobe` 真实模型一轮带工具调用；gofer 主机端到端中 ACP 会话出现在 `suga ps` 并能被 `suga send` 投递，结束后登记与锁释放。
4. 分层守卫：`internal/host` 不 import 前端与终端包；`internal/wiring`、`internal/acpserver`、`pkg/sugasdk`、`internal/host` 的传递依赖不含 `internal/chat`。
5. 所有 Go 文件 ≤1000 行（GR104）。

## 范围、排除项与授权

范围：suga 仓库（Git root `inhere-tools/suga`）内设计 S1–S7 所列代码、测试与文档（`CHANGELOG.md`、`docs/usage/gofer-personal-agent.md` 中 ACP 行为说明）。

排除：设计的全部非目标；gofer、xhen 代码；会话存储结构与迁移；socket 请求 JSON 格式（Record 只加可选字段 `slot`）。

授权边界：

- 本计划批准只授权“开始实施”的下一步请求，不授权实施本身；实施需用户另行发出执行请求。
- 本地按任务提交为默认授权；push、打 tag、发版、上传内网镜像属于外部动作，每个波次的发版各需一次明确授权。
- 实施由 sonnet 子 agent 在 `.worktrees/` 下的分支完成（主机建 worktree），监督会话审查与验收；子 agent 不 push、不发版、不改 tracker 以外的仓库外文件。
- 主机 job 只用于 Windows 测试、ptye2e、acpprobe、gofer 端到端，均只写 WP `tmp/`。
- `scripts/acpprobe` 读本机已有的 `config.yaml` 与 `.env`（不复制、不打印），本计划不新增或改变 Secret、凭据的处理，不触发真实 Secret 动作 Gate。

- `host_or_non_offline_action=REQUIRED`

## 输入与批准证据

- 设计 0.4：`docs/design/2026-12-12-session-host-core-design.md`（提交 e0ae3ca3），三轮两轴评审，第 3 轮两轴 PASS；ledger `docs/review/2026-12-12-session-host-core/review-ledger.json`（status PASS，含第 3 轮续评批准）。
- 设计批准：用户 2026-12-12 原话“批准按设计 0.4 编写宿主核心抽取的实施计划”；Q1–Q3 用户原话“Q1–Q3 都按推荐”。
- 事实盘点：`docs/research/2026-12-12-host-responsibility-inventory.md`（基于 `cd0c0431`）。
- 调研：`docs/research/2026-12-12-agent-host-architecture-survey.md`。
- 跟踪：issue `suga-5ih1`。
- 计划批准：用户 2026-12-12 原话“批准 0.3：同时接受这次未复核的纠正修订”；批准对象 Draft 0.3（candidate commit 20216d66）。第 2 轮两轴 PASS，0.3 为未复核的纠正修订，用户点名接受。

## Capability Discovery

### Capability decisions

| capability_id | required_capability | searched_candidates | direct_reuse | thin_adapter_or_owner_extension | decision | proven_gap | duplication_and_lifecycle_risk |
|---|---|---|---|---|---|---|---|
| CAP-01 | 无终端的宿主核心（输入合流、投递、回合编排、登记、退出） | `internal/chat`（现有实现）、`pkg/sugasdk`（SDK 宿主）、`internal/acpserver` | 否：chat 实现与终端对象共锁；sugasdk 无投递/登记；ACP 无合流 | 从 chat 迁出到新包 `internal/host` | MINIMAL_NEW_MODULE | chat 的宿主逻辑与 `chatInputSource`、`Renderer` 共用状态，ACP/web 无法复用（设计“背景与目标”） | 迁移而非复制：chat 中对应代码随迁移删除，不留两份 |
| CAP-02 | 审批问题结构化 | `pkg/agentcore/tools.Question`、`pkg/chatui/approval.go` | 部分：结构与解析已在 | 原位扩展 `tools.Question` 字段 | OWNER_EXTENSION | 无类别/选项/id，非终端前端无法作答 | 只加字段，解析留在原出处 |
| CAP-03 | 一个进程多个登记 | `internal/personal/process` | 否：按 pid 唯一 | 原位扩展（槽） | OWNER_EXTENSION | 一个 pid 一个会话（14 处） | 槽 0 保持旧文件名 |
| CAP-04 | 进程内会话锁持有凭据 | `personal.Runner.heldLocks` | 否：按 Runner 实例 | 原位扩展（进程级持有表） | OWNER_EXTENSION | ACP 每回合新 Runner 自锁 | `HoldSessionLock` 改为基于持有表，不留两套 |

### New module candidates

| candidate_id | capability_id | proposed_module | searched_candidates | direct_reuse_gap | thin_adapter_or_owner_extension_gap | proven_gap | unique_owner_and_lifecycle | deletion_or_merge_handling |
|---|---|---|---|---|---|---|---|---|
| NM-01 | CAP-01 | `internal/host` | `internal/chat`、`pkg/sugasdk`、`internal/acpserver` | chat 实现绑定终端状态；sugasdk 是公开 API 不能承载 internal 依赖；acpserver 是前端 | 在 chat 内加接口无法让 acpserver 复用（两个前端互不 import 是设计守卫） | 设计 D1/D2，用户批准 | 唯一 owner：suga；生命周期随 suga；本计划内 chat 对应代码迁出并删除 | 若中止，按波次 revert；不保留 chat 中的副本 |

### Rejected new tools

| rejected_candidate | capability_id | deletion_test_and_reason |
|---|---|---|
| 共用 socket 按 session_id 路由（web 0.6 D10） | CAP-03 | 删除后无功能损失：每槽独立 socket 已满足，路由方案要改 ping 语义（设计 D5） |
| ACP 每会话长期 runtime | CAP-04 | 删除后无功能损失：持有凭据已解决自锁，长期 runtime 会改变 ACP 按回合切模型（设计 D8） |

## 前置检查与 fail-closed 条件

workspace baseline（2026-12-12）：

- Git root：`inhere-tools/suga`；branch `main`；HEAD `3ca87b03`（计划编写时）；`git status --short` 仅 ` M .gofer/tracker/issues.jsonl`（本会话的 tracker 评论，随下一次提交带上）；无 untracked。
- 本地领先 origin 的提交：设计、评审、调研、计划文档（未推送），不影响实施。
- 依赖：Go 1.25（容器）/主机 Go；`github.com/coder/acp-go-sdk v0.20.0`（`ResumeSession`、`CloseSession` 已由 `internal/acpserver/session_list.go` 实现）；`gopty/ptytest`；无新增依赖。
- expected paths/symbols：见各任务“文件”；它们是 planning evidence，实施发现按 implementation-discovery 四类处理。

统一约定（所有任务的“验证”都按此执行）：

- 运行目录：Git root `inhere-tools/suga`（容器内即 `<WP>/inhere-tools/suga` 对应的 worktree 目录）。
- 环境：`TMPDIR=/tmp/sgotmp GOWORK=off`；不 export `GIT_DIR`/`GIT_WORK_TREE`；不 `git stash`。
- ptye2e：`go test -tags ptye2e ./test/ptye2e/ -run '<正则>' -timeout 30m`；“全量 ptye2e”指不带 `-run`、`-timeout 60m`；Windows 主机用 gofer exec job 跑同一命令。
- 纯移动判定（T01–T04）：`git diff --color-moved=plain --color-moved-ws=allow-indentation-change` 中未着色为 moved 的增删只允许 package/import 头；另把拆分前文件与拆分后全部文件的非空行各自排序后 `diff`，差异只允许 package/import 头；改动前后 `go doc -all <pkg>` 输出相同。
- 包级测试：纯移动与跨文件迁移任务用包级测试（改动面是整个包）；其余任务以列出的 focused 用例为准，包级与全量放在波次 Gate。
- 基线回放：characterization 用例先在该任务的基线提交上运行：`git archive <基线> | tar -x -C <WP>/tmp/suga-host-base-<任务>`，拷入新用例后 focused 运行通过，再在改动后运行通过。基线不可回放的用例列入进度并给替代证据。

每个任务开始前：

1. 在主机建 worktree：`git worktree add .worktrees/host-<任务> -b host/<任务> <上一个任务的合并提交>`（gofer exec job，容器里不 add/prune）。
2. 子 agent 只在该 worktree 内改动。
3. 合并由监督会话在主机做（`host-merge.ps1`），确认 `merge_rc=0`、`is_ancestor=0` 后再清理 worktree。

fail-closed：

- 任一 characterization 用例在基线上不通过：停，修用例，不改实现。
- 任一纯移动任务出现非移动 diff 或导出符号变化：退回。
- ptye2e 任一平台失败且重跑一次仍失败：停在该任务。
- 出现设计未覆盖的用户可见变化：`Semantic Amendment`，停并回到计划评审。

## 波次与依赖

| 波次 | 设计步 | 任务 | 发版 |
|---|---|---|---|
| A | S1 前置拆分、S2 切断 wiring → chat、S3 审批结构化、S4 登记多槽 | T01–T10 | v0.67.0（需授权） |
| B | S5 宿主核心与 chat 前端 | T11–T18 | v0.68.0（需授权） |
| C | S6 ACP 接入、S7 run 接入 | T19–T24 | v0.69.0（需授权） |

依赖：任务按编号串行（每个任务基于上一个任务的合并结果）；T01–T04 之间无代码依赖，可并行派发但按编号合并。波次 B 依赖波次 A 发版完成（或用户批准不发版直接继续）；波次 C 依赖波次 B。

波次 B 的中间态约定：T13–T16 每步结束时 chat 仍由 `chat.Run` 驱动、屏幕输出不变；host 组件逐步接入 chat，T17 才切换主循环。T12–T16 每步跑容器全量 ptye2e（含 T11 用例）；T17 与波次 Gate 另在 Windows 主机跑全量 ptye2e（含 T11 用例）。

## 任务

### T01 拆分 chat_input.go（纯移动）

- 文件: `internal/chat/chat_input.go`（923 行）→ 新增 `internal/chat/chat_input_delivery_api.go`（`Deliver`、`DeliverWait`、`DeliverImages`、`DeliverMessage`、`deliveryLine`、`sessionDeliveryLine`、`deliveryLineFor`、`safeSender`）与 `internal/chat/chat_input_raw.go`（`enterRaw`、`enterRawLocked`、`leaveRaw`、`leaveRawLocked`、`outputProcessingForRawLocked`、`setBracketedPasteLocked`、`setWin32InputLocked`、`win32InputModeWanted`、`SetWin32InputMode`、`PauseWin32Input`、`ResumeWin32Input`、`win32Records`、`chatTerminalIO`、`lockedWriter`）。
- 动作: 只移动函数与类型，不改签名、注释与逻辑。
- 验证: 纯移动判定；`go test ./internal/chat/`。
- 完成标准: `chat_input.go` ≤700 行，新文件各 ≤400 行；`go vet ./internal/chat/` 通过。
- 依赖: 无。

### T02 拆分 process.go（纯移动）

- 文件: `internal/personal/process/process.go`（990 行）→ 新增 `process_paths.go`（`preferredSocketPath`、`socketHash`、`fallbackSocketPath`、`sessionSocketPath`、`trustedSocketPaths`、`trustedSocket`、`SecureDir`）与 `process_client.go`（`readFileWith`、`List`、`ScanDir`、`scanDirWith`、`Send`、`Status`、`processAlive`、`recordAlive`、`probeRecordSocket`、`probeOnce`、`Resolve`、`ResolveScan`）。
- 动作: 只移动。
- 验证: 纯移动判定；`go test ./internal/personal/process/`。
- 完成标准: `process.go` ≤700 行。
- 依赖: 无。

### T03 拆分 runtime.go（纯移动）

- 文件: `internal/wiring/runtime.go`（997 行）→ 新增 `runtime_options.go`（`ModelOption`、`Options` 等类型声明、`OpenCLI`、`toolsAllowWrite`、`AssembleTranslator`、`assembleTranslator`）与 `runtime_helpers.go`（`bindFileReadImage`、`forgetRestoredFiles`、`mergeTaintTools`）。`Open` 留在 `runtime.go`，函数体不拆。
- 动作: 只移动。
- 验证: 纯移动判定；`go test ./internal/wiring/`。
- 完成标准: `runtime.go` ≤700 行。
- 依赖: 无。

### T04 拆分 runner.go（纯移动）

- 文件: `internal/personal/runner.go`（1000 行）→ 新增 `runner_types.go`（`New` 之前的类型、常量与 `Config`、`RunRequest`、`Event` 等声明）与 `runner_util.go`（`appendTurnInput`、`clock`、`markRunning`、`openTranscript`、`findSession`、`validateSessionID`、`validateNewSessionID`、`emit`）。`New`、`Run`、`turnHooks` 留在 `runner.go`。
- 动作: 只移动。之后的任务引用 Runner 代码一律用函数名，不用行号。
- 验证: 纯移动判定；`go test ./internal/personal/`。
- 完成标准: `runner.go` ≤450 行。
- 依赖: 无。

### T05 S2：切断 wiring → chat，加分层守卫

- 文件: `pkg/agentcore/tools/asker.go`、`asker_test.go`；`internal/chat/ask.go`；`internal/chat/approval_reply.go`（删除）；`internal/wiring/chat_approver.go`、`chat_approver_ask.go`、`origin_guard.go` 及 `chat_approver_worker_test.go`、`worker_judge_test.go`；新增 `internal/wiring/layering_test.go`（若已有则扩充）。
- 动作:
  1. 照原样迁移：`tools.ErrAskCancelled = fmt.Errorf("确认被取消: %w", context.Canceled)`（与 `internal/chat/ask.go` 现有定义逐字相同，注释一并迁移）；删除 chat 中的定义，chat、wiring 与测试全部改用 `tools.ErrAskCancelled`，不留别名。
  2. wiring 中回答解析与 `ApprovalPromptWithTranslator` 的引用改为直接 import `pkg/chatui`；删除 `internal/chat/approval_reply.go` 的转发并修正 chat 内引用。
  3. 守卫测试：`go list -deps` 断言 `internal/wiring`、`internal/acpserver`、`pkg/sugasdk` 的传递依赖不含 `internal/chat`；`internal/chat` 与 `internal/acpserver` 互不 import。写法照 `internal/decide/layering_test.go`。
- 验证:
  - characterization（基线回放，基线为 T04 合并提交）：`errors.Is(ErrAskCancelled, context.Canceled)` 为真、`ErrAskCancelled.Error()` 为“确认被取消: context canceled”；基线上用 `chat.ErrAskCancelled`，改动后用 `tools.ErrAskCancelled`。
  - `go test ./pkg/agentcore/tools/ ./internal/wiring/ ./internal/chat/`；ptye2e `-run 'TestChatApproval|TestChatInterrupt|TestChatToolCtrlC'`（审批中 Ctrl-C 回合记为取消）。
  - 反向验证：去掉 `%w` 包装，characterization 用例失败；wiring 临时加回 `import _ ".../internal/chat"`，守卫失败。
- 完成标准: `go list -deps ./pkg/sugasdk | grep internal/chat` 为空；`ModelLabel`、`FormatElapsed` 不动。
- 依赖: T01–T04。

### T06 S3a：`tools.Question` 加字段与类型

- 文件: `pkg/agentcore/tools/asker.go`、`asker_test.go`。
- 动作: 按设计 S3 代码块新增 `QuestionKind`（7 个常量）、`OptionCategory`（5 个常量）、`Option{Reply, Label, Category, Default}`，`Question` 增加 `ID`、`CallID`、`Kind`、`Options`；原字段不变。只用标准库。
- 验证: `go test ./pkg/agentcore/...`（含 agentcore 分层守卫）。
- 完成标准: 现有 Question 构造点无需修改即可编译。
- 依赖: T05。

### T07 S3b：12 类提问出处填写 Kind、CallID、Options

- 文件: `internal/wiring/chat_approver.go`（`:485` 目录外访问、`:553` 写审批）、`chat_approver_ask.go`（`:110` 规则落盘追问、`:446` `workerQuestion`）、`danger_guard.go`（`:93`）、`trash_guard.go`（`:73` 主链、`:102` worker）、`origin_guard.go`（`:276`）、`memory_runtime.go`（`:305`）及对应 `_test.go`；12 类与回答语法以 inventory“审批”一节为准。
- 动作:
  1. 每个出处按本次调用生成 `Kind`、`CallID`（有工具调用时）与 `Options`：不安全命令的写审批不含 `allow_always`；只读会话的目录外访问只含 `r` 与拒绝；危险删除只含 `yes`（allow_once）与拒绝；规则落盘追问含 `u`、`p`（`choice`）与默认项（`Reply` 为空串、`Default=true`）。
  2. `workerQuestion` 增加 `kind QuestionKind, options []Option` 参数，worker 的五层（origin、danger、outside、trash、policy）各自传入。
  3. 主链写审批补带 `Args`。
  4. 解析函数不变；终端 Asker 不读 `Options`；undo/rewind/undo worker 确认不改。
- 验证:
  - 每个出处（含 worker 五层）一个单测：断言 `Kind`、`Options` 随调用变化，且每个 `Option.Reply` 经该出处原解析函数得到与 `Category` 一致的结果。
  - 终端等价：ptye2e `-run 'TestChatApproval|TestChatDanger|TestChatTrashLimit|TestChatOriginJudge|TestChatOriginRemember|TestChatMemory|TestChatRules|TestChatWorker|TestChatAddDir'`（基线已有用例，覆盖终端提示文字）。
  - 反向验证：去掉不安全命令的 `allow_always` 过滤，对应单测失败。
- 完成标准: 12 类均有 `Kind`；上述 ptye2e 通过。
- 依赖: T06。

### T08 S4a：进程登记多槽

- 文件: `internal/personal/process/process.go`、`process_paths.go`、`process_client.go`；新增 `slots.go`、`slots_test.go`。
- 动作:
  1. 槽命名：槽 0 为 `<pid>.json`/`<pid>.sock`/`<hash>-<pid>.sock`；槽 n≥1 为 `<pid>.<n>.json`/`<pid>.<n>.sock`/`<hash>-<pid>.<n>.sock`；临时文件 `<pid>[.<n>].json.tmp`。
  2. `Record` 加 `Slot int \`json:"slot,omitempty"\``；新增 `StartWith(root string, opts StartOptions) (*Server, error)`，`StartOptions{SessionID, Name, Cwd, Kind, Slot, Features, Deliver...}`；原 `Start*` 函数签名不变，内部传 `Kind="chat"`、槽 0。
  3. 进程内 `sync.Mutex` 保护的槽表：`AllocSlot() int` 取最小空闲槽号，`Close` 归还。
  4. `Start` 只删本槽 socket；`Close` 只删本槽记录与 socket。
  5. 扫描接受两种文件名，并校验文件名中的槽号等于 `record.Slot`（不等视为不可信记录跳过）；`trustedSocket(socket, root, pid, slot)`；判死只删本记录自己的 socket 与记录，删除失败写 Warn 日志（GR109）。
- 验证:
  - `go test ./internal/personal/process/`；新增用例：同进程两槽登记/扫描/ping/deliver、Close 只删本槽、临时文件按槽、PID 复用（ProcStart 不同的旧 `<pid>.json` 与新进程 `<pid>.1.json` 并存，只清旧的）、文件名槽号与记录不符时跳过、老格式记录照常识别、判死删除失败写 Warn（注入失败的删除函数，断言日志）。
  - 反向验证：Close 改为删 pid 全部文件，“Close 只删本槽”失败。
  - 全量 ptye2e（容器）。
- 完成标准: chat 仍只用槽 0，文件名不变。
- 依赖: T07。

### T09 S4b：按托管会话识别自己

- 文件: `internal/personal/process/takeover.go`（`FindLive`、`WaitGone`）、`shortname.go`（`TakenNames`）；新增 `internal/personal/hosted.go`（`WithHostedSession(ctx, id) context.Context`、`HostedSessionFrom(ctx) (string, bool)`）；`internal/wiring/session_message.go`（`Peers`、`senderOf`、禁止发给自己）；`internal/wiring/subagent.go`；`internal/chat/chat_turn.go`。
- 动作:
  1. `FindLive`、`WaitGone` 的排除条件由 `selfPID` 改为 `(pid, slot)`；同进程其他槽的同会话记录视为冲突。
  2. `TakenNames` 只排除本槽。
  3. `Peers` 排除当前托管会话，`senderOf` 按托管会话在本进程找槽，禁止发给自己按托管会话判断。
  4. `subagent.go` 调用 `personal.RunChild` 前：ctx 已有托管会话 id 则沿用；否则沿 `ParentSession` 链在会话存储中向上找到根会话，写入 ctx。`pkg/agentcore` 不改。
  5. chat 每个回合 ctx 写入当前会话 id。
- 验证:
  - characterization（基线回放，基线为 T08 合并提交）：单槽下 `FindLive` 排除自己、`TakenNames` 排除自己、`Peers` 不含自己、发给自己被拒的现有行为用例。
  - 新用例：`TakenNames` 只排除本槽；`Peers`/`senderOf` 按托管会话（前台子 agent 与后台子 agent：以 `context.Background()` 启动的子 agent 仍识别其托管会话）。
  - `go test ./internal/personal/... ./internal/wiring/`；ptye2e `-run 'TestChatSessionMessage|TestChatShortName|TestChatResumeLive|TestChatAgent|TestChatHeldSessionMessageStoredInjected'`。
  - 反向验证：`subagent.go` 不补写时后台子 agent 用例失败。
- 完成标准: 单槽行为与基线一致。
- 依赖: T08。

### T10 波次 A Gate

- 文件: `CHANGELOG.md`（Unreleased：内部重构、`tools.Question` 新字段、登记 `slot` 字段）。
- 动作: 合并 T01–T09 后在 main 上运行全量检查；整理 CHANGELOG。
- 验证: 容器 `go test -race ./...`；`gofer wf run --template suga-verify -p my-tools-dev --var commit=<sha>`（linux-ci-sim、race、fmt-vet-staticcheck、windows、smoke-chat）；主机 Windows 全量 ptye2e。
- 完成标准: 全部通过；改动的 Go 文件 `wc -l` ≤1000。发版 v0.67.0 需用户授权后按 `suag-release-flow` 执行。
- 依赖: T09。

### T11 S5 前置：characterization 与基线回放

- 文件: 新增 `test/ptye2e/chat_host_char_test.go`（ptye2e）与 `internal/personal/hold_char_test.go`（单测）。用例只经基线已有入口（`suga chat` 二进制、`personal.Runner` 导出方法）调用。
- 动作: 新增用例：
  1. 后台任务结束唤醒空闲 chat 开新回合；
  2. 续开被占用会话被拒绝的文案，`--takeover` 后旧进程打印被接管并退出；续开时 `session id:` 行、上下文通知、SetupSession 输出先于续开检查的顺序；
  3. 退出序列输出顺序（下方清单）；
  4. 续开时会话被标为交互使用（会话元数据可见）；
  5. Stop 等待中按任意键打断，`lostReply` 并入下一回合；
  6. 回合中键盘插话未被接受时文字放回输入行；
  7. 回合中第二次 Ctrl-C 退出：不打印 go 链停止提示，排队投递按 discarded 结算（`send --wait` 退出码 3），插话计入退出警告；
  8. 持锁期间 `:compact` 与 `:undo` 在 30 秒内完成（不自锁）；`ClearContext` 在 chat 中无入口，改由单测覆盖：持有会话锁的 Runner 调 `ClearContext` 不自锁。
- 退出序列 defer 清单（`chat.go`，LIFO 执行顺序）：`render.endThinking` → 退出警告（丢弃投递、held 会话消息、follow-up、插话丢弃、`!!` 结果、hook 回复未送达）与 SessionEnd hook → `opts.Asker.Bind(nil)` → `idle.Close` → `title.Restore` → `inputSource.Close` → `releaseClaim` → `processServer.Close` 与 `releaseSessionLock` → `stats.print` → `cancelRun`。
- 验证: 基线回放（基线为 T10 合并提交），Linux 容器与 Windows 主机均通过；改动后按波次 B 中间态约定的平台运行（T12–T16 容器，T17 两平台）。
- 完成标准: 8 组用例在基线两平台通过并提交。
- 依赖: T10。

### T12 S5：会话锁持有表与四处取锁点

- 文件: 新增 `internal/personal/hold.go`、`hold_test.go`；修改 `gate.go`（`HoldSessionLock`）、`runner.go`（`Run` 取锁处）、`compact.go`（`breakSegment`）、`segment_clear.go`（`ClearContext` 取锁处）、`undo.go`（`UndoCore.HeldLock` 改签名为 `func(ctx context.Context, sessionID string) bool`，调用点 `:219`、`:245` 传 ctx）、`undo_runner.go`（`heldLockForUndo`）。
- 动作:
  1. `AcquireHold(root, sessionID string) (HoldToken, func() error, error)`：取 OS 会话锁并登记到进程级表（`sync.Mutex` + map，键为 `(root, sessionID)`，不同临时 root 的并行单测互不影响）；同进程重复持有返回 `ErrSessionHeldInProcess`。现有三处写死的 30 秒取锁等待统一为包级变量 `sessionLockWait`，测试可注入短值。
  2. `WithHold(ctx, token) context.Context`；`HeldIn(ctx, sessionID) bool`：ctx 凭据是本进程对该会话的有效持有。
  3. 过渡期：`HoldSessionLock` 改为调用 `AcquireHold`，把 token 存入 Runner 的 `holdTokens` 映射（取代 `heldLocks`，不再另存 `*SessionLock`）；四处取锁点的判断统一为 `HeldIn(ctx, id) || r.ownsHold(id)`，`ownsHold` 只认本 Runner 存的 token。
- 验证:
  - 新用例：凭据放行、无凭据被挡（可注入短超时）、同进程重复持有失败、另一个 Runner 仅凭 ctx 凭据不自锁（`Run`、`breakSegment`、`ClearContext`、undo 各一）。
  - T11 第 8 组与单测；全量 ptye2e（容器）。
  - 反向验证：去掉 `compact.go` 的 `HeldIn` 判断，“另一个 Runner 仅凭 ctx 凭据压缩”用例失败（该用例的 Runner 不持有 token，`ownsHold` 为假）。
- 完成标准: chat 行为不变。
- 依赖: T11。

### T13 S5：`internal/host` 类型、守卫、`MessageID` 与 chat 前端适配

- 文件: 新增 `internal/host/frontend.go`（`Frontend` 接口、`Event`、`Notice`、`NoticeKind`、`State`、`Phase`、`SubmitResult`、`Disposition`、`Input`、`InputSource`）、`internal/host/layering_test.go`；新增 `internal/chat/frontend.go`（`termFrontend` 实现 `host.Frontend`，内部调用现有 `Renderer`、标题、通知器）、`internal/chat/render_notice.go`（Notice → 原文案）；修改 `internal/personal/runner_types.go`、`runner.go`（`Event.MessageID`）。
- 动作:
  1. 按设计“托管会话与前端接口”定义类型；`Notice{Kind, Args map[string]any}`，Kind：`delivery_arrived`、`steer_returned`、`hook_notice`、`idle_status`、`task_finished`、`compaction`、`taken_over`、`register_failed`、`exit_warning`（`Args["what"]` 区分六类退出警告）；文字不在 host 生成。
  2. `Input{Text, Images, Mode(follow_up|steer), Source(keyboard|send|task|followup|stop_hook), Injected, Hops, Deliveries}`；`InputSource` 接口：`Lines() <-chan Input`、`Activity() <-chan struct{}`、`Errors() <-chan error`（键盘读错误：提示符处 Ctrl-C 为 `ErrInterrupt`、输入结束为 `io.EOF`，由前端决定退出）、`AckActivity()`、`CompleteLine()`（host 处理完一次活动或一行后回调，对应 chat 现有 `AckActivity`/`CompleteLine` 的调用时机）。前端把键盘事件转换成 host 类型，host 不 import chat。
  3. `State` 只含 chat 读取的字段：Phase、Waiting{ID, CallID}、Queue{Steer, FollowUp, Held}、Tasks{Running}、Session{ID, Model, Mode}。
  4. `personal.Event` 加 `MessageID`，Runner 对 `text_delta`、`reasoning_delta`、`message_stop` 填 `<turnID>-<模型调用序号>`；`sugasdk.convertEvent` 不转发。
  5. `render_notice.go` 的每个 Notice 格式化输出与 chat 现有输出逐字一致（文案从现有调用处搬来，原调用处改为构造 Notice 再经 `termFrontend.Notice` 输出，屏幕不变）。
  6. 守卫：`internal/host` 不 import `internal/chat`、`internal/acpserver`、`internal/cli`、`internal/wiring`、`pkg/chatui/lineedit`、`pkg/chatui/lineedit/pump`、`pkg/chatui/termtext`、`internal/clipboardimage`；传递依赖不含 `internal/chat`。
- 验证: `go test ./internal/host/ ./internal/chat/ ./internal/personal/`；`render_notice` 单测逐类断言文案；`MessageID` 用例：同一次模型调用的各 chunk 相同、下一次调用换新值；全量 ptye2e（容器）；反向验证：host 临时 import termtext，守卫失败。
- 完成标准: chat 屏幕输出不变（T11 全部通过）。
- 依赖: T12。

### T14 S5：Inbox（输入合流与投递状态机）迁入 host

- 文件: 新增 `internal/host/inbox.go`、`internal/host/delivery.go`、`inbox_test.go`；修改 `internal/chat/chat_input.go`、`chat_input_delivery.go`、`chat_input_delivery_api.go`、`chat_delivery.go`、`delivery_images.go`（投递图片的接收与校验迁入 `host/delivery.go`）、`chat.go`（`nextChatInput`、`processChatInputEvent`）。
- 动作:
  1. `chatInputSource` 中的 `deliveries`、`deliveryStates`、`deliverySeen`、`deliveryWaiters`、`taskWake`、`taskNotice`、`taskPending` 及其方法迁入 `host.Inbox`（自己的锁）；`busy` 由 Inbox 持有；键盘、历史、行编辑留在 chat。
  2. `Inbox.Next(ctx, src InputSource, stop StopWait) (Input, error)`：沿用 `nextChatInput` 两段 select 语义（第一段在已就绪的人输入、投递、唤醒间按 Go select 选择，第二段阻塞）；Stop 等待以 `StopWait` 接口传入（`Done() <-chan string`、`Interrupt() string`），`src.Activity()` 触发 `Interrupt`；终端调用（提示符、状态行）由 chat 在调用前后自己做。投递合并上限 10 条；注入文本不当命令。
  3. `Inbox.BeginExit()`：之后 `Next` 不再返回投递与唤醒；`DiscardQueued()` 按 discarded 结算。本任务 chat 尚不调用 `BeginExit`（T16 接入）。
- 验证: Inbox 单测（假 InputSource）：合流、去重、回执、held 与释放、hops 合并取最大值、Activity 打断 Stop、键盘错误经 `Errors()` 返回、投递图片校验、BeginExit 后不再返回投递（反向验证只针对该单测：去掉 BeginExit 检查即失败）；全量 ptye2e（容器），其中 `TestChatPipeEOFExitsWithWaitingStopHook`、`TestChatInterrupt`、`TestChatSendImage`、`TestChatPipeStdinStaysOpenDuringStopWait` 为必过项；T11 第 1、5 组。
- 完成标准: chat 行为不变。
- 依赖: T13。

### T15 S5：Session 打开、登记、续开检查、后台服务、退出序列

- 文件: 新增 `internal/host/session.go`（`Open`、`Close`）、`open_options.go`、`register.go`（自 `session_name.go`、`session_claim.go` 与 `session_message.go` 接收侧）、`hooks.go`（自 `chat_hooks*.go`、`stop_background.go`）、`idle.go`（自 `chat_idle.go`）、`tasks.go`、`guard.go`；对应 chat 文件删减，`chat.Run` 改为调用 `host.Open` 与 `Session.Close`（主循环与回合仍在 chat）。
- 动作:
  1. `host.Open(ctx, OpenOptions) (*Session, error)`，选项：

     | 字段 | 类型 | 含义 |
     |---|---|---|
     | `Runner` | `*personal.Runner` | 会话级操作（打开、查找、标题、claim、交互打标）用的 Runner |
     | `TurnRunner` | `func(ctx) (*personal.Runner, func() error, error)` | 每回合取 Runner 的工厂；nil 时每回合用 `Runner`（chat、run）；ACP 传按回合开 runtime 的工厂 |
     | `Origin` | `string` | `personal.OriginChat`/`OriginRun`/`OriginACP` |
     | `Mode` | `OpenMode` | `OpenNew`（新建）、`OpenResume`（会话必须存在，chat `--resume`）、`OpenSessionID`（有则续开、无则以该 id 新建，chat `--session-id` 与 run）、`OpenFrom`（handoff） |
     | `SessionID`、`From` | `string` | 目标会话 / handoff 源 |
     | `NewTitle` | `string` | 新会话标题，显式值：chat 传现有的 "New chat" 文案，run 传 prompt 前缀，ACP 传空 |
     | `BeforeClaim` | `func(OpenInfo) error` | 会话确定后、续开检查之前回调（chat 在此输出 `session id:` 行、上下文通知并执行 SetupSession，保持现有顺序）；nil 跳过 |
     | `Kind` | `string` | 登记 Kind：`chat`/`acp` |
     | `Register`、`HoldLock`、`Claim` | `bool` | 登记槽 / `AcquireHold` / 续开唯一性检查 |
     | `Takeover`、`Interactive` | `bool` | 接管占用者 / 续开时交互打标 |
     | `Hooks` | 现有 hooks 运行器类型 | nil 不执行 |
     | `Tasks` | `*tasks.Manager` | nil 不唤醒 |
     | `Idle` | `IdleOptions` | 零值不做空闲整理 |
     | `Frontend` | `Frontend` | 当前前端 |

     返回的 `*Session` 提供 `ID()`、`Existed() bool`（会话在打开前已存在，供 run `--clear-ctx`）、`Context() context.Context`（带 `WithHold` 与 `WithHostedSession` 的会话 ctx）。错误：`ErrSessionLive`（包装 `process.LiveSessionError`，文案由前端格式化，与 chat 现有拒绝一致）、`ErrSessionHeldInProcess`、`ErrTakenOver`。
  2. `Session.Close(reason)`（本任务只处理空闲时退出）：按 T11 清单的 LIFO 顺序迁移，每条警告发 `Notice{exit_warning}`，由 T13 的 `render_notice` 输出原文案。前端状态与动作经 `ExitHooks` 接口（`Frontend` 可选实现）取得：`ExitCounts() (followUps, steersDropped int, localPending bool)` 提供三类 chat 状态；`ExitStep(step)` 在清单对应位置被调用，step 为 `unbind_asker`、`restore_title`、`close_input`，保持原顺序。
  2a. T15 期间回合仍在 chat：投递的 send steer 经临时接口 `TurnSteerer{Steer(personal.Steer) (bool, error)}` 交给 chat 持有的当前回合（chat 实现），T16 由 `host.Turn` 实现后删除该临时接口。
  3. takeover 回调经 Session 互斥锁串行化：取消回合 ctx、标记 closing，发 `Notice{taken_over, By}`。
  4. `Session.Guard(cmd)`：回合中禁止 undo/rewind/fork/bg。
  5. GR109：Close 释放槽或锁失败写 Warn；交互打标失败照旧以 warning 输出（Notice）。
- 验证: host 单测（假 Frontend、假模型）：被接管只结束该会话、空闲 Close 顺序、空闲整理、任务唤醒、释放失败 Warn 断言、交互打标失败 Notice；全量 ptye2e（容器）；T11 第 2、3、4 组；反向验证：Close 顺序调换两步，T11 第 3 组失败。
- 完成标准: 新文件各 ≤1000 行；chat 行为不变。
- 依赖: T14。

### T16 S5：回合编排、插话、回合中退出、turn_input/turn_end

- 文件: 新增 `internal/host/turn.go`、`internal/host/steer.go`；修改 `internal/chat/chat_turn.go`、`steering.go`、`steer_send.go`、`chat.go`。
- 动作:
  1. `runOneTurn` 的非渲染逻辑迁入 `host.Turn`；`render.*`、`source.SetBusy`、`title.Set`、notifier 改为 Frontend 回调或 `State` 推送；回合用 `OpenOptions.TurnRunner` 取 Runner，回合 ctx 由 `Session.Context()` 派生。
  2. `Submit(Input) SubmitResult`：回合中 steer 调当前回合 Runner 的 `Steer`，同步返回 `Accepted`；未接受时 `Disposition=returned` 附原文；空闲 follow_up 返回 `started`；exiting 期间一律不接受。
  3. 回合中 `Close`：`Inbox.BeginExit()` → 标记 exiting → 取消回合，然后立即返回（不等待退出完成，避免与回合收尾中等待输入消费者的 `turnInput.end()` 互等）；回合收尾（Stop 判定、投递结算）结束后由会话 goroutine 执行退出序列，前端经 `Session.Done() <-chan struct{}` 得知退出完成；已插入回合的 send steer 按 discarded 结算；收尾按“退出”处理（对应现在的 `turnEnd.exited`）。chat 的退出键与回合中第二次 Ctrl-C 改为调用 `Close`。
  4. 合流后发 `turn_input`；`Run` 返回后无论成败发 `turn_end{Status, ErrorKind, Summary}`。
  5. `Activity()` 打断 Stop 等待，不刷新空闲计时。
- 验证: host 单测：插话同步结果与两类退回、`turn_end` 在出错与取消路径都发出、`turn_input` 内容、回合中 Close 不再取新输入且 send steer 按 discarded 结算、从按键 goroutine 调用 `Close` 在回合收尾等待输入消费者时不阻塞（带超时断言）；全量 ptye2e（容器）；T11 第 5、6、7 组。反向验证：出错路径不发 `turn_end`，对应单测失败；回合中 Close 不调 `BeginExit`，T11 第 7 组失败。
- 完成标准: chat 行为不变。
- 依赖: T15。

### T17 S5：chat 主循环切换、拆分 chat.go、删除 Runner 自持 token

- 文件: `internal/chat/chat.go`、新增 `internal/chat/chat_loop.go`；`internal/chat/chat_idle.go` 残留、`chat_commands.go`（命令执行用 `Session.Context()`）；`internal/personal/runner.go`、`gate.go`、`undo_runner.go`（删除 `holdTokens` 与 `ownsHold`）。
- 动作:
  1. `chat.Run` 改为：组装终端对象 → `host.Open` → 主循环（`Inbox.Next` → 命令解析或 `Submit`；回合中 Ctrl-C → `Cancel`；退出键/第二次 Ctrl-C → `Close`）。
  2. 命令解析与执行留在 chat（含 undo/rewind 的终端确认），执行前调 `Session.Guard`，执行时用 `Session.Context()`。
  3. `chat.go` 拆为 `chat.go`（Run 与装配）与 `chat_loop.go`，各 ≤600 行。
  4. 删除 Runner 自持 token：四处取锁点只认 `HeldIn(ctx, id)`。所有经过取锁点的 chat 调用必须带 `Session.Context()`：回合、空闲整理（`host/idle.go`）、`:compact`、`:undo`/`:rewind`、后台 Stop 续跑、会话标题更新。
- 验证: `go test ./internal/chat/ ./internal/host/ ./internal/personal/`；容器全量 ptye2e；主机 Windows 全量 ptye2e；T11 全部 8 组两平台。
- 完成标准: `go list -f '{{join .Imports "\n"}}' ./internal/chat | grep -E 'internal/personal/process$'` 为空（登记与投递只在 host）；`grep -n 'holdTokens\|heldLocks' internal/personal/*.go` 为空；全量 ptye2e 两平台通过。
- 依赖: T16。

### T18 波次 B Gate

- 文件: `CHANGELOG.md`。
- 动作: 同 T10。
- 验证: 同 T10，另加 T11 在 main 上两平台通过。
- 完成标准: 全部通过；发版 v0.68.0 需用户授权。
- 依赖: T17。

### T19 S6：ACP 生命周期接入 host.Open

- 文件: `internal/acpserver/server.go`（`NewSession`、`LoadSession`、`Prompt`）、`session_list.go`（已有的 `ResumeSession`、`CloseSession`）、`session_state.go`、`usage_test.go`、`server_test.go`；`internal/cli/acp.go`（`TurnRunner` 工厂）。
- 动作:
  1. `NewSession`/`LoadSession`/`ResumeSession` → `host.Open(Origin=OriginACP, Kind="acp", Register=true, HoldLock=true, Claim=true, Interactive=false, Hooks=nil, TurnRunner=按回合开 runtime 的工厂)`；load 先 Open 成功再回放，冲突时不回放；`CloseSession` 与连接断开 → `Session.Close`。打开会话时用于读取元数据的 runtime 用完即关（现状），回合用 `TurnRunner`。
  2. 同一连接对已打开会话再次 load/resume 返回同一托管会话；同进程另一连接或其他进程打开同一会话返回 ACP 错误（文案与 chat 拒绝一致）；改写 `usage_test` 中“第二个连接打开同一会话”用例（先关闭前一个）。
  3. 空闲时接受 takeover：结束托管会话、释放锁与登记，之后的 Prompt 返回“会话已被 pid N 接管”；回合中拒绝。
  4. 登记失败：会话照常打开（不可投递），发 `Notice{register_failed}` 并写 Warn（GR109）。
- 验证: 新用例：Open 持锁与登记（临时 SUGA_HOME 扫描可见 Kind=acp）、同连接重复 load、跨连接冲突、ResumeSession/CloseSession、load 冲突不回放、空闲 takeover 与回合中拒绝、登记失败 Notice 与 Warn；`go test ./internal/acpserver/ ./internal/cli/`。反向验证：ACP Open 不持锁，“同会话 `Runner.Run` 无凭据被挡”用例失败。
- 完成标准: 现有 `internal/acpserver` 用例除改写的一条外不变。
- 依赖: T18。

### T20 S6：ACP Prompt、投递与插话

- 文件: `internal/acpserver/server.go`（`Prompt`、`promptError`、`sendUsage`）、测试。
- 动作:
  1. Prompt → `Submit(follow_up)`，等 `turn_end` 返回 `PromptResponse`；回合中再来 Prompt 仍拒绝。`turn_end` 到 `PromptResponse` 的映射保持现有 stop reason（refusal、max_turn_requests、cancelled、end_turn）、取消时补发用量、`promptError` 的 `error_kind`/`reset_at`。
  2. 回合中经 socket 的 `send --steer` 进入当前回合 Runner。
  3. 空闲投递：进 Inbox，状态 queued，并入下一个 Prompt 的回合，回合结束结算回执（回执发送失败写 Warn）；关闭时排队投递按 discarded、held 按 held 结算；ACP Prompt 不释放 held；合并回合 hops 取最大值。
- 验证: 回归门槛：`TestACPPromptErrorCarriesErrorKind`、`TestPromptErrorCarriesQuotaReset`、`TestPersonalACPCancelEndsActivePrompt`、`TestPersonalACPEmitsUsagePlanAndEditDetails` 及 `compat_test.go`、`denial_test.go` 全部不改即通过；新用例：空闲投递 queued 并入下次 Prompt、`--wait` 回执、held 不释放、关闭时结算、回执失败 Warn。反向验证：空闲投递直接丢弃，对应用例失败。
- 完成标准: `go test ./internal/acpserver/` 通过。
- 依赖: T19。

### T21 S6：ACP 事件统一出口与审批选项映射

- 文件: `internal/acpserver/server.go`、`policy.go`、`rawinput.go`、新增 `internal/acpserver/frontend.go`（实现 `host.Frontend`）、`testdata/tool_call_baseline.json`、测试。
- 动作:
  1. 基线快照：在 T18 合并提交上（基线回放方式）运行新的快照用例，驱动 Agent 用假模型触发写、读、执行三类工具调用，把发给客户端的 `tool_call`/`tool_call_update` 序列写入 `testdata/tool_call_baseline.json`；改动后同一用例断言除新增 content 外逐字段相同。
  2. 主链 `tool_call`/`tool_call_update` 从权限 hook 移到 `Frontend.Event`：`tool_call` 字段（kind、title、locations、diff、rawInput）用原函数生成，状态 pending；`request_permission` 在其后；执行开始 in_progress；`tool_result` → completed/failed 并带 content（经现有脱敏与截断）。worker 路径（`worker_ask.go`）不变。
  3. `text_delta`、`reasoning_delta` 带 `messageId`；`reasoning_delta` → `agent_thought_chunk`；`turn_input` 中非 Prompt 来源 → `user_message_chunk`；Notice → 客户端声明 `session.notices` 时为 `notice`（填必填的 Title 与 Severity），否则为 `agent_thought_chunk`；`State` 不映射。
  4. `Frontend.Ask` → `RequestPermission`：按 `Option.Category` 映射为 ACP 选项，所选项的 `Reply` 交回出处；客户端取消 → `tools.ErrAskCancelled`。危险删除、回收站、外部来源守卫在 ACP 仍拒绝。
  5. 发送到断开客户端：每会话首次失败 Warn，之后计数，关闭时汇总一条 Warn。
- 验证: 快照用例；新用例：`tool_call` 先于 `request_permission`、工具结果 content、思考增量与 `messageId`（同一次模型调用相同、下一次不同）、Notice 映射、选项映射与取消（`errors.Is(err, context.Canceled)`）、断开客户端 Warn 汇总。反向验证：`tool_call` 漏掉 locations，快照用例失败。
- 完成标准: gofer 按 kind 自动批准所依赖的字段不变。
- 依赖: T20。

### T22 S7：run 的会话打开改用 host.Open

- 文件: `internal/cli/run.go`（`openRequestedSession`）、`internal/cli/run_test.go`。
- 动作: `openRequestedSession` 换为 `host.Open(Origin=OriginRun, NewTitle=<prompt 前缀>, Register=false, HoldLock=false, Claim=false)`，`--clear-ctx` 用 `Session.Existed()`；回合仍直接调 `runner.Run`；`finishBackgroundTasks`、`runSummary` 不变。
- 验证: `go test ./internal/cli/ -run 'Run'`（含经 `app.Run` 分发的 run 命令用例，GR110；无则新增一条 `suga run --clear-ctx` 的分发测试）；端到端由波次 Gate 的 suga-verify（linux-ci-sim）覆盖。
- 完成标准: run 行为不变。
- 依赖: T21。

### T23 波次 C 真实环境验证

- 文件: `internal/personal/hold_e2e_test.go`（`TestE2ESessionLockFree`，无环境变量时 skip）；证据写入 `<WP>/tmp/suga-host-c/`。
- 动作:
  1. `scripts/acpprobe/acp_probe.py` 真实模型跑一轮带工具调用，确认 `agent_thought_chunk`、工具结果 content 出现，trace 正常。
  2. gofer 主机端到端：提交常驻 ACP 会话 job `gofer job run -p my-tools-dev -a suga-acp --session ...`（不 --sync），SUGA_HOME 用临时目录（经 job 环境传入；gofer 不支持时改用真实 SUGA_HOME 与一次性新会话，并在交付说明写明）；运行中 `suga ps` 看到该会话（Kind=acp）；`suga send <会话> "..."` 返回 queued；再用 `gofer job say <job> "..."` 发下一条 Prompt，确认投递内容并入该回合（job 日志出现 `user_message_chunk`）；job 结束后 `suga ps` 不再列出，锁释放用不调模型的检查确认：`SUGA_E2E_SESSION=<id> go test ./internal/personal/ -run TestE2ESessionLockFree`（新增、仅在该环境变量存在时运行，用 `AcquireHold` 加 1 秒等待取锁后立即释放）。
  3. Windows 主机跑 `go test ./internal/acpserver/ ./internal/host/ ./internal/personal/process/`。
- 验证: 上述三项的输出文件与退出码。
- 完成标准: 三项通过；做不到真实模型时在交付说明写明 UNVERIFIED_REAL_ENV。
- 依赖: T22。

### T24 波次 C Gate 与文档

- 文件: `CHANGELOG.md`（变更：ACP 会话登记、可被投递、持锁到关闭、gc 维护窗口在 ACP 会话开着时被拒、`suga send` 对 ACP 会话从“不在线”变为“排队到下一个 Prompt”、ACP 新增出站内容）；`docs/usage/gofer-personal-agent.md`（ACP 行为说明）。
- 动作: 同 T10，另更新文档。
- 验证: 同 T10。
- 完成标准: 全部通过；发版 v0.69.0 需用户授权；`suga-5ih1` 关闭；`suga-lrqy`（web）恢复设计修订。
- 依赖: T23。

## 回滚与恢复

- 恢复点：每个任务一个合并提交；任何任务回归即 `git revert` 该合并，回到上一个任务的状态。
- 波次 A、B 不改变用户可见行为，回退无数据影响；波次 C 回退后 ACP 恢复“不登记、每回合取锁”，残留 `<pid>.<n>.json` 由新版本判死清理、老版本忽略。
- 会话存储与 socket 请求格式不变，无迁移。
- worktree 中断：按 `rm-wt.ps1` 清理后从上一个合并提交新建 worktree 重派，不 resume 已清理的 worktree。

## 人工 Gate

1. 计划批准（本文档评审 PASS 后）：计划批准不授权实施。
2. 当前执行请求：用户另行要求开始实施（可按波次分别下达）。
3. 外部动作 Gate：每个波次的发版（push main 与 tag、CI 等待、`make install`、内网上传）各需一次授权，批准时列出版本号。
4. 实施中出现 `Semantic Amendment`：停，回到计划评审与批准。

## 可追溯性

| 设计条目 / 验收 | 任务 | 验证 |
|---|---|---|
| 用户可见结果 1（chat 不变） | T01–T05、T07、T09、T11–T17 | characterization 基线回放、全量 ptye2e 两平台 |
| 用户可见结果 2（ACP 登记、投递、持锁、续开、思考与工具结果） | T08、T09、T12、T19–T21、T23 | ACP 单测、快照、acpprobe、gofer 端到端 |
| 用户可见结果 3（一进程多会话） | T08、T09、T19 | 多槽单测、跨连接用例 |
| 用户可见结果 4（问题结构化） | T06、T07、T21 | 出处单测、选项映射用例 |
| S2 依赖切断与守卫、`ErrAskCancelled` 语义 | T05、T13 | 守卫测试、`errors.Is` characterization |
| D8 持有表与四处取锁点 | T12、T17 | 持有表单测、T11 第 8 组 |
| HS2-1/HS3-1 回合中 Close 的 exiting 语义 | T14、T16 | Inbox 单测、T11 第 7 组 |
| HS3-2 后台子 agent 托管会话 | T09 | 后台子 agent 用例 |
| `turn_input`、`turn_end`、`MessageID`、`State` | T13、T16、T21 | host 单测、ACP `messageId` 用例 |
| D6 危险类守卫 ACP 拒绝、D7 ACP 无 hooks | T19、T21 | ACP 用例 |
| S7 run 共用 Open | T22 | run 分发测试 |
| GR104 | 全部 | 各任务行数完成标准、波次 Gate |
| GR109 写路径 | T08（判死删除）、T15（释放、交互打标）、T19（ACP 登记失败）、T20（回执失败）、T21（断开客户端） | 各任务的 Warn 断言用例 |
| GR108 装配只装配 | T19（工厂放 `cli/acp.go`）、T05 守卫 | 守卫测试、审查 |
| GR110 | T22 | `app.Run` 分发测试 |

## 完成 Gate 与剩余工作

- 每个波次 Gate：容器 race 全量、suga-verify 工作流、主机 Windows 全量 ptye2e、行数检查全部通过。
- 全部完成：T24 通过且三次发版（如获授权）完成；progress 写 ≤8 行完成总结（主旨、最终状态、自主决策、提交区间、耗时、剩余项）。
- 剩余工作（不在本计划内）：web 设计按宿主核心修订（`suga-lrqy`）；事件序号与续读、参数流式、多前端、异步审批、ACP hooks 与 `State` 映射（设计非目标）。
