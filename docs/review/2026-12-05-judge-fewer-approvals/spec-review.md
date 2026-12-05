# 规格轴评审：用判断模型减少不必要的审批（chat 记忆写入）

- 评审对象：`docs/design/2026-12-05-judge-fewer-approvals-design.md`（Draft 0.1，commit `d1d7f19c`）
- 轴：规格轴（设计与代码事实是否一致、能否达成用户可见目标、安全/正确性漏洞）
- 轮次：1
- 结论：**不通过**。1 条 CORE_BLOCKING（`judge` 分支放在 `memoryTaintedConfirm` 会同时放宽 ACP、SDK 与 trust 档），7 条 CORE_CORRECTIVE，5 条 SUGGESTION。

## 已核实无问题的点

- `run`：`OpenCLI` 只在 chat 分支设置 `opts.MemoryConfirm`（`internal/wiring/runtime.go:312`），run 为 nil；`newMemoryRuntime` 只在 Confirm 非 nil 时设置（`memory_runtime.go:154`），`Governed` 在 Confirm 为 nil 时以 `ErrNeedsConfirmation` 拒绝（`pkg/agentcore/memory/governed.go:137-139`）。只要 `judge` 遇 nil 时返回 nil，run 仍然拒绝。
- 子 agent 与 worker：子 agent 没有 memory 工具（`internal/wiring/subagent.go:31-35`），worker 也不带 memory（`subagent_worker.go:25`），不会走这条确认路径。
- 会话 id 一致：chat 确认用的 `personal.SessionIDFromContext` 与 `ExternalOrigin` 用的 `api.SessionIDFrom` 都由 `withObserveScope` 设成同一个值（`internal/personal/observe.go:49-52`）。
- 用户请求可取：工具执行在回合 ctx 内，`api.TurnPromptFrom(ctx)` 由 `withTurnRequest` 设置（`internal/personal/turn_prompt.go:14-19`），记忆确认处可用。
- memory 工具是 `AgentState`（`pkg/agentcore/tools/native/memory.go:101`），`originGuard` 不检查它（`origin_guard.go:141-143`）。因此“逐字照抄检查”在记忆写入上确实是新增的，不和外部来源裁决重复。
- 受保护键：`memory.write_tainted` 已受保护（`internal/config/settings_registry.go:286`）。只新增枚举值，不需要提升 `protectedGeneration`（`internal/config/protected_snapshot.go:36-48` 只用于新纳入保护的键）；值的变化本来就会在下次启动时提示。
- Confirm 拿到的是脱敏前的 Op（`governed.go:61-65`、`141`，脱敏在 `150-158`）。设计写了“材料脱敏”，方向正确。

## 问题

### J-1 CORE_BLOCKING（SECURITY）`judge` 分支放在 `memoryTaintedConfirm` 会同时放宽 ACP、SDK 与 trust 档

- 证据：
  - `internal/wiring/memory_runtime.go:132-142`：`memoryTaintedConfirm(mode, ask)` 的 `ask` 是 `opts.MemoryConfirm`，与入口无关。
  - 调用方有三个：`newMemoryRuntime`（`memory_runtime.go:154`，被 `Open` 调用，`runtime.go:585`）；`OpenEmbeddedMemory`（`internal/wiring/embed.go:49`）。
  - ACP 通过同一字段传入 `gate.ConfirmMemory`（`internal/cli/acp.go:78,86,93`）。
  - SDK 会话通过 `memoryConfirmAdapter(opts.MemoryConfirm)` 传入（`pkg/sugasdk/session.go:102,157-170`）。
  - SDK 嵌入记忆通过 `OpenEmbeddedMemory` 的 confirm 传入。
  - trust 档先在 `runtime.go:332` 把 confirm 换成全放行函数，再进入 `memoryTaintedConfirm`。
