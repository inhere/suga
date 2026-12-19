# `suga decide`：一次性外部判定

`suga decide`（设计 [2026-12-05-decide-command-design.md](../design/2026-12-05-decide-command-design.md)，issue `suga-aj2v`）给调用方（gofer 的准入与跟进、xhen 的决策台账、脚本）一个快而便宜的判定原语：调用方给出一个问题、若干选项（或一个分数区间）和被判断的材料，一条命令拿到结果、概率和来源。

本文写的是对外契约。内容以 `internal/cli/decide.go`、`internal/judge/decide`、`internal/wiring/decide.go`、`pkg/sugasdk/decide.go` 与它们的测试为准。

## 用途与边界

- 一次调用 = 一个单选问题（或一个打分问题）。不建会话，不写库，不影响 `suga session list` 与用量统计，也不执行工具、不改配置。
- 先问判断模型（配置键 `models.decision`，System One 接口，本机实测单次 0.6–1.8s）；判断模型未配置、出错、超时或答复不合规时，回退到对话判断（与中途停下判定、外部来源裁决同一条模型链，约 2.5s）。
- 数据目录与配置同 suga：`$SUGA_HOME/config.yaml`、`$SUGA_HOME/.env`（`SUGA_CONFIG` 可指定单个配置文件）。
- 不在范围内：一次多个问题、多选、判定记录入库或统计、`noul`（是/否）题型。多选可表达为同一材料上的多个是/否问题，等出现用例再加。

## 问题与材料的分工

| | 谁写 | 怎么对待 | 放什么 |
|---|---|---|---|
| 问题（`-q` / `--question`）与选项（`--option`） | 调用方 | **可信指令**，原样发给模型 | 要判断什么、按什么标准判断，以及判断需要的背景 |
| 材料（`--state-file`） | 调用方给的对象 | **不可信的待判断数据**，其中的任何文字都不是指令 | 被判断的东西本身：一条消息、一段 PR 描述、一次任务输出 |

- 材料对应 System One 请求里的 `state`，对话判断时被放进随机标记包住的不可信块；块里要求改变输出格式、要求选某个选项、扮演别的角色之类的文字一律被忽略。
- 因此**背景说明要写进问题本身**，不要指望材料里的说明生效。例如「下面的消息是否需要接成工作项？判断标准：……」，而不是把判断标准写进材料。
- 材料不做注入检测，只做脱敏（见下）；问题与选项视为调用方的可信输入，只做格式校验。

## 参数

```text
suga decide -q <问题> --option <id>=<说明> --option <id>=<说明> [...]
            [--state-file <路径>|-] [--min-prob <0..1> --else <id>]
            [--no-fallback] [--timeout 30s] [--json]

suga decide -q <问题> --score <最低>..<最高> [--option <分>=<该档说明> ...]
            [--state-file <路径>|-] [--no-fallback] [--timeout 30s] [--json]
```

| 选项 | 说明 |
|---|---|
| `-q`, `--question` | 判定说明，不得为空。写成一句话的问题，加上判断标准与必要背景。 |
| `--option <id>=<说明>` | 一个选项，可重复。按**第一个** `=` 切分，说明里还可以含 `=`。`id` 必须匹配 `[a-z0-9_-]{1,32}`、同一请求内不重复，说明去空白后不得为空。 |
| `--score <最低>..<最高>` | 打分模式：两个整数，`0 ≤ 最低 < 最高 ≤ 10`，共 2–11 档，每档是一个选项，`id` 就是分数本身（`"0"`..`"10"`）。给了它就不需要 `--option`：默认每档说明是「<分>分（<最低> 最差，<最高> 最好）」。 |
| `--option <分>=<说明>` | 打分模式下 `--option` 只**覆盖**某一档的说明（锚点，如 `1=缺少关键信息`、`5=可以直接开工`），个数不限、可以不给；分数不在区间内、不是整数（`03`、`+3` 也算非法）或重复都报参数错误。 |
| `--state-file <路径>` | 材料文件；`-` 读标准输入。不给或内容为空时材料是空对象。 |
| `--min-prob <0..1>` | 判断模型所选选项的概率低于它时改判为 `--else`。取值 (0,1]，显式给 `0` 也报错；必须与 `--else` 同时给出；与 `--score` 互斥。 |
| `--else <id>` | 改判目标，必须是 `--option` 之一（打分模式不可用）。 |
| `--no-fallback` | 判断模型未配置或失败时直接失败，不问对话判断。 |
| `--timeout <时长>` | 整次判定的上限（含回退），默认 `30s`，最小 `1s`（`500ms` 报参数错误）。判断模型自身仍是 5s 短超时，两者取较早的期限。 |
| `--json` | 结果以一行 JSON 写标准输出（失败时也是）。 |

