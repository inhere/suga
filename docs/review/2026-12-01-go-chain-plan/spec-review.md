# go 链实施计划 spec 评审（第 1 轮）

- 评审对象：`docs/plans/2026-12-01-go-chain-plan.md` Draft 0.1（提交 `3b66d1aa`）
- 输入：设计 `docs/design/2026-12-01-go-chain-design.md` Draft 0.3（已批准）；设计评审 `docs/review/2026-12-01-go-chain/`
- 轴：spec（对抗性）。评审重点：只读计划的实施者（sonnet 子 agent）能否照做并一次做对。
- 方法：逐项对照代码（main `3b66d1aa`）核实计划给出的签名、字段、取值、测试选择器与既有测试。没有跑测试。

## 结论

**BLOCKED**：有 1 条 CORE_BLOCKING（PP1）。另有 11 条 CORE_CORRECTIVE、5 条 SUGGESTION。

PP1 是计划层面的缺口：go 链按设计改变了 `:go` 的行为，会让若干既有单测与 ptye2e 场景失败。计划却规定既有测试只允许为适配签名做机械修改（第 113、244 行），又要求 `make smoke-go` 通过（第 258 行）。照做会在 T3 或 T4 撞上 fail-closed，或者实施者自行改写断言而计划没有授权。

## 发现

### PP1（CORE_BLOCKING，MISSING_FUNCTION）新语义会让既有 `:go` 测试失败，计划没有安排修改，还禁止修改

证据（按设计 D2/D3 推演；推回文字由规则证据 `plan_open`/`promise` 或本链计划步骤给出）：

- `internal/chat/chat_go_test.go:643-656` “a bare :go counts as the chain's first push”：scriptProv 每次都回答承诺句，回合内没有工具调用。按链的规则，第 1 个推回回合结束时无进展，`stalls=1`；D2 第 1 项（promise）再推一次；第 2 回合 `stalls=2`，以 `no_progress` 停。请求数变为 3，断言是 `Eq(2, prov.requests())`、`pushedCount==2`。
- `internal/chat/chat_go_test.go:269-281` `TestGoNoteReachesModelApart`：开链时计划有 1 个 pending 步骤，属于本链计划；回答“好的”没有进展，D2 用 `plan_open` 证据或计划步骤再推一次。断言 `Eq(1, prov.requests())`（`:276`）会失败。
- `internal/chat/chat_go_test.go:225-245` `TestGoEvidenceInvalidation` 的 compact 分支：`:go` 用计划步骤（`[继续] …`）推回，之后链再用 `plan_open` 证据推回 `[收工检查] …`。最后一个请求不再是 `:242` 断言的 `[继续] 计划还有 1 步未完成`。
- `test/ptye2e/chat_nudge_test.go`：② `:268`、`:272`（只推一次；trace 中 pushed 事件为 2）、③ `:298`（`:go 批准实施` 之后“no [收工检查] request”）、⑦ 中 “:go during a turn” `:397`（`pushRequests()==1`）。gonudge 假模型（`fakellm_test.go:568-578`）在推回回合里不推进计划，回答又每次命中 promise 与 plan_open，所以链会再推一次后才以 `no_progress` 停。`make smoke-go` 跑整个包（`Makefile:146-147`），这几个场景都会失败。
- 计划第 113 行（既有测试的改动只允许为适配新签名的机械修改）、第 244 行（T3：chat 既有测试除 `autoPushGate` 签名外不改即过）、第 258 行（T4：`make smoke-go` 通过）互相矛盾。

照做的结果：T3 波次末 `go test -race ./internal/chat/` 失败，按 fail-closed 规则停止；即使越过 T3，T4 的 `make smoke-go` 也会失败。

建议：在 T3、T4 列出受影响的测试及新断言（例如 ② 改为断言链以 `no_progress` 停、pushed 数为 4，或者给 gonudge 场景关掉链），把这些改动标为“语义变化导致的预期改动”并逐条写进提交说明。也可以在计划里明确：这几个场景改用 `:nudge off` 加无计划的假模型，以保留“单次推回”的原始意图。

### PP2（CORE_CORRECTIVE）`decideGoStep` 没有定义，chat 也没有能返回 done/wait/error 的判定替身

