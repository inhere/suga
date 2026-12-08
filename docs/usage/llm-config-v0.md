# LLM 配置

模型由「模型引用」和「provider 定义」两部分描述：`model: <provider>/<model>` 选择模型，`providers.<id>` 定义协议、地址与凭据。旧的 `llm` 配置段已移除。

## 配置结构

```yaml
model: deepseek/deepseek-chat

providers:
  deepseek:                      # 内置预设，只需覆盖想改的字段
    api_key: "${DEEPSEEK_API_KEY}"
  bailian:                       # 自定义 provider 必须写 type
    type: openai                 # openai | anthropic
    base_url: "${BAILIAN_BASE_URL}"
    api_key: "${BAILIAN_API_KEY}"
    headers:
      x-extra: "value"
    models:
      glm-5:
        context_window: 128000
        max_output_tokens: 64000

compact_model: bailian/glm-4-flash
fallback_models:
  - anthropic/claude-sonnet-4-6
```

## 字段

- `model`：主模型，`<provider>/<model>`。
- `providers.<id>.type`：协议，`openai`（`/chat/completions`）、`openai-responses`（OpenAI Responses API，`/responses`）或 `anthropic`（`/v1/messages`）。内置预设可省略；自定义 provider 必填。也可写在单个模型上（见下）。
- `openai-responses`：每次发送完整历史（`store: false`，不用 `previous_response_id`），系统提示放在 `instructions`；思考档位作为 `reasoning.effort`（`off` 发送 `none`），推理项随工具调用保存并在之后的请求里原样回传；会话 id 作为 `prompt_cache_key`。
- `providers.<id>.compat`：网关适配名列表（可选）。适配按 base_url 域名与模型 id 自动匹配：`openai`（api.openai.com）、`commandcode`（api.commandcode.ai：推理摘要与加密推理、不发 tool_choice、输出上限 64000）、`deepseek`（模型 id 含 deepseek 或 api.deepseek.com：思考模式下每个助手回合回传推理文本、缓存命中读 `prompt_cache_hit_tokens`）；自动匹配不到时在这里写名字追加。适配实现在 `pkg/agentcore/llm/compat_*.go`，新增网关加一个文件。
- `providers.<id>.aliases`：该 provider 的别名列表（可选），可写 YAML 列表（`aliases: [cmdc, cc]`）或逗号分隔字符串（`aliases: cmdc,cc`）；去空白、去空项。之后任何模型引用都可以写 `<别名>/<model>`——`--model`、`SUGA_MODEL`、`model`、`compact_model`、`fallback_models`、`models.*`、`agents.model`、chat 的 `:model` 与 `/model`——解析结果与写正式 provider id 完全相同。别名只是引用入口：`ModelSpec.Ref()`（trace、会话 Meta、页脚、`suga models` 输出）始终是正式 id，`suga models` 也只列正式 id。别名不能与任一个 provider id（含预置 `openai`/`anthropic`/`deepseek`）同名、不能被两个 provider 共用、不能包含 `/`，否则启动时报错并写明冲突双方。`aliases` 是受保护键（新别名会让原本按「前缀不是 provider 就整串当模型 id」解析的引用改投到别的 provider）。
- `providers.<id>.base_url`、`api_key`：地址与密钥，值支持 `${VAR}`。
- `providers.<id>.headers`：附加的 HTTP 请求头，值支持 `${VAR}`。
- `providers.<id>.context_window`：该 provider 下所有模型的默认上下文窗口（如网关统一为 1M 时写一次即可）。
- `providers.<id>.models.<model>.context_window`：该模型的上下文窗口。取值顺序：模型级 > provider 级 > 按模型名推断（claude 200k、gpt-4.1 1M、gpt-5 400k、gpt-4o/deepseek 128k，未知为 128k）。
- `providers.<id>.max_output_tokens` 与 `providers.<id>.models.<model>.max_output_tokens`：模型回答的输出 token 上限，取值顺序为模型级 > provider 级；未配置时由协议决定。Anthropic/Claude 默认发送 32000，OpenAI chat/completions 与 Responses 不发送该字段而使用服务端默认。`--max-output-tokens` > `SUGA_MAX_OUTPUT_TOKENS` > 模型级 > provider 级，可覆盖本次运行。
- `providers.<id>.models.<model>.model_id`：实际发给 provider 的模型 id；不设时发送 `<model>` 本身。用它给很长的上游 id 起一个短名：引用、trace、统计、价格与上下文窗口都按短名，只有请求里用 `model_id`。用完整的上游 id 引用也会对应到这个短名。`model_id` 是受保护键（它决定判断/对话模型实际请求的模型），改动需要人确认；升级到该版本后首次启动不会为已有的 `model_id` 提示变化，之后的修改会提示。
- `providers.<id>.models.<model>.type`、`base_url`：该模型自己的协议与地址，覆盖 provider 的。同一个网关（command-code、opencode 等）常把 Claude 模型放在 Anthropic 协议的端点、其余模型放在 OpenAI 兼容端点，这时在 Claude 模型上写 `type: anthropic` 和对应的 `base_url` 即可，不必再拆一个 provider；`api_key`、`headers` 等仍沿用 provider 的。模型级 `type` 还可以写 `systemone`（判断模型，见下面「判断模型」一节）。
- `providers.<id>.thinking_style` 与 `providers.<id>.models.<model>.thinking_style`：声明思考请求形状而不按模型名推断，取值 `budget`（`thinking: {type: enabled, budget_tokens}`）、`adaptive`（`thinking: {type: adaptive}` 与 `output_config.effort`）与 `none`（不发送思考参数，即使档位已设置）。优先级：模型级 > provider 级；都不设时保持原来的模型名推断（Claude 4.5 及更早用 budget，更新的用 adaptive）。只影响 `anthropic` 类型的请求形状；`suga inspect manifest` 显示主模型生效的值。
- `providers.<id>.stream_required` 与 `providers.<id>.models.<model>.stream_required`：布尔值，声明只接受流式请求的网关；为 true 时该 provider（或该模型）的所有请求都带 `stream: true`，包括压缩摘要等内部请求（`stream_required: true` 自身隐含支持流式）。模型级显式写 `false` 可关掉 provider 级的默认；不声明时保持原来的调用路径。`suga models` 与 `suga inspect manifest` 显示生效值。
- `providers.<id>.thinking` 与 `providers.<id>.models.<model>.thinking`：思考档位，取值 `off`、`minimal`、`low`、`medium`、`high`、`xhigh`、`max`、`auto`（与 omp 相同）。优先级：命令行 `--thinking`（只作用于主模型）> 模型级 > provider 级；都不设或 `auto` 时不发送，用 provider 的默认。`openai` 类型作为请求字段 `reasoning_effort` 原样发送，各 provider 支持的取值不同（如 command-code 为 `off|low|medium|high|xhigh|max`，OpenAI 为 `none|minimal|low|medium|high`），不支持的取值由 provider 报错。`anthropic` 类型走 extended thinking：Claude 4.6 及以后的模型发送 `thinking: {type: adaptive, display: summarized}` 与 `output_config.effort`（`minimal` 按 `low`），4.5 及更早的模型发送 `thinking: {type: enabled, budget_tokens}`（minimal 1024 … max 31000）并带 interleaved-thinking beta 头；设置档位且请求未指定时 `max_tokens` 为 32000；`off`、`auto` 与不设都不发送思考参数（部分新模型默认就会思考，也不接受关闭）。带签名的 thinking 块随工具调用保存，并在之后的请求里原样回传。签名绑定请求前缀，所以主模型为 `anthropic` 类型时不做历史折叠（`context.fold_every` 不生效）。`suga inspect manifest` 显示主模型生效的档位。
- 简单匹配：provider 写了 `models` 而引用的模型不在其中（既不是某个键，也不是某个 `model_id`）时，按名字的一部分查找已配置的模型（不区分大小写，查键与 `model_id`；写了 `provider/` 前缀只查该 provider，否则查所有列了模型的 provider；有完全相同的只取它）。唯一匹配就用它，如 `--model haiku` 选中 `command-code/claude-haiku-5-5`；多个匹配时报错并列出候选；没有匹配时在 stderr 警告一次并照原样发送，多半是模型名写错。没有 `models` 的 provider 不做匹配也不检查。未配置 `model` 时，裸名同样按此在所有 provider 中查找。`model`、`--model`、`SUGA_MODEL`、`compact_model`、`fallback_models` 都适用。
- `compact_model`：自动压缩与 `:compact` 使用的模型，引用规则同 `model`；裸模型名使用主模型的 provider；不设则用当前回合的模型。
- `fallback_models`：主模型失败后按顺序尝试的模型列表，引用规则同 `compact_model`。只在另一模型还有机会时换（瞬时故障，或 401/403/404 这类点名本 provider 的拒绝），见 `retry` 一段。
- `retry`：模型请求遇到临时故障时的重试，对所有 provider 生效。临时故障指网络错误、HTTP 408/429/5xx，以及读响应流时连接断开。`providers.<id>.retry` 可按 provider 覆盖全局 retry 的字段；`max_attempts` 是一次请求的总次数，含第一次，默认 6，设为 1 即关闭重试。等待从 `base_delay`（默认 1s）起每次翻倍，最多到 `max_delay`（默认 60s），带 ±20% 抖动。服务端给了 `Retry-After` 时按它等，同样不超过 `max_delay`。等待档位由同一 provider 的请求共用，连续 `reset_after`（默认 10m）没有失败就回到 `base_delay`。这样故障持续时退避逐渐拉长，过后偶发的抖动又能很快重试。时长写成 `500ms`、`30s`、`2m`，或直接写秒数。`max_elapsed`（默认 `3m`，写 `off` 不限制）是一次请求**全部尝试**的总时长上限：到点不再重试、直接失败（配了 `fallback_models` 则交给下一个模型），不会因为“次数 × 单次超时”拖上几分钟；“一次请求”指一个 provider 的一次调用，切换模型后重新计时。某个 provider 需要在更短的次数或退避后放弃（或相反）时写 `providers.<id>.retry`，字段同上，只写要改的，未写的沿用全局，例如某个免费网关 `max_attempts: 2`。

  - 失败分成两个阶段。**连接阶段**（DNS、建立 TCP 连接、TLS 握手，即请求根本没到 provider）说明这个 endpoint 当下不可达：配了 `fallback_models` 时只发一次尝试就直接交给下一个候选，不再把同一个 endpoint 重试到 `max_elapsed`；没有备选时照上面的策略重试。**请求阶段**（已连上但等响应头超时、408/429/5xx、502 等、流中断）的处理与上面完全相同。连接阶段另有固定的 `10s` 上限（建立 TCP 连接与 TLS 握手，见 `timeouts`），不可配置。同一进程内某个候选连接失败后，接下来 `60s` 内优先跳过它（按 provider + endpoint 记；所有候选都在冷却时最后一个仍会尝试），所以一轮对话的后续步骤不会每一步都先撞一次死 endpoint。trace 的 model 事件 `fallback` 会写成 `next, provider_transient (connect_failed)` 这种形式，日志行带 `phase` 与 `elapsed`。
  - `Retry-After`（秒数或 HTTP 日期）与 `Retry-After-Ms`（毫秒）会影响等待；后者优先。响应头 `X-Should-Retry: false` 表示本次错误不再重试。provider 在错误消息中给出 `try again in 1.5s`、`try again in 20ms` 或 `try again in 2 seconds` 时也会作为等待提示，超过 `max_delay` 会截断；实际等待仍记在 trace 的 `retry_wait_ms`。
  - `context_length_exceeded`（OpenAI code）与 Anthropic 的 `prompt is too long` 归为 `provider_rejected`，不重试，并提示“上下文超长，可 :compact 或开新会话”。它们不会换同一 provider 的其它模型；若配置了其它 provider，仍可按 `ShouldFallback` 规则尝试有更大上下文窗口的 provider。

  - 流式输出中途断开时整条消息重新请求。如果断开前已输出部分文本，前端会先收到一个 `retry` 事件（`restart: true`）：chat 显示提示行，stream-json 输出 `retry` 行，ACP 发一段 thought，然后从头重新输出这条消息。其它 4xx 与流内的 API 错误不重试；重试用尽之后才考虑按 `fallback_models` 换模型，而且只在另一模型真有机会时换：瞬时故障（网络错误、408/429/5xx、响应头超时、流中断）与 401/403/404（凭据、模型名属本 provider）会换，400/422（请求本身的问题）与无法使用的响应（`provider_bad_response`）直接把错误返回给调用方。
  - 每次模型调用的重试次数、等待时长与最后原因记在 trace 的 model 事件上（`retries`、`retry_wait_ms`、`retry_reason`），换/不换下一个模型的原因记在同一条事件的 `fallback` 上（如 `next, provider_transient`、`stop, provider_rejected (HTTP 400) would repeat on the next model`），`suga inspect trace --analyze` 汇总；provider 返回的 request id 也写入 model 事件的 `request_id`，失败文本末尾带 `request-id: ...`，便于向 provider 报障。

