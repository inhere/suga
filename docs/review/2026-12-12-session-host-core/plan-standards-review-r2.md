# suga 宿主核心抽取实施计划 Draft 0.2 评审：standards/治理轴第 2 轮（闭合确认）

- 评审对象：`docs/plans/2026-12-12-session-host-core-plan.md`，Draft 0.2，提交 `f60eaa39`；同一提交中设计 0.4 的一处验证身份纠正
- 上一轮：[plan-standards-review.md](plan-standards-review.md)（Draft 0.1，BLOCKED，HP-1～HP-8）
- 轴：Standards/Governance；思考模式 `RIGOROUS`；只读
- 本轮核对：
  - 计划引用的 ptye2e 测试名：`TestChatApproval`、`TestChatInterrupt`、`TestChatToolCtrlC`、`TestChatDanger`、`TestChatTrashLimit`、`TestChatOriginJudge`、`TestChatOriginRemember`、`TestChatMemory*`、`TestChatRules`、`TestChatWorker`、`TestChatAddDir*`、`TestChatSessionMessage`、`TestChatShortName`、`TestChatResumeLive`、`TestChatAgent*`、`TestChatHeldSessionMessageStoredInjected`，全部存在；
  - acpserver 的回归用例：`TestACPPromptErrorCarriesErrorKind`、`TestPromptErrorCarriesQuotaReset`、`TestPersonalACPCancelEndsActivePrompt`、`TestPersonalACPEmitsUsagePlanAndEditDetails`、`compat_test.go`、`denial_test.go`，全部存在；
  - `chat_approval_test.go:93-110` 断言审批时 Ctrl-C 显示“已取消”；
  - `personal/undo.go:118,219,245` 的 `HeldLock` 字段及其唯一赋值点 `undo_runner.go:14`；
  - `acpserver/session_list.go:195,274` 已实现 `ResumeSession`/`CloseSession`；
  - `Makefile` 中没有 `smoke-run`；
  - `internal/chat` 中仍引用 `personalprocess.*` 的非测试文件；
  - `docs/usage/gofer-personal-agent.md:3`、gofer `docs/capabilities.md:57` 对 `suga`/`suga-acp` 两种 agent 的说明。

## 第 1 轮发现的闭合情况

| ID | 判定 | 0.2 依据 | 说明 |
|---|---|---|---|
| HP-1 | 已解决 | `:162`、`:166-168` | 照原样迁移 `fmt.Errorf("确认被取消: %w", context.Canceled)`；characterization 断言 `errors.Is` 与 `Error()` 文本，在 T04 合并提交上回放；反向验证去掉 `%w` 后失败；ptye2e `TestChatApproval` 本身断言“已取消” |
| HP-2 | 已解决（附 HG-R2-1 的 owner 补充） | `:203`/`:205`（T08 判死删除）、`:317-318`（T15 释放与交互打标）、`:362-363`（T19 登记失败）、`:373-374`（T20 回执失败）、`:386-387`（T21 断开客户端）、可追溯性 `:448` | 设计 GR109 表六行都已分到任务的动作，并在验证里写了注入失败与 Warn 断言 |
| HP-3 | 已解决（遗留一处 owner 冲突，见 HG-R2-1） | T22 `:395`、T17 `:344`、T07 `:182` | T22 改用 `go test ./internal/cli/ -run 'Run'`（`TestRun*` 存在）；T17 改为可机械检查的 `go list` 与 grep 条件；T07 行号已更正 |
| HP-4 | 已解决 | T15 `:296-313`，T19 `:359`、T22 `:394` | `OpenOptions` 给出完整字段表（含 `Claim`、`TurnRunner`、`NewTitle`、`Frontend`），并列了返回方法与三个错误类型；T19、T22 用同一组字段名 |
| HP-5 | 已解决 | 统一约定 `:97`；T05 `:166`、T09 `:221`、T11 `:249`、T21 `:382` | 波次 A 的等价声明有 characterization 与基线回放；T21 快照写明了基线（T18 合并提交）和录制方式 |
| HP-6 | 已解决（附建议） | `:90-97` | 运行目录、环境、ptye2e 写法、纯移动判定、包级测试的例外理由统一写在一处。纯移动判定的命令组合还可以更机械，见 HG-R2-2 |
| HP-7 | 已解决 | `:185`、`:189`、`:35` | `workerQuestion` 加 `kind`/`options` 参数，五层各一个用例；范围与 T24 的文档路径一致 |
| HP-8 | 已解决 | `:45` | 写明 acpprobe 只读本机已有凭据，不新增或改变 Secret 处理 |

