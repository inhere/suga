# 监督者流程实施计划：spec/可执行性评审

- 对象：`docs/plans/2026-12-09-supervisor-flow-plan.md`（Draft 0.1），提交 4c29e285
- 消费设计：`docs/design/2026-12-09-supervisor-flow-design.md` 0.4
- 轴：spec；轮次：1；只读评审，未改代码、未提交。
- 结果：CORE_BLOCKING 0；CORE_CORRECTIVE 7；SUGGESTION 6。

## 符号核对（准确项）

- `worker_changes.go`：`record`(:62)、`Text`(:114)、`Fill`(:132)、`changesRegistry.ExecuteTool`(:155)、`maxShellListed`(:20) 均存在。`record` 只经 `ExecuteTool`(:159) 调用，无其他调用点。
- `code_exec.go:409` 写 `Metadata["exit_code"]`，值是 `int`（`ProcessState.ExitCode()`，被杀为 -1）。非 0 退出码不置 `IsError`（:402 起返回 `nil` 错误），所以失败命令会进入 `record`，T1 前提成立。
- `builtin_skills.go`：`builtinMarker`(:55)、`hashBytes`(:178)、`readBuiltinMarker`(:187)、`hashFiles`、`installBuiltinSkill`、`moveAside`/`renameIntoPlace` 存在。
- `agentdef`：`Parse(path,data)` def.go:95、`Load` load.go:50、`Find` load.go:99、`Source` def.go:30-38 与计划一致。
- `agent_flag.go`：`agentRoots`:33、`loadAgent`:43、`loadDispatchable`:65、`resumeAgent`:112、`applyAgent`:142 均存在。`wiring.SessionAgent` 在 `runtime_methods.go:188`，`AgentOptions` 在 `agent_options.go:15`。
- 测试名：`TestManifestNoDefinitions`(manifest_definition_test.go:79)、`TestExampleAgentDefinitions`(agent_test.go:168)、`TestAgentResume`(:216)、`TestAgentTool`(native/agent_test.go:50)、`TestAgentWorkerSchema`(agent_worker_test.go:78)、`layering_test.go` 均存在。
- `git cat-file -t f1676ff` 为 commit；`repo-fix-glob` 在 `docs/design/2026-12-08-subagent-value-eval-design.md`。
- `agentdef.Load` 只读 `*.md`（load.go:62），标记文件 `.suga-builtin.json` 放在 agents 目录里不会被当成定义。
- 文件路径定义不进派发列表：`loadDispatchable`(agent_flag.go:72) 只遍历 `agentRoots` 的 `Defs`，`--agent` 路径不经过它，所以“天然成立”，但需要测试固化（见 P-5）。

## 发现

### P-1 CORE_CORRECTIVE（user_visible_effect: true）：在 `agentRoots` 里释放，会让只读诊断命令写盘

- 证据：
  - 设计 0.4 第 92 行：skill 释放约定“只读诊断命令不释放”。`skills.go:36` 的 `buildReadOnlySkillRegistry` 就是为此存在，从内嵌资源枚举而不落盘。
  - 设计第 113 行只列“启动、`agent ls`、ACP 加载定义”三个释放时机。
  - 计划 T2 动作：“`agentRoots` 在返回前调用释放”。`agentRoots` 的调用者包括 `manifest.go:32`（`loadDispatchable`，`suga inspect manifest`，只读诊断）。因此 `inspect manifest` 会往 `$SUGA_HOME/agents/` 写文件，与设计及 skill 约定冲突。
  - 另一面：若 manifest 不释放，它报告的 `agent` 工具 enum 会与 chat 实际所见不同（缺 4 个内置定义）。
- 改法：计划写明 manifest 的处理，二选一：
  - 把释放放进“会话/ACP/`agent ls`”的入口（`setDispatch`、`applyAgent`、`acp.go:116`、`acpAgents`、`agent ls`），`agentRoots` 本身保持纯读；manifest 的 dispatch 另用“读盘 + 补上尚未释放的内嵌定义”，与 `buildReadOnlySkillRegistry` 同构；
  - 或在设计里明确“manifest 也释放”并写入完成标准。
- 无论哪种，T2 加一个用例：`inspect manifest` 在空 SUGA_HOME 下的行为（不写盘或有意写盘）有断言。

### P-2 CORE_CORRECTIVE（user_visible_effect: false）：“已知连带影响”漏列多数受影响的现有测试，T2 验证命令选不中它们

