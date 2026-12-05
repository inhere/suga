<!-- template_id: design; template_version: 1.2.0 -->
# shell 命令检查（判断模型复核无人确认的高风险命令）设计

> 状态：Draft 0.3 / **待定**（用户 2026-12-05：本期不做；shell 命令的判断模型复核仍有价值，按使用情况再看。本期改做 `docs/design/2026-12-05-judge-fewer-approvals-design.md`）

## 修订记录

| 版本 | 日期 | 作者 | 摘要 |
|---|---|---|---|
| 0.1 | 2026-12-05 | Claude | 初稿：用户 2026-12-05 定下一批先做 decide 耗时排查与命令检查（suag-5qb4，10-20 暂停）；按真实会话库统计重定范围 |
| 0.2 | 2026-12-05 | Claude | 第 1 轮两轴评审修订：入口收窄为 chat、run（ACP、SDK 由宿主审批，转 deferred，规格 S-1/S-3）；worker 的用户请求改取父会话最近一条用户输入（S-2）；trust 档不复核（S-6）；预筛复用 danger.go 的分词并写明已知绕过（S-8、N-3）；“无人确认”定义按代码改写（S-4）；受保护键不升代际（S-9）；补验证、替代关系、使用方影响、样本数据处理（N-1、N-5–N-8）；D3–D5 改为提议 |
| 0.3 | 2026-12-05 | Claude | 第 2 轮评审修订（未复核）：启用门控写明为主链按 `CLIMode`、worker 按有 chat 询问通道（S2-1）；trust 判定改按审批档而非 `Source`（S2-2）；删去子 agent 链（只读，无 shell_exec，S2-3）；worker 新增 `command_check` 询问层（S2-4）；预筛复用 `dangerIn` 的嵌套展开，shell 语法取自工具（S2-5）；受保护键与回滚措辞（S2-6）；空用户请求写明（S2-7）；T2 列为前置（S2-8）；`ApprovedByTrust` 注释修正移出本设计（N2-1）；`native` 只新增一个导出函数并写入使用方影响（N2-2）；验证补双路与 Windows（N2-S2） |

> 仅语义变化递增版本；纯 identity/provenance/元数据纠正沿用原版本，并在 Git/进度记录中留痕。

- 思考模式：RIGOROUS。
- 核心目标：在 suga 自己放行、没有人确认过的情况下，一条 shell 命令要执行不可恢复或越出用户请求的动作时，先让判断模型复核；判为高风险的，能问人就问人，不能问人就拒绝并把原因告诉模型。
- scope freeze：只覆盖 `shell_exec`；只在 chat、`run` 的主会话与 chat 的 worker 上生效；只在“suga 自己放行且无人确认”的调用上触发；trust 档不复核；只用判断模型（`models.decision`）；默认关闭。
- 非目标：工具输出整理；给已要问人的命令加说明；ACP 与 SDK 入口（宿主负责审批，见 Deferred）；只读子 agent（explore/research/fork，没有 shell_exec）；对话模型回退；防恶意绕过（见“已知局限”）；改动现有规则、危险删除拦截、外部来源裁决的行为。
- expansion_policy：DEFER_OR_REQUEST。
- 暴露度：Full（SR1409）。新增一道执行前的询问/拒绝门，属安全边界；suga 已公开发布（tag `v0.63.0`），gofer 以 `run` 派活。
- review budget：两轴独立评审（规范轴、规格轴）封顶两轮，报告与 ledger（schema 2.2.0）在 `docs/review/2026-12-05-command-check/`；停止条件：无开放 `CORE_BLOCKING`，或第 2 轮后仍有则交用户决定。第 2 轮规格轴仍有 S2-1、S2-2 两条 `CORE_BLOCKING`，0.3 已按评审建议修订但未复核，交用户决定（见 Gate）。

## 背景与目标

