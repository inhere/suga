# VERIFY: multi-module-qa

任务：分段与压缩：整体流程 → 阈值 → 新段保留 → 注入消息 → 汇总。ref `v0.64.0`。

核实方式（本文件全部输出为实际执行结果，2026-12-08，Windows pwsh；`D:/work/...` 即 Git Bash 里的 `/d/work/...`）：

```bash
# 1) 期望值必须在该 ref 的 Go 文件里出现
git --git-dir=/d/work/inhere/my-tools-dev/inhere-tools/suga/.git grep -n '<期望值>' v0.64.0 -- '*.go'
```

```bash
# 2) 本题额外要求：非 Go 文件里必须没有（答案只在代码里，不在文档/配置/测试数据里）
git --git-dir=/d/work/inhere/my-tools-dev/inhere-tools/suga/.git grep -n '<期望值>' v0.64.0 -- . ':!*.go'
```

要求：`*.go` 有命中、期望值不出现在提示词里、长度 ≥ 8 且不是常见英文单词、非 Go 文件无命中。

| 轮 | 期望值 | 轮次 | 用途 | `*.go` 命中数 | 非 Go 命中数 | 提示词出现 | 长度≥8 |
|---|---|---|---|---|---|---|---|
| 1 | `ConsolidateIdle` | turn: 1 | 空闲整理的入口 | 15 | 0 | 否 | 是 |
| 1 | `writeHandoff` | turn: 1 | 交接包写到哪（写盘函数） | 3 | 0 | 否 | 是 |
| 2 | `compactLimits` | turn: 2 | 窗口与预留的取值函数 | 15 | 0 | 否 | 是 |
| 2 | `defaultReserveTokens` | turn: 2 | 默认预留常量 | 3 | 0 | 否 | 是 |
| 3 | `validCut` | turn: 3 | 相邻两条消息能否切开的判定 | 9 | 0 | 否 | 是 |
| 3 | `validEnd` | turn: 3 | 允许丢弃全部内容的判定 | 3 | 0 | 否 | 是 |
| 4 | `keptInjected` | turn: 4 | 换段后保留注入消息 | 5 | 0 | 否 | 是 |
| 4 | `withoutContextUpdates` | turn: 4 | 渲染摘要时排除注入消息 | 4 | 0 | 否 | 是 |

## 逐条输出

### `ConsolidateIdle`（turn 1，空闲整理的入口）

```text
$ git --git-dir=D:/work/inhere/my-tools-dev/inhere-tools/suga/.git grep -n ConsolidateIdle v0.64.0 -- '*.go'
v0.64.0:internal/chat/chat_idle.go:145:	out, err := c.runner.ConsolidateIdle(ctx, c.sid)
v0.64.0:internal/personal/compact.go:769:// ConsolidateIdle starts a new segment between turns with reason idle, as
v0.64.0:internal/personal/compact.go:781:func (r *Runner) ConsolidateIdle(ctx context.Context, sessionID string) (CompactResult, error) {
v0.64.0:internal/personal/compact_test.go:396:		_, err := runner.ConsolidateIdle(context.Background(), sid)
v0.64.0:internal/personal/compact_test.go:456:		_, err := runner.ConsolidateIdle(context.Background(), sid)
v0.64.0:internal/personal/gate_test.go:232:				_, err := runner.ConsolidateIdle(ctx, sid)
v0.64.0:internal/personal/gate_test.go:320:		_, err = runner.ConsolidateIdle(ctx, sid)
v0.64.0:internal/personal/gate_test.go:336:		out, err := runner.ConsolidateIdle(ctx, sid)
v0.64.0:internal/personal/gate_test.go:368:// holds it, ConsolidateIdle returns ErrBusy at once and writes nothing.
v0.64.0:internal/personal/gate_test.go:369:func TestConsolidateIdleBusy(t *testing.T) {
v0.64.0:internal/personal/gate_test.go:386:			_, err := runner.ConsolidateIdle(ctx, sid)
v0.64.0:internal/personal/gate_test.go:393:			t.Fatal("ConsolidateIdle waited for the gate")
v0.64.0:internal/personal/gate_test.go:401:		out, err := runner.ConsolidateIdle(ctx, sid)
v0.64.0:internal/personal/segment.go:25:	segmentReasonIdle      = "idle"      // chat idle consolidation (Runner.ConsolidateIdle)
v0.64.0:internal/personal/segment_handoff_reuse_test.go:788:		_, err := runner.ConsolidateIdle(ctx, sid)
```

