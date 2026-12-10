# 子 agent 价值评测报告

> issue `suag-cwyp`；设计 `docs/design/2026-12-08-subagent-value-eval-design.md` 0.4；计划 `docs/plans/2026-12-08-subagent-value-eval-plan.md` 0.2（含 Gate 节记录的用户决定）。
> 评测日期 2026-12-08 至 2026-12-09；数据在 worktree `tmp/eval/value-full/`（不入库），表格由本文末尾的命令生成。

## 结论

按设计事先写定的判据（方案 5），在 3 个多轮任务 × 3 个开启组共 9 组对比里：

- **8 组“倾向有害”，1 组“倾向有益”**（`multi-survey-model-type` / `on-cheap-hy`），没有“明确有益”。
- 默认配置（`on`，子 agent 与主模型相同）在三个任务上都没有达到“后续回合父提示量低 ≥30%”：最好的是 `multi-module-qa`，低 20%；另外两个任务持平或更高。总提示量是 `off` 的 1.27–1.68 倍。
- 子 agent 带来的稳定收益是**父会话上下文更小**：`on` 组第 1 轮上下文比 `off` 低 32–46%，末回合低 4–32%（问答任务末回合 80K 对 118K）。问答任务通过次数也更高（3/3 对 1/3）。但上下文变小没有换来后续回合提示量的同比下降，见“分析”。
- 两个修改代码的任务中，开启组通过次数不多于 `off`（2/3 或 3/3，对 3/3）。
- 便宜子模型不稳定。`on-cheap-hy`（`command-code/hy4-flash`）在模型类型任务上最省，在问答任务上最贵：一次运行 6.25M，其中子会话合计 5.15M、93 次调用（该次派发 3 个子 agent，是 3 个子会话之和）。

建议：**默认值暂不改**（子 agent 继续默认开启，`agents.model` 继续默认跟随主模型）。先处理下面的“建议项”，再用同一套任务复跑。

## 评测设置

- 主模型：`openai-codex/gpt-6.2-sol`（`--config-from` 主机用户配置的默认模型）。
- 组（`scripts/eval/variants/subagent-value/`）：
  - `off`：`agents.enabled: false`
  - `on`：默认，子 agent 用主模型
  - `on-cheap`：子 agent 用 `command-code/deepseek-v4.1-flash`
  - `on-cheap-hy`：子 agent 用 `command-code/hy4-flash`
  - 便宜组原计划用 `opencode-go` 下的同名模型，完整评测前按用户决定换成 `command-code`。预跑仍用的是 `opencode-go`，所以预跑数据不并入下表。
  - `on-hint` 未启用：预跑中 `on` 组平均派发 2.5 次，不足 1 次时才会启用。
- 任务（均为仓库模式，提示词不提子 agent，后一轮追问前一轮）：
  - `multi-module-qa`：ref `v0.64.0`，5 轮只读问答
  - `multi-survey-fix-glob`：ref `f1676ff`，调研 → 追问 → 修复，沿用 `repo-fix-glob` 的验收
  - `multi-survey-model-type`：ref `6f792b6`，调研 → 追问 → 实现，沿用 `repo-feat-model-type` 的验收
- 每组 3 次（`--repeat 3`），共 36 次运行。
- 对照任务 `explore-callers` **未跑**：累计用量已超过批准上限，用户决定不补跑。“简单任务是否被子 agent 拖累”这一问只有 `multi-survey-fix-glob` 一个数据点。
- **成本**：所有运行 `cost_usd` 为 0，主模型和两个便宜模型都没有配置价格（`providers.<id>.models.<model>.price`）。按设计，成本条件改为比较总提示量。**这对便宜组偏严**：子会话 token 在总提示量里和主模型 token 等权，实际单价低得多。
- 用量：预跑、诊断与验证约 19.5M，完整评测约 79M，合计约 98.5M，超过批准的 90M（见“过程记录”）。

## 指标

