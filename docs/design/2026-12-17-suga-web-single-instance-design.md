<!-- template_id: design; template_version: 1.2.0 -->
# suga web 单实例、后台运行与 status/stop 设计

> 状态：Draft 0.1 / 待人工计划批准
>
> 关联 issue：suga-evne

## 修订记录

| 版本 | 日期 | 作者 | 摘要 |
|---|---|---|---|
| 0.1 | 2026-12-17 | suga | 初稿：默认单实例复用运行记录 `web.json`，保留显式 `--addr` 多开；新增 `-d/--daemon` 后台运行与 `web status`、`web stop` 子命令 |

> 仅语义变化递增版本；纯 identity/provenance/元数据纠正沿用原版本，并在 Git/进度记录中留痕。

## 思考模式与范围

- 思考模式：`RIGOROUS`。
- 核心目标：让 `suga web` 默认只保留一个可达实例，减少误开多个进程导致同一批会话分散在不同宿主；能后台启动，并能查看运行状态、按现有 Ctrl-C 语义正常停止。
- scope freeze（本设计只覆盖）：
  - 默认单实例：`<SUGA_HOME>/run/web.json` 运行记录、进程锁、复用与陈旧记录处理；
  - 显式 `--addr` 仍可启动独立实例，不读写默认运行记录；
  - `suga web -d`/`--daemon` 后台启动；
  - `suga web status`、`suga web stop [--force]` 及支撑它们的本机管理接口；
  - [docs/usage/web.md](../usage/web.md)、README 中对应的启动、退出和安全说明。
- review budget：最多 2 轮（发现、确认）。第 1 轮无 `CORE_BLOCKING` 即可结束；第 2 轮仍有 `CORE_BLOCKING` 时停止并交用户决定。
- 停止条件：用户确认本设计后才进入实施计划；计划获批前不实施。
- 暴露度：`Full`。suga 是公开仓库并有 release 流水线与版本 tag；本项把访问 token 持久化到磁盘并新增可请求进程退出的本机管理接口，属于新增/改变凭据处理，不满足 SR1409 的本机工具档或低暴露度条件。

## 背景与目标

现在的 `suga web`：

- 每次启动绑定 `127.0.0.1:0`（随机端口），生成新的访问 token；没有运行记录，连续执行多次会留下多个进程，并且每个进程都能托管会话。
- 只有 `[session]`、`--addr`、`--no-open` 参数，是占住终端的前台进程；没有后台运行。
- 退出依赖 Ctrl-C：没有运行中的网页回合时一次退出；仍有回合时先提示，再按一次才停止回合并退出。

用户可见目标：

1. 直接运行 `suga web`（或带会话选择器）时，如果本 `SUGA_HOME` 已有可达实例，不再启动第二个，而是复用该实例并打开浏览器；带会话参数时直接打开该会话。
2. 运行 `suga web -d` 时后台启动并立即返回，打印访问地址；日志写入 suga 的日志文件，Windows 不闪出控制台窗口。
3. `suga web status` 显示是否运行、pid、地址、托管会话数与运行中回合数。
4. `suga web stop` 正常停止服务：有回合在运行时先提示、不直接杀进程；`--force` 等价于再按一次 Ctrl-C。
5. 显式 `suga web --addr 127.0.0.1:<port>` 仍启动一个独立实例，作为明确的多开方式；不占用默认实例的记录。

用户已确认的方向：

- 访问 token 保存在本机磁盘上的 `web.json`，权限只给当前用户读写；
- 保留 `--addr` 显式多开。

## 名词

