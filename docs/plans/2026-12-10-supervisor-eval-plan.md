<!-- template_id: plan; template_version: 1.3.1 -->
# 监督者流程对比评测 实施计划

> 状态：Draft 0.3 / 已批准（0.2 由用户 2026-12-10 批准：“批准评测计划 0.2”；0.3 按用户同日决定：“主模型用它，子agent用便宜模型来”）

## 修订记录

| 版本 | 日期 | 作者 | 摘要 |
|---|---|---|---|
| 0.1 | 2026-12-10 | Claude | 初稿 |
| 0.2 | 2026-12-10 | Claude | 一轮合并评审 PASS（无 CORE_BLOCKING）后按 4 条纠正与 4 条建议修订：<br>- 答案只取最后一次工具调用之后的文本（F1）；<br>- 写明本次只隔离定义正文、两组都有 worker、只读任务的含义，不与上次报告跨表比较（F2）；<br>- 被上限停止的运行算未通过，运行顺序按轮次交错（F3）；<br>- 用量按任务分别估算，总上限改为 70M（F4）；<br>- 超时、派发核对、判据措辞、预算口径与完整命令（F5–F8）。 |
| 0.3 | 2026-12-10 | Claude | 用户决定（预跑两次因主模型服务过载超时后）：“主模型用它，子agent用便宜模型来”。两组都加 `agents.model: command-code/deepseek-v4.1-flash`（上次 `on-cheap` 的子模型），主模型仍为 `openai-codex/gpt-6.2-sol`；比较的变量仍只是是否以 `supervisor` 定义运行。预跑 1、2 的结果（主/子同模型）不计入。 |

> 仅语义变化递增版本；纯 identity/provenance/元数据纠正沿用原版本，并在 Git/进度记录中留痕。

思考模式 `RIGOROUS`。核心目标：用上次子 agent 价值评测的同一套多轮任务，比较“默认开启子 agent”（`on`）与“以 `supervisor` 定义运行”（`supervisor`），回答监督者流程是否降低后续回合父会话提示量、且不降低通过次数。scope freeze：只做下文 T1–T6；扩展一律 deferred 或请示。评审预算：一轮合并轴评审（本机工具档，见“范围”）；有 `CORE_BLOCKING` 时修订后再做一轮闭合确认。停止条件：用户批准或拒绝本计划。

## 目标与完成定义

- 评测运行器 `scripts/eval` 能经 ACP 驱动 suga（`--driver acp`），因为 `suga run` 没有可写的 worker 子 agent，监督者流程只能在 chat 与 ACP 里完整运行（用户 2026-12-10 决定：评测走 ACP，run 不支持 worker）。
- 评测组目录可指定 agent 定义；运行器有累计用量上限，超出即停（解决 `suga-vsim`，上次评测超出批准上限 8.5M）。
- 本次对比只隔离一个变量：会话是否以 `supervisor` 定义运行。两组都走 ACP，可写任务里两组都能派 worker（ACP 默认模式开启 worker），所以本次 `on` 与上次 run 驱动的 `on` 不同，两份报告的数字不做跨表比较。`multi-module-qa` 是只读任务，两组都没有 worker，只比较调研阶段。
- 跑完对比评测，写出报告 `docs/research/<完成日期>-supervisor-eval-report.md`，按下文事先写定的判据给出分级结论。
- 完成定义：T1–T6 的完成标准全部满足；报告提交到 suga main（本地提交，推送另行授权）。

## 范围、排除项与授权

- 范围：`scripts/eval`（ACP 驱动、评测组的 agent 定义、累计上限）、`scripts/eval/variants/supervisor-eval/` 两个评测组、主机上的预跑与完整评测、报告。
- 排除项：不改 suga 的产品代码（`internal/`、`pkg/`）；不改任务定义与判分；不补 `off`、`on-cheap-hy` 等其他子模型组与对照任务 `explore-callers`；不配置模型价格（`suga-glut`）；不改 `supervisor` 定义正文。评测中发现的产品问题只开 issue。
- 暴露度：本机工具档。`scripts/eval` 是开发评测工具，不随二进制发布、不被安装；出错可 revert；不迁移持久数据；不处理新的 Secret（沿用 `--config-from` 读主机配置，不复制 `.env`）；唯一的出机器动作是向模型服务发请求，受本计划的用量上限约束；不改安全边界。
- 授权（批准本计划同时授权）：在主机上按 T4、T5 运行评测，模型请求总用量上限 **70M token**（含预跑），单次运行上限 **6M**。按上次各任务 `on` 组中位数（qa 2.89M、fix-glob 1.12M、model-type 2.90M）估算，`on` 组 9 次约 21M；`supervisor` 若为其 1.5 倍约 31M，加预跑约 55M，留约 15M 余量。超出任一上限时运行器自动停止，我停下汇报，不自行续跑。
- `host_or_non_offline_action=REQUIRED`

