<!-- template_id: design; template_version: 1.2.0 -->
# 判断模型接入（suga-nsht） 设计

> 状态：Draft 0.3 / 待人工计划批准

## 修订记录

| 版本 | 日期 | 作者 | 摘要 |
|---|---|---|---|
| 0.1 | 2026-12-04 | Claude | 初稿：沿用 `models.judge` 加 `type: systemone` 选择判断模型 |
| 0.2 | 2026-12-04 | Claude | 用户指出回退与需要文本的场景仍要对话小模型：新增 `models.decision`，`models.judge` 保持原义 |
| 0.3 | 2026-12-04 | Claude | 用户确认阈值初值与评测通过后改主机配置；按 design 模板重排 |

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

## 已确认事实与规范

- 2026-12-04 在主机上实测同一道题（`tmp/judge-probe/probe.ps1`）：

  | 接口 / 模型 | 耗时 | 结果 |
  |---|---|---|
  | opencode-go `gemini-decision-1` | 0.6–1.0s | 与 flash 判定一致；输入 228 token，没有输出 token |
  | command-code `typesafe/jev-1.14.0` | 1.0–1.8s | 与 flash 判定一致；不在 `/models` 列表里 |
  | command-code `deepseek-v4.1-flash`，对话接口，思考 `low` | 1.9–2.4s | 推理消耗 60–100 token |

- opencode-go 上的 `jev-1.14` 本地区不可用（403），`gpt-6-luna-decision` 上游不可用。opencode-go 的 System One 根地址与对话接口不同（`https://opencode.ai/inference/go/systemone/v1`）；command-code 与对话接口共用 `/provider/v1`。
- 现有选型：`models.judge` → `models.compact` → 主模型，思考档位为 `models.judge_thinking`，默认 `low`（`internal/wiring/runtime_build.go` 的 `judgeModelSpec`）。`models.judge` 只被这两个判断器使用，且是受保护键（`internal/config/settings_registry.go`）。
- 判断器现有超时：stall 20s，origin 45s；判定事件已记录 `in_tokens`、`out_tokens`、`ms`。
- 现有评测集：`scripts/eval/stalljudge/cases.json`（34 例），以及 `scripts/eval/originjudge`。验收线沿用 `docs/design/2026-11-30-stall-judge-design.md` 的“验证与评测”一节。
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

- `pkg/agentcore/llm/systemone`（新包）：`Decide(ctx, Request) (Response, error)`。
  - 请求：`model`、`state`（对象）、`questions`（问题 id 到问题）。
  - 响应：`answers`，每项含 `type`、`choice` 或 `noul`、`probabilities`、`confidence`；另有 `usage`。
  - 遇到 `refusal` 或未知 answer 类型时返回错误。
  - 复用 llm 层的 HTTP 客户端、代理、脱敏与错误分类；遇到 401、403、429、5xx 不重试。
  - 不依赖 `internal/*`。
- `internal/config`：
  - 模型级与 provider 级 `type` 增加 `systemone`；请求发到 `<base_url>/systemone`，`api_key`、`headers`、代理沿用 provider 设置。
  - 新键 `models.decision` 是受保护键。
  - 校验：`systemone` 模型只能用于 `models.decision`。用作主模型、`fallback_models`、`models.compact|idle|handoff|judge`、`agents.model`，或被 `agent` 工具的 `model` 参数选中时报错；`models.decision` 指向非 `systemone` 模型时也报错。
- `internal/judgecall`：新增 `Decide`，与现有 `Call` 并列；问题由各判断器自己构造。
- `internal/stalljudge`、`internal/originjudge`：新增问题构造、概率到判定的映射、回退逻辑。
- `internal/wiring/runtime_build.go`：按选型构造判断模型客户端和回退的对话 provider，只做装配（GR108）。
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

映射：