- 目标（第 23 行）要求对 `decideGoStep` 与 `goStopCode` 做单测，但 T3 只定义了 `goStopCode(goFacts)` 和带副作用的方法 `s.goChainStep(...)`（第 225、231-234 行）。D2 取推回内容的顺序、判定结果到停止码的映射（`judge_done/judge_wait/judge_error/done`）都写在这个方法里，没有可以单独测试的纯函数。
- chat 现有的替身是 `chatState.stallFinding`（`chat_turn.go:136-138`、`chat_nudge.go:446-452`、`chat_go_test.go:678-707`），签名返回 `(*NudgeFinding, bool)`，表达不了 done/wait/error。计划第 230 行写的是链分支直接调用 `StallJudge`，chat 单测因此无法构造 D3 第 11 行的三个判定停止码。设计“验证”要求每个停止码各一例。

建议：定义纯函数 `decideGoStep(facts, findings, planSteps, verdict) (push []NudgeFinding / line, stop string)`，并新增替身 `stallJudge func(ctx, sessionID, RunResult, StallInput) personal.StallVerdict`，nil 时用 runner 的实现。还要写明 `stallFinding` 替身与 `newStallHarness` 是保留还是迁移。

### PP3（CORE_CORRECTIVE）`runNudgeCommand` 在输入 goroutine 上读非原子的 `chain.active`，构成数据竞争

- `:nudge` 在回合中由输入 goroutine 执行（`steering.go:223-224`）。`nudgeState` 的约定是只有 mode 是原子的，其余字段归 turn goroutine（`chat_go.go:61-63`）。
- 计划第 238 行写的是“若 `chain.active` 则 `chain.stopReq.Store(true)`”。出口处 turn goroutine 会写 `active=false`，两边同时访问构成竞争，`-race` 下能被测出来。读到旧值还会让“改 `:nudge` 停链”失效。

建议：只要模式真的改变就无条件 `stopReq.Store(true)`（开链时会清零，所以在提示符处执行无害）；或者把 `active` 改成 `atomic.Bool`。同时写明 `goChain` 含 `atomic.Bool`，不得按值复制（go vet copylocks）。

### PP4（CORE_CORRECTIVE）`len(taskWake) > 0` 会把已被回合取走的通知当作待处理，造成误停

- wake 通道的缓冲为 1，任务一结束就发信号（`internal/cli/run.go:174-180`）。回合内 runner 会自己取走任务通知，这时 `taskNotice()` 返回 ""（`chat_input.go:173-177`、`chat.go:374-382`），信号却仍留在通道里。
- 链运行期间没有人消费这个信号。一个后台任务在链上结束后，之后每个出口都会判 `pending`，链被停下，主循环随后拿到空通知并 `continue`（`chat.go:800-805`）。设计 D3 第 5 行的条件是“`taskWake != nil` 且有通知”，计划第 232 行只写了 `len(...) > 0`。

建议：给 `tasks.Manager` 加一个不消费的查询（例如 `HasNotices(sessionID)`），通过 `chatInputSource` 的函数字段暴露给出口，用它判断；或者在计划里明确接受这个近似，并把它列为已知残余。

### PP5（CORE_CORRECTIVE）`planOwned` 只比较步骤文字，与设计“条目内容不同”不符

- 设计名词“本链计划”（设计第 68 行）的定义是“计划条目内容与开链快照不同”。计划第 228 行写的是 `open.Open > 0 || !slices.Equal(cur.Steps, open.Steps)`，忽略了状态。
- 反例：开链时旧计划已全部完成，链上的模型为新任务重写了一份步骤文字相同、状态重置的计划。这份计划不被当作本链计划，`plan_done` 永远不会触发，链只能以 `done`、`judge_*` 或 `no_progress` 结束。

建议：改为步骤文字或状态任一不同即算本链计划，例如再比较 `Open/Completed`，或保存每步状态。“进展”沿用设计的“只看步骤”。

### PP6（CORE_CORRECTIVE）按计划写的 goplan 假模型，⑰ 的反向验证不会失败

- 计划第 251 行规定 goplan “普通回合第一步写 `GoPlanSteps` 步计划（第一步 in_progress）”。⑰ 的“再开新任务 `:go`”如果是 `:go 文字` 或普通键盘回合，就会重写一份有未完成步骤的计划，此时 `cur.Open > 0`。即使去掉本链计划的区分（反向验证），第一回合后也不会出现 `plan_done`，测试仍然通过，无法证明 SF1。
- 现有 gonudge 也是在每个普通回合都写计划（`fakellm_test.go:568-578`），实施者照抄就会落进这个坑。

