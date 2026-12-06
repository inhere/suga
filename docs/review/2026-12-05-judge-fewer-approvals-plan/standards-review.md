# 实施计划评审：用判断模型减少不必要的审批（规范轴，第 1 轮）

- 评审对象：`docs/plans/2026-12-05-judge-fewer-approvals-plan.md` Draft 0.1，commit `d9b8402c`
- 轴：规范轴（中央开发规范计划合同 / plan-closure / plan 模板 1.3.1，仓库 `AGENTS.md`，工作区约定）
- 轮次：1
- 思考模式：RIGOROUS；范围：只评计划是否符合规范，不扩大到设计重审
- 结论：**PASS_WITH_CORRECTIONS**：无开放 `CORE_BLOCKING`；`CORE_CORRECTIVE` 4 条（S-1～S-4），`SUGGESTION` 5 条（S-5～S-9）
- 机器校验：`idevstd script validate_document --kind plan <plan>` → `ok: true, errors: []`

## 已核对且符合的项

- 模板首行、`Draft 0.1` 状态、修订记录；思考模式 RIGOROUS、核心目标、scope freeze、review budget（两轴两轮）与停止条件独立声明。
- Capability Discovery 三表 heading、列名、`CAP-xx` 键、`NONE` sentinel 合规；`host_or_non_offline_action=REQUIRED` 恰有一个，落在“范围、排除项与授权”中。
- 每个任务五项齐全，依赖成波次；focused 命令在任务内，全量（`go test -race ./...`、staticcheck、`make smoke-go`、Windows `go test ./...`）在完成前 T7 各一次，符合 SR1407 与计划合同。
- 人工 Gate 为计划批准、当前执行请求、外部动作（本计划无 push/发版）三项，符合最小集合。
- 回滚与恢复点（分支丢弃、revert、先改配置再回退版本）与设计一致。
- AGENTS.md：chat 记忆询问路径有 ptye2e 场景（T4）+ `suga inspect trace --json` + 反向验证；`make smoke-go` 执行整个 `./test/ptye2e/` 包，新场景自动纳入（Makefile 146–147 行）；真实判断模型评测（T6）覆盖“真实模型验证”；Windows 经主机 job。
- 设计范围一致性：`BindableAsker.Bound()` 对应设计第 7 点“chat 的 asker 增加探测接口”（`BindableAsker` 是 chat 唯一 asker，chat 只在有终端时 Bind，见 `internal/chat/chat.go:478`，故 `Bound()` 等价于“能询问”）；`memory_judge` 独立事件对应设计范围第 4 项；都没有静默扩大。`Bound()` 不引入新 import，不违反 `pkg/agentcore` 不依赖 `internal` 的分层。
- 主机脚本 `tmp/suga-nb/mkwt.ps1`、`tmp/decide-eval/probe/run.ps1` 均存在；`feat/nf` 为 `a9840364`，基于 v0.63.0。

## 发现

### S-1 `runtime.go` 已 988 行，“增删不超过 15 行”可能突破 1000 行上限

- 类别：CORE_CORRECTIVE（项目规范 GR104 / AGENTS.md“单个 go 文件 ≤1000 行”）
- 处置：修订计划
- 证据：`wc -l internal/wiring/runtime.go` = 988；T3 完成标准只限“增删不超过 15 行”，且 T3 还要在 `RuntimeOptions`（同文件 118–200 行附近）加内部字段、加 `bindOrigin` 调用与挂载条件，净增 13 行以上即超限。
- 建议修法：T3 完成标准改为“`runtime.go` 净增后 ≤1000 行”，并写明超出时的去向（例如挂载判断与内部字段移到 `memory_judge.go` 的一个 helper，`runtime.go` 只留一行调用；或先把一段现有逻辑按职责移出，作为单独提交）。T7 加一条 `wc -l` 检查。

### S-2 设计范围里的 schema 同步在计划中缺失

- 类别：CORE_CORRECTIVE（可追溯性：设计范围第 1 项列出“schema”，无任务承接）
- 处置：修订计划
- 证据：设计“范围”1 列 `schema`；`schema/config.schema.json:599-606` 的 `write_tainted` 枚举为 `ask/deny/allow`，由 `make schema`（`TestConfigSchemaUpToDate -update-schema`）生成。T2 文件、动作、验证均未提到；T2 的 `-run` 也不含 `TestConfigSchemaUpToDate`，会拖到 T7 全量才失败。
- 建议修法：T2 文件加 `schema/config.schema.json`，动作加“`make schema` 重新生成”，验证 `-run` 加 `ConfigSchemaUpToDate`；可追溯表“配置 judge”一行补 schema。

### S-3 合入 `feat/nf`（decide 客户端复用）没有在本计划内追溯与授权