- `timeouts`：一次模型请求的超时，对所有 provider 生效。`request`（默认 `120s`）限制**非流式**请求的整体耗时（连接、TLS、响应头与读正文）；`response_header`（默认 `60s`）限制**流式**请求等待响应头的时间，流式正文本身不设超时（长回答可以流很久，中止仍可用 Esc/Ctrl-C）。两者都可写 `off` 或 `0` 表示不限制；`providers.<id>.timeouts.request` / `.response_header` 覆盖该 provider 的对应值。时长写成 `90s`、`2m`，或直接写秒数。`stream_idle` 守的是流式正文“两次收到数据之间”的静默（文本增量、工具参数、心跳注释都算一次数据）：超过就取消这次 HTTP 请求，当作可重试错误重新流式请求——`retry` 事件与 stderr 的提示写 `stream idle for Ns`，已流出的文本作废重来。默认普通请求 `120s`，请求里带思考参数（`thinking`、`reasoning_effort`、`reasoning`）时 `300s`（只想不说的阶段可能很长）；写 `off` 关闭，`providers.<id>.timeouts.stream_idle` 按 provider 覆盖。
  - 超时后按上面的 `retry` 重试：一次请求最多 `max_attempts` 次尝试，每次都可能等满超时，所以一次卡住的时长约为“超时 × 尝试次数 + 退避”。默认值下（响应头 60s、`reset_after` 10m）连续超时会正常退避（1s→2s→4s→8s→16s），最坏约 6×60s + 31s ≈ 6.5 分钟。注意两个值的相对大小：若某个超时大于 `retry.reset_after`，退避档位会在每次尝试前被重置（表现为每次重试只等约 `base_delay`）——这就是为什么默认响应头超时取 60s 而 `reset_after` 取 10m。连接阶段（DNS、建立 TCP 连接、TLS 握手）另有固定的 10s 上限，与这两个值分开计时：连不上的 endpoint 不会一直等到整体请求超时；配了 `fallback_models` 时它更是只发一次尝试就换模型（见上面的 `retry`）。`retry.max_elapsed` 是这套组合的总闸：默认 3 分钟到点就结束本次请求，所以上面那个 6.5 分钟的最坏值实际不会发生（除非把 `max_elapsed` 写成 `off` 或调大）。