## 0.2 新增内容的检查

- 统一约定（`:90-97`）：
  - 集中写一次，避免每个任务重复，符合 SR1101/SR1102；
  - 包级测试只用于纯移动与跨文件迁移，理由写清了；其余任务以 focused 用例为准，包级与全量放在波次 Gate，与 SR1407 及合同一致。
- 波次 B 的中间态约定（`:122`）：每步结束时 chat 仍由 `chat.Run` 驱动、屏幕不变，每步跑容器全量 ptye2e，T17 另加 Windows。这样 B 波次每个合并点都可以回退，恢复点清楚。T11 的“改动后（T12–T17 每步）同样通过”（`:249`）没有写明中间步骤是否也在 Windows 上跑，见 HG-R2-3。
- `OpenOptions` 字段表（`:296-313`）：
  - 满足合同“跨任务调用的函数写出签名、返回格式、错误类型”的要求；
  - `Hooks` 的类型写的是“现有 hooks 运行器类型”，不精确，但它指向唯一的现有类型（`internal/hooks` 的 Client），不构成歧义；
  - `TurnRunner` 工厂放在 `cli/acp.go`（T19），符合 GR108。
- GR109 分配：见 HP-2，逐行闭合。
- 基线快照：
  - 统一流程是 `git archive <基线>` → 拷入用例 → focused 运行，各任务写明了自己的基线提交；
  - T21 在 T18 合并提交上录 `tool_call` 序列，改动后断言“除新增 content 外逐字段相同”，符合合同对等价声明做基线回放的要求；
  - T11 第 8 组中 `ClearContext` 在 chat 里没有入口，改用单测，并按合同注明了替代证据。
- 可追溯性（`:432-450`）：
  - 覆盖设计的用户可见结果 1–4、S2、D6/D7/D8、HS2-1/HS3-1/HS3-2、事件类型、S7，以及 GR104、GR108、GR109、GR110；
  - 每行都指向有对应验证的任务，没有无法追溯的任务。
- 范围：0.2 没有新增设计之外的能力。T12 改 `UndoCore.HeldLock` 的签名只影响 `internal/personal` 内部（唯一赋值点 `undo_runner.go:14`）；T13 提前搬 Notice 文案只是调整顺序，没有新增内容。
- 结构：
  - 修订记录逐条对应了 HP/PL 的 ID；
  - 状态行、跟踪 issue、`host_or_non_offline_action=REQUIRED`（恰好一处）、Capability Discovery 三表都在；
  - 456 行，不需要拆分。

## 设计 0.4 第 402 行 `-a suga` → `-a suga-acp`：认可按验证身份纠正处理，不升版本

- 依据：
  - 设计 S6 这一条验收的语义一直是“gofer 经 ACP 拉起的会话出现在 `suga ps`、可被投递、结束后释放”（用户可见结果 2）。
  - `-a suga` 按 `docs/usage/gofer-personal-agent.md:3` 是一次性 CLI（run）agent，`suga-acp` 才是常驻 ACP agent；原文写的 agent 名与它要验证的对象不一致，属于验证命令的身份错误。
  - 补上的“常驻 job + `gofer job say` 发下一条 Prompt”是 gofer 现有的 ACP 持续会话用法（gofer `docs/capabilities.md:57`），也是验证“空闲投递并入下一个 Prompt”的唯一途径。它没有新增或改变验收项、范围、风险或用户结果。
- 按 SR1103 与设计合同，这属于不改变读者执行结果语义的纠正：沿用 0.4，在 Git 留痕即可。提交 `f60eaa39` 的 message 已写明“verification identity fix, no version bump”，留痕成立。
- 附带建议：下次设计因语义原因升版本时，在修订记录里顺带提一句这次纠正，方便只读修订表的人对上。这一条不影响结论。

