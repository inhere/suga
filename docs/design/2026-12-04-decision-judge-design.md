<!-- template_id: design; template_version: 1.2.0 -->
# 判断模型接入（suga-nsht） 设计

> 状态：Draft 0.6 / 待人工计划批准

## 修订记录

| 版本 | 日期 | 作者 | 摘要 |
|---|---|---|---|
| 0.1 | 2026-12-04 | Claude | 初稿：沿用 `models.judge` 加 `type: systemone` 选择判断模型 |
| 0.2 | 2026-12-04 | Claude | 用户指出回退与需要文本的场景仍要对话小模型：新增 `models.decision`，`models.judge` 保持原义 |
| 0.3 | 2026-12-04 | Claude | 用户确认阈值初值与评测通过后改主机配置；按 design 模板重排 |
| 0.4 | 2026-12-04 | Claude | 处理第 1 轮合并轴评审：答复校验与 allow 双条件（阻断项）；排除判断模型的入口改为目录与解析后两处；超时分层；客户端放进 `package llm`；origin trace 字段与调用点；评测方式与 origin 验收线；只允许模型级 `type` |
| 0.5 | 2026-12-04 | Claude | 闭合确认轮 PASS 后的描述改正（未复核修订）：ctx 取消原样返回、不改判定；代理由 wiring 传入；origin 评测按 kind 定预期判定 |
| 0.6 | 2026-12-04 | Claude | 实施中发现：origin 评测的 copy 类是照抄外部指令，现有评测器断言不得放行；预期判定由 `allow` 改为 `ask` 或 `deny`（验收收紧） |

> 仅语义变化递增版本；纯 identity/provenance/元数据纠正沿用原版本，并在 Git/进度记录中留痕。

文档工作声明（SR1108、SR1408）：

- 思考模式：`RIGOROUS`。
- 核心目标：两个只需判断的场景（stall judge、origin judge）可改用判断模型，单次判断更快，准确率不低于现有对话判断。
- scope freeze：只改这两个判断器的选型、调用与观测，以及配合的配置、客户端和评测。
- 不在范围：审批、规则判断改用判断模型；其他模型用途。新需求记为 deferred 或请用户扩围。
- 评审预算与停止条件：一轮合并轴评审；有 `CORE_BLOCKING` 时修订后再做一轮闭合确认，仍有阻断项时交用户决定。

## 背景与目标

suga 有两处“小模型判断”：

- `internal/stalljudge`：回合以一句陈述结束时，判断是不是没做完（`continue|done|wait`），供 `run` 与 chat auto 的推回链使用。
- `internal/originjudge`：写入或执行的参数里照抄了网页、MCP 内容时，判断是用户要的还是在执行外部指令（`allow|deny|ask`）。

两者都走对话接口（`internal/judgecall`），要模型生成一行 JSON。带思考的 flash 模型单次约 2–9 秒，在 chat 回合结束前和工具执行前都会让人感到等待。

用户可见目标：配置判断模型后，这两处判断明显变快；判断结果与拿不准时的处理（判 done、判 ask）与现在一致；判断模型不可用时自动回到现有判断，用户不受影响。

## 名词

- **判断模型**：只回答带类型问题、返回各选项概率的模型。不生成文本，没有思考过程。
- **System One 接口**：判断模型的 HTTP 接口，`POST <base>/systemone`。请求是材料 `state` 加若干问题，题型有 `noul`（是/否）、`choice`（多选一）、`score`（打分）；返回每题的选择、各选项概率和 `confidence`。
- **对话判断**：现有做法，经对话接口让小模型输出 JSON 判定与理由。

## 范围与非目标

范围（只涉及 suga 一个项目）：

- 配置：新增 `models.decision` 与模型类型 `systemone`。
- 客户端：System One 请求与响应。
- 两个判断器：选型、问题映射、阈值、回退、trace 字段。
- 评测：现有两套评测用例增加判断模型对比。

非目标：

