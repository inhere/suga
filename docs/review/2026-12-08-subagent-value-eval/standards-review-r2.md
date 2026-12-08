# 子 agent 价值评测设计：规范/治理轴评审（第 2 轮闭合核对）

- 对象：`docs/design/2026-12-08-subagent-value-eval-design.md`（Draft 0.2）
- 提交：9ac2f129
- 轴：standards
- 轮次：2（只核对第 1 轮 M-1…M-6 是否闭合，及修订是否引入新的阻断或规范违背）

## M-1…M-6 闭合情况

| ID | 结果 | 依据 |
|---|---|---|
| M-1 暴露度 | 闭合 | 改判 Full 并给出正向事实（公开仓库、`release.yml`、`v0.x` tag、`Makefile` 不进产物、`.env` 读入子进程环境、revert 可恢复）；“不涉及凭据”的矛盾已删。Full 不要求本机工具档那一行，合规 |
| M-2 review budget | 闭合 | 改为两轴加 ledger、第 2 轮闭合确认、第 2 轮仍有阻断交用户，与 Full 一致。修订记录与 Gate 均有披露 |
| M-3 事实表述 | 部分闭合（见 N-1） | `trace.go` 现状改写准确（仅 `firstMainCall`/`providerFaultMs`，解析为本期新增）；“T5”改引 `suga-fuqg`；个人约定标明为“维护者做法（非仓库规范）”。但来源引用仍不足以支撑所列字段 |
| M-4 GR110 | 闭合 | 改为“CLI 经真实分发测试”，并写入范围（`compare` 子命令经真实分发测试） |
| M-5 文件规模 | 闭合 | 新解析放 `trace.go` 或 `subagent_metrics.go`，`main.go` 仅字段与调用，并记录 840 行事实 |
| M-6 占位 | 闭合 | 报告名改为 `<完成日期>`；答案核实与 ref 固定已写入任务；成本阈值写为“停下交给用户” |

## 对新增内容的核对

- 新增判据与分级（方案 5）、D4 去盲评、`usage_gap`、`on-hint` 规则、ref 取 `v0.64.0`：均直接服务核心目标（子 agent 价值结论）与 scope freeze 内的评测运行器/报告，不改 suga 本体，不扩大范围；判据事先写定且只按三级表述，属于 SR1405/SR1406 倾向的收敛做法。未发现越权。
- 事实、决策、提案、开放问题仍分节清楚；Q1 为非核心，推荐项明确；Gate 保持“批准不授权实施与真实评测运行”。
- 修订记录 0.2 的摘要较长，但只列语义变化，符合 SR1103。

## 发现

### N-1 CORE_CORRECTIVE（user_visible_effect: false）事实引用的来源不含所列字段

证据：设计“已确认事实”写：model 与工具事件都带 `turn_id`；`agent` 事件 attrs 含 `child_session_id`、`input_tokens`、`cache_read_tokens`、`model`；读/搜事件 `arg` 形如 `path=README.md`，来源为“`suga-fuqg` 2026-12-08 评论”。核对 `gofer issue show suga-fuqg`：该评论只记录会话 ID `sg_gkohc7a2p1mo`/`sg_pmj6vpgghg93`、`agent=reviewer`、`agent_type=explore` 和子会话工具表，没有 `turn_id`（含 model 事件）、`child_session_id`、`arg` 格式。仓库内可核实的只有 `internal/cli/subagent_test.go:171,414` 的 `child_session_id`。方案的回合对齐与复查路径重叠都依赖这些字段，却被写成“已确认事实”。

改法（改文字，不增加范围）：把无来源的字段从“已确认事实”移到“待预跑核实的假设”一行，或补上落盘证据（trace 摘录路径）；并在预跑步骤的核对项里加入“model 事件带 `turn_id`、读/搜事件 `arg` 可取 `path`、`child_session_id` 可读子 trace”，缺失则按文中既有降级（回合写 null）处理。该项不改变方案与用户结果。

## 结论

CORE_BLOCKING：0。CORE_CORRECTIVE：1（N-1，user_visible_effect: false）。SUGGESTION：0。M-1、M-2、M-4、M-5、M-6 闭合，M-3 余一处来源措辞（N-1）。修订未引入新的阻断或规范违背；N-1 按 ledger 规则不触发新一轮，可在批准前顺手改文字。

PASS
