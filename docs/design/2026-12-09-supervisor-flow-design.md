<!-- template_id: design; template_version: 1.2.0 -->
# 监督者流程设计

> 状态：Draft 0.3 / 待人工计划批准（0.3 为第 2 轮两轴 PASS 后的未复核修订）

## 修订记录

| 版本 | 日期 | 作者 | 摘要 |
|---|---|---|---|
| 0.1 | 2026-12-09 | Claude | 初稿 |
| 0.2 | 2026-12-09 | Claude | 第 1 轮两轴均 BLOCKED 后修订：<br>- 内置定义来源改为 deferred，`supervisor` 改为仓库示例加用户目录安装，并写明定义会进入派发列表（S-1、S-2、M-2，SR1405.1）；<br>- 退出码改为从命令结果的 `exit_code` 取，工具报错单独列出，非 0 的命令不受列出上限截断（S-3、M-1）；<br>- 方案 1 写明受影响的测试、固定前缀约束与字符增量上限（S-4）；<br>- 监督者正文的软约束与核对规则：验收命令须原文出现在清单中且退出码为 0（S-5）；<br>- 验收量化并加反向验证（S-6）；<br>- 暴露度事实、受影响项目、停止条件与规则 ID（M-3、M-4、M-5）；<br>- 原 Q2 并入决策（M-6） |
| 0.3 | 2026-12-09 | Claude | 第 2 轮两轴均 PASS 后的**未复核修订**：<br>- 超时属正常结果（以 `(exit -1)` 进清单），被拒、参数错误等未运行的调用不列出，仍只计入已有计数（R2-S-1）；<br>- 命令改为带退出码的记录，按执行顺序输出，超出上限时保留全部非 0 再按时间补足，“还有 N 条”计被省略的条数（R2-S-2）；<br>- 示例定义 description ≤120 字符，正文写明被派为子 agent 时不套用流程（R2-M-1 与建议）；<br>- 抽查标准补边界 |

> 仅语义变化递增版本；纯 identity/provenance/元数据纠正沿用原版本，并在 Git/进度记录中留痕。

- 思考模式：RIGOROUS。
- 核心目标：让 suga 的主会话能按“监督者”方式工作，且主会话不再重复子 agent 已做过的探索：
  - 调研、计划阶段深入读仓库，可派 explore 汇总；
  - 实施阶段派 worker 按计划改；
  - 核对阶段只看改动清单里的关键改动和验证结果。
- scope freeze：
  - 只改提示面：`agent` 工具描述，加一份 agent 定义示例；
  - worker 改动清单加命令退出码；
  - 不改工具权限、审批、沙箱，不新增工具、配置项或定义来源。
- 暴露度：Full。
  - suga 远端为公开 GitHub 仓库，有 `release.yml` 发布流水线与 `v0.x` tag（最新 `v0.64.0`）。
  - 工具描述改动影响所有使用者，包括经 `pkg/sugasdk` 嵌入 suga 的 xhen。
- review budget：两轴（spec、standards）评审，建 ledger。第 1 轮有 `CORE_BLOCKING`，修订后做第 2 轮闭合确认。
- 停止条件：第 2 轮仍有 `CORE_BLOCKING` 时停下交给用户，不自动进第 3 轮。

## 背景与目标

子 agent 价值评测（`docs/research/2026-12-09-subagent-value-report.md`，issue `suga-q864`）发现，开启子 agent 后父会话上下文变小，但后续回合提示量没有同比下降。原因是父会话在重复探索：

- 问答任务里，父会话 22 次读搜中有 16 次与子会话读过的路径重叠；两个便宜组分别是 42/42、40/44。
- 模型常一次派出 3–4 个后台 explore，然后在等待时自己继续读同一范围。
- 实施轮父会话只能自己读改代码：抽查的 trace 只派了只读的 explore，没有派 worker。

用户的判断（2026-12-09）：这是流程和分工问题。人工监督者只在设计、写计划阶段深入探索仓库；实施阶段派子 agent 去写，自己只核对关键改动是否符合设计/计划，不再探索细节。