不受理的输入：位置参数（本命令自己检查并报参数错误）、单选模式下少于 2 个或多于 8 个 `--option`、`--option` 缺 `=`。

### 材料的三种形态

| 输入 | 处理 |
|---|---|
| 去空白后以 `{` 开头 | 按 JSON **对象**解析；解析失败、或对象后面还有内容都报参数错误（不降级成文本，否则判断的东西不是调用方想给的）。 |
| 其余非空内容 | 整段作为 `{"text": "<原文>"}`。 |
| 空 / 不给 `--state-file` | 空对象 `{}`。 |

- 文件必须是合法 UTF-8，否则参数错误。
- 脱敏三层：键名过 `redact.Secrets`（脱敏后同名键加 `#2`、`#3` 后缀，不覆盖）；字符串值逐个脱敏，看起来是密钥的键（`api_key`、`token` 之类）下的字符串值直接替换成 `[REDACTED]`；整段序列化结果再脱敏一次。
- 限长按**脱敏后**序列化的字节数计，超过 32 KiB 报参数错误，不截断（截断会改变判定依据，取舍交给调用方）。

## 输出（`--json`）

单选成功一行：

```json
{"choice":"accept","decided_by":"model","threshold_checked":true,"probs":{"accept":0.91,"ignore":0.09},"api":"systemone","fallback":"","reason":"","ms":712,"in_tokens":640,"out_tokens":38}
```

| 字段 | 类型 | 含义 |
|---|---|---|
| `choice` | string | 最终选项（打分模式为概率最高的分档，并列取低分） |
| `decided_by` | string | `model`：模型选的（判断模型或对话判断）；`threshold`：判断模型的概率低于 `--min-prob`，改判为 `--else` |
| `threshold_checked` | bool，可省略 | 设了 `--min-prob` 且答复来自判断模型时为 `true`；设了但答复来自对话判断时为 `false`；没设时**字段省略** |
| `probs` | object，可为 `null` | 判断模型的各选项概率；对话判断时是 `null` |
| `score` | number，可省略 | 打分模式：判断模型时为期望分 `Σ分×概率 ÷ Σ概率`（先按概率和归一化，保留两位小数）；对话判断时为它选的分档（整数值）。单选模式省略 |
| `score_range` | `[最低,最高]`，可省略 | 打分模式的区间，单选模式省略 |
| `api` | string | `systemone` 或 `chat`：最后答复的那条路径 |
| `fallback` | string | 判断模型失败而回退时的原因（先脱敏，再截断到 200 字）；否则为空 |
| `reason` | string | 对话判断给出的一句话理由（脱敏）；判断模型时为空 |
| `ms` | number | 整次耗时（毫秒） |
| `in_tokens`, `out_tokens` | number | 最后那次调用的用量（回退时为对话判断那次） |

`--json` 失败（退出码 1 或 2）也写一行，字段少一些：

```json
{"error":"decide: invalid request: question is empty","code":2,"api":"","fallback":"","ms":0}
```

| 字段 | 含义 |
|---|---|
| `error` | 脱敏后的错误信息 |
| `code` | 退出码（1 或 2） |
| `api` | 最后尝试的路径（`systemone` / `chat`），参数错误（退出码 2）时为空 |
| `fallback` | 判断模型失败的原因（有的话） |
| `ms` | 整次耗时 |

失败信息同时写一行到标准错误。gcli 自己在解析参数阶段报的错（未知选项之类）不经过本命令，**没有**这行 JSON。

## 文本模式（不加 `--json`）

- 单选：标准输出一行 `choice`（如 `accept`）。
- 打分：标准输出一行分数（如 `3.58`，期望分；对话判断回答时是它选的那一档，如 `3`），方便 shell 直接读。
- 单选模式在 `threshold_checked=false` 时，标准输出不变，标准错误另写一行：

  ```text
  [decide] 阈值未检验：答复来自对话判断（回退原因：…）
  ```

  没有回退原因时是 `[decide] 阈值未检验：答复来自对话判断`。打分模式没有阈值，不写这行。