计划只列了 `TestManifestNoDefinitions`。释放使每个 SUGA_HOME 多出 `architect`、`coder`、`supervisor`（`reviewer` 若用户同名文件无标记则不动）。经 grep 与代码阅读，下列用例会受影响（未实跑，需实施时以运行结果为准）：

- `internal/cli/agent_test.go` `TestAgentList`（:128）：`json` 子用例断言 `len(l.Agents)==2` 与 `Agents[0]/[1]` 的下标，加入 3 个内置定义后下标和数量都变。
- `internal/cli/agent_dispatch_test.go`：`TestAgentListDispatch`（:118）的行集合；`TestRunAgentDispatch`（:178）的 enum 断言（:190、:200、:207、:212、:218，例如 `[]any{"helper","plain","reviewer"}`）；`TestACPAgentDispatch`（:226）的 enum 断言（:253-262）。
- `internal/cli/acp_agent_test.go`：:136 `[]string{"coder"}` 等 `acpConfigValues` 断言（SUGA_HOME 为 `shortTestHome`，会释放）。
- `internal/cli/manifest_definition_test.go`：`TestManifestNoDefinitions`（:79）及其中 :189 对 `agent ls` 的引用。
- `internal/cli/manifest_test.go`、`manifest_t10_test.go`、`preferred_tools_manifest_test.go`、`rules_inspect_test.go`：经 `TestMain` 共享的 SUGA_HOME 或 manifest 的 `agent` 工具行，可能受影响。
- `test/ptye2e/chat_agent_def_test.go`、`chat_agent_dispatch_test.go`（build tag `ptye2e`）：若其 SUGA_HOME 为空目录则同样多出 3 个定义。

T2 的验证命令 `-run 'TestReleaseBuiltinAgents|TestManifestNoDefinitions|TestAgentList|TestExampleAgentDefinitions'` 只选中其中一部分（`TestAgentList` 前缀会带上 `TestAgentListDispatch`），选不中 `TestRunAgentDispatch`、`TestACPAgentDispatch`、`acp_agent_test.go`，T2 提交本身会是红的，要等波次末全量才暴露。

- 改法：把上面清单写进计划的“已知连带影响”，T2 动作加“把这些断言改成相对内置定义的增量（或在测试里用 `agents` 目录预置同名文件/标记，避免被释放）”，验证命令改为 `go test -count=1 ./internal/cli/ ./internal/wiring/` 全包，完成标准写“cli、wiring 全包通过”。

### P-3 CORE_CORRECTIVE（user_visible_effect: false）：T4 漏掉 `TestAgentSchemaBaseline` 与其 golden

- 证据：`pkg/agentcore/tools/native/agent_def_test.go:44` `TestAgentSchemaBaseline` 把 plain/tasks/full/models 四种配置的完整 Schema（含 `Description`）与 `testdata/agent_schema_baseline_76ac0236.json` 逐字比较。T4 改 `agent.go` 的 `Description` 与 `workerDescription` 后，该用例必然失败。设计第 84 行只提到 `agent_test.go`、`agent_worker_test.go` 的字符串断言和 manifest golden，没有这个文件；计划 T4 文件列表与验证命令（`-run 'TestAgentTool$|TestAgentWorkerSchema'`）同样没选中。
- 改法：T4 文件加 `agent_def_test.go` 与 `testdata/agent_schema_baseline_76ac0236.json`，并写清处理方式：文件名带基线提交号、语义是“无定义时与基线逐字相同”，描述被有意改动后不再是基线。建议改为“重新生成并改名（如 `agent_schema_<新基线>.json`），注释说明描述变更来自本批”，或把基线比较改成“去掉定义后 enum 与参数结构相同，描述单独断言”。验证命令改跑 `./pkg/agentcore/tools/native/` 全包。

### P-4 CORE_CORRECTIVE（user_visible_effect: false）：manifest golden 的 Windows 版本无法在 T2 的容器环境里重新生成

- 证据：`manifest_definition_test.go:30-35` 说明 golden 按平台各一份（`manifest_no_definitions.{linux,windows}.golden.json`），“each was recorded from the baseline on its own platform”，Windows 版带 `session_message` 差异。计划 T2 要“改为只有内置定义时的 golden”，但 T2 由 sonnet 在容器里做，只能生成 linux 版；windows 版要在主机录。计划的波次末主机 `go test` 只做校验，没有生成 windows golden 的步骤和责任人。
- 另：该用例的前提（“无定义时与基线逐字相同”）被改成“只有内置定义”后，测试名 `TestManifestNoDefinitions` 与注释会误导。
- 改法：T2 动作加“linux golden 在容器录，windows golden 经主机 job（`SUGA_WRITE_MANIFEST_GOLDEN`）录并提交”，或让该用例把内置定义从 manifest 的 dispatch 里排除，继续对比原基线 golden（与 P-1 方案联动，改动最小）。