“父后续回合提示量”指第 2 轮起父会话 model 调用的提示量之和（含缓存）。“复查/父读搜”中，复查是父会话在派发子 agent 后、同一回合内与子会话读过的路径重叠的读/搜调用数；父读搜是父会话的全部读/搜调用数。两者都取中位数。

| 任务 | 组 | 通过 | 总提示量 | 父后续回合提示量 | 末回合上下文 | agent 派发 | 子会话占比% | 复查/父读搜 | 首调用未缓存 | 耗时 min |
|---|---|---|---|---|---|---|---|---|---|---|
| multi-module-qa | off | 1/3 | 1.72 (1.27–1.89) | 0.68 (0.61–0.69) | 118 (106–119) | 0 (0–0) | 0 (0–0) | 0/55 | 7.1K | 6 |
| multi-module-qa | on | 3/3 | 2.89 (2.22–3.03) | 0.55 (0.45–0.67) | 80 (73–81) | 4 (3–4) | 52 (43–56) | 16/22 | 7.7K | 8 |
| multi-module-qa | on-cheap | 3/3 | 3.38 (1.95–3.53) | 0.62 (0.35–0.67) | 93 (88–117) | 2 (2–3) | 35 (33–50) | 42/42 | 7.7K | 8 |
| multi-module-qa | on-cheap-hy | 2/3 | 4.72 (3.33–6.25) | 0.83 (0.31–0.85) | 109 (79–129) | 3 (3–3) | 49 (31–83) | 40/44 | 7.7K | 7 |
| multi-survey-fix-glob | off | 3/3 | 0.88 (0.60–1.03) | 0.75 (0.49–0.92) | 53 (47–54) | 0 (0–0) | 0 (0–0) | 0/20 | 7.2K | 6 |
| multi-survey-fix-glob | on | 2/3 | 1.12 (1.09–1.20) | 1.01 (0.79–1.05) | 51 (45–53) | 1 (0–2) | 10 (0–20) | 0/8 | 7.7K | 9 |
| multi-survey-fix-glob | on-cheap | 2/3 | 0.86 (0.76–0.98) | 0.64 (0.62–0.78) | 47 (45–51) | 1 (0–1) | 10 (0–17) | 0/12 | 7.8K | 7 |
| multi-survey-fix-glob | on-cheap-hy | 2/3 | 1.02 (0.59–1.27) | 0.71 (0.50–0.93) | 51 (41–51) | 1 (1–1) | 13 (10–22) | 4/11 | 7.8K | 7 |
| multi-survey-model-type | off | 3/3 | 2.16 (1.67–2.24) | 1.91 (1.29–1.99) | 99 (90–104) | 0 (0–0) | 0 (0–0) | 0/33 | 7.2K | 17 |
| multi-survey-model-type | on | 2/3 | 2.90 (2.78–2.93) | 1.93 (1.55–2.00) | 84 (70–102) | 2 (2–3) | 17 (13–29) | 13/24 | 2.9K | 14 |
| multi-survey-model-type | on-cheap | 3/3 | 3.26 (2.87–3.87) | 1.73 (1.36–2.07) | 94 (92–97) | 2 (2–2) | 19 (13–35) | 31/38 | 7.8K | 12 |
| multi-survey-model-type | on-cheap-hy | 3/3 | 1.87 (1.55–3.33) | 1.32 (1.17–1.74) | 91 (73–102) | 2 (0–2) | 10 (0–28) | 16/35 | 2.9K | 12 |

token 单位为 M，上下文单位为 K，括号内为三次运行的最小–最大。

### 回合上下文（K，各回合中位数）

| 任务 | 组 | 各回合 |
|---|---|---|
| multi-module-qa | off | 109 → 111 → 112 → 117 → 118 |
| multi-module-qa | on | 68 → 72 → 74 → 80 → 80 |
| multi-module-qa | on-cheap | 83 → 88 → 89 → 93 → 93 |
| multi-module-qa | on-cheap-hy | 96 → 99 → 102 → 109 → 109 |
| multi-survey-fix-glob | off | 24 → 25 → 53 |
| multi-survey-fix-glob | on | 13 → 17 → 51 |
| multi-survey-fix-glob | on-cheap | 17 → 19 → 47 |
| multi-survey-fix-glob | on-cheap-hy | 14 → 17 → 51 |
| multi-survey-model-type | off | 50 → 55 → 99 |
| multi-survey-model-type | on | 34 → 42 → 84 |
| multi-survey-model-type | on-cheap | 57 → 58 → 94 |
| multi-survey-model-type | on-cheap-hy | 53 → 58 → 91 |