```text
$ git --git-dir=D:/work/inhere/my-tools-dev/inhere-tools/suga/.git grep -n ConsolidateIdle v0.64.0 -- . :!*.go
(no output，退出码 1：无命中)
```

### `writeHandoff`（turn 1，交接包写到哪（写盘函数））

```text
$ git --git-dir=D:/work/inhere/my-tools-dev/inhere-tools/suga/.git grep -n writeHandoff v0.64.0 -- '*.go'
v0.64.0:internal/personal/handoff.go:90:	if err := r.writeHandoff(ctx, model, rec); err != nil {
v0.64.0:internal/personal/handoff.go:149:// writeHandoff appends the handoff entry and inherits loaded tools into meta.
v0.64.0:internal/personal/handoff.go:150:func (r *Runner) writeHandoff(ctx context.Context, model Session, rec handoffRecord) error {
```

```text
$ git --git-dir=D:/work/inhere/my-tools-dev/inhere-tools/suga/.git grep -n writeHandoff v0.64.0 -- . :!*.go
(no output，退出码 1：无命中)
```

### `compactLimits`（turn 2，窗口与预留的取值函数）

```text
$ git --git-dir=D:/work/inhere/my-tools-dev/inhere-tools/suga/.git grep -n compactLimits v0.64.0 -- '*.go'
v0.64.0:internal/personal/compact.go:59:// compactLimits resolves the window and reserve budgets (tokens).
v0.64.0:internal/personal/compact.go:72:// resolved here so every caller of compactLimits/thresholdOf sees the same
v0.64.0:internal/personal/compact.go:75:func (r *Runner) compactLimits() (window, reserve int) {
v0.64.0:internal/personal/compact_test.go:696:			_, reserve := runner.compactLimits()
v0.64.0:internal/personal/compact_test.go:729:	_, rs := mk(100000, 1000).compactLimits()
v0.64.0:internal/personal/compact_test.go:731:	w, rs := mk(0, 0).compactLimits()
v0.64.0:internal/personal/compact_test.go:734:	_, rs = mk(3000, 0).compactLimits()
v0.64.0:internal/personal/compact_test.go:744:		window, reserve := r.compactLimits()
v0.64.0:internal/personal/context.go:349:	window, reserve := r.compactLimits()
v0.64.0:internal/personal/context_usage.go:13:// context trace event reads them (the builder's estimate, compactLimits), so a
v0.64.0:internal/personal/handoff.go:139:	window, reserve := r.compactLimits()
v0.64.0:internal/personal/runner_finish.go:229:		window, _ := r.compactLimits()
v0.64.0:internal/personal/segment_handoff.go:103:	if window, _ := r.compactLimits(); window < timelineMinWindow {
v0.64.0:internal/personal/segment_handoff_reuse.go:158:	window, _ := r.compactLimits()
v0.64.0:internal/personal/subagent_fork_seed.go:352:	window, reserve := r.compactLimits()
```

```text
$ git --git-dir=D:/work/inhere/my-tools-dev/inhere-tools/suga/.git grep -n compactLimits v0.64.0 -- . :!*.go
(no output，退出码 1：无命中)
```

### `defaultReserveTokens`（turn 2，默认预留常量）

```text
$ git --git-dir=D:/work/inhere/my-tools-dev/inhere-tools/suga/.git grep -n defaultReserveTokens v0.64.0 -- '*.go'
v0.64.0:internal/personal/compact.go:21:	defaultReserveTokens = 16000
v0.64.0:internal/personal/compact.go:84:			reserve = min(defaultReserveTokens, window/5)
v0.64.0:internal/personal/gate_test.go:419:		assert.Eq(t, defaultContextWindow-defaultReserveTokens, r.ContextThreshold())
```

```text
$ git --git-dir=D:/work/inhere/my-tools-dev/inhere-tools/suga/.git grep -n defaultReserveTokens v0.64.0 -- . :!*.go
(no output，退出码 1：无命中)
```

### `validCut`（turn 3，相邻两条消息能否切开的判定）

```text
$ git --git-dir=D:/work/inhere/my-tools-dev/inhere-tools/suga/.git grep -n validCut v0.64.0 -- '*.go'
v0.64.0:internal/personal/compact.go:98:// validCut reports whether a view may start at items[i] (0 < i < len): either
v0.64.0:internal/personal/compact.go:103:func validCut(items []ctxItem, i int) bool {
v0.64.0:internal/personal/compact.go:125:// package and its refs). Cut legality is always validCut's:
v0.64.0:internal/personal/compact.go:143:			if validCut(items, i) {
v0.64.0:internal/personal/compact.go:153:		if validCut(items, i) {
v0.64.0:internal/personal/compact_test.go:269:			if validCut(items, i) {
v0.64.0:internal/personal/compact_test.go:301:				assert.Eq(t, true, validCut(items[:n], cut))
v0.64.0:internal/personal/context.go:436:// so segmentCut/validCut) never sees them.
v0.64.0:internal/personal/segment_test.go:343:	assert.Eq(t, true, cut > 0 && validCut(items, cut))
```

