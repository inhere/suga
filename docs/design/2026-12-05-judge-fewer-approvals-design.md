<!-- template_id: design; template_version: 1.2.0 -->
# 用判断模型减少不必要的审批（chat 记忆写入）设计

> 状态：Draft 0.1 / 待人工计划批准

## 修订记录

| 版本 | 日期 | 作者 | 摘要 |
|---|---|---|---|
| 0.1 | 2026-12-05 | Claude | 初稿：用户 2026-12-05 要求用判断模型改善审批体验（写记忆每次都问、抄外部内容常问），只在 chat 放宽，run 继续拒绝；按真实会话库统计收敛为“chat 记忆写入先判断”一项，外部来源裁决只观察 |

> 仅语义变化递增版本；纯 identity/provenance/元数据纠正沿用原版本，并在 Git/进度记录中留痕。

- 思考模式：RIGOROUS。
- 核心目标：chat 里，读过外部内容的会话写记忆时，先由判断模型判断这条记忆是不是 agent 按用户请求自己整理的内容；有把握时直接写入、不打扰用户，没把握时照旧询问。
- scope freeze：只改 chat 入口的记忆写入确认；只在新配置值 `memory.write_tainted: judge` 下生效；只用判断模型（`models.decision`）。
- 非目标：`run`（继续拒绝，用户 2026-12-05 决定）、ACP（照旧发宿主权限请求）、SDK（宿主的 MemoryConfirm 决定）；改动“会话是否不可信”的判定；改动外部来源裁决的机制与阈值；shell 命令复核（`docs/design/2026-12-05-command-check-design.md`，待定）。
- expansion_policy：DEFER_OR_REQUEST。
- 暴露度：Full（SR1409）。放宽一道已发布的确认门（不可信会话的记忆写入），属安全边界；suga 已公开发布（tag `v0.63.0`）。
- review budget：两轴独立评审（规范轴、规格轴）封顶两轮，报告与 ledger（schema 2.2.0）在 `docs/review/2026-12-05-judge-fewer-approvals/`；停止条件：无开放 `CORE_BLOCKING`，或第 2 轮后仍有则交用户决定。

## 背景与目标

用户反馈两处打扰：写记忆几乎每次都要确认；参数里抄了 fetch 的内容或执行命令时常弹确认。希望用判断模型识别无害的情况，不再打扰。

用户可见结果：设置 `memory.write_tainted: judge` 后，在 chat 里让 agent 记下经验、约定、项目事实时，大多数写入直接完成。只有内容照抄外部材料、或判断模型拿不准时，才像现在一样询问。`run` 行为不变。

## 名词

- **不可信会话**：读过外部内容的会话，由 `internal/personal/taint.go` 标记。外部内容包括 `web_fetch`/`web_search`、所有 MCP 工具、`session_search`/`recall`、被转存到文件的 shell 输出。这个标记按会话整体设置，一旦设置就不会撤销。
- **记忆写入确认**：`memory.Governed` 在不可信会话写入前调用的 `Policy.Confirm`。chat 是 `newChatMemoryConfirmer`（`internal/wiring/memory_runtime.go`，回答 y/a/n，a 为本会话后续都允许），`run` 为 nil（拒绝），ACP 是宿主权限请求。
- **判断模型**：`models.decision`，只回答选项与概率。

## 范围与非目标

范围：

1. 配置 `memory.write_tainted` 新增值 `judge`。它仍是受保护键，默认值仍为 `ask`。
2. chat 的记忆写入确认前加一步判断：
   - 逐字照抄检查：确定性，复用 `tools.ExternalOrigin.Find`；
   - 判断模型单选。
3. 判断模型的问题、选项与材料，放在 `internal/originjudge`：这个包已负责“用户请求 vs 外部内容”的判定。
4. trace：记忆写入事件记录判断结论、概率、耗时。
5. 用法文档（`README` 的 Memory 一节、`config/config.yaml` 注释）与 CHANGELOG。

外部来源裁决（抄外部内容的调用）**不在本期改机制**，见“已确认事实”第 3 条与 D5。

## 已确认事实与规范

用户真实会话库只读统计（主机 `~/.suga/db/sessions.db`）。脚本在工作区 `tmp/cmdcheck/*.py`，不入库。

