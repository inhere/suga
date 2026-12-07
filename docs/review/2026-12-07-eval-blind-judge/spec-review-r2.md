# 评测匿名盲评设计 — 规格/可执行性评审（纠正确认轮）

- 评审轴：Spec/Executability
- 轮次：2
- 候选：d42251f2（docs/design/2026-12-07-eval-blind-judge-design.md，Draft 0.2）；对照 c6213d73
- 结论：PASS（无 CORE_BLOCKING；新增 1 条 CORE_CORRECTIVE，可在写计划时一并修正）
- 方式：只读；核对 `git diff c6213d73 d42251f2`、scripts/eval/*.go、internal/cli/decide.go、internal/decide/decide.go；在 /tmp 构建当前 suga 实测 `decide --help` 与超限材料。

## 第 1 轮 CORE_CORRECTIVE 处理核对

- S-1（截断切坏 UTF-8）：已处理。D3 改为不截断、超限记 null；实测 40KB 材料 `decide --json` 退出 2，stdout 一行 `{"error":"...state is 40011 bytes after redaction, the limit is 32768","code":2,...}`，可判为评审器失败。
- S-2（k>8）：已处理。方案 1 开跑前校验 2..8。
- S-3（`--fake` 与评审配置来源）：已处理。`--fake` 下必须显式 `--judge-config-from`。
- S-4（运行出错判据）：已处理。只有评审器失败记 null；事实 3 写明不能用 `r.Error`（main.go:396-400 `stats:` 前缀已核实）。残余语义见 S2-3。
- S-5（二进制、cwd、预检）：已处理。用 `--bin` 的 decide；预检 `<bin> decide --help` 可行：当前构建退出 0，`tmp/smoke/suga`（12-02 旧版）输出 `input not exists command "decide"` 退出 1。cwd 与 `isolatedEnv(<out>/judge-home)` 可行，`o.out` 已 `filepath.Abs`（main.go:206）。
- S-6（对照源材料）：已处理。判定顺序改为“对照任务提示词中的要求”，限制写进 README。
- S-7（事实 4）：已处理。事实 4 已更正，`judge_rubric` 推迟。

## 发现

### S2-1 CORE_CORRECTIVE / DATA — 事实 5 把失败输出写成成功输出的字段，方案 5 / D3 要记的 `reason` 在失败时不存在
- 证据：失败时 stdout 是 `decideErrorLine{error, code, api, fallback, ms}`（internal/cli/decide.go:59-65、259-264）；`choice/decided_by/probs/reason/threshold_checked/in_tokens/out_tokens` 只在成功的 `decide.Result` 中（internal/decide/decide.go:101-114）。实测超限输出无 `reason`。
- 问题：按设计实现会把失败行解析进成功结构，`judge.jsonl` 的 `error` 拿到空的 `reason`，超限、无可用模型等原因丢失；也可能把解析失败误判。
- 修法：事实 5 分写成功行与失败行两种字段；方案 5 / D3 改为“失败时 `error` 记 decide 失败行的 `error` 与 `code`，`api/fallback/ms` 照记”；测试的 stub 失败分支按失败行格式输出。
- user_visible_effect: true（`judge.jsonl` 的 `error` 内容）

### S2-2 SUGGESTION — 评审 home 在开跑前建好
- 证据：设计只规定预检 `decide --help`；`writeConfig` 读不到 `config.yaml` 才报错（scripts/eval/main.go:614-617）。
- 修法：预检阶段就用同一复制函数建 `<out>/judge-home`，`--judge-config-from` 下缺 `config.yaml` 时在跑任务前报错，免得全部任务跑完（已花费）后才每组失败。

### S2-3 SUGGESTION — “崩溃的 variant 计负”与半截回答不一致
- 证据：回合出错时 `r.Answer` 取最后一个已有回答（main.go:385-391），不为空，不会进 missing。
- 修法：D4 改成“空回答以 `[无回答]` 参评；中途出错的 variant 以已有回答参评”，或把 `runErr` 也计入 missing；二选一写明。