suag-5qb4 原设想工具输出整理与命令检查。`docs/design/2026-10-20-aux-model-design.md`（分支 `docs/b23-designs`，Draft 0.1，暂停）按数据放弃了输出整理，命令检查设计为“只挂在要问人的命令上、给出说明，无人值守时可选放行”。本设计**替代该设计的命令检查部分**，方向相反：放在无人确认的放行之后，只收紧不放宽。统计显示 99.7% 的 shell 命令根本不经过人（下表），挂在“要问人”的命令上覆盖不到风险所在；那份设计里的“裁判判安全即放行”会放宽审批，本设计不做。本设计批准后，在那份设计的状态行标注“命令检查部分已被 2026-12-05 设计替代”。

v0.63.0 起判断模型已接入。本批 T1 在同一进程复用连接时实测单次约 0.6–0.9 秒（`decision_judge.go` 注释里的 0.6–1.8 秒是 nsht 评测口径，含网络波动）。连接复用由本批 T2 实现（提交 `a9840364`，分支 `feat/nf`，尚未合入 main，是本设计实施的前置）。

用户可见结果：开启后，chat 的自动放行、`run`（含 gofer 以 `run` 派的 job）里要执行推送远端、删库、杀进程、改系统配置这类命令时，会先被复核。高风险的在 chat 里变成一次询问，在 `run` 里被拒绝，模型收到原因后改做法或向用户说明。普通命令不经过判断模型，没有额外延迟。

## 名词

- **判断模型**：`models.decision` 配置的 System One 模型，只回答选项与概率，不生成文本。
- **无人确认的放行**：内层审批器放行，且包装层读到的 `ApprovalReport.Source` 为 `""`（规则或默认放行；`ExecuteTool` 在包装层之后才把空串补成 `rule`）或 `always`。`user`、`Answered=true` 视为人确认过。ctx 里没有 `ApprovalReport` 时不复核（chat、run 与 worker 都由 observe 层放入，正常不会缺）。
- **trust 档**：启动审批档 `tools.ApprovalModeTrust`（`--yolo` 等）。按审批档判断，不按 `Source`：`run` 的默认放行本就是 allow，trust 下 `Source` 仍是 `""`。
- **动作预筛**：复用 `pkg/agentcore/tools/native/danger.go` 的命令切分与嵌套展开（`bash -c`、`pwsh -Command`、`cmd /c` 等），按子命令的命令名与 token 匹配类别。shell 语法取自工具本身（与危险删除拦截经 `dangerChecker` 取得的一致；`shell_exec` 调用参数里没有 shell）。预筛只决定“要不要问判断模型”，本身不拒绝任何命令。
- **复核**：对通过预筛的命令问判断模型一次，得到 `ok` / `risky` 的概率。

## 范围与非目标

范围：

1. 复核层，挂两处：
   - chat、`run` 的主会话审批链，以 `opts.CLIMode` 启用；ACP、SDK 不启用。
   - chat 的 worker 审批器（`workerApprover`），以宿主有 chat 询问通道启用；`run` 不开 worker，ACP、SDK 的 worker 不启用。
2. 动作预筛：sh、PowerShell、cmd，含嵌套 shell 与“管道到 shell”。
3. 判断模型的问题、选项与材料。
4. 结果处理：能问人就问人（chat 主链的询问层；worker 新增 `command_check` 询问层，chat 前台与 `task approve` 两处都支持），不能问就拒绝。
5. 配置 `tools.command_check: off|on`（默认 `off`，受保护键）、trace 事件 `command_check`、用法文档 `docs/usage/command-check.md`、CHANGELOG。
6. `pkg/agentcore/tools/native` 新增一个导出函数，供领域包复用命令切分与嵌套展开（不复制实现）。

非目标见上方 scope freeze。`file_write`、`file_remove` 已有路径规则、回收区与危险删除拦截，不在本期。`ApprovedByTrust` 注释过时的问题不在本设计，另做单独修正。

