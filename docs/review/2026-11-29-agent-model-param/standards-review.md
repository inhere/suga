<!-- template_id: review; template_version: 1.2.0 -->
# agent 工具按次指定子 agent 模型（suga-kdv1）Standards/Governance 第 1 轮 评审

## 评审目标与范围

- 目标: Git root `inhere-tools/suga`；candidate commit `1940ea7b`；subject `docs/design/2026-11-29-agent-model-param-design.md`
- 修订版本: Draft 0.2
- 评审者: Standards/Governance 轴独立评审者（Claude 子 agent，未参与本设计的撰写与修订）
- 日期: 2026-11-29
- 排除项: 用户已选定的 Q1/Q2/Q3（均选 A）本身；Spec/Executability 轴的内容（实现是否唯一、测试细节）；只读核对，不改仓库，不提交

## 输入与方法

- 完整读取：semantic payload `tmp/idev-std/d/C0TJVugR8Kpr8ZAERo543A/payload.md`（review-contract、candidate loop、SR1301/SR1409/GR107–GR110）与 `tmp/idev-std/d/LysoVXM1D86b1PtHtpG8jg/payload.md`（design-contract、design 模板）；suga `AGENTS.md`；设计全文（`git show 1940ea7b:<subject>`，102 行）。
- 抽查被引证据：`pkg/agentcore/tools/native/agent.go:148-300`、`internal/wiring/subagent.go:157-250`、`internal/wiring/runtime_methods.go:31-41`、`internal/wiring/runtime.go:430-445,545-570`、`internal/wiring/manifest.go:600-630`、`internal/config/providers.go`（api_key 解析）、`internal/config/model_catalog.go:185`、`pkg/agentcore/layering_test.go`（存在）。
- 暴露度事实：`git tag`（v0.9.1 等）、`.github/workflows/release.yml`、README 第 36–40 行（eget / go install / GitHub Releases 公开安装方式）、远端 `github.com/inhere/suga`。
- 跨项目：在 `../xhen`、`../gofer` 中 grep `AgentRequest|AgentReport|native.NewAgentTool`，无引用。
- 先例：`docs/design/2026-11-28-origin-confirm-remember-design.md:8,65`、`docs/design/2026-11-26-background-fork-design.md:90`（评审目录/ledger 声明与“受影响项目”写法）。

## 验收标准

- design-contract“必需内容”与 design 模板 1.2.0；SR1103 修订记录；SR1108 公开声明。
- SR1409 暴露度判定与 Full 的两轴 + ledger 要求（review-candidate-loop：`docs/review/<subject>/review-ledger.json` 与每轴报告）。
- SR1301 安全核对清单；SR1409 安全边界列表（权限、沙箱、受保护配置、认证、拒绝门）及“Secret/凭据处理”“出机器动作”条目。
- AGENTS.md 分层：`pkg/agentcore` 不得依赖 `internal/*`；GR108 装配只装配；GR104/GR107/GR110。
- review-candidate-loop 的 scope necessity：新增机制须能追溯到核心目标。

### 逐项核对结论

1. design-contract 必需内容：公开声明（模式/核心目标/scope freeze/review budget/停止条件）有；修订记录有；背景、名词、范围与非目标、事实与规则 ID、方案、架构（代码组织）、流程、安全/数据/回滚、决策、待确认、结论与 Gate 均有。缺：评审目录与 ledger 声明、受影响项目（见 KS1）。
2. 暴露度 Full：成立。依据可核实（公开仓库、`v*` tag 触发 `release.yml` 发三平台、README 对外安装方式），符合 SR1409“项目自述不能单独作为低暴露证据、不明按 Full”。“不是安全放宽”的结论按 SR1409 安全边界清单逐项判断成立：
   - 权限/工具白名单/审批：子 Runner 的 registry、childPolicy、external-origin guard 与模型无关（`subagent.go:183-200`），不变。
   - 沙箱、受保护配置、认证、拒绝门：不触及。
   - 凭据：每个 provider 的 api_key 来自自身配置或 KeyEnv（`providers.go:190,222,250`），`loadRuntimeSettings` 按所选引用构建该 provider 自己的客户端；选 B 不会把 A 的 key 发给 B，凭据处理不新增、不改变。
   - 更贵/能力不同的 provider：属费用与数据去向问题，不在安全边界清单内；可选集严格限于用户已配置的引用，且 enum + 精确匹配是入参校验。费用由 `agents.max_tokens` 与 budget 兜底。
   - 但论证有一处缺口（KS2）：决定权从“人”（`:model`）移到“模型”，以及 `suga run`/ACP 下没有 `:model`，设计未写明，不影响结论。
   - SR1301：鉴权 不适用（不改认证/授权）；注入防护 不适用（不拼命令/SQL）；秘密不进日志/输出 已核对（trace/meta 只记 `<provider>/<model>` 引用，不含 key）；入参校验 已核对（D1/D2 精确匹配 + enum，fork+model 报错）；资源归属 不适用。
3. 分层：`native` 侧只收 `[]string`（`SetModels`）、`AgentRequest.Model`/`AgentReport.Model` 为纯字段，不引入 `internal/*`，与 `layering_test.go` 不冲突。GR108：`runtime.go`/`manifest.go` 只把 `modelOptions` 的 ref 传入，属装配；优先级判断放在既有宿主 `subAgents.assemble`（`subagent.go:165-172`，现有 `agents.model`/`mainModel`/fork 判断已在此），沿用现有归属，不是新的装配层内联。满足。
4. 无法追溯到核心目标的机制：见 KS3。
5. 修订记录与选项记录：0.1/0.2 两条，0.2 写明用户原话与 Q→D 映射；选项记录列出 Q1–Q3 的 A/B 与选择及对应 D8–D10。完整。

## 发现

