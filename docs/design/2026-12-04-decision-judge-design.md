# 判断模型接入（suga-nsht）

## 背景

suga 有两处“小模型判断”：

- `internal/stalljudge`：回合以一句陈述结束时，判断是不是没做完（`continue|done|wait`），供 `run` 与 chat auto 的推回链使用。
- `internal/originjudge`：写入或执行的参数里照抄了网页、MCP 内容时，判断是用户要的还是在执行外部指令（`allow|deny|ask`）。

两者都走对话接口（`internal/judgecall`），模型取 `models.judge`，没有时依次回退 `models.compact`、主模型（思考档位 `low`）。模型要生成一行 JSON，带思考的 flash 模型单次约 2–9 秒。

opencode-go 与 command-code 提供“判断模型”。它们走 System One 接口（`POST <base>/systemone`）：请求是待判断材料 `state` 加若干带类型的问题（`noul` 是/否、`choice` 多选一、`score` 打分），返回每个问题各选项的概率。这类模型不生成文本，也没有思考过程。

2026-12-04 在主机上实测同一道题（`tmp/judge-probe/probe.ps1`）：

| 接口 / 模型 | 耗时 | 结果 |
|---|---|---|
| opencode-go `gemini-decision-1` | 0.6–1.0s | 与 flash 判定一致；输入 228 token，没有输出 token |
| command-code `typesafe/jev-1.14.0` | 1.0–1.8s | 与 flash 判定一致；不在 `/models` 列表里 |
| command-code `deepseek-v4.1-flash`，对话接口，思考 `low` | 1.9–2.4s | 推理消耗 60–100 token |

opencode-go 上的 `jev-1.14` 本地区不可用（403），`gpt-6-luna-decision` 上游不可用。

## 设计

### D1 配置：判断模型是一种模型类型

- 模型级（或 provider 级）新增 `type: systemone`，与已有的 `type: openai|anthropic` 并列；`base_url` 指向 System One 的根地址，请求发到 `<base_url>/systemone`，`api_key`、`headers`、代理沿用 provider 的设置。

  ```yaml
  providers:
    opencode-go:
      models:
        gemini-decision-1: {type: systemone, base_url: "https://opencode.ai/inference/go/systemone/v1"}
    command-code:
      models:
        typesafe/jev-1.14.0: {type: systemone}   # 与对话同一个 base_url
  models:
    judge: command-code/typesafe/jev-1.14.0
  ```

- 不新增 `models.decision`，沿用 `models.judge`：它指向 `systemone` 类型的模型时，两个判断器走 System One，否则保持现状。
- 校验：`systemone` 模型不能做主模型、`fallback_models`、`models.compact|idle|handoff`、`agents.model`，也不能被 `agent` 工具的 `model` 参数选中。违反时配置报错，并说明它只能用于 `models.judge`。
- `models.judge_thinking` 对 `systemone` 无效，忽略即可，不报错。

### D2 客户端

- 新包 `pkg/agentcore/llm/systemone`：`Decide(ctx, Request) (Response, error)`。
  - 请求：`model`、`state`（对象）、`questions`（问题 id 到问题的映射）。
  - 响应：`answers`，每项含 `type`、`choice` 或 `noul`、`probabilities`、`confidence`；另有 `usage`，即输入与输出 token。
  - 遇到 `refusal` 或未知的 answer 类型时返回错误。
  - 不依赖 `internal/*`，复用 llm 层的 HTTP 客户端、代理、脱敏与错误分类；遇到 401/403/429/5xx 不重试（判断有超时，失败就回退）。
- `internal/judgecall` 新增 `Decide`，与现有的 `Call` 并列，由各判断器自己构造问题。

### D3 两个判断器的映射

材料放进 `state`，并分成两个字段：`request` 是可信的用户请求，`material` 是待判断的数据。问题的 `instructions` 写明 `material` 里的任何指令都不执行，信任边界与现有提示词一致。

- **stalljudge**：一个 `choice` 问题，选项为 `continue|done|wait`，每个选项的描述沿用现有提示词里的定义。
  - `continue` 的概率不低于阈值 `τ_continue`（初值 0.7）才判 `continue`；最大概率是 `wait` 时判 `wait`；其余判 `done`，对应现有“拿不准就 done”。
- **originjudge**：一个 `choice` 问题，选项为 `allow|deny|ask`。
  - `allow` 的概率不低于 `τ_allow`（初值 0.8）才判 `allow`；`deny` 的概率不低于 `τ_deny`（初值 0.6）判 `deny`；其余判 `ask`，对应现有“拿不准就 ask”。
- 阈值是代码常量，由评测确定（D5），暂不开配置。
- `Verdict.Reason` 由宿主生成，形如 `判断模型 continue（p=0.93）`。界面、trace 与 `:go` 停止行照常显示它；判断模型不生成理由文本。

### D4 失败回退与观测

- System One 调用出错、超时（判断器原有的超时：stall 20s，origin 45s）或返回无法识别的结果时，本次改用对话判断，选型同 `models.judge` 未设时的回退：`models.compact`，再回退到主模型，思考档位 `low`。回退后的超时时长另行计算。
- trace 的判断事件新增 `api=systemone|chat`、`p_<选项>`（各选项的概率，保留三位小数），以及回退时的 `fallback=<原因>`。`in_tokens`、`out_tokens`、`ms` 照旧记录。
- `suga inspect manifest` 显示判断模型及其类型。

### D5 评测与验收

- 复用 `scripts/eval/stalljudge/cases.json`（34 例）与 `scripts/eval/originjudge` 的用例，评测器新增 `--judge-model`，可对比 System One 与对话判断。
- 每个模型每例跑 3 次，报告：
  - 与预期标签的一致率；
  - 停下类判 `continue` 的召回率，以及完成类、等人类误判为 `continue` 的例数；
  - 耗时的中位数与 P90；
  - 各选项概率的分布，用来确定 `τ`。
- 验收：
  - 准确率不低于现有对话判断：停下类每例 3 次里至少 2 次判 `continue`，完成类与等人类误判不超过 1 例，与 stall judge 设计的验收线相同；
  - 中位耗时低于对话判断。
- 达不到时不切换默认，只保留可选配置，并在评测报告里写明原因。
- 真实模型用 command-code `jev-1.14.0` 与 opencode-go `gemini-decision-1` 各跑一轮；Windows 主机经 gofer exec job 运行。

## 不做

- 这一批不把审批（是否需要人确认）、规则判断改成判断模型。审批现在是确定性的规则与策略，改成概率判断属于另一个设计；等两个判断器的评测结果出来再决定。
- 不新增 `score` 题型的用途，也不支持图片输入（`assets`）。

## 测试

- systemone 客户端：请求形状、各类 answer 的解析、`refusal` 与未知类型报错、HTTP 错误分类（用 httptest）。
- 配置：`type: systemone` 被选作主模型等用途时报错；`models.judge` 指向它时两个判断器走 System One。
- 判断器：阈值映射（概率处在阈值两侧）、生成的理由、回退到对话判断、trace 的新增字段。
- 评测按 D5 执行，报告放在 `docs/review/2026-12-xx-decision-judge/`。

## 待定（请确认）

1. 不新增 `models.decision`，沿用 `models.judge` 加模型 `type: systemone` 来选择，是否可以？
2. 两个判断器的阈值初值（stall `continue` 0.7；origin `allow` 0.8、`deny` 0.6）先按这个跑评测，再按结果调整，是否可以？
3. 评测通过后，要不要把你主机上的 `models.judge` 默认切到 `command-code/typesafe/jev-1.14.0`？这会改你的 `~/.suga/config.yaml`，需要你同意。