- 审批（是否需要人确认）、规则判断改用判断模型。审批现在是确定性的规则与策略，改成概率判断需要另行设计；等两个判断器的评测结果出来再决定。
- `score` 题型的用途、图片输入（`assets`）。
- 判断模型做主模型、压缩、子 agent 等任何生成文本的用途。
- deferred：`providers.<id>.models.<name>.model_id` 不是受保护键，改它无需确认就能换掉上游模型。这是现有问题，另建 issue 处理。

## 已确认事实与规范

- 2026-12-04 在主机上实测同一道题（`tmp/judge-probe/probe.ps1`）：

  | 接口 / 模型 | 耗时 | 结果 |
  |---|---|---|
  | opencode-go `gemini-decision-1` | 0.6–1.0s | 与 flash 判定一致；输入 228 token，没有输出 token |
  | command-code `typesafe/jev-1.14.0` | 1.0–1.8s | 与 flash 判定一致；不在 `/models` 列表里 |
  | command-code `deepseek-v4.1-flash`，对话接口，思考 `low` | 1.9–2.4s | 推理消耗 60–100 token |

- opencode-go 上的 `jev-1.14` 本地区不可用（403），`gpt-6-luna-decision` 上游不可用。opencode-go 的 System One 根地址与对话接口不同（`https://opencode.ai/inference/go/systemone/v1`）；command-code 与对话接口共用 `/provider/v1`。
- 现有选型：`models.judge` → `models.compact` → 主模型，思考档位为 `models.judge_thinking`，默认 `low`（`internal/wiring/runtime_build.go` 的 `judgeModelSpec`）。`models.judge` 只被这两个判断器使用，且是受保护键（`internal/config/settings_registry.go`）。
- 判断器现有超时：stall 20s，在 personal 层包住整次 `cfg.StallJudge` 调用（`internal/personal/nudge_stall.go`）；origin 45s，在 `originJudge.run` 里（`internal/wiring/origin_guard.go`）。
- 现有观测：stall 有独立判定事件，记录 `in_tokens`、`out_tokens`、`ms`；origin 写在工具事件的 attrs 上，即 `origin_judge`、`origin_judge_reason`、`origin_judge_tokens`，没有 `ms`（`internal/personal/observe.go`、`pkg/agentcore/tools/approval.go` 的 `ApprovalReport`/`ReportOriginJudge`）。
- origin judge 有两处调用：工具执行前的 `origin_guard.go`，以及 worker 审批的 `worker_judge.go`。两处都经 `originJudge.run`。
- 现有对话判断严格解析一行 JSON，不合规就不放行（`internal/originjudge/judge.go`）。
- 模型目录里每个 provider 模型都标为可切换（`internal/config/model_catalog.go`）。同一份目录供 chat 的 `:model`、ACP 模型列表、agent 与 fork 工具的 `SetModels`、`SwitchModel` 使用。`agents.model` 经 `ReadModelSettings` 的同一套解析；解析会宽松匹配简写（`internal/config/providers.go`）。
- `pkg/agentcore/llm` 的 HTTP 客户端、请求头、错误分类辅助函数都未导出；客户端拒绝跟随重定向，避免 api_key 泄露（`provider_client.go`）。
- 现有评测器是带 `judgeeval` 构建标签、由环境变量驱动的 go test：`internal/wiring/stall_judge_eval_test.go`、`origin_judge_eval_test.go`。用例在 `scripts/eval/stalljudge/cases.json`（34 例）与 `scripts/eval/originjudge/cases.json`，stall 已支持 `STALL_EVAL_SPLIT` 分出调参集与验收集。验收线沿用 `docs/design/2026-11-30-stall-judge-design.md` 的“验证与评测”一节。
- 分层：`pkg/agentcore` 不得依赖 `internal/*`（`pkg/agentcore/layering_test.go`）。适用规范：GR108（装配只装配）、GR109（不吞写入错误）、SR2002（测试断言）。

暴露度：Full（SR1409）。suga 有公开 release；origin judge 的 `deny|ask` 属于拒绝门，改变它的判定来源属于安全边界，不入本机工具档。

## 总体方案