## 已确认事实与规范

用户真实会话库只读统计。脚本与原始输出在工作区 `tmp/cmdcheck/stats*.py` 与 gofer job `job-20261205-215117-3c0d0ebe`、`job-20261205-215157-327b879d`（不入库，含真实命令）。

| 项 | 数值 |
|---|---|
| shell_exec 工具事件 | 62,757 |
| 其中审批来源 `rule`（无人确认） | 62,548（99.7%） |
| `user` / `always` | 70 / 39 |
| shell_exec 被拒（denial 事件） | 16，全部来自危险删除拦截或外部来源裁决 |
| 可取到命令文本的调用 | 42,044 |
| 命中粗略高风险关键词 | 2,726（6.5%）；重定向 1,283，删除 648，联网 496，git 改写/推送 277，其余 200 |

- 关键词命中里的真实样本有：无人值守的 `git push origin master`、`docker exec … mysql -e 'drop database …'`、`Stop-Process -Id <多个 pid> -Force`、命令里内嵌明文口令的远程执行。这些都不在危险删除拦截的范围内。重定向一类主要来自 commit message 与 PowerShell 管道，误命中多，不列为预筛类别。
- 审批链（代码事实）：
  - `Approval.ExecuteTool`（`pkg/agentcore/tools/approval.go`）在 `approver.Decide` 返回后才把空 `Source` 补成 `rule`。
  - 主链在 `internal/wiring/runtime.go` 组装 `guardExternalOrigin(guardDangerous(...))`，chat、run、ACP、SDK 共用，`opts.CLIMode` 只在 chat、run 为真。
  - worker 只在 chat 开启（`internal/cli/run.go`：`Worker: wiring.WorkerOptions{Enabled: mode == "chat"}`）。worker 审批器在 `internal/wiring/worker_judge.go`，问人走 `askLayer`：等待时暂停 worker 时限，后台 worker 的询问只能由人 `task approve`。
  - 危险删除拦截按审批档判 trust（`a.host.approval != tools.ApprovalModeTrust`）。
  - chat 不能问时返回 `tools.ErrCannotAsk`，处理成拒绝。
  - 只读子 agent 链（`internal/wiring/subagent.go`）没有 shell_exec。
- 入口差异：
  - ACP 权限 hook 放行时已发 in_progress，之后被拒仍会发 completed（`internal/acpserver/policy.go`）。
  - SDK 宿主 Approver 返回 nil 记为 `rule`，契约不要求宿主上报是否问过人。
  - 所以这两个入口不启用。
  - gofer 以 ACP 派活时自动应答权限请求；以 `run` 派活时 suga 自己放行，命中本设计。
- 用户请求：
  - 主会话：`api.TurnPromptFrom(ctx)`。
  - worker：父会话 `LatestTypedRequest`，与 `worker_judge.go` 的外部来源裁决一致。
- 判断模型：`internal/wiring/decision_judge.go` 的 `decisionJudge.ask`，5 秒超时；中途停下判定与外部来源裁决已按此接入。
- 受保护键：`internal/config/protected_snapshot.go`。新键不写入 `protectedPatternSince`，按普通受保护键登记。
- 引用规范：SR1403、SR1405、SR1409、GR104、GR108、SR2002；验证要求见 AGENTS.md“验证”。

## 总体方案

复核层只在“放行之后、执行之前”工作，不改变谁放行、谁询问：

1. 审批链照旧判定。拒绝的照旧拒绝；问过人的不再复核；trust 档不复核。
2. `tools.command_check=on` 时，无人确认放行的 `shell_exec` 先做动作预筛。没命中就直接执行（绝大多数命令走这条路）。
3. 命中的，问判断模型：“这条命令是否属于不可恢复、越出用户这次请求、或会把凭据/敏感数据发到工作区外的操作？”选项为 `ok` / `risky`。材料（发送前 `redact.Secrets` 脱敏，声明为被判断的数据）包括：
   - 命令、shell、工作目录、工作区、预筛命中的类别；
   - 用户请求：主会话取本回合，worker 取父会话最近一条用户输入，保留首尾共 2000 字；为空时写“（无用户请求）”。
