# moejs 调研：suga 的脚本、插件与扩展是否该用它

> 状态：调研笔记（非设计文档，不过文档校验器）；issue `suga-gzib`
> 日期：2026-11-29
> 来源：moejs 仓库 <https://github.com/MoeForge/moejs>（读取时 HEAD `b79dc58`，tag `v0.1.1`）的 README、`README.zh_CN.md`、`docs/guide.zh_CN.md`、`SECURITY.md`、`go.mod`，以及 GitHub API（repo / releases / contributors / issues）。下文 moejs 的事实都出自这些来源；没能确认的标"未核实"。suga 一侧引用本仓库 `文件:行`。

## 1. moejs 是什么

- **定位**：纯 Go 写的 JavaScript 运行时（自研字节码解释器，不是 goja 的 fork），用来"在 Go 程序里运行 JS 插件"，面向"很多个小插件沙箱"（`README.zh_CN.md:7`，仓库描述）。是进程内的库，不是子进程。
- **语言**：ES 模块与经典脚本、class / 私有成员、async/await、生成器、Proxy、BigInt、类型化数组等；`CompileTS` 用类型剥离直接跑 TypeScript（`README.zh_CN.md:63`）。test262 宣称 80,971 通过 / 0 失败、14,268 跳过（`README.zh_CN.md:294`；同一 README 第 16 行写的是 79,385，数字不一致）。没有实现的特性：导入属性、`using`、装饰器、迭代器辅助方法、Temporal、ShadowRealm 等（README "JavaScript 支持"一节、`TODO.md`）。
- **成熟度**：仓库 2026-09-24 创建，最后推送 2026-11-24；共 29 个提交；Star 753、Fork 32、open issue/PR 2 个。release 有 `v0.1.0-alpha.10/11`、`v0.1.0`（11-09）、`v0.1.1`（11-16），但 README 写着"alpha 版本，API 在版本之间可能会变"（`README.zh_CN.md:304`）。主要维护者是 Calcium-Ion（29 个提交里占 20 个），其余 5 人各 1–5 个。模块路径在 alpha.10 之后从 `github.com/Calcium-Ion/moejs` 改成了现在的路径（`README.zh_CN.md:91`）。它的主要宿主是 new-api 的 `pkg/jsplugin`（README 致谢一节）。仓库里没有 `.github/workflows`，CI 和 Windows CI 未核实。
- **许可**：Apache-2.0；内含从 ICU、V8 移植的代码和 Unicode CLDR 数据，嵌入方需要附带 `THIRD_PARTY_NOTICES`（README "许可证"一节）。benchmark 用的 new-api 插件是 AGPL，需要单独下载，不进入依赖。
- **依赖**：只依赖 `github.com/MoeForge/moego v0.1.0-alpha.3`（Base64 / JSON 加速，amd64/arm64 上用 SIMD，`-tags purego` 时是纯 Go），测试用 testify（`go.mod`，`README.zh_CN.md:91`）。不用 cgo，`CGO_ENABLED=0` 可以交叉编译（`README.zh_CN.md:51`）。
- **体积（本次实测）**：Go 1.25.10，linux/amd64，`-ldflags='-s -w'`。空程序 1.5 MB；加 moejs 核心（Compile/Load/Call）8.5 MB，增量约 **7 MB**；再加 `eventloop`+`node`+`webapi` 是 10.0 MB（windows/amd64 是 10.3 MB）。suga 本来就链接了 `net/http`，实际增量应接近核心那 7 MB（未在 suga 上实测）。
- **Windows**：`node:fs` 有 Windows 路径语义、libuv 错误码，以及 `sys_windows.go`、`win32_test.go`（`docs/guide.zh_CN.md:980-1010`）。上面的 windows 交叉编译能通过；运行时行为未核实。
- **性能（自述）**：一次插件调用 6.9 µs（Sobek 14.3 µs）；新建运行时 1.4 µs；加载最大的插件后每个运行时 81 KiB；V8 benchmark v7 得 1,429 分，是 C QuickJS 的 1.35 倍（README "性能"一节，2026-10/11 在 Xeon KVM 上测得）。这些数字没有复测。