### 判断模型（`models.decision`）

判断模型只回答带类型的问题（是/否、多选一、打分），返回各选项的概率，不生成文本也没有思考过程，一次判断约 1 秒，比对话判断快。suga 有三处判断只需要“从几个选项里选一个”：中途停下判定（`agents.nudge_judge`，判断一个回合是不是没干完就停下了）、外部来源裁决（`tools.origin_judge.*`，判断一次写入或执行是不是在照做网页、MCP 内容里的指令）与 chat 中不可信会话的新增记忆（`memory.write_tainted: judge`，判断这条记忆是不是 agent 按用户请求自己整理的）。设了 `models.decision` 时它们先问判断模型；前两处失败或答复不合规再回退到原来的对话判断，记忆判断改为询问用户，不调用对话判断。

```yaml
providers:
  opencode-go:
    type: openai
    base_url: "https://opencode.ai/zen/go/v1"
    api_key: "${OPENCODE_API_KEY}"          # 写在 $SUGA_HOME/.env，不要写进 config.yaml
    models:
      gemini-decision-1:
        type: systemone                     # 判断模型的根地址与对话接口不同
        base_url: "https://opencode.ai/inference/go/systemone/v1"
  command-code:
    type: openai
    base_url: "https://api.commandcode.ai/provider/v1"
    api_key: "${COMMAND_CODE_API_KEY}"
    models:
      deepseek-v4.1-flash:                # 对话小模型，回退时用它
        thinking: low
      typesafe/jev-1.14.0:
        type: systemone                     # 与对话接口同一个 base_url，可以省略 base_url
models:
  decision: command-code/typesafe/jev-1.14.0  # 判断模型，只能指向 type: systemone 的模型
  judge: command-code/deepseek-v4.1-flash     # 对话小模型：回退路径用它
```

