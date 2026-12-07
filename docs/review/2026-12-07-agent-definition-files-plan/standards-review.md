# agent 定义文件实施计划 — 规范/治理评审（第 1 轮）

- 评审轴：Standards/Governance
- 轮次：1
- 候选：08ee7cf8（docs/plans/2026-12-07-agent-definition-files-plan.md，Draft 0.1）
- 结论：PASS（无 CORE_BLOCKING；3 条 CORE_CORRECTIVE；4 条 SUGGESTION）
- 方式：只读。依据：semantic payload `LakvNKiD28nV32AkkWJULg`（SR1409、GR104/108/109/110、SR2003/2004、planning-core-rigorous）、同基线 delta 中的 plan-contract / plan-closure / plan 模板 1.3.1、AGENTS.md。`idevstd script validate_document --kind plan` 输出 `ok: true`。

## 合同核对

- 模板头 1.3.1、`Draft 0.1`、修订记录、RIGOROUS/核心目标/scope freeze/review budget（plan:14-17）齐全；暴露度 Full 与设计一致（公开 tag v0.63.0，安全边界相关），两轴 + ledger 2.2.0“第 1 轮全 PASS 即止”与 planning-core-rigorous 一致。
- `host_or_non_offline_action=REQUIRED` 恰一个（plan:33）；人工 Gate 为计划批准、执行请求、外部动作三项（plan:141-143），符合最小集合；push/发版排除。
- 输入与批准证据引用用户原话（plan:37）；D2–D6 来源按设计 M2-1 标注（plan:38）。
- Capability Discovery 三表与列名精确；CAP-01…07 唯一；Rejected 用 `NONE` sentinel。MINIMAL_NEW_MODULE（NEW-01）理由成立：按“直接复用 → 属主扩展 → 新 Module”顺序，skills 解析宽松回退（parser.go:121）不满足未知字段报错，且属 `pkg/agentcore` 内核层（scope 禁改）；`internal/config` 只读 SUGA_HOME（design 事实 2）；收窄规则需单一属主（GR108），属主与生命周期、第二期复用写明。
- GR108：`Resolve` 纯函数在 agentdef，wiring 只填 Options 并在 `applyDisabledTools` 同处过滤，符合。GR110：T2 经 `runCLI`（真实 `RunWithArgs`）覆盖 `run --agent` 与 `agent ls --json`。SR2003：`--agent` 绑定在 `personalOptions` 结构体，`agent ls` 无位置参数，符合。SR2004：沿用 suga `internal/cli` + `internal/wiring` 布局，设计已写理由。
- worktree：主机 job 建 `.worktrees/ad`、容器不建不 prune、容器 git 用 `--git-dir` 而非 GIT_DIR 环境变量（plan:69-70），符合 AGENTS.md 与工作区约定。
- 完成 Gate：≤8 行完成总结 + 一次性 retrospective 提示（plan:162），符合 plan-contract。

## 发现

### PM-1 CORE_CORRECTIVE / 合同缺项 — workspace baseline 不完整
- 证据：plan-contract 要求 Git root、branch、HEAD、`git status --short`、dirty/untracked 归属、expected paths/symbols；plan:68 只写“main 包含 ad9ddffc”。实际 main HEAD 为 08ee7cf8、工作树干净，已有 `.worktrees/bj`、`.worktrees/jv`（他人分支，需声明不触碰）。
- 修法：前置检查补一行 baseline：root `inhere-tools/suga`、branch main、HEAD、status clean、既有 worktree 归属与保护、expected symbols（见规格轴 P-1/P-3/P-5 修正后的站点表）。
- user_visible_effect: false

### PM-2 CORE_CORRECTIVE / 验证合同 — ACP 缺真实环境验证或披露
- 证据：AGENTS.md“ACP 行为的真实模型验证用 `scripts/acpprobe/acp_probe.py`”；plan 模板要求触及真实边界且以 mock 替代时列 real-env 验证或 `UNVERIFIED_REAL_ENV`。T4 只有 acpserver 单测，T6 无 acpprobe。
- 修法：T4 或 T6 加一步主机 acpprobe：选只读 agent → 首个 prompt → 试 `set_mode default` 被拒 → trace 中无写工具；做不到则在交付说明写 `UNVERIFIED_REAL_ENV` 及原因。
- user_visible_effect: false

### PM-3 CORE_CORRECTIVE / GR104 — runtime.go 行数预算不可信
- 证据：plan:71 “runtime.go 只加 Agent 字段一行”，但实现需在 runtime.go 增加 late 白名单、`AgentPrompt` 传入（:684、:852）、`subAgents` 白名单等（规格轴 P-1、P-3）；993 行余量 7 行。完成标准只有 `wc -l ≤1000`，到时超限会在实施中途触发拆分（属 Semantic Amendment 边缘）。
- 修法：计划列出 runtime.go 的改动行清单与上限；若 >6 行，在 T2 前加一个等价拆分步骤（移出一段到新文件，附 characterization/基线回放说明），或把 late 过滤并入已有 helper 调用。
- user_visible_effect: false

### PM-4 SUGGESTION / Capability Discovery 精度
- CAP-01“部分复用分隔写法”意味着复制 skills 的 frontmatter 切分（parser.go:43-67），`duplication_and_lifecycle_risk` 应写明重复约 20 行及不抽公共函数的理由（`pkg/agentcore` 禁改）。CAP-03 标 DIRECT_REUSE，但 `checkNotDecisionModel` 未导出（providers.go:780）：会话经 `Options.Model` 走主模型位检查，`agent ls` 需导出或改记 OWNER_EXTENSION。CAP-06 的位置应为 `internal/wiring/runtime_methods.go:185`。
- user_visible_effect: false

### PM-5 SUGGESTION / 授权与收尾 — worktree 删除不在主机 job 授权清单
- plan:32 主机 job 只列“建 worktree、构建、测试、合并与 make install”，T6 却要“删除 worktree 与分支”。补入授权并写明：主机 job 在 `is-ancestor` 通过后 `git worktree remove` + `git branch -d feat/ad`，容器内不 prune。T6 的 CHANGELOG 核对命令含占位“该节”，写成可执行命令。
- user_visible_effect: false

### PM-6 SUGGESTION / GR109 — Meta 写入错误处理未写
- T3 新写 `Meta["agent"]` 与 `personal_agent_prompt`，属改变用户可见状态；任务书写明写失败返回错误、不得 `_ =` 丢弃。
- user_visible_effect: false

### PM-7 SUGGESTION / 任务验证的运行目录
- plan-contract 要求命令写明运行目录（相对 Git root）。plan:70 统一说明在 `.worktrees/ad`，但 T5 `make smoke-go` 与 T6 主机命令未写 `--cwd`；在各任务验证行标注 `cwd=.worktrees/ad`（主机 job 用相对项目根的 `--cwd`）。
- user_visible_effect: false
