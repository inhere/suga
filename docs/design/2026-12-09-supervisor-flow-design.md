<!-- template_id: design; template_version: 1.2.0 -->
# 监督者流程设计

> 状态：Draft 0.1 / 待人工计划批准

## 修订记录

| 版本 | 日期 | 作者 | 摘要 |
|---|---|---|---|
| 0.1 | 2026-12-09 | Claude | 初稿 |

> 仅语义变化递增版本；纯 identity/provenance/元数据纠正沿用原版本，并在 Git/进度记录中留痕。

- 思考模式：RIGOROUS。
- 核心目标：让 suga 的主会话能按“监督者”方式工作，且主会话不再重复子 agent 已做过的探索：
  - 调研、计划阶段深入读仓库，可派 explore 汇总；
  - 实施阶段派 worker 按计划改；
  - 核对阶段只看改动清单里的关键改动和验证结果。
- scope freeze：
  - 只改提示面：`agent` 工具描述、内置 agent 定义；
  - worker 结果里加命令退出码；
  - 不改工具权限、审批、沙箱，也不新增工具。
- 暴露度：Full（suga 有公开 GitHub release 与 `v0.x` tag，工具描述的改动影响所有使用者的模型行为）。
- review budget：两轴（spec、standards）各一轮，建 ledger；有 `CORE_BLOCKING` 时修订后一轮闭合确认，仍有阻断项交用户决定。

## 背景与目标

子 agent 价值评测（`docs/research/2026-12-09-subagent-value-report.md`，issue `suga-q864`）发现，开启子 agent 后父会话上下文变小，但后续回合提示量没有同比下降。原因是父会话在重复探索：

- 问答任务里，父会话 22 次读搜中有 16 次与子会话读过的路径重叠；两个便宜组分别是 42/42、40/44。
- 模型常一次派出 3–4 个后台 explore，然后在等待时自己继续读同一范围。
- 实施轮父会话只能自己读改代码：抽查的 trace 只派了只读的 explore，没有派 worker。

用户的判断（2026-12-09）：这是流程和分工问题。人工监督者只在设计、写计划阶段深入探索仓库；实施阶段派子 agent 去写，自己只核对关键改动是否符合设计/计划，不再探索细节。

用户可见结果：

1. `suga chat --agent supervisor` / `suga run --agent supervisor` 开箱可用，无需复制文件。会话按“调研 → 计划 → 派 worker → 核对”工作。
2. 不带 `--agent` 的普通会话，派后台子 agent 后不再自己探索同一范围；收到报告后以报告为准。
3. worker 的结果带每条命令的退出码，父会话不重跑命令就能判断验证是否通过。

## 名词

- 监督者：按本流程工作的主会话，用内置 agent 定义 `supervisor` 启动。
- 调研 / 计划 / 实施 / 核对：监督者流程的四个阶段（见“关键流程”）。
- worker：`agent` 工具的可写子 agent 类型（`agents.worker`，默认开启）。返回改动清单：写过的文件、跑过的命令、计数。
- 改动清单：worker 结果末尾的 `[worker changes]` 段（`pkg/agentcore/tools/native/agent_worker.go` `workerSection`）。
- 内置定义：随二进制发布的 agent 定义，优先级低于用户、项目定义（同名时被覆盖）。

## 范围与非目标

范围：

- `agent` 工具描述（`pkg/agentcore/tools/native/agent.go` `Description`）：后台派发与报告使用的措辞。
- 内置 agent 定义来源，以及 `supervisor` 定义正文（`internal/agentdef`）。
- worker 改动清单：命令带退出码（`internal/wiring/worker_changes.go`）。
- README 与 `suga agent ls` 显示内置来源。

非目标（deferred）：

- 运行时强制阶段（例如实施阶段收走父会话的读工具）：现有定义只能收窄工具，不能按阶段切换。先看提示面的效果。
- 新的子 agent 预算（`suga-bzjn`）、价格配置（`suga-glut`）。
- 复跑评测：用户 2026-12-09 决定评测暂停。本设计只做一次真实模型抽查（见验收）。
- 改默认值（`agents.enabled`、`agents.worker`）。

## 已确认事实与规范

- 工具描述已写“Its report is the result: do not repeat its searches to check it”。后台一句是“start several to explore in parallel”，没有说派出后父会话该做什么（`agent.go` `Description`）。
- `task` 工具有 `wait` 动作（`pkg/agentcore/tools/native/task.go`），父会话可以等待后台任务结束。
- agent 定义：
  - 来源是 `<workspace>/.suga/agents/*.md` 与 `$SUGA_HOME/agents/*.md`（`internal/agentdef/load.go`）。
  - 只能收窄工具、加只读、选模型、追加提示，不能放宽（README “The capability baseline”）。
  - 可经 `agent` 工具的 `agent` 参数派给子 agent；只读定义不能派给 worker（`internal/wiring/subagent_def.go`）。
- 仓库 `.suga/agents/{architect,coder,reviewer}.md` 是项目级示例，只在本仓库内可见。
- worker 改动清单只记录命令文本，不记录退出码：`workerChanges.record` 在调用时记录，`Text()` 输出 `- $ <cmd>`。
- 规范：SR1403（最小路径）、SR1405（无证据不抽象）、SR1409（暴露度）、GR109（不吞写入错误）、SR2002（测试断言）。

## 总体方案

**方案 1：工具描述（所有会话）**

后台一句改为：派出后台子 agent 后，做与它不重叠的事，或用 `task wait` 等它；不要自己探索它负责的范围。报告一句补充：报告缺证据时，只定点读报告点名的 `file:line`。worker 一句补充：交给 worker 时写明验收命令；核对时看它的改动清单和命令退出码，只读改动清单列出的文件中与计划相关的部分。

