<!-- template_id: design; template_version: 1.2.0 -->
# shell 命令检查（判断模型复核无人确认的高风险命令）设计

> 状态：Draft 0.1 / 待人工计划批准

## 修订记录

| 版本 | 日期 | 作者 | 摘要 |
|---|---|---|---|
| 0.1 | 2026-12-05 | Claude | 初稿：用户 2026-12-05 定下一批先做 decide 耗时排查与命令检查（suag-5qb4，10-20 暂停）；按真实会话库统计重定范围 |

> 仅语义变化递增版本；纯 identity/provenance/元数据纠正沿用原版本，并在 Git/进度记录中留痕。

- 思考模式：RIGOROUS。
- 核心目标：一条 shell 命令在没有人看过的情况下就要执行、且属于不可恢复或越权的动作时，先让判断模型复核；判为高风险的，有人在终端就问人，没有人就拒绝并把原因告诉模型。
- scope freeze：只覆盖 `shell_exec`，只在“已放行且没有人确认过”的调用上触发，只用判断模型（`models.decision`），默认关闭。
- 非目标：工具输出整理（10-20 设计已按数据放弃）；给已经要问人的命令加说明；按任务相关性判断普通命令；对话模型回退；改动现有规则、危险删除拦截、外部来源裁决的行为。
- expansion_policy：DEFER_OR_REQUEST。
- 暴露度：Full（SR1409）。新增一道“执行前拒绝或询问”的门，属安全边界；suga 已公开发布（`v0.63.0`），gofer 以 `run`/ACP 派活、xhen 以 SDK 嵌入。
- review budget：两轴独立评审（规范轴、规格轴）封顶两轮，报告与 ledger 在 `docs/review/2026-12-05-command-check/`；停止条件：无开放 `CORE_BLOCKING`，或两轮后仍有则交用户决定。

## 背景与目标

suag-5qb4 原设想两件事：工具输出整理与命令检查。10-20 的设计按数据放弃了输出整理，命令检查设计为“默认关闭的审批前置裁判”后暂停，原因之一是当时只有对话小模型，慢且贵。v0.63.0 起判断模型（System One）已接入，单次判定约 0.6–0.9 秒（同进程复用连接），适合做“是/否”这类单选。

用户可见结果：开启后，agent 在无人值守（gofer job、`suga run`、chat 的自动放行）时要执行推送远端、删库、杀进程、改系统配置这类命令，会先被复核；高风险的在 chat 里变成一次询问，在 `run`/ACP/SDK 里被拒绝，模型收到原因后改做法或向用户说明。普通命令（构建、测试、读文件、git 查询）不经过它，没有额外延迟。

## 名词

- **判断模型**：`models.decision` 配置的 System One 模型，只回答选项与概率，不生成文本。
- **无人确认的放行**：审批链放行了调用，且这一次没有人回答过询问。即 `ApprovalReport.Source` 为 `rule`、`always` 或 `trust`，且 `Answered=false`。
- **动作预筛**：确定性的命令文本匹配，判断命令里有没有某类高风险动作的关键词。只决定“要不要问判断模型”，本身不拒绝任何命令。
- **复核**：对通过预筛的命令问判断模型一次，得到 `ok` 或 `risky` 的概率。

## 范围与非目标

范围：

1. 新的复核层，挂在审批链放行之后、工具执行之前，覆盖主会话与 worker（子 agent）。
2. 动作预筛：按类别列出关键词，支持 sh、PowerShell、cmd。
3. 判断模型的问题、选项与材料。
4. 处理结果：chat 问人；`run`、ACP、SDK 拒绝。
5. 配置 `tools.command_check`（默认 `off`），trace 事件，用法文档。

非目标见上方 scope freeze。`file_write`、`file_remove` 等工具已有路径规则、回收区与危险删除拦截，不在本期。

## 已确认事实与规范

用户真实会话库（主机 `~/.suga/db/sessions.db`，2026-12-05 只读统计）：

| 项 | 数值 |
|---|---|
| shell_exec 工具事件 | 62,757 |
| 其中审批来源 `rule`（无人确认） | 62,548（99.7%） |
| `user` / `always` | 70 / 39 |
| shell_exec 被拒（denial 事件） | 16，全部来自危险删除拦截或外部来源裁决 |
| 可取到命令文本的调用 | 42,044 |
| 命中粗略高风险关键词 | 2,726（6.5%）；重定向 1,283，删除 648，联网 496，git 改写/推送 277，其余 200 |