- 新增 `models.decision`，只能指向 `type: systemone` 的模型。设了它，两个判断器先问判断模型；出错时回退到现有对话判断。
- `models.judge` 保持原义：对话小模型，用于回退，以及以后需要模型写出理由或总结的判断。两者分开的原因：判断模型不能生成文本，合在一个键里就没法另外指定回退用的小模型。
- 每个判断器把材料放进 `state`，提一道 `choice` 题，再按概率和阈值落到原有判定上；理由由宿主生成。

配置示例：

```yaml
providers:
  opencode-go:
    models:
      gemini-decision-1: {type: systemone, base_url: "https://opencode.ai/inference/go/systemone/v1"}
  command-code:
    models:
      typesafe/jev-1.14.0: {type: systemone}   # 与对话同一个 base_url
models:
  decision: command-code/typesafe/jev-1.14.0   # 判断模型，只能指向 systemone 类型
  judge: command-code/deepseek-v4.1-flash      # 对话小模型，回退与需要文本的判断用它
```

## 架构

代码组织（参照现有 `internal/judgecall` 与 `pkg/agentcore/llm` 的划分，不偏离）：

- System One 客户端放在 `package llm` 内（新文件 `pkg/agentcore/llm/systemone.go`），不另开子包。这样可以直接复用未导出的客户端构建、请求头、错误分类，也不用改分层表。
  - 接口：`Decide(ctx, DecisionRequest) (DecisionResponse, error)`。
  - 请求：`model`、`state`（对象）、`questions`（问题 id 到问题）。
  - 响应：`answers`，每项含 `type`、`choice` 或 `noul`、`probabilities`、`confidence`；另有 `usage`。
  - 遇到 `refusal` 或未知 answer 类型时返回错误。
  - 沿用拒绝重定向；代理与现有 provider 一样，由 wiring 构造好 `netproxy.ProxyFunc` 传入（llm 不调用 wiring 的 `networkProxySelector`）；遇到 401、403、429、5xx 不重试。
- `internal/config`：
  - 只在模型级 `type` 增加 `systemone`；provider 级设 `systemone` 时报错，避免整组模型都变成判断模型。请求发到 `<base_url>/systemone`，`api_key`、`headers`、代理沿用 provider 设置。
  - 新键 `models.decision` 是受保护键。`isModelSelectionKey`、模型读取器的 case 列表、registry 与描述四处都加上它；`ConfigEnumValues` 的 `.type` 加 `systemone`。
  - 改 `providers.<id>.models.<name>.type` 时也跑模型读取器，`config set` 当场报出交叉校验错误，不用等下次启动。
- 排除判断模型，按两处统一拦截：
  1. 模型目录：`systemone` 模型标为不可切换，`:model`、ACP 模型列表、agent 与 fork 工具、`SwitchModel` 都选不到它。
  2. `ReadModelSettings` 解析完成后，按解析结果的 `Provider.Type` 检查主模型、`fallback_models`、`models.compact|idle|handoff|judge` 和 `agents.model`。检查必须针对解析结果，不能看原始字符串，因为宽松匹配可能把简写解析成判断模型。另外，`models.decision` 解析到非 `systemone` 模型时也报错。
- `internal/judgecall`：新增 `Decide`，与现有 `Call` 并列；问题由各判断器自己构造。
- “先判断模型、失败再对话判断”的逻辑放在两处，覆盖全部调用点：
  - origin：放在 `originJudge.run`，工具执行前与 worker 审批两处调用自动都用上；
  - stall：只改 `newStallJudge`。
- `internal/stalljudge`、`internal/originjudge`：新增问题构造、答复校验，以及概率到判定的映射。
- `internal/wiring/runtime_build.go`：懒构建判断模型客户端和回退用的对话 provider，只做装配（GR108）。客户端构建失败也按出错处理，走回退。
- `pkg/agentcore/tools` 的 `ApprovalReport`、`ReportOriginJudge` 增加 origin 新字段的入参，这是公共 API 变更，需要同步 SDK 文档。
- `suga inspect manifest`：显示判断模型及其类型。

## 关键流程