## 输入与批准证据

- 方法与指标沿用已批准设计 `docs/design/2026-12-08-subagent-value-eval-design.md` 0.4（任务、`--repeat 3`、父/子分开指标、“后续回合父提示量”定义、成本缺价格时改比总提示量）。
- 上次报告 `docs/research/2026-12-09-subagent-value-report.md`；监督者流程设计 `docs/design/2026-12-09-supervisor-flow-design.md` 0.4（D3：当时评测暂停）。
- 用户 2026-12-10 原话：“让评测脚本走 ACP，run 不支持 worker；复跑对比评测”。
- 计划批准：待用户。

## Capability Discovery

### Capability decisions

| capability_id | required_capability | searched_candidates | direct_reuse | thin_adapter_or_owner_extension | decision | proven_gap | duplication_and_lifecycle_risk |
|---|---|---|---|---|---|---|---|
| CAP-01 | 评测运行器经 ACP 驱动 suga 多轮会话 | `scripts/acpprobe/acp_probe.py`；`github.com/coder/acp-go-sdk` v0.20.0（已是 suga 依赖，含客户端）；`scripts/eval` 的 run 驱动 | Python 探针不能接入 Go 运行器的指标与汇总 | 在 `scripts/eval` 内扩展一个驱动，用 acp-go-sdk 客户端 | OWNER_EXTENSION | run 无 worker；探针不产出运行器结果 | 指标、汇总仍只有一份（run/ACP 共用） |
| CAP-02 | 评测组指定 agent 定义 | `Variant`（config/env/workspace） | 否 | `Variant` 加一个可选字段 | OWNER_EXTENSION | 现有字段无此能力 | 无 |
| CAP-03 | 累计用量上限 | `suga-vsim`；运行器现有 stats/trace 读取 | 否 | 运行器内按运行累计并在运行中轮询 | OWNER_EXTENSION | 现无上限，上次超支 | 无 |

### New module candidates

| candidate_id | capability_id | proposed_module | searched_candidates | direct_reuse_gap | thin_adapter_or_owner_extension_gap | proven_gap | unique_owner_and_lifecycle | deletion_or_merge_handling |
|---|---|---|---|---|---|---|---|---|
| NONE | none | none | none | none | none | none | none | none |

### Rejected new tools

| rejected_candidate | capability_id | deletion_test_and_reason |
|---|---|---|
| NONE | none | none |

## 前置检查与 fail-closed 条件

- 基线：Git root `inhere-tools/suga`，branch `main`，HEAD `0beff82a`，工作区干净。
- 主机有可用的主模型配置（上次用 `%USERPROFILE%\.suga`，主模型 `openai-codex/gpt-6.2-sol`）；预跑前用 `suga config get model` 核对，与上次不同则在报告写明。
- `supervisor` 定义随二进制内置（v0.65.0 起），评测用 T4 前从当前 main 构建的二进制。
- fail-closed：预跑里 `supervisor` 组没有派 worker、或两组都没有派发任何子 agent、trace 缺 `child_session_id`、或 ACP 会话 id 与 trace 对不上时，停下修复，不进入完整评测。

## 波次与依赖

1. 第 1 波（代码）：T1 → T2 → T3，单个实施者顺序完成。
2. 第 2 波（评测）：T4 预跑 → T5 完整评测（依赖第 1 波）。
3. 第 3 波：T6 报告。

## 任务

### T1 ACP 驱动

