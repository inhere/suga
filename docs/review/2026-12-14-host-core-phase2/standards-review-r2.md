# 宿主核心二期设计 Draft 0.2 评审：standards 轴第 2 轮（闭合确认）

- 评审对象：[宿主核心二期设计](../../design/2026-12-14-session-host-core-phase2-design.md)，Draft 0.2，提交 `dd0b9b29`
- 上一轮：[standards-review.md](standards-review.md)（0.1，BLOCKED：H2G-1）
- 范围：只核对 H2G-1 是否闭合、本次修订是否引入新的 `CORE_BLOCKING` 或新的规范问题（分层、GR104/GR108/GR109、链接、修订记录与 review budget 写法）；其余 H2G 只看是否处理。不扩大范围。
- 思考模式：`RIGOROUS`；只读评审
- validator：`idevstd script validate_document --kind design` 结果 `ok: true, errors: []`

## H2G-1：CLOSED

依据（设计 0.2 对照代码）：

- 上轮遗漏的无条件读取点已列入事实与方案：
  - `newCLIMCPGate` 按 `ResolveWorkspacePath()` 加载审批规则（设计 `:38`、`:124`，代码 `internal/wiring/cli_mcp.go:60-61`）；
  - agent 定义按 `effectiveWorkspace()` 加载（设计 `:38`，代码 `internal/cli/agent_flag.go:129-133`）；
  - hook 进程不设目录（设计 `:38`，代码 `internal/hooks/hooks.go:438`）；
  - `os.Getwd()` 的两处（代码 `host/session.go:105`、`host/register.go:206`）。
- 处理方式写明：
  - `OpenCLI` 在调用方给了 `Workspace`/`RuleCWD` 时不覆盖，审批规则按这个工作区加载（`:71`、`:243`）；
  - `SessionSpec.Dir` 同时驱动 `Workspace`/`RuleCWD`、agent 定义、hook 进程目录、`host.OpenOptions.Dir`（`:244`）；
  - `internal/hooks` 增加可选的进程目录（`:73`、`:181`）。
  - 改法复用已有的 `Options.Workspace`/`RuleCWD`（`runtime_options.go:28-32`），没有新增字段，符合 SR1403。
- 验收能测出上轮的缺陷：
  - 进程目录 C 与两个会话目录 A、B 都不同；
  - 断言“A 的 deny 规则不作用于 B”、项目规则来源、hook 进程目录（`:319`）；
  - 反向验证包括“`OpenCLI` 不覆盖工作区”与“审批规则按工作区加载”（`:321`）。
- chat 不传 `Dir`，配置项 `workspace` 照旧生效（`:243`、`:245`），终端行为不变。

还有一处下游使用没有点名，见 H2G-12（CORE_CORRECTIVE）。设计的不变量（`:244` `Workspace = Dir`、`:295`“审批边界与工具目录一致”）已经规定了正确行为，所以不再构成阻断。

## 其余 H2G 处理状态

| 编号 | 状态 | 依据 |
|---|---|---|
| H2G-2 | 已处理 | `:230` `CanAsk()` 为 true 才绑定，chat 传“stdin 是终端”；D4 写明不放宽；基线 11、宿主测试与反向验证都已加上 |
| H2G-3 | 已处理 | `OpenOptions.Translator`（`:66`）；`host → internal/i18n`（`:186`）；包注释写明例外（`:177`）；D3 补了循环理由，核对 `go list` 无误：host 已 import hooks |
| H2G-4 | 已处理 | 回合步骤按 `chat_turn.go` 的真实顺序重写（`:101-120`、`:250-272`），`SetBusy` 在第 8 步；新增 `NoticeLostReply`；标题失败时回合返回错误；`SystemPrefix` 后接 hook 上下文，与 `localSystemContext`（`chat_turn.go:146-148`）一致 |
| H2G-5 | 已处理 | `OpenSession` 由 chat 与 run 共用（`:72`、D6）；agent 选择与 cwd 交互结果经 `SessionSpec` 传入（`:184`）。文件名仍是 `session.go`（原为建议，不跟进） |
| H2G-6 | 已处理 | web 设计（`:21`）、一期计划（`:28`）已写成相对链接 |
| H2G-7 | 已处理 | 唯一 ID（并发提问）、`CanAsk`、提前返回结算、宿主解绑 Asker、进程目录 ≠ 两个 `Dir` 都已加上（`:318-321`）；宿主解绑 Asker 只有正向用例，没列进反向验证，可以接受 |
| H2G-8 | 已处理 | D2 写明 web 空实现哪些回调；批次只放在 `TurnRequest.Batch` 一处（`:209`） |
| H2G-9 | 已处理 | `State.Session` 加 `Title`、`Cwd`，`Queue` 加 `Deliveries`（`:68`） |
| H2G-10 | 未采纳（SUGGESTION） | 仍写“另加 `internal/web`”，传递检查没有扩展。不影响结论 |
| H2G-11 | 已处理 | `chat.go:489`、`register.go:206` 已更正；`Dir` 的层次写明（`:243-245`） |

## 新发现

### H2G-12 CORE_CORRECTIVE：`OpenCLI` 里 chat 审批的工作区与读根取自局部变量，“不覆盖”没有点到它们

