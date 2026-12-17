<!-- template_id: plan; template_version: 1.3.1 -->
# suga web 单实例、后台运行与 status/stop 实施计划

> 状态：Draft 0.1 / 待人工计划批准

## 修订记录

| 版本 | 日期 | 作者 | 摘要 |
|---|---|---|---|
| 0.1 | 2026-12-17 | suga | 初稿：按设计 Draft 0.3 拆分 host 停止封口、web 停止门与管理接口、CLI 单实例/后台/status/stop、文档与回归验证四个任务 |

> 仅语义变化递增版本；纯 identity/provenance/元数据纠正沿用原版本，并在 Git/进度记录中留痕。

## 思考模式声明

- 思考模式：`RIGOROUS`。
- 核心目标：按已批准设计实现 suga web 默认单实例复用、`-d` 后台运行、`status`/`stop` 与覆盖所有回合启动入口的停止门，保持 `--addr` 显式多开与普通 `web_other` 行为。
- scope freeze：只改 `internal/host`、`internal/web`、`internal/cli` 与相关文档；不新增对外包、不改存储结构、不改前端和 `inspect trace --web` 的单实例/管理归属。
- review budget：本计划不新开内容评审轮；任何改变任务范围、接口或验收的发现回到 plan review 和人工计划批准。
- 停止条件：计划获批前不实施；方案若出现新的 Semantic Amendment 立即停止，不自行扩围。

## 目标与完成定义

完成定义（用户可见结果）：

1. `suga web [session]` 默认单实例：同一 `SUGA_HOME` 已有可达实例时复用并按会话选择器打开页面；没有实例时启动并在 `<SUGA_HOME>/run/web.json` 写运行记录；陈旧记录由持锁启动覆盖。
2. 显式 `suga web --addr <loopback>` 仍启动独立实例，不读写 `web.json`；`--addr` 默认值为空，用于区分显式地址。
3. `suga web -d/--daemon` 后台启动默认实例，父进程打印 URL（按 `--no-open` 决定是否打开浏览器）后返回；Windows 使用 `CREATE_NO_WINDOW`，Unix 使用 `Setsid`；日志沿用 suga 日志文件。
4. `suga web status` 显示是否运行、pid、地址（不含 token）、托管会话数、运行中回合数；`suga web stop` 遵循两次 Ctrl-C 语义：默认非强制，有运行中或已排队未启动工作时提示并返回非零，`--force` 才强制关闭。
5. `stopping` 状态覆盖 HTTP 写接口、`loopFront.Intercept`/`TakeFollowUp` 和 host 投递入口：`suga send`/会话 socket 投递与已排队输入不能启动新回合并收到明确错误；停止完成以 `web.json` 删除且 `web.lock` 可获取为准。
6. 现有浏览、对话、普通 `web_other` 投递/接管、`inspect trace --web` 行为不变；文档同步，单元测试与跨平台构建通过。

## 范围、排除项与授权

范围内：按 [设计 Draft 0.3](../design/2026-12-17-suga-web-single-instance-design.md) 实现 host 停止封口、web 停止门与管理接口、CLI 单实例/后台/status/stop、文档更新和回归测试。

- 代码范围：`internal/host`、`internal/web`、`internal/cli`。
- 文档范围：[docs/usage/web.md](../usage/web.md)、[README.md](../../README.md)、[README.zh-CN.md](../../README.zh-CN.md)、旧设计 [suga web 设计](../design/2026-12-11-suga-web-design.md) 的取代说明。
- 排除项：不改 `suga inspect trace --web` 的归属；不改会话存储结构或迁移数据；不改前端页面；不做远程访问、系统服务/开机启动/自动重启、非回环监听、pid 强杀；不改变普通运行期的 `web_other` 投递、接管和 `suga send` 语义。
- 授权边界：本计划获批后才实施；实现时只做本任务范围内本地修改和原子本地提交，不 push、不 tag、不发布、不部署、不发外部消息；不合并无关 dirty 工作。

- `host_or_non_offline_action=NOT_APPLICABLE`

## 输入与批准证据