- 类别：CORE_CORRECTIVE（计划合同“无法追溯的任务不得进入范围”；范围与授权边界）
- 处置：修订计划
- 证据：计划“输入”称本计划在 `feat/nf` 之上开分支，T7“主机 `-F` 合并 `feat/jf`（含 `feat/nf`）到 main”。`a9840364` 只改 `internal/wiring/decide.go`、`decide_judge_cache*.go`、`docs/usage/decide.md`、CHANGELOG，与记忆判断无代码依赖；设计 0.3 未包含它，可追溯表也没有对应行。其授权来自 issue `suag-5qb4` 2026-12-05 13:54 评论“下一批做 1+2（decide 耗时…）”，计划未引用。
- 建议修法：二选一并写入计划：①在“输入与批准证据”引用该授权，加一行可追溯（“decide 客户端复用 → T7 → 全量验证 + `decide_judge_cache_test.go`”），说明 CHANGELOG 未发布小节会同时含两项；②或改为先单独合入 `feat/nf`，本计划改从 main 开分支，去掉无关依赖。

### S-4 缺少 Full 计划进入 COMPLETE 时的完成总结要求；派活任务书缺项目规范约束

- 类别：CORE_CORRECTIVE（计划合同“完成 Gate 和剩余工作处理”必需内容；AGENTS.md 编码与测试规范；工作区派活约定）
- 处置：修订计划
- 证据：
  - “完成 Gate 与剩余工作”未写非 SUPMODE Full 计划在 progress 写 ≤8 行完成总结（主旨、最终状态、自主决策、commit 数与区间、耗时、剩余项），也未写一次性 retrospective 提示。
  - 计划第 82 行把 T1、T3 派给 sonnet 子 agent、T2/T4/T5 派给 suga job，但未写任务书必须带的约束：`github.com/gookit/goutil/x/assert` 断言与同方法多用例 `t.Run()`（AGENTS.md、SR2002）；关键逻辑加注释；文件 ≤1000 行；`pkg/agentcore` 不得依赖 `internal`（T3 改 `pkg/agentcore/tools/asker.go`，但验证命令只跑 `./pkg/agentcore/tools/`，不跑 `pkg/agentcore/layering_test.go`）；禁止无关重排/删注释；suga job 禁 `web_fetch`、放开 `go.mod/go.sum`；`--sync` 不起空等后台任务。
- 建议修法：完成 Gate 加完成总结与 retrospective 一句；“波次与依赖”加“派活任务书必含”清单（上列各项），T3 验证加 `go test -count=1 -run Layer ./pkg/agentcore/`。

### S-5 验证命令的运行目录相对工作区根而非 Git root

- 类别：SUGGESTION
- 证据：各任务写 `cd inhere-tools/suga/.worktrees/jf && …`；计划合同要求“命令写明运行目录（相对 Git root）”。
- 建议修法：统一写“运行目录：`.worktrees/jf`（相对 Git root）”，命令里去掉工作区前缀。

### S-6 人工 Gate 未点明 T6 用主机真实凭据调用外部判断模型、发送脱敏真实样本

- 类别：SUGGESTION
- 证据：T6 按 `run.ps1` 加载真实配置（含 `.env` 凭据）调用 provider，并把 15 条脱敏真实记忆样本发给模型；设计已批准该做法，但计划 Gate 只写“本计划不含 push 与发版”。
- 建议修法：Gate 第 3 条补一句“T6 使用已有凭据调用 `models.decision`，真实样本只在 `tmp/`、脱敏，随计划批准授权；不新增或改动凭据”。

### S-7 新增公开方法的 fail-closed 边界可写得更完整

- 类别：SUGGESTION
- 证据：fail-closed 只列“改 `pkg/agentcore/memory` 公开类型”为 Semantic Amendment；T3 在公开包 `pkg/agentcore/tools` 新增 `Bound()`（设计允许）。
- 建议修法：写明“除 `BindableAsker.Bound()` 外，对 `pkg/*` 公开 API 的任何新增或改动 → Semantic Amendment”，并在 CHANGELOG 未发布小节记一笔（xhen 经 SDK 可见）。

### S-8 Windows ConPTY 下的 ptye2e 场景未列入

- 类别：SUGGESTION
- 证据：AGENTS.md 说明 ptye2e 是 Linux 与 Windows ConPTY 同一套；T7 只在容器跑 `make smoke-go`，主机只跑 `go test ./...`（不带 `ptye2e` tag）。
- 建议修法：T7 主机 job 加 `go test -tags ptye2e -count=1 -run MemoryJudge ./test/ptye2e/`，或写明不跑的理由。

### S-9 评审 ledger schema 版本与 T3 测试项小缺口

- 类别：SUGGESTION
- 证据：review budget 未写 ledger schema（设计写了 2.2.0，影响轮次规则）；设计“验证”列出的“绑定前直接询问”在 T3 用例清单中没有单列（流程里有 host 未绑定 → ask）。
- 建议修法：review budget 补“ledger schema 2.2.0”；T3 用例清单加“origin/runner 未绑定 → 调 ask 不调判断”。