用户可见结果：

1. 装上 `supervisor` 定义后，用 `suga chat --agent supervisor` / `suga run --agent supervisor` 启动的会话按“调研 → 计划 → 派 worker → 核对”工作。安装方式是把仓库示例复制到 `$SUGA_HOME/agents/`，文档给出命令。
2. 不带 `--agent` 的普通会话，派后台子 agent 后不再自己探索同一范围；收到报告后以报告为准。
3. worker 的改动清单带每条命令的退出码，父会话不重跑命令就能判断验证是否通过。

## 名词

- 监督者：用 `supervisor` 定义启动的主会话。
- 调研 / 计划 / 实施 / 核对：监督者流程的四个阶段（见“关键流程”）。这是定义正文里的约定，不是运行时状态。
- worker：`agent` 工具的可写子 agent 类型（`agents.worker`，默认开启）。返回改动清单。
- 改动清单：worker 结果末尾的 `[worker changes]` 段（`pkg/agentcore/tools/native/agent_worker.go` `workerSection`）。它由 `internal/wiring/worker_changes.go` 的 `workerChanges.Text()` 生成，列出写过的文件、跑过的命令和计数。

## 范围与非目标

范围与受影响项目：

- suga：
  - `agent` 工具描述（`pkg/agentcore/tools/native/agent.go` `Description`、`agent_worker.go` `workerDescription`）；
  - worker 改动清单（`internal/wiring/worker_changes.go`）；
  - 示例定义 `.suga/agents/supervisor.md`；
  - README 的定义一节。
- xhen：经 `pkg/sugasdk` 使用同一 `agent` 工具，描述随 suga 版本变化。xhen 不改代码，升级 suga 后行为相同。
- 归属：都属于 suga 执行引擎的子 agent 能力（AGENTS.md 三项目分工）。分层不变：`pkg/agentcore` 不依赖 `internal/*`。

非目标（deferred）：

- 内置定义来源（随二进制发布的定义）。现在只有 `supervisor` 一个用例，不满足 SR1405.1 的两个复用用例，而且需要改 `agentdef.Load` 的读盘方式、来源标签、`--no-project-rules`、会话恢复与派发列表（S-2）。出现第二个内置定义的需要时再设计。
- 定义的“不参与派发”开关。现有定义都会进入 `agent` 工具的派发列表，示例定义同样如此（见“已确认事实”）。
- 运行时强制阶段（例如实施阶段收走父会话的读工具）。
- 子 agent 预算（`suga-bzjn`）、价格配置（`suga-glut`）、复跑评测（用户 2026-12-09 决定暂停）。
- 改默认值（`agents.enabled`、`agents.worker`）。

## 已确认事实与规范

- 工具描述：
  - 已写“Its report is the result: do not repeat its searches to check it”；后台一句只有“start several to explore in parallel”（`agent.go` `Description`）。
  - 描述按固定前缀设计（`agent.go` 注释引用 `docs/research/2026-10-23-fixed-prefix-tools-report.md`）。
  - `agent_test.go`、`agent_worker_test.go` 对描述有字符串断言；manifest golden（`internal/cli/testdata/manifest_*.golden.json`）只含工具名与参数，不含描述。
- `task` 工具有 `wait` 动作（`pkg/agentcore/tools/native/task.go`）。主会话有 `update_plan`。
- agent 定义：
  - 来源只有 `<workspace>/.suga/agents/*.md` 与 `$SUGA_HOME/agents/*.md`，`Load` 用 `os.ReadDir` 读盘（`internal/agentdef/load.go`）。
  - 头部字段只有 `name`、`description`、`model`、`thinking`、`tools`、`read_only`（`internal/agentdef/def.go`），只能收窄。
  - 能启动的定义都会进入 `agent` 工具的 `agent` 参数列表，可被派给子 agent（`internal/cli/agent_flag.go` `loadDispatchable`、README）；只读定义不能派给 worker（`internal/wiring/subagent_def.go`）。
  - 仓库已有 `.suga/agents/{architect,coder,reviewer}.md` 示例。