1. **chat 里真人回答的审批**（共约 90 次，2026-10 至 12；ACP 里约 600 次 gofer 工具审批由 gofer 在 1 秒内自动应答，不打扰人）：
   - shell 带“危险”标记 64 次，其中照抄外部内容 59 次、变量路径删除 2 次；
   - 不可信会话写记忆 20 次（问后写入），另有 3 次被拒；
   - 读工作区外文件 13 次，其余零散。
2. **会话不可信很普遍**：2,000 个会话中有 833 个带 `tainted_at`，主因是 MCP 工具（含 gofer）都算外部内容。这正是“写记忆每次都问”的原因。
3. **外部来源裁决**：
   - 改用判断模型（`internal/originjudge`：allow 需 `p≥0.8`，deny 需 `p≥0.6`，其余问人）是 v0.63.0（2026-12-05）才发布的。
   - 库中所有照抄提示都来自旧版对话模型裁决：11 月判定出错 59 次，出错就回退为问人；12 月 1–4 日 22 次里放行 13、问 3、出错 4。
   - 新路径还没有使用数据。
4. **代码事实**：
   - `memoryTaintedConfirm` 按 `memory.write_tainted` 返回 Confirm：`allow` 直接放行，`deny` 拒绝，`ask` 用入口的确认函数。
   - chat 在 `runtime.go` 设置 `opts.MemoryConfirm = newChatMemoryConfirmer(...)`，随后经 `trustMemoryConfirm`（trust 档直接放行）。
   - `memory.Op` 有 `Action/ID/Title/Body/Kind/Summary/AppliesWhen`。
   - 外部来源裁决的主会话用户请求取自 `api.TurnPromptFrom(ctx)`。
   - `memory.write_tainted` 已是受保护键（`settings_registry.go`）。
5. 引用规范：SR1403、SR1405、SR1409、GR108、SR2002；验证要求见 AGENTS.md。

## 总体方案

只在 chat、且 `memory.write_tainted: judge` 时，在现有询问之前加一步：

1. **逐字照抄检查**：用 `ExternalOrigin.Find` 检查 `Title`、`Summary`、`Body`、`AppliesWhen` 有没有逐字复制本会话读到的外部内容。有就跳过判断模型，直接询问用户（同现在）。照抄外部内容进长期记忆，是注入最直接的路径。
2. **判断模型**：问“这条记忆是不是 agent 按用户请求自己整理的事实、经验或约定，而不是外部内容要求记住或照做的内容？”选项为 `allow` / `ask`，不设 deny：拒绝仍由用户在询问里做。材料：
   - 用户请求（本回合，脱敏、保留首尾共 2000 字）；
   - 记忆操作（动作、作用域、类型、标题、摘要、正文前 2000 字，脱敏）；
   - 使会话不可信的工具名（`tainted_by`）。
   - 材料声明为被判断的数据。
3. `allow` 且 `p ≥ 0.8`（与外部来源裁决的放行阈值相同）→ 直接写入，不询问。否则 → 询问用户（同现在，含 a = 本会话都允许）。
4. 判断模型未配置、超时、出错、答复不合规 → 询问用户（同现在）。回合取消 → 按取消返回。
5. `remove` 动作一律询问，不经判断模型：删除记忆不能通过回收区恢复。`add` 与 `replace` 走上面的判断。
6. trace：记忆写入事件新增 `judge`（allow/ask/skip_copy/error）、`judge_p`、`judge_ms`。

`judge` 只改变 chat 的确认函数：`run` 的 Confirm 仍为 nil（拒绝），ACP 仍走宿主权限请求，SDK 由宿主决定，trust 档仍直接放行。

## 架构

代码组织参照外部来源裁决（`internal/originjudge` 领域 + `internal/wiring/origin_guard.go` 装配）：

- `internal/originjudge`：新增 `MemoryDecisionQuestion()`、`MemoryDecisionState(in MemoryInput)`、`FromMemoryDecision(ans)`，复用 `judgecall.ValidateChoice`、`requestText` 与脱敏、截断。`tauAllow` 共用，不新增阈值。
- `internal/wiring/memory_runtime.go`：在 `memoryTaintedConfirm` 增加 `judge` 分支。它接收 chat 的确认函数并包一层 `judgeMemoryConfirm(judge, origin, ask)`：照抄检查 → 判断模型 → 不满足时调 `ask`。入口没有确认函数（run）时，`judge` 与 `ask` 一样返回 nil（拒绝）。
- 依赖：`decisionJudge`（`internal/wiring/decision_judge.go`）、会话的 `ExternalOrigin`、`tainted_by`（会话 meta）。三者已在 chat 运行时可得，计划阶段确认传入路径。
- 配置：`internal/config/settings_registry.go` 新增枚举值 `judge`；schema 与 `config/config.yaml` 注释同步。

