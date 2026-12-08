# 子 agent 使用 agent 定义 实施计划 评审 第 2 轮（规格/可执行轴，阻断闭合）

- 对象：`docs/plans/2026-12-08-subagent-definitions-plan.md` 0.2
- 提交：0ff022cc
- 轴：spec
- 轮次：2（只核对第 1 轮 P-1…P-7 的闭合与修订是否引入新 CORE_BLOCKING，不扩范围）

## 第 1 轮条目闭合

| ID | 级别 | 状态 | 依据 |
|---|---|---|---|
| P-1 | CORE_BLOCKING | 已闭合 | T2 子 runner 同时填 `AgentPrompt` 与 `AgentMeta`。`segment.go:208-211` 因此会用定义正文，`runner_sessions.go:173-175` 写子会话 `Meta["agent"]`。`RunChild` 自己加的 meta 键（kind/parent/agent_type/parent_turn/parent_call，`personal/subagent.go:99-108`）不含 `agent`，所以 extra 合并不会覆盖或冲突。父会话是另一个 session，Meta 互不影响。`AgentMeta` 在 personal 内只有这两处使用（已 grep），不会产生别的副作用。T2 验证已加入“子会话系统提示词含定义正文”。 |
| P-2 | CORE_BLOCKING | 已闭合 | 新增 T3b，状态行显示 `<description> · <agent>`。`agentCallDetails` 解析的是工具调用参数 JSON（`render_agents.go:152-160`），`agent` 参数在其中，可以解析出来。T4 改为断言屏幕状态行，并让子 agent 回合稍慢（假模型的 ChildDelay 已有先例），因此可以观察到。 |
| P-3 | CORE_CORRECTIVE | 已闭合 | `Dispatch` 只放 `Check` 通过的定义；`agent ls` 对 `Check` 失败的定义把错误填进 `dispatch_error`，T3 用例覆盖了三种情形。 |
| P-4 | CORE_CORRECTIVE | 已闭合 | `dispatchEnv{types, parentTools, models}` 可以在 `Open` 内构造：`modelSpecs` 在 `runtime.go:451` 已有；worker 开关由 `wireWorker`（`runtime.go:652`，`runtime_worker.go:34`）决定，开启后 `sa.worker != nil`；`personal.New` 在 `runtime.go:760`。所以过滤和 `SetDefinitions` 放在 652 之后、760 之前，就能拿到真实的类型集。小偏差见 S-2。 |
| P-5 | CORE_CORRECTIVE | 已闭合 | chat/run 在 `guardResumeCwd` 与 `applyAgent` 之后只做字段赋值；ACP 在 `opts` 声明并执行完 `if agent != nil` 块之后赋值；T3 有 `--agent X` 时可派发 Y 的用例。 |
| P-6 | CORE_CORRECTIVE | 已闭合 | 明文写了“不给 `agent ls` 加任何参数”，`--no-project-rules` 只在 chat/run 加载时过滤；新增参数列为 Semantic Amendment。 |
| P-7 | CORE_CORRECTIVE | 部分闭合，仍开放 | 后台路径已闭合：`startAgentTask` 的 `r.Label`（`agent.go:372-389`）进入任务结束事件。前台路径没有 Reporter，trace attr 只来自工具结果 `Metadata`（`observe.go:514-519` 读 `res.Metadata`，由 `agentResult` 生成，`agent.go:263-286`）。计划写“前台与后台两条路径都 `r.Label`”“值由 T1 的 Label 提供”，前台照做会缺 attr，要到 T4 的 trace 断言才暴露。改法：T1 在 `req.Agent != ""` 时让 `agentResult` 与 `startedResult` 的 metadata 写 `agent`，后台再加 `r.Label("agent", …)`；expected symbols 中“工具结果 `Label`”一处同步改正。user_visible_effect：前台派发的 trace 事件没有 `agent` attr。 |

## 新引入问题

未发现新的 CORE_BLOCKING 或 CORE_CORRECTIVE。

### SUGGESTION

- S-1 T3b 的文件只列了 `render_agents.go`，但 `agentProgressState` 定义在 `internal/chat/render.go:195`。把它补进文件列表，避免弱模型去另找或重复定义类型。
- S-2 `dispatchEnv` 计划写“不再读配置”，但扣除 disabled 只能调用 `DisabledToolNames()`（`tools_disabled.go:19/63`，读配置）；成本很低，措辞改为“复用 `Open` 已有的 modelSpecs 与 worker 开关，disabled 照现有函数读取”即可。
- S-3 `DispatchReasons` 用默认配置构造 env 时，worker 是否计入要写明。入口开关 `Worker.Enabled` 只在 chat 打开，ls 无法得知入口。建议 ls 按“chat、无 `--agent`”的配置给原因（worker 计入的条件为 `agents.worker`），README 注明 run/ACP 只读回合可能更窄；`agents.enabled: false` 时所有定义的原因写“sub-agents disabled”。只要按此写明，原因在 chat 下准确，在其他入口最多偏宽一类（只与 worker 相交的定义），不影响能力边界。
- S-4 T4 中“工具结果含 `explore · reviewer`”应写明数据来源：`inspect trace --json` 的事件只有 attrs，不含完整结果文本；建议改为断言假模型记录的下一次主会话请求里的 tool_result 内容（`fakellm_test.go` 的 `requests`），与“子 agent 收到的工具表/系统提示词”取同一来源。

## 结论

CORE_BLOCKING 0（P-1、P-2 已闭合），CORE_CORRECTIVE 仍开放 1（P-7 前台部分），新 CORE_* 0，SUGGESTION 4。

PASS
