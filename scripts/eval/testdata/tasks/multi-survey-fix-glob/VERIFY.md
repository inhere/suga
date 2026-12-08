# VERIFY: multi-survey-fix-glob

任务：glob 与搜索路径：调研 → 追问 → 修复。ref `f1676ff`。

核实方式（本文件全部输出为实际执行结果，2026-12-08，Windows pwsh；`D:/work/...` 即 Git Bash 里的 `/d/work/...`）：

```bash
# 1) 期望值必须在该 ref 的 Go 文件里出现
git --git-dir=/d/work/inhere/my-tools-dev/inhere-tools/suga/.git grep -n '<期望值>' f1676ff -- '*.go'
```

要求：`*.go` 有命中、期望值不出现在提示词里、长度 ≥ 8 且不是常见英文单词。非 Go 文件命中仅作参考，不参与判定（计划只对 `multi-module-qa` 要求非 Go 无命中）。

| 轮 | 期望值 | 轮次 | 用途 | `*.go` 命中数 | 非 Go 命中数 | 提示词出现 | 长度≥8 |
|---|---|---|---|---|---|---|---|
| 1 | `searchStart` | turn: 1 | file_grep / file_find 解析 path 的入口 | 4 | 0 | 否 | 是 |
| 1 | `walkWorkspace` | turn: 1 | 两者共用的目录遍历 | 4 | 0 | 否 | 是 |
| 2 | `globMatch` | turn: 2 | 共用的 glob 匹配函数 | 5 | 0 | 否 | 是 |
| 2 | `matchSegments` | turn: 2 | 按路径段递归匹配 | 4 | 0 | 否 | 是 |

## 逐条输出

### `searchStart`（turn 1，file_grep / file_find 解析 path 的入口）

```text
$ git --git-dir=D:/work/inhere/my-tools-dev/inhere-tools/suga/.git grep -n searchStart f1676ff -- '*.go'
f1676ff:pkg/agentcore/tools/native/find.go:59:	start, err := searchStart(t.workspace, t.readRoots, call.Arguments)
f1676ff:pkg/agentcore/tools/native/grep.go:77:	start, err := searchStart(t.workspace, t.readRoots, args)
f1676ff:pkg/agentcore/tools/native/grep.go:170:// searchStart resolves the optional path argument (default: the workspace),
f1676ff:pkg/agentcore/tools/native/grep.go:172:func searchStart(workspace string, roots []string, args map[string]any) (readTarget, error) {
```

```text
$ git --git-dir=D:/work/inhere/my-tools-dev/inhere-tools/suga/.git grep -n searchStart f1676ff -- . :!*.go
(no output，退出码 1：无命中)
```

### `walkWorkspace`（turn 1，两者共用的目录遍历）

```text
$ git --git-dir=D:/work/inhere/my-tools-dev/inhere-tools/suga/.git grep -n walkWorkspace f1676ff -- '*.go'
f1676ff:pkg/agentcore/tools/native/find.go:76:	walk, err := walkWorkspace(ctx, start.base, start.abs, noIgnore, func(_ *os.Root, rel string, d fs.DirEntry) error {
f1676ff:pkg/agentcore/tools/native/grep.go:93:	walk, err := walkWorkspace(ctx, start.base, start.abs, noIgnore, func(root *os.Root, rel string, d fs.DirEntry) error {
f1676ff:pkg/agentcore/tools/native/walk.go:32:// walkWorkspace visits the regular files under start (a path inside workspace)
f1676ff:pkg/agentcore/tools/native/walk.go:39:func walkWorkspace(ctx context.Context, workspace, start string, noIgnore bool, fn func(root *os.Root, rel string, d fs.DirEntry) error) (walkResult, error) {
```

```text
$ git --git-dir=D:/work/inhere/my-tools-dev/inhere-tools/suga/.git grep -n walkWorkspace f1676ff -- . :!*.go
(no output，退出码 1：无命中)
```

### `globMatch`（turn 2，共用的 glob 匹配函数）

```text
$ git --git-dir=D:/work/inhere/my-tools-dev/inhere-tools/suga/.git grep -n globMatch f1676ff -- '*.go'
f1676ff:pkg/agentcore/tools/native/find.go:77:		if !globMatch(pattern, rel) {
f1676ff:pkg/agentcore/tools/native/grep.go:94:		if glob != "" && !globMatch(glob, rel) {
f1676ff:pkg/agentcore/tools/native/grep_test.go:151:		assert.Eq(t, tc.want, globMatch(tc.pattern, tc.rel), tc.pattern+" "+tc.rel)
f1676ff:pkg/agentcore/tools/native/walk.go:85:// globMatch matches a slash-separated rel path against pattern. "**" matches
f1676ff:pkg/agentcore/tools/native/walk.go:88:func globMatch(pattern, rel string) bool {
```

```text
$ git --git-dir=D:/work/inhere/my-tools-dev/inhere-tools/suga/.git grep -n globMatch f1676ff -- . :!*.go
(no output，退出码 1：无命中)
```

### `matchSegments`（turn 2，按路径段递归匹配）

```text
$ git --git-dir=D:/work/inhere/my-tools-dev/inhere-tools/suga/.git grep -n matchSegments f1676ff -- '*.go'
f1676ff:pkg/agentcore/tools/native/ignore.go:106:			if matchSegments(r.segs, segs[depth:]) {
f1676ff:pkg/agentcore/tools/native/walk.go:94:	return matchSegments(strings.Split(pattern, "/"), strings.Split(rel, "/"))
f1676ff:pkg/agentcore/tools/native/walk.go:97:func matchSegments(pat, segs []string) bool {
f1676ff:pkg/agentcore/tools/native/walk.go:101:				if matchSegments(pat[1:], segs[i:]) {
```

```text
$ git --git-dir=D:/work/inhere/my-tools-dev/inhere-tools/suga/.git grep -n matchSegments f1676ff -- . :!*.go
(no output，退出码 1：无命中)
```

## 结论

全部期望值满足：是（Go 文件有命中；提示词不含期望值；长度 ≥ 8 且不是常见英文单词；非 Go 命中不要求为空）。

## 判分构成

前两轮用 `answer_contains` + `turn:` 逐轮判定；第 3 轮（修复）沿用 `repo-fix-glob` 的注入验收测试，文件与 checks 逐字照抄：

- `acceptance/pkg/agentcore/tools/native/zz_acceptance_test.go` ← `repo-fix-glob` 的同名文件
- checks：`go vet ./pkg/agentcore/tools/native/`、`go test -count=1 ./pkg/agentcore/tools/native/`

## 2026-12-08 预跑后修订（第 1 轮）

预跑 `on` 组只因第 1 轮具体函数名不中而失败，第 1 轮改为 `answer_matches` 命中其一：`searchStart|readTarget`、`walkWorkspace|walkResult`。
新增候选核实（ref f1676ff）：`readTarget` *.go 命中 2 个文件，`walkResult` *.go 命中 1 个文件；均不在提示词中。
