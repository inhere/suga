# 子 agent 使用 agent 定义 实施计划评审（规范/治理轴）第 2 轮

- 对象：`docs/plans/2026-12-08-subagent-definitions-plan.md` Draft 0.2
- 提交：0ff022cc
- 轴：standards
- 轮次：2（阻断闭合；只核对第 1 轮 PM-1…PM-8 与修订引入的问题，不重新全面评审）

## 第 1 轮发现闭合情况

| ID | 级别 | 状态 | 证据 |
|---|---|---|---|
| PM-1 | CORE_BLOCKING | 已闭合 | 新增 T3b（`internal/chat/render_agents.go`，第 116–123 行），目标 4（第 25 行）、范围（第 32 行）、T4 屏幕断言状态行（第 128 行）、可追溯表第 170 行。设计 0.3 第 17、31、67 行把 chat 进度行列为对外接口面，T3b 在设计范围内。格式差异见 R2-S1 |
| PM-2 | CORE_CORRECTIVE | 已闭合 | T3 增加经 `runCLI` 跑的 `inspect manifest --json` 无定义基线回放用例与有定义用例（第 111 行）；目标 1 命令名已改为 `suga inspect manifest` |
| PM-3 | CORE_CORRECTIVE | 已闭合 | 目标 5、排除项（第 33 行）、T3 加粗“不给 `agent ls` 加任何参数”；Semantic Amendment 条件里列了 `agent ls` 新参数（第 74 行） |
| PM-4 | CORE_CORRECTIVE | 已闭合 | 统一运行目录 `.worktrees/sd`（第 70 行）；T5 写出容器、主机 gofer job（`--cwd`）、`suga run -p`、`acp_probe.py` 的具体命令，参数已与 `scripts/acpprobe/acp_probe.py:258-262` 核对一致 |
| PM-5 | CORE_CORRECTIVE | 已闭合 | 任务验证只保留 focused 用例；包级 `-race` 与 `go vet` 移到波次 1、2 末（第 78–79 行），全量放在 T5，符合 SR1407 和 plan-contract |
| PM-6 | CORE_CORRECTIVE | 已闭合 | baseline 已有 Git root、branch、HEAD `3d62764d`、原样 status 与归属、worktree 开始时须干净、实施基线记入 progress（第 71 行），与当前仓库一致（HEAD 之后只多了计划提交 0ff022cc；tracker 的 M/?? 三项与描述相符） |
| PM-7 | CORE_CORRECTIVE | 基本闭合，余一处不一致 | 表已按设计条目和 D1–D3、Q1/Q2 逐行列出（第 159–176 行）。但第 169 行引用的“T3 run `--resume` 用例”不在 T3 的验证清单里，见 R2-1 |
| PM-8 | CORE_CORRECTIVE | 已闭合 | `dispatchEnv`/`dispatchError` 写明 nil 的含义和输入来源，导出的 `DispatchReasons(workspace, defs) (map[string]string, error)` 写明读配置失败时返回 error；文案走 `s.translator`（已核实 `internal/wiring/subagent.go:64`） |

## 本轮新发现

### CORE_CORRECTIVE

#### R2-1 可追溯表引用了 T3 中不存在的用例（user_visible_effect: false）

- 规则：plan-contract「exact 可追溯性」「每个任务的验证命令/证据」。
- 证据：第 169 行“方案 4 恢复会话按最新文件加载 | T3 | T3 run `--resume` 用例（改定义文件后恢复，schema 反映新内容）”；T3 验证（第 111 行）列了 agent ls、manifest、无 `--agent` 的 run、`--no-project-rules`、`--agent X` 派发 Y、ACP，没有 `--resume` 用例。实施者按任务块执行时会漏掉这一项。
- 处理：把 `--resume` 用例写进 T3 的验证清单（或者把可追溯表改成实际给出的证据）。

### SUGGESTION

- R2-S1 状态行格式：设计方案 5 写的是“chat 进度行与报告页脚显示 `explore · reviewer`”，计划状态行用 `<description> · <name>`（第 25、119 行），页脚仍是 `<type> · <name>`。状态行原本就不显示类型，加上定义名已满足设计“显示用了哪个定义”的结果。建议在计划里写一句这是有意的格式选择，免得验收时被当成偏差。
- R2-S2 T3b 只改 `agentCallDetails` 解析的前台/进度条目。由 task Summary（`"agent: "+description`）生成的条目（`render_agents.go:88` 管理器中的运行任务、`:231-237` summary 模式的结束行）不带定义名。建议写明这两条路径是否也要显示，或明确不显示。
- R2-S3 第 176 行“验收：GR110、runtime.go ≤1000…| 对应任务验证与波次末检查”仍是汇总式，可以拆成单项，各指向具体命令。
- R2-S4 `DispatchReasons` 返回以名字为键的 map，而 `agent ls` 也列 shadowed 同名定义。建议注明 shadowed 行不查这个 map（shadowed 本来就不可派发）。
- R2-S5 基线 7affb2fd 把示例定义移到了仓库 `.suga/agents/`（reviewer/architect/coder），以仓库为 cwd 时它们是项目定义。T1/T3 的“无定义”golden 与基线回放必须用隔离的临时工作区，T3 现写“无定义工作区”，建议点明不得以仓库根为 workspace。

## 结论

PASS（无开放 CORE_BLOCKING；PM-1…PM-8 已闭合，PM-7 余 R2-1 一条 CORE_CORRECTIVE，user_visible_effect: false，不需要纠正确认轮）