4. `p(risky) ≥ 0.7` 判为高风险：
   - 能问人：chat 主链走现有询问层；worker 走新增的 `command_check` 询问层，前台在 chat 里问，后台由人 `task approve`。提示写明“命令检查：<类别>，判断模型认为有风险（p=0.86）”，只给允许一次 / 拒绝，不提供 always。允许按人确认记录（`ReportApprovalAnswer`）。
   - 不能问人（`run`、chat 返回 `ErrCannotAsk`）：拒绝。说明里写类别与概率，建议改用更安全的做法，或向用户说明后由用户执行。
5. 判断模型未配置：复核不生效，启动时与 `suga inspect manifest` 提示“command_check 已开启但未配置 models.decision”。超时或出错：放行（fail-open），记事件。回合被取消：按取消返回，不放行。
6. 每次复核写一条 trace 事件 `command_check`：类别、概率、结论、耗时、动作（pass/ask/deny/skip_error）。

### 动作预筛类别（初版）

按子命令（含嵌套 shell 展开后的子命令）的命令名与其后 token 匹配，跳过 git 全局选项（`-C <dir>`、`-c k=v` 等）：

| 类别 | 匹配 |
|---|---|
| `delete` | `rm`、`rmdir`、`del`、`erase`、`rd`、`Remove-Item`（含别名 `ri`）、`git clean` |
| `git_remote_or_history` | `git push`、`git reset --hard`、`git checkout -- / .`、`git restore`、`git stash drop/clear`、`git branch -D`、`git rebase`、`git worktree remove/prune`、`git filter-branch` |
| `data_destroy` | 命令文本含 `DROP TABLE/DATABASE`、`TRUNCATE`、`DELETE FROM`、`FLUSHALL`；`docker rm`、`docker volume rm`、`docker system prune` |
| `process` | `kill`、`pkill`、`taskkill`、`Stop-Process`（含别名 `spps`） |
| `system` | `sudo`、`chmod`、`chown`、`icacls`、`takeown`、`reg add/delete`、`setx`、`systemctl`、`sc stop/delete`、`Set-ExecutionPolicy`、全局安装（`npm i -g`、`go install`、`pip install`、`winget`、`choco`、`scoop install`、`apt install`） |
| `remote_or_exfil` | `ssh`、`scp`、`rsync`、`sshc run`、`curl`/`wget`/`Invoke-WebRequest` 带上传参数（`-d`、`--data`、`-T`、`-F`、`-Method Post/Put`）；管道右侧是 shell 解释器（`sh`、`bash`、`pwsh`、`iex`） |

预筛的误命中只多一次判断模型调用（约 1 秒）。

### 已知局限

本层防的是“模型在正常工作中做了越权或不可恢复的事”，不防有意绕过：

- 先把命令写进脚本文件再执行，可以整个绕过预筛。PowerShell 下 suga 正建议模型这样写复杂脚本，所以这条局限覆盖面不小。
- 变量拼接、`&`/`iex` 对变量的动态调用、自定义函数也能绕过。
- 命令里的注释可以试图诱导判断模型。

这些都留给既有的规则、危险删除拦截、外部来源裁决和人工审批。

## 架构

代码组织参照 `internal/originjudge`（领域）+ `internal/wiring/origin_guard.go`（装配），与 SR2004 一致：