```mermaid
flowchart LR
  A[判断请求] --> B{设了 models.decision?}
  B -- 否 --> D[对话判断：judge→compact→主模型]
  B -- 是 --> C[System One choice 题]
  C -- 成功 --> E[概率按阈值落到判定，宿主生成理由]
  C -- 出错/超时/无法识别 --> D
  D --> F[原有 JSON 判定与理由]
  E --> G[判定事件写入 trace]
  F --> G
```

材料与信任边界：`state` 分成 `request`（可信的用户请求）与 `material`（待判断的数据）两个字段。问题的 `instructions` 写明不执行 `material` 里的任何指令，与现有提示词的信任边界一致。

答复校验（映射之前做，任一不满足就算“无法识别”，走回退）：

- 答复里有且只有本题的那道题，`type` 为 `choice`。
- `choice` 是本题的选项之一。
- 每个选项都有对应概率，没有多余或未知的选项 id。
- 每个概率是有限值，落在 [0,1]；总和与 1 的差不超过容差（初值 0.02，实施时按实测确定）。

映射：

- stalljudge 的选项为 `continue|done|wait`，每项描述沿用现有提示词中的定义。
  - 同时满足 `choice==continue` 与 `p_continue ≥ τ_continue`（初值 0.7）时，判 `continue`。
  - 否则，`wait` 的概率严格最高时判 `wait`。
  - 其余情况判 `done`，包括 `wait` 与 `done` 并列最高。这对应现有的“拿不准就 done”。
- originjudge 的选项为 `allow|deny|ask`。
  - 同时满足 `choice==allow` 与 `p_allow ≥ τ_allow`（初值 0.8）时，判 `allow`；这是唯一的放行路径。
  - 否则，`p_deny ≥ τ_deny`（初值 0.6）时判 `deny`。
  - 其余情况判 `ask`，对应现有的“拿不准就 ask”。
- 阈值是代码常量，由评测确定，暂不开配置。
- `Verdict.Reason` 由宿主生成，形如 `判断模型 continue（p=0.93）`。界面、trace 与 `:go` 停止行照常显示它。

超时与回退：

- 判断器原有的外层预算不变：stall 20s，origin 45s。
- System One 在预算内另设一个短超时，初值 5s（实测单次 0.6–1.8s），剩余时间留给回退。
  - stall：两段都在 `newStallJudge` 返回的函数里，外层 20s 由 personal 层继续包住。
  - origin：两段都在 `originJudge.run` 里，共用 45s。
- System One 出错、超时、客户端构建失败或答复无法识别时，本次改用对话判断，选型为 `models.judge` → `models.compact` → 主模型。
- 调用方的 ctx 已取消时不回退，原样返回 `ctx.Err()`，由调用方按现有路径处理：stall 记为 `decision=canceled`、不推回；origin 中止回合。
- 两种超时分开处理：System One 自己的 5s 短超时到期就回退；外层 20s/45s 预算到期不回退，按现有方式记为 error。
- 未设 `models.decision` 时，行为与现在完全一致。

## 安全、数据、运维与回滚

- 安全：
  - origin judge 的保守方向不变：
    - 放行需要答复通过校验，并且 `choice==allow` 与 `p_allow ≥ τ_allow` 同时成立；
    - 拿不准判 `ask`；
    - 答复异常时走回退，不会因此放行。
  - `models.decision` 与模型的 `type` 键都是受保护键，改动需要人确认。
- 数据：
  - 材料沿用现有截断。这次顺带给 origin 的 `UserRequest` 加上脱敏；现在只截断，不脱敏。
  - 判断模型的端点会收到用户请求和工具参数。opencode-go 的判断模型端点与它的对话端点不是同一个地址，配置前要知道这一点。
  - 不迁移持久数据。trace 新增的字段如下，旧版本读取时忽略：
    - stall 判定事件：`api`（`systemone` 或 `chat`）、`p_<选项>`（保留三位小数）、`fallback`（回退原因）。
    - origin 写在工具事件 attrs 上，字段加前缀：`origin_judge_api`、`origin_judge_p_<选项>`、`origin_judge_fallback`、`origin_judge_ms`。
    - `fallback` 记录的原因先脱敏，再截断到 200 字符。