- 设计：[suga web 单实例、后台运行与 status/stop 设计](../design/2026-12-17-suga-web-single-instance-design.md) Draft 0.3（提交 `e60e72ac`；历史提交 `a7d42d43`、`8cf6fd2f`）。
- 设计批准证据：用户回复“批准设计”；gofer 工作项 `w-e4e3fe4d86` 日志 `stage approve: review approved by human:default`（review 步转 plan）。
- 评审历史：第 1 轮 `job-20261217-111434-d3485a2f` rework，第 2 轮 `job-20261217-112128-e65cd652` rework；阻塞项已分别合入设计 0.2、0.3；评审轮次用尽后 Draft 0.3 经用户人工批准。
- 负责 issue：`suga-evne`；工作项：`w-e4e3fe4d86`；gofer plan：`plan-2612171243-2586dc`。

## Capability Discovery

### Capability decisions

| capability_id | required_capability | searched_candidates | direct_reuse | thin_adapter_or_owner_extension | decision | proven_gap | duplication_and_lifecycle_risk |
|---|---|---|---|---|---|---|---|
| CAP-01 | 单实例进程互斥锁与用户私有目录 | `internal/personal/process/lock.go`、`lock_unix.go`、`lock_windows.go` 已有 OS 文件锁与 `secureDir`；stdlib 排他创建锁有陈旧锁风险 | `process.AcquireSessionLock(runDir, "web", 0)` 复用现有 OS 锁、`secureDir` 与 `ErrSessionLocked` | `internal/cli/web_instance.go` 封装获取、探测与等待窗口 | DIRECT_REUSE | none | 复用现有进程锁与私有目录保护，不复制锁原语、不新增锁格式或锁模块 |
| CAP-02 | 本机管理接口、停止控制器与网页退出流程 | `internal/web/server.go`、`api_chat.go`、`hosts_release.go` 已有 token/Host/Origin 中间件、`Server.Serve`、`hostTable.closeAll`、`RunningTurns` | 复用现有 HTTP 中间件、关闭超时、宿主表与流控制 | 新增 `internal/web/stop.go`、`api_admin.go`，并在 `loop_front.go`/`input.go` 原位扩停止门与准入计数 | OWNER_EXTENSION | none | 在同一 web 包扩展停止控制器和管理接口，不新建 HTTP 服务或第二套退出流程 |
| CAP-03 | 停止时封住 socket 投递与排队输入 | `internal/host/inbox.go`、`delivery.go`、`close.go` 已有 `Inbox.DiscardQueued`、`ErrSessionClosed`、`ErrDiscarded`；`internal/host/loop.go` 有 `Intercept`/`TakeFollowUp` 回合边界 | 复用 `Inbox.DiscardQueued`、`Inbox.Settle` 与现有错误/警告 | `internal/host/seal.go` 增加 `Session.SealInputs` 与 `PendingInputs`，`loop.go` 结算被拒绝投递批次；web 停止门调用 | OWNER_EXTENSION | none | 只在既有 host 投递队列与循环加最小封口入口，不复制队列、不新增调度器 |
| CAP-04 | 后台进程派生与日志 | `internal/wiring/logging.go` 的 `SetupLogging` 与 `<SUGA_HOME>/logs/suga.log`；stdlib `os/exec`/`syscall.SysProcAttr`；`golang.org/x/sys/windows` 已在 go.mod；`internal/cli/web.go` 已有浏览器与 serve 入口 | 复用 `os.Executable()`、现有日志配置、`openBrowser` 与 `serveWeb` | `internal/cli/web_daemon.go`、`web_spawn_windows.go`、`web_spawn_other.go` 包装平台启动参数与轮询 | THIN_ADAPTER | none | 只包装平台 `SysProcAttr` 与父子轮询，不新建 supervisor 或服务管理模块 |
| CAP-05 | CLI 命令形态与测试入口 | `internal/cli/web.go` 的 `capp.Cmd` 叶子命令、`web_test.go` 的 `runCLIAsync`/stub `openBrowser`、goutil assert | 复用 `capp` 叶子命令回调、`runCLIAsync` 与现有测试夹具 | `internal/cli/web.go` 按保留字手工分派；`web_instance.go` 组织记录与 status/stop | DIRECT_REUSE | none | 不引入新的 CLI 框架，不改变 `suga web [session]` 形态 |

### New module candidates

| candidate_id | capability_id | proposed_module | searched_candidates | direct_reuse_gap | thin_adapter_or_owner_extension_gap | proven_gap | unique_owner_and_lifecycle | deletion_or_merge_handling |
|---|---|---|---|---|---|---|---|---|
| NONE | none | none | none | none | none | none | none | none |