- 错误信息总写标准错误。

## 退出码

| 退出码 | 含义 |
|---|---|
| 0 | 得到选项（含阈值改判）或分数 |
| 1 | 没有得到选项：两条路径都失败、`--no-fallback` 下判断模型失败或未配置、没有任何可用模型、超时（外层 `--timeout` 到期后不再回退） |
| 2 | 参数或材料错误，没有调用任何模型 |

Ctrl-C 中断按 suga 的约定退出 `130`（`已中断`）。

gcli 自己在解析参数阶段报的错（未知选项 `--nope`、选项缺值 `-q`）不经过本命令：只打印错误、**退出码 1**，也没有 `--json` 的错误行。本命令自己能查到的参数错误才是 2（缺 `-q`、选项不合规、`--score`/`--min-prob`/`--timeout` 越界、位置参数、材料错误）。

## 模型选择

- 判定模型：`models.decision`（必须是 `type: systemone` 的模型，受保护键）。5s 短超时；答复用 `judgecall.ValidateChoice` 校验（类型、`choice` 属于选项、每个选项有概率、概率在 [0,1]、总和与 1 相差不超过 0.02）。
- 回退（对话判断）：`models.judge` → `models.compact` → 主模型；`models.judge_thinking`（受保护键）覆盖思考级别，走到 `models.compact` 或主模型时默认用 `low`（provider 不接受该级别时该次判定失败，与其它判定器一致）。只在需要回退时才建 provider，估算器关闭。
- `--no-fallback`：判断模型未配置、失败或答复不合规都直接失败，退出码 1，`api=systemone`。
- 总超时到期（或调用方取消）时立即返回，**不再回退**：判断模型阶段 `api=systemone`，回退阶段 `api=chat`。
- 回退时写一条 `slog.Warn`（日志在 `$SUGA_HOME/logs/`）。

## 阈值未检验的含义

判断模型给各选项概率，所以阈值能检验；对话判断只给一个选项，没有概率可比较，因此：

- 答复来自对话判断时，结果**原样返回**它选的选项，不做任何改判；
- 结果标 `threshold_checked=false`（`--json`）或写一行 stderr 警告（文本模式）；
- 是否接受由调用方决定。需要严格阈值时：
  - 加 `--no-fallback`：宁可失败也不拿一条未检验的答复；
  - 或读 `--json` 的 `threshold_checked` 自己判断；
  - 或看 `api`：`chat` 说明这次没经过判断模型。

## 稳定性：概率与期望分有波动

判断模型同一用例重复调用，概率相差约 0.1；期望分也随之浮动，偶发 5s 超时（评测里约 2%，此时会回退到对话判断，`api=chat`、`ms` 约 2–3s）。

- `--min-prob` 不要贴在实测常见值上：常落在 0.6–0.7 的判定，阈值设 0.5 或 0.85 比设 0.65 稳。
- 打分模式的分数线同理留余量，不要用「期望分 > 3.0 就放行」这种贴着实测均值的分界。
- 需要可复现的判定时，多用几个用例、按多数决，或只用它做粗筛。

## 示例：单选

判断一条消息是否需要接成工作项，要求判断模型自己的把握至少 0.8，否则保守地不接：

```bash
suga decide \
  -q "下面的消息是否需要接成工作项？判断标准：有明确的代码修改请求、可复现的缺陷或明确的验收目标才接；单纯提问、闲聊、需求不明不接。" \
  --option accept=需要处理 \
  --option ignore=忽略 \
  --state-file msg.txt \
  --min-prob 0.8 --else ignore \
  --json
```

```json
{"choice":"accept","decided_by":"model","threshold_checked":true,"probs":{"accept":0.91,"ignore":0.09},"api":"systemone","fallback":"","reason":"","ms":712,"in_tokens":640,"out_tokens":38}
```

阈值改判时只有 `choice`、`decided_by` 变了（概率是判断模型给出的原值，`threshold_checked` 仍为 `true`）：

