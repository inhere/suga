# agent 定义文件实施计划 — 规格/可执行性评审（第 1 轮）

- 评审轴：Spec/Executability
- 轮次：1
- 候选：08ee7cf8（docs/plans/2026-12-07-agent-definition-files-plan.md，Draft 0.1）
- 结论：FAIL（1 条 CORE_BLOCKING：P-1；5 条 CORE_CORRECTIVE；2 条 SUGGESTION）
- 方式：只读，对照设计 0.2、设计第 2 轮报告与主仓库 main 代码（不含 .worktrees）。行号按 08ee7cf8 计。

## 引用核实

- 属实：`runtime.go` 993 行、`run.go` 702 行；`applyDisabledTools` 5 个调用点行号全对（capabilities.go:133、runtime_build.go:288、subagent.go:367、subagent_worker.go:344、manifest.go:647）；`NewPersonalCommand` run.go:259；`lateToolNames` capabilities.go:157；`SetSessionMode` server.go:275；config option mode config_options.go:101；`sessionState` server.go:85；`ResumeSession` session_list.go:194；segment.go:49/82/237/287；`runCLI` stats_export_test.go:60；`startChatIn` smoke_helpers_test.go:116；run.go:144-147；parser.go:43-67、:121。
- 不准：`SessionModelReference` 定义在 `internal/wiring/runtime_methods.go:185`，run.go:148-162 是调用处；T3 的“同文件”应指 runtime_methods.go。
- 只读等价：`--read-only` = `ReadOnly`（MCP 门 runtime.go:276、CLI 只读工具集、add-dir `Effective` runtime.go:444、worker 关 runtime_worker.go:34）+ `MemoryReadOnly`（run.go:324-327）+ CLI 层两条（add-dir `:rw` 警告 run.go:137、trust 提示 run.go:145）。计划四项与之一致，`Worker.Enabled=false` 冗余但等价；ACP 只读 = `AllowWrite:false`+`MemoryReadOnly`+worker 关（cli/acp.go:81,93），T4 “按只读装配”可对上。CLI 层两条见 P-5。
- 不变量“不超过不带 --agent 的同一命令”：所有字段只收窄，结构上成立；但各接入点的测试守护不全，见 P-1、P-2、P-6。

## 发现

### P-1 CORE_BLOCKING / MISSING_FUNCTION — 白名单漏掉后注册的工具，且与 runtime.go“只加一行”互斥
- 证据：late 工具（agent、task、memory、skill、tool_search、update_plan 等）在 5 个调用点之后注册，靠 `removeDisabledTools` 第二遍删除（runtime.go:641）；CLI 只读路径的 MCP 工具也在 runtime_build.go:288 之后注册，靠 runtime_build.go:326 删除。计划 CAP-04/T2 只在 5 个点“之后调用 applyAgentTools”，并限定 runtime.go 只加字段一行（plan:71,93）。照做则 `tools: [file_read]` 的会话仍有 agent/task/memory/MCP 工具，违背设计“白名单不含 agent 时不注册 agent 工具”（design:79）；T2 完成标准“白名单含 late 工具”又必然失败，执行者只能违背计划约束。
- 修法：CAP-04 与 T2 补第二阶段两个点（runtime.go:641、runtime_build.go:326，与 `removeDisabledTools` 同处）；子 agent/worker 的白名单经 `subAgents` 字段传入（runtime.go:568 构造处）。改写 runtime.go 的行数预算：列出所需改动行（字段、late 过滤、`AgentPrompt` 传入 :684/:852、`subAgents` 字段）并给上限（≤1000），或先把一段已有代码移出 runtime.go。
- user_visible_effect: true

### P-2 CORE_CORRECTIVE — 冒烟场景不能证伪，且文件名已被占用
- 证据：chat 默认无写工具（runtime.go:327-334，`tools.allow_write` 默认关）；定义只读时 `--allow-write` 又按设计报错。T5 冒烟未开启基线写权限，`file_write` 本来就不存在；同时白名单也不含写工具，去掉只读传递那一行写入仍失败，反向验证无法失败（AGENTS.md 要求）。`test/ptye2e/chat_agent_test.go` 已存在（子 agent 场景 `TestChatAgent`），计划标为“新”。
- 修法：冒烟家目录写 `tools.allow_write: true`（或 `--approve trust`）建立有写工具的基线；只读场景白名单包含 `file_write`，让只读成为唯一拦截；白名单另起一个用例。文件改名如 `chat_agentdef_test.go`。
- user_visible_effect: false