- 文件: `scripts/eval/acp.go`（新）、`scripts/eval/acp_test.go`（新）、`scripts/eval/main.go`（选项与分派）、`scripts/eval/README.md`。
- 动作:
  - 新选项 `--driver run|acp`（默认 `run`，行为不变）；`acp` 只用于 `--agent suga`。
  - ACP 驱动每个任务起一个 `suga acp` 进程（同一隔离环境 `isolatedEnv`、工作区 `ws`），用 acp-go-sdk 客户端：`initialize` → `session/new{cwd: ws}` 取会话 id（即后续 `inspect` 用的 `sid`）→ 任务 `mode` 不是 `allow-write` 时 `set_config_option mode=read_only` → 有 agent 定义时 `set_config_option agent=<名>`（T2）→ 每轮一个 `session/prompt`，收 `agent_message_chunk` 文本，收到 `tool_call`/`tool_call_update` 时清空缓冲，只把最后一次工具调用之后的文本作为该轮答案（与 run 驱动的 `result` 即最终回复同口径；中间叙述不计入，避免判分偏宽）；`session/request_permission` 一律选 allow_once；ACP 进程用该任务现有的整体超时 ctx（`--timeout`）启动，超时或被上限停止时结束进程（含 Windows 上确认退出）；结束关闭连接与进程。
  - 会话 id 用 `session/new` 返回的 id，覆盖 `runTask` 预先生成的 `eval-…` sid。
  - acp-go-sdk 客户端须实现 `Client` 全部方法：用不到的（文件读写、terminal、elicitation）返回错误；`initialize` 用 `acp.ProtocolVersionNumber`；权限选项按 Kind `allow_once` 选择。
  - 每轮记录与 run 驱动相同的 `TurnRun`（答案、耗时）；之后的 stats/trace/子会话指标沿用现有代码，不复制。
  - 进程异常退出或某轮出错：该次运行记 `Error`，与 run 驱动的处理一致。
- 验证（目录 `inhere-tools/suga`）:
  - `TMPDIR=/tmp/sgotmp GOWORK=off go test -count=1 -run ACP ./scripts/eval/`：用 fake 模型跑一个两轮任务，断言两轮答案、`sid` 与 trace 中的会话一致、只读任务的会话模式为 `read_only`；另一例在工具调用前有叙述文本，断言答案只含最后一次工具调用之后的文本。
  - real-env：T4 预跑即为真实模型验证。
- 完成标准: fake 两轮任务经 `--driver acp` 产出与 run 驱动同结构的结果 JSON；`--driver run` 的既有测试不变。
- 依赖: 无。
- 推荐执行者: sonnet 子 agent。

### T2 评测组指定 agent 定义

- 文件: `scripts/eval/variant.go`、`scripts/eval/variant_test.go`、`scripts/eval/variants/supervisor-eval/on/config.yaml`、`scripts/eval/variants/supervisor-eval/supervisor/{config.yaml,agent}`。
- 动作: 评测组目录可放一个 `agent` 文件（一行定义名）。ACP 驱动用它选定义；run 驱动传 `--agent <名>`。新建两个组：`on`（只设 `agents.model` 为便宜子模型，0.3）与 `supervisor`（同样的 `agents.model` + `agent` 文件写 `supervisor`）。
- 验证: `go test -count=1 -run Variant ./scripts/eval/`（读取、空行与非法名报错）；T1 的 fake 测试加一例：带 `agent` 的组在会话 config 选项里 agent 为该名。
- 完成标准: 两个组目录存在；带 `agent` 的组在 ACP 会话里生效。
- 依赖: T1。

### T3 累计用量上限（`suga-vsim`）

- 文件: `scripts/eval/main.go`、`scripts/eval/budget.go`（新）、`scripts/eval/budget_test.go`（新）；`--order interleave` 在 `runTaskSet`。
- 动作: 新选项 `--budget-tokens N`（全部运行累计）与 `--run-budget-tokens N`（单次）。用量 = 父会话与全部子会话的提示量（含缓存）加输出（比报告里的“总提示量”多算输出，上限按此口径）。运行中每 30 秒执行一次 `suga inspect stats --session <sid> --json`（含子会话）读取用量；超出单次上限则终止该次运行（记 `budget_stopped`）；超出累计上限则终止当前运行并不再开始后续运行，退出码非 0，最后一行打印累计用量。
- 验证: `go test -count=1 -run 'Budget|Order' ./scripts/eval/`（注入用量读取：单次超限终止、累计超限不再开跑、未超限不干预；交错顺序的运行序列）。
- 完成标准: 测试通过；`README.md` 写明两个选项。
- 依赖: T1。

### T4 预跑（主机）

- 文件: 无代码；输出在主机 WP `tmp/eval/supervisor/pre/`（不入库）。
- 动作: 从当前 main 构建 suga；`multi-survey-fix-glob` 在 `on`、`supervisor` 两组各跑 1 次（`--driver acp --repeat 1 --run-budget-tokens 6000000 --budget-tokens 12000000`）。核对：子 agent 被派发；`supervisor` 组派了 worker；父/子指标、`child_session_id` 正常；单次用量。
- 验证: 结果 JSON 与 `compare` 输出；trace 抽查。
- 完成标准: 两次运行无 `Error`、指标齐全；用预跑得到的 `supervisor`/`on` 用量比值乘上次各任务 `on` 组中位数，估计完整评测总量，不超过剩余上限；否则停下请示。
- 依赖: T1–T3。