```text
$ git --git-dir=D:/work/inhere/my-tools-dev/inhere-tools/suga/.git grep -n validCut v0.64.0 -- . :!*.go
(no output，退出码 1：无命中)
```

### `validEnd`（turn 3，允许丢弃全部内容的判定）

```text
$ git --git-dir=D:/work/inhere/my-tools-dev/inhere-tools/suga/.git grep -n validEnd v0.64.0 -- '*.go'
v0.64.0:internal/personal/compact.go:111:// validEnd reports whether everything may be dropped (cut == len): the last
v0.64.0:internal/personal/compact.go:114:func validEnd(items []ctxItem) bool {
v0.64.0:internal/personal/compact.go:149:	if allowEnd && validEnd(items) {
```

```text
$ git --git-dir=D:/work/inhere/my-tools-dev/inhere-tools/suga/.git grep -n validEnd v0.64.0 -- . :!*.go
(no output，退出码 1：无命中)
```

### `keptInjected`（turn 4，换段后保留注入消息）

```text
$ git --git-dir=D:/work/inhere/my-tools-dev/inhere-tools/suga/.git grep -n keptInjected v0.64.0 -- '*.go'
v0.64.0:internal/personal/compact.go:276:// keptInjected returns the injected entries a cut of this turn leaves in the
v0.64.0:internal/personal/compact.go:280:func keptInjected(injected []turnInjected, firstKeptSeq int64) []turnInjected {
v0.64.0:internal/personal/compact.go:387:		b.injected = keptInjected(oldInjected, firstKept)
v0.64.0:internal/personal/context.go:335:	// this turn drops the ones it cut away (see keptInjected).
v0.64.0:internal/personal/context.go:465:	// of this turn (see keptInjected); every remaining one is in the view, at its
```

```text
$ git --git-dir=D:/work/inhere/my-tools-dev/inhere-tools/suga/.git grep -n keptInjected v0.64.0 -- . :!*.go
(no output，退出码 1：无命中)
```

### `withoutContextUpdates`（turn 4，渲染摘要时排除注入消息）

```text
$ git --git-dir=D:/work/inhere/my-tools-dev/inhere-tools/suga/.git grep -n withoutContextUpdates v0.64.0 -- '*.go'
v0.64.0:internal/personal/compact.go:380:		b.prev = withoutContextUpdates(oldPrev[cut:])
v0.64.0:internal/personal/compact.go:599:	dropped := withoutContextUpdates(in.dropped)
v0.64.0:internal/personal/compact.go:679:// withoutContextUpdates returns items without replayed context updates
v0.64.0:internal/personal/compact.go:681:func withoutContextUpdates(items []ctxItem) []ctxItem {
```

```text
$ git --git-dir=D:/work/inhere/my-tools-dev/inhere-tools/suga/.git grep -n withoutContextUpdates v0.64.0 -- . :!*.go
(no output，退出码 1：无命中)
```

## 结论

全部期望值满足：是（Go 文件有命中；提示词不含期望值；长度 ≥ 8 且不是常见英文单词；多轮问答任务的非 Go 文件无命中）。

## 判分构成

本题只读、无验收目录与 command check：5 轮全部由 `answer_contains`（`turn:`）判定。

## 2026-12-08 预跑后修订（第 1 轮）

预跑 4 组中 3 组只因第 1 轮的具体函数名不中而失败（调研回答点了同一环节的另一个名字），第 1 轮改为 `answer_matches` 命中其一：
`ConsolidateIdle|idleConsolidation`、`writeHandoff|handoffRecord`。新增候选核实（ref v0.64.0）：

```
idleConsolidation  *.go 命中 2 个文件；非 Go 文件 0
handoffRecord      *.go 命中 8 个文件；非 Go 文件 0
buildHandoff       非 Go 文件有命中（文档），不用
```
两个候选均不出现在任何一轮提示词中。

修复后验证运行（`on`）第 1 轮仍未命中 `writeHandoff|handoffRecord`：第 1 轮问的是“交接包写到哪、什么时候写”，回答常给位置而非函数名。删除该条；第 1 轮保留空闲整理入口一条，第 4、5 轮的判分不变。