- 请求发到 `<base_url>/systemone`。`base_url`、`api_key`、`headers` 与出网代理沿用该 provider 的设置（`providers.<id>.models.<model>.base_url` 按模型覆盖，见上面的字段说明）；判断模型不重试，超时或出错就直接回退。
- `models.judge` 保持原义（对话小模型），是回退用的模型：判断模型不能写文字，所以两者分开。回退选型与以前相同：`models.judge` → `models.compact` → 主模型，思考档位按 `models.judge_thinking`。
- 约束：
  - `systemone` 只能写在模型上（`providers.<id>.models.<model>.type`）；写在 `providers.<id>.type` 报错，避免整组模型都变成判断模型。
  - 判断模型只能用于 `models.decision`。指向它的主模型、`fallback_models`、`compact_model` / `models.compact`、`models.idle`、`models.handoff`、`models.judge`、`agents.model` 都报错（`<键>: <模型> 是判断模型，只能用于 models.decision`）；`models.decision` 指向普通的对话模型也报错。检查按解析后的模型算，所以用简写宽松匹配到判断模型同样报错；改 `providers.<id>.models.<model>.type` 时 `suga config set` 当场就查。
  - 判断模型不会出现在 `:model` 的切换列表里（ACP 模型列表、`agent` 工具的 `model` 参数同理），`suga models` 里标 `switch=no`。
  - `models.decision` 是受保护键，与其他判定模型相关的键一样，改动需要人确认。
