# 规范轴评审第 1 轮：评测盲评（eval --judge）实施计划

- 评审轴：Standards/Governance（规范轴）
- 轮次：1
- 候选：`docs/plans/2026-12-07-eval-blind-judge-plan.md` Draft 0.1，commit `4d6a5bec`
- 依据：idevstd payload（SR1108/SR1408/SR1409、planning-core-rigorous、GR104/GR108/GR109/GR110）、仓库 `AGENTS.md`
- 结论：**PASS**（无 CORE_BLOCKING）；1 条 CORE_CORRECTIVE（PM-1），4 条 SUGGESTION。

## 合同核对

- `idevstd script validate_document --kind plan`：`ok: true`，无错误（输出存 WP `tmp/idev-std/rv/bj-plan-validate.txt`）。模板 `plan 1.3.1` 首行保留，状态 `Draft 0.1`。
- 修订记录、思考模式 RIGOROUS（SR1408 计划只能 RIGOROUS，符合）、核心目标、scope freeze、暴露度 Full 与 review budget（ledger 2.2.0、第 1 轮全 PASS 即止、第 2 轮后交用户）齐全，与 planning-core-rigorous 2.2.0 规则一致。
- 完成定义 4 条均可观察；风险与回滚、人工 Gate（含 T4 真实模型调用、不含 push/发版）、可追溯表、完成 Gate 齐全。
- 授权：本地提交默认、push/发版另授权、`host_or_non_offline_action=REQUIRED` 已声明。
- GR104：main.go 806 行，fail-closed 写明超 1000 行移入 `judge.go`。GR109：`judge.jsonl` 写失败报错并有不可写用例。GR110：`run([]string{...})` 用例覆盖预检分支。GR108：评测脚本无装配层，不适用。
- AGENTS.md：worktree 在 `.worktrees/bj`、按任务提交、`goutil/x/assert` 与 `t.Run`、注释、单文件 ≤1000 行均写入任务书约束；主机 Windows `go test` 在 T4。容器内 git 用 `--git-dir` 参数而非 export，测试不带 GIT_DIR 环境，符合。
- 未复核修订披露：设计 ledger 候选为 0.2（`d42251f2`），0.3 四处修订未复核；批准前提交 `1276c811` 的状态行已写“0.3 为纠正确认轮后的未复核修订”，用户原话点名批准“3eae 设计 0.3”，计划风险节逐项列出四处并说明在 T1、T2 实施测试——满足“点名接受未复核修订并批准其 revision”。

## 发现

### PM-1 CORE_CORRECTIVE 合入时的 CHANGELOG 核对步骤不可执行
- 证据：T4“核对 CHANGELOG 已发布小节与 tag 逐字一致”未写哪个 tag、用什么命令；本计划不发版，易被理解为发版检查而跳过或误做。当前最新 tag `v0.63.0`。
- 修法：改为“合并后 `git diff <合并时最新 tag> main -- CHANGELOG.md` 只在 `[未发布]` 小节有增行，已发布小节无改动”，结果写进 `verify.md`。
- user_visible_effect: false

### PM-2 SUGGESTION 基线会立即失效
- 证据：前置检查写“main HEAD 为本计划提交”，评审时 main 已前进到 `d7e5ef59`（另一设计）。
- 修法：改为“main 包含 `4d6a5bec`（`git merge-base --is-ancestor`）”，`git status` 允许项同时容许 `.gofer/tracker/*.jsonl`。
- user_visible_effect: false

### PM-3 SUGGESTION 批准证据引用补全
- 证据：输入节只引 issue `suga-3eae` 的原话；披露位置未引用。
- 修法：补一句“批准前状态行（提交 `1276c811`）已披露未复核修订”，便于 Gate 核对。
- user_visible_effect: false

### PM-4 SUGGESTION 可追溯表缺 D5
- 修法：加一行“D5 deferred → 范围排除节，无任务”。
- user_visible_effect: false

### PM-5 SUGGESTION scope freeze 与设计的表述差异
- 证据：设计 scope freeze 为“`scripts/eval` 与它的 README”，计划加 `CHANGELOG.md`；属仓库惯例（CHANGELOG 已有 30+ 处评测相关条目），不构成扩功能。
- 修法：scope freeze 一句注明“CHANGELOG 为文档惯例，不扩设计范围”。
- user_visible_effect: false
