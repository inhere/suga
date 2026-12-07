# 评测匿名盲评设计 规范轴评审

- 评审轴：Standards/Governance
- 轮次：1
- 候选：c6213d73（`docs/design/2026-12-07-eval-blind-judge-design.md` Draft 0.1）
- 结论：PASS（无 `CORE_BLOCKING`；5 条 `CORE_CORRECTIVE` 需在进入计划前修订，其中 2 条 `user_visible_effect: true`）
- 规范来源：IDEV-STD payload（SR1402/1403/1405/1409/1410、GR104/108/109/110、design-contract、design 模板 1.2.0）、仓库 `AGENTS.md`
- 需求来源：issue `suga-3eae`（含 2026-12-07 用户同意的四点）、`local/analysis/2026-10-20-harness2-exploration.md` 3.2 节与第 182 行

## 核对摘要

- 设计合同必需内容：思考模式/核心目标/scope freeze/review budget/停止条件、修订记录、背景与用户可见结果、名词、范围与非目标、事实与证据、方案与架构（含代码组织）、流程、安全数据运维回滚、决策、待确认、Gate 均在；模板头保留。齐全。
- 与用户已同意方向：复用 `suga decide`（D1）、不要理由（非目标）、只比同次 variant（D6）、只作辅助指标不改 PASS/FAIL（背景节）均一致；“失败记 null”被扩大到候选失败，见 M-1。
- SR1403/1410：材料走 stdin 不落 `<out>/judge/`、不改 `results.jsonl` 即时写入，比分析文档原方案更小，合理。deferred（理由、跨次对比、--score、评审产物）合理。`judge_rubric` 与 `--judge-seed` 偏离最小，见 M-2、S-1。
- SR1409：选 Full 并引用用户先例（`2026-11-29-agent-model-param-design.md` Q3→A/D10），保守且自洽；见 S-5。
- GR104：`main.go` 现 806 行，加 3 个参数、校验与一次调用约 +25 行，仍 <1000；`compare.go` 303、`task.go` 502；新 `judge.go` 独立。无超限。
- GR108：判定逻辑集中在 `judge.go`，`main.go` 只注册参数与调用，符合。
- 数据：`judge.jsonl` 字段不含回答原文；材料经 stdin 交给 `decide` 并由其脱敏；回答本已在 `results.jsonl`（`<out>` 默认在已忽略的 `tmp/` 下），无新增敏感落盘。评审器 SUGA_HOME 位置未写明，见 S-3。

## 发现

### M-1 候选运行失败也记 null，偏离已同意的“评审失败记 null”，并让失败的 variant 免于计负
- 级别：CORE_CORRECTIVE；类别：BUG（指标语义）；user_visible_effect: true
- 证据：方案第 5 条与流程图“组内候选全部有回答？否 → winner=null”；用户同意的是“失败记 null”指评审器失败（issue 评论 2026-12-07；分析文档 3.2 节 “selector 或 judge 失败时记 None”）。按现设计，某 variant 崩溃或空回答时整组不计分母，该 variant 的胜率反而不受损。
- 修法：区分两类：评审器失败（退出码 1/2、超时、解析失败）→ null；候选运行失败或空回答 → 该候选仍以 `[无回答]` 参评（或直接判负、其余候选照常比较），并在行内记 `missing: [variant…]`。在决策节写成 D7。

### M-2 `judge_rubric` 目前没有使用方，与同文引用 SR1405 推迟 `--score` 的理由不一致
- 级别：CORE_CORRECTIVE；类别：SR1405/SR1410 扩围；user_visible_effect: true（新增 task.yaml 字段）
- 证据：范围节新增“任务可选 `judge_rubric` 字段”；现有任务无一需要它，设计未点名使用它的任务；同一设计以“无使用方，SR1405”推迟 `--score`。
- 修法：二选一：推迟 `judge_rubric`（列入非目标），或点名第一期会加 rubric 的具体任务并写进验收。