### P-5 CORE_CORRECTIVE（user_visible_effect: false）：T3 会话 meta 写入位置与比较规则不够具体

- 证据：
  - meta 的 `agent.name` 来自 `AgentOptions.Name`，由 `applyAgent`（agent_flag.go:180 `Name: eff.Name`）写入，`Meta()`（agent_options.go:35）原样写成 `{"name","source"}`。对文件定义，`eff.Name` 是文件名主干（如 `myagent`），不是路径。计划写“`AgentOptions` 记录值改用调用方给的引用”，但没点出需要改的是 `applyAgent` 这一行（`Name` 还被 ACP `agent_option.go:51/88/120` 用作比较与记录，不要动）。
  - `resumeAgent`（:112）直接用字符串 `name != o.Agent` 比较。路径要先 `Abs`+`Clean`，Windows 上还要不分大小写与统一分隔符，计划只写“按绝对路径比较”。
  - 设计 2b 写“同名或同路径”都算一致：`--agent ./reviewer.md` 对记录 `reviewer`（命名定义）如何判定，计划未定。
  - 文件路径会话被 ACP 恢复时 `loadAgent(<绝对路径>)` 会报 not found（`acp_agent.go:25`）；设计说 ACP 不变，但至少要有一句行为说明。
- 改法：T3 写明：
  - `applyAgent` 对文件定义把 meta 的 `Name` 设为绝对路径（`Source` 为 `file <abs>`），启动行仍显示 `eff.Name`；
  - 新增 `sameAgentRef(a, b)`：两边都是路径时 `Clean` 后（Windows `strings.EqualFold` + `ToSlash`）比较，一边是名一边是路径时按不一致处理，并给用例；
  - 加“路径定义不进 `loadDispatchable`”的用例（天然成立，但需要断言固化）；
  - 说明 ACP 恢复路径会话的报错文案。

### P-6 CORE_CORRECTIVE（user_visible_effect: true）：释放用的临时文件若以 `.md` 结尾，崩溃残留会被当成定义加载

- 证据：`agentdef.Load` 把目录里所有 `*.md` 当定义（load.go:62）。计划 T2：“写入用同目录临时文件加重命名”，没有限定临时文件名。skill 的临时目录无此问题，因为 skill 按目录发现；单文件定义则不同：残留的 `supervisor.md.tmp` 无害，但 `.supervisor.md`、`supervisor.tmp.md`、`supervisor-123.md` 会作为定义出现在 `agent ls` 和派发列表里（名称与文件名不符会变成一条 Errors 行）。
- 改法：T2 规定临时文件名以非 `.md` 结尾（如 `<name>.md.tmp-<pid>`），并加用例：写入中途失败后目录里不出现多余的定义。

### P-7 CORE_CORRECTIVE（user_visible_effect: false）：T2/T3 文件清单漏掉含“.suga/agents”或 `--agent` 文案的源文件

- 证据：
  - `internal/cli/run.go:291` 的 `--agent` 帮助文字写“`<name>` (`<workspace>/.suga/agents` or `$SUGA_HOME/agents`...)”，T3 之后要加“或 .md 文件路径”；
  - `internal/cli/agent.go:125` 的空列表提示“put <name>.md in .suga/agents/ ...”；
  - `agentdef/load.go` 的错误文案“looked for %s.md”、`def.go:36` 的 `Source.String()` 注释；
  - README.md:198 里“This repository's `.suga/agents/{architect,coder,reviewer}.md` are examples”需改写；:193 的“`config/agents/*.md` fields”指的是旧格式，移动后与新目录 `config/agents/` 同名易混，改文案时一并澄清。
- 改法：把 `run.go`（以及 chat 注册 `--agent` 的位置）与 `agent.go` 加入 T3/T2 文件列表，完成标准加“`--help` 文案已更新”。

### P-8 SUGGESTION：T4 “描述长度差 ≤400”的断言需要固定基线值

