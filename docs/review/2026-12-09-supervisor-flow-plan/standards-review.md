# 监督者流程实施计划：standards/治理轴评审

- 对象：`docs/plans/2026-12-09-supervisor-flow-plan.md`（Draft 0.1）
- 提交：4c29e285
- 轴：standards
- 轮次：1
- 依据：central 规则（SR1403/SR1405/SR1407/GR104/GR108/GR110）、plan-contract、plan-closure、plan 模板 1.3.1、suga AGENTS.md、设计 0.4

## 总评

结构合同基本齐全：思考模式、目标、scope freeze、review budget、停止条件、修订记录、Capability Discovery 三表（CAP-01..03，`NONE` sentinel）、唯一的 `host_or_non_offline_action=REQUIRED`、波次、每任务五项、回滚、人工 Gate、可追溯表都在。`pkg/agentcore` 只有 T4 的描述文字改动，不引入对 `internal` 的依赖，分层守卫已列入完成标准。设计 0.4 的四项范围没有扩围。

发现 1 条 CORE_BLOCKING（授权边界）、7 条 CORE_CORRECTIVE、4 条 SUGGESTION。

## CORE_BLOCKING

### PM-1 AUTHORITY：真实模型抽查的授权次数、目标与停止条件对不上

证据：
- 计划第 52 行：“批准即授权 T5 的一次真实模型抽查”。
- T5 动作（第 210 行）：“不过时只调整措辞再测一次”，即最多两次。人工 Gate（第 226 行）又写“抽查两次都不过时回到用户”。授权与实际动作不一致。
- “主机，用户默认配置”没有指明 provider、模型和密钥来源。它会读真实 config 与 `.env`，调用外部付费模型，属于 plan-contract 中“外部动作 Gate 逐项列目标”的范围，也触碰 Secret 动作。
- 停止条件只有“单次运行提示量超过 2M 即停”，没有总预算、没有超时、没有失败处理（模型报错、网络失败是否算一次）。

改法：
- 把授权改成“最多 2 次，第二次仅在第一次不过且只改措辞时”，并写明第二次改动属于 Corrective，需记 progress。
- 写明目标：只读取用户默认 config 里的哪个模型，不复制密钥、不把 `.env` 或 trace 里的密钥带入 `tmp/suga-sv/`；trace 摘要进 issue 评论前脱敏。
- 补停止条件：两次合计提示量上限、单次墙钟超时、模型/网络错误不计为判定结果且不自动重试超过 1 次。

## CORE_CORRECTIVE

### PM-2 回滚说明与实际机制不符（user_visible_effect: true）

证据：第 220 行称 T2 回滚后残留文件“下次升级会按标记替换，不需手动处理”。回滚（revert）之后二进制里已经没有释放代码，也没有嵌入内容，不会再有“下次升级”。已释放的 4 个定义会长期留在 `$SUGA_HOME/agents/`，并继续出现在每个会话的派发列表里。

改法：改写回滚段，说明残留，并给出清理做法：按 `$SUGA_HOME/agents/.suga-builtin.json` 列出的、哈希未变的文件手动删除。发版说明（T5 CHANGELOG）一并写入。

### PM-3 波次 1 三个任务共用一个 worktree 与同一个 Go 包（user_visible_effect: false）

证据：
- 第 89 行只有一个 worktree `.worktrees/sv`；T1 与 T2 都改 `internal/wiring`（`worker_changes*` 与 `builtin_agents*`、可能还有 `builtin_skills.go`）。
- 三个执行者并行时，T1 的 `go test ./internal/wiring/`（含第 134 行“全包通过”）会编译对方写到一半的文件，焦点验证会因别人的半成品失败。
- 暂存区污染只靠“出现非本任务文件时停”兜底。

改法：每个并行任务各用一个 worktree（分支 `feat/supervisor-t1/t2/t4`），合并回 `feat/supervisor` 后再跑波次末检查；或把 T1、T2 排成顺序。第 111 行“文件不重叠”改成“包也不重叠或各自隔离”。

### PM-4 新增/改变被调用接口，签名、返回、错误归属、归一化顺序写得不全（user_visible_effect: false）