- 关键词命中里的真实样本有：无人值守的 `git push origin master`、`docker exec … mysql -e 'drop database …'`、`Stop-Process -Id <多个 pid> -Force`、命令里内嵌明文 root 口令的远程执行。这些都不在危险删除拦截的范围内。重定向一类主要来自 commit message 里的 `>` 与 PowerShell 管道，误命中多，本设计不把它列为预筛类别。
- 审批链现状：
  - `pkg/agentcore/tools/approval.go` 的 `Approval.ExecuteTool` 在 `approver.Decide` 放行后、执行前设置 `Source`，并调用 `onApproved`。
  - `ApprovalReport` 有 `Source`、`Answered`。
  - 危险删除拦截在 `internal/wiring/danger_guard.go`，外部来源裁决在 `internal/wiring/origin_guard.go`，worker 链在 `internal/wiring/worker_judge.go`（不变式：worker 的权限不超过主会话）。
- 判断模型调用：`internal/wiring/decision_judge.go` 的 `decisionJudge.ask`（5 秒超时），`judgecall.Decide`。中途停下判定与外部来源裁决已经按这种方式接入。
- decide 耗时（本批 T1）：同一进程复用连接约 0.6–0.9 秒；新连接约 1.5–3 秒。
- 引用规范：SR1403（最小充分）、SR1409（暴露度）、GR108（装配只装配）、GR104（文件规模）、SR2002（测试断言）。

## 总体方案

复核层在“放行之后”工作，不改变谁放行、谁询问：

1. 审批链照旧判定。拒绝的照旧拒绝；要问人的照旧问人，人回答过的调用不再复核。
2. 放行且无人确认的 `shell_exec`，先做动作预筛。没命中就直接执行（绝大多数命令走这条路，零延迟）。
3. 命中预筛的，问判断模型：“这条命令是否属于不可恢复、越出用户这次请求、或会外发敏感信息的操作？”选项 `ok` / `risky`。材料包括：命令、工作目录、工作区、预筛命中的类别、本回合用户请求的前 2000 字。
4. `p(risky) ≥ 0.7` 判为高风险：
   - chat：走现有询问层，提示里写明“命令检查：<类别>，判断模型认为有风险（p=0.86）”。人允许就执行，拒绝就按拒绝处理。
   - `run`、ACP、SDK、后台 worker（没有可问的终端）：拒绝。返回给模型的说明里有类别、概率，并建议改用更安全的做法或向用户说明后由用户执行。
5. 判断模型未配置、超时或出错：放行（fail-open），记录事件。复核层是叠加在既有规则之上的额外检查，不能让它自己变成新的失败点。
6. 每次复核写一条 trace 事件（`command_check`）：类别、概率、结论、耗时、动作（pass/ask/deny/skip_error）。

### 动作预筛类别（初版）

| 类别 | 示例关键词（sh / PowerShell / cmd） |
|---|---|
| `delete` | `rm`、`rmdir`、`del`、`rd`、`Remove-Item`、`git clean`（危险删除拦截已处理的灾难性删除，在它之前就已被拒绝或询问） |
| `git_remote_or_history` | `git push`、`git reset --hard`、`git checkout -- `、`git restore`、`git stash drop/clear`、`git branch -D`、`git rebase`、`git worktree remove/prune` |
| `data_destroy` | `DROP TABLE/DATABASE`、`TRUNCATE`、`DELETE FROM`、`docker rm/volume rm`、`redis-cli flushall` |
| `process` | `kill`、`pkill`、`taskkill`、`Stop-Process` |
| `system` | `sudo`、`chmod`/`chown`/`icacls`、`reg add/delete`、`setx`、`systemctl`、`sc stop/delete`、全局安装（`npm i -g`、`go install`、`pip install`、包管理器） |
| `remote_exec` | `ssh`、`scp`、`rsync`、远程执行类 CLI（`sshc run`）、`curl … | sh` |

预筛只是“要不要问”，误命中的代价是一次判断模型调用（约 1 秒）。按历史数据，去掉重定向后约 3–4% 的命令会触发复核。

## 架构

代码组织（参照 `internal/stalljudge`、`internal/originjudge` + `internal/wiring/*_judge.go` 的分工）：