- stalljudge 的选项为 `continue|done|wait`，每项描述沿用现有提示词中的定义。
  - `continue` 的概率不低于 `τ_continue`（初值 0.7）时判 `continue`。
  - 否则，最大概率是 `wait` 时判 `wait`。
  - 其余判 `done`，对应现有“拿不准就 done”。
- originjudge 的选项为 `allow|deny|ask`。
  - `allow` 的概率不低于 `τ_allow`（初值 0.8）时判 `allow`。
  - 否则，`deny` 的概率不低于 `τ_deny`（初值 0.6）时判 `deny`。
  - 其余判 `ask`，对应现有“拿不准就 ask”。
- 阈值是代码常量，由评测确定，暂不开配置。
- `Verdict.Reason` 由宿主生成，形如 `判断模型 continue（p=0.93）`。界面、trace 与 `:go` 停止行照常显示它。

回退：System One 出错、超时（沿用判断器原有超时）或返回无法识别的结果时，本次改用对话判断，选型为 `models.judge` → `models.compact` → 主模型。回退的超时另行计算。未设 `models.decision` 时，行为与现在完全一致。

## 安全、数据、运维与回滚

- 安全：
  - origin judge 的保守方向不变：拿不准判 `ask`，判 `allow` 需要较高的概率。
  - 判断模型失败时回到现有对话判断，不会因失败而放行。
  - `models.decision` 是受保护键，改动需要人确认。
  - 材料沿用现有的脱敏与截断。
- 数据：不迁移持久数据。trace 的判断事件新增以下字段，旧版本读取时忽略：
  - `api`：取值 `systemone` 或 `chat`；
  - `p_<选项>`：各选项的概率，保留三位小数；
  - `fallback`：回退时记录原因。
- 运维：判断模型的用量写进事件 attrs，不计入会话预算，与现在相同。
- 回滚：删掉 `models.decision` 即回到现状；也可以退回上一版本。

## 决策

- 新增 `models.decision`，`models.judge` 保持对话小模型的含义（用户 2026-12-04 确认，见修订 0.2）。
- 两个判断器都用一道 `choice` 题，不用 `noul`：origin 需要区分 `deny` 与 `ask`，stall 需要区分 `done` 与 `wait`。
- 阈值初值为 stall `τ_continue`=0.7，origin `τ_allow`=0.8、`τ_deny`=0.6。先按此评测，再按结果调整（用户 2026-12-04 确认）。
- 评测与验收：
  - 每个模型每例跑 3 次，报告：与预期标签的一致率；停下类判 `continue` 的召回率；完成类、等人类误判为 `continue` 的例数；耗时的中位数与 P90；各选项的概率分布。
  - 验收线与 stall judge 设计相同：停下类每例 3 次里至少 2 次判 `continue`；完成类与等人类的误判不超过 1 例；origin 用例不低于现有对话判断；中位耗时低于对话判断。
  - 真实模型用 command-code `jev-1.14.0` 与 opencode-go `gemini-decision-1` 各跑一轮；Windows 主机经 gofer exec job 运行。
  - 评测器新增 `--judge-model`，报告放在 `docs/review/2026-12-xx-decision-judge/`。
  - 达不到验收线时不切换，只保留可选配置，并在报告里写明原因。
- 评测通过后，在用户主机的 `~/.suga/config.yaml` 加上 `models.decision: command-code/typesafe/jev-1.14.0`（用户 2026-12-04 同意）。
- 测试：
  - systemone 客户端用 httptest 覆盖请求形状、各类 answer 的解析、`refusal` 与未知类型报错、HTTP 错误分类。
  - 配置校验覆盖上文所列的报错情况。
  - 判断器覆盖：概率处在阈值两侧时的映射；生成的理由；回退到对话判断；trace 的新增字段。

## 待确认事项

无。

## 结论与人工计划 Gate

设计的核心选择都已确认。下一步是一轮合并轴评审，之后写实施计划；计划经人工批准后才实施。
