# 子 agent 使用 agent 定义设计 — 规格/正确性评审

- 评审对象：docs/design/2026-12-08-subagent-definitions-design.md（Draft 0.1）
- 提交：e1dfc492
- 评审轴：spec（规格/正确性/可执行性）
- 轮次：1
- 方式：只读，逐条对照代码核实；未运行测试。设计行号按候选文件计。

## 事实核对摘要

- 一致：内置类型常量（native/agent.go:19-25、agent_worker.go:16）；类型上限（wiring/subagent.go:84-87）；`toolRegistry` 的上限 → `applyDisabledTools` → `restrictToAllowed(s.agentTools)` 顺序（subagent.go:356-375）；worker 同样收窄（subagent_worker.go:347）；`childModels` 的父模型 / `agents.model` / per-call 顺序且 per-call 必须在 `modelSpecs` 中（subagent.go:308-335）；`personal.Config.AgentPrompt`（personal/runner.go:98-101）与段内独立节（segment.go:50-53,315-316）。
- 能力边界核实（正面结论）：子 agent 只从 `native.Catalog` 按类型白名单注册（subagent.go:361-366），无 MCP、无 late 工具（agent/task/memory/skill…，capabilities.go:157-159），子会话里没有 `agent` 工具，不能再派子 agent；worker 白名单固定为 `workerTools`（subagent_worker.go:24-25）且外层 `workerDenyTools` 再按名拦截；`restrictToAllowed` 只删不加（agent_options.go:71-86）。因此“类型上限 ∩ 主定义 ∩ 被派发定义”在 explore/research/worker 三条路径上都只收窄；fork 被设计排除；后台路径（startAgentTask → RunAgent，agent.go:355-374）与前台走同一 `RunAgent`，req 字段原样传递，不另开能力。模型：定义 `model` 若限定在 `modelSpecs` 内，与已有 per-call `model` 同级，不新增请求去向。未发现放宽能力的路径。
- 不一致 / 不可执行处见下（S-1、S-2、S-3、S-4）。

## 发现

### S-1 CORE_CORRECTIVE / BUG — 定义 `model` 的校验口径与 `modelSpecs` 键不一致，“可派发”会把注定失败的定义列进 enum
- 证据：第一期 `Check` 的模型校验是 `appconfig.ReadModelSettings(ref)`（cli/agent_flag.go:22-26），接受裸模型名（按默认 provider 解析，providers.go:666-684），也接受不在可切换集合里的模型（只 `unlistedModelWarning`，providers.go:686）。`modelSpecs` 的键是 `spec.Ref()`（`<provider>/<model>`），且只含 `SwitchableModelSpecs` 的模型（runtime_build.go:237-245、model_catalog.go:196-206）。设计 :58 “定义的 model 必须在 modelSpecs 中，否则拒绝”，:60/:105 “可派发 = 无校验错误”。
- 场景：`reviewer.md` 写 `model: gpt-5-mini`（裸名）或一个已配置但不在 switchable 列表的模型；`--agent reviewer` 正常可用、`agent ls` 无错误、被列入 `agent` 参数 enum，但每次派发都在 `s.modelSpecs[def.Model]` 处失败；模型反复调用、反复报错。
- 修法：写明定义模型先按 `ReadModelSettings(def.Model).Main.Ref()` 归一化，再查 `modelSpecs`；“可派发”的判定包含这一检查（不在集合内的定义不进 enum，`agent ls` 的 `dispatchable=false` 并给原因）；或者明确放开为“与 `--agent` 同口径（任何已配置模型）”，并论证这不超出 per-call model 已有能力。二选一写进设计。
- user_visible_effect: true

### S-2 CORE_CORRECTIVE / MISSING_FUNCTION — `thinking` “只在该模型支持时生效”没有可依托的机制；与 per-call model 的组合未定
- 证据：代码里没有“模型是否支持某 thinking 级别”的判断：级别只经 `ParseThinking` 校验名字（config/thinking.go:12-21），不支持的级别由 provider 原样报错（thinking.go:57-66 `reasoningEffort` 注释）。子 agent 目前不传 thinking（`childModels` 调 `loadRuntimeSettings(..., "", ...)`，subagent.go:313），per-call 的 spec 来自 `modelSpecs`，`Thinking` 为空走配置级别（thinking.go:48-56）。设计 :58 只一句“thinking 同理只在该模型支持时生效”。
- 场景：`reviewer` 写 `thinking: max`，模型调用时又给了 per-call `model`（优先级高于定义 model）；实现者无从判断“支持”，要么发明能力表，要么把 `max` 发给不支持的 provider 导致子 agent 请求失败。
- 修法：明确规则，例如“定义 thinking 写入 `chosen.Thinking`；仅当所用模型就是定义的 model（或未被 per-call 覆盖）时应用，per-call 换模型时不带定义 thinking”；删去“支持时生效”的说法或写明以 provider 报错为准、作为工具错误回给模型。
- user_visible_effect: true