## 新发现

### HG-R2-1 CORE_CORRECTIVE：`delivery_images.go` 没有分配 owner，T17 的完成标准会因此无法满足

- 证据：
  - T17 的完成标准（`:344`）要求 `go list -f '{{join .Imports "\n"}}' ./internal/chat | grep -E 'internal/personal/process$'` 为空。
  - 目前 `internal/chat` 中引用 `personalprocess.*` 的非测试文件有 `chat.go`、`chat_delivery.go`、`chat_turn.go`、`delivery_images.go`、`session_claim.go`、`session_name.go`、`steer_send.go`。其中 `delivery_images.go`（投递图片校验，`verifyDeliveryImages`，被 `steer_send.go:46` 调用；盘点第 30 项把它定为宿主语义）不在 T14、T15、T16 任何一个任务的“文件”清单里。其余文件分别归 T14（`chat_delivery.go`）、T15（`session_claim.go`、`session_name.go`）、T16（`chat_turn.go`、`steer_send.go`）、T17（`chat.go`）。
  - 实施者到 T17 才会发现这条完成标准过不去，只能临时决定把它搬进 host，或在 host 再导出 process 的类型。后一种会造成重复。
- 建议：把 `internal/chat/delivery_images.go` 列入 T14（与投递状态机一起迁入 `host/delivery.go`）或 T16（与 `steer_send.go` 的宿主部分一起），并在该任务的验证里写上现有的投递图片用例（如 `TestChatSendImage*` 或对应单测）。这是 owner 补充，不改变范围或验收。

### HG-R2-2 SUGGESTION：纯移动判定的命令组合不能机械判定

- 证据：统一约定（`:95`）写的是 `git diff --color-moved=zebra --stat`。`--stat` 只输出增删计数，不体现 moved 着色，所以“无非移动的增删”靠这条命令判断不出来。`go doc -all` 的前后对比只覆盖导出符号，不覆盖未导出函数体。
- 建议：改为两条可机械判定的检查：
  - ① 不带 `--stat` 的 `git diff --color-moved=plain --color-moved-ws=allow-indentation-change`，用 `grep -c` 统计非 moved 的 `+`/`-` 行，只允许 package/import 头；
  - ② 对拆分前后的全部非头部行排序比对：`diff <(git show <base>:<旧文件> | sort) <(cat <新文件们> | sort)`，只允许 package/import 差异。

### HG-R2-3 SUGGESTION：波次 B 中间步骤的 Windows 覆盖要写明

- 证据：`:122` 写“每步跑容器全量 ptye2e，T17 另加 Windows”；T11（`:249`）写基线“Linux 容器与 Windows 主机均通过；改动后（T12–T17 每步）同样通过”。两处对中间步骤是否在 Windows 上跑 characterization 的说法不一致。
- 建议：选定一种并写进统一约定。例如“T12–T16 只在容器跑；T17 与波次 Gate 在两平台跑 T11 全部用例”，并说明 Windows 回归晚发现时按回滚一节逐个合并 revert 定位。

### HG-R2-4 SUGGESTION：两处措辞

- 证据：
  - T22（`:395`）“`smoke-run` 若存在于 Makefile 则运行”：Makefile 里没有 `smoke-run`。这句是空条件，应直接写现有覆盖，例如 ptye2e 中经 `suga run` 的 `TestChatTasks*`。
  - 人工 Gate 第 1 条（`:427`）“批准只授权编写完成，不授权实施”读起来不通，建议改为“计划批准不授权实施”。
- 建议：按上述改写。都是措辞层面的修正，不升版本。

## 结论

- 第 1 轮 HP-1～HP-8：全部已解决；HP-2、HP-3 的 owner 遗留一处，转为 HG-R2-1。
- 设计 0.4 第 402 行的 `suga-acp` 纠正：认可，不升版本。
- 本轮新发现：CORE_BLOCKING 0 条；CORE_CORRECTIVE 1 条（HG-R2-1，只补 owner，不改变范围或验收）；SUGGESTION 3 条（HG-R2-2～HG-R2-4）。

PASS