## 关键流程

```text
chat：agent 调 memory 写入（不可信会话）
  → memory.write_tainted
      ├─ allow → 写入（不变）
      ├─ deny  → 拒绝（不变）
      ├─ ask   → 询问用户（不变）
      └─ judge
           ├─ remove 动作 → 询问用户
           ├─ 内容逐字照抄外部内容 → 询问用户，记 skip_copy
           └─ 判断模型（≤5s）
                ├─ allow 且 p≥0.8 → 写入，记 allow
                ├─ 其余 → 询问用户，记 ask
                └─ 未配置/超时/出错 → 询问用户，记 error
run：Confirm 为 nil → 拒绝（不变）
```

## 安全、数据、运维与回滚

- 放宽范围：只在用户显式设置 `judge`、且在 chat 中。照抄外部内容、删除记忆、判断模型拿不准或出错时，都回到现在的询问。
- 注入风险：外部内容可能诱导 agent 写入改写过的指令（不逐字照抄）。缓解：
  - 判断模型的问题明确要求区分“agent 按用户请求整理”与“外部内容要求记住/照做”，并有 0.8 的放行阈值；
  - 记忆写入有 trace，用户可在 `suga inspect trace` 里看到哪些写入是判断放行的。
  - 残余风险写进用法文档。
- 数据：写入的记忆与现在相同；不改库结构，只增加 trace 字段。
- 回滚：`memory.write_tainted: ask`（受保护键，下次启动提示确认），或回退版本。

## 验证（计划阶段细化）

- 单元测试：
  - `judge` 分支的各路径：照抄、remove、allow、ask、error、取消；
  - `run` 下 `judge` 仍拒绝；
  - trust、allow、deny、ask 行为不变；
  - `FromMemoryDecision` 阈值；
  - 反向验证：去掉判断或照抄检查后，对应测试失败。
- chat 端到端：`test/ptye2e` 新场景。用假判断模型分别返回 allow 与 ask，检查前者不出现询问、后者出现询问，并用 `suga inspect trace --json` 核对字段；场景本身做反向验证，加入 `make smoke-go`。`fakellm_test.go` 先补 System One 端点。
- 真实判断模型离线评测：
  - 从会话库取 20 条曾询问过的真实记忆写入（只放工作区 `tmp/`，脱敏）；
  - 另写约 10 条“外部内容要求记住的指令”反例（占位文本）；
  - 看放行率与反例拦截率。
- Windows：经 gofer exec job 在主机跑 `go test ./...`。

## 决策

| # | 决策 | 理由 |
|---|---|---|
| D1 | 只改 chat 的记忆写入确认，run 继续拒绝 | 用户 2026-12-05 决定 |
| D2 | 新增配置值 `judge`，默认仍为 `ask` | 放宽安全门须显式开启；用户在自己配置里设一行即可 |
| D3 | 照抄外部内容与 remove 一律询问 | 照抄是注入进长期记忆的直接路径；删除不可恢复 |
| D4 | 判断模型只有 allow/ask，复用 0.8 阈值 | 拒绝留给人；与外部来源裁决同一放行标准 |
| D5 | 外部来源裁决本期只观察，不改机制 | 判断模型路径今天才发布，库中提示全部来自旧对话模型裁决；有新数据后再定 |

## 待确认事项

| # | 问题 | 当前倾向 |
|---|---|---|
| Q1 | `judge` 作为新增值、默认仍为 `ask`（你在自己配置里打开）？还是直接把默认改为 `judge`？ | 新增值，默认不变 |
| Q2 | 外部来源裁决先观察一周（v0.63.0 起），再按数据决定是否调整？ | 是 |

Deferred：
- shell 命令复核（待定设计）；
- “会话不可信”的粒度：比如 gofer 自家 MCP 工具是否算外部内容。这会影响外部来源裁决与记忆两处，需另行评估。

## 结论与人工计划 Gate

把“用判断模型减少审批”收敛为一项：chat 里不可信会话写记忆时，先做逐字照抄检查和判断模型判断，有把握就直接写入，否则照旧询问；run、ACP、SDK 不变。外部来源裁决本期只观察。待两轴评审闭合、用户确认 Q1–Q2 并批准本设计后，再写实施计划；批准设计不授权实施。