### Rejected new tools

| rejected_candidate | capability_id | deletion_test_and_reason |
|---|---|---|
| NONE | none | none |

## 前置检查与 fail-closed 条件

- 工作目录：仓库根 `inhere-tools/suga`（相对 `<WP>`）；运行命令均在仓库根执行。
- workspace baseline（起草时）：Git root `inhere-tools/suga`，branch `main`，HEAD `e60e72ac`（相对 `origin/main` ahead 4）；`git status --short` 唯一 dirty 为 `.gofer/tracker/issues.jsonl`（含 `suga-evne` 及已有 `suga-20i0`/`suga-lrqy` 跟踪变更；preserved unrelated dirty，代码/文档提交不得整文件暂存它）。
- expected paths/symbols：见 T01–T04；计划证据包括 `internal/host.SealInputs`/`PendingInputs`、`internal/web.stopController` 与 `api_admin`、`internal/cli.webRunState`/`acquireWebLock`/`spawnWebDaemon`/`status`/`stop`。
- 依赖与环境：Go 1.26.0（go.mod 为 go 1.26.0）；不新增 `go.mod` 依赖（`golang.org/x/sys` 已在 go.mod）；Linux 容器使用 Go 1.26；内存受限时使用 `-p 2` 并把长输出写入 `tmp/`。
- 每个任务开始前重查 `git status --short`；若出现新的 unrelated dirty 命中本任务文件，停止并按 ownership conflict 处理，不覆盖或 stash。
- fail-closed：读到的 `web.json` 版本不是 1、字段缺失或 token 格式不合法时不得覆盖活实例，报“运行记录不可用/版本不兼容”；拿不到锁且启动窗口内探测不到 status 时必须失败而非启动第二实例；无法创建或保护 `run` 目录、无法写 `web.json`、或无法封口任何托管会话时必须返回错误，不宣称已进入 `stopping`；没有停止门覆盖的路径不得接受停止。

## 波次与依赖

- Wave 1（T01）：host 停止封口接口。无前置依赖。
- Wave 2（T02）：web 停止控制器、停止门、管理接口与退出流程。依赖 T01。
- Wave 3（T03）：CLI 单实例、status/stop 与 `-d` 后台启动。依赖 T02。
- Wave 4（T04）：文档更新、旧设计取代说明和回归验证。依赖 T03。
- 包级/全量检查集中在“完成 Gate 与剩余工作”，各任务只跑最小 focused 验证；需要时在 Wave 边界重跑受影响包一次。

## 任务

### T01 host 停止封口接口

- 文件: `internal/host/seal.go`（新增）、`internal/host/session.go`、`internal/host/inbox.go`、`internal/host/deliver.go`、`internal/host/loop.go`、`internal/host/seal_test.go`（新增）
- 动作: 为 `host.Session` 增加 `SealInputs() (discarded int)` 与 `PendingInputs() int`：`SealInputs` 在 `s.mu` 下置 sealed 标志，拒绝后续 `Deliver`/`EnqueueDelivery`（返回现有 `personalprocess.ErrSessionClosed`）与 `Submit`（`DispositionRejected`），调用现有 `inbox.DiscardQueued()` 结算排队投递并返回丢弃数；`PendingInputs` 返回 Inbox 中已接收未取走的投递数。修改 `loop.go`：当 `Intercept` 返回 `Handled`/`Quit` 且 `res.Batch` 非空时，通过 `Inbox.Settle(res.Batch, nil, false)` 结算失败，避免停止时已取出的投递静默丢失；不改普通运行期投递、接管与关闭警告语义。
- 验证: 运行目录 `inhere-tools/suga`：`go test ./internal/host -run 'TestSessionSealInputs|TestLoopRefusedBatchSettles'`
- 完成标准: 新增测试覆盖 sealed 后新投递被拒绝、排队投递失败结算、已取出的 batch 在 `Intercept` 拒绝时结算；`go test ./internal/host` 在 Wave 1 末通过。
- 依赖: 无

### T02 web 停止控制器、停止门与管理接口