## 2. 怎么嵌进 suga

- **进程内**：`moejs.Compile` 编译一次，得到的 `Module` 可以被多个 `Runtime` 加载。一个 `Runtime` 同一时刻只能由一个 goroutine 使用，按池复用，用完调 `ClearInterrupt` / `ReleaseCallData`（`docs/guide.zh_CN.md:13`，README 快速上手）。不同运行时的对象不能互传，只传 Go 值和 JSON，越界时报 `ErrForeign`（`docs/guide.zh_CN.md:242-252`）。
- **宿主函数**：`rt.SetGlobal(name, moejs.NativeFunc(fn))`，签名是 `func(*Realm, Value, []Value) (Value, error)`；Go 的 error 会变成 JS 的 `Error`，宿主函数 panic 之后运行时还能继续用。参数用 `FromGo` / `ParseJSONString` 传入，结果用 `Unmarshal` 写进 Go 结构体（README "和 Go 之间传值"）。
- **异步**：裸 `Runtime` 没有定时器。`eventloop` 包提供 Node 风格的三阶段循环；宿主在别的 goroutine 干活，再通过 `NewPromise` / `settle`、`RunOnLoop`、`Hold` 回到循环兑现结果（`docs/guide.zh_CN.md:596-693`）。`OnIdle` / `OnWake` 可以用来做 CPU 时间预算或共享执行槽位（`docs/guide.zh_CN.md:706`）。
- **沙箱原语**（都是"宿主不给就没有"）：
  - 能力：脚本只看得到 JS 标准库和宿主安装的全局；每个 `import` / `import()` 都要经过宿主的 Importer；`eval` / `new Function` 可以关掉或限制长度；内建对象深度冻结，所有运行时共用一份（SES lockdown 模型）（`README.zh_CN.md:59`，`docs/guide.zh_CN.md:1104-1117`）。
  - 文件系统：`node` 包把路径限制在 `Root` 之内（`os.Root`，Linux 上用 `openat2 RESOLVE_BENEATH`），默认只读，每次访问都过 `Allow(op, path)` 钩子；读进来的内容计入内存上限。没有 stream、文件句柄、`watch`（`docs/guide.zh_CN.md:980-1100`）。
  - 网络：`webapi` 的 `fetch` 只走宿主给的 `http.Client`，不给就全部拒绝；`Allow` 为 nil 时内网、回环和 `169.254.169.254` 都放行，文档要求不可信脚本配主机列表 `webapi.AllowHosts`（`docs/guide.zh_CN.md:793-811`）。
  - 进程：没有 `child_process`，也没有任何执行命令的内建能力（来源里没看到；要执行命令只能由宿主自己注入）。
  - 时间：任意 goroutine 都能调 `Interrupt`，死循环也能停下（`docs/guide.zh_CN.md:57-65`）。内存：`Options.MemoryLimit` 按分配量计数，超限时脚本捕获不到这个错误（`docs/guide.zh_CN.md:67`）。CPU 配额没有直接的原语，只能用 `OnIdle` / `OnWake` 和看门狗自己拼。
  - `SECURITY.md` 的威胁模型：插件做了宿主没授予的事才算漏洞；"宿主函数能读文件，插件就能读文件"。

## 3. 与 suga 各扩展点的契合度