- 行为：
  - 中途停下判定与外部来源裁决这两个判断器都先把材料（可信的用户请求与待判断的数据）交给判断模型，提一道 `choice` 题，再按各选项概率与固定阈值落到原有的判定上；理由由 suga 生成，形如 `判断模型 continue（p=0.93）`。拿不准时的处理：中途停下判定判 `done`、外部来源裁决判 `ask`、记忆判断照旧在终端询问（阈值为 p_allow ≥ 0.8）。chat 里的记忆判断把用户请求、注入回合正文与待写入的记忆（标题、摘要、正文前 2000 字、适用条件）交给判断模型，`replace` 与 `remove`、逐字照抄外部内容、问不到人的场合都在问模型之前就落到原有的询问上，判断层也不受 `tools.origin_judge.enabled` 影响。
  - 判断模型 5 秒内没有结果、出错、客户端建不起来或答复异常（缺项、多余项、概率不在 `[0,1]`、总和不为 1、选项与概率矛盾等）时，本次改用对话判断，判断器原有的超时预算不变（中途停下 20s、外部来源 45s）；记忆判断改为询问用户（不回退对话判断，也没有别的超时预算）。回合被取消时不回退，按原来的路径处理（中途停下记为 `canceled` 不推回，外部来源中止回合，记忆判断不写也不问）。
  - 未设 `models.decision` 时行为与以前完全一致（`memory.write_tainted: judge` 也按询问处理）。删掉它即回到对话判断。
  - trace：中途停下判定的判定事件新增 `api`（`systemone` 或 `chat`）、`p_<选项>`（保留三位小数）与 `fallback`（回退原因）；外部来源裁决写在工具事件的 attrs 上，字段带前缀：`origin_judge_api`、`origin_judge_p_<选项>`、`origin_judge_fallback`、`origin_judge_ms`；记忆判断各记一条 `memory_judge` 事件（`Name` 为动作，`Status` 为 `allow` / `ask` / `error` / `skip_always` / `skip_action` / `skip_noask` / `skip_copy`，attrs 含 `p` 与 `step`）。回退原因先脱敏再截断到 200 字符。判断模型的用量只记在这些事件里，不计入会话预算。
  - `suga inspect manifest` 在模型列表里多一行 `decision  <provider>/<model> (type systemone)`。
- 注意：判断模型的端点会收到用户请求、工具参数与待写入的记忆文本。这些材料先脱敏、再按原有上限截断，但配置前要知道请求发到了哪个地址（opencode-go 的判断模型端点与它的对话端点不是同一个）。

### 内置预设

| id | type | 默认 base_url | 密钥环境变量 |
|---|---|---|---|
| `openai` | openai | `https://api.openai.com/v1` | `OPENAI_API_KEY` |
| `anthropic` | anthropic | `https://api.anthropic.com` | `ANTHROPIC_API_KEY` |
| `deepseek` | openai | `https://api.deepseek.com/v1` | `DEEPSEEK_API_KEY` |

同名的 `providers.<id>` 逐字段覆盖预设，空字段不覆盖；`headers` 与 `models` 整体替换。

## 模型引用解析