- 文件: `internal/web/stop.go`（新增）、`internal/web/api_admin.go`（新增）、`internal/web/server.go`、`internal/web/errors.go`、`internal/web/api_chat.go`、`internal/web/loop_front.go`、`internal/web/input.go`、`internal/web/hosts.go`、`internal/web/hosts_release.go`、`internal/web/api_admin_test.go`（新增）、`internal/web/stop_control_test.go`（新增）
- 动作: 在 `internal/web/stop.go` 实现 `stopController`（`running`/`stopping` 状态与临界区）和 `Server.RequestStop(force bool) (accepted bool, pending int)`。pending 包含：运行中/`waiting` 回合、控制器 `admitted` 回合启动计数、各托管会话的未读行/follow-up/`starting` 数、host `PendingInputs()`；`force=false` 且 pending>0 时返回 `409 turns_running` 并保持 `running`；否则原子切 `stopping` 并同步调用 `hostTable.sealAllForStop()`：设置 `hostTable.closed`，关闭/拒绝所有托管会话的 loopFront 输入队列与 host 投递（调用 T01 的 `SealInputs`），不等待 SessionEnd 或锁释放。`loopFront.Intercept`/`TakeFollowUp` 在同一临界区检查状态并登记/释放 `admitted`：`stopping` 时不产生回合（`Intercept` 返回不运行回合，`TakeFollowUp` 返回 false）。HTTP 写接口 `handleCreateSession`、`handleMessage`、`handleTakeover`（以及会打开/续接会话的路径）在 stopping 时返回 `409`，错误码新增常量 `stopping`（`errors.go`）。新增 `GET /api/admin/status` 返回 pid、addr、hosted_sessions、running_turns、started_at；`POST /api/admin/stop` 接受 `{force:bool}`，按上述规则返回 200 或 409，重复 stopping 幂等 200。管理接口走现有 token/Host/Origin 中间件；handler 先写响应，停止控制器异步触发 `Server.Serve`/`closeAll` 关闭流程，不在 handler 内同步 `Shutdown`。暴露 `RequestStop`/等待关闭接口供 T03 接入前台 Ctrl-C。
- 验证: 运行目录 `inhere-tools/suga`：`go test ./internal/web -run 'TestAdminStatusStop|TestStopControl|TestStopGate|TestStoppingRejects|TestLoopFront|TestHostTable'`；必须包含命名测试 `TestAdminStatusStop`（status 字段与 stop 200/409）、`TestStopControlPendingInputs`（运行/排队输入计数与 force）、`TestStopGateCoversSocketAndQueuedInput`（封口后 socket 投递/Host 队列不再开回合并结算错误）、`TestStoppingRejectsWebWrites`（create/message/takeover 返回 409 stopping）。
- 完成标准: 上述测试通过；stopping 状态下 HTTP、loopFront、host 投递均无新回合并返回明确错误；停止接受与 pending 检查在同一临界区；`go test ./internal/web` 在 Wave 2 末通过。
- 依赖: T01

### T03 CLI 单实例、status/stop 与后台启动

