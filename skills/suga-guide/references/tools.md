# Tools and permissions reference

The list of built-in tools, write permission and approval, preferred tools (`tools.preferred`), additional directories and read-only roots, dangerous-delete interception, background and watch tasks, large-output spilling, MCP and sub-agents. Defaults of the related keys (`tools.*`, `tasks.*`, `agents.*`, `mcp.*`) are in `references/config.md`; for the full semantics aimed at Gofer integrators see also "内置工具与相关配置" (built-in tools and related configuration) in the repository's `docs/usage/gofer-personal-agent.md`.

## Tool list

| Tool | Type | Purpose |
|---|---|---|
| `file_read` | read | Read in segments with line numbers (`offset`/`limit`, default 2000 lines); `paths` reads up to 10 files at once; binary files are only reported, not output |
| `file_list` | read | List a directory, `depth` (≤ 5) makes it recursive |
| `file_grep` | read | RE2 regex search, supports `glob`, `ignore_case`, `output: content\|files` |
| `file_find` | read | Glob search supporting `**`, newest modification time first |
| `web_fetch` | read | Fetch the main text of a web page (keeping titles, links, code blocks); one of `url` or `urls` (1–5, concurrent, segmented in input order); refuses intranet and local addresses |
| `web_search` | read | SerpAPI search (needs `serpapi_key`) |
| `skill` | read | Load a skill, read its files, or search skills (`query`; `"*"` lists all names) |
| `session_search` | read | Full-text search of past messages and summaries (`scope`: workspace, current, all; `kind`: user, assistant, compaction, handoff); tool output is not indexed, read it with `recall`; with `ref=out:...` it searches inside that saved output |
| `session_timeline` | read | List the key moments of this session in time order |
| `recall` | read | Read the content around a hit by ref: messages starting at `<session>/<seq>`, or the line-numbered text of a saved output `out:<session>:<hex>` |
| `agent` | read | Hand an independent task to a sub-agent: it reads a lot in its own context and only brings a report back (`description`, `prompt`, `type`: `explore`, `research` or the writable `worker`, `background`, and `cwd` to narrow its workspace root); see "Sub-agents" below |
| `suga_manifest` | read | Return this instance's capability manifest as JSON (same as `suga inspect manifest`) |
| `memory` | state | `add`, `replace`, `remove`, `get`, `search` on long-term memory (`scope` is project or user), entries may carry an `applies_when` condition, see "Memory" in `references/sessions.md` |
| `file_write` | write | Write a whole file |
| `file_edit` | write | Replace one unique string (`replace_all` replaces all), or replace several places at once with `edits` (all succeed or nothing changes); keeps CRLF |
| `file_remove` | write | Delete a file, or a directory with `recursive` (details below) |
| `shell_exec` | write | Run a command (PowerShell on Windows, `sh` elsewhere), with a timeout; returns output and exit code. Passing `background: true` in `run` and chat starts it as a background task and returns the task id immediately |
| `task` | state | Background tasks of this session: `list`, `output` (last lines, optionally with `offset`/`limit`, `grep`), `wait` (optionally with `timeout`), `kill` (the whole process tree), `send` (send a message to a background sub-agent), `approve` / `deny` (hand a worker's approval request to a person or refuse it, see "worker" below) |

- `file_remove`: moves into `$SUGA_HOME/trash/` and keeps for 7 days (`origin.json` records the original path), at most 1000 files at a time; when what is to be moved into the trash exceeds `tools.remove.trash_max_bytes` (default 256MB) it does not go to the trash and the approval layer asks the person directly whether to delete permanently (see `references/config.md`), refusing if no confirmation from a person can be obtained; when the trash total exceeds `tools.remove.trash_max_total` (default 2GB) the oldest entries are evicted. Directories ignored by `.gitignore` (and `node_modules`, `vendor`, `dist`), such as a test repository under an ignored `tmp/`, are considered regenerable: they are not traversed, not counted and deleted permanently right away, and listed in the result; a single ignored file (such as `.env`) still goes to the trash. Refuses the workspace root, the workspace's own `.git`, the user's home directory, wildcards and paths outside the workspace.
- Ignore rules: `file_grep`, `file_find` and the recursive `file_list` skip `.git`, `node_modules`, `vendor`, `dist` and paths matched by `.gitignore` (the `.gitignore` of every directory level, with `!` and `**` supported); a line at the end of the result says what was skipped, and passing `no_ignore: true` includes them (except `.git`).
- Argument validation: a tool call is first validated against the tool's own declared JSON schema (types, enums, ranges, length and item counts, unknown fields under `additionalProperties: false`), reporting all problems at once so the model can fix them in one go; a rejected call is not executed, and the other calls of that response run as usual. Fields the schema does not declare, and unmodeled forms such as `anyOf`/`oneOf`/`allOf`/`$ref`, are all let through — a loosely written third-party schema such as an MCP one is not rejected. Empty placeholders (`""`, `[]`, `{}`) of optional fields are treated as not provided.
- Concurrent reads: when one reply contains several `file_read`, `file_list`, `file_grep`, `file_find` calls they run concurrently (`tools.parallel_reads`, on by default); every call still goes through approval, taint tracking and trace recording in order, only the reads themselves overlap.

## Preferred tools (`tools.preferred`)

Declare the strong tools already on this machine: when they are really usable the agent sees them in the environment description and prefers them, when not usable they are not mentioned in the prompt at all and the agent uses the built-in tools as usual. The config can be written by hand in YAML or set with `suga config set`:

```yaml
tools:
  preferred:
    - name: rg
      kind: command
      when: exact search of text or regex, preferred over repeatedly reading files
    - name: codebase-memory-mcp
      kind: mcp
      when: when looking up symbols and call relations across files
```

```text
suga config set tools.preferred '[{name: rg, kind: command, when: "exact search of text or regex"}]'
```

- All three items are required: `name` (executable name, without arguments or shell syntax; for `mcp` it is the server `id` in `mcp.servers`), `kind` (`command` or `mcp`), `when` (one sentence on when it applies). List order is display order; `config set` replaces the whole list, element-level paths such as `tools.preferred[0]` are not supported. Duplicate names, empty values, unknown fields and an illegal `kind` all make the command fail (exit code 2) and leave the original config file unchanged.
- **Probing**: `command` is looked up on the current PATH (on Windows left to Go's `PATHEXT`, `.exe` and `.cmd` both recognized), only PATH is checked, the command is not executed and no approval request arises; `mcp` is decided by that server having started and `tools/list` having succeeded at session start. `suga inspect manifest` does not start MCP, and an `mcp` item only reports whether it is configured in `mcp.servers`.
- **Only usable items are listed**: only usable items appear in the environment description, in the form ``- Preferred tool: rg (command) — <when>. Use when applicable; usage unclear, first check `--help`; record learned usage in memory.``; unusable items are not written into the prompt. In addition a `command` item is listed in a session only when `shell_exec` is registered in this session: read-only sessions (`run` without `--allow-write`, chat without `tools.allow_write`, ACP `read_only`) list the connected `mcp` items and do not list `command` items, because the model there cannot execute commands. The list only goes into the segment context and does not change the stable system prompt, so a newly installed command appears only in the next segment, `command` re-checks PATH in a new segment, and the MCP state is fixed at session start.
- **MCP stays resident**: tools registered by a `kind: mcp` server are not put into the `tool_search` deferred set by `tools.deferred: auto|always` and appear directly in the tool list; other MCP servers are as before.
- **Preferred does not mean allowed**: `preferred` only affects the prompt and visibility. MCP calls are still decided by `tools.auto_allow` / `tools.read_only_allow`: when not on the allow list chat and `run` refuse directly (no question), ACP goes through the client permission request; `command` still goes through the approval of `shell_exec` and can be allowed by an approval rule, for example `command: ["rg *"]`.
- **Observation**: `preferred_tools` of `suga inspect manifest --json` lists the `kind`, `when`, `present` and the reason for every declaration (`found on PATH; read-only sessions do not list it`, `not found on PATH`, `server not configured`, `configured; connection confirmed at session start`, `connected at runtime`, `not connected at runtime`) — a command item that is not found is `not found on PATH`, and one that is found still writes `present=true` with the reason noting that read-only sessions do not list it; `turn_context.preferred_tools` of `suga inspect trace <session> --json` is the names this turn's environment description actually listed (in declaration order, with no `command` items in a read-only session).
- **Semantic-search providers**: for example declare `xerj` (`command`, semantic search on a project that has an index) or a code-graph MCP as a preferred item, so the agent tries it first and falls back on the built-in tools. When unavailable (command not on PATH, MCP not configured or not connected) the agent uses the built-in tools such as `file_grep`, `file_find`, `session_search` as usual and does not fail because a preferred item is missing. MCP returns count as external content: after reading it the session is marked tainted by the existing taint rules, and later memory writes are bound by `memory.write_tainted`.

## Write permission and approval

- **Read-only by default**: write tools exist only with `run --allow-write`, chat with `tools.allow_write: true`, or an ACP session in `default` mode; `--read-only` always takes precedence. When the model calls a tool that is not enabled it is told how to enable it, and the call counts towards the refusal count.
- **chat asks first**: with `tools.approval: ask`, every file write or command execution is asked about first, showing the full command, path, or the text before and after the change. Approval rules decide first whether to allow or refuse; when a question is needed you can answer `y` (once), `a`/`always` (create a session allow by scope), `d`/`deny` (create a session deny by scope), and any other answer is a refusal. With follow-up questions enabled, `a`/`d` can write back to the rules with `u` or `p`. A turn ends after 3 refusals in one turn.
- **External-origin question (`tools.ask_on_external_origin`)**: when the arguments of a write/execute call contain 40 or more bytes of original text from this session's web pages or MCP results, chat asks one more time before approval (even with `tools.approval: auto`); the question shows the origin tool and the whole copied text (at most 200 bytes) and offers `[a]` allow this fragment for the session: `y` allows only this once; `a` additionally records the fragment seen in the question into this session's memory, after which calls carrying only this allowed fragment (and the same origin tool) are not asked again, but a rule `deny`, a verdict `deny` and ordinary approval asks still apply. Bytes outside the shown fragment, other copied segments in the same call, and the same text from a different origin tool are asked as usual; reopening chat clears it, and run / ACP / sub-agent behavior is unchanged (no question, refused directly). The approval-event attr `origin_remembered` of `suga inspect trace <session> --json` is `added` (recorded by this `a` answer) or `hit` (already allowed so the question was skipped). Residual risks: the origin is recognized only by tool name (other pages fetched by the same tool that contain the fragment are not asked again), nobody confirms again under `tools.approval: auto`, and masked original text in the question is still recorded with the window. Text the model itself passed in the call (for example the URL it asked `web_fetch` for, which the result echoes back) and text the user typed in this session (any turn, keyboard steers) is not counted as external; redirect targets, links and commands that appear only in the page still are.

## Approval rules (`tools.approval_rules`)

Setting `tools.approval_rules` enables the unified approval policy. The rule bodies live in separate files, so suga can append rules after user confirmation without rewriting the main config:

```yaml
tools:
  approval_rules:
    enabled: true
    always_prefix_tokens: 2
    persist_ask: true
    project_trust:
      /absolute/path/to/project: <sha256 taken from suga inspect manifest>
```

Suga reads `$SUGA_HOME/approval-rules.yaml` (user level) and `<workspace>/.suga/approval-rules.yaml` (project level). A file only contains one `rules` list:

```yaml
rules:
  - tool: shell_exec
    command: ["go test *", "go build *"]
    action: allow
  - tool: file_write
    path: ["docs/**", "README*.md"]
    action: allow
  - tool: file_write
    path: ["**/.env", "**/*.pem"]
    action: deny
  - tool: "gofer/gofer_*_delete"
    action: deny
```

`tool` is a glob of the native tool name; an MCP rule must be written as `server/toolglob`. `command` applies only to the native `shell_exec`; `path` applies only to an explicit `file_write`, `file_edit` or `file_remove`, and cannot appear together with `command`. A rule can restrict its entry points with `modes: [chat, run, acp]`; when omitted it applies to all entry points. Unknown fields, actions, tool/path combinations and YAML anchors/aliases all make startup fail. A single file is capped at 64 KiB and 256 rules.

Matching is fail-closed: among all hits the strongest action wins (`deny > ask > allow`), not the first hit. An allow command must pass a conservative ASCII, quoting and token check according to the shell actually configured (`sh`/`bash`, PowerShell or `cmd`); only a trailing standalone `*` or `**` can extend a token. Control characters, expansions, wrappers and unknown shells never produce an allow. An allow path checks both the lexical path under the root and the real target after `EvalSymlinks`; symbolic links, hard links, special files, resolution failures, and Windows short names, ADS, names with trailing dots/spaces never produce an allow. A deny can still be used to tighten the policy when the allow safety check fails.

Project rules deliberately use asymmetric trust: a project `deny` and `ask` can tighten the policy, but a project `allow` only takes effect after the exact absolute workspace path and the current SHA-256 of the rule file appear in `project_trust`. `suga inspect manifest --json` shows the current hash and the reason an allow is ignored; copy the hash into the config after confirming the file content. When the file changes or reloading fails the last valid snapshot is kept and the failure is reported in the diagnostics.

The default action of each entry point stays explicit:

| Entry | Default action | Important boundary |
|---|---|---|
| chat | `tools.approval`: `ask`, or `auto` → `allow` | Can ask; rules can also change read-only/agent-state tools to `ask` or `deny` |
| `run` | `allow` | Without a terminal `ask` is treated as refusal; `--read-only` and tool availability take precedence |
| ACP default | `ask` | `read_only` refuses non-read-only tools; does not read the CLI's legacy MCP allow list |
| sub-agent | its read-only tool set defaults to `allow` | A Policy snapshot is taken at creation; without a terminal `ask` is treated as refusal |
| chat/run MCP | `deny` | `tools.auto_allow` / `tools.read_only_allow` are compiled into `legacy` allow rules only here |

Rules do not bypass tool registration, `--read-only`, the file/shell sandbox, the dangerous-delete guard or the protected control-plane paths: `$SUGA_HOME`, `.suga/` and `.git/` under the workspace, and the two approval-rules files. An allow that hits these paths is clamped to ask in chat/ACP, or to deny for a non-interactive run/sub-agent. So `run` refusing writes to these paths is intended behavior.

In chat, `y`/`yes` allows only this call. `a`/`always` creates a rule for this session: a safe shell command prefix (`always_prefix_tokens`, default 2), a write/edit directory, an exact `file_remove` path, or another tool name. An unsafe shell command does not offer `[a]`. `d`/`deny` creates a session deny with the same scope; any other answer (including Enter) refuses this call and the turn continues. When `persist_ask` is true, after `a`/`d` there is a follow-up question on writing back: `u` writes a user-level rule, `p` writes only a deny at project level, `N`/Enter keeps it for this session only. Writing back uses a locked, atomic read-modify-write and records an `approval_rule_persist` event; even if the write fails the session rule is not lost.

ACP offers four options `allow`, `allow_always`, `reject`, `reject_always`. The two `always` options create in-process session rules: later calls of the same scope skip the permission request or fail directly, but the `tool_call` notification is still sent; no rule file is written. `session/load` within the same process keeps them, and after changing process they must be asked again.

Use `suga inspect manifest --json` to see the rule file paths, the number of effective rules, the project hash/trust diagnostics, ignored rules and the `tools.approval` default action; use `suga inspect trace <session> --json` to see the `approval_rule`, `approval_scope` of tool/refusal events and the write-back event `approval_rule_persist`. Setting `tools.approval_rules.enabled: false` returns to the old approval path.

## Rolling back file-tool changes (snapshots and undo)

When enabled by default, `file_write`, `file_edit` and `file_remove` save a snapshot of the original content before actually changing a file. Snapshots are private data of this machine, located under `$SUGA_HOME/sessions/<session-id>/snapshots/`, and never enter the model context, the transcript or `suga inspect export`. Only file tools are covered: changes of `shell_exec` (including background tasks) are only listed and not rolled back automatically. `file_remove` keeps the 7-day trash as before; a directory ignored and deleted permanently cannot be recovered.

At the chat prompt type `/checkpoints` to see the latest write operations; the list distinguishes restored, deleted, skipped and unrecoverable, and lists the shell commands not covered by snapshots. Type `/undo` to roll back the latest turn that changed files, or `/undo N` to roll back the latest N such turns; only with `force` appended are content conflicts overwritten. With the default `chat.undo_confirm: true` it asks first, and anything other than `y`/`yes` cancels. These commands only accept the local keyboard: delivered text, hooks, task notifications and steering are still ordinary messages; an `/undo` / `/checkpoints` typed during a turn goes back to the input box and runs after the turn ends.

A CLI that does not depend on a provider can also do it:

```text
suga session undo <session> --list [--json]
suga session undo <session> [--turn <turn-id> | -n <count>] [--force] [--yes] [--json]
```

`<session>` accepts a full ID or a unique prefix. A destructive operation on a non-terminal must carry `--yes`; `--force` only overwrites content conflicts and does not bypass the root, path, file type, link or protected-path checks. The rollback runs in reverse call order, can delete files newly created by a write operation, can restore qualifying `file_remove` trash entries, and creates a separate snapshot before the rollback. After the session cwd changes or a writable additional directory is removed, old snapshots are marked unrecoverable and are not written to an untrusted root. A read-only session can roll back its own trusted snapshots but cannot widen the allowed roots. There is no redo and no built-in ACP undo command; file writes in ACP and `run` still create snapshots.

Default caps are 16 MiB per call, 256 MiB per session, 1 GiB global; the latest 20 completed turns or 7 days are kept. `tools.snapshots.enabled: false` only stops new snapshots, and existing snapshots can still be read by the commands. The default is `on_error: deny`: when snapshot storage, cleanup or the state check is uncertain, the write is refused before file I/O; only explicitly setting `continue` goes on, and the write is marked unrecoverable. A file larger than `max_file_bytes` is written as usual with an explicit hint that it cannot be rolled back. `suga data gc` cleans snapshots together with the session data and reports the snapshot bytes. After a rollback the next explicit turn receives a `suga.undo` fact notification (not a new user request); use `suga inspect trace <session> --json` to see the undo events and the `attrs.snapshot` of each write-tool event. In a Git workspace, check changes outside the snapshot boundary with `git status --short` and `git diff`.

## Additional directories (`--add-dir`)

- `run` and `chat` support the repeatable argument `--add-dir <absolute dir>[:ro|:rw]` (default `:ro`); the environment variable `SUGA_ADD_DIRS` can add more, entries are comma-separated on all platforms (if a path contains a comma use the repeatable `--add-dir` argument), for example `/path/a:ro,/path/b:rw`.
- A `:ro` directory joins this session's read-only roots (alongside `tools.read_roots`), suited to the case where `cwd` falls in a sub-repository but the project root or sibling-module docs must be read.
- A `:rw` directory also allows `file_write`, `file_edit`, `file_remove` writes; approval, dangerous-delete interception, and the rules refusing the workspace root/its own `.git`/home directory are exactly the same as for the workspace; the cwd of `shell_exec` is still the workspace.
- Directories are written into the session metadata (`add_dirs`), kept by `--resume` / `--session-id` resumes, and when the same path is given again the permission of this time wins.
- Under `--read-only` they only take effect read-only (a hint is given and the session keeps the permission you asked for; during a session only read-only directories can be granted either).
- The environment section lists every additional directory with its permission, so the model reads with the file tools directly instead of going around through the shell; a directory added mid-session is usable from the next tool call, and the next turn's context update tells the model about it (the environment section is in the segment context, not in the stable system prompt, to avoid invalidating the prefix cache).
- Only existing absolute directories are accepted, `..` is cleaned; paths outside the workspace and additional directories are refused as before.
- ACP does not yet support additional directories (`session/new` with `additionalDirectories` is refused).

## Asking for a directory mid-session

- In chat use `/add-dir` / `/rm-dir` / `/dirs` to change and view additional directories (see `references/chat.md`).
- The model can also ask when no command is given: when a file tool needs to access a path outside the workspace, read-only roots and additional directories, chat first asks one line `授权访问 <目录>？[r] 只读 [w] 读写 [n] 拒绝` ("authorize access to <directory>? [r] read-only [w] read-write [n] refuse"; `chat.ask_outside_dirs`, on by default). What is asked about is the directory the tool actually resolved (following symbolic links), not the path in the model's words.
- Answering `r` or `w` writes that directory into the session (origin `ask`) and lets this call run as usual; a write tool that was answered `w` still confirms once as usual afterwards. A `--read-only` session does not offer `[w]`.
- With this switch off, without a terminal, or under `run`/ACP, an out-of-bounds call is refused directly as before.

## Read-only roots

- The read-only file tools (`file_read`, `file_list`, `file_grep`, `file_find`) can read directories specified outside the workspace, but this does not change the workspace of write tools or `shell_exec`.
- `tools.dependency_roots` (default `true`) automatically recognizes dependency source caches (Go module cache, `GOROOT/src`, Rust crate sources).
- `tools.standards_roots` (default `true`) recognizes the idev-std release directory from `IDEV_STD_RELEASES_ROOT` (or the compatible `INHERE_DEV_STANDARDS_ROOT`) and searches upward from the workspace for the workspace root, adding its `<workspace root>/tmp/idev-std` as the load-artifact directory. The workspace root is determined through `standards.json`; the artifact directory is added only when it exists. Set `false` to turn off the automatic idev-std read-only roots.
- `tools.read_roots` can still configure directories explicitly, duplicate paths are merged.
- Recognition results are listed in the prompt's environment section; these directories are read-only, and write tools and the shell cwd are unaffected.

## Dangerous-delete interception

- A recursive-delete `shell_exec` command (`rm -r`, `Remove-Item -Recurse`, `rd /s`, and the same kinds of commands inside `sh -c`, `cmd /c`, `pwsh -Command`) is stopped before approval when the target is: `/`, `~` or `$HOME`, a drive root, the workspace or one of its parent directories, or when the path starts with a variable and would land on the root directory if the variable is empty (`"$X/"`, `"$dir\*"`). Using a wildcard on these directories (`rm ~/*`) counts even without `-r`.
- chat asks every time, `tools.approval: auto` or an earlier answer of `a` is no exception, and it is only executed when `yes` is typed by hand; `run` and ACP refuse directly with a hint to the model to use `file_remove` instead.
- The reason is recorded in the trace (`danger=…`).
- This stops common mistakes but not deliberately crafted commands: it is not a security boundary.

## Boundaries

- File tools access through `os.OpenRoot` and do not follow symlinks out of the workspace.
- A `shell_exec` timeout terminates the whole process tree.
- The memory, process count and CPU time of each `shell_exec` run are limited by `tools.shell_limits` (see the previous section); it is not a sandbox.
- `web_fetch` checks the IP actually connected to, redirects are limited the same way; `urls` fetches 1–5 at a time (concurrent, segmented in input order, a failure of one segment does not affect the others); the User-Agent is configured by `tools.web_fetch.user_agent`; all tool results have a cap.

## Large-output spilling and output tidying

- When a tool result exceeds `tools.max_output_bytes`, the redacted original is stored in `$SUGA_HOME/sessions/<id>/outputs/`, and the context keeps only the head and tail (2000 bytes each) and a ref (of the form `out:<session>:<hex>`); read it with `recall` and search it with `session_search`.
- Before that, shell results are tidied first (`tools.minimize_output`, on by default): color codes and progress redraws are removed, consecutive identical lines are folded, and test and build output is trimmed by the output rules — when everything passes only each package's result and one summary line are kept, when there are failures only the failing cases with their messages and logs are kept; the original is saved as a ref and noted in the result.
- Built-in rules cover `go test`, `cargo test`, jest/vitest/mocha and `npm|pnpm|yarn|bun test`, pytest, Maven, Gradle, `git log`/`git diff`/`git status`, hits of `rg`/`grep`, and Dart/Flutter's `flutter test`/`dart test`, `flutter analyze`/`dart analyze`, `flutter build`, `flutter pub get` (command matching is compatible with `fvm flutter` and `flutter.bat`).
- A rule can drop lines, fold repeated noise, rewrite the tidied result (`replace`), group by a captured key (`group_by`), keep the first and last N lines, and set a lower threshold for itself; `suga inspect rules output --builtin` prints the original YAML of the built-in rules as a template to copy.
- `$SUGA_HOME/output-rules.yaml` and the following `<workspace>/.suga/output-rules.yaml` can replace a rule by name, add rules, or turn one off with `enabled: false`. For the complete field table and complete examples see the output-tidying section of `references/rules.md`; after changing use `suga inspect rules output` to check (effective rules and source layer, skipped files).
- When the command itself filtered the output with a pipe (`| grep`, `| Select-String`, `| tail`, etc.) these rules are not applied and what it selected is kept.
- `file_read` paginates itself (at most `tools.read_page_bytes` per page per file, default 32 KiB; `paths` at most four pages at once) and is not spilled.

## Language rules (`lang-rules.yaml`)

The language recognition of `file_symbols` and `file_refs` and the test-command recognition of trace analysis are decided by the language registry: the implementations of the built-in Go/PHP/YAML/TOML are in code, and the other languages (built-in JavaScript/TypeScript, Python, Java, C#, Kotlin, Ruby, C/C++, Dart (including Flutter), and those added by users) are all described by rule files.

- Layering is the same as for the output rules: built-in → `$SUGA_HOME/lang-rules.yaml` → `<workspace>/.suga/lang-rules.yaml`; a rule of the same name is replaced as a whole, a new name is appended, `enabled: false` turns a language off (built-in ones included). `suga inspect rules lang --builtin` prints the original built-in rules (one per language).
- When a later-loaded rule claims an extension of the same name the latter wins and a warning is logged; `.go`, `.php`, `.yaml`/`.yml`, `.toml` belong to languages implemented in code, rule files cannot claim them, and writing them makes that whole file error and be skipped.
- When a file has errors (YAML syntax, unknown fields, a bad regex, `kind` and `kind_group` appearing together, unknown `blocks`, a `name` group that does not exist) the whole file is skipped and logged, and the `Language rules` section of `suga inspect manifest` lists the skipped files and reasons.
- Rules only have regexes and fixed enumerations and cannot execute commands; the dependency-source-root probing and the dependency API clause in the base prompt remain in code (they belong to the prompt cache prefix) and rules cannot change them.
- The symbol results of a rule language are approx (approximated by declaration lines, not parsed): same-named words in comments and strings do not count as references, but no type resolution is done. The recognition of calls stays "only report what is visible on the declaration line" — local definitions inside function bodies, multi-line argument lists and the like are not reported; when exact results are needed use `file_grep` or an environment with universal-ctags installed (when a rule declares `ctags`, ctags is preferred).

**For the complete field table (how each `languages:` entry and `decls` are written) and the complete example of adding a language see the language-rules section of `references/rules.md`**; to see the effective languages use `suga inspect rules lang` (name, extensions, block style, source layer and whether ctags is used, plus skipped rule files and reasons).

## Resource limits (`tools.shell_limits`)

- One `shell_exec` (foreground, background task, every run of a watch) and all the child processes it starts are limited by `tools.shell_limits`: `memory` (default `6GiB`), `processes` (default `256`), optional `cpu_time` (default unlimited). Writing `0` for one item (`memory` may also be `off`) turns that item off, `off: true` turns everything off.
- Windows uses a Job Object: `memory` is both the per-process and the whole-tree commit limit (`ProcessMemoryLimit`/`JobMemoryLimit`), `processes` is `ActiveProcessLimit` (new process creation fails when exceeded), `cpu_time` is the per-process user-mode CPU limit (the system terminates it when exceeded).
- Unix uses `setrlimit`: `memory` is `RLIMIT_DATA` (private writable memory, allocation fails; `RLIMIT_AS` is not used: the large address-space blocks that Go/Java/Node reserve at startup would be counted by it and normal programs would fail too), `cpu_time` is `RLIMIT_CPU`. `processes` is `RLIMIT_NPROC` — it **counts per user**, so suga takes "the number of processes the current user already has + `processes`", i.e. the command can roughly open `processes` more processes; Unix without `/proc` (such as macOS) and root are not subject to this item.
- Result and trace when a limit is exceeded: when a process is terminated or an allocation fails, the tool result ends with a line "[超出 suga 的资源限制（内存 … / 进程数 …）…]" (exceeded suga's resource limit (memory … / processes …); full text: "[超出 suga 的资源限制（%s）：进程被终止或分配失败；这是 tools.shell_limits 的上限，不是命令本身的问题]", i.e. the process was terminated or an allocation failed; this is the `tools.shell_limits` cap, not a problem of the command itself) (metadata `limits_exceeded: true`); a background task writes the same note into its output file; the `=== exit X ===` line of a watch carries it. On Windows it is decided directly from the job accounting (the number of processes terminated because of the limit), plus the output traces above; Unix has no such counter and can only judge by traces in the failure output (`out of memory`, `MemoryError`, `cannot allocate memory`, `fork: … Resource temporarily unavailable`, Windows quota exhaustion), which is not 100% exact — a `cpu_time` kill by `RLIMIT_CPU` on Unix usually leaves no output trace, and the result may only have the exit code.
- This is not a sandbox: a command can still write any file the user has permission for and access the network, and dangerous-command interception and approval do not become stronger because of it; it only prevents a runaway build or test from eating up the machine. A local command typed in chat with `!` is a command you typed yourself, and these caps do not apply to it.

## Background tasks

- A foreground command that exceeds `tools.shell_background_after` turns into a background task: the tool result keeps what was already output and gives the task id, and on completion the task notification is used as usual; set to `0` to turn it off. The hard cap is still `tools.shell_timeout_max`.
- Output is redacted line by line and written to the session's outputs (`recall` can read its ref too).
- When a task ends before the model has seen it, a hint is left, added before the next model request (exit code, duration, size, the last few lines); a chat that is waiting for input is woken by it and starts a turn (`tasks.wake_on_exit`, default true; a notification sent by a running task wakes it as well).
- `run` reminds the model once when tasks are still running after the answer, terminates them on exit and lists the names on stderr.
- Under ACP tasks belong to the `suga acp` process: they keep running across prompts, the end hint goes into that session's next prompt; `session/cancel` does not affect them, and they are terminated when the connection closes.
- Caps: `tasks.max_running` (4 per session), `tasks.max_duration` (2h), `tasks.max_output_bytes` (64 MiB).
- Every task records a `task` event in the trace (with kind; a watch also with the run and change counts), `--analyze` counts by kind, including the number of watch tasks and background Stop hook runs.
- For the design see the repository's `docs/design/2026-10-13-background-tasks-design.md`.

## Watch tasks (watch)

- When `shell_exec` is passed `background: true` together with `every` (seconds, at least 10) and/or `watch_paths` (globs relative to the workspace, `**` crosses directories, a pattern without `/` matches a same-named file at any depth) the command becomes a watch.
- It runs once at start, then again at every period and when a watched file changes (polled every 2 seconds, triggering at the next poll after the changes stop).
- Runs never overlap, and every run is limited by the call's `timeout` (writes the run itself makes to watched files do not count as changes).
- In the output file every round starts with `=== run N (trigger reason) HH:MM:SS ===` and ends with `=== exit X ===` (the trigger reason is e.g. `start`, `files: a.txt`).
- The model is notified only when the exit code or the output (ignoring duration and timestamps) differs from the last one, and the baseline run is only notified on failure, so the model can change code and learn from the next round's notification whether the tests turned green.
- `task wait` on a watch call returns when the next run ends, with this round's report; `task list` shows the run count and the latest exit code, `task kill` stops the watch.

## Background Stop hook

- After configuring `hooks.stop_background: true` (chat only), the Stop hook runs as a `hook` task and no longer waits at the prompt: user input, deliveries and task wake-ups do not interrupt it.
- When the hook returns block with a reason it produces the notification `Stop hook asks to continue: <reason>`: an idle chat is woken and starts an injected turn, and during a turn it is carried before the next model request.
- A new Stop arriving terminates the one still running.
- With `hooks.stop_wait_sec` set the hook timeout is it plus 2 seconds, otherwise it is limited by `tasks.max_duration`; with no idle task slot it falls back to the original waiting.
- `hooks.command` receives chat's lifecycle events as JSON on stdin; for the other hooks keys see `references/config.md`.

## Pre-call hook (PreToolUse) and the three hard rules

When an external command hook only wants to see calls of certain tools, configure `hooks.pre_tool_use.tools` (globs, `path.Match`) — without it no PreToolUse is sent at all. The event carries `tool_name` and `tool_input` (the full arguments), and the answer takes the shape of Claude Code:

> The entry for reading images is `file_read` (`view_image` is only a hidden alias kept for one version and is not in the tool table): a glob that only has `view_image` no longer intercepts image reads, add `file_read`; likewise `tools.disabled: [view_image]` now only turns off the alias, to turn off image reading use `tools.disabled: [file_read]`.

```json
{"hookSpecificOutput":{"permissionDecision":"deny","permissionDecisionReason":"do not write go.mod","updatedInput":{"path":"docs/ok.txt"}}}
```

- When `permissionDecision` is `deny` the call is refused and the reason is handed to the model as a tool error; when absent (or `allow`/`ask`) it only means "no objection".
- `updatedInput` replaces this call's arguments. `tool_input` is the full, unredacted original arguments (rewriting needs the original values); therefore `hooks.command` must be a trusted program.

Three hard rules (the same for built-in hooks, external command hooks and host-injected hooks, each with its enforcement point and tests in code):

1. **Rewritten arguments go through approval again**: the rewrite happens before the decision of the approval layer (`pkg/agentcore/tools.Approval.ExecuteTool` first runs `CallRewriter`, then `Decide`s the rewritten call), so approval mode, approval rules and protected paths see the rewritten arguments; it is impossible to pass approval with the old arguments and then execute the new ones.
2. **A timeout or panic counts as refusal**: a PreToolUse command that times out, exits non-zero or gives an unparsable answer, or a host hook that panics, is always treated as refusing to execute the call (fail closed), the reason is written to the `hook` event of the trace and the tool error; an observe-only hook (such as PostToolUse) that fails is only logged and does not change the result.
3. **A hook's allow does not bypass the approval mode**: `allow` only means the hook has no objection, the approval layer decides as usual afterwards, and `read_only`, the deny of approval rules and protected paths stay in force; a hook can only narrow, not widen.

## MCP

- Connect with `--mcp-config <file>` (Claude-style `mcpServers` JSON: stdio `command`/`args`/`env`, or Streamable HTTP `url`/`headers` with `type` `http`/`streamable_http` or omitted; both may share one file) or `mcp.servers` in the config.
- MCP calls are all refused by default and must be allowed in `tools.auto_allow` (`tools.read_only_allow` under `--read-only`), with entries of the form `server/toolglob`; when both are empty all MCP calls are refused.
- The `annotations.readOnlyHint` a server declares in `tools/list` is only used for reporting: in ACP the `tool_call` and `session/request_permission` of such tools report `kind=read` (the client can auto-allow on that basis; those declaring `destructiveHint: true` still report `other`), and suga itself never allows because of that declaration — the permission request is still sent, and `--read-only` and the allow rules above are unchanged.
- When there are many tools they are loaded lazily, and the model fetches them through `tool_search`.
- When built-in low-frequency tools are deferred (`tools.deferred_native: auto`): the segment context has one purpose line per tool; after `tool_search` (or `select:name1,name2`) loads them, they are called inside the segment with `tool_call {name, arguments}`, and under `tools.deferred_apply: segment` they enter the tool table natively only at the next segment change; approval, read-only mode, hooks, taint and trace are all recorded by the real tool name.

## Sub-agents

The `agent` tool hands an independent task to a sub-agent: it is a model running in its own session with only read-only tools (`worker` is the exception, see below), and its final answer is the report brought back to the main agent. A task that needs a lot of reading — tracing a call chain, comparing several implementations, figuring out the usage of a dependency — therefore costs the parent context only one report instead of every file read.

- **`cwd`**: every sub-agent type accepts an optional `cwd` as its workspace root: an existing directory inside the session workspace or an added directory the type may use (`worker` only `:rw` added directories, read-only types any added directory; `..` and symlink escapes are refused by real path). When omitted the session's workspace is used. Its file tools resolve relative paths inside it, so a subdirectory narrows the tree it reads (configured read roots and added directories stay reachable by absolute path).
- **Three read-only types**: `explore` (default) gets the workspace read-only tools (`file_read`, `file_list`, `file_grep`, `file_find`); `research` adds `web_fetch` and `web_search`; `fork` is the fork described below. `explore` and `research` start from scratch and see nothing of this session; a fork is the opposite and starts from the full context of this conversation. They cannot write files or execute commands; no sub-agent can ask the user or dispatch further sub-agents. The `description` in the call is its name in chat, ACP and trace.
- **Background**: when `background: true` is passed it runs as a task (kind `agent`): the call returns the task id at once, `task wait` waits for it to end, and the report is the task's output (at the end there is also a notification carrying the beginning of the report). Several parallel explorations can be dispatched at once (sharing the `tasks.max_running` slots with shell tasks). A read-only session also has the `task` tool, because it only uses `list`/`output`/`wait`/`kill` and `send` (`shell_exec` still runs in the background only in write mode).
- **Caps**: `agents.max_steps` (30), `agents.max_tokens` (400000, counted as input that missed the cache plus output, so a long context hitting the cache does not exhaust it quickly), `agents.timeout` (10m, a soft deadline followed by a 60-second grace). At any one cap the sub-agent is asked to wrap up and give a report from the information it has.
- **Report tail line**: `[sub-agent <session> · N steps · in … / out … · <duration> · stop=<reason>]`, reasons are `final`, `max_steps`, `max_tokens`, `timeout`, `cancelled`, `failed`; when the chosen model differs from the default sub-agent model there is an extra ` · <provider>/<model>` before `]`.
- **Model and switch**: `agents.model` lets sub-agents run on a cheaper model; `agents.enabled: false` does not register the tool. With 2 or more selectable models configured (i.e. the set `/model` can switch among), a call can carry `model` to choose per call which model the sub-agent uses; the value can only be a `<provider>/<model>` in that set, and `type: fork` cannot carry it (a fork uses this session's model to reuse the cache); provider and key follow the chosen model, while `fallback_models`/`compact_model` are still resolved by the parent model. The actual model is recorded in the trace's `model=` and the background task's label `model` (a reference passed per call is also recorded as `model_param`).
- **Usage and taint**: the sub-agent's model calls count into the session's currently running run that called it (both stream-json and ACP's `usage_update` include it, ACP reports while the prompt is in progress), and also into the session totals — session total = the parent session plus all its child sessions (`suga inspect stats --session`). External content the sub-agent read marks the parent session as tainted like other external reads: a `research`-type sub-agent (or one that read a file quoting web content) makes later memory writes require confirmation.
- **Child sessions**: every call runs in a session of its own — `kind: agent`, with `parent_session_id`, `agent_type` and the turn and tool call that started it, and the title is the description. `suga session list` and `session_search` do not list child sessions by default; `suga session list --agents` lists them and marks each one's parent session. `suga inspect trace <session>` can view a child session as usual, and `suga data gc` deletes it together with the parent session.

### Fork (`type: fork` and `/bg`)

A fork (background-fork design `docs/design/2026-11-26-background-fork-design.md`) is the third type of the same `agent` tool: it hands a sub-task to a read-only sub-agent that **carries the full context of this conversation**, runs in the background and only hands back a conclusion.

- **Two triggers**: the model writes `type: fork` in an `agent` call (the same in chat, `suga run` and ACP, all model-triggered tool calls); in chat you can also type `/bg <task>` yourself (`run` and ACP have no such command). Both entries end up at `AgentTool.StartFork`, so the full-capacity, read-only and notification shapes are exactly the same.
- **Where it starts**: not exploring from scratch, but starting from the latest main-loop request of this session — the system prompt, tool table and earlier messages are byte-for-byte unchanged, and only "the step that produced this call" plus the call results (model-triggered) or the previous reply plus a fork instruction (`/bg`) are appended at the end. So it already knows what you have read, and the first request can still hit the same cache as the main loop. A `fork` always runs in the background and has no synchronous form.
- **Read-only allow list**: exactly the same as `explore` (`file_read`, `file_list`, `file_grep`, `file_find`, `file_symbols`, `file_refs`); it cannot write files, execute commands or go online, and cannot get the main session's `recall` refs (re-read the file when needed). The tool table still declares all the main session's tools to the model (to keep the prefix identical), but any call outside the allow list is turned into an **ordinary error result** before execution: "分身只读：<name> 在分身中不可用，不要重试；需要改动或命令时写进报告由主会话执行" (the fork is read-only: <name> is unavailable in a fork, do not retry; when changes or commands are needed put them into the report for the main session to execute; the real text continues: the fork cannot read the main session's recall refs, re-read the file when needed). It is not `ErrDenied`, so it does not accumulate the per-turn refusal count and does not short-circuit the turn, and repeated attempts are finished off by `agents.max_steps` (a refusal of the kind where an ask rule fails closed without a terminal is returned the same way).
- **Handing back**: the notification at the end of a fork is its report. When the body is at most 4000 characters it goes into the session in full; beyond that only the first 12 lines with `[report cut; task output reads it all]` appended, and `task output` reads the whole. The fork's instruction asks it to keep to this length and attach file:line numbers to conclusions.
- **Caps and concurrency**: shares `tasks.max_running` (4 per session) with ordinary background agents and `shell_exec` tasks; `agents.max_steps`, `agents.max_tokens`, `agents.timeout` and the `[sub-agent … stop=…]` tail of the report are as before; when full it is **refused directly, not queued** (the model gets an error result, `/bg` prints "后台任务已满（N/N）…" — background tasks are full (N/N), then a hint to use `/tasks` to look or `/tasks -k <ID>` to terminate and retry). The fork's own context is metered too: when it reaches the main session's segment threshold it is asked to wrap up, `stop=context`.
- **Termination**: `/tasks -k <ID>` or `task kill` cancels the fork, the task output writes "已终止" (terminated), `stop=cancelled`, and **no notification is sent** (consistent with the kill behavior of ordinary background agents, to avoid waking a turn nobody wants).
- **Cases where `/bg` refuses to start** (`run` and ACP are unaffected, since they only trigger through the model): a host hook is configured (hooks rewrite the request header, so the baseline `rebuilt` is not trustworthy); the system prompt reads run state (`prompt_state`); the seed exceeds the context threshold (hint to use the `explore` of `agent` instead and write the background into the prompt); the session has no completed turn yet (no baseline available). A model-called `type: fork` only uses the request that was just sent, so it **does not check host hooks**. With `agents.enabled: false`, `/bg` just says forks are unavailable, and typing it during a turn goes back to the input line.
- **Observation**: the child session meta carries `fork_base=<turn of the baseline request>|<call or bg>`, `agent_type=fork`; the fork's first (purpose-less) model event carries `fork_reuse=prefix|rebuilt`, and on rebuild there is also `fork_reuse_note` (`no_tracked_request`, `last_turn_not_completed`, `model_switched`, etc.) explaining why the main session's prefix could not be reused. The task row is still `kind=agent` with summary `agent: <description>`, so the status line, `/tasks` and `--analyze` cover forks automatically.
- **Cache and cost**: the first request is the main session's whole context, billed at the cache price on a hit and at full price on a miss; usage counts into the main session's totals, and gofer's budget applies as usual.
- **Difference from `/fork N`**: `/fork N` copies the history into a new session for a person to continue chatting (`suga chat --resume <new session ID>`), while a fork is a one-off read-only execution that ends up as a report.
- **deferred**: the fork's allow list does not yet include `recall` (it cannot read the spill refs in the main session's context); re-evaluate adding it when a need shows in practice.

### worker (writable sub-agent, `type: worker`)

A `worker` is a writable sub-agent on the same `agent` channel (design `docs/design/2026-12-02-writable-subagent-design.md`): it changes code and runs commands in its own session and only brings back a report with a change list.

- **Availability**: `type` of `agent` gains `worker` only when write mode (chat's `tools.allow_write`, ACP `default` mode, the SDK's `AllowWrite`), not `--read-only`, `agents.enabled` and the protected `agents.worker` (default `true`) all hold at the same time; `suga run` does not offer worker, and `agents.worker: false` takes effect for chat, ACP and the SDK.
- **`cwd`**: the worker's workspace root (see the shared `cwd` rule under Sub-agents), which must be an existing directory inside the session workspace or a `:rw` additional directory (`..` and symlink escapes are both refused by real path); when not passed the session's workspace is used. The writable scope is `cwd` plus this session's other `:rw` additional directories, and read-only additional directories are read-only.
- **Tools**: only `file_read`, `file_list`, `file_grep`, `file_find`, `file_symbols`, `file_refs` and `file_write`, `file_edit`, `file_remove`, `shell_exec`; no `web_*`, `agent`, `task`, `memory`, and it cannot ask a person itself, so anything else needed is said in the report.
- **Approval**: every file write and command execution is decided by the main session's policy, in the same order as the main chain: rule `deny` (refused directly, never turned into a question) → hard dangerous delete (refused) → external-origin check → non-hard dangerous delete → outside directory → policy layer. A foreground worker asks a person on the spot in chat, the question starts with `[worker: <description>]` and attaches the diff of this call; the requests of a background worker are written as a notification that wakes the main session (the notification lists all its unhandled requests), and the model hands them over with `task approve` (`request` plus the task `id`, also forcing a question to a person under `auto`) or `task deny` (may carry `reason`). In the layer-by-layer answers "always allow" and the outside-directory approval act on the main session's session rules and additional directories (the same effect as the main agent answering itself); it waits at most 30 minutes, during which the worker's own time limit is paused, and a refusal or timeout counts as one refusal (3 refusals per turn end the turn), and killing the task voids in-flight requests.
- **Only chat asks**: under ACP and the SDK, a non-hard dangerous delete and an external-origin hit are refused directly (same as the main agent); an ACP background worker has no verdict model, and an external-origin hit is likewise refused directly. With gofer `permission_policy: off` the worker's writes and commands are not approved by anyone either, the same as the main agent.
- **Change list and counts**: every end path (completed, failed, timeout, kill, foreground) carries the change list (files written with write counts; commands run one per line, `- $ <cmd> (exit N)`, `(exit -1)` for a timeout, `(exit ?)` when unavailable, calls that did not run such as refused ones are not listed; at most 30 entries, and when exceeded the non-zero commands are kept first, with the last line `- ... and N more command(s)`) and the counts `files_changed`, `shell_runs`, `steers_delivered`, `steers_returned`, `denied`, `approvals`; a background run also records the files written in the task label `files` (at most 50 entries) plus `agent_type=worker` and `cwd`, from which `/diff` lists a background worker's files.
- **`task send`**: `send` (`id` + `message`) delivers a message with the next request of any background sub-agent of this session, and the worker sees `[来自主 agent 的消息] …` (message from the main agent); when it has not started yet it is buffered first (at most 8) and delivered with the first request. Returns: queued (not started yet), queued (delivered at the next step), or "finished", "wrapping up", "queue full", "cannot receive messages"; undelivered messages are listed in the task result.
- **Write ledger**: after the session has dispatched a worker, the four file tools of the main session and each worker record the last writer of every path and the content after the write; when someone else wrote it and the current writer has not read it since, the write is refused with a hint to read before writing (always let through when the content has been deleted). Writes by `shell_exec` and external processes are not protected. After `/undo` these paths are recorded as `undo` and must be re-read before writing again.

## Agent definitions (`--agent`)

A definition is a `<name>.md`: a yaml header (`name` must equal the file name, `description`, `model`, `thinking`, `tools` allow list, `read_only`) plus a Markdown body (the `agent_prompt` section of the prompt). A definition can only narrow; the capability baseline is the same command without `--agent`.

- **Lookup**: `<workspace>/.suga/agents/*.md` and `$SUGA_HOME/agents/*.md`, the project definition wins on a name clash; `suga agent ls [--json]` lists name, source, whether it can be dispatched and validation errors.
- **Built-in definitions**: `architect`, `coder`, `reviewer` (read-only), `supervisor` (research → plan → dispatch workers → verify by the exit codes in the worker change lists; tools not narrowed; project rules and the process the user specified take precedence, and it does not apply when dispatched as a sub-agent). They are released into `$SUGA_HOME/agents/` at session start (chat, `run`), `suga agent ls`, ACP definition loading and `suga session compact`, with the same rules as built-in skills: judged per file by `$SUGA_HOME/agents/.suga-builtin.json`, unchanged ones are replaced on upgrade, and files the user changed or the user's own files of the same name are left alone. `suga inspect manifest` does not release. To change the behavior of a built-in definition: edit the file in `$SUGA_HOME/agents/` directly (once changed it is no longer replaced), or put a project definition of the same name in the workspace.
- **Errors exit**: not found, a bad header, a nonexistent tool name, an unavailable model all error before the session opens and are not treated as having no agent; unknown fields error, and old-format fields (`role`, `expertise`, `constraints`) and widening fields (`allow_write`, `approve`) get a migration hint.
- **Start**: `suga chat --agent <name>`, `suga run --agent <name>`; a definition file path is also accepted (ending in `.md` or containing `/`, `\`), such as `--agent ./my/agent.md`, a relative path is resolved against the current directory. The start line is `agent <name> (<source>) model …`, and the source of a path definition is `file <absolute path>`.
- **Resume**: the session records the definition used (a path definition records the absolute path). `--resume` without `--agent` reloads the latest content by name or path; an error when the definition (file) has been deleted; giving a different name or path is refused (Windows paths are case-insensitive).
- **Dispatch to sub-agents**: when the session has dispatchable definitions, the `agent` tool gains a parameter `agent` (such as `agent{type: explore, agent: reviewer, prompt: …}`), and the definition body and allow list are carried to the sub-agent, narrowing only. Built-in definitions therefore appear in every session's dispatch list; path definitions do not enter the dispatch list.
- **ACP**: the config of `session/new` gains an `agent` option (by name), which can only be set before the first prompt. Path definitions are used only for chat and `run`.