1. 只按第一个 `/` 切分，且前缀必须是已定义的 provider（预设或 `providers` 下的 id）。
2. 前缀不是已定义 provider 时，整串都是模型名，使用默认 provider。例如 `meta/llama-3` 是模型名，不是 provider `meta`。
3. 默认 provider：`--model` / `SUGA_MODEL` 与 `compact_model` / `fallback_models` 中的裸模型名，分别使用配置 `model` 的 provider 与主模型的 provider。

主模型优先级：`--model` > `SUGA_MODEL` > 配置 `model`。`--model gpt-5` 这类裸名使用配置 `model` 的 provider。provider 未定义、没有模型名或没有配置模型时启动报错。

## base_url 拼接

- `openai` 类型：在 `base_url` 后拼 `/chat/completions`。
- `anthropic` 类型：`base_url` 后拼 `/v1/messages`；`base_url` 已以 `/v1` 结尾时拼 `/messages`。Claude 使用流式（SSE）请求。
- `systemone` 类型（判断模型）：在 `base_url` 后拼 `/systemone`。

## headers

- 值中的 `{{session_id}}` 替换为当前 suga 会话 ID，同一会话固定不变；没有会话 ID 时（不经过会话的调用）这类头不发送。
- 默认带 `User-Agent: suga`，可在 `headers` 中覆盖。

## 出网代理（network.proxy）

模型请求、`web_fetch` 和 `web_search` 可以统一走一个全局代理。不配置时保持各自现状：`web_fetch` 忽略环境代理并检查目标 IP，模型请求与 `web_search` 跟随 `HTTP_PROXY`/`HTTPS_PROXY`/`NO_PROXY`。

```yaml
network:
  proxy:
    url: "${SUGA_PROXY_URL}"      # http://、https:// 或 socks5://，凭据放 .env
    sites: ["api.openai.com", ".anthropic.com", "serpapi.com"]
```

- `network.proxy.url` 是唯一代理地址，可用 `${VAR}` 引用环境变量或 `$SUGA_HOME/.env`；引用解析不出值、scheme/host 非法或含路径时启动失败，不会静默直连。该键标记为 sensitive，`suga config get/list` 只显示掩码。
- `network.proxy.sites` 是代理白名单：命中才走代理，未命中直连。写法为精确 `host`、子域后缀 `.example.com`（含该域本身及其子域）、`host:port` 或 `*`（全部）。空名单等于没有命中项，不是“代理全部”。
- 配置了 url 后，这三类客户端都不再读取环境代理变量，避免同一进程里两套规则同时生效。
- `tools.web_fetch.proxy` 是仅作用于 `web_fetch` 的旧配置，只在 `network.proxy.url` 为空时生效（已废弃，建议迁移到全局配置）。
- `web_fetch` 的私网限制不因代理放松：走代理前仍按目标 host 做本地 DNS 检查（IP 直写也检查），每次跳转重新检查；代理自身是否为可信配置由用户负责。

### 内置工具按需加载（`tools.deferred_native` / `tools.deferred_apply`）

默认关闭，行为与以往逐字节一致：

```yaml
tools:
  deferred: auto           # 既有键：MCP 工具的判据（auto/always/never）；never 连 native 一起关掉
  deferred_native: auto    # 新增：auto = 内置 9 个低频工具 | never（默认）| [名字…] 显式名单
  deferred_apply: segment  # 新增：segment（默认，只作用于 native）| immediate（MCP 现状）
```

- `deferred_native: auto` 延迟 `agent`、`file_symbols`、`memory`、`recall`、`session_search`、`session_message`、`skill`、`suga_manifest`、`web_fetch`：它们不进每次请求的工具表，段上下文里保留一行用途清单，模型用 `tool_search`（或 `select:name1,name2`）加载。高频的 `file_*` 与 `shell_exec` 永不进默认名单。
- 名单里的名字必须是内置工具名；未注册（只读模式、未启 skill/agents）时忽略并记 debug，`tool_search`、隐藏别名与宿主工具不允许进名单。`tools.deferred: never` 高于该键，一律不延迟。
- `segment` 模式下，加载只写会话的 `loaded_tools`，工具表在本段内不变（前缀缓存友好）；段内已加载的工具用常驻的 `tool_call {name, arguments}` 调用，审批、只读模式、hook、taint 与 trace 都按真实工具名走；换段/resume 时它们原生入表（按名排序）。
- 子 agent（独立 registry + 白名单）不参与延迟。

## 环境变量