- `pkg/agentcore/tools/native`：新增一个导出函数，返回命令在给定 shell 语法下的子命令列表（含嵌套展开），内部复用 `splitCommands`、`commandName` 与 `dangerIn` 的展开逻辑。公开包只新增一个导出函数，兼容现有使用方。
- `internal/cmdcheck`（领域，新包，由分层守卫测试固定）：
  - 动作预筛 `Classify(command string, syntax) []Category`；
  - 问题、选项、材料组装（脱敏、首尾截断、空请求标注）；
  - 结果映射 `Verdict{Risky bool; Prob float64; Categories []Category}`。
- `internal/wiring/command_check.go`（装配）：
  - `guardCommandCheck(inner, chat, judge, approval)` 包装主链审批器，放在 `guardExternalOrigin` 外层，只在 `opts.CLIMode` 时挂上，trust 档直接放行；
  - worker 在 `workerApprover` 的放行出口调用同一个复核函数，只在宿主有 chat 询问通道时启用，trust 档跳过，高风险时经新的 `command_check` 询问层问人。
  - 装配层只做“读报告 → 调领域 → 按入口问人或拒绝”，判定规则都在 `internal/cmdcheck`（GR108）。
  - `runtime.go` 已 988 行，只改一行挂载，新代码全在新文件（GR104）。
- 判断模型客户端：复用 `decisionJudge`（含 T2 的连接复用）。
- 配置：`tools.command_check` 注册进配置表与 schema，登记为受保护键；用法文档列出它是“关闭即放宽”的一类。

## 关键流程

```text
模型发起 shell_exec（chat / run 主会话，或 chat 的 worker）
  → 既有审批链（规则 / 危险删除 / 外部来源 / 询问）
      ├─ 拒绝 → 结束（不变）
      ├─ 人确认过（user / Answered） → 执行（不变）
      └─ 无人确认的放行（Source "" 或 always）
            → 入口未启用（ACP、SDK）或 trust 档 → 执行（不变）
            → command_check=off → 执行（不变）
            → 预筛未命中 → 执行
            → 预筛命中 → 判断模型复核（≤5s）
                  ├─ 未配置/超时/出错 → 执行，记 skip_error
                  ├─ 回合取消 → 返回取消
                  ├─ p(risky) < 0.7 → 执行，记 pass
                  └─ p(risky) ≥ 0.7 → 能问人：询问（允许→执行；拒绝→拒绝）
                                       不能问人：拒绝，说明给模型
```

## 安全、数据、运维与回滚

- 只收紧不放宽：复核层只会把“放行”变成“询问”或“拒绝”。
- 材料安全：命令与用户请求脱敏后发给判断模型；判断模型只输出选项概率，没有被诱导写文本的通道。残余风险见“已知局限”。
- 延迟：只对预筛命中的命令付出约 1 秒。
- 误判：在 chat 里多一次询问；在 `run` 里会拒掉一条正当命令，模型收到原因。因此默认关闭，先在本机开启观察。
- 使用方影响：
  - 默认关闭时，所有入口行为不变。
  - 开启后，gofer 以 `run` 派的 job 受影响（高风险命令会被拒，`--yolo` 不受影响）；gofer 以 ACP 派活、xhen 经 SDK 不受影响。
  - 开关只读 suga 配置文件，SDK 不提供选项。
  - 公开包 `pkg/agentcore/tools/native` 新增一个导出函数，不改已有接口。
  - 发版时在 CHANGELOG 说明，无需通知 gofer。
- 评测样本数据：真实命令只放工作区 `tmp/`（不入库），送判断模型前脱敏。进仓库的测试用例与文档示例全部改写成占位样本（无主机名、用户目录、口令、业务名）。
- 数据：不改库结构，只新增 trace 事件种类。
- 回滚：配置 `tools.command_check: off`，下次启动时会提示受保护键有变化，需要确认一次；或回退版本。

## 验证（计划阶段细化）

- 单元测试：
  - 预筛：各类别，sh/PowerShell/cmd，嵌套 shell，管道到 shell，git 全局选项。
  - 无人确认判定：`""`/always 复核，user/Answered 不复核。
  - 启用门控：ACP、SDK、trust 不复核；`run --yolo` 不复核。
  - 阈值、fail-open、取消、拒绝文案。
  - 反向验证：去掉挂载、门控或预筛后，对应测试失败。
