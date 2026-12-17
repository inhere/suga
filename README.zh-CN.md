<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/images/brand/suga-logo-horizontal-dark.svg">
    <img src="docs/images/brand/suga-logo-horizontal.svg" alt="suga" width="260">
  </picture>
</p>

# Suga

[![Unit-Tests](https://github.com/inhere/suga/actions/workflows/go.yml/badge.svg)](https://github.com/inhere/suga/actions/workflows/go.yml)
[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](LICENSE)

[English](README.md) | 简体中文

> **状态：** suga 当前处于 v0（0.x），次版本之间可能有不兼容变更，见 [CHANGELOG.md](CHANGELOG.md)。

Suga 是用 Go 写的个人编码 Agent。

同一个持久会话引擎提供两种入口：终端 CLI（交互式 `chat`、单轮 `run`）与 ACP stdio 服务（`acp`）。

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

- 适合：可改造的本地编码 Agent、可持续的长对话、可审计的工具调用、可嵌入的 Go 内核。
- 不适合当作托管 SaaS、图形化 IDE、多项目控制面（如 Gofer）或稳定的 v1 API。
- 模型凭据和模型服务由你自己提供。

## 安装

- **推荐**：通过 [eget](https://github.com/inherelab/eget) 安装：`eget install inhere/suga`
- Go 安装：`go install github.com/inhere/suga/cmd/suga@latest`
- 从 [GitHub Releases](https://github.com/inhere/suga/releases) 下载对应平台归档（推送 `v*` 标签自动发布 Linux、macOS、Windows 预编译包），把 `suga` 放进 `PATH`。
- 源码构建（Go 1.26+）：`git clone https://github.com/inhere/suga.git && cd suga && make install`
  - 构建（装了 `upx` 时顺带压缩）并安装到 `$(go env GOPATH)/bin`；Windows 上旧二进制被打开的 chat 占用时，会先把它改名挪开再安装。
- 确认安装目录在终端（以及 Gofer server）的 `PATH` 中，然后运行 `suga version` 检查。

## 快速开始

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

- 单轮：`suga run --prompt "..."`（只读）；加 `--allow-write` 允许写，`--resume <session-id>` 续接会话。
- 不写子命令时带 prompt 即为 `run`：`suga -p "..."` 等价 `suga run …`。
- 一次性判定：`suga decide` 让判断模型选一个选项或打分，返回一行 JSON，不建会话。
- 完整字段样例见 [config/config.yaml](config/config.yaml)；`suga inspect manifest` 显示完整的生效能力。

详见：[references/config.md](skills/suga-guide/references/config.md)（上手与配置命令）

## Chat

- 本地命令（也可写成 `:` 前缀，如 `:quit`）：`/session`、`/compact`、`/diff`、`/model`、`/tasks`、`/go`、`/nudge`、`/bg`、`/help`、`/usage`；只认本地键盘输入。
- 收工检查：`agents.nudge`（默认开）与 `agents.nudge_judge` 在回合半途停下时推回模型。
- `/go [文字]` 开一条推回链（最多 10 次），`/nudge [auto|hint|off]` 切换本会话的收工检查模式。
- 输入：Up/Down 历史、Ctrl+R 反查、Tab 补全；多行用 `Ctrl+Enter`/`Ctrl+J`（Windows）或 `Alt+Enter`。
- 插话：模型干活时回车插进当前回合，`Tab` 排到本轮之后，`Esc` 中止本轮。
- `!cmd` 直接在本地 shell 执行、不叫模型；`!!cmd` 把结果附在下一条消息里。
- 续接时先显示上一次模型回复；`suga send --session <id> <文本>` 把文本送进运行中的 chat。

详见：[references/chat.md](skills/suga-guide/references/chat.md)

## 网页界面

`suga web` 启动只监听回环地址的本地网页界面，用来在浏览器里浏览会话、查看时间线与问题，并直接对话；默认只保留一个由 `SUGA_HOME` 管理的实例，`-d` 可后台运行，`suga web status` / `suga web stop` 查看和停止。`suga inspect trace --web` 打开同一界面，但是独立前台页面。

```bash
suga web                      # 默认单实例：已有可达实例就复用，否则启动并打开浏览器
suga web <session>            # 会话 id、唯一前缀或短名
suga web -d [session]         # 后台启动默认实例，打印地址后返回
suga web --addr 127.0.0.1:0   # 显式回环地址：启动一个独立实例
suga web --no-open            # 只打印带访问 token 的地址，不打开浏览器
suga web status               # 是否运行、pid、地址、托管会话数与运行中回合数
suga web stop [--force]       # 正常停止；有运行中/排队输入时需 --force 再确认
```

- 只绑回环地址，非回环的 `--addr` 直接报错。不带 `--addr` 时是当前 `SUGA_HOME` 的默认实例：用 `<SUGA_HOME>/run/web.lock` 互斥，绑定成功后写 `<SUGA_HOME>/run/web.json`（pid、地址、token）；再次执行会复用可达实例，或在一个短暂启动窗口内等待并发启动者。显式 `--addr` 启动独立实例，不读写 `web.json`。
- `-d` 不能与 `--addr` 同用：它派生同一二进制的后台子进程（Windows `CREATE_NO_WINDOW`、Unix `Setsid`），日志写入 suga 日志文件，打印地址后返回。`status`/`stop` 管理默认实例；`stop` 默认非强制，有运行中或排队未启动的输入时提示并需 `--force`（等价第二次 Ctrl-C），停止被接受后会封住托管会话，`suga send`/会话 socket 投递不能开新回合。
- 按项目浏览与搜索会话，查看对话、时间线、问题、上下文、分析与环境视图；长内容按需展开。
- 在页面里新建或续接会话，逐字看思考、回复与工具状态，回答审批与记忆确认，插话、排队或停止。
- 会话在终端 chat 或另一个 `suga web` 里开着时，可投递消息，或“接到网页”继续；ACP 会话只支持投递。
- 深浅主题跟随系统并可手动切换；桌面、平板与手机三档布局；一期界面为中文。
- `make build`、`make install` 会先构建并嵌入页面（`make web`）；`go install` 得到的二进制只有占位页。

详见：[docs/usage/web.md](docs/usage/web.md)

## 配置

- 只读取 `$SUGA_HOME/config.yaml` 和 `$SUGA_HOME/.env`（默认 `~/.suga`），工作目录下的配置不会被读取。
- `suga init` 可安全重复执行；`suga config get|set|unset|list|path` 显示生效值与来源并保留 YAML 注释。
- 密钥放进 `.env`，配置里用 `${VAR}` 引用；YAML 里不能写密钥。
- `model` 为 `<provider>/<model>`，优先级 `--model` > `SUGA_MODEL` > 配置；`fallback_models` 依次备用。
- `language` 控制界面文字（`auto`、`zh`、`en`）；`schema/config.schema.json` 让编辑器补全键名。
- 自建网关可定义自定义 provider（`type`、`base_url`、`api_key`），写法见详细说明。

详见：[references/config.md](skills/suga-guide/references/config.md)（全部键与默认值）、[references/providers.md](skills/suga-guide/references/providers.md)（provider 与模型）

## 工具与权限

- 工具：文件读写与检索、`web_fetch`/`web_search`、`shell_exec`、`task`、`agent`、`memory`、`skill` 与会话检索。
- 默认只读：写工具需 `run --allow-write`、chat 的 `tools.allow_write: true` 或 ACP `default` 模式；`--read-only` 永远优先。
- 审批：`tools.approval: ask` 时写/shell 前询问；`tools.approval_rules` 可配 `allow`/`ask`/`deny` 规则。
- 回滚：文件工具改动前自动快照，chat 用 `/undo`，CLI 用 `suga session undo <session>`。
- MCP 默认全部拒绝，需在 `tools.auto_allow` / `tools.read_only_allow` 放行。
- `--add-dir <绝对目录>[:ro|:rw]` 追加授权目录；`shell_exec` 带 `background: true` 后台运行。

详见：[references/tools.md](skills/suga-guide/references/tools.md)

## 子 agent

- `agent` 工具把独立任务交给子 agent，只带回最终报告；类型 `explore`（默认）、`research`、`fork`、`worker`。
- `explore`、`research`、`fork` 只读；`worker` 可写文件、执行命令，但权限不超过主会话。
- `background: true` 后台运行，用 `task wait` 取报告，可并行派多个。
- 分身（`type: fork` 或 `/bg <任务>`）以本对话最近一次请求为起点，只读、后台运行。
- 上限 `agents.max_steps`（30）、`agents.max_tokens`（400000）、`agents.timeout`（10m）；`agents.model` 可换模型。
- 每次调用是一个子会话：`suga session list --agents` 列出，用量计入父会话。

详见：[references/tools.md#sub-agents](skills/suga-guide/references/tools.md#sub-agents)

## Agent 定义

- 一份定义就是一个 `<name>.md`（yaml 头加正文）；`suga chat --agent <name>`、`suga run --agent <name>` 用它收窄会话。
- 查找路径 `<工作区>/.suga/agents/*.md` 与 `$SUGA_HOME/agents/*.md`，同名时项目优先；`suga agent ls` 列出。
- 定义只能收窄：限制 `tools`、加成 `read_only`、换已配置的 `model`、追加提示词。
- 内置 `architect`、`coder`、`reviewer`、`supervisor` 会释放到 `$SUGA_HOME/agents/`，之后是普通用户定义。
- `--agent` 也接受定义文件路径：`suga chat --agent ./my-agent.md`；`--resume` 按记录的路径重新加载。
- `agent` 工具可用 `agent: reviewer` 把定义派发给子 agent；子 agent 的工具只会更少。

详见：[references/tools.md#agent-definitions---agent](skills/suga-guide/references/tools.md#agent-definitions---agent)

## Skills

- 按顺序扫描 `<工作区>/.agents/skills`、`<工作区>/skills`、`~/.suga/skills`、`~/.agents/skills`，同名先到者优先。
- 内置 `suga-guide` 首次运行释放，升级时只刷新未被你改过的文件。
- 数量超过 `skills.list_max` 时只列名字，模型按名加载或 `skill(query=…)` 检索。
- `skills.always_load` 让正文常驻提示词。

详见：[references/sessions.md#skills](skills/suga-guide/references/sessions.md#skills)

## 记忆

- 模型通过 `memory` 工具写入跨会话记忆：`user`、`feedback`、`project`、`reference` 四类。
- 用户记忆在 `$SUGA_HOME/memory/user`；项目记忆自动选后端（仓库根 `MEMORY.md`、`.gofer/tracker` 或 `$SUGA_HOME/projects/<key>/memory`）。
- 记忆索引在每段开头冻结，本会话写入的内容下一段才可见。
- 读过外部内容的会话写记忆需要确认（`memory.write_tainted`：`ask` 缺省、`judge`、`deny`、`allow`）。
- files 后端的 `memory search` 用 FTS5 索引按相关度排序，条目可带 `applies_when` 条件。

详见：[references/sessions.md#memory](skills/suga-guide/references/sessions.md#memory)

## 会话

- `--session-id` 创建（12–40 个字符）或复用，`--resume` 要求已存在（不存在退出码 4），`run --from` 继承摘要与计划。
- 交互式 chat 里 `--resume <词>` 不是会话 ID 时打开可搜索的会话选择器（`suga -r auto`）。
- 换目录续接会先询问；非终端用 `--allow-cwd-change`。
- 上下文接近窗口或 `/compact` 时开启新段并带交接摘要；旧段可用 `session_search` / `recall` 取回。
- 中断的回合回放到最后一个完整的工具调用，并附小结。
- 可选历史折叠（`context.fold_every`）；chat 空闲时后台整理（`context.idle_after`）。
- 系统提示词只含稳定内容；环境、规则、记忆索引、skills 列表在每段的上下文消息里。

详见：[references/sessions.md](skills/suga-guide/references/sessions.md)

## 配合 Gofer 使用

- Gofer 拉起 `suga run`（CLI 作业），或 `suga acp`（常驻会话，通过 `permission_policy` 逐次审批）。
- agent 配置、只读与可写 run、stream-json 事件和拒绝语义见上面两份文档。

详见：[references/gofer.md](skills/suga-guide/references/gofer.md)、[docs/usage/gofer-personal-agent.md](docs/usage/gofer-personal-agent.md)

## 观测

```text
suga inspect trace <session> [--turn <id>] [--json]            # 时间线：模型调用、工具、拒绝、计划
suga inspect trace <session> --analyze | --web                 # 循环分析 / 本机网页
suga session list [关键词] [--since 7d] [--agents]              # 会话列表
suga inspect stats [--session <id>] [--json]                   # 调用次数、耗时、token、缓存、成本
suga inspect export <session> | suga data gc --older-than 30d  # 导出 / 清理
suga ps | suga inspect manifest                                # 运行中的 chat / 能力清单
```

- `run --output-format stream-json` 每次模型调用后输出累计 `usage`，重试输出 `retry`，上限收尾时带 `wrap_up`。
- `trace --web` 与 `suga web` 打开同一个网页界面，从会话时间线开始，每次启动生成新的访问 token。
- 诊断日志写在 `$SUGA_HOME/logs/suga-<YYYYMMDD>.log`；`SUGA_DEBUG=1` 强制 debug 并同时写 stderr。

详见：[references/observability.md](skills/suga-guide/references/observability.md)

## 开发

```bash
go test -race ./...     # 单元测试
make smoke-go            # 伪终端端到端 chat 测试（test/ptye2e，Linux 与 Windows ConPTY 同一套）；`make smoke-chat` 是它的别名，并构建 tmp/smoke/suga
go run ./scripts/eval --fake --bin tmp/smoke/suga   # 任务评测，见 scripts/eval/README.md
make build-all          # 交叉编译到 dist/
```

- 评测：多轮任务、`first_call_uncached` 指标、`--probe-prefix` 前缀缓存探测、`--agent omp` 对照，见 [scripts/eval/README.md](scripts/eval/README.md)。
- `cmd/suga` 程序入口；`internal/cli` 每个命令一个文件；`internal/wiring` 组装 provider、工具、skills、提示词与 runner。
- `internal/personal`（回合、分段、交接、事件；`store` 为 SQLite 存储）；`internal/chat` 终端对话；`internal/acpserver` ACP 服务。
- `pkg/agentcore`：应用层之下可复用的各层（内核循环、`llm`、`tools`、`skills`、`memory` 等），不依赖 `internal/*`，见其 [README](pkg/agentcore/README.md)。
- 版本变更见 [CHANGELOG.md](CHANGELOG.md)；设计与计划在 [docs/](docs/README.md)。CI 在 Ubuntu、Windows 上用 Go 1.26 与 stable 测试。
- 旧的控制面（team、cron、orchestrator）保留在 `v0.1.0` 标签。

## 许可证

Suga 使用 [MIT 许可证](LICENSE) 发布。