- worker 改动清单：
  - `changesRegistry.ExecuteTool` 在工具返回后调用 `record`，且只在 `!res.IsError` 时记录（`worker_changes.go`）。
  - shell 非 0 退出不置 `IsError`，退出码在 `res.Metadata["exit_code"]`（`pkg/agentcore/tools/native/code_exec.go`）。所以失败的验证命令会进清单，但当前不带退出码。shell 超时也是正常结果（退出码 -1）；只有被拒、参数校验失败、取消等未运行的调用走报错，不进清单，被拒的计入已有的 `denied` 计数。
  - 命令最多列 30 条（`maxShellListed`），计数照常。
- 规范：SR1403（最小路径）、SR1405 / SR1405.1（无证据不抽象，内置来源因此 deferred）、SR1410（最小充分）、SR1409（暴露度）、GR104（单文件 ≤1000 行）、GR108（装配只装配，退出码在 wiring 的记录器里处理，不进装配逻辑）、GR110（CLI 经真实分发测试）、SR2002（测试断言）、SR2004（CLI 结构参照，本设计不新增命令）。

## 总体方案

**方案 1：工具描述（所有会话）**

改三处措辞，不重写整段，新增文字合计不超过 400 字符（约 100 token）。措辞遵守固定前缀报告的约束：描述只依赖类型开关，不含会话内容。

- 后台：派出后台子 agent 后，做与它不重叠的事，或用 `task wait` 等它；不要自己探索它负责的范围。
- 报告：报告缺证据时，只定点读报告点名的 `file:line`。
- worker：交给 worker 时写明验收命令；核对时看改动清单里该命令的退出码，只读清单列出的文件。

**方案 2：`supervisor` 示例定义（按需安装）**

- 新增 `.suga/agents/supervisor.md`，与现有三个示例同格式。工具不收窄（等于基线），`description` 不超过 120 字符（它会进每个会话的派发列表），正文写四个阶段与规则（见“关键流程”），并写明被派为子 agent 时不套用这套流程、只完成交给它的任务。
- README 写安装命令：复制到 `$SUGA_HOME/agents/`，之后任何工作区都能 `--agent supervisor`。
- 与其他定义一样，它会进入 `agent` 工具的派发列表。派给 worker 时，等于让子 agent 按监督者方式工作；这是现有机制的结果，本设计不改。

**方案 3：worker 命令退出码**

- `record` 增加结果参数，命令记录由纯文本改为（命令, 退出码）；清单写成 `- $ <cmd> (exit N)`，超时为 `(exit -1)`。
- 仍只记录真正运行过的调用；被拒、参数错误等未运行的调用不列出，被拒的照旧计入 `denied`。
- 列出上限仍为 30 条：超出时保留全部非 0 的命令，再按执行顺序补足 0 的命令；输出按执行顺序；末行 `- ... and N more command(s)` 的 N 是被省略的条数，`shellRuns` 计数不变。

三项互相独立，可分别回滚。

## 架构

```mermaid
flowchart LR
  U[用户] -->|--agent supervisor| P[主会话: 监督者定义正文]
  P -->|调研: explore / research| E[只读子 agent]
  E -->|报告 file:line| P
  P -->|update_plan| PL[计划步骤+验收命令]
  P -->|实施: worker + 边界 + 验收命令| W[worker]
  W -->|报告 + 改动清单 含 exit| P
  P -->|核对: 清单与关键 diff| R[结论给用户]
```

代码组织：

- 工具描述：`pkg/agentcore/tools/native/agent.go`、`agent_worker.go`。
- 退出码：`internal/wiring/worker_changes.go`（`record`、`Text`、`changesRegistry.ExecuteTool`）。
- 示例定义：`.suga/agents/supervisor.md`。
- 文档：README 定义一节。
- 不新增包与命令；参照现有示例定义的格式。