- 默认实例：由 `suga web`（不带 `--addr`）启动，受 `web.json` 与进程锁管理的单实例。
- 显式实例：带 `--addr` 启动的独立实例，不读写 `web.json`，不被 `web status`/`web stop` 管理。
- 运行记录：`<SUGA_HOME>/run/web.json`，保存默认实例的 pid、监听地址、随机 token、启动时间。
- 进程锁：`<SUGA_HOME>/run/web.lock` 上的操作系统独占锁，保证同一时刻只有一个默认实例在启动或运行。
- 就绪文件：`suga web -d` 父进程传给子进程的一次性文件，子进程写入实际访问 URL，父进程读取后删除。
- 停止控制器：`internal/web` 中统一处理前台 Ctrl-C 与 `web stop` 请求的规则；无非强制请求、强制请求两种。
- 托管会话数：本进程当前托管（`web_self`）的会话数量；运行中回合数指正在执行的网页回合数量。

## 范围与非目标

范围内：

- `internal/cli`：`web` 命令增加 `-d/--daemon`，新增 `status`、`stop` 子命令；默认实例的启动、复用、运行记录、进程锁、后台启动与就绪等待。
- `internal/web`：增加本机管理接口 `GET /api/admin/status`、`POST /api/admin/stop`，以及复用现有 `serveWeb` 退出流程的停止控制器。
- 相关测试与 [web 使用文档](../usage/web.md)、README 中英文启动/退出说明更新。
- 修改 [suga web 设计](2026-12-11-suga-web-design.md) 中“不做守护进程”的非目标，仅放开本设计范围内的后台运行。

非目标：

- 不做系统服务、开机启动、supervisor/自动重启、跨机器或远程访问；
- 不做多用户、权限体系或反向代理；仍只监听回环地址；
- 不按工作目录分实例；单实例范围是当前 `SUGA_HOME`；
- 不改变 `web_other` 宿主语义、投递、接管与 `suga send`；
- 不改变 `suga inspect trace --web` 的行为：它仍是独立前台页面，不写 `web.json`，不被 `status`/`stop` 管理；
- 不对 `web.json` 中的 token 额外加密，不清理浏览器已保存的 token；
- 不提供按 pid 强杀的回退；即使 `--force` 也走进程内正常关闭流程。

## 已确认事实与规范

- 当前 `suga web` 的选项是 `--addr`（默认 `127.0.0.1:0`）与 `--no-open`，参数为可选 `session`；实现见 `internal/cli/web.go`。当前无法区分“默认空端口”与“用户显式传 `--addr`”。
- 每次 `NewServer` 生成 32 字节随机 token，地址为 `http://127.0.0.1:<port>/#/...?t=<token>`；token 在 URL hash 中。现有文档 [web.md](../usage/web.md) 声明 token 不写入 suga 的文件，本设计会改变这条约定并同步更新文档。
- 所有 `/api/*` 请求都经过 Host、token、Origin、请求体上限校验（`internal/web/server.go`）；管理接口沿用同一中间件链，不另开口子。
- 当前退出规则在 `serveWeb`：命令上下文结束（第一次 Ctrl-C）时若 `RunningTurns() > 0`，打印提示并用 `webInterruptChan` 等待第二次中断；否则立即停止。`Server.Serve` 关闭 HTTP 服务并等待网页会话关闭，最多两次 10 秒超时。
- 日志由 `wiring.SetupLogging` 按 `log.*` 配置写入 `<SUGA_HOME>/logs/suga.log`（默认按天文件、按大小滚动），所有进程共用该文件；`suga web` 服务端日志已只记录不含 token 的监听地址。
- 现有 [suga web 设计](2026-12-11-suga-web-design.md) 的非目标包含“不做 `suga web` 的守护进程”；本次仅修改这一条的范围。
- `os.Chmod` 在 Windows 上不能表达用户 ACL；`web.json` 位于用户目录下的 `SUGA_HOME` 时继承仅当前用户的权限，与现有 `sessions.db`、配置文件处于同一权限边界。Unix 下显式使用目录 `0700`、文件 `0600`。

## 总体方案

### 1. 默认单实例：运行记录 + 进程锁 + 存活探测

- `suga web` 的 `--addr` 默认值改为空；空值表示默认单实例，非空值表示用户显式指定地址、启动独立实例。
- 默认实例启动前打开 `<SUGA_HOME>/run/web.json`，格式：