### T5 完整评测（主机）

- 文件: 输出在主机 WP `tmp/eval/supervisor/full/`（不入库）。
- 动作: 3 个任务（`multi-module-qa`、`multi-survey-fix-glob`、`multi-survey-model-type`）× 2 组 × `--repeat 3` = 18 次，一次运行器调用跑完，`--budget-tokens` 设为 70M 减去预跑实际用量，`--run-budget-tokens 6000000`。运行器新增 `--order interleave`（T3 一并实现）：按“轮次 → 任务 → 组”交错执行，中途被上限停止时两组数据仍对称。
  - 命令（目录 `inhere-tools/suga`，主机）：`go run ./scripts/eval --bin <构建的 suga> --driver acp --config-from %USERPROFILE%\.suga --timeout 25m --task 'multi-*' --variant scripts/eval/variants/supervisor-eval/on --variant scripts/eval/variants/supervisor-eval/supervisor --repeat 3 --order interleave --budget-tokens <余额> --run-budget-tokens 6000000 --out <WP>/tmp/eval/supervisor/full`（`--task` 是名称 glob，`multi-*` 恰好匹配这 3 个任务）。
- 验证: 运行器结束时打印的累计用量；每个任务 `compare <on> <supervisor>`。
- 完成标准: 18 次运行完成，或被上限停止（停止时我汇报，不续跑）。
- 依赖: T4。

### T6 报告

- 文件: `docs/research/<完成日期>-supervisor-eval-report.md`。
- 动作: 按上次报告的结构写：设置、指标、各任务两组的通过次数、指标中位数与范围、复查数、子会话派发与用量、结论分级与建议；结论按下面判据（以 `on` 为基线）：
  - 明确有益：`supervisor` 后续回合父提示量中位数比 `on` 低 ≥30%，总提示量中位数不高于 `on` 的 1.2 倍，通过次数不少于 `on`，三次范围不与 `on` 重叠。
  - 倾向有益：中位数条件满足但范围重叠。
  - 倾向有害：后续回合父提示量中位数不低于 `on`，或总提示量中位数高于 `on` 的 1.2 倍，或通过次数少于 `on`。
  - 其余为无明显差异。
  - 三条中位数条件（降幅 ≥30%、总提示量 ≤1.2 倍、通过次数不少于 `on`）同时满足才算“有益”档；“范围不重叠”指 `max(supervisor) < min(on)`（后续回合父提示量），与上次报告的计算一致。
  - 被上限停止的运行算未通过，用量按停止时计入中位数，并在表中标注。
  - 另在上次报告末尾加一节“后续”，链接本报告。
- 验证: 报告中每个数字可由文末命令从 `tmp/eval/supervisor/full/` 重新生成。
- 完成标准: 报告本地提交；`suga-vsim` 关闭；新发现的问题各开 issue。
- 依赖: T5。

## 回滚与恢复

- 代码改动只在 `scripts/eval`，revert 对应提交即可。
- 评测中断：已完成运行的结果 JSON 保留，可用 `compare` 读取；续跑需要用户重新授权剩余用量。

## 人工 Gate

1. 本计划批准（同时授权 T1–T6 与上述用量上限）。
2. 用量超出任一上限、预跑单次用量估计超出剩余上限：停下请示。
3. 推送不在本计划授权内。

## 可追溯性

| 目标/决定 | 任务 | 验证 |
|---|---|---|
| 评测走 ACP（用户 2026-12-10） | T1 | fake 两轮任务测试、T4 预跑 |
| 以 supervisor 定义运行 | T2 | 组目录测试、T4 核对 worker 派发 |
| 不再超出批准用量 | T3 | Budget 测试、T5 累计用量 |
| 回答监督者流程是否有效 | T4–T6 | 报告判据与复现命令 |

## 完成 Gate 与剩余工作

- 完成：T1–T6 完成标准满足、报告提交、`suga-vsim` 关闭。
- 剩余（不在本计划）：`off` 与便宜子模型组复跑、模型价格配置（`suga-glut`）、子 agent 预算（`suga-bzjn`）。