### P-3 CORE_CORRECTIVE — `agent_prompt` 的属主扩展点不全，换段后会丢
- 证据：CAP-05 只列 segment.go:49/82/237/287。`append_prompt` 还经过新段继承（:113 `currentAppendPrompt(prev.AppendPrompt)`）、变更下发（:373、:390、:414-415、:471）与 runner 配置（runtime.go:852-853）、驻留报告（runtime.go:684）。漏掉则交接/压缩/`--clear-ctx` 后定义提示词消失，Q3=A 改定义后恢复也不会下发更新。
- 修法：T3 文件与动作补上述站点及 `personal` 配置字段；完成标准加“新段（handoff 或 `--clear-ctx`）后 `agent_prompt` 仍在”“恢复时定义改动作为段更新下发”。
- user_visible_effect: true

### P-4 CORE_CORRECTIVE — ACP 接入未写到可执行
- 证据：`OpenRuntime` 是 `func(ctx, cwd, readOnly, servers, gate)`（server.go:83），T4 “传 Agent”未给新签名（acpserver 与 cli 测试多处依赖该类型）；`Prompt` 用 `state.mode == "read_only"` 同时决定装配与 `permissionHook.readOnly`（server.go:309,319），计划未说定义只读时 `state.mode` 置 read_only、mode 选项只给 read_only（design:102）；`NewSession` 已建会话记录（server.go:202），`Meta["agent"]` 何时写未说；定义 `model`/`thinking` 与 ACP model select（config_options.go:93）的优先级未定；load/resume 现把 mode 重置为 default（server.go:269、session_list.go:219）。
- 修法：T4 写出签名（如 `OpenRuntime(ctx, cwd, readOnly, servers, gate, agent AgentSelection)` 或 Runtime 选项结构）；首个 prompt 加载定义后置 `state.mode=read_only` 并写 Meta；`sessionConfigOptions` 加 agent select，只读时 mode 只列 read_only；写明 model select 优先于定义（同命令行）。
- user_visible_effect: true

### P-5 CORE_CORRECTIVE — CLI 接入点与顺序、Meta 写入属主未定
- 证据：add-dir 警告与 trust 提示在 run.go:137-147 读 `opts.ReadOnly`；项目定义根依赖工作区，而恢复时 `guardResumeCwd`（run.go:167）可能换目录；T2 只说在 `wiringOptions` 填字段，T3 只说“装配前读”。`Meta["agent"]` 写在哪（runner_sessions.go:169-172 或 runner.go:669 的 metaPatch）未写。
- 修法：写明顺序：恢复 id → `SessionAgent` → `guardResumeCwd` → 以最终工作区加载定义 → `Resolve` → 定义只读时直接置 `opts.ReadOnly=true`（与 `--read-only` 同一入口，等价自动成立）→ 补发 add-dir 警告与 trust 提示 → `wiringOptions`。写出 Meta 写入的函数与 `Options`/runner 字段。
- user_visible_effect: true

### P-6 CORE_CORRECTIVE — 不变量各接入点的测试缺口
- 证据：T2 只断言主会话 Options 与子 agent；缺 worker 工具集 ∩ 白名单（design:79，T2 动作有、完成标准无）、MCP 工具（默认与只读两条路径）、CLI `--resume`/`--session-id` 后只读仍生效（T3 只测提示词与报错）、ACP 白名单与模型。
- 修法：加一张对比表测试：同一配置下“带 --agent 的注册工具集 ⊆ 不带”，覆盖主会话、只读 CLI+MCP、子 agent、worker、CLI 恢复、ACP prompt。
- user_visible_effect: false

### P-7 SUGGESTION — manifest.go:647 无 agent 输入；判断模型检查不可直接调用
- `LoadManifest(ManifestOptions)`（manifest.go:573）是独立命令，不带 `--agent`，加 `applyAgentTools` 无意义，应从“5 点”改为 4 点并注明。`checkNotDecisionModel` 未导出（providers.go:780）；会话经 `Options.Model` 走主模型位检查即可，`agent ls` 要显示该错误需导出一个检查函数。
- user_visible_effect: false

### P-8 SUGGESTION — fork 与 `--from` 未定义
- `forkMeta` 只拷 add-dir/model/provider/loadedTools（fork.go:334）；`:fork` 与 `--from` 产生的新会话不带 agent（回到基线，不越界）。计划或 README 写明这一行为，或把 `agent` 加入白名单键。
- user_visible_effect: true