```json
{
  "version": 1,
  "pid": 12345,
  "addr": "127.0.0.1:43123",
  "token": "<64位十六进制>",
  "started_at": "2026-12-17T02:30:27Z"
}
```

- 使用 `<SUGA_HOME>/run/web.lock` 的操作系统独占锁覆盖启动与整个进程生命周期：
  - 拿不到锁：说明另一个默认实例正在启动或运行。读取 `web.json` 并用 token 探测 `GET /api/admin/status`，最多等待一小段启动窗口；探测成功即复用，探测失败则报错说明已有实例正在启动或记录不可用。
  - 拿到锁：当前进程是唯一启动者。此时 `web.json` 若存在只能来自上次异常退出，视为陈旧记录，直接重新写入；不需要删除旧会话或清理历史。
- 复用时的页面路径：先把 `session` 选择器解析为完整会话 id（解析失败直接报错，不打开浏览器）；用 `web.json` 的地址与 token 组装 `http://127.0.0.1:<port>/#/?t=<token>` 或 `#/s/<id>?t=<token>`；`--no-open` 时只打印地址。
- 新实例流程：监听绑定成功后原子写入 `web.json`（同目录临时文件 `0600` 后替换），再打印/打开地址；服务正常退出时删除 `web.json`，锁随进程退出释放。
- 权限：Unix 下创建 `run` 目录 `0700`、`web.json` `0600`；Windows 使用 `SUGA_HOME` 继承的用户私有 ACL，不额外实现 ACL 设置。

### 2. 后台运行：`-d/--daemon`

- `suga web -d [session] [--no-open]` 先按单实例规则判断：已有可达默认实例则直接复用并打开页面，不再拉子进程；否则拉起脱离当前终端的子进程。
- 子进程仍是同一个 `suga` 可执行文件执行 `web`（带同样的 `--no-open` 与已解析的会话 id），通过环境变量标记为后台子进程并接收一次性就绪文件路径；子进程不再重复后台派生。
- 平台启动方式：
  - Windows：进程创建标志使用 `CREATE_NO_WINDOW`，不闪控制台窗口，也不附着父控制台。
  - Unix/macOS：`Setsid` 脱离会话；标准输入输出不占终端。
- 子进程日志走现有的 `wiring.SetupLogging`（`<SUGA_HOME>/logs/suga.log`）；父进程与子进程都不把 token 写入日志。子进程不自动打开浏览器，由父进程在拿到就绪信息后打印地址（带 token）并按 `--no-open` 决定是否打开浏览器。
- 父进程等待子进程写入就绪文件（实际地址与 token/URL）或退出：成功则打印地址、打开浏览器并立即返回；超时或子进程提前退出则报错，不留下半启动状态。若就绪失败，应清理本次就绪文件并报告日志位置。
- `-d` 仅用于默认实例；显式 `--addr` 多开仍前台运行（见决策 D4），避免出现后台运行且无法被 `status`/`stop` 找到的孤立实例。

### 3. `web status`、`web stop` 与管理接口

- `GET /api/admin/status`（需要本机 token，沿用 Host/Origin 校验）返回：

```json
{
  "pid": 12345,
  "addr": "127.0.0.1:43123",
  "hosted_sessions": 2,
  "running_turns": 1,
  "started_at": "2026-12-17T02:30:27Z"
}
```

- `POST /api/admin/stop` 请求体 `{"force": false|true}`，调用停止控制器：
  - 没有运行中的回合：接受停止，返回 `200`，服务开始正常关闭；
  - 有运行中的回合且 `force=false`：不接受，返回 `409`（错误码 `turns_running`，消息带运行中回合数），服务继续运行；
  - `force=true`：接受停止，开始关闭所有网页会话并退出。