建议：写明 ⑰ 的步骤。先用 `:go` 跑完 2 步计划（以 `plan_done` 停）；再输入不加文字的 `:go`（继续回合，前缀 `[继续]`），或者一个不写计划的普通回合（例如加 `GoPlanOnce` 选项，只在第一个普通回合写计划）。断言链以非 `plan_done` 的码停止，并写明预期停止码（例如 `done` 或 `no_progress`）。

### PP7（CORE_CORRECTIVE）没写如何识别 `:go 文字` 开链回合；`appendRequest` 不存在

- `runOneTurn` 先调用 `beginNudgeTurn`，计划在这里清掉 `opening`；之后才执行 `if !injected && !pushTurn { s.nudge.request = line }`（`chat_turn.go:219-224`）。计划第 237 行要求“带文字 `:go` 的回合改为 `appendRequest(old, …)`”，但到这一行时，判断“这是开链的带文字回合”的标志已经清掉了。
- 仓库里没有 `appendRequest`（grep 无结果）。

建议：写明 `beginNudgeTurn` 额外返回 `goOpenText bool`，或者在 `goChain` 上保留一个只在本回合有效的标志。新建 `appendRequest(old, add string) string`，格式按设计 D7 为 `old + "\n" + "（用户追加：" + text + "）"`，old 为空时只用追加部分，并给出单测名。

### PP8（CORE_CORRECTIVE）若干 `-run` 选择器可能一个测试都选不中，反向验证因此看不到失败

- T2 wiring 的 `-run JudgeModelSpec`：现有用例在 `TestOriginJudgeSpec` 里（`internal/wiring/origin_judge_test.go:280`）。实施者在这里加子用例的话，`-run` 一个测试都选不中，输出 `ok … [no tests to run]`，反向验证同样看不到失败。
- T4 的 `-run 'GoChain'`：计划允许把场景加进 `chat_nudge_test.go`。如果作为 `TestChatGoNudge` 的子测试，同样选不中。
- T3 的 chat 正则 `GoChain|GoStop|AutoPushGate|DecideAutoPush|GoTurn` 选不中 `TestNudgeDecide*` 与 `TestRunTurn*` 风格的新测试；预判不改状态、链停后 auto 不推等用例很可能落在这类名字下。
- T4 第 3 项“场景加入 `make smoke-go`”在当前 Makefile 下无事可做（`Makefile:146-147` 跑整个包），可以删掉，避免实施者去改 Makefile。

建议：固定新测试的函数名，例如 `TestGoChain*`、`TestChatGoChain`、`TestJudgeModelSpecThinking`、`TestOriginJudgeMaxOutput`，`-run` 与之对应。另外要求每条 focused 命令的输出不得出现 `no tests to run`。

### PP9（CORE_CORRECTIVE）`cancelled` 的停止行显示规则与设计不一致

- 设计 D3 第 1 行写“`cancelled`（退出时不显示）”，D4 写的是 SIGINT 与二次 Ctrl-C 不显示停止行（设计第 167、186 行）。照此理解，Esc 或单次 Ctrl-C 取消回合、chat 继续运行时，应当显示停止行。
- 计划第 234 行写“非 `cancelled` 时显示”，第 239 行写“`cancelled` 不显示，不需要文案”，等于对所有取消都不显示。

建议：按设计区分“退出”（SIGINT 分支或 `turnEnd.exited`）与“取消但 chat 继续”，后者显示停止行，并补上 `status.go.stopped.cancelled` 中英文案。如果有意不显示，应回设计 Gate 说明理由。

### PP10（CORE_CORRECTIVE）漏了设计要求的反向验证“问句不停（`asks` 单测）”

- 设计“验证”的反向验证清单里有这一项（设计第 230 行）。计划 T3 的反向验证（第 242 行）与 T4（第 256 行）都没有列入，与目标第 5 条“全部做过”冲突。

建议：把“去掉 `asks` 检查，对应 chat 单测失败”加到 T3 的反向验证里。

### PP11（CORE_CORRECTIVE）停止行的文字格式与颜色没有落到任务里

