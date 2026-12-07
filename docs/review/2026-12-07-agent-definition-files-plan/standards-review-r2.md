# agent 定义文件实施计划 — 规范/治理评审（第 2 轮）

- 评审轴：Standards/Governance
- 轮次：2（confirmation）
- 候选：4b428520（docs/plans/2026-12-07-agent-definition-files-plan.md，Draft 0.2）
- 结论：PASS（无 CORE_BLOCKING；第 1 轮 PM-1…PM-7 均已处理；1 条 CORE_CORRECTIVE；1 条 SUGGESTION）
- 方式：只读。依据：semantic payload `LakvNKiD28nV32AkkWJULg`（SR1408/SR1409、GR104/108/109/110）、delta 中 plan-contract 与模板 1.3.1、AGENTS.md；对照 `git diff 08ee7cf8 4b428520` 与主仓库 main。

## 第 1 轮发现核对

- PM-1 关闭：baseline 写明分支、含 ad9ddffc 与计划提交、未跟踪项、既有 worktree 归属与不触碰（plan:69）；expected symbols 由 CAP 表与 runtime.go 行清单给出。
- PM-2 关闭（形式上）：T4 加主机 acpprobe 与 `UNVERIFIED_REAL_ENV` 披露；可执行性见 PM2-1。
- PM-3 关闭：runtime.go 改动行清单 ①–③，上限 996，超出先做纯移动提交（:949-993 → `runtime_helpers.go`，现有测试为 characterization）；runtime.go 现 993 行、`runtime_helpers.go` 不存在，方案可行。清单漏项见规格轴 P2-3（落在回退范围内，不阻断）。
- PM-4 关闭：CAP-01 写明约 15 行相似代码与不共用理由；CAP-03 改 OWNER_EXTENSION 并导出薄包装；CAP-06 位置更正为 runtime_methods.go:185。
- PM-5 关闭：授权清单含 acpprobe 与合入后删除 `.worktrees/ad`、`feat/ad`；CHANGELOG 核对命令可执行（最新 tag v0.63.0，小节标题 `## [0.63.0] - …` 与 sed 模式匹配，`[未发布]` 在其上方不参与比较）。
- PM-6 关闭：任务书约束写入 GR109“错误一律返回，不用 `_ =`”，并在 T4 Meta 写入处重申。
- PM-7 关闭：统一声明所有验证命令在 `inhere-tools/suga/.worktrees/ad` 下运行；主机 job 按工作区约定用相对 `--cwd`。
- 修订未扩围：新增内容都对应第 1 轮发现，scope、排除项、人工 Gate、`host_or_non_offline_action=REQUIRED` 未变；修订记录 0.2 一行列出全部来源（SR1408 范围冻结成立）。

## 发现

### PM2-1 CORE_CORRECTIVE / 验证合同 — acpprobe 不能选 agent，任务未列探针改动
- 证据：`scripts/acpprobe/acp_probe.py` 只有 `--model`、`--scenario prompts|lifecycle` 等参数，`session/set_config_option` 仅在 lifecycle 场景切 `model`（acp_probe.py:212、:239-255）；T4（plan:111-113）要求“选一个只读定义发写文件请求”，但文件清单无 acp_probe.py，按现脚本无法在首个 prompt 前设 `agent`。
- 修法：T4 文件加 `scripts/acpprobe/acp_probe.py`（如可重复 `--config-option agent=reviewer`，在第一个 prompt 前发送），并写探针命令与断言（拒绝、trace 无写工具执行）；或明确本期按 `UNVERIFIED_REAL_ENV` 交付并给原因。
- user_visible_effect: false

### PM2-2 SUGGESTION / baseline 时点
- main 已前进到 5f14d1ce（`feat/bj` 合入，`.worktrees/bj` 已移除），评审报告已在 4b428520 中提交，plan:69 的“未跟踪”“既有 bj”描述已过时。开工时按 plan-contract 重记一次 baseline（HEAD、status、现存 worktree），不需为此改版本号。
- user_visible_effect: false