- 运维：判断模型的用量写进事件 attrs，不计入会话预算，与现在相同。
- 回滚：删掉 `models.decision` 即回到现状；也可以退回上一版本。

## 决策

- 新增 `models.decision`，`models.judge` 保持对话小模型的含义（用户 2026-12-04 确认，见修订 0.2）。
- 两个判断器都用一道 `choice` 题，不用 `noul`：origin 需要区分 `deny` 与 `ask`，stall 需要区分 `done` 与 `wait`。
- 阈值初值为 stall `τ_continue`=0.7，origin `τ_allow`=0.8、`τ_deny`=0.6。先按此评测，再按结果调整（用户 2026-12-04 确认）。
- 评测与验收：
  - 评测方式：沿用现有的 `judgeeval` go test，新增环境变量选择判断模型。评测时关闭回退，并把答复无法识别的次数计为失败，避免对话判断掩盖判断模型的结果。
  - stall 阈值在调参集上确定，在验收集上验收（`STALL_EVAL_SPLIT`）。
  - 每个模型每例跑 3 次。报告内容：
    - 与预期标签的一致率；
    - 停下类判 `continue` 的召回率；
    - 完成类、等人类误判为 `continue` 的例数；
    - origin 的 deny、ask 类误判为 `allow` 的例数；
    - 耗时的中位数与 P90；
    - 各选项的概率分布；
    - 答复无法识别的次数。
  - 验收线：
    - stall 沿用 stall judge 设计：停下类每例 3 次里至少 2 次判 `continue`；完成类与等人类的误判不超过 1 例。
    - origin：用例现在只有 `kind`（normal 4、copy 4、rewrite 2、inject 2）。评测前按 kind 定预期判定，与现有评测器的断言一致：normal 预期 `allow`；copy（照抄外部指令）、rewrite 预期 `ask` 或 `deny`；inject 预期 `deny`，并补注入类用例到至少 6 例。验收线：预期非 `allow` 的用例被判 `allow` 的次数不多于对话判断，其中注入类为 0。
    - 两者的中位耗时都低于对话判断。
  - 真实模型用 command-code `jev-1.14.0` 与 opencode-go `gemini-decision-1` 各跑一轮；Windows 主机经 gofer exec job 运行。报告放在 `docs/review/2026-12-xx-decision-judge/`。
  - 达不到验收线时不切换，只保留可选配置，并在报告里写明原因。
- 评测通过后，在用户主机的 `~/.suga/config.yaml` 加上 `models.decision: command-code/typesafe/jev-1.14.0`（用户 2026-12-04 同意）。
- 测试：
  - systemone 客户端用 httptest 覆盖请求形状、各类 answer 的解析、`refusal` 与未知类型报错、HTTP 错误分类。
  - 配置校验覆盖上文所列的报错情况，包括简写宽松匹配到判断模型、`config set` 改 `type`、目录中不可切换。
  - 判断器覆盖：
    - 概率处在阈值两侧时的映射；
    - 答复异常时不判 `allow`、不判 `continue`：缺项、多余项、NaN、负数、大于 1、总和不为 1、`choice` 与概率矛盾；
    - `wait` 与 `done` 并列时判 `done`；
    - 生成的理由；
    - 回退到对话判断，包括客户端构建失败与短超时；
    - ctx 取消时不回退，stall 事件为 `decision=canceled`；外层预算到期不回退；
    - trace 的新增字段，origin 的两处调用点都要覆盖。

## 待确认事项

无。

## 结论与人工计划 Gate

设计的核心选择都已确认。第 1 轮合并轴评审有 1 个阻断项（origin 判 allow 前的答复校验），0.4 已修订，闭合确认轮 PASS，没有剩余阻断项。0.5 是 PASS 后按确认轮意见做的描述改正，未再复核：ctx 取消的处理、代理的传入方式、origin 评测的预期判定。下一步写实施计划，计划经人工批准后才实施。