- 停止控制器是唯一规则入口：前台第一次 Ctrl-C 等价于 `force=false`，第二次 Ctrl-C 等价于 `force=true`；`web stop` 对应发非强制请求，`web stop --force` 发强制请求。这样三条入口的提示和关闭顺序一致。
- `suga web status`：读取 `web.json` 并探测 `/api/admin/status`。运行中打印 pid、地址（不含 token）、托管会话数、运行中回合数；记录陈旧或不存在时打印未运行（陈旧记录不删除，留给下一次启动覆盖）。
- `suga web stop`：读取 `web.json`，先请求 `force=false`；返回 `200` 后等待服务退出（轮询 status 直到不可达/记录消失，上限覆盖正常关闭超时），成功后打印已停止；返回 `409` 时打印“还有 N 个会话在运行，再按一次 Ctrl-C 停止并退出”的等价提示，提示用户使用 `suga web stop --force`，本次不停止。服务已不在时作为幂等结果返回。
- 显式 `--addr` 实例不写 `web.json`；`status`/`stop` 只针对默认实例，找不到时按未运行处理。

## 架构

代码组织（均在 suga 内，不新增对外包）：

| 位置 | 职责 |
|---|---|
| `internal/cli/web.go` | `web` 命令树：保留默认前台 serve，新增 `-d/--daemon`、`status`、`stop` 子命令；区分默认 `--addr` 空值与显式地址 |
| `internal/cli/web_instance.go` | `web.json` 读写与原子替换、`web.lock` 进程锁、存活探测、复用/新建判断、管理接口 HTTP 客户端、就绪文件 |
| `internal/cli/web_daemon_windows.go`、`internal/cli/web_daemon_other.go` | 后台子进程的派生参数、stdio 处理、Windows `CREATE_NO_WINDOW`、Unix `Setsid` |
| `internal/web/api_admin.go` | `/api/admin/status` 与 `/api/admin/stop` 的处理与 DTO；注册到已有的 token/Host/Origin 中间件链 |
| `internal/web/server.go`（及同包辅助文件） | 停止控制器：前台 Ctrl-C 与 HTTP 管理接口共用；暴露托管会话数、运行中回合数、停止决定 |
| `internal/cli/web_test.go` 等 | 单实例、陈旧记录、权限、多开隔离、status/stop、后台启动与两平台行为测试 |
| [docs/usage/web.md](../usage/web.md)、README | 更新启动、后台、状态、停止、token 存储与安全说明 |

归属理由：单实例文件、进程锁与子进程派生属于 CLI/进程生命周期，放 `internal/cli`；HTTP 管理接口与停止规则依赖服务器内部状态，放 `internal/web`。`internal/web` 不导入 `internal/cli`，依赖方向保持现有分层。

## 关键流程

### 启动默认前台实例

1. 解析可选 session 选择器（失败即返回非零，不启动服务）。
2. 尝试获取 `web.lock`；拿不到则读 `web.json` 并探测 status，成功则按会话路由打印/打开地址并退出。
3. 拿到锁后覆盖陈旧 `web.json`，在 `127.0.0.1:0` 绑定监听并启动服务器。
4. 原子写入 `web.json`，打印带 token 的地址并按 `--no-open` 决定是否打开浏览器。
5. Ctrl-C 走停止控制器：无运行中回合立即关闭；有回合则先提示，第二次中断请求强制关闭。退出时删除 `web.json` 并释放锁。

### 复用已有实例

1. `suga web [session] [--no-open]` 探测 `web.json` 对应服务器可达。
2. 没有会话参数时路径为 `/`；有参数时解析并校验完整会话 id，路径为 `/s/<id>`。
3. 用记录中的 token 组装完整 URL，打印并在允许时打开浏览器；不创建新监听，不生成新 token。

### 后台启动

1. `suga web -d ...` 先走复用检查；已有实例时直接复用。
2. 没有实例时父子进程同可执行文件，父进程传后台标记与一次性就绪文件路径；子进程在平台分离配置下启动服务器，成功后写入就绪信息。
3. 父进程读取就绪信息，打印 URL/打开浏览器后退出；子进程继续运行并把日志写入 suga 日志文件。子进程退出时清理 `web.json`。

### status 与 stop