plan-contract 要求写出签名、返回格式、错误类型与文案归属、输入归一化顺序。缺口：
- `ReleaseBuiltinAgents(sugaHome, version string, src fs.FS) error` 是导出函数，但谁在 `agentRoots` 里调它没写。skill 的做法是 `wiring` 内部的 `sugaHomeWithBuiltinSkills()` 解析 home 并用包内的 `buildVersion`；`internal/cli` 拿不到 `buildVersion`。需要写明是新增一个 `wiring` 的入口（解析 home、取版本、只告警），还是由 cli 传版本。
- “从 `builtin_skills.go` 提出共用 helper（不改其行为）”没有签名。现有 `unchangedSince(dir, want)`、`releasedCurrent` 都是目录粒度，文件粒度的 helper 形态未定。
- `record(call, res)`：`res` 的类型（`*agentcore.ToolResult`）、命令记录的结构体（命令, 退出码）、`Text()` 里 `?` 的取值规则只在 prose 里。
- T3：`applyAgent`、`loadAgent`、`resumeAgent` 的签名变化、`AgentOptions` 记录字段（Name 里放路径还是新增字段）、与旧 meta 的兼容（旧会话 meta 只有名字）都没写。
- 路径归一化顺序没有定：
  - 相对路径按“当前目录”解析，但代码里有 `effectiveWorkspace()` 与 `guardResumeCwd`，二者与进程 cwd 可能不同，需要明确按哪个。
  - `agentdef.Parse` 要求头部 `name` 等于文件名去 `.md`（`def.go:93`），所以 `x/y.md` 的 `name` 必须是 `y`；`LoadFile` 的错误文案要写明这一条。
  - `IsPath` 在 Linux 上对含 `\` 的值、对名字恰好叫 `foo.md` 的情况如何判定。
  - 恢复时比较“路径按绝对路径”：是否 `filepath.Clean`，Windows 是否忽略大小写。

改法：在 T2、T3、T1 各补一个“接口”小节，写签名、返回、错误文案归属（`agentdef` 或 cli）、归一化顺序（取绝对 → Clean → 比较），不重复设计。

### PM-5 T3 漏掉设计 2b 的用户可见项“启动行写出路径”（user_visible_effect: true）

证据：设计 0.4 方案 2b：“来源记为 `file`，启动行与 `agent ls` 之外的显示写出路径”。计划 T3 动作与验证里没有启动行显示，也没有对应用例；可追溯表也没覆盖。

改法：T3 动作加“启动行/来源显示写绝对路径”，验证加一个经 `app.Run` 的断言；或者在计划里明确按设计改为不做并走设计修订。

### PM-6 释放写入 `$SUGA_HOME`，测试隔离与连带影响面没写（user_visible_effect: false）

证据：
- `agentRoots` 被 `agent.go`、`acp_agent.go`、`loadAgent`、`loadDispatchable`（含 `acp.go`、`manifest.go`）调用。加入释放后，所有走到这些入口的 cli 测试都会写 `$SUGA_HOME/agents/`。凡是没把 `SUGA_HOME` 指到临时目录的用例，会写进开发者真实家目录。
- 内置 4 个定义之后，`TestAgentListDispatch`、`TestRunAgentDispatch`、ACP 相关用例（`acp_agent_test.go`、`acp_test.go`）里依赖“列表为空/只有某几项”的断言可能变化。“已知连带影响”只列了 `TestManifestNoDefinitions`。
- 同一次运行里 `agentRoots` 会被多次调用（`loadAgent` 与 `loadDispatchable`），每次都会释放一遍，计划没说明可接受（幂等、有 stat 开销）或要缓存。

改法：
- fail-closed 增加一条：测试若发现真实 `~/.suga/agents` 被改动即停。
- T2 的完成标准加“`go test ./internal/cli/` 全包通过且无测试写真实家目录”，波次末检查里单列。
- expected paths 补上述测试文件，并写明是否按“每进程一次”释放。

### PM-7 改写 `TestManifestNoDefinitions` 的 golden 会丢掉基线回放（user_visible_effect: false）

证据：该用例的定位是“无定义时 schema 与基线逐字相同”，golden 来自改动前的基线构建。T2 把它改成“只有内置定义时”的 golden，等于用被测代码重新生成期望值，既不再证明基线等价，也不是独立的断言来源。plan-contract 要求等价类验收含基线回放。

改法：保留原用例，用测试注入（例如内置来源可置空，或在隔离 `SUGA_HOME` 下跳过释放）继续验证“无定义时与基线逐字相同”；另加一个新用例断言“4 个内置定义时描述里的 agent 枚举与名称列表”，期望值手写而不是由代码生成。

### PM-8 T1 的清单存储没有上界，非 0 条数超过 30 的行为未定义（user_visible_effect: false）

证据：当前实现只在 `len(c.shells) < maxShellListed` 时追加，天然有界。新规则“保留全部非 0，再补 0”意味着要保存全部命令记录，长时间运行的 worker 会无界增长。另外非 0 条数本身超过 30 时怎么截断没有写（设计也没写）。

改法：写明存储上界（例如命令记录最多保留 N 条，N 明确取值，超出时仍保证非 0 优先）和非 0 超过 30 时的取舍规则，并给这两种情形各加一个用例；`shellRuns` 继续按真实总数计。

## SUGGESTION

### PM-9 baseline 与验证写法对照合同的小缺口

- workspace baseline 要有 Git root、branch、HEAD、`git status --short`、preserved unrelated dirty paths。第 85–87 行写的是“HEAD 为本计划所在提交”，没有具体值；建议实施前在 progress 里写下实际 HEAD 与 status。
- T2–T4、T5 的验证没有各自写运行目录；只有 T1 写了。建议每条验证标注“目录 `.worktrees/sv`”，T5 标注主机目录与合并后容器目录。
- T1 完成标准要求 `./internal/wiring/` 全包通过，属于包级检查，按 SR1407 应放到波次末，任务内只留 focused 命令。

### PM-10 范围段与 T2 文件清单不一致，文档里出现第一人称

- “范围”段没有列 `internal/wiring/builtin_skills.go`（T2 可能提 helper）和涉及的 cli 测试文件；与 T2“文件”不一致。
- “波次 3（我）”“T5（我）”改成角色名（监督会话或具体执行者），计划是长期文档。

### PM-11 GR108：释放判断逻辑继续放在 wiring

`internal/wiring` 已有 skill 释放的先例，设计也定了这个位置，所以不构成阻断。但 GR108 要求装配层只装配。建议把“逐文件哈希判断、写入、标记”做成纯函数（输入 `fs.FS` 与目标目录），`wiring` 只留一个很薄的入口。这样 PM-4 的共用 helper 也更好测。

### PM-12 反向验证与真实边界

T2 的释放在 Windows 上涉及重命名覆盖已存在文件的语义，容器内 Linux 用例不能代替。建议在波次末的主机 Windows 检查里明确点名 `TestReleaseBuiltinAgents` 的升级替换用例，并在计划里写 `UNVERIFIED_REAL_ENV` 的处理（如果主机检查没跑成）。T4 也建议加一条反向验证（去掉新句子，断言用例失败）。

## 已核对且通过

- Capability Discovery 三表列名与 `CAP-xx`/`NONE` 格式符合模板；复用、owner 扩展选择合理。
- `host_or_non_offline_action=REQUIRED` 恰有一个；T5 的主机合并与 Windows 测试被其覆盖。
- scope 与设计 0.4 一致，排除项与设计非目标一致，无扩围（PM-5 是漏项，不是扩围）。
- `pkg/agentcore` 不依赖 `internal`：T4 只改工具描述与测试，完成标准含 `layering_test.go`。
- GR110：T2、T3 都要求经 `app.Run` 的分发用例。
- 文件规模：`agent_flag.go` 182 行、`worker_changes.go` 162 行、`builtin_skills.go` 422 行，改动后不会接近 1000 行。
- T5 的 `git archive f1676ff` 提交存在；push、发版另行授权的边界写清。

## 结论

BLOCKED（PM-1 须先修；PM-2 至 PM-8 建议同轮一起修订，修订后做闭合确认）。