- 设计 D4 规定停止行为 `⏹ :go 已停止：<原因>`，`plan_done`、`judge_done`、`done` 用普通提示色，其余用警告色（设计第 187 行）。计划第 234、239 行只写了键名，没有给出文案模板、13 个原因的中英文措辞，也没有说用 `render.Hint` 还是 `render.Notice` 之类的方法。

建议：在 T3 第 8 项列出中英文案模板，写明颜色到 Renderer 方法的映射，并加一条断言颜色或方法的单测。

### PP12（CORE_CORRECTIVE）`:go` 的帮助文本（cmd.ini `usage.go`）不在同步面里

- `internal/i18n/catalog/{en,zh}/cmd.ini:267` 的 `usage.go` 仍描述单次继续。T3 只改 `status.ini`，T5 只改 README、skills 与 CHANGELOG。改完之后，`:go -h` 与 `:help` 给出的说明会和实际行为不一致。

建议：在 T3 的 i18n 项或 T5 里加上 `usage.go`（中英）：开推回链、停止条件、10 次上限。

### PP13（SUGGESTION）T1 第 4 项的条件写得含糊

- `nudgeTraceParts`（`internal/personal/trace.go:562-583`）遇到未知 action 不会“显示异常”，只会输出 `action=go_stopped`，没有 reason 与 pushes。按计划的条件，实施者大概率会跳过这一项，`suga inspect trace` 的文本输出也就看不到停止原因。另外，`RecordNudge` 的 Name 是 `"turn"`，计划给 `RecordNudgeStop` 用的是 `name=go`；如果有意区分，应写明。

建议：改为必做：`action==go_stopped` 时追加 `reason=`、`pushes=`，并加一条单测。

### PP14（SUGGESTION）D6 注册表与读取器的细节应写全

- 计划第 187 行的注册表项写成 `...`。建议写明 `Reader: "model"`（与 `models.judge` 相同，`set` 时经 `dispatchConfigReader` → `ReadModelSettings` 校验，见 `settings_registry.go:113`、`:727-731`），并在 `effectiveConfigValue` 的 model 分支加上 `models.judge_thinking` 这个 case（`settings_registry_readers.go:144-160`）。还要说明是否加入 `isModelSelectionKey`（`config_candidate.go:55-58`），否则在 model 未配置时 `unset models.judge_thinking` 的行为与其他 models 键不同。

### PP15（SUGGESTION）D7 run 侧的单测没有可用的接缝

- 判定请求的选择写在 `run.go:489` 的调用点，`nudgeAfterTurn` 只接收 `prompt` 字符串（`internal/cli/nudge.go:48-49`）。计划要求的 cli 单测（第 194 行）只能走端到端（参照 `TestRunNudgeEndToEnd`）。建议抽出小函数 `stallRequest(ctx, runner, opts) string` 并单测它，反向验证也改在这个函数上做。

### PP16（SUGGESTION）出口事实的两处边界

- `failed` 只看 `runErr != nil`。`runner_finish.go:129-130` 有 `unexpected_status` 分支，会出现 `State == RunFailed` 而 `runErr == nil` 的情况。建议写成 `!cancelled && (runErr != nil || result.State == personal.RunFailed)`。
- 判定材料（第 230 行“存为本回合材料”）应在每个回合开始时清空：`nudgeDecide` 只在正常完成的回合调用（`chat_turn.go:344-350`），失败或 yielded 的回合不会覆盖上一回合的判定结果。

### PP17（SUGGESTION）补记 `len(deliveries)` 的读取时序

- 出口读的是通道长度的一次快照（`chat_input.go:163`，缓冲 8，`len` 读取是并发安全的）。快照之后到达的投递，要到下一个推回回合的出口才会被看到，链会多推一回合。这与设计已知残余 R2-11（Tab/插话）同类，建议在计划的剩余工作里一并记录，免得实施者误以为是缺陷。

## 已核实无误的部分（节选）