- `status`：读记录 → 带 Bearer token 请求 `GET /api/admin/status` → 输出 pid、地址、托管会话数、运行中回合数；不可达则输出未运行。
- `stop`：读记录 → 带 Bearer token 请求 `POST /api/admin/stop {force}` → 200 时等待关闭完成；409 时打印运行中回合提示并保留服务；`--force` 时跳过确认直接请求强制关闭。

## 安全、数据、运维与回滚

- **凭据**：`web.json` 含本机访问 token；Unix 目录/文件权限为 `0700`/`0600`，Windows 依赖 `SUGA_HOME` 的用户目录 ACL。该权限边界与现有 `sessions.db`、模型配置一致；不加密存储。token 不写日志，只写入终端输出 URL、一次性就绪文件（读取后删除）和 `web.json`。进程退出后旧 token 失效。
- **管理接口**：只注册在已有的受保护 `/api/*` 链上，仍需 Bearer token、合法回环 Host；POST 带跨源 Origin 会被拒绝；请求体沿用 1MB 上限。没有新增无认证端口。
- **数据**：不改会话数据库结构，不迁移历史会话；只有 `run/web.json` 与锁文件。
- **运维**：陈旧 `web.json` 或不完整就绪文件不影响下次启动；`web status/stop` 以 HTTP 可达为准，不按 pid 杀进程；`stop --force` 仍等待会话关闭最多现有超时，不做 `TerminateProcess`。后台进程日志进入现有 suga 日志文件。
- **回滚**：删除本次新增的 `run/web.json`/`web.lock` 兼容路径与启动逻辑即可回到原前台行为；旧版本启动的 `suga web` 不会读取新记录，升级瞬间可能并存，重启一次即可收敛。实现期间保留现有 `--addr` 前台路径与 `inspect trace --web`。
- **安全核对清单（SR1301）**：鉴权——管理接口复用 token/Host/Origin 中间件；注入——无 SQL/命令拼接，运行记录是结构化 JSON；秘密——token 不写日志、权限受限；入参——`force` 布尔与 session 选择器校验；资源归属——单实例按 `SUGA_HOME` 隔离。

## 决策

- **D1：运行记录放在 `<SUGA_HOME>/run/web.json`，记录 pid、地址、token、started_at，Unix 用 `0700/0600` 权限。** 这样复用时能直接打开带 token 的页面，`status`/`stop` 也能认证调用本地管理接口；用户已确认接受 token 落盘。
- **D2：默认单实例以 `SUGA_HOME` 为范围，用操作系统文件锁保证并发启动唯一性，并用 HTTP status 探测判断记录是否存活。** 不按 cwd 分实例，避免同一用户在不同目录开多个默认实例。
- **D3：显式 `--addr` 保留多开，且不读写 `web.json`。** 作为明确的多开方式，同时不覆盖默认实例；`status`/`stop` 只管默认实例。
- **D4：`-d/--daemon` 只用于默认实例；`--addr` 多开仍前台运行。** 这样后台实例都有 `web.json` 可查询和停止，不产生无法管理的孤立进程；如需后台多开再扩展独立命名实例。
- **D5：`web stop` 默认非强制，`--force` 等价第二次 Ctrl-C；`--force` 仍是进程内正常关闭，不按 pid 强杀。** `status/stop` 共用同一 HTTP 管理接口和停止控制器。
- **D6：`inspect trace --web` 不纳入单实例与 `status/stop`。** 保持原有独立时间线页面行为，避免改变既有命令语义。

## 待确认事项

- 无核心未决项；请用户确认本设计及 D1–D6 后进入 plan 阶段（尤其确认 `stop` 用 `--force` 作为第二次确认、`-d` 不与 `--addr` 同用是否可接受）。

## 结论与人工计划 Gate

本设计确定默认单实例复用、显式 `--addr` 多开、`-d` 后台运行、`web status`/`web stop` 与统一停止控制器的边界和流程，不授权直接实施。请确认设计后，经 gofer 流程进入计划阶段；计划获批后再实施并验证。