### 判据分级

`cost_usd` 全为 0，成本条件改按总提示量比较。

| 任务 | 组 | 父后续回合降幅 | 总提示量/off | 通过 vs off | 范围不重叠 | 分级 |
|---|---|---|---|---|---|---|
| multi-module-qa | on | 20% | 1.68× | 3 vs 1 | 否 | 倾向有害 |
| multi-module-qa | on-cheap | 9% | 1.97× | 3 vs 1 | 否 | 倾向有害 |
| multi-module-qa | on-cheap-hy | -21% | 2.75× | 2 vs 1 | 否 | 倾向有害 |
| multi-survey-fix-glob | on | -35% | 1.27× | 2 vs 3 | 否 | 倾向有害 |
| multi-survey-fix-glob | on-cheap | 15% | 0.97× | 2 vs 3 | 否 | 倾向有害 |
| multi-survey-fix-glob | on-cheap-hy | 5% | 1.15× | 2 vs 3 | 否 | 倾向有害 |
| multi-survey-model-type | on | -1% | 1.34× | 2 vs 3 | 否 | 倾向有害 |
| multi-survey-model-type | on-cheap | 9% | 1.51× | 3 vs 3 | 否 | 倾向有害 |
| multi-survey-model-type | on-cheap-hy | 31% | 0.86× | 3 vs 3 | 否 | 倾向有益 |

- 36 次运行的 `usage_gap` 全为 0：父与子会话提示量之和与 stats 一致，没有看不到的调用。
- 单次超过 4M 的运行有 2 次，都是 `multi-module-qa` / `on-cheap-hy`（6.25M、4.72M）。

## 分析

1. **上下文变小了，后续回合提示量却没有同比下降。**
   - `on` 组第 1 轮上下文低 32–46%、末回合低 4–32%，但后续回合父提示量只在问答任务上低 20%，另外两个任务持平或更高。
   - 原因是父会话的调用次数没有减少：父会话拿到子 agent 报告后，在同一回合里继续读搜。问答任务 `on` 组 22 次读搜里有 16 次与子会话读过的路径重叠。
   - 两个便宜组更明显：`on-cheap` 42/42，`on-cheap-hy` 40/44，父会话几乎重做了子会话的探索。可能是父会话不信任便宜模型的报告。
2. **后台并行派发时，父会话边等边自己探索。**
   - 问答任务里，模型常用后台方式一次派出 3–4 个 explore，然后自己继续读代码。
   - 复查计数按派发位置近似（报告实际在任务结束时才到达），所以这类“并行自读”也计入复查。这说明重复探索确实发生了，但不全是“读完报告再复查”。
3. **便宜子模型的步数和上下文失控风险。**
   - `hy4-flash` 子会话在问答任务里有一次合计 93 次调用、5.15M 提示量（3 个子 agent 之和），是同任务 `on` 组子会话的 3 倍以上。
   - 更正（2026-12-10，`suga-bzjn` 核实）：每个子会话已有上限（`agents.max_steps` 30 步，超出后收尾并带部分结果返回；`agents.max_tokens` 40 万，只计未缓存输入加输出），3 个子会话各约 31 次调用正好是步数上限。缓存命中的提示量不受 `max_tokens` 限制，所以单价低、上下文大的模型仍可能用掉较多提示量。由于缺价格，本次无法给出实际花费对比。
4. **修改代码类任务受益有限。** 两个任务第 3 轮（修复/实现）的上下文各组接近（47–53K、84–99K）：实现阶段父会话要自己读写代码，前两轮派发的价值没有延续到第 3 轮。
5. **问答任务的通过次数差异**主要来自第 1 轮判分（空闲整理入口的函数名）：`off` 组 2 次没答出入口名。只有 3 次样本，不据此推断正确率优劣。