- 文件: `internal/cli/web.go`、`internal/cli/web_instance.go`（新增）、`internal/cli/web_daemon.go`（新增）、`internal/cli/web_spawn_windows.go`（新增）、`internal/cli/web_spawn_other.go`（新增）、`internal/cli/web_instance_test.go`（新增）、`internal/cli/web_daemon_test.go`（新增）、`internal/cli/web_test.go`
- 动作: (1) `webCommandOptions.addr` 默认改空；`--addr` 非空为显式实例，不读写 `web.json`；`web` 仍为 `capp` 叶子命令，回调在启动服务前按第一个位置参数 `status`/`stop` 手工分派（保留字优先；会话选择器恰为保留字时要求完整 id），新增 `--force` 与 `-d/--daemon`（仅 stop 接受 `--force`；`-d` 与 `--addr` 同用报错）。(2) `web_instance.go`：`<SUGA_HOME>/run/web.json` 记录 `version=1`、pid、addr、token、started_at；同目录临时文件 `0600` 后原子替换，目录保护复用 `process.AcquireSessionLock` 的 `secureDir`；删除前校验 pid/token 属于自己。以 `process.AcquireSessionLock(runDir, "web", 0)` 实现非阻塞互斥；拿不到锁时在可注入的启动窗口（默认 10s）内循环重读 `web.json` 并用 Bearer token 探测 `/api/admin/status`；拿到锁时把已有记录视作陈旧新建。`web status` 读记录并探测，输出 pid、地址（不含 token）、hosted_sessions、running_turns，未运行或陈旧退出 1。`web stop [--force]` POST `/api/admin/stop`；200 后等待 `web.json` 删除且 `web.lock` 可获取（可注入的 30s 上限），409 打印提示并返回非零；不可达/记录缺失按未运行幂等返回；所有错误信息不得包含 token；探测客户端禁用外部代理。(3) 默认前台实例：`NewServer` 绑定 `127.0.0.1:0` → 写记录 → 输出 URL/打开浏览器（`--no-open` 跳过）→ `Serve`；退出/失败 defer 清理自己的记录。前台 Ctrl-C 调 `RequestStop(false)`，拒绝时打印现有提示并等待 `webInterruptChan` 第二次信号后 `RequestStop(true)`。显式 `--addr` 与 `inspect trace --web` 保持原有独立前台行为且不写 `web.json`。(4) `web_daemon.go`/`web_spawn_*.go`：`web -d [session] [--no-open]` 先复用检查；否则父进程解析完整会话 id，用同一 `os.Executable()` 派生 `web` 子进程（环境变量后台标记，子进程不带会话参数、不自动打开浏览器、不打印 URL；日志走现有 `SetupLogging`）；Windows 设 `CreationFlags: CREATE_NO_WINDOW`，非 Windows 设 `Setsid: true`，stdin/stdout/stderr 置空设备；父进程轮询 `web.json`+status 最多 15s；子进程提前退出时先最终探测，已有实例可达按复用成功，否则终止自己派生的子进程并报错；并发启动时未抢到锁的子进程确认现有实例可达后以 0 退出。(5) 用 `runCLIAsync` 经真实 `capp` 分发测试命令形态；注入 `openBrowser`、`webInterruptChan`、启动窗口/派生过程变量，避免测试启动浏览器或真实常驻进程；平台文件包含编译期平台检查。
- 验证: 运行目录 `inhere-tools/suga`：`go test ./internal/cli -run 'TestWebInstance|TestWebStatusStop|TestWebDaemon|TestWebCommandLeafDispatch|TestWebCommand'`。另做真实进程边界验证（SR1402.1）：构建临时二进制后用临时 `SUGA_HOME` 执行 `web -d --no-open`、`web status`、`web stop`，确认记录/地址/pid、日志落 suga 日志且停止后 `web.json` 与锁释放；若某平台无法自动化该步骤，在交付报告写明 `UNVERIFIED_REAL_ENV` 及复现命令。
- 完成标准: 上述测试通过；默认单实例、陈旧记录、启动窗口、显式多开隔离、status/stop、daemon 并发与超时路径均有测试；命令形态经真实 capp 入口覆盖。
- 依赖: T02

### T04 文档更新与回归收尾

- 文件: [docs/usage/web.md](../usage/web.md)、[README.md](../../README.md)、[README.zh-CN.md](../../README.zh-CN.md)、[suga web 设计](../design/2026-12-11-suga-web-design.md)
- 动作: 更新 [docs/usage/web.md](../usage/web.md) 的启动/后台/status/stop/安全/退出说明：默认单实例复用与 `web.json`、显式 `--addr` 多开不写记录、`-d` 不与 `--addr` 同用、`web stop [--force]` 与两次 Ctrl-C 语义、token 落盘与权限/Windows ACL 边界、陈旧记录/启动窗口、stopping 后 `suga send`/排队输入行为；更新中英文 README 的 suga web 快速示例（默认复用、`-d`、`--addr`、`status`/`stop`）；在旧 [suga web 设计](../design/2026-12-11-suga-web-design.md) 的“不做守护进程”非目标旁加取代说明并链接本设计，其他已批准正文不改。复核文档中不再保留“token 不写入文件”的错误描述。
- 验证: 运行目录 `inhere-tools/suga`：`git diff --check`；如旧设计文档改动涉及结构校验，运行 `idevstd script validate_document --kind design docs/design/2026-12-11-suga-web-design.md`；人工复核 [docs/usage/web.md](../usage/web.md) 与中英文 README 的新增示例和实现一致。
- 完成标准: 文档三处均描述默认单实例、`-d`、`status`/`stop`、`--addr`、token 存储和停止门语义；中英文一致；`git diff --check` 通过；旧设计有明确取代链接。
- 依赖: T03