- `RunResult` 的字段 `TurnID/DeniedTools/WrapUp/EmptyFinal/Truncated/State/Status/ReturnedSteers`，以及 `RunInputRequired`、`RunCompleted`、`RunCanceled` 常量都存在（`runner.go:34-40`、`367-420`）；yielded 回合的 `State` 为 `RunInputRequired`（`runner_finish.go:121`），D3 第 3 行（`cut`）排在第 7 行（`asks`）之前，顺序正确。
- `deliveries` 是 `chan chatInputEvent`（缓冲 8，构造时总是非 nil）；`taskWake` 是 `<-chan struct{}`，可能为 nil，对 nil 通道取 `len` 得 0，不会 panic。
- `RecordEvent` 写入时用 `context.WithoutCancel`（`observe.go:138-139`），SIGINT 分支里 `s.ctx` 已取消也能记下 `go_stopped`。
- 设置注册表的保护分类测试 `TestProtectedClassification` 能被 `-run Protected` 选中；去掉 `Protected` 会失败。
- `stalljudge` 已有 `MaxTokens == 2048` 的同类断言（`stalljudge/judge_test.go:123`），可以照着写 originjudge 的测试。
- i18n 键 `status.go.*` 对应 `catalog/{en,zh}/status.ini` 里的 `go.*` 行，占位符格式为 `{name}`，与计划一致。
- 任务依赖顺序（T1 → T2/T3 → T4 → T5 → T6）正确；每个任务结束时都能编译（`StallFinding` 改为包装后签名不变；`autoPushGate` 改签名的影响只在 `chat_turn.go:454` 与 `chat_go_test.go:661,671`）。

## 第 2 轮（Draft 0.2，a0ac59e3）

- 评审对象：计划 Draft 0.2（提交 `a0ac59e3`），修订记录 0.2 行与 T1–T5 正文。
- 范围：逐条核对 PP1–PP17 的处理能否在代码上成立，以及 0.2 新增内容有没有引入新的 BUG、任务边界处的编译中断、`-run` 选不中的问题。第 1 轮已认可的部分不再展开。
- 方法：对照 main `a0ac59e3` 的代码逐项核实。没有跑测试。

### 结论

**BLOCKED**：有 1 条 CORE_BLOCKING（Q1，i18n 占位符写法，改起来是机械替换）。另有 4 条 CORE_CORRECTIVE、5 条 SUGGESTION。PP1–PP17 的处理大体成立，例外见 Q2–Q4。

### PP1–PP17 逐条核对

| 编号 | 0.2 的处理 | 核对结果 |
|---|---|---|
| PP1 | T3、T4 列出受影响测试，放开语义适配 | 测试列全了：chat 侧只有 `TestGoEvidenceInvalidation`（唯一经 `Run` 输入 `:go` 的用例）、`TestGoNoteReachesModelApart` 和 bare `:go` 子用例经 `runTurn` 跑 `:go`；ptye2e 只有 `chat_nudge_test.go` 用到 `:go`，①④⑤⑥⑧ 与 ⑦ 的 auto 子场景不经 go 链。③ 的 timeline 断言不受影响（`timeline.go:132` 跳过 injected 条目）。**但规定的适配手段在 chat 侧不成立，见 Q2。** |
| PP2 | 定义 `goStopCode`/`decideGoStep`，替身改为 `stallJudge` 返回 `StallVerdict` | 成立。`stallFinding` 替身只在 `chat_go_test.go:709,896` 两处使用，改动是机械的。`goChainUpdate` 类型未定义，见 S1。 |
| PP3 | `stopReq` 无条件置位 | 成立。`runNudgeCommand` 现在只存原子 mode，0.2 只加一次原子 Store；`goChain` 位于 `chatState.nudge` 内，与现有 `atomic.Int32` 同样不会被复制。 |
| PP4 | `Manager.HasNotices` 只查不取 | 方法存在（`tasks.go:770`，加锁读 `len(s.notices)`），不消费通知。**但接线条件比设计宽，见 Q3。** |
| PP5 | 本链计划按 `Raw` 比较 | 成立。`latestPlan`（`segment_handoff.go:134`）返回条目原始 JSON，开链时无计划为 ""，链上写计划后 Raw 必然不同。 |
| PP6 | ⑰ 用 `GoPlanOnce` | 基本成立，预期停止码未写，见 S3。 |
| PP7 | `beginNudgeTurn` 返回 `(push, opening)`；`goTurn` 内 `appendRequest` | 成立。调用点只有 `chat_turn.go:219` 和 `chat_go_test.go:213`；后者是表达式语句，丢弃两个返回值可以编译。`goTurn` 返回 ok 后 `chat.go:690` 立即进入 `runTurn`，`beginNudgeTurn` 是 `runOneTurn` 第一行，`opening` 不会被别的回合误取。`:go 文字` 回合 `!injected && !push && !opening` 不覆盖 `goTurn` 写好的 request，时序正确。 |
| PP8 | 测试名与 `-run` 对齐 | T1、T3、T4 的选择器都能选中现有测试和规定的新测试名（`TestStallFinding*`、`TestTurnPrompt*`、`TestNudgeTraceParts`、`TestRunTurnAutoPush`、`TestGoNote*`、`TestGoEvidence*`、`TestChatGoNudge`）。T2 cli 的新测试名没固定，见 S4。 |
| PP9 | Esc 取消显示停止行，退出不显示 | 成立。`cancelled` 在出口（`chat_turn.go:387`）之前已经算好；SIGINT 在 `:402` 提前返回，由该分支补记。 |
| PP10 | 补 `asks` 反向验证 | 已列入 T3。 |
| PP11 | 停止行文案与颜色 | `Hint`/`Notice` 两个方法都存在。**模板占位符写法错误，见 Q1。** |
| PP12 | `usage.go` 中英文案 | 已列入。现有测试不对 `usage.go` 的字面文本做断言（`chat_usage_test.go:239-255` 只比较 `commandUsageText` 与 `-h` 的输出是否一致），改文案不会打破测试。 |
| PP13 | `nudgeTraceParts` 必做，`name=go` | 成立。现有代码已有 `Name == "judge"` 分支（`trace.go:564`），`name=go` 的写法与它一致。 |
| PP14 | 读取器分支，不加 `isModelSelectionKey` | 可行，`ConfigTypeEnum` 存在。副作用见 S4。 |
| PP15 | 抽出 `stallRequest` | 成立。`nudgeAfterTurn` 的 `prompt` 只用于 `StallInput.UserRequest`（`nudge.go:61`），换成 `stallRequest` 不影响推回文本（`TestNudgeAfterTurnPromptText`）。实际类型是 `personalOptions`，计划已写“以实际 opts 类型为准”。 |
| PP16 | `RunFailed` 与每回合清空材料 | 成立。 |
| PP17 | 投递快照列为已知残余 | 已列入。 |