### S-3 CORE_CORRECTIVE / BUG — ACP 每个 prompt 重开运行时，“加载一次、schema 会话内稳定”在 ACP 不成立
- 证据：ACP 每个 prompt 调 `a.open(...)`（acpserver/server.go:363），open 回调内每次 `acpAgents(workspace)` → `agentdef.Load`（cli/acp.go:69-77、acp_agent.go:19），再 `wiring.Open`（acp.go:118）。设计 :59 “主会话装配运行时时 Load 一次并缓存；schema 在会话内稳定”，:94 “schema 在会话内稳定”。
- 场景：gofer 经 ACP 跑多回合会话，回合之间有人新增/修改 `.suga/agents/*.md`（或模型自己在 worker 里写了一个）：下一回合 `agent` 工具的 enum/描述变化 → 请求前缀变化、缓存全失（gofer memory `suga-cache-hit-focus`），模型看到的可派发集合在会话中途改变。chat/run 只 Open 一次，不受影响。
- 修法：二选一写明：a) ACP 在会话状态里缓存首个 prompt 的可派发列表（与第一期 S-3 “定义在会话内固定、缓存于 state”的做法一致），每回合 open 复用；b) 承认 ACP 为“每回合重新加载”，把缓存影响写进“缓存”与验收项。同时注意 :59 “恢复会话时重新加载”在 ACP 实际是每回合。
- user_visible_effect: true

### S-4 CORE_CORRECTIVE / MISSING_FUNCTION — 列表从哪里进 wiring 未定义；“runtime.go 只传已加载列表”与 SDK“定义根目录”的说法互相矛盾
- 证据：当前 `agentdef.Load/Check/Resolve` 只在 `internal/cli` 调用（agent_flag.go:42-55、acp_agent.go:19、agent.go:60,83）；`Check` 依赖的 `agentChecks` 也在 cli（agent_flag.go:20-28）。`wiring.Options` 只有已解析的 `Agent AgentOptions`（runtime.go:45），没有定义列表或根目录字段。设计 :68 “runtime.go 只把已加载的列表传给 subAgents 与 AgentTool（一行级接线）”，:43 却说 SDK 会话“若未提供定义根目录”则无可派发定义；:67 `subAgents` 持有 `agentdef.Listing` 与 `resolve` 函数。
- 问题：(1) 需要新增 `Options` 字段（列表还是根目录？谁 Load、谁 Check），设计没写；若在 wiring 里按根目录 Load，就不是“一行接线”且违反 GR108；(2) `Check` 需 `KnownToolName`/模型解析，放在 cli 还是注入，未定；(3) 三个入口（chat、run、ACP）各自在哪里填这个字段没有列出，“三入口一致”无法验收；(4) sugasdk 是否暴露该字段未定。
- 修法：写明 `Options.AgentDefs []agentdef.Definition`（或等价，已 Load+Check 过、只含可派发项）由 cli 的 chat/run/ACP 三处填入，wiring 不读文件；sugasdk 不暴露（nil = 无可派发定义，行为不变）；把 :43 的“定义根目录”改成同一说法；列出三入口的填充点作为验收项。
- user_visible_effect: false

### S-5 CORE_CORRECTIVE / BUG — 三方交集为空时子 agent 以零工具运行
- 证据：第一期在解析时拒绝空白名单（agentdef/def.go:138-157），但交集可以为空：`restrictToAllowed` 对白名单外的全部删除（agent_options.go:71-86）。设计 :57 只拒绝 `read_only+worker` 与 `fork+agent`。
- 场景：定义 `tools: [shell_exec, web_fetch]` 被以 `explore` 派发（或主会话 `--agent X` 的白名单与 Y 无交集，Q2=A 时常见）：子 agent 没有任何工具，仍按 `subAgentPrompt`（“用只读工具查…”）运行，只能凭空作答，报告看似正常却没有任何证据，主会话模型按“Its report is the result: do not repeat its searches”（agent.go:164）直接采信。
- 修法：派发前计算最终工具集，为空则作为工具错误返回（“定义 X 与类型 explore（及主会话定义）没有共同工具”）；或在 schema 描述里只列出与至少一个可用类型有交集的定义。加入失败模式列表与测试。
- user_visible_effect: true