- 问题：
  - 设计（“架构”第 2 条）把 `judge` 写成 `memoryTaintedConfirm` 的一个分支，用来“包一层” `ask`。可是这个函数并不知道 `ask` 是 chat 的终端询问，还是 ACP 的权限请求、SDK 宿主的回调。
  - `memory.write_tainted` 是全局配置，gofer 拉起的 ACP 进程与嵌入 SDK 读的是同一份。用户为 chat 打开 `judge` 后，判断模型的 allow 会跳过 ACP 的 `session/request_permission` 与 SDK 宿主的决定。这直接违反设计“非目标”与第 84 行“ACP 仍走宿主权限请求，SDK 由宿主决定”。
  - 在 trust 档，`judge` 包在全放行函数外，仍会白跑一次判断模型（≤5s）并写 trace。trace 里的 `judge: ask` 与实际的“trust 放行”不符，也违背“trust 档仍直接放行”。
- 建议：
  - 只在 chat 入口包装：在 `runtime.go:312` 设置 chat 确认函数处（或经 `Options` 中一个只有 chat 能设置的字段）包上 `judgeMemoryConfirm`，并且要在 `trustMemoryConfirm` 判定为非 trust 之后才包。
  - `memoryTaintedConfirm` 对 `judge` 一律按 `ask` 处理（ACP、SDK、嵌入、run 都不变）。
  - 单元测试补齐四项：ACP 的 gate confirm、SDK adapter、`OpenEmbeddedMemory` 在 `judge` 下仍原样调用宿主；trust + `judge` 不调用判断模型。
  - 设计正文改写这一节，删掉“在 `memoryTaintedConfirm` 增加 judge 分支”的说法。

### J-2 CORE_CORRECTIVE（SECURITY）逐字照抄检查的覆盖面被高估

- 证据：
  - `ExternalOrigin` 只记录 `Meta.External` 的工具与 `external=true` 的结果（`internal/wiring/origin_guard.go:41-51`）。
  - 而会话不可信的来源还包括 `memory.taint_tools` 与 `memory.taint_on_spill`（缺省 `shell_exec`，`internal/personal/taint.go:58-70`，`internal/wiring/manifest.go:724-732`）。这两类内容不进 `ExternalOrigin`。
  - `ExternalOrigin` 是进程内存，每个 `Open` 新建（`runtime.go:640`）。会话恢复（新进程续聊）后为空，而不可信标记持久保存在会话 meta 中、不会撤销。
  - 每个会话最多保留 256K 个窗口，超出就淘汰最旧的结果（`pkg/agentcore/tools/origin.go:24-26,93-104`）。
  - 名词一节说 `session_search`/`recall` 属于外部内容，与代码不符：账本工具明确不是 External（`pkg/agentcore/tools/native/ledger.go:116-118`）。
- 问题：
  - 设计把照抄检查当作注入进长期记忆的主要确定性防线（D3、“安全”一节）。实际上有几类会话中，这道检查必然找不到命中，整条写入只靠判断模型放行：
    - 因 shell 输出转存而变为不可信的会话；
    - 续聊的会话；
    - 外部材料已被淘汰的会话。
- 建议：
  - 在“安全”一节如实写出这些盲区。
  - 二选一：
    - 对 `ExternalOrigin` 没有该会话记录、但会话不可信的情况，降级为“直接询问”；
    - 至少在 trace 里记一项 `origin_known=false` 以便评估。
  - 同时修正名词一节对 `session_search`/`recall` 的描述。

### J-3 CORE_CORRECTIVE（SECURITY）注入回合的正文没有进判断材料

- 证据：
  - 注入回合（Stop hook 回复、投递）中，`TurnPromptFrom` 取的是更早一次人输入的请求，注入正文单独放在 `api.InjectedTurnTextFrom`（`internal/personal/turn_prompt.go:14-19,29-34`）。
  - 外部来源裁决把它作为不可信材料交给判断模型（`origin_guard.go:163-168`，`internal/originjudge/judge.go:48-51,210-212`）。
- 问题：
  - 设计的材料清单只有三项：用户请求、记忆操作、`tainted_by`。
  - 如果注入回合要求“记住某事”，判断模型看到的是一条与之无关的旧请求，再加一条“看起来像整理过的”记忆。这样既看不到真实指令来源，也可能被诱导判为 allow。