## 回滚与恢复

- 每个任务按功能点原子提交，只暂存该任务拥有的精确文件；`.gofer/tracker/issues.jsonl` 的既有 dirty 不属于任何代码提交 owner，不整文件暂存。
- 恢复点：实施前 HEAD `e60e72ac`；撤回单个任务用局部 revert/新 commit，不执行 `git reset`、`git checkout -- <他人路径>` 或 stash 共享工作区。
- 运行记录回滚：删除本进程创建的 `<SUGA_HOME>/run/web.json` 并关闭 `web.lock`；旧版本 suga 不读取该记录即可恢复原前台行为；不需要删除会话库或历史会话。
- 失败时保留已验证 commit 和日志，停止当前 Wave，记录首个失败命令/边界，不把未完成状态写成完成。

## 人工 Gate

- 设计已获用户批准（Draft 0.3）；本实施计划生成后先获用户明确计划批准；当前请求只授权计划编制，不授权实施。
- 实施阶段默认仅限仓库内本地修改与原子本地提交；不包含 push、tag、release、部署、数据迁移、外部消息或硬件操作。
- 若实施中发现新增 CLI/Schema/Module 或改变停止门覆盖范围、验收、风险或授权边界，按计划合同的 Semantic Amendment 停回设计与评审，不自行扩围。

## 可追溯性

| 需求/决策 | 任务 | 验证 |
|---|---|---|
| 默认单实例、web.json、锁与启动窗口（设计 D1/D2/D7） | T03（依赖 T02 管理 status 接口） | T03 `TestWebInstance*`、`TestWebCommandLeafDispatch`、`TestWebCommand` |
| status/stop、两次 Ctrl-C 语义与完成判定（D5/D8/D9） | T02 + T03 | T02 `TestAdminStatusStop`/`TestStopControlPendingInputs`/`TestStopGateCoversSocketAndQueuedInput`/`TestStoppingRejectsWebWrites`；T03 `TestWebStatusStop*` 和真实进程检查 |
| 显式 `--addr` 多开不写记录（D3） | T02 + T03 | T03 `TestWebInstance*` 多开隔离/记录不变；T02 管理接口只服务默认实例 |
| `-d/--daemon` 与平台行为（D4） | T03 | `TestWebDaemon*`、平台编译、真实进程检查 |
| host 停止封口与 socket 投递（CAP-03、D8/D9） | T01 + T02 | `TestSessionSealInputs`、`TestLoopRefusedBatchSettles`、`TestStopGateCoversSocketAndQueuedInput` |
| 文档与旧设计取代说明 | T04 | `git diff --check`、文档复核、旧设计 validator |
| 全量回归 | 完成 Gate | 下方包级/全量与跨平台命令 |

## 完成 Gate 与剩余工作

完成 Gate（全部满足才可标记完成）：

- 运行目录 `inhere-tools/suga`：`go fmt` 后 `go test ./internal/host ./internal/web ./internal/cli` 通过；受影响包边界测试在 Wave 末通过。
- 运行目录 `inhere-tools/suga`：主机 Windows 上 `go test -p 2 ./...` 通过；用主机 Docker 的 Linux Go 1.26 对改动包 `go test -race -p 2 ./internal/host ./internal/web ./internal/cli`，并以 `GOOS=linux go build ./cmd/suga`、`GOOS=windows go build ./cmd/suga` 验证平台构建（内存受限时降低并行度、输出落 `tmp/` 并检查完整退出码）。
- 真实进程边界检查：用临时 `SUGA_HOME` 运行 `web -d --no-open` → `web status` → `web stop`（以及有 pending 输入时 `web stop` 拒绝、`web stop --force` 关闭）；确认 `web.json` 与 `web.lock` 清理、日志写入 suga 日志；无法执行时在交付说明写 `UNVERIFIED_REAL_ENV` 及复现命令。
- 文档检查：`git diff --check`、旧设计 validator（如改动），[docs/usage/web.md](../usage/web.md) 与中英文 README 和实现一致。
- 完成 Gate 后执行 `gofer stage done w-e4e3fe4d86`；剩余工作为不 push/tag/release、不对前端或 `inspect trace --web` 新增范围。完成摘要（≤8 行）记录：主旨、最终状态、自主决策、commit 数量与区间、耗时、剩余项。