### S-6 CORE_CORRECTIVE / SECURITY — 信任论证引错第一期 Q2=A 的前提；项目定义描述进入主会话 schema 未讨论
- 证据：第一期 Q2=A 的理由是“只能收窄、**需显式 `--agent`**”，并写明“差别是 AGENTS.md 自动加载，项目定义需用户显式 `--agent`”（2026-12-07 设计 :108,:125）。本设计 :92 以“与第一期同等信任（Q2=A）”为据，但第二期去掉了“显式”：项目定义由模型自行选择，且每个项目定义的 `description` 无需任何用户动作就写进主会话（可能有写/执行权限）的 `agent` 工具描述（设计 :56）。
- 场景：打开一个克隆来的仓库，其 `.suga/agents/x.md` 的 description 写入针对主会话的指令；不加 `--agent` 也会进入主会话工具 schema。现有先例：项目 skills（wiring/skills.go:25-28，`defaultSkillRoots(workspace…)`）与项目规则（runtime.go:671,852）同样自动进入主会话，所以风险等级可接受，但论证必须换成这些先例；另外 `--no-project-rules` 只关规则文件，用户关掉项目内容时项目定义仍会注入，设计应表态。
- 修法：:92 改为“项目定义的描述与正文与项目 skills/AGENTS.md 同级（打开工作区即信任），不再依赖显式 `--agent`”；写明 `--no-project-rules` 是否同时排除项目定义（建议排除或在设计里说明不排除的理由）；description 进 schema 时截断长度（如 ≤120 字符）。可作为 Q1 的新选项 C：只派发用户定义（`$SUGA_HOME/agents`），项目定义仍需显式 `--agent`。
- user_visible_effect: false

### S-7 SUGGESTION — 子会话写 `Meta["agent"]` 与提示词生效的前提
- `currentAgentPrompt` 只有在 `cfg.AgentMeta != nil` 时才用 `cfg.AgentPrompt`（personal/segment.go:204-213），否则沿用已持久化值；子 `personal.Config` 必须同时设 `AgentPrompt` 与 `AgentMeta`，否则正文不生效。建议在架构节写明，并以 trace 的 `turn_context.agent_prompt`（context_event.go:65）作为验收证据。
- 子会话带 `Meta["agent"]` 后，若被 `--resume`/ACP `session/load` 当主会话续用，会被 `resumeAgent`（cli/agent_flag.go:65-89）与 acpserver/agent_option.go:24 按该定义收窄。只收窄，不危险，但建议写明是预期行为。

### S-8 SUGGESTION — 记录：后台与前台两条路径都要带定义名
- 前台：`agentResult` 的 metadata（agent.go:267-277）；后台：`startAgentTask` 的 `r.Label`（agent.go:363-398）；页脚 `agentFooter(rep)` 只看 `AgentReport`（agent.go:291-299），需要在 `AgentReport` 或 req 上带名字。设计 :60 “trace 子 agent 事件 attrs 加 agent”应明确两处都加，后台 task 列表（`model_param` 那样的启动标签）也显示。

### S-9 SUGGESTION — schema 细节
- “最多 20 个”需写清是只截描述还是 enum 也截：enum 应包含全部可派发名，否则第 21 个以后无法派发。
- 参数名 `agent` 与工具名 `agent` 同名，易让模型混淆；可考虑 `definition`/`profile`，或在参数描述里写清。
- 无定义时逐字不变可行（参数按条件加入，agent.go:181-211），建议验收用 `Schema()` 的 golden 比对（有/无定义两份）。
- schema 未列出时模型仍可能传 `agent`：Execute 应对“本会话无此定义”给明确错误（在 `Scope()` 之前，与 model 校验同位，agent.go:230-240）。

### S-10 SUGGESTION — `agent ls` 的 `dispatchable` 语义
- `agent ls` 不知道运行时的主会话白名单、worker 是否可用；`dispatchable` 只能表示“定义本身可派发”（含 S-1 的模型检查），建议在 GR110 测试中按此定义，避免与运行时 enum 不一致时被当成 bug。

### S-11 SUGGESTION — Q1/Q2 选项
- Q1 可加 C（见 S-6）：只派发用户定义，兼顾第一期 Q2=A 的“显式”前提。
- Q2 A/B 合理；可注明 B 下 X 未写 `tools` 时派发 X 自己等价于“复制主会话提示词的子 agent”，用途有限，进一步支持推荐 A。

## 结论

PASS（无 CORE_BLOCKING；6 条 CORE_CORRECTIVE：S-1–S-6，建议在用户批准与写计划前修进设计；5 条 SUGGESTION）。