- 证据：
  - `OpenCLI` 先在 `runtime_options.go:260` 由 `ResolveWorkspacePath()` 算出局部变量 `workspace`，然后在 `:306` 用 `readRoots(workspace)` 算目录外判定的读根，在 `:308` 传给 `newChatApprover` 作为目录外访问的边界，最后才在 `:322` 写入 `opts.Workspace`。
  - 设计 `:71`、`:243` 只写“调用方给了就不覆盖”和“`newCLIMCPGate` 按这个工作区加载”。如果只改 `:322` 与 `cli_mcp.go`，chat 审批的目录外边界仍然是进程目录。
  - 目录验收（`:319`）不查目录外访问的提问；验收用的“非 chat 种类”会话是否开 chat 模式审批（`ChatMode`），文中也没写。web 要问人，必然走 chat 模式审批。
- 失败场景（按字面实施时）：进程目录是 C，会话 `Dir=A`。模型读写 C 下的文件会被当作“目录内”，不触发目录外提问；A 下的文件反而触发提问。
- 建议：
  - `:243` 写明“工作区在 `OpenCLI` 开头就确定（调用方给了取调用方的），下游的审批规则、`readRoots`、chat 审批的目录边界都用它”。
  - 写明 `SessionSpec` 是否、以及如何选择 chat 模式审批。
  - 目录验收加一条：`Dir=A` 的会话访问 C 下的路径会触发目录外提问（或在无人可答时被拒）；反向验证为把 `newChatApprover` 的工作区改回进程目录。
  - 进入计划前修订即可，不需要再开一轮。

### H2G-13 CORE_CORRECTIVE：review budget 不再提 ledger，Full 档按 SR1409 需要 ledger

- 证据：
  - 0.1 写“两轴独立评审，新建 ledger”。0.2 的 `:24` 只写两轴独立评审与第 2 轮停止条件，不再提 ledger。
  - `docs/review/2026-12-14-host-core-phase2/` 下只有两份评审报告，没有 `review-ledger.json`。一期（`docs/review/2026-12-12-session-host-core/review-ledger.json`）和 web（`docs/review/2026-12-11-suga-web/review-ledger.json`）都有。
  - SR1409 规定生产暴露或安全边界候选“使用完整两轴独立评审与 ledger”；设计自己判为 Full、安全边界（`:23`）。
- 建议：补建 ledger，记第 1 轮（两轴 BLOCKED）与本轮结果；`:24` 恢复 ledger 的说法。这是治理记录修正，不改变设计语义，不递增版本。

### H2G-14 SUGGESTION：宿主 asker 的 `CanAsk` 要每次询问前端，不能在绑定时定死

- 证据：chat 的 `chatAsker.CanAsk` 是动态的：有终端且输入源未关闭（`internal/chat/ask.go:24-37`）。记忆判定据此决定是否放宽（`wiring/memory_judge.go:109,145`）。设计 `:174` 说宿主 asker “实现 `AskProbe`”，`:230` 只在绑定时检查 `OpenOptions.CanAsk()`。
- 建议：写明宿主 asker 的 `CanAsk` 每次调用 `OpenOptions.CanAsk()`（或者转给前端），以保持“输入关闭后不能问”的现状。

## 本次修订的规范核对（无问题）

- SR1103：0.2 是语义变化，版本递增正确；摘要逐条对应 H2S/H2G 编号，并链接了第 1 轮两份报告（文件存在）。
- 分层：
  - 新增 `host → internal/i18n` 已写明，`internal/i18n` 不依赖终端包（`go list -deps ./internal/i18n` 只有它自己）；
  - `OpenSession` 在 wiring，wiring 已 import `internal/hooks`，不 import chat，`internal/wiring/layering_test.go` 守住；
  - `internal/hooks` 只加可选目录，依赖不变。
- GR104：`LoopFront` 扩到 12 个回调，但都是接口声明，`loop.go` 与 `run_turn.go` 分开放；`cli/run.go`（718 行）搬出组装后会变小。没有超限风险。
- GR108：组装集中在 `wiring.OpenSession`，cli 只留参数、agent 选择与 cwd 交互（`:184`）。
- GR109：`:297` 保留“错误处理不变、不得改为忽略”；标题失败返回错误（`:256`）；后台 Stop 失败发 Notice 后退回同步（`:267`）。
- 代码事实抽查无误：
  - chat 种类固定槽 0（`host/session.go:253-254`）；
  - `Inbox.Next` 收到输入行直接返回，只有 `Activity` 打断（`host/inbox.go:180-184`）；
  - `BindableAsker.CanAsk`（`asker.go:140-156`）；
  - `localSystemContext` 的拼接顺序（`chat_turn.go:143-149`）。
- LR001：没有本机工作区绝对路径。

## 结论

PASS（无开放的 `CORE_BLOCKING`）。

- H2G-1 已闭合：读取点列全，改法写明，验收用第三个进程目录，并有反向验证。
- 新增 CORE_CORRECTIVE 2 条：
  - H2G-12：chat 审批的目录外边界与读根取自 `OpenCLI` 的局部变量，需写明跟随会话工作区并补验收；
  - H2G-13：Full 档补建 review ledger。

  两条都在进入计划前修订，不需要再开一轮。
- 新增 SUGGESTION 1 条（H2G-14）。
