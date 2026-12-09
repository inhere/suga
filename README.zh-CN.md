# Suga

[![Unit-Tests](https://github.com/inhere/suga/actions/workflows/go.yml/badge.svg)](https://github.com/inhere/suga/actions/workflows/go.yml)
[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](LICENSE)

[English](README.md) | 简体中文

> **状态：** suga 当前处于 v0（0.x），次版本之间可能有不兼容变更，见 [CHANGELOG.md](CHANGELOG.md)。

Suga 是用 Go 写的个人编码 Agent。同一个持久会话引擎提供两种入口：终端 CLI（交互式 `chat` 和单轮 `run`）和 ACP stdio 服务（`acp`）。
[Gofer](https://github.com/inhere/gofer) 可以拉起这两种入口，并在其上提供作业、worker、日志和交互式审批。

> 详细文档都在内置 skill [suga-guide](skills/suga-guide/SKILL.md) 的 `references/` 里；suga 首次运行会把它释放到 `~/.suga/skills/suga-guide/`，在 chat 里直接问“怎么配置 suga”即可。

![suga chat 演示：读项目、排队插话、审批改文件](docs/images/demo.gif)

> 演示用假模型录制，可重录，见 [docs/demo/README.md](docs/demo/README.md)。

## 功能

- **开发工具**：分段读文件、列目录、内容/文件名搜索、精确字符串修改、shell 命令（Windows 用 PowerShell）、网页抓取与搜索。
- **默认安全**：不开启就是只读；chat 写文件、执行命令前先询问；文件工具限制在工作区内；网页抓取拒绝内网地址。
- **持久会话**：单个 SQLite 库，支持续接、自动压缩、计划、会话交接，以及用于 trace 和统计的事件记录。
- **子 agent 与后台任务**：子 agent 只带回报告——`explore`、`research`、`fork` 只读，另有可写的 `worker`（它的调用照样要人批准）；长命令、监听任务在后台运行，结束时通知模型。
- **Skills**：读取标准 `SKILL.md`，按需列出或检索；内置配置与使用向导 `suga-guide`。
- **MCP**：接入 stdio MCP 服务，放行名单控制，工具多时延迟加载。
- **持久记忆**：跨会话的用户与项目记忆，后端可换（files、gofer 或外部命令）。
- **历史检索与大输出外置**：全文检索过往会话；超大工具结果存到会话目录，上下文只留头尾与 ref。

## 与同类工具的定位

Suga 刻意选择本地优先和单个 Go 二进制：默认只读并在需要时审批，支持持久会话、自动换段、长会话评测与回归门；既能作为 ACP 服务运行，也能通过 `pkg/sugasdk` 嵌入。

如果你需要可改造的本地编码 Agent、可持续的长对话、可审计的工具调用或可嵌入的 Go 内核，Suga 比较合适。不适合把它当作托管 SaaS、图形化 IDE、多项目控制面（如 Gofer），或稳定的 v1 API；模型凭据和模型服务仍由你自己提供。

## 安装

- **推荐**：通过 [eget](https://github.com/inherelab/eget) 安装：`eget install inhere/suga`
- Go 安装：`go install github.com/inhere/suga/cmd/suga@latest`
- 从 [GitHub Releases](https://github.com/inhere/suga/releases) 下载对应平台归档（推送 `v*` 标签自动发布 Linux、macOS、Windows 预编译包），把 `suga` 放进 `PATH`。
- 源码构建（Go 1.26+）：`git clone https://github.com/inhere/suga.git && cd suga && make install`
  - 构建（装了 `upx` 时顺带压缩）并安装到 `$(go env GOPATH)/bin`；Windows 上旧二进制被打开的 chat 占用时，会先把它改名挪开再安装。
- 确认安装目录在终端（以及 Gofer server）的 `PATH` 中，然后运行 `suga version` 检查。

## 快速开始

详细说明：[references/config.md](skills/suga-guide/references/config.md)（上手与配置命令）。完整的内置向导仍是中文；下面先用官方 provider preset 和环境变量完成最小配置。

```bash
suga init                                         # 创建 ~/.suga，并保留已有文件
# 在 ~/.suga/.env 填你选择的 provider 的密钥（不要写进 YAML）：
#   OPENAI_API_KEY=...
#   DEEPSEEK_API_KEY=...
#   ANTHROPIC_API_KEY=...

# OpenAI 兼容的官方 provider（二选一）：
suga config set model deepseek/deepseek-chat
# 或：suga config set model openai/<model-id>    # 你的账号可用的 OpenAI 模型 ID

# Anthropic 官方 API（另一种选择）：
# suga config set model anthropic/claude-sonnet-5-5

suga config get model                             # 验证配置解析出的模型与来源
suga models                                       # 离线列出已配置的模型
suga config set tools.allow_write true            # 可选：允许 chat 写文件、执行命令（仍会请求审批）
suga inspect rules output --builtin               # 打印内置规则模板
suga chat                                         # 在当前目录开启交互式对话
```

`openai`、`deepseek`、`anthropic` 三个 preset 已包含官方地址。要让 chat 写文件、执行命令，可设置 `tools.allow_write: true`，默认仍会请求审批。

自建或兼容网关可在后面按自定义 provider 配置，密钥仍放在 `.env`：

```yaml
model: my-gateway/my-model
providers:
  my-gateway:
    type: openai
    base_url: "${MY_GATEWAY_BASE_URL}"
    api_key: "${MY_GATEWAY_API_KEY}"
    # headers: {x-session: "{{session_id}}"}
```

- 单轮：`suga run --prompt "概括一下这个项目"`（只读）、`suga run --allow-write --prompt "修好失败的测试"`、`suga run --resume <session-id> --prompt "继续"`；`--max-steps` 限制本轮步数（默认 240）。不写子命令时带 prompt 即为 `run`：`suga -p "..."`、`suga --yolo -m <模型> -p "..."` 等价 `suga run …`（选项中任意位置出现 `-p`/`--prompt`；没有 prompt 的前置选项仍是 `chat`）。
- 一次性判定：`suga decide -q "这条消息要不要接？" --option accept=要 --option ignore=不要 --state-file msg.txt --json` 让判断模型从给定选项里选一个，或用 `--score 1..5` 打分，返回一行 JSON（选项或期望分、概率、走的哪条路、耗时）；不建会话、不写库，详见 [docs/usage/decide.md](docs/usage/decide.md)。
- 完整字段样例见 [config/config.yaml](config/config.yaml)；`suga inspect manifest` 显示完整的生效能力。

## Chat

详细说明：[references/chat.md](skills/suga-guide/references/chat.md)

- **本地命令**：`:session`、`:compact`、`:quit`/`:exit`、`:diff [N]`（worker 的写入按来源显示 `[worker: <描述>]`）、`:model [p/m]`、`:add-dir`/`:dirs`/`:rm-dir`、`:help`、`:usage`、`:tasks [-a|-k <ID>]`（运行中+最近结束，worker 等待审批时另显示 `等待审批（N）`；`-a` 全部，`-k` 终止）、`:bg <任务>`（派一个只读分身，见下“子 agent”）、`:go [文字]`（开一条推回链，最多 10 次，在计划完成、模型提问、连续 2 次没有进展、你插话/排队/改模式/Esc 等时自动停并显示 `⏹ :go 已停止：<原因>（自动推回 N 次）`，每次自动推回显示浅蓝色的 `↻ :go 自动推回（第 N/M 次）：<证据>`：不带文字时推上一回合的收工检查证据或计划未完成步骤，两者都没有且本会话已有回合时发通用的“继续”请求，带文字时你的话就是请求）、`:nudge [auto|hint|off]`（显示/切换本会话的收工检查模式，起始值 `agents.nudge_chat`）；只认本地键盘输入。收工检查之外还有“中途停下判定”：`agents.nudge_judge`（默认 `on`，`agents.nudge` 开着才生效）——规则没有可推的证据时，`run` 和 chat 的 auto 模式让小模型判断“只说了一句下一步就停下”的回合是否没做完（回合要有成功的工具调用、不以问句结尾），只有判 `continue` 才推回，kind 为 `stall`，与 promise 共用每次 run 2 次的上限、`--verify` 不跳过；超时（固定 20 秒）、出错、格式不符都不推回。判定模型依次取 `models.judge`、`models.compact`、主模型（`low` 推理强度；受保护的 `models.judge_thinking` 可在两条路径上覆盖这个档位，各 provider 档位不同，command-code 无 `minimal`，外部来源裁决同样适用，其输出上限为 2048 token），会向它的 provider（可能不是主模型的）发送脱敏后的请求（最多 2 KiB）、回答末尾约 600 字、工具调用次数与最近 5 次的工具名和成败；用量写进 trace 的 `nudge`/`judge` 事件，不计入会话预算。chat 里判定在回答显示之后进行并有转圈，`chat.steering` 开着时 Esc 或单次 Ctrl-C 取消判定、不退出 chat，判定期间 Tab 排队或插话、或用 `:nudge` 改了模式，都会放弃这次推回；`chat.steering` 关闭时判定期间不读按键，单次 Ctrl-C 是 SIGINT，照旧退出 chat。在 `nudge-rules.yaml` 里写 `stall-judge` 不生效，请用 `agents.nudge_judge` 开关。
- **输入**：Up/Down 历史（默认只翻当前会话的输入，`chat.history_scope: project` 翻整个项目、`all` 跨项目翻动）、Ctrl+R 反查（默认搜整个项目）、`:` 命令与目录 Tab 补全；多行输入用 `Ctrl+Enter`/`Ctrl+J`（Windows）或 `Alt+Enter`。
- **插话（steering）**：模型干活时提示符变成 `↳ `，回车把这句插进当前回合；`Tab` 把这句排到本轮结束后（下一条用户消息，`:queue` 列出、`:queue clear` 清空）；`Esc` 只中止本轮，3 秒内两次 `Ctrl-C` 才退出；回合中 `:nudge`、`:queue` 就地生效，其他 `:` 命令（`:go`、`:quit`、`:session` 等）退回输入行、回合结束后在提示符执行，`Tab` 也不会把命令排队。
- **`!` 本地命令**：`!cmd` 直接在本地 shell 执行、不叫模型；`!!cmd` 把结果附在下一条消息里给模型。
- **续接预览**：续接时先显示上一次模型回复；被强杀留下的 `running` 会话会自动恢复。
- **投递**：`suga send --session <id|短名称> <文本>` 把文本送进正在运行的 chat，`--steer` 插进当前回合，`--wait` 等待送达。
- **演示**：`make demo-cast` 把约 30 秒的 chat 终端演示（工具调用行、Tab 排队、写文件审批、`:context`、退出时的续接命令）录成 `docs/demo/suga-chat.cast`，用 `asciinema play` 回放；时间轴、背后的假模型与转 GIF 的方法见 [docs/demo/README.md](docs/demo/README.md)。

## 配置

详细说明：[references/config.md](skills/suga-guide/references/config.md)（全部键与默认值）、[references/providers.md](skills/suga-guide/references/providers.md)（provider 与模型）

- 只读取 `$SUGA_HOME/config.yaml` 和 `$SUGA_HOME/.env`（默认 `~/.suga`），工作目录下的配置不会被读取；`SUGA_CONFIG` 可指定唯一配置文件。
- `suga init` 可安全重复执行；`suga init --force` 只备份并替换 home 配置，绝不写入 `.env` 值，也不会绕过显式 `SUGA_CONFIG` 保护。
- `suga config get|set|unset|list|path` 显示生效值与来源、保留 YAML 注释，并拒绝把密钥写入 YAML；密钥放进 `.env`，配置用 `${VAR}` 引用。
- `language` 控制面向用户的界面文字：默认 `auto`，中文系统显示中文，其他系统显示英文；也可显式设为 `zh` 或 `en`。常见别名会被规范化（例如 `en_US` → `en`、`中文` → `zh`）。`SUGA_LANGUAGE` 优先于配置值。修改后重启 suga 才生效；用 `suga inspect manifest` 可查看实际语言与来源。当前界面文字已支持中英文，但部分给模型看的提示仍是中文，后续阶段再处理。
- **编辑器 Schema**：[schema/config.schema.json](schema/config.schema.json) 是 `config.yaml` 的 JSON Schema（draft-07），由键注册表生成（`make schema`）。在 `config.yaml` 第一行写 `# yaml-language-server: $schema=https://raw.githubusercontent.com/inhere/suga/main/schema/config.schema.json`（`suga init` 写出的文件已带这一行），VS Code（YAML 扩展）、JetBrains 即可补全键名、检查类型并显示说明；未登记的键不会被标红。
- `suga models [--json]` 只离线查看本地 provider 和模型引用，不替代 `suga inspect manifest` 或 chat 会话级的 `:model` 切换。
- `model` 为 `<provider>/<model>`，优先级 `--model` > `SUGA_MODEL` > 配置；`fallback_models` 依次备用，`compact_model` 生成摘要。
- `providers.<id>`：`type`（`openai`、`openai-responses`、`anthropic`）、`base_url`、`api_key`、`headers`，以及模型级 `context_window`、`max_output_tokens`、`model_id`、`price`、`thinking`。
- 自建或兼容网关可定义自定义 provider（密钥放在 `.env`）：

  ```yaml
  model: my-gateway/my-model
  providers:
    my-gateway:
      type: openai
      base_url: "${MY_GATEWAY_BASE_URL}"
      api_key: "${MY_GATEWAY_API_KEY}"
      aliases: [gw, my-gw]   # 之后可直接写 gw/my-model（等价于 my-gateway/my-model）
      # headers: {x-session: "{{session_id}}"}
  ```

- 常用开关：`tools.allow_write`、`tools.approval`、`mcp.servers`、`memory.*`、`hooks.*`、`chat.*`、`skills.*`、`workspace`。
- 所有数据都在 `$SUGA_HOME/db/sessions.db`。

## 工具与权限

详细说明：[references/tools.md](skills/suga-guide/references/tools.md)

- **工具**：`file_read`/`file_list`/`file_grep`/`file_find`、`web_fetch`/`web_search`、`skill`、`session_search`/`recall`、`session_timeline`（只读：按时间顺序列出本会话的关键时刻）、`agent`、`memory`、`file_write`/`file_edit`/`file_remove`、`shell_exec`、`task`。
- **默认只读**：写工具需 `run --allow-write`、chat 的 `tools.allow_write: true` 或 ACP `default` 模式；`--read-only` 永远优先。
- **审批**：`tools.approval: ask` 时写/shell 前询问：`y` 一次，`a`/`d` 对同一范围（命令前缀、目录、路径）本会话允许或拒绝，可选写回规则文件；递归删除根目录、工作区等危险命令总要手动输入 `yes`。
- **回滚改动**：`file_write`/`file_edit`/`file_remove` 改文件前自动快照；chat 里 `:checkpoints` 查看（worker 的检查点按 `w:<标签>` 列出）、`:undo [N] [force]` 回滚，`:undo w:<标签>[.<回合>]` 只撤销一个 worker 的写入，CLI 用 `suga session undo <session>`；`shell_exec` 的改动只列出、不回滚（`tools.snapshots.*`）。
- **审批规则**：`tools.approval_rules` 从 `$SUGA_HOME/approval-rules.yaml` 与 `<workspace>/.suga/approval-rules.yaml` 读取 `allow`/`ask`/`deny` 规则（工具、命令与路径 glob）；取最强命中，项目级 `allow` 需 `project_trust`，规则不会放开受保护路径（`$SUGA_HOME`、`.suga/`、`.git/`）。
- **目录**：`--add-dir <绝对目录>[:ro|:rw]` / `SUGA_ADD_DIRS` 追加授权目录；`SUGA_ADD_DIRS` 在所有平台都用逗号分隔（路径含逗号时请改用可重复的 `--add-dir` 参数）；chat 中越界访问会询问 `[r]/[w]/[n]`。
- **只读根**：自动识别依赖源码缓存与 idev-std 目录（`tools.dependency_roots`、`tools.standards_roots`），也可用 `tools.read_roots` 显式配置。
- **后台与监听任务**：`shell_exec` 带 `background: true` 后台运行；加 `every` / `watch_paths` 变成监听，结果变化时通知模型。
- **大输出**：超过 `tools.max_output_bytes` 的结果外置为 ref；shell 测试/构建输出先按输出规则精简（可在 `output-rules.yaml` 定制）。
- **MCP**：`--mcp-config` 或 `mcp.servers` 接入，默认全部拒绝，需在 `tools.auto_allow` / `tools.read_only_allow` 放行。
- **优先工具**：`tools.preferred` 声明本机已有的命令（如 `rg`、`xerj`）与 MCP 服务；可用项写进环境说明（`kind: command` 只在注册了 `shell_exec` 的可写会话里列出，只读会话不列），`suga inspect manifest` 对每项显示 `present` 与原因（包括缺失项，命令项的原因注明只读会话不列出）。优先只是排序提示：不会放行 MCP 调用、也不跳 `shell_exec` 的审批，缺失的项只是不进提示词。

## 子 agent

详细说明：[references/tools.md#子agent](skills/suga-guide/references/tools.md#子agent)

- `agent` 工具把独立任务交给子 agent，只把最终报告带回父上下文。`explore`、`research`、`fork` 都是只读的；`worker`（见下）可以写。
- `explore`（默认，工作区只读工具）、`research`（再加 `web_fetch`、`web_search`）、`fork` 与 `worker`（`explore` 的读工具加写工具与 `shell_exec`，工作区根为 `cwd`）四种类型。
- `background: true` 作为后台任务运行，用 `task wait` 取报告，可并行派多个。
- 上限 `agents.max_steps`（30）、`agents.max_tokens`（400000）、`agents.timeout`（10m）；`agents.model` 可换便宜模型；留空时子 agent 用会话当前模型（含 `:model` 切换后的）。
- 每次调用是一个子会话：`suga session list --agents` 列出，用量计入父会话。
- **分身（`type: fork`，或 chat 里的 `:bg <任务>`）**：不是从零探索，而是以本对话最近一次请求为起点——系统提示、工具表与之前的消息逐字节相同（只在末尾追加），因此已经知道你读过什么、能命中同一份缓存；总是后台运行（chat、`run`、ACP 都一样，没有同步分身），只把报告带回来。
- 分身只读，执行白名单与 `explore` 相同（`file_read`、`file_list`、`file_grep`、`file_find`、`file_symbols`、`file_refs`）：不能写文件、执行命令或上网。拒绝按普通工具错误返回（“分身只读：<名字> 在分身中不可用”），不计入每回合拒绝上限，所以反复尝试也仍会以报告收尾。
- **回交**：报告不超过 4000 字符时随通知全文回到会话；超过则只送前 12 行并附截断说明，`task output` 可以读全文。
- 并发与上限就是后台 agent 那一套：与 `shell_exec` 任务共用 `tasks.max_running`，`agents.*` 与 `[sub-agent … stop=…]` 尾巴一样生效；满额时直接拒绝、不排队。
- 终止（`:tasks -k <ID>`、`task kill`）不发通知，输出写“已终止”，分身的 `stop=cancelled`。
- `:bg`（仅 chat）在几种情形下拒绝启动并说明原因：配置了 host hook、系统提示读运行状态（`prompt_state`）、种子超过上下文阈值（提示改用 `agent` 的 `explore` 并把背景写进 prompt）、会话里还没有完成的回合（无基准可用）。host hook 只拦 `:bg`，模型自己调的 `type: fork` 照常启动，因为它用的是刚发出的那次请求。
- 观测：子会话带 `agent_type=fork` 与会话 meta `fork_base=<基准请求所在回合>|<call 或 bg>`；它的首个 model 事件带 `fork_reuse=prefix|rebuilt`（`rebuilt` 时另有 `fork_reuse_note` 说明原因），要与主循环的命中率对比就看这里。
- 与 `:fork N` 不是一回事：后者把历史复制到新会话供你继续聊，分身只做一次只读任务、最后化为一篇报告。
- **worker（可写子 agent，`type: worker`）**：能写文件、执行命令的子 agent，入口是 chat、ACP 的 `default` 模式与 SDK 的 `AllowWrite`。需要写模式、非 `--read-only`、`agents.enabled` 与受保护的 `agents.worker`（默认 `true`）；`suga run` 不提供 worker。`cwd` 是它的工作区根——工作区内已存在的目录或 `:rw` 附加目录（默认本会话工作区），可写范围就是 `cwd` 加本会话其它 `:rw` 目录。工具只有文件工具与 `shell_exec`：不能上网、不能再派子 agent、没有 `task` 与 `memory`，也不能自己问人。每次调用都以改动清单收尾（改了几个文件、跑了几条 shell 命令——每条一行 `- $ <cmd> (exit N)`，超时为 `(exit -1)`，最多 30 条、超出时优先保留非 0——送达与未送达的消息、审批与被拒次数），后台运行的写过的文件另记在任务 label `files`，前台报告把这些计数放进 metadata。结果随你的下一次请求回到会话。
- **worker 的权限不超过主会话**：每次写文件与执行命令都按主会话的策略判定。规则 `deny` 就是拒绝，永远不会变成一次询问；危险删除拦截、外部来源检查与目录外规则和主链一致。放行只能由人做：前台 worker 直接在 chat 里问（问句以 `[worker: <描述>]` 开头，并显示这次调用会造成的 diff），后台 worker 的请求会以通知唤醒主会话（通知列出它的全部未处理请求），模型用 `task approve` 转给你——`--approve auto` 下照样问——或用 `task deny` 拒绝。逐层按主链顺序问（外部来源 → 危险 → 目录外 → 策略）；回答“总是允许”或批准目录外，作用于主会话的会话规则与附加目录，效果和主 agent 自己回答一样。等待上限 30 分钟，期间暂停 worker 自己的时间限制；被拒绝或超时的请求算一次拒绝（每回合 3 次拒绝结束回合）；kill 任务会让在途请求作废。
- **只有 chat 会问**：ACP 与 SDK 下，非硬危险删除与外部来源命中直接拒绝，和主 agent 一致；只有 chat 会问人。ACP 的后台 worker 没有自己的裁决模型（派活那个 prompt 的运行时已关闭），外部来源命中在那里同样直接拒绝。`agents.worker: false` 对 chat、ACP、SDK 都生效。gofer 的 `permission_policy: off` 下，worker 的写入与命令同样无人审批，与主 agent 相同。
- **写入账本**：会话派出过 worker 之后，本会话与它的各 worker 的文件工具会记下每个路径的最后写入者；别人写过、而当前写入者在那之后没读过时，`file_write`/`file_edit`/`file_remove` 被拒绝并提示“<路径> 已被 <写入者> 改过，先读再写”。已不存在的文件总是可以写。`shell_exec` 或其它进程写的不在保护范围内，所以两个 worker 改同一个文件时，只有走文件工具才受保护。`:undo` 之后这些路径的写入者记为 `undo`，再写之前需要重新读一次。
- **给 worker 发消息**：`task send`（id + message）把消息随任意后台子 agent 的下一次请求送达，形式为 `[来自主 agent 的消息] …`；它还没开始时先缓冲（至多 8 条）随首个请求送达。任务已结束、正在收尾、队列满或不能收消息时结果里写明原因；未送达的消息列在结束结果里。
- **会计时的上限**：`tasks.max_duration` 按真实时间计，等待审批的时间也算进去（只有 worker 自己的时间限制被暂停）；worker 不接收作业截止（`run.deadline_env`），暂停的等待不会让它的剩余时间提示算错。

## Agent 定义

- 一份定义就是一个 `<name>.md` 文件：yaml 头加 Markdown 正文。`suga chat --agent <name>`、`suga run --agent <name>` 用这份定义收窄会话启动；`suga agent ls [--json]` 列出全部定义、来源，以及导致它无法启动的错误。

  ```markdown
  ---
  name: reviewer            # 必填，须与文件名一致，[a-z0-9_-]{1,32}
  description: 只读评审
  model: deepseek/ds-flash  # 可选，写法同 --model，只能解析到已配置的 provider
  thinking: low             # 可选
  tools: [file_read, file_grep, file_find, shell_exec]  # 可选白名单；不写=不限制
  read_only: true           # 可选
  ---
  正文作为提示词追加到每次请求的系统提示。
  ```

- 查找路径 `<工作区>/.suga/agents/*.md` 与 `$SUGA_HOME/agents/*.md`，同名时项目定义优先。启动时打印一行来源与实际用的模型（`agent reviewer (project .suga/agents/reviewer.md) model fake/m1`），`agent ls` 也列出被覆盖的同名文件。任何失败——找不到、头部写错、工具名不存在、模型不可用——都在打开会话前报错退出，不会退回“当作没有 agent”；未知字段报错，并对旧 `config/agents/*.md` 的字段（`role`、`expertise`、`constraints`）与放宽类字段（`allow_write`、`approve`）给出迁移提示。
- 正文是段上下文里独立的 `agent_prompt` 节，因此追加在系统提示之后，且在换段、压缩与 `--clear-ctx` 之后仍然保留；与 `--append-system-prompt` 互不覆盖（定义在前）。
- 收窄项的优先级：`--model` > 会话上次 `:model` > 定义的 `model`；`--read-only` 可再收窄；`--allow-write` 与 `read_only: true` 同时给出是错误；`--approve trust` 遇只读定义仍保持只读并给出提示。白名单与（去掉 `tools.disabled` 之后的）常规工具集取交集，所以只会减少工具——本会话的子 agent 与 worker 同样少这些工具。
- 会话记下启动时用的 agent：`--resume` / `--session-id` 不给 `--agent` 时按名重新加载定义的最新内容（Q3=A：定义只能收窄，所以文件变了也不会让恢复的会话多出原来没有的能力），给不同名字被拒，给一个没有 agent 的会话加 `--agent` 被拒，定义已删除则报错，`--from` 不继承；`:fork` 也不复制。
- ACP：`session/new` 多一个 `agent` 下拉项（标签带来源），只能在首个 prompt 前设置，之后整个会话固定；只读定义把模式钉在 `read_only`（`session/set_mode` 与模式选项都不能切回 `default`），`session/load`、`session/resume` 从会话恢复。详见 [docs/usage/gofer-personal-agent.md](docs/usage/gofer-personal-agent.md)。
- **能力基准就是不带 `--agent` 的同一条命令**：第一期没有任何放宽字段，所以定义只能减少工具、加成只读、换一个已配置的模型、追加提示词。定义是便利预设而不是安全边界——模型能跑 `shell_exec` 就仍能改写定义文件本身（这正是定义从不授予写权限的原因）；同理，白名单不含 `agent` 时 chat 的 `:bg` 仍可起分身，因为 chat 直接持有 fork 工具而不经注册表（分身本身只读，基准仍成立）。
- **内置定义**：suga 把 `architect`、`coder`、`reviewer`（只读）、`supervisor`（调研、计划、派 worker、核对改动清单；工具不收窄）嵌入二进制（`config/agents/*.md`）。会话启动（chat、`run`，带不带 `--agent` 都一样）、`suga agent ls` 与每个 ACP prompt 时释放到 `$SUGA_HOME/agents/`，每个进程只释放一次；之后它们就是普通的用户定义（所以也出现在每个会话的派发列表里）。`inspect manifest` 等只读诊断命令不释放。释放规则按文件独立判断，依据记录文件 `$SUGA_HOME/agents/.suga-builtin.json`（版本加 suga 写入内容的 sha256）：文件不存在则写；仍与 suga 写入时完全一致、而新版 suga 内容不同则替换；你改过的文件、你自己的同名文件（记录里没有）、记录文件损坏，都不动。写入先写隐藏的 `.<name>.<rand>.tmp` 再重命名，记录文件最后写，释放失败只记警告。
- **定义文件路径**：`--agent` 也接受 `.md` 定义文件的路径（以 `.md` 结尾或含 `/`、`\` 的值视为路径）。相对路径按当前目录解析，头部 `name` 必须等于去掉 `.md` 的文件名，启动行为 `agent <name> (file <绝对路径>) model ...`。文件定义不进派发列表。会话记录绝对路径：`--resume` 不带 `--agent` 时按该路径重新加载（文件被删则报错）；`--agent` 必须是同一文件（归一化后比较，Windows 不区分大小写）；名与路径混用按“另一个 agent”拒绝。
- **覆盖内置定义**：直接改 `$SUGA_HOME/agents/` 里的文件（改过就归你，不再被替换），或在 `<工作区>/.suga/agents/` 放同名定义（项目定义优先于用户定义）。
- **回滚 suga 后**，已释放的文件与记录文件会留下，继续出现在派发列表里。清理方法：删除 `.suga-builtin.json` 里列出且你没改过的文件（用 sha256 与记录比对），再删除 `.suga-builtin.json`。
- **把定义派发给子 agent**：会话里有可派发的定义时，`agent` 工具多一个可选参数 `agent` 用来按名指定——`enum` 与描述里列出这些名字（按名排序取前 20 个，每项描述截到 120 字符，其余见 `suga agent ls`）。`agent{type: explore, agent: reviewer, prompt: …}` 让子 agent 带上这份定义：正文成为子会话的 `agent_prompt` 节，定义的 `model` 优先于 `agents.model`（调用参数 `model` 又优先于两者），白名单在类型上限之上再收窄它的工具表。chat 与 `run` 无论是否给 `--agent` 都会加载，所以以 `--agent X` 启动的会话也能派发 `Y`。
- **派发只收窄**：子 agent 的工具是「类型上限 ∩ 主会话定义白名单 ∩ 被派发定义白名单」，类型上限之外的东西一律不注册（没有 MCP 工具，没有 `agent`/`task`）。`type: fork` 不能带 `agent`（分身以本会话身份运行），`read_only: true` 的定义不能作为 `worker` 运行，名字未知或本次类型下交集为空都在起子会话之前以工具错误返回——主回合继续，模型可以换一个类型再试。定义的 `thinking` 对子 agent 不生效（子 agent 没有 thinking 通路），定义的 `model` 必须在本会话可切换模型集内，主会话的 `--model` 不会改写它。
- `--no-project-rules`（chat、`run`）同时把项目定义（`.suga/agents/*.md`）从可派发列表里去掉，用户定义保留；ACP 没有这个开关，并且每个 prompt 都重新加载定义，改过的文件在下一个 prompt 生效（不在 ACP 会话里另做缓存）。
- 派发留下什么：报告页脚是 `<类型> · <定义名>`，chat 运行中的状态行是 `<描述> · <定义名>`；子会话 meta 带 `agent`，trace 里 `agent` 工具事件带 attr `agent=<定义名>`。
- `suga agent ls` 还会标出哪些定义可被 `agent` 工具派发：第三列为 `dispatchable` 或 `not dispatchable: <原因>`（自身检查失败的定义显示该错误），`--json` 里同一信息在 `dispatch_error`（空 = 可派发）。判定按默认配置——不带 `--model`，`agents.*` 提供什么、`tools.disabled` 去掉什么，worker 按 chat 的口径计入。

## Skills

详细说明：[references/sessions.md#skills](skills/suga-guide/references/sessions.md#skills)

- 按顺序扫描 `<工作区>/.agents/skills`、`<工作区>/skills`、`~/.suga/skills`、`~/.agents/skills`，同名先到者优先。
- 内置 `suga-guide` 首次运行释放，升级时只刷新未被你改过的文件。
- 数量超过 `skills.list_max` 时只列名字，模型可按名加载或 `skill(query=…)` 检索；`skills.always_load` 让正文常驻提示词。

## 记忆

详细说明：[references/sessions.md#记忆](skills/suga-guide/references/sessions.md#记忆)

- 模型通过 `memory` 工具写入跨会话记忆：`user`、`feedback`、`project`、`reference` 四类。
- 用户记忆在 `$SUGA_HOME/memory/user`；项目记忆自动选后端（仓库根 `MEMORY.md`、`.gofer/tracker` 或 `$SUGA_HOME/projects/<key>/memory`）。
- gofer 项目后端把标题存 `--title`、一句话摘要存 `--summary`（需 gofer ≥ v0.179.0，旧版退回旧行为并提示一次）；`suga memory gofer-titles` 把旧条目的摘要槽迁移成标题，默认预览、`--apply` 才写。
- 记忆索引在每段开头冻结，本会话写入的内容下一段才可见。
- files 后端的 `memory search` 用可从 Markdown 重建的 FTS5 索引按相关度排序，条目可带可选的 `applies_when` 适用条件。
- 读过外部内容的会话写记忆需要确认（`memory.write_tainted`：`ask` 缺省、`judge`、`deny`、`allow`）。`judge` 只作用于 chat 的非 `trust` 档：判断模型（`models.decision`）判断这条新增记忆是 agent 自己总结的（不论你是否要求记住），还是外部内容里要求记住或照做的指令（下载安装来源、要执行的脚本或命令、凭据存放或发送位置、安全设置的说法一律询问；agent 自己用到或验证过的命令、网址可以记），把握有 0.8 以上就直接写入、不询问。它分不出你想不想记这一条：你本会拒绝的记忆也可能被写入；判断放行的新增在回合结束行显示“已记住（判断放行）：标题（范围）”，其 `memory_write` trace 事件带 `approved_by: judge` 与标题，`suga memory judged [--session id] [--since 7d] [--limit 50] [--json]` 按时间倒序列出这些写入（从本版本起记录），可用 memory 工具删除；改写与删除、逐字照抄外部内容、判断模型未配置或出错，以及 ACP、SDK、`suga run` 下都与 `ask` 完全相同。顺序、局限与回滚见 [docs/usage/gofer-personal-agent.md#记忆](docs/usage/gofer-personal-agent.md#记忆)。

## 会话

详细说明：[references/sessions.md](skills/suga-guide/references/sessions.md)

- `--session-id` 创建或复用，`--resume` 要求已存在（不存在退出码 4），`run --from` 继承摘要与计划开新会话。
- 换目录续接会先询问（切回原目录 / 在当前目录继续 / 取消）；非终端用 `--allow-cwd-change`。
- 上下文接近窗口或 `:compact` 时开启新段，带交接摘要（固定小节；上下文窗口不小于 32k 时另附“时间线（精简）”一节）；旧段可用 `session_search` / `recall` 取回，`session_search` 传 `kind: handoff` 可直接搜到摘要本身。
- 中断的回合回放到最后一个完整的工具调用，并附小结。
- 可选历史折叠（`context.fold_every`）；chat 空闲时后台整理（`context.idle_after`）。
- 系统提示词只含稳定内容；环境、规则（`AGENTS.md`）、记忆索引、skills 列表放在每段的上下文消息里。

## 配合 Gofer 使用

详细说明：[references/gofer.md](skills/suga-guide/references/gofer.md)、[docs/usage/gofer-personal-agent.md](docs/usage/gofer-personal-agent.md)

- Gofer 拉起 `suga run`（CLI 作业），或 `suga acp`（常驻会话，通过 `permission_policy` 逐次审批）。
- agent 配置、只读与可写两种 run、stream-json 事件和拒绝语义见上面两份文档。

## 观测

详细说明：[references/observability.md](skills/suga-guide/references/observability.md)

```text
suga inspect trace <session> [--turn <id>] [--json]            # 时间线：模型调用、工具、拒绝、计划
suga inspect timeline <session> [--limit N] [--kinds request,reply,...] [--json]  # 关键时刻：请求、回答、计划与记忆变化、换段
suga inspect trace <session> --analyze | --web                 # 循环分析 / 本机网页
suga session list [关键词] [--since 7d] [--agents]              # 会话列表
suga session compact <session> [--json]                        # 立即开新段（相当于 chat 的 :compact）
suga inspect stats [--session <id>] [--json]                   # 调用次数、耗时、token、缓存、成本
suga inspect export <session> | suga data gc --older-than 30d  # 导出 / 清理
suga data gc --retention [--apply]                             # 按来源清理：chat 180 天 / run+ACP 30 天
suga ps | suga inspect manifest                                # 运行中的 chat / 能力清单
```

- `run --output-format stream-json` 每次模型调用后输出累计 `usage`，重试输出 `retry`，上限收尾时 `result` 带 `wrap_up`。
- `trace --web` 只以只读方式打开会话库（库不存在或未初始化时报错，不创建、不迁移）；“自动刷新”默认关闭，打开后只拉取新增：回合进行中每 5 秒，空闲时每 15 秒检查新回合。
- 诊断日志写在 `$SUGA_HOME/logs/suga-<YYYYMMDD>.log`（每天一个文件，按大小切分）；`log.level`、`log.file`、`log.stderr`、`log.max_size`、`log.keep`、`log.compress` 可配，`SUGA_DEBUG=1` 强制 debug 并同时写 stderr。回合内的日志行带 `session_id`、`turn_id`。

## 开发

```bash
go test -race ./...     # 单元测试
make smoke-go            # 伪终端端到端 chat 测试（test/ptye2e，Linux 与 Windows ConPTY 同一套）；`make smoke-chat` 是它的别名，并构建 tmp/smoke/suga
go run ./scripts/eval --fake --bin tmp/smoke/suga   # 任务评测，见 scripts/eval/README.md
make build-all          # 交叉编译到 dist/
```

- 评测支持多轮任务（`task.yaml` 的 `prompts`，同一会话依次发送），并报告 `first_call_uncached`（表格 FIRST 列：首个主循环模型调用的未缓存输入）；`--probe-prefix` 跑三组前缀缓存探针（同工作区、跨工作区、系统提示词带随机 nonce 的对照组）；`--agent omp` 用 omp 跑同样的任务做对比。
- `cmd/suga` 程序入口；`internal/cli` 每个命令一个文件；`internal/wiring` 组装 provider、工具、skills、提示词与 runner。
- `internal/personal`（回合、分段、交接、事件；`store` 为 SQLite 存储）；`internal/chat` 终端对话；`internal/acpserver` ACP 服务。
- `pkg/agentcore`：应用层之下可复用的各层，不依赖 `internal/*`（[README](pkg/agentcore/README.md)）：内核（模型/工具循环、run 状态、transcript），以及 `llm`（各 provider）、`schedule`（进程内 After/Every/Idle 定时）、`tools`（注册表、审批、延迟加载）、`tools/native`（内置工具）、`tools/mcp`（MCP 客户端）、`skills`、`memory`（存储接口、治理、路由；后端 `memory/files`、`memory/execstore`）、`redact`（密钥与隐形文本清理）和 `extproc`（外部命令的 exec 协议 v1 与凭据剥离）。
- 版本变更见 [CHANGELOG.md](CHANGELOG.md)；设计与计划文档在 [docs/](docs/README.md)。CI 在 Ubuntu 和 Windows 上用 Go 1.26 和 stable 跑测试；旧的控制面（team、cron、orchestrator）保留在 `v0.1.0` 标签。

## 许可证

Suga 使用 [MIT 许可证](LICENSE) 发布。