更正第 1 轮：PP1 第 1 条（bare `:go` 子用例）把请求数算成了 3。实际上这个子用例没有键盘回合，`:go` 推回一次，链再推一次（无计划、`toolOK=0`），之后 `stalls=2`，以 `no_progress` 停。请求数仍是 2，`pushed` 事件也仍是 2（`goTurn` 记 1 次，链推回记 1 次；`go_stopped` 的 action 不是 `pushed`）。所以这个子用例很可能不改也能过。

### 发现

#### Q1（CORE_BLOCKING，BUG）新文案的模板用了 `{{.n}}`/`{{.reason}}`，运行时不会被替换

- 计划 T3 第 10 项给的模板是 `:go 继续中（第 {{.n}}/{{.limit}} 次）`、`:go 已停止：{{.reason}}`，英文同样写法。
- catalog 用的是 gookit/i18n 的 `ReplaceMode`（`internal/i18n/i18n.go:150`）。它的渲染把每个参数 `k` 替换为 `"{"+k+"}"`（`gookit/i18n@v1.3.0/i18n.go:285`），现有文案也都写成 `{name}` 这种形式（例如 `status.ini:5`）。`{{.n}}` 里没有子串 `{n}`，所以不会被替换。
- 完整性测试抓不到：`TestCatalogParity` 只比较中英两边的占位符集合（正则 `\{[^{}]+\}` 在两边都匹配到 `{.n}`，结果相等）。计划列出的 chat 单测与 ptye2e 只检查 `⏹`、trace 的 reason 与 pushes，都不检查推回行和停止行渲染出来的文字。
- 照做的后果：每次链推回，屏幕显示 `⚠ … :go 继续中（第 {{.n}}/{{.limit}} 次）`；每次停链显示 `⏹ :go 已停止：{{.reason}}`。所有测试仍然通过。
- 修法：模板改为 `{n}`、`{limit}`、`{reason}`，并在 T3 新单测里加一条断言，检查渲染后的推回行含 `第 1/10 次`、停止行含 `已停止：计划已完成`。

#### Q2（CORE_CORRECTIVE）PP1 规定的适配手段“让替身判定返回 done”在三个 chat 用例里都不会生效