## 关键流程

监督者会话（`supervisor` 定义正文的要点；全部是正文约定，属软约束，模型可能不遵守，靠真实模型抽查验证）：

1. **调研**：
   - 读用户点名的文件与相关文档；大范围问题派 explore（可后台并行）。
   - 派出后不读同一范围，用 `task wait` 等报告；以报告为准，缺证据时只定点读。
2. **计划**：用 `update_plan` 写步骤，每步写改动范围（文件或包）与验收命令原文；必要时先问用户。
3. **实施**：
   - 每步派一个 worker，提示里写：目标、边界、不做什么、验收命令原文。
   - 可能改同一文件的 worker 顺序执行，或给各自的 `cwd`（工具描述已有该建议）。
   - 等待时不读 worker 正在改的文件。
4. **核对**：
   - 验收命令原文出现在改动清单里且 `(exit 0)`，改动文件落在边界内；否则派 worker 返工，带上不符点，自己不改。
   - 只读清单列出文件中与计划相关的部分；退出码缺失或非 0 时才自己重跑。
5. **回复用户**：每步一行（做了什么、验收结果），列出未完成项。

普通会话（无 `--agent`）只受方案 1 的描述影响。

## 安全、数据、运维与回滚

- 安全：不改工具权限、审批、沙箱。示例定义不收窄，等于基线；worker 写入照常走审批。
- 数据：无持久数据变化。退出码只进入 worker 结果文本与已有结果事件。
- 运维：
  - 方案 1 改变工具表文本，升级后首个请求重建前缀缓存，发版说明写明。
  - xhen 升级 suga 后同样生效。
  - 示例定义需要用户自行复制安装。
- 回滚：三项分别 revert。方案 1 是行为变更，发版说明标为可单独回滚。

## 决策

- D1：流程放在 agent 定义正文里，按需启用；不做运行时阶段强制。
- D2：工具描述只改后台派发、报告使用、worker 验收三处措辞，增量 ≤400 字符。
- D3：评测暂停；验收用单元测试、反向验证与一次真实模型抽查，不做对比评测。
- D4（原 Q2）：worker 改动清单带退出码（超时为 -1），未运行的调用照旧不列出。
- D5：内置定义来源 deferred（SR1405.1）；`supervisor` 以仓库示例加用户目录安装交付。

## 待确认事项

- Q1：方案 1 的工具描述修改是否作用于所有会话？
  - A（推荐）：是。评测里普通会话同样有重复探索；增量 ≤400 字符。
  - B：只写进 `supervisor` 定义正文，普通会话不变，不触发前缀变化。
- Q2：`supervisor` 怎么交付？
  - A（推荐）：仓库示例加用户目录安装（D5）。
  - B：现在就做内置定义来源，开箱可用。需改 `agentdef` 读盘方式、来源标签、`--no-project-rules`、会话恢复与派发列表，约 5 个以上文件。

## 结论与人工计划 Gate

- 待用户确认 Q1、Q2 并批准本设计后，写实施计划。
- 验收（计划细化）：
  - 单元测试：
    - 三处描述措辞与字符增量；
    - 退出码：0、非 0、超时（-1）、被拒不列出、超过 30 条时非 0 全部保留且按执行顺序输出、`... and N more` 的计数。
  - 反向验证：去掉退出码读取，退出码用例失败。
  - `go test -race ./...`，主机 Windows `go test ./...`。
  - 主机真实模型抽查一次：用 `--agent supervisor` 做一个小的仓库改动任务，查 trace，通过标准：
    - 实施阶段派了至少一个 worker；
    - 最后一个 worker 结束后，父会话读调用的路径集合是改动清单文件集合的子集（没有读调用也算通过；与任务无关的读，如用户追加的问题，在抽查记录里单列，不计入）。
  - 抽查不过时，只调整措辞再测一次；仍不过，按 Q1=B 收窄并在报告中记录。
- 本设计批准不授权实施；push、发版另行授权。