| 扩展点 | suga 现状 | moejs 的增益 | 判断 |
|---|---|---|---|
| 脚本化 hooks | 每个事件跑一次 argv 程序，不经 shell，事件 JSON 从 stdin 传入（`internal/hooks/hooks.go:152-154,220-233`）；配置键 `hooks.command(s)` 受保护（`internal/config/settings_registry.go:286-289`） | 省掉进程启动（Windows 上启动成本更明显）；hook 逻辑可以跟配置放在一起 | **小，且与现有机制重叠**。现在的 hook（例如 continuation_hook）多半要调外部 CLI，JS 里没有 `child_process`，还得由宿主再开一个执行口，这等于又绕回 exec |
| JS 自定义工具 | 工具只要实现 `api.Tool` 的 4 个方法（`pkg/agentcore/api/tools.go:40-45`），通过 `Registry.Register` 注册（`pkg/agentcore/tools/registry.go:72`）；第三方工具目前只能走 MCP（`README.md:143`） | 不用写、不用装 MCP server，单个 `.js/.ts` 就是一个工具；可以只给 workspace 只读 fs 和白名单 fetch；跨平台，不依赖 node | **唯一有实际增益的点**。但它和 MCP 能做的事大量重合，安全分类必须照 MCP 处理（见第 4 节） |
| 随 skills 打包的插件 | skills 是 `SKILL.md` 文本，扫描根里包含 `<workspace>/.agents/skills` 和 `<workspace>/skills`（`README.md:171`）；skill 里的脚本由模型经 `shell_exec` 执行，要走审批 | skill 可以带确定性的 JS 辅助逻辑，不经过 shell | **风险大于增益**。仓库里的 skill 根是不可信来源，绝不能让 skill 自带的 JS 自动注册成工具 |
| 记忆后端 | exec 协议 v1：一次调用一个进程，一行 JSON 进、一行 JSON 出（`pkg/agentcore/extproc/call.go:1-17`），子进程环境去掉凭据（`env.go:5-17`）；`memory.*.command` 受保护（`settings_registry.go:276`） | 能省掉进程启动；要做一个 JS 后端，宿主还得开放 fs/fetch | **没有增益**。exec 协议本来就跟语言无关，调用频率也低，不值得为它引入引擎 |

## 4. 安全模型：脚本工具怎么接进 suga 现有的防线

1. **审批**：脚本工具注册进同一个 `Registry`，外面照常包 `tools.Approval`（`pkg/agentcore/tools/approval.go:32,136`），chat 走 `chatApprover.Decide` 的规则与询问（`internal/wiring/chat_approver.go:128`）。不新开审批旁路。
2. **分类不能自报**：`MetaOf` 对 MCP 工具固定给 `ReadOnly/AgentState=false`、`External=true`，"不能靠名字或声明冒充内建工具"（`pkg/agentcore/tools/meta.go:59-65`）。脚本工具必须同样处理：脚本声明自己只读也不算数。否则它会绕过 `originGuard` 的只读快速通道（`internal/wiring/origin_guard.go:106-110`）。结果是否标 External：只要脚本能用 fetch，或者读 workspace 之外的数据，就按 External 进 `originObserver`（`origin_guard.go:22-27`）；完全离线的纯函数工具可以讨论放宽，但默认按 External。
3. **只读分身白名单**：fork 白名单按名字取 explore 工具集，名单外的调用到不了工具栈（`internal/wiring/subagent.go:351-360,400`）。脚本工具默认不进这个名单，以后也不能通过脚本声明加进去。
4. **受保护配置**：登记脚本的新键（例如 `tools.scripts`）以及它的 fs root / fetch 主机列表 / 内存与超时上限，都要归入 *exec* 组，`Protected: true`（参照 `settings_registry.go:42-53,203,258`），这样会话内的 `suga config set` 改不了它们，改动时也会触发 protected-config 提示（`README.md:101-102`）。
5. **谁能安装**：只认 `$SUGA_HOME` 下、用户在会话外登记的脚本。仓库自带的脚本（`.suga/`、`.agents/`、`skills/`）默认不可信，与可信记忆设计的立场一致：未登记的仓库照旧按外部处理，按 gitRoot 整根登记，worktree 不沿用主仓库的可信（`docs/design/2026-11-26-trusted-memory-backend-design.md:47,77,92-93,101`）。仓库脚本即使登记过，也只放宽"是否加载"，不放宽第 2、3 条。
6. **宿主侧限制**：每次调用都绑定 ctx → `Interrupt`，设置 `MemoryLimit`，关闭 `eval`，Importer 只解析脚本自己目录里的文件；fs 只读并限制在 workspace 内，`Allow` 钩子复用 `tools.read_deny`；fetch 默认不开，开了必须配 `AllowHosts`；不注入任何执行命令的宿主函数。
7. **分层**：引擎适配层放在 `pkg/agentcore/tools/<script>`，只依赖 `api` / `tools`，不能反向依赖 `internal/*`（AGENTS.md 分层规则，`pkg/agentcore/layering_test.go`）。