- 按 D2，链先用规则证据，其次用本链计划，最后才问判定。三个用例的回合结束时都有规则证据：`TestGoEvidenceInvalidation` 与 `TestGoNoteReachesModelApart` 有 pending 计划，命中 `plan_open`；bare `:go` 子用例的回答是承诺句，命中 `promise`。所以判定替身根本不会被调用，返回 done 也停不了链。
- `TestGoEvidenceInvalidation` 经 `Run(...)` 新建 `chatState`（`chat_go_test.go:233`），测试连替身都注入不进去。
- 能用的手段：
  - 两个有计划的用例：用 `scriptProv.onCall`，在第 0 个推回请求里给 repo 追加一条已完成的计划。这样 `cur.Open==0` 且 `Raw` 变化，第一回合就以 `plan_done` 停，原来的请求数断言可以保留。`TestGoEvidenceInvalidation` 的 `runner, repo` 是本地变量，同样可以这么做；compact 分支要注意 `:compact` 本身会不会发模型请求，让请求下标错位。
  - 或者不改测试数据，把请求数断言改成新值（2），并把内容断言改成按下标 `prov.last(1)` 取。
  - bare `:go` 子用例按上面的推演不需要改，只需要核对并改掉过时的注释（“one more is left”）。
- 建议在 T3 的适配条款里逐个用例写明手段，删掉“替身判定返回 done”这个说法。

#### Q3（CORE_CORRECTIVE）`taskPending` 没有限定 `taskWake != nil`，`tasks.wake_on_exit` 关闭时会误停在 `pending`

- 设计 D3 第 5 行的条件是“`taskWake != nil` 且有通知”。计划 T3 第 6 项在 `chat.go` 设置 `taskNotice` 的地方给 `taskPending` 赋值。那段代码的条件是 `opts.Tasks != nil`（`chat.go:372`），不看 wake。`run.go:212` 只有在 `WakeOnExit` 为真时才传 wake，所以存在 `Tasks` 非 nil、`taskWake` 为 nil 的配置。
- 这种配置下，后台任务在链上结束后，出口判为 `pending` 并停链，显示“有新消息或任务通知待处理”。但 chat 没有 wake，不会为这条通知起回合。按原来的路径，下一个推回回合里 runner 会在模型请求前自己取走通知（`personal/tasks.go:118`）。结果是误停，提示也不对。
- 修法：只在 `opts.TaskWake != nil` 时赋值 `taskPending`，或者在出口加上 `s.source.taskWake != nil`。另加一条单测：wake 为 nil 且有通知时，不判 `pending`。

#### Q4（CORE_CORRECTIVE）`stoppedThisChain` 的清除条件写成了条件句，按字面实现，auto 在链停后会一直失效

- T3 第 3 项写的是“其余键盘回合开新链时若 `chain.active` 则以 `user` 结束链并清 `stoppedThisChain`”。出口停链时已经把 `active` 置为 false，所以按字面理解，普通键盘回合永远不会清 `stoppedThisChain`，只有下一次 `:go` 开链才会清。
- 后果：`:nudge auto` 下用户跑完一条 `:go` 链，再输入新任务，模型承诺继续时，`decideAutoPush` 因为 `stoppedThisChain` 返回空，auto 不再推回，直到下一次 `:go`。设计第 188 行要求“用户下一次键盘输入开新链时 auto 恢复”。计划的测试清单只有“链停后 auto 不推”，没有恢复用例，所以这个错误发现不了。
- 另外，链停的那个回合，`nudgeDecide` 已经走链分支，不产生 auto 推回；停链后的下一回合要么是键盘回合（重置），要么是 injected 回合（`chainKeyboard=false`）。所以 `stoppedThisChain` 实际上只会在上面这种情况下起作用，而且起的是坏作用。
- 修法：写明“每个非推回的键盘回合开始时无条件清 `stoppedThisChain`；若 `chain.active` 再以 `user` 结束链”，并补一条单测，验证链停后的下一个键盘回合 auto 恢复推回。也可以评估是否直接去掉这个字段，改由链分支的前置条件保证。

#### Q5（CORE_CORRECTIVE）链上的判定调用没有写明要经过 `stallJudge` 替身

