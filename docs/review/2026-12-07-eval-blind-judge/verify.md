# 盲评实施验证（suga-3eae T4）

- 主机 job：`job-20261207-165812-1ca72ab9`（2026-12-07），构建 `dist/suga-bj.exe`（feat/bj 0d23153d），配置来源为用户 SUGA_HOME。
- variant：va = `opencode-go/deepseek-v4.1-flash`，vb = `openai-codex/gpt-6.2-sol`（只覆盖 model）。

| 任务 | va | vb | judge.jsonl | 打乱顺序 | 评审 |
|---|---|---|---|---|---|
| readonly-research | pass 20.9s | pass 17.7s | 1 行，winner=va，p(c1)=0.69 | c1=va c2=vb | systemone，1224ms |
| edit-config | pass 57.9s | pass 38.2s | 1 行，winner=va，p(c2)=0.81 | c1=vb c2=va | systemone，1101ms |

- compare.md：出现“盲评胜率”列（va 1 / 1，vb 0 / 1）与“评审 api 分布：systemone 1”行；results.jsonl 字段未变。
- judge-home 运行后已删除（含复制的 .env，不入库）。
- Windows `go test ./scripts/eval/...` ok；staticcheck 无输出（rc=0）。容器 `go test -race ./scripts/eval/...` 由实施者跑过通过。
- 结论：达到计划 T4 验收。样本只有 2 组，胜负不作模型优劣结论。
- 合入 main `5f14d1ce`（is_ancestor=0）。CHANGELOG：相对 `v0.63.0`，[0.63.0] 及更早小节逐字一致，增行只在 [未发布]。