## 5. 备选方案（各一行取舍）

- **goja / Sobek**：生态最成熟、Go 互操作约定最通用（k6 在用）；按 moejs 自述的测试，调用和内存开销约是 moejs 的 2–3 倍。ES 模块与事件循环要另外拼，这一点未核实。
- **otto**：只支持 ES5、慢，基本处于维护状态（未核实）。不建议。
- **starlark-go**：语法像 Python，执行确定，默认什么 IO 都没有，很适合 hook 和策略这类小逻辑；用户不熟、没有 npm 生态，写不了复杂工具。
- **wazero（WASM）**：零依赖的纯 Go 实现，隔离最强，任何语言都能编译过来；作者要有工具链，宿主 ABI 也要自己设计，对"写个小脚本"来说太重。
- **纯 MCP server**：suga 已经支持，进程隔离，任何语言都行，结果一律按 External，审批路径已经验证过；代价是要部署进程，有协议和启动开销。在当前需求下，它仍然是第三方扩展的默认答案。

## 6. 建议

**结论：暂不引入主干；可选做一次限时 spike（低优先级）。**理由如下。
- moejs 技术上很对路：纯 Go、能力默认全关、有中断和内存上限、TS 可以直接跑。但它才两个月大，自称 alpha，基本靠一个人维护，没有看到 CI，还会给 suga 增加约 7 MB 体积。
- suga 四个扩展点里，只有"JS 自定义工具"有增益，而这块 MCP 已经覆盖；hooks 和记忆后端都已经有跟语言无关的 exec 协议。

**最小 spike**（只在 worktree 里做，不合入主干，不发版）：
1. 在 `pkg/agentcore/tools/script`（暂定名）实现 `jsTool`，满足 `api.Tool`：Name / Schema 来自脚本导出的 `meta`，Execute 调脚本导出的 `run(args)`。每次调用从池里取一个运行时，ctx 结束时 `Interrupt`，`MemoryLimit` 64 MiB，不装 node 和 webapi，只注入一个宿主函数 `readFile`（限制在 workspace 内、只读）。
2. 用一个受保护键（暂定 `tools.scripts`，只认 `$SUGA_HOME` 下的路径）登记一个示例工具，比如 `json_query`。注册后由 `Approval` + `originGuard` 包装，`MetaOf` 对它按 MCP 规则分类。
3. 要验证的内容：审批一定弹询问；在 fork 里调用会被拒绝；死循环超时能停下；超出内存上限能停下；会话内 `config set tools.scripts` 退出码为 2；Windows 主机上 `go test` 通过；记录二进制体积增量和单次调用延迟。用一次反向验证（去掉 MCP 式分类）确认第 2 条的检查会失败。
4. spike 结论只是"是否值得写设计"。真要写设计，至少要等 moejs 出一个非 alpha 版本，或者看到它的 CI 之后再定。

## 待用户回答的问题

1. 有没有"必须进程内脚本、MCP 和 exec 做不到或太重"的具体场景（例如 hook 延迟、Windows 进程启动开销、给 xhen 嵌入用）？没有的话，这个 issue 可以按"不采用，留档"关闭。
2. 如果要做，脚本只允许 `$SUGA_HOME` 登记的来源，还是也允许仓库自带的脚本按 gitRoot 登记（像 `memory.project.trusted` 那样）？
3. 能否接受一个 alpha 依赖加约 7 MB 体积？还是要求放到 build tag 或独立的扩展二进制里？