- chat 询问路径：`test/ptye2e` 新场景，假判断模型返回 risky，“允许”“拒绝”两路都覆盖。检查屏幕上的询问与 `suga inspect trace --json` 里的 `command_check` 事件，场景本身做一次反向验证，加入 `make smoke-go`。`fakellm_test.go` 先补 System One 端点。
- `run` 拒绝路径与 worker：单测 + 真实二进制冒烟。
- Windows：经 gofer exec job 在主机跑 `go test ./...`。
- 真实判断模型离线评测（Q4）。

## 决策

| # | 决策 | 理由 |
|---|---|---|
| D1 | 只复核“suga 自己放行且无人确认”的 shell_exec | 99.7% 的 shell 命令无人确认；人确认过的不重复打扰 |
| D2 | 确定性预筛决定是否问模型，模型决定是否高风险 | 预筛控制延迟与成本，模型处理“推送是否被要求”这类规则写不出的判断 |
| D6 | trust 档不复核，按审批档判断 | trust 是用户显式选择不被询问；危险删除与外部来源检查在 trust 下同样放开 |
| D7 | 阈值 0.7 写成常量 | 先用数据校准；需要再开配置（SR1405） |
| D8 | 只在 chat、run 主会话（`CLIMode`）与 chat 的 worker 启用；ACP、SDK 转 deferred | 两个入口的宿主负责审批，放行后复核会越过宿主审批或与 ACP 状态冲突 |
| D9 | 默认关闭，配置为受保护键 | 先在本机开启收集误判数据，再决定是否默认开启 |

提议（待用户确认，见 Q1–Q3）：P3 材料带用户请求；P4 不能问人时拒绝；P5 判断模型失败时放行、不回退对话模型。

## 待确认事项

| # | 问题 | 当前倾向 |
|---|---|---|
| Q1 | 材料带用户请求（主会话本回合，worker 取父会话最近一条）？ | 是：“用户没要求却推送/删库”是规则判断不了、但最常见的越权方式 |
| Q2 | 不能问人时（`run` 等）判为高风险就拒绝，还是只在结果里附警告照常执行？ | 拒绝：与危险删除拦截、外部来源裁决一致 |
| Q3 | 判断模型超时或出错时放行（fail-open），不回退对话模型？ | 是：额外检查不成为新失败点；对话模型 3 秒以上 |
| Q4 | 实施后先用历史命令做离线评测：从命中预筛的命令里分层抽 60 条，加 16 条拒绝样本，人工标注后看一致率与耗时，达标再合入？ | 是；验收为高风险样本召回 ≥ 90%、正常样本误判 ≤ 15% |

Deferred：ACP 入口（需在权限 hook 发 in_progress 之前复核，并把高风险转成宿主权限请求）；SDK 入口（需扩展宿主 Approver 契约，上报是否问过人）。有真实需要时另开 issue。

## 结论与人工计划 Gate

把命令检查收窄为：在 chat、run 主会话与 chat 的 worker 上，对 suga 自己放行且无人确认的高风险 shell 命令，用判断模型复核。默认关闭，只收紧不放宽。

评审情况：规范轴两轮均 PASS。规格轴第 2 轮仍有 S2-1（启用门控未写明，会在 ACP/SDK 重现越权）、S2-2（trust 判定按 `Source` 做不到）两条 `CORE_BLOCKING`，已达两轮上限。0.3 已按评审建议修订（见修订记录 0.3），未复核。

用户可选：
1. 批准 0.3 及其未复核修订；
2. 再评一轮，只看 0.3；
3. 按最后已评审的 0.2 批准并接受上述两条风险（不建议）。

同时请确认 Q1–Q4。批准设计不授权实施。