- 建议：材料加入 `InjectedTurnText`，并声明为不可信；或规定注入回合内的记忆写入一律询问。补一个对应的单元用例。

### J-4 CORE_CORRECTIVE（DATA）`replace` 与 `remove` 一样不可恢复，却走判断放行

- 证据：
  - `replace` 会整条重写已有条目（`pkg/agentcore/memory/types.go:145-150`）。
  - Governed 对 `replace` 只记录新的来源信息，不给旧内容留 tombstone 或备份（`governed.go:196-211`）。
  - files 后端直接覆盖（`pkg/agentcore/memory/files/files.go:207`）。
- 问题：
  - D3 给“`remove` 一律询问”的理由是“删除不可恢复”。按同一理由，`replace` 也不可恢复。
  - 而且 `replace` 能把用户原有的 `feedback`/`user` 约定改写成注入内容，并保留原 ID 与原位置。这比新增一条更隐蔽、影响更大。
- 建议：二选一。
  - `replace` 与 `remove` 一样一律询问；
  - 判断材料带上被替换条目的旧标题、摘要与 kind，并在设计中写明为什么接受这个风险。

  不论哪种，都要修正 D3 的表述。

### J-5 CORE_CORRECTIVE（BUG）与“a = 本会话都允许”的交互没有定义

- 证据：`always` 的检查在 `chatMemoryConfirmer.confirm` 内部、持锁进行（`memory_runtime.go:216-222`）。
- 问题：
  - 按设计，`judge` 包在 confirm 外面。用户答过 `a` 以后有两个后果：
    - 每次写入仍要先跑一次判断模型（最长 5s），trace 记下的 `judge` 结论与实际放行原因（always）不符；
    - 照抄命中时“询问用户”会被 always 静默放行。这与 D3“照抄一律询问”的字面承诺冲突，虽然与现有 `ask` 行为一致。
- 建议：
  - 明确顺序：先查 always，命中则直接放行，不调判断模型，trace 记 `judge=skip_always`。
  - 明确 D3 的“询问”包含 always 的效果；若要“照抄一律真的询问”，需要让照抄路径绕过 always。
  - 实现时不要在持有 `c.mu` 时调用判断模型。

### J-6 CORE_CORRECTIVE（MISSING_FUNCTION）trace 字段没有可行的传递路径

- 证据：
  - `Policy.Confirm` 只返回 `error`（`governed.go:65`）。
  - 记忆事件 `memory.Event` 没有可扩展字段（`governed.go:41-52`），由 `Runner.RecordMemoryEvent` 写出固定的 attrs（`internal/personal/memory.go:99-112`）。
  - `pkg/agentcore` 不得依赖 `internal`（AGENTS.md）。
- 问题：
  - 设计说“记忆写入事件新增 `judge`/`judge_p`/`judge_ms`”，但判断结果在 Confirm 内部，到不了 Governed 发出的事件。
  - 用户拒绝、tombstone、预算超限时发的是 `memory_denied`，而不是 `memory_write`（`governed.go:141-143,167-176,330-337`）。设计只提到写入事件。
- 建议：在设计中定下机制。例如：
  - 由 wiring 在 ctx 中放一个可写记录，Confirm 填写，`memoryHost.observe` 读出后并入 attrs；
  - 或在 `memory.Event` 增加一个通用的 confirm 明细字段，属于 agentcore 公共 API 变更，需要写明。

  同时写清 `memory_write` 与 `memory_denied` 两种事件都带这些字段，并补上 `api`/`fallback` 是否沿用外部来源裁决的字段名。

### J-7 CORE_CORRECTIVE（MISSING_FUNCTION）判断模型与 `ExternalOrigin` 的来源和装配顺序没有定，开关语义缺失