### M-3 事实 4“task.yaml 不进工作区”在仓库模式下不成立，rubric 不泄露没有保证
- 级别：CORE_CORRECTIVE；类别：DATA（评测完整性）；user_visible_effect: false
- 证据：`scripts/eval/repo.go:28` 仓库模式 `archiveRef(ctx, ".", t.Repo.Ref, ws)` 把整棵 suga 树解包进工作区，含 `scripts/eval/testdata/tasks/*/task.yaml`（现有 4 个 repo 任务的 ref 下各有 8–12 个 task.yaml）。现有 ref 早于 rubric 引入，暂不泄露；但 ref 晚于 rubric 提交的新 repo 任务会让 agent 读到所有任务的 rubric。
- 修法：改正事实 4；任选其一写进方案：仓库模式解包后删除工作区内 `scripts/eval/testdata/`，或加载任务时检查 ref 树里不含 `judge_rubric`（含则报错）；加一条测试。若按 M-2 推迟 rubric，则只需改正事实并在 deferred 里注明此前置条件。

### M-4 `judge.jsonl` 写入错误的处理未写明（GR109），且字段清单与 D3 不一致
- 级别：CORE_CORRECTIVE；类别：GR109 / 规格自洽；user_visible_effect: false
- 证据：方案第 6 条列字段不含 `truncated`，D3 却说截断写进该行 `truncated` 字段；全文未说明创建/写 `judge.jsonl` 失败时怎么办（对照 `main.go:263` `results.jsonl` 写失败即返回错误）。
- 修法：写明创建或编码失败即返回错误、退出码非 0（不 `_ =`、不只打印）；评审器失败才记 null。字段清单补 `truncated`。

### M-5 参数校验缺少经真实分发的测试（GR110）
- 级别：CORE_CORRECTIVE；类别：GR110；user_visible_effect: false
- 证据：`scripts/eval` 是 main 包，`run()`（`main.go:136`）直接用全局 `flag` 解析 `os.Args`，现有测试无一经它分发（仅 `runCompare(args)` 有）。D6 新增的参数错误（`--judge` 无/仅 1 个 variant）在测试清单里没有对应项。
- 修法：测试清单加一项：把 `run()` 改为 `run(args []string)` 用 `flag.NewFlagSet`（`main()` 传 `os.Args[1:]`），测试经 `run([]string{"--judge", ...})` 断言 0/1 个 variant 时报参数错误。改动在 main.go 内，仍不超 GR104。

### S-1 `--judge-seed` 不在用户需求内
- 级别：SUGGESTION；类别：SR1405；user_visible_effect: false
- 证据：D2 用途是“位置偏差抽查”，无验收与使用方。
- 修法：第一期种子固定为常量，`--judge-seed` 列 deferred；保留 `order` 字段已足够核对。

### S-2 `--fake` 与 `--judge` 组合、评审器所用二进制未定义
- 级别：SUGGESTION；类别：规格完整；user_visible_effect: false
- 证据：`--judge-config-from` 默认同 `--config-from`，而 `--fake` 时 `--config-from` 为空（`main.go:193`）；未写评审用哪个 suga 二进制。
- 修法：写明评审器用 `--bin` 的二进制；`--judge` 需要非空的评审配置来源，`--fake` 下未给 `--judge-config-from` 时报参数错误。

### S-3 评审器临时 SUGA_HOME 的位置未写明
- 级别：SUGGESTION；类别：DATA；user_visible_effect: false
- 证据：关键流程“与 agent 运行一样新建临时目录”；agent 的 home 在 `<out>/…/home`（`main.go:307`），会复制 `.env`（0600）。
- 修法：写明放在 `<out>/judge-home`（与 agent home 同样在已忽略的 `tmp/` 下、同样 0600 复制 `.env`），不放系统临时目录。

### S-4 打乱结果依赖 `--variant` 参数顺序；D3 截断预算按脱敏前计算
- 级别：SUGGESTION；类别：SR1403/规格精确；user_visible_effect: false
- 证据：D2 声称“同一输入重跑顺序不变”，但打乱输入是 variant 列表，换 `--variant` 顺序映射就变；`decide` 的 32KB 上限是脱敏后计量（`internal/decide/decide.go:29-31`），调用方按脱敏前预算。
- 修法：打乱前按 variant 名排序；D3 注明超限由 `decide` 退出码 2 兜底记 null。也可考虑第一期不截断、超限直接 null（SR1403），截断留待出现真实超限再做。

### S-5 暴露度引用写全路径
- 级别：SUGGESTION；类别：SR1409；user_visible_effect: false
- 证据：“按此前设计 D10 的先例”未给文档；另，本候选只改 `scripts/eval`，不在发布产物内（`Makefile:4` `MAIN_DIR := ./cmd/suga`）。
- 修法：写成 `docs/design/2026-11-29-agent-model-param-design.md` Q3/D10（用户选 A 维持 Full）；不需改档。