### KS1 [MEDIUM] 缺评审目录/ledger 声明与“受影响项目”一行

- disposition: CORE_CORRECTIVE；user_visible_effect: false
- 证据: 设计第 8 行只写“两轴评审，第 1 轮全 PASS 即止”，未给出 `docs/review/<subject>/` 路径与 `review-ledger.json`、`standards-review.md`、`spec-review.md`；全文无“受影响项目”。D10 已定 Full 两轴，review-candidate-loop 要求 Full subject 的固定报告与 ledger 路径；design-contract 必需“范围、非目标和受影响项目”。先例 `2026-11-28-origin-confirm-remember-design.md:8,65`、`2026-11-26-background-fork-design.md:90` 均写明。
- 影响: 评审产物落点与 ledger 不可定位，Gate 核对时需另行推断；受影响项目缺失，读者无法确认 gofer/xhen 是否需要配合。核实结果：xhen、gofer 均无 `AgentRequest/AgentReport/NewAgentTool` 引用，gofer 经 `-a suga` 只看到工具 schema 多一个可选参数。
- 建议: 第 8 行补“报告与 ledger 在 `docs/review/2026-11-29-agent-model-param/`（`standards-review.md`、`spec-review.md`、`review-ledger.json`）”；“范围”补“受影响项目：仅 suga（gofer 经 `-a suga`、xhen 经 SDK 均无需改动）”。属元数据/声明补全，不递增版本。

### KS2 [LOW] “不是安全放宽”的论证漏了决定权转移与凭据隔离两点

- disposition: CORE_CORRECTIVE；user_visible_effect: false
- 证据: “安全”第 1 条理由是“只能选用户已配置、本可 `:model` 切换的模型，不碰凭据……”。实际差别：(a) 原来换到某个未被主模型/compact/fallback 使用的 provider 要人执行 `:model`，现在模型可以自己决定把子任务（含工作区内容）发给它；`suga run`/ACP（gofer `-a suga`）根本没有 `:model`。(b) “不碰凭据”成立的原因是 provider 各自取 key（`providers.go:190,222,250`），设计没写依据。
- 影响: 结论（按 SR1409 清单不是安全边界变化）不变，但评审者与 Gate 无法从文中看出这两点已被考虑；日后有人以“数据会发到另一家”为由质疑时缺记录。
- 建议: 在第 1 条后补一句：“决定权由人转给模型，但目的地仅限用户已配置的 provider，每个 provider 用自己的凭据（`providers.go:222`），不跨 provider 传递 key；不在 SR1409 安全边界清单内。”不需要新增开关（与 D7 一致）。

### KS3 [LOW] 三处显示/文案机制未追溯到核心验收，且无对应验证

- disposition: CORE_CORRECTIVE；user_visible_effect: true（改变 `:tasks` 行与所有子 agent 结果页脚的文本）
- 证据（同类全部出现点）:
  1. D6 `:tasks` Summary 改为 `agent: <描述> [<ref>]`：任务 Label `model` 与 trace attr 已能显示实际模型，Summary 变化是额外 UI；
  2. D6 / 架构“页脚追加模型”：`agentFooter`（`agent.go:225`）对每次子 agent 调用都生效，未限定“仅传了 `model` 时”，会改变所有现有调用的工具结果文本；
  3. D1 “超过 20 个截断为 `... N more`”：`:model` 现有错误不截断（`runtime_methods.go:35-41`），且 schema 已用 enum 列出全部可选值，截断是新行为。
  “验证”一节只覆盖 enum、错误、优先级、trace attr、GR110，未覆盖 Summary、页脚、截断、任务 Label。
- 影响: 核心目标是“可按次选模型且只能选已配置的”；能验证实际模型的最小手段是 tool meta + trace attr（已在验证中）。上述三项不影响核心验收，但会改变用户/模型看到的文本且无验收，scope freeze 写了“页脚显示”却未说明必要性（review-candidate-loop：necessity 未证明时不应扩张）。
- 建议: 二选一，按最小改动优先：(a) 删除 Summary 改动与截断（错误沿用 `:model` 原样列出），页脚改为仅在实际模型与默认不同时追加——或整体只保留 meta + trace + Label；(b) 若保留，写一句必要性（如“页脚让主模型知道这份报告出自哪个模型”），并在“验证”各加一条断言。

## 覆盖缺口与限制

- 未评 Spec/Executability：例如 `manifest.go` 中 `NewAgentTool(nil)` 旁取 `configuredModelOptions` 的入参来源、per-call 模型是否继承 thinking override、`loadRuntimeSettings` 错误前缀 `agents.model:` 对 per-call 是否误导——这些留给另一轴。
- 只抽查了被引行号的一部分（agent.go、subagent.go、runtime_methods.go、runtime.go、manifest.go、providers.go），observe.go/trace.go/chat_commands.go 行号未逐一核对。
- 未运行代码或测试；结论基于文档与静态读取。

## 结论

PASS。无 `CORE_BLOCKING`：design-contract 主体齐全，Full 暴露度有可核实事实支撑，“非安全放宽”按 SR1409 清单与 SR1301 逐项判断成立，分层与 GR108 满足，修订与选项记录完整。KS1–KS3 均为 `CORE_CORRECTIVE`，其中 KS3 带 `user_visible_effect: true`，修订后可按 ledger 2.2.0 走一轮纠正确认。

## 剩余风险与后续

- 费用风险：模型可能常选更贵的模型；目前只靠 `agents.max_tokens` 与 budget 兜底，没有按次可见的费用汇总之外的提示。实施后可从 trace 的 `model` + `cost_usd` 观察，非本轮阻断。
- 计划阶段需落实 KS1 的目录/ledger 与 KS3 的取舍；D8 另登记的 issue 须在计划或交付前实际创建。
