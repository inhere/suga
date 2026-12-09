# 监督者流程设计评审（spec 轴）

- 对象：docs/design/2026-12-09-supervisor-flow-design.md（Draft 0.1）
- 提交：cf99416d；轴=spec；轮次=1；只读评审，未改代码。

## 事实核对

| 声明 | 结果 | 证据 |
|---|---|---|
| 描述已有 "Its report is the result: do not repeat its searches"；后台句为 "start several to explore in parallel" | 属实 | pkg/agentcore/tools/native/agent.go:210、212-213 |
| task 有 wait | 属实 | pkg/agentcore/tools/native/task.go:66、97 |
| 来源为 .suga/agents 与 $SUGA_HOME/agents，项目优先 | 属实 | internal/agentdef/load.go:19-30 |
| 只读定义不能派给 worker | 属实 | internal/wiring/subagent_def.go:84、246 |
| 定义只能收窄 | 属实 | README.md:195、198 |
| worker 清单不记退出码，record 在调用时记录 | 部分不准确，见 S-3 | worker_changes.go:56-90、Text() 输出 `- $ %s` |

## CORE_BLOCKING

### S-1 内置定义会改变所有会话的 agent 工具表，设计没写，golden 前提也被打破（MISSING_FUNCTION / 结论错误）

- 证据：
  - README.md:199：只要会话有可派发定义，`agent` 工具就带 `agent` 参数，enum 与说明列出定义（按名排序、取前 20）。
  - internal/cli/agent_flag.go:62-77 `loadDispatchable` 对 `agentdef.Load(roots).Defs` 全部放行；`setDispatch` 只在 `--no-project-rules` 时剔除 project 来源（agent_flag.go:95-97）。
  - 内置 `supervisor` 并入 Load 后，每个会话的 `agent` 工具 schema 都多出 enum 与说明。这与设计的 scope freeze 不符，因为设计只写了改描述文字。它也是比方案 1 更大的前缀变化，而设计只在“回滚”一节提了描述改动影响缓存。
  - supervisor 不收窄、非只读，可被派给 explore 或 worker 子 agent（`agent: supervisor`），把一个会派 worker 的 agent 嵌进子 agent，且子 agent 的 `agent_prompt` 会变成监督者正文。设计没有禁止，也没有说明。
  - internal/cli/manifest_definition_test.go:154-173 的 `TestManifestNoDefinitions` 前提是“工作区无定义时输出等于基线”。内置定义使“无定义”不再成立，golden 可能随之变化（要看 manifest.go:26 把 Dispatch 带进了哪些输出）。
- 改法：设计里明确二选一。
  - 内置定义只供 `--agent` 与 `agent ls` 使用，不进入 `loadDispatchable`。`Definition` 增加字段，或在 `Source.Kind==builtin` 时跳过。
  - 或者接受进入 enum，并写明对工具表、缓存、golden 的影响。同时规定 supervisor 不可作为子 agent 定义派发。
  - 列出受影响测试：manifest_no_definitions.{linux,windows}.golden.json、agent_test.go 的 enum 用例。

### S-2 “内置来源”在现有 agentdef 结构里不是“约 1–2 个文件”：Load 只读磁盘，改点被低估（MISSING_FUNCTION）

- 证据：
  - load.go:50-62 `Load` 用 `os.ReadDir` / `os.ReadFile` 读 `Root.Dir`，没有 `fs.FS` 抽象。`Root` 只有 Dir/Rel。设计写“与 `Root` 列表并列”，但没写 Root 要改成什么。
  - `Roots(workspace, home)` 被 `agentRoots`（agent_flag.go:33-39）统一调用。`agent ls`（agent.go:62）、`loadAgent`、`loadDispatchable`、ACP（acp_agent.go:15-24）都经它，所以 Roots/Load 改一处全部覆盖。这是优点，设计没写。
  - 设计要求的同名覆盖已被现有机制支持：`byName` 先到先得，被盖的进 `Shadowed`（load.go:83-87）。只需把 builtin 放在最后。但 `agent ls` 对 Shadowed 的文案写死“higher-priority directory”（agent.go:141），builtin 被覆盖时仍通用，可以接受，但要有用例。
  - `Source.Path` 是展示路径（def.go:30-32）。builtin 需约定路径（如 `builtin/supervisor.md`）。该值会进入 ACP 选项标签（acp_agent.go:22）、agent ls 与会话 meta（agent_options.go:39 `"source": a.Source`）。这三处设计都没提。
  - `--no-project-rules`（agent_flag.go:95-97）只剔除 project 来源，builtin 保留，这是对的，但设计没写。
  - 会话恢复按名重新加载（README.md:196）：builtin 的 supervisor 随二进制升级而变化。只收窄、不放宽的论证仍成立，但应写明“升级后恢复的会话用新正文”。
  - ACP 每次选择都重载（acp_agent.go:26-32），builtin 无 IO 失败，无额外问题。
  - 内置与用户定义同名时，覆盖者可能不合法，`Find` 会取第一个 Defs（load.go:83），不会回退到 builtin。需要明确这是预期行为。
  - 测试要求：agentdef 用 `embed.FS` 解析并让 `Parse` 通过，`Parse` 的路径参数（`Parse(full, data)`）要能接受虚拟路径。
- 改法：在“架构”节写明：
  - `Root` 增加 `FS fs.FS`（或 builtin 特判）；
  - 来源路径约定；
  - 与 `--no-project-rules`、会话恢复、ACP、Shadowed 文案的行为；
  - 把 S-1 的决定放进去。

## CORE_CORRECTIVE

### S-3 方案 3 的退出码来源说错了，且“(failed)”分支不可达（user_visible_effect: true）