**方案 2：内置 `supervisor` 定义（按需启用）**

新增第三个定义来源“内置”（`SourceBuiltin`），用 `embed` 随二进制发布，优先级最低：项目、用户同名定义覆盖它，`suga agent ls` 标注 `builtin`。首个内置定义 `supervisor`：

- 工具：不收窄（与基线相同），需要 `agent`、`task`、读工具和 `update_plan`。
- 正文写四个阶段与各阶段规则（见“关键流程”）：
  - 调研阶段可以自己读，大范围时派 explore；
  - 计划阶段用 `update_plan` 写出步骤与每步验收；
  - 实施阶段每步派一个 worker，写明边界与验收命令；
  - 核对阶段只看改动清单、退出码与关键 diff，不重新探索。

**方案 3：worker 命令退出码**

改动清单的命令行改为 `- $ <cmd> (exit N)`。工具失败时写 `(failed)`，超出列出上限时计数不变。退出码取自命令结果，不新增字段名到 trace。

三项互相独立，可分别回滚。方案 1 的影响面最大（所有会话），所以单独提交，并做一次真实模型抽查。

## 架构

```mermaid
flowchart LR
  U[用户] -->|--agent supervisor| P[主会话: 监督者定义正文]
  P -->|调研: explore / research| E[只读子 agent]
  E -->|报告 file:line| P
  P -->|update_plan| PL[计划步骤+验收]
  P -->|实施: worker + 边界 + 验收命令| W[worker]
  W -->|报告 + 改动清单(含 exit)| P
  P -->|核对: 只看清单与关键 diff| R[结论给用户]
```

代码组织：

- 定义来源在 `internal/agentdef`：新增 `builtin.go` 与 `builtin/supervisor.md`，经 `embed.FS` 加载，与 `load.go` 的 `Root` 列表并列。
- 工具描述在 `pkg/agentcore/tools/native/agent.go`、`agent_worker.go`。
- 退出码在 `internal/wiring/worker_changes.go`：`record` 改为结果后记录，或在结果回调里补退出码，实施时按现有调用点确定。
- 参照：内置资源用 `//go:embed` 的先例见 `internal/i18n/i18n.go`、`pkg/agentcore/tools/native/output_rules.go`。

## 关键流程

监督者会话的四个阶段（`supervisor` 定义正文的要点，不是运行时状态机）：

1. **调研**：
   - 读用户点名的文件与相关文档；大范围问题派 explore（可后台并行）。
   - 派出后不自己读同一范围，用 `task wait` 等报告；报告为准，缺证据时只定点读。
2. **计划**：用 `update_plan` 写步骤，每步写清改动范围（文件或包）与验收命令；必要时先向用户确认。
3. **实施**：
   - 每步派一个 worker，提示里写：目标、边界（只改哪些文件）、不做什么、验收命令。
   - 可能改同一文件的 worker 顺序执行。
   - 等待时不读 worker 正在改的文件。
4. **核对**：
   - 读 worker 的报告与改动清单：验收命令退出码为 0，改动文件落在边界内。
   - 只读清单列出文件中与计划相关的部分；不重跑 worker 已跑过的命令，除非退出码缺失或非 0。
   - 不符时派 worker 返工（带上不符点），不自己改。
5. **回复用户**：每步一行（做了什么、验收结果），列出未完成项。

普通会话（无 `--agent`）只受方案 1 的描述影响：后台派发后不重复探索，以报告为准。

## 安全、数据、运维与回滚

- 安全：不改工具权限、审批、沙箱。内置定义与其他定义同样只能收窄；`supervisor` 不收窄，等于基线。worker 本就默认开启，其写入仍走审批。
- 数据：无持久数据变化。退出码只进入 worker 结果文本。
- 运维：内置定义随版本发布，用户可用同名项目/用户定义覆盖。`suga agent ls` 显示来源。
- 回滚：三项分别 revert。工具描述改变会影响前缀缓存（工具表在请求前缀里），发布说明写明首次请求会重建缓存。

## 决策

- D1：流程放在 agent 定义正文里，按需启用；不做运行时阶段强制（非目标）。
- D2：工具描述的修改只针对后台派发、报告使用与 worker 验收三处措辞，不重写整段。
- D3：评测暂停；验收用一次真实模型抽查加单元测试，不做对比评测。

## 待确认事项

- Q1：`supervisor` 定义怎么分发？
  - A（推荐）：内置进二进制，开箱可用，可被同名定义覆盖。需要新增“内置”来源，约 1–2 个文件。
  - B：只在仓库 `.suga/agents/` 放示例，文档说明复制到 `$SUGA_HOME/agents/`。零代码，但每台机器要手动装。
- Q2：worker 改动清单是否加退出码（方案 3）？
  - A（推荐）：加。核对阶段不用重跑命令。
  - B：不加，靠 worker 在报告里自述验证结果。
- Q3：方案 1 的工具描述修改是否作用于所有会话？
  - A（推荐）：是。评测里普通会话同样有重复探索。
  - B：只放进 `supervisor` 定义正文，普通会话不变。

## 结论与人工计划 Gate

- 待用户确认 Q1–Q3 并批准本设计后，写实施计划。
- 验收（计划细化）：
  - 工具描述与内置定义的单元测试；`suga agent ls` 显示 `builtin`，并经真实命令分发测试（GR110）。
  - 退出码用例。
  - 主机真实模型抽查一次：用 `--agent supervisor` 完成一个小的仓库改动任务，查 trace：
    - 实施阶段是否派了 worker；
    - 核对阶段父会话的读调用是否只落在改动清单列出的文件上。
- 本设计批准不授权实施；push、发版另行授权。
