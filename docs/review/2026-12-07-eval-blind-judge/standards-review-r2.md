# 评测匿名盲评设计 规范轴评审（纠正确认轮）

- 评审轴：Standards/Governance
- 轮次：2
- 候选：d42251f2（`docs/design/2026-12-07-eval-blind-judge-design.md` Draft 0.2）；对照 c6213d73
- 结论：PASS（无 `CORE_BLOCKING`；新增 1 条 `CORE_CORRECTIVE`，可在计划的测试清单里落实）
- 方式：只读；核对 diff、scripts/eval/main.go、variant_test.go、compare_cmd.go。

## 第 1 轮 CORE_CORRECTIVE 处理核对

- M-1（候选失败记 null）：已处理。D4 只有评审器失败记 null；空回答以 `[无回答]` 参评并记 `missing`，与用户同意的“失败记 null”和分析文档 3.2 节一致。
- M-2（`judge_rubric` 无使用方）：已处理。列入非目标，理由同 `--score`（SR1405）。
- M-3（事实 4 不成立）：已处理。事实 4 更正为仓库模式 `archiveRef` 整树解包（repo.go:24-28 已核实），并作为推迟 rubric 的理由。
- M-4（GR109 与字段不一致）：已处理。`judge.jsonl` 创建/写失败即返回错误；`truncated` 随 D3 不截断一并消失，字段清单自洽。
- M-5（GR110）：已处理。`run(args)` + `flag.NewFlagSet`，经 `run([]string{...})` 测 0/1/9 个 variant 与缺配置来源。影响面小：`run()` 只有 `main()` 一个调用方（main.go:130），`compare` 分支已是 `runCompare(args)`；需把 `flag.Visit`（main.go:167）一并改成 FlagSet 的 `Visit`，其余文件不用全局 `flag`。main.go 806 行加约 30 行，仍 <1000（GR104）。
- 第 1 轮 SUGGESTION S-1/S-3/S-4/S-5 均已采纳（常量种子、`<out>/judge-home`、按名排序、暴露度引用全路径）。版本 0.1→0.2 为语义修订，修订记录逐条对应，状态仍“待人工计划批准”，Gate 文字不授权实施。

## 发现

### M2-1 新增的预检错误分支没有测试（GR110）
- 级别：CORE_CORRECTIVE；类别：GR110；user_visible_effect: false
- 证据：方案 1 新增“`<bin> decide --help` 失败即参数错误”；测试清单只列 0/1/9 个 variant 与缺配置来源。现有 `evalStub`（variant_test.go:157-181）对任何参数都退出 0，不改就测不到预检失败。
- 修法：测试清单加一项：stub 按环境变量让 `decide --help` 退出非 0（模拟旧二进制），经 `run([]string{"--judge", ...})` 断言开跑前报错、未写 `results.jsonl`；正常分支同样经 `run(args)` 覆盖一次。

### M2-2 SUGGESTION — 事实 5 的证据行号与字段分开写
- 证据：事实 5 把成功行和失败行字段写在一起（规格轴 S2-1 详述），且未给 `decideErrorLine` 行号。
- 修法：补 `internal/cli/decide.go:59-65、259-264` 作为失败行出处，便于计划阶段核对。