- T3 第 2 项把替身改成了 `stallJudge`，但第 5 项写的是链分支“调用 `StallJudge`（`IgnoreQuota: true`）”。如果实施者直接调用 `s.runner.StallJudge`，chat 单测就构造不出 `judge_done/judge_wait/judge_error`，与目标 1 中“D3 每个原因码”的单测要求冲突。
- 修法：写明链分支与 `askStall` 一样经 `s.stallJudge`（nil 时才用 runner）；也可以让 `askStall` 接收 `StallInput` 参数，两处共用。

#### S1（SUGGESTION）`goStopCode` 怎么算 `no_progress`，`goChainUpdate` 是什么，要写清

- `goStopCode(c, f)` 只读不改，却要判第 10 行 `no_progress`。它只能在函数内部根据 `f.cur`、`c.base`、`f.toolOK` 自己算出“本回合之后的 stalls”。如果直接读 `c.stalls`，会晚一回合才停（要连续 3 次没有进展）。建议写明在函数内部算出 `stallsNext` 再判断，并在单测里断言：连续 2 次无进展，在第 2 次出口就停。
- `goChainUpdate` 没有定义。建议给出字段 `{pushes, stalls int; base PlanSnapshot}`。

#### S2（SUGGESTION）`chat_go_test.go` 已有 908 行

- 按 Q2 加上 `onCall` 写计划的适配之后，文件会接近 1000 行。建议 T3 的完成标准把它列进行数检查；需要时把公共辅助函数挪进新文件。

#### S3（SUGGESTION）⑰ 写明预期停止码和计划完成后假模型的行为

- 建议写明：goplan 在没有未完成步骤时不调用 `update_plan`，只回答 `Reply`。这时 ⑰ 第二条链不算本链计划，`toolOK=0`，预期以 `no_progress` 停（pushes=2）。如果假模型在全部完成后仍写一份相同的计划，`toolOK>0` 每回合都算进展，场景会跑满 10 次，耗时变长，结论也变了。

#### S4（SUGGESTION）T2 cli 测试固定名字并写明模型夹具

- `-run 'ConfigSet.*JudgeThinking|StallRequest'` 依赖实施者自己起的名字。建议固定为 `TestConfigSetJudgeThinking` 与 `TestStallRequest`，并要求 focused 输出里不出现 `no tests to run`（第 1 轮 PP8 的后半条，0.2 没有写进去）。
- `models.judge_thinking` 走 `model` 读取器，又不在 `isModelSelectionKey` 里。没有配置 `model` 时，`config set models.judge_thinking off` 会因为 `ReadModelSettings` 报错而被拒（`config_candidate.go:35`）。测试夹具必须先配好 `model`；这个行为也建议写进 T5 的文档说明。

#### S5（SUGGESTION）`summary.go` 一并更新

- `cmd.ini:265` 的 `summary.go = 让模型继续（可附上自己的话）` 会出现在 `:help` 列表里。建议与 `usage.go` 一起改成“开推回链”的说法（中英）。

### 已核实无误（第 2 轮新增部分）

- `PlanSnapshot` 同时作为类型名和 `Runner` 的方法名，在 Go 里合法（方法不占包级命名空间）。
- `RecordNudgeStop` 复用了 `nudgeRecorder` 接口（`nudge.go:299`），签名与 `RecordNudge` 一致。
- `stallRequest` 的 `typed` 参数可以直接传方法值 `runner.LatestTypedRequest`；`turnPrompt` 的注入分支（`turn_prompt.go:34-55`）可以原样抽出。
- 任务边界不会出现编译中断：T1 只新增导出符号和包装；T2 依赖 T1 的 `LatestTypedRequest`；T3 的签名改动（`beginNudgeTurn`、`autoPushGate`、替身）在同一任务内覆盖了全部调用点（`chat_turn.go:219,454`、`chat_nudge.go:73-74`、`chat_go_test.go:213,661,671,709,896`）。
- 出口放在原 `autoPushGate` 处（`chat_turn.go:454`），在 `turnEnd.exited` 分支（`:459`）之前。二次 Ctrl-C 的回合先经过出口（`exiting` 时不显示），之后的兜底因为 `active` 已经为 false 而不会重复记录；SIGINT 分支（`:395-402`）在出口之前返回，由该分支补记。两条路径都不会记两次。
- `IgnoreQuota` 只需要绕过 `stallScreen` 的最后一行（`nudge_stall.go:128`）；成功工具调用与问句结尾的筛查在 `StallFinding` 主体里（`:44-53`），与它相互独立，T1 的反向验证可以照写。
