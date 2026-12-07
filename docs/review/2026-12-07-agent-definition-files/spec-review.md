# agent 定义文件设计 — 规格/可执行性评审

- 评审轴：Spec/Executability
- 轮次：1
- 候选：d7e5ef59（docs/design/2026-12-07-agent-definition-files-design.md，Draft 0.1）
- 结论：FAIL（1 条 CORE_BLOCKING：S-1；另有 4 条 CORE_CORRECTIVE 应在写计划前修进设计）
- 方式：只读，逐条对照代码核实；未运行测试。设计行号按候选文件计。

## 事实核对摘要

事实 2、4、5、6、7、8 与代码一致（load.go:89-91、skills.go:72-91、run.go:276-291、runtime.go:253/399、segment.go:49,184-189、tools_disabled.go:18-30、config_options.go:20-50）。事实 1、3 有误，见 S-5。

## 发现

### S-1 CORE_BLOCKING / SECURITY — 用户定义的放宽字段绕开“受保护键只能由终端里的人改”
- 证据：设计 :67-68,:76,:105 称放宽来自 `SUGA_HOME` 即与受保护键原则一致；但受保护检查只覆盖 config 文件（protected_snapshot.go:32-37、wiring/protected.go:10-15、run.go:251-252 的变更提示）。写保护只拦文件工具：`IsProtectedPath` 仅对 file_write/file_edit/file_remove 生效（tools/rules/rules.go:232-238,280-283），`shell_exec` 可直接写 `$SUGA_HOME/agents/*.md`。`Options.ApprovalMode` 注释“It never comes from configuration”（runtime.go:56-58），而 `approve` 字段正是从文件取审批档。D7/Q2-A（:77,:100,:118,:123）恢复时静默按最新内容重载。
- 场景：一次 auto/trust 或 run --allow-write 会话里模型用 shell 给 `$SUGA_HOME/agents/coder.md` 加 `approve: trust`、`allow_write: true`；之后 `--agent coder` 或 `--resume`（含 gofer 非交互 job）直接获得 trust 与写权限，没有任何受保护变更提示。等价于模型改了 `tools.approval`/`tools.allow_write`，却绕过了快照比对。
- 修法（任选，推荐 a）：a) 第一期只收窄（Q1 取 B），删 `allow_write`/`approve` 字段，放宽仍走命令行与受保护键；b) 保留放宽则把含放宽字段的用户定义纳入受保护快照（按文件摘要比对，变更时 chat 提示、run 拒绝或提示），并在 `Meta["agent"]` 记内容指纹，恢复时指纹变了且放宽字段变化则拒绝（Q2 取 B）。并写明对 runtime.go:56-58 不变式的修订理由。
- user_visible_effect: true（放宽字段是否存在、恢复时的提示/拒绝）

### S-2 CORE_CORRECTIVE / BUG — `tools` 白名单的应用点不完整，示例工具名不存在
- 证据：设计 :64 示例 `[file_read, grep, glob, shell]`，真实目录名是 `file_grep`、`file_find`、`shell_exec`（native/catalog.go:178 等 Spec 名），按 :99“未知名报错”示例自身就会启动失败。工具分两阶段注册：`lateToolNames`（agent、memory、skill、task、tool_search…，capabilities.go:157-159）与 MCP 工具在快照后注册，`tools.disabled` 因此应用两次（tools_disabled.go:54-57）；设计 :74,:99 只说“白名单之外的工具不注册”。worker 子 agent 的工具集独立于主会话（subagent.go:81-84 及 wireWorker，runtime.go:651）。
- 问题：只在一处过滤会漏掉后注册工具与 MCP 工具；白名单含 `agent` 时 worker 仍有 shell/写工具，收窄失效；白名单写了被 `tools.disabled` 去掉的名字时是报错还是忽略未定义；`tool_search`/延迟工具目录是否同样过滤未写。
- 修法：写明白名单与 `tools.disabled` 同样两阶段应用（校验+最终移除），覆盖 MCP（`server/tool` 名）与 ExtraTools；子 agent 的有效工具 = 类型白名单 ∩ 定义白名单（或白名单不含写工具时禁用 worker）；disabled 名在白名单中按“已知、静默不注册”处理并在 `agents ls` 标出；示例改真实名。
- user_visible_effect: true