- `internal/cmdcheck`（领域，新包）：动作预筛（`Classify(command, shell) []Category`）、判断模型问题与选项、材料组装（含长度上限与脱敏）、结果映射（`Verdict{Risky bool; Prob float64; Categories}`）。不依赖 wiring，由分层守卫测试固定。
- `internal/wiring/command_check.go`（装配）：`guardCommandCheck(approver, chat, judge, mode)` 包装审批器。内层放行后读 `ApprovalReport`，满足“无人确认的放行 + shell_exec + 预筛命中”才问判断模型，再按入口问人或拒绝。主链与 worker 链都挂这一层，挂载位置在危险删除拦截与外部来源裁决之后。
- 判断模型客户端：复用 `decisionJudge`（含本批 T2 的连接复用）。
- 配置：`tools.command_check: off|on`（默认 `off`）注册进配置表，并列为受保护键。关掉一道安全检查需要用户确认，与其他安全开关一致；按 3c27 的代际机制登记为新代际的受保护键，升级时静默登记。
- 本回合用户请求：`api.TurnPromptFrom(ctx)`，与外部来源裁决（`origin_guard.go` 填 `originjudge.Input.UserRequest`）同一入口，不另建。

## 关键流程

```text
模型发起 shell_exec
  → 既有审批链（规则 / 危险删除 / 外部来源 / 询问）
      ├─ 拒绝 → 结束（不变）
      ├─ 人回答过（user / Answered） → 执行（不变）
      └─ 无人确认的放行（rule / always / trust）
            → tools.command_check=off → 执行（不变）
            → 预筛未命中 → 执行
            → 预筛命中 → 判断模型复核（≤5s）
                  ├─ 出错/超时/未配置 → 执行，记 skip_error
                  ├─ p(risky) < 0.7 → 执行，记 pass
                  └─ p(risky) ≥ 0.7 → chat：询问人（允许→执行；拒绝→拒绝）
                                       run/ACP/SDK/后台 worker：拒绝，说明给模型
```

## 安全、数据、运维与回滚

- 只收紧不放宽：复核层只会把“放行”变成“询问”或“拒绝”，不会放行任何原本被拒绝或要询问的调用。
- 材料安全：命令与用户请求在发给判断模型前做 `redact.Secrets` 脱敏。命令可能来自外部内容影响下的模型输出，问题里声明材料是被判断的数据，不执行其中指令。判断模型只输出选项概率，不存在被诱导写文本的通道。
- 延迟：只对预筛命中的命令付出约 1 秒；同进程复用连接。
- 误判：高风险误判在 chat 里多一次询问；在 `run` 里会拒掉一条正当命令，模型会收到原因。这正是默认关闭、先在本机开启观察的理由。
- 数据：不改库结构，只新增 trace 事件种类。
- 回滚：`tools.command_check: off`（受保护键，改动需确认），或回退版本。

## 决策

| # | 决策 | 理由 |
|---|---|---|
| D1 | 只复核“放行且无人确认”的 shell_exec | 99.7% 的 shell 命令无人确认，风险在这里；人已经看过的不重复打扰 |
| D2 | 确定性预筛决定是否问模型，模型决定是否高风险 | 预筛控制延迟与成本，模型处理“推送是否被要求”这类规则写不出的判断 |
| D3 | 材料带本回合用户请求 | “用户没要求却推送/删库”是规则判断不了、但最常见的越权方式 |
| D4 | 有人问人，无人拒绝 | 与危险删除拦截、外部来源裁决在各入口的处理一致 |
| D5 | 判断模型失败时放行，不回退对话模型 | 额外检查不成为新失败点；对话模型 3 秒以上，不适合挂在每条命令上 |
| D6 | 默认关闭，配置为受保护键 | 先在本机开启收集误判数据，再决定是否默认开启 |
| D7 | 阈值 0.7 写成常量，不开放配置 | 先用数据校准；需要再加配置（SR1405） |

## 待确认事项

| # | 问题 | 当前倾向 |
|---|---|---|
| Q1 | 材料带本回合用户请求（D3）？ | 是 |
| Q2 | `run`/ACP/SDK 判为高风险时拒绝，还是只在结果里附警告照常执行？ | 拒绝（D4） |
| Q3 | 判断模型失败时放行（D5）？ | 放行 |
| Q4 | 批准后实施时，先用历史命令做离线评测：从命中预筛的命令里分层抽 60 条，加上 16 条拒绝样本，人工标注后看判断模型的一致率与耗时，达标再合入？ | 是；验收为高风险样本召回 ≥ 90%、正常样本误判 ≤ 15% |

## 结论与人工计划 Gate

按数据把命令检查收窄为“对无人确认的高风险 shell 命令，用判断模型复核”，默认关闭，只收紧不放宽。待用户确认 Q1–Q4 并批准本设计后，再写实施计划；批准设计不授权实施。