- `${VAR}` 在 `api_key`、`base_url`、`headers` 中展开，来源为进程环境或 `$SUGA_HOME/.env`（默认 `~/.suga/.env`）。
- 配置文件为 `$SUGA_HOME/config.yaml`，`SUGA_CONFIG` 可指定其它文件；不读取当前工作目录的配置与 `.env`。
- 真实密钥放在 `.env` 或环境变量，不写进命令行参数。

## 示例：OpenCode Go

OpenCode Go 要求每个对话带固定的 `x-opencode-session`。它有 OpenAI 兼容和 Anthropic 兼容两个端点（各模型走哪个端点见其官方文档）：

```yaml
model: opencode-go/deepseek-v4-flash

providers:
  opencode-go:                    # /chat/completions
    type: openai
    base_url: "https://opencode.ai/zen/go/v1"
    api_key: "${OPENCODE_API_KEY}"   # 写在 $SUGA_HOME/.env
    headers:
      x-opencode-session: "{{session_id}}"
  opencode-go-claude:             # 实际请求 https://opencode.ai/zen/go/v1/messages
    type: anthropic
    base_url: "https://opencode.ai/zen/go"
    api_key: "${OPENCODE_API_KEY}"
    headers:
      x-opencode-session: "{{session_id}}"
```

之后可用 `--model opencode-go-claude/<model>` 临时切换到 Anthropic 端点。

## 示例：短模型名（model_id）

```yaml
model: command-code/deepseek-v4.1-flash

providers:
  command-code:
    type: openai
    base_url: "https://api.commandcode.ai/provider/v1"
    api_key: "${COMMAND_CODE_API_KEY}"
    context_window: 1000000                # 本 provider 所有模型的默认窗口
    thinking: high                         # 默认思考档位（--thinking 可临时覆盖）
    thinking_style: adaptive               # 可选的请求形状：budget | adaptive | none
    stream_required: true                  # 可选的：该 provider 只接受流式请求
    models:
      deepseek-v4.1-flash:                 # suga 里用的短名
        model_id: deepseek/deepseek-v4.1-flash   # 请求里发送的 id
```

同一网关的 Claude 模型走 Anthropic 协议时，在模型上覆盖 `type` 与 `base_url`（地址以网关文档为准）：

```yaml
    models:
      deepseek-v4.1-flash:
        model_id: deepseek/deepseek-v4.1-flash
      sonnet:
        type: anthropic                    # 覆盖 provider 的 openai
        base_url: "https://<网关的 Anthropic 端点>"
        model_id: claude-sonnet-4-5
```

`--model command-code/deepseek-v4.1-flash` 或（`model` 已指向 command-code 时）`--model deepseek-v4.1-flash` 都会请求 `deepseek/deepseek-v4.1-flash`；`--model command-code/deepseek/deepseek-v4.1-flash` 同样可用。`suga inspect manifest` 在主模型一行显示实际发送的 id。

## 从旧配置迁移

旧的 `llm` 配置段、provider 选择环境变量与命令行选项已移除（见下表）；仍存在时启动报错并提示改用新写法。trace/stats 中的 provider 名现在是配置里的 id（原 `claude` 变为 `anthropic` 或自定义 id）。

旧写法（仅作对照，已不再支持）：

    llm:
      api_type: openai
      provider_name: bailian
      model: glm-5
      api_key: "${BAILIAN_API_KEY}"
      base_url: "${BAILIAN_BASE_URL}"
      compact_model: glm-4-flash
      context_window: 128000

新写法：

```yaml
model: bailian/glm-5
compact_model: bailian/glm-4-flash
providers:
  bailian:
    type: openai
    api_key: "${BAILIAN_API_KEY}"
    base_url: "${BAILIAN_BASE_URL}"
    models:
      glm-5:
        context_window: 128000
        max_output_tokens: 64000
```

对照：

| 旧 | 新 |
|---|---|
| `llm.api_type` | `providers.<id>.type` |
| `llm.provider_name` + `llm.model` | `model: <id>/<model>` |
| `llm.api_key` / `llm.base_url` / `llm.headers` | `providers.<id>.api_key` / `base_url` / `headers` |
| `llm.compact_model` | 顶层 `compact_model: <provider>/<model>`（可用裸名沿用主 provider） |
| `llm.context_window` | `providers.<id>.models.<model>.context_window` |
| `SUGA_PROVIDER` / `--provider` | `SUGA_MODEL=<provider>/<model>` / `--model <provider>/<model>` |