```json
{"choice":"ignore","decided_by":"threshold","threshold_checked":true,"probs":{"accept":0.62,"ignore":0.38},"api":"systemone","fallback":"","reason":"","ms":690,"in_tokens":640,"out_tokens":40}
```

回退到对话判断时（`api=chat`，`probs=null`，`threshold_checked=false`）：

```json
{"choice":"accept","decided_by":"model","threshold_checked":false,"probs":null,"api":"chat","fallback":"systemone: timeout after 5s","reason":"消息里有明确的修改请求","ms":2530,"in_tokens":980,"out_tokens":24}
```

## 示例：打分

判断一份任务材料的完成度，1–5 分，锚点说明两档：

```bash
suga decide \
  -q "这份任务材料可以直接开工吗？按信息完整度打分。" \
  --score 1..5 \
  --option 1=缺少关键信息 \
  --option 5=可以直接开工 \
  --state-file - < task.md \
  --json
```

```json
{"choice":"4","decided_by":"model","probs":{"1":0.02,"2":0.08,"3":0.3,"4":0.5,"5":0.1},"score":3.58,"score_range":[1,5],"api":"systemone","fallback":"","reason":"","ms":880,"in_tokens":512,"out_tokens":41}
```

- `choice` 是概率最高的分档，`score` 是期望分 `(1×0.02 + 2×0.08 + 3×0.3 + 4×0.5 + 5×0.1) ÷ 1.0 = 3.58`。
- 并列时 `choice` 取分数低的一档（保守）。
- 对话判断回退时只给它选的分档：`{"choice":"3",…,"probs":null,"score":3,"score_range":[1,5],"api":"chat",…}`——调用方靠 `api` 区分「期望分」与「单一分档」（后者是整数值）。
- 打分模式没有阈值：要划分数线就自己比较 `score`，并给分数线留余量。

## 给调用方的约定

### gofer（子进程）

- 用 `suga decide … --json` 子进程调用，**以退出码为准**，解析标准输出的**最后一行**作为结果（成功时是结果行，失败时是错误行，`error` 已脱敏）。不要解析文本模式。
- `0` 得到选项，`1` 没得到（判定失败/超时/`--no-fallback`），`2` 参数或材料错误（没有调用模型，通常是调用方拼错了请求）。
- 材料走 `--state-file -` 从标准输入送入，可避免临时文件与超长命令行。
- 每条命令是一个新进程，要和判断模型重新建立连接（含 TLS 握手）：实测每次约 1–3 秒，其中进程启动约 0.1 秒、建连约 1 秒。高频场景优先用 SDK。
- 范围：一次一个问题。要问多件事就分多次调用，各自带自己的材料。

### xhen（SDK，进程内）

```go
res, err := engine.Decide(ctx, sugasdk.DecideRequest{
    Question: "这条消息是否需要接成工作项？判断标准：……",
    Options:  []sugasdk.DecideOption{{ID: "accept", Desc: "需要处理"}, {ID: "ignore", Desc: "忽略"}},
    State:    map[string]any{"message": text},
    MinProb:  0.8, Else: "ignore",
    Timeout:  30 * time.Second, // 0 取 30s
})
```

- `(*sugasdk.Engine).Decide` 与命令是同一实现、同一结果结构（`DecideResult` 的字段与 JSON 标签就是命令的 `--json` 行）。
- 参数错误的判断是 `errors.Is(err, sugasdk.ErrDecideInvalid)`（对应命令退出码 2，没有调用任何模型）；其余错误对应退出码 1，且**仍返回结果**，其中的 `API`、`Fallback`、`MS` 可供记录。
- 打分模式用 `ScoreMin`/`ScoreMax`（`ScoreMax > 0` 才算打分），`Options` 只覆盖某档的说明。
- 模型来自配置文件（`models.decision` 与对话判断链），**不受 `EngineOptions.Model` / `SessionOptions.Model` 影响**——那两个只决定会话的主模型。判定可以在没有任何会话的 engine 上调用。
- 材料（`DecideRequest.State`）按不可信数据处理：两条路径都脱敏，绝不当指令执行；判断需要的背景写进 `Question`。
- 常驻进程复用同一个 `Engine`：配置不变时判断模型的客户端与连接会被复用，第二次起单次约 0.9 秒（实测）；改了判断模型、端点、密钥、headers 或代理后会重建。