- 证据：
  - `decisionJudge` 目前只挂在 `originJudge.decision` 上（`internal/wiring/runtime_build.go:95-116`）。`tools.origin_judge.enabled: false` 时整个 `originJudge` 为 nil。
  - 记忆运行时在 `runtime.go:585` 构造，`ExternalOrigin` 与 `judge` 在 `runtime.go:640-641` 才创建，晚于前者。
  - 设计写的是“三者已在 chat 运行时可得，计划阶段确认传入路径”。
- 问题：
  - 构造顺序意味着必须像 `memoryHost.bind` 那样延后绑定，这不是“已可得”。
  - 更重要的是没有定开关语义：`tools.origin_judge.enabled: false` 是否也关闭记忆判断？
  - `models.decision` 未配置时，设计只说“询问用户”。外部来源裁决这时会回退到对话模型裁决（`origin_guard.go:96-125`）；记忆判断是否回退也没有说明。
- 建议：
  - 写明记忆判断独立调用 `newDecisionJudge(settings)`，不受 `tools.origin_judge.enabled` 影响（或明确受其影响），且不回退到对话模型。
  - 写明延后绑定的位置（例如扩展 `memoryHost`），并说明绑定前一律询问（fail closed）。

### J-8 CORE_CORRECTIVE（BUG）“复用 `requestText`”与“保留首尾共 2000 字”矛盾

- 证据：`requestText` 只保留开头，按字节截断（`maxRequestBytes = 2<<10`，`internal/originjudge/judge.go:36-38,199-206,270-279`）。
- 问题：设计第 75 行要求“脱敏、保留首尾共 2000 字”，第 90 行又要求复用 `requestText`。两者行为不同，单位也不同（字节与字）。
- 建议：选定其中一种并写进设计。若要首尾保留，需新增函数，并评估对外部来源裁决是否也要改；不改的话，就写明“复用 `requestText`：开头 2 KiB”。

## SUGGESTION

- **J-9** `Find` 对已被用户允许过的片段也返回 `ok=true`，并设置 `Remembered`（`pkg/agentcore/tools/origin.go:149-160`）。用户先前在 shell 询问里允许过的片段，在记忆写入处是否仍算照抄，设计应明确（建议仍算）。另外，`Find` 的参数是 `map[string]any`，需由 Op 的四个字段构造。照抄检查用 `Find` 还是 `FindIgnoringURLs`，也要写明（记忆里常见 URL，后者误报更少）。
- **J-10** chat 的标准输入不是终端时，现在回答 `ErrCannotAsk` 并拒绝写入（`memory_runtime.go:224-226`）。在 `judge` 下，判断为 allow 会在无人可问的场景写入，这是行为放宽。建议在设计中明确接受，或在无法询问时跳过判断、保持拒绝。
- **J-11** 配置同步点不止 registry：
  - `loadMemoryWritePolicy` 有自己的允许值列表（`memory_runtime.go:63`）；
  - `schema/config.schema.json:599-605`、`internal/config/settings_registry_desc.go:147`；
  - `docs/usage/gofer-personal-agent.md:194`（以及第 141 行的受保护键说明）；
  - `suga inspect manifest` 的输出（`internal/wiring/manifest.go:190-193`）。

  另外，旧版本 suga 读到 `judge` 会在启动时失败（fail closed）。共享同一份配置、由 gofer 固定版本拉起的旧 suga 会全部无法启动，用法文档的回滚说明应提到这一点。
- **J-12** `tainted_by` 只在第一次变为不可信时写入一次（`internal/personal/taint.go:86-94`），而且 Runner 目前没有读取它的方法（`SessionTainted` 只看 `tainted_at`，`internal/personal/memory.go:79-96`）。它常常是 gofer 的 MCP 工具，而真正影响内容的可能是后来的 `web_fetch`。建议在材料中称其为“首个使会话不可信的工具”，或改用 `ExternalOrigin` 记录过的工具名集合（需要新增访问方法）。
- **J-13** 设计说“回合取消 → 按取消返回”。实现时应仿照 `origin_guard.go:170-173`，在判断模型出错时先检查 `ctx.Err()`，避免把取消记成 `error` 后又去询问用户。验证清单可以加上“判断进行中按 Ctrl-C”的 ptye2e 场景。