- 证据：
  - 设计称 `record` “在调用时记录”，并说实施时“改为结果后记录”。实际 `changesRegistry.ExecuteTool` 已在结果之后调用 `record`，且只在 `err==nil && !res.IsError` 时调用（worker_changes.go:154-160）。所以失败的工具调用从不进入清单，“工具失败时写 `(failed)`”没有对应路径。
  - shell_exec 的退出码在结果里现成：`Metadata["exit_code"]`（code_exec.go:409）和正文 `[exit code: N]`（code_exec.go:385）。非 0 退出码是否 `IsError`，设计要核实；未核实前不要写“失败写 (failed)”。
  - 缺口是 `record(call)` 签名不带 res。改法很小：改成 `record(call, res)`，读 `res.Metadata["exit_code"]`，类型断言 int，缺失时写 `(exit ?)`。
  - 清单上限 30 条（worker_changes.go:19），超出后只计数。若退出码非 0 的命令排在 30 条之外，监督者看不到。这与“核对看退出码”的前提冲突。
  - “不新增字段名到 trace”没有依据：`Fill` 只写 Changes 文本与计数，无 trace 字段（worker_changes.go:130-141）。
- 改法：把方案 3 改写为“`record` 增加 res 参数，从 Metadata 取 exit_code；被 `IsError` 拦掉的命令不记录（超时、被拒）”。另外提出：非 0 的命令优先保留，或 `Fill` 增加 `ShellFailed` 计数并在末尾计数行显示。补测试 `Text()` 的 `(exit N)` 与超限情形。

### S-4 方案 1 的缓存与测试影响写得不全（user_visible_effect: true）

- 证据：
  - 设计只在回滚节提到前缀缓存。agent.go:193-195 的注释显示，工具描述被刻意做成固定前缀（引用 2026-10-23-fixed-prefix-tools-report.md），改动要符合该报告的约束，设计没引用。
  - agent_test.go:66、74 与 agent_worker_test.go:86、95 对描述做了字符串断言，需要同步。
  - manifest golden 只含工具名和属性，不含描述（核对：golden 对 "background" 命中 0 次），所以方案 1 单独不会让 golden 变。真正会变的是方案 2（见 S-1）。设计提到的“manifest golden 影响”应改成这个区分。
  - 描述变长会增加每个会话的固定 token，应给出增量上限（建议字符数）。
- 改法：在方案 1 写明受影响的测试文件，golden 不受影响（单独），以及新增字符数上限；引用 fixed-prefix 报告并说明三处措辞符合其规则。

### S-5 监督者正文要求的动作与现有工具的衔接有缺口（user_visible_effect: true）

- `update_plan` 是否存在于子 agent 与主会话：capabilities.go:158 列出，主会话可用。但“每步写验收命令”只是文本约定，没有字段。可行，但设计要承认是软约束。
- “可能改同一文件的 worker 顺序执行”：`agent` 工具对 worker 并发有无限制，设计没核实。若 worker 默认可并行，“顺序”只靠正文，监督者可能违反。需核实并写出。
- 核对阶段要求“只读清单列出文件”“退出码为 0”。清单里是 worker 自己跑的命令，但验收命令是监督者在派发时写的。监督者没有办法确认 worker 真的跑了那条命令（只看到文本）。建议正文要求“验收命令原文逐字出现在清单里且 exit 0，否则返工”。
- 子 agent 间的路径：派 worker 需要 `cwd` 或 worktree 参数，设计没提；正文如何指导，应在计划阶段补。
- 只读 explore 与可写 worker 的 `agent` 参数：只读定义不能给 worker（subagent_def.go:84）。supervisor 非只读，不受影响。可以写明。

### S-6 验收不够可观察（user_visible_effect: false）

- 真实模型抽查的判据（“核对阶段读调用只落在清单文件上”）没有可量化阈值，也没有失败时的处置。建议：写明模型、任务、通过标准（派了至少一个 worker；核对阶段之后的读调用路径集合与清单文件集合的差为空）、失败时只改措辞再复测一次、仍不过则按 Q3=B 收窄。
- “经真实命令分发测试（GR110）”应具体到：`suga agent ls --json` 含 `{"name":"supervisor","source":{"kind":"builtin"}}`；同名项目定义覆盖时出现在 `shadowed`；`--no-project-rules` 下 builtin 仍在。
- 缺反向验证（AGENTS.md 验证节要求）：去掉 builtin 并入或去掉 exit 读取后，对应测试必须失败。
- 缺 `go test -race ./...` 与 Windows 行为（embed 路径用 `/`）的说明。

## SUGGESTION

- S-7：Q1–Q3 缺一项需要用户定的点：内置定义是否进入 `agent` 工具的 enum（见 S-1），这是真正影响所有会话的决定，应作为 Q1 的子问或新增 Q4（推荐：不进入 enum，只供 `--agent`）。
- S-8：Q3 与方案 1 的推荐一致，但 Q3=B 的“只放进 supervisor 正文”实际等于 Q1=A 后零影响普通会话；可在 Q3 写出回滚代价对比（B 不触发前缀变化）。
- S-9：D3“评测暂停”与“影响所有使用者的行为”并存，建议在发版说明里把方案 1 标成可单独回滚的行为变更。
- S-10：supervisor 正文用中英文？定义正文进入 `agent_prompt` 段，应与现有 i18n 约定一致，计划里写明。
- S-11：“约 1–2 个文件”改为实际估计（agentdef 3 个以上、agent.go 展示、测试、README），避免低估。

## 统计

- CORE_BLOCKING：2（S-1、S-2）
- CORE_CORRECTIVE：4（S-3、S-4、S-5、S-6）
- SUGGESTION：5（S-7–S-11）

## 结论：BLOCKED

S-1、S-2 修订后做一轮闭合确认。