`Description` 有 4 种组合（tasks 有无 × worker 有无，另有 models）。“测试计算改前后长度差”无法在测试里算出“改前”，需要把改前各组合的长度写成常量（或引用 P-3 的基线 json）。建议约束 4 种组合中最大增量 ≤400，并写明按哪个组合算。`Description` 目前只依赖 `t.tasks != nil`、`t.worker` 两个类型开关（agent.go:196-217），“只依赖类型开关”约束与现有结构一致，新增句子放在对应开关分支里即可。

### P-9 SUGGESTION：`TestExampleAgentDefinitions` 不能直接用 `agentdef.Load` 读嵌入 FS

`Load` 只接受目录路径并用 `os.ReadDir`（load.go:53）。计划写“改读嵌入的 `config.Agents`”，实现时要用 `fs.ReadDir` + `agentdef.Parse(path,data)`（`Parse` 要求名称等于文件名主干，路径传 `agents/<name>.md` 即可）。建议在 T2 写明，避免执行者改 `agentdef.Load` 的签名。

### P-10 SUGGESTION：释放入口给 cli 的接口形态

`ReleaseBuiltinAgents(sugaHome, version string, src fs.FS)` 的 `version` 在 wiring 里是包内变量 `buildVersion`（builtin_skills.go:45 用法），cli 的 `agentRoots` 拿不到。建议同 `sugaHomeWithBuiltinSkills` 的做法，再加一个导出的薄封装（如 `wiring.ReleaseBuiltinAgentsInHome(home string)`，内部取 `buildVersion` 和 `config.Agents`），`agentRoots` 只调用它。

### P-11 SUGGESTION：释放被每次加载调用，需写明廉价快路径与并发语义

`agentRoots` 在一次 chat 启动里至少被 `loadAgent`、`setDispatch` 各调一次，ACP 每个 prompt 重载（README:201）。计划应写明“嵌入哈希与标记一致且文件都在时只读不写”的快路径（skill 版的 `maps.Equal` 提前返回）。标记是四个文件共用的一份：两个进程同时升级时，后写者可能覆盖前者的条目，后果是文件被判为“无记录/改过”而不再自动升级（无害但静默）。建议标记读改写用同目录临时文件加重命名，并在注释里写明该后果。

### P-12 SUGGESTION：补两个释放用例

- 用户删除了已释放的文件（标记有记录、文件不存在）：设计第 113 行规则是“不存在则写”，会复活被删文件；用例要固化这个行为，或明确设计意图。
- 标记文件损坏/不可解析时整个 agents 目录按“用户自己的”处理，与 skill 的 `readBuiltinMarker` 行为一致，加一条用例。

### P-13 SUGGESTION：T1 需更新现有测试文件的说明

T1 文件只列 `worker_changes.go` 与新建测试。现有 `subagent_worker_test.go:172` `TestWorkerChangesCounts` 经 `ExecuteTool` 走 `record`，其 `"sh"` 结果无 `Metadata`，改后会输出 `(exit ?)`。该用例对 `$` 行只做反向断言，不会失败，但新用例的 `-run 'TestWorkerChanges'` 会同时选中它，建议在 T1 里写明“新用例命名为 `TestWorkerChangesExit…`，并确认旧用例仍通过”。另外后台运行的 `shell_exec`（返回 task 元数据而非 `exit_code`）也会落到 `?`，建议加一条用例说明。

## 波次与可追溯性

- T1（wiring/worker_changes*）、T2（config/、wiring/builtin_agents*、agent_flag.go、manifest golden、README）、T4（pkg/agentcore/tools/native/agent*.go）文件互不重叠，波次 1 并行成立；但 P-3 把 `agent_def_test.go`/golden 加入 T4 后仍不与 T2 重叠。T3 与 T2 同改 `agent_flag.go`、`agent_test.go`、README，放在 T2 之后成立。
- 设计 0.4 条目追溯：方案 1/2/2b/3、D4–D7、`supervisor` 正文均有对应任务；`agent ls` 与 ACP 的释放时机见 P-1；“manifest 不受影响”的前提见 P-1、P-4。无遗漏的设计条目。
- 完成标准多数可观察；T2 完成标准需加入 P-2 的包级通过，T4 需加入 P-3。

## 结论

CORE_BLOCKING 为 0，计划结构与符号基本准确，可在修订 P-1 至 P-7 后进入实施。P-1 是与设计 0.4 约定的偏差，修订时需要二选一并回写；其余为计划补全。

PASS