## 建议项（各开 issue）

1. **父会话复查**（`suga-q864`）：研究工具描述与系统提示词，让父会话：
   - 在后台子 agent 运行期间不重复探索同一范围；
   - 收到报告后优先使用报告，只在报告缺证据时定点读。
   - 改完用本套任务复跑 `on` / `on-cheap`，看复查数与后续回合父提示量。
2. **子 agent 预算**（`suga-bzjn`）：给子会话加步数或提示量上限，可按 agent 类型配置，超出时带部分结果返回。针对便宜模型 93 次调用、5.15M 的情况。（2026-12-10 核实：步数与未缓存 token 上限已存在并生效，93 次是 3 个子会话之和；后续只剩缓存提示量上限与按类型配置，见 `suga-bzjn` 关闭说明。）
3. **价格配置与成本比较**（`suga-glut`）：给常用模型（主模型、`command-code` 的两个 flash 模型）配置 `price`，让评测的 `cost_usd` 可用。便宜组的结论要等成本可比后重新分级。
4. **评测运行器**（`suga-vsim`）：任务间核对用量不足以守住累计上限（见“过程记录”）。给 `scripts/eval` 加 `--budget-tokens`，运行中累计超出即停后续运行。

## 过程记录

- **预跑**：发现三个问题。
  - 后台派发时，子会话 id 记在 `kind=task` 事件上，指标漏算子会话。已修，用真实 trace 核对过。
  - 第 1 轮判分只认一个函数名，太严。改为同一环节两个名字命中其一；问答任务第 1 轮删掉“交接包写在哪”那一条。
  - `cost_usd` 为 0。
- **上限**：
  - 预跑后，问答任务单次 2.0–3.3M，超过原单次上限 2M。用户把上限改为累计 90M、单次 4M。
  - 修复后的验证运行单次 4.17M，用户再改为单次 6M。
  - 完整评测问答任务 `on-cheap-hy` 一次 6.25M，用户决定继续。
- **超出累计上限**：
  - 驱动脚本只在任务之间核对累计用量。模型类型任务开跑前累计 67M，按预估 14M 判断不会超，实际用了 31.4M，累计到 98.5M，超过批准的 90M 约 8.5M。
  - 之后停下，对照任务未跑。建议项 4 针对这一点。

## 复现

在 suga worktree 根目录：

```
# 每个（任务, 组）一次（Windows 主机，cmd）
go run ./scripts/eval --bin tmp/smoke/suga --task <任务> --config-from %USERPROFILE%\.suga --timeout 25m ^
  --variant scripts/eval/variants/subagent-value/<组> --repeat 3 --out tmp/eval/value-full/<任务>/<组>
# 两组对比
go run ./scripts/eval compare tmp/eval/value-full/<任务>/off tmp/eval/value-full/<任务>/<组>
```

本文表格由下面的脚本从 `tmp/eval/value-full/*/*/results.jsonl` 生成（字段说明见 `scripts/eval/README.md`“父/子会话分开的指标”）：

```python
import json,statistics as st
B='tmp/eval/value-full'
T=['multi-module-qa','multi-survey-fix-glob','multi-survey-model-type']
V=['off','on','on-cheap','on-cheap-hy']
load=lambda t,v:[json.loads(l) for l in open(f'{B}/{t}/{v}/results.jsonl',encoding='utf-8')]
tot=lambda r:r['input_tokens']+r['cache_read_tokens']+r['cache_write_tokens']   # 总提示量
fol=lambda r:sum(r['turn_parent_prompt'][1:])                                    # 父后续回合提示量
# 分级：drop=1-median(fol)/median(fol_off)，ratio=median(tot)/median(tot_off)，nonover=max(fol)<min(fol_off)
# 明确/倾向有益：drop>=0.30 且 ratio<=1.2 且 通过>=off（nonover 区分两级）；倾向有害：drop<=0 或 ratio>1.2 或 通过<off；其余无结论
```