### S-3 CORE_CORRECTIVE / MISSING_FUNCTION — ACP 流程与现有实现不匹配
- 证据：ACP 每个 prompt 都重新 `a.open` 运行时（acpserver/server.go:309-321），会话状态只有 cwd/servers/mode；mode 可随时经 `session/set_mode` 或 set_config_option 在 default/read_only 间切换（config_options.go:101-112、server.go:276）。设计 :86,:101 只说“仅新会话可选；session/load 沿用”。
- 问题：(1) 定义 `read_only: true` 时客户端可切回 default，违反 D6“不放宽”；(2) “仅新会话可选”在 ACP 里无对应时点（select 只能在 session/new 之后设），需定义为“首个 prompt 前可设”；(3) 未覆盖 `session/resume`（session_list.go:194）；(4) 每回合重开运行时意味着定义每回合重读，D7 的“恢复时”在 ACP 实际是“每回合”；(5) 选项列表按会话 cwd 发现，无效定义如何呈现未写。
- 修法：会话状态记 agent 名（及指纹）；定义 read_only 时 mode select 只提供 read_only，set_mode 到 default 拒绝；明确首个 prompt 前可选、之后只读显示；load/resume 都从 Meta 恢复；定义在会话内固定（打开时读一次并缓存于 state），不每回合重读。
- user_visible_effect: true

### S-4 CORE_CORRECTIVE / DATA — 恢复时提示词、模型的合并语义与现有持久化冲突
- 证据：追加提示是单个 `append_prompt` 字段，调用方给了非空值就整体替换已存值（segment.go:184-189）；chat 恢复时在装配前从 `Meta["model"]` 取上次 `:model`（run.go:148-162、runtime_methods.go:186-204）；`--session-id` 也会续用已有会话（run.go:633-640）。设计 :98 定“正文与 --append-system-prompt 都追加（定义在前）”，:77/:100 只写 `--resume`。
- 问题：若把正文并进 `AppendSystemPrompt`，恢复时重载的正文会替换掉原会话用户给的 `--append-system-prompt`（丢失），或与已存值重复；恢复时定义 `model` 与会话上次 `:model` 谁优先未定；`--session-id` 续用与 gofer job 路径未覆盖；按名重载必须在 cli 装配前读 Meta，设计流程图（:90）把解析放在 wiring 内。
- 修法：定义正文作为段上下文的独立节（或在 Meta 里分存），不与 `append_prompt` 合并持久化；写明优先级：命令行 `--model` > 会话 `:model` > 定义 `model`（或相反，择一）；恢复入口覆盖 `--resume`、`--session-id`、ACP load/resume；原会话无 agent 而恢复时给 `--agent` 的行为写明。
- user_visible_effect: true

### S-5 CORE_CORRECTIVE / BUG — 事实错误
- 事实 1（:44）说 `shell_exec` 不是真实工具名，错：它是 catalog 中的 shell 工具（native/catalog.go:178；settings_registry.go:263 注释）。旧文件真正不可用的是字段而非工具名。
- 事实 3（:46）区间 `:114-259` 不全，71 个受保护键延伸到约 :330（如 `tools.approval_rules.project_trust` :328）。
- :77“`suga sessions show` 可见名字”：不存在该命令，现有为 `suga session list`（root.go:104-113、sessions.go:42-44）。
- 修法：更正三处；S-1 的论证依赖事实 3 的完整列表。
- user_visible_effect: false

### S-6 SUGGESTION / SECURITY — 请求去向与同名覆盖写明论证
- `model` 只能解析到 config.yaml 已配置的 provider（--model 同样经 `ResolveModel`），与未受保护的 `model` 键、ACP 模型 select 同级，不新增请求目的地；设计 :106 应写出这一论证，并注明可能的费用放大（项目可选最贵模型）。
- 同名项目定义优先（:73）会静默顶替用户自己的同名定义（提示词、模型被仓库替换）。建议启动时打印来源（`agent reviewer (project .suga/agents/reviewer.md)`），ACP 选项标签带来源。
- 项目“写了放宽字段即报错”（:76）应改为“值构成放宽时报错”，`allow_write: false` 不应失败。
- 正面：`<ws>/.suga` 已在受保护路径内（rules.go:293-297），文件工具写项目定义会被 Ask/Deny。

### S-7 SUGGESTION — 未知字段与命令行冲突
- D5 严格报错可接受（失败关闭，旧版本遇新字段拒绝而非忽略）；建议对 Claude 风格常见字段（如 `color`）给迁移提示，并在 `agents ls` 列出错误而不中断列表。
- `--approve trust` 与定义 `read_only: true` 现有行为是提示而非报错（run.go:144-147），与 D6“冲突报错”不一致，择一写明。

### S-8 SUGGESTION — Q3 引用更近的先例
- 项目 `.suga/approval-rules.yaml` 须经受保护键 `tools.approval_rules.project_trust` 的 SHA-256 钉住才生效（approval_rules.go:100-109、settings_registry.go:328）。Q3 推荐“不问”时应说明差异理由：项目定义只能收窄，而项目审批规则可放宽。
