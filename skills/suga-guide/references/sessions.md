# Sessions, memory and skills reference

Session resume and handoff, the directory check on resume, segments and compaction, interrupted turns, history folding, idle housekeeping, plans, the prompt structure, and the loading rules for long-term memory and skills. For chat keys and steering see `references/chat.md`; for observability such as trace / stats see `references/observability.md`.

All data lives in `$SUGA_HOME/db/sessions.db` (a single SQLite database).

## Sessions

### Resume and handoff

- `--session-id` creates or reuses the session with the given ID; `--resume` requires the session to exist and exits with code 4 when it does not. An ID you specify yourself for a new session must be 12–40 characters (letters, digits, `.`, `_`, `-`); sessions created earlier with a short ID resume as usual.
- In interactive chat, when the value of `--resume` is not a session ID (such as `suga -r auto`), a searchable session picker opens instead: the candidates are the sessions in the current directory that match the word (same rules as `session list <keyword>`, at most 50, newest first), and when nothing matches the most recent sessions of the current directory are listed; Enter resumes, Esc / Ctrl-C cancels. An exact session ID still resumes directly from any directory. `run --resume`, chat in a pipe and `--session-id` are unchanged.
- One session, one live chat process: when `chat --resume <id>` (also the picker, and `--session-id` opening an existing session) finds another live chat process with the same session open (a window left open yesterday), it is refused and the error shows that process's pid, short name, start time and cwd; switch to that window or close it. `chat --takeover` instead asks the old process through its session socket to exit gracefully (it prints "会话已被 pid N 接管" and leaves) and continues here; a process that is running a turn declines (wait for the turn or press Esc there), an older version that cannot be asked is reported, and nothing is ever killed by pid. The check and the registration are serialised by a short-lived lock, so two simultaneous resumes cannot both pass. `run` and ACP never register a process, so they are not affected: gofer-started ACP sessions and `suga send` delivery work as before.
- `run --from <session>` creates a new session that inherits the source session's summary, plan and loaded tools.

### Resuming from another directory

- A session records the working directory it was created in, and resuming from another directory is no longer silent: `chat --resume` (and `--session-id` opening an existing session) compares the two before doing anything.
- With a terminal, it prints both directories and asks:
  1. Switch to the session's original directory and resume (the process moves there, and the workspace, shell and session short name follow);
  2. Continue in the current directory (the working directory recorded for the session is changed to here, and a `session_cwd_changed` appears in the trace);
  3. Cancel (no data is changed).
- `run --resume` and chat with a piped stdin (scripts, job runners) fail and exit directly, and the error gives both directories and the two ways out: first `cd <the session's original directory>`, or add `--allow-cwd-change` to continue in the current directory (which also updates the record).
- Both sides are symlink-resolved before comparing, and on Windows the comparison is case-insensitive; an old session with no recorded directory is not blocked (it is filled in on the next turn).

### Segments (compaction)

- A session is a series of segments. Each segment begins with a segment-start record (reasons: start, threshold, `/compact`, idle, `--from`), and the record holds the context messages.
- After the first segment there is also a handoff package: a summary oriented to the current task, the verbatim text of the most recent user requests, and the refs that are still relevant. The summary is output in fixed sections (current task / coordinates (file / symbol / branch / version) / adopted and rejected / how far verification got / progress and blockers / next steps / references related to the current task), which makes it easy to locate by section and also easy to full-text search.
- A new segment starts when the context approaches the model window or `/compact` runs, and only the last complete group of tool call / result is kept verbatim.
- Old segments are still in the database and are retrieved with `session_search` and `recall`; the handoff summary itself is also full-text indexed (both segment handoffs and `--from` handoffs count), `session_search` with `kind: handoff` looks only at handoffs, and the ref it returns is handed to `recall` to read the original text.
- The summary can be generated with a cheaper `compact_model` (see `references/config.md`).

### Interrupted turns

- A turn that ended as `failed` / `cancelled` has already landed its effects in the workspace (written files, run commands, commits), so its record is no longer discarded as a whole: the next turn replays it up to "the last complete tool call / result" and appends a short note saying which tools it executed and why it stopped.
- Only the dangling tail is cut off (a tool call with no result and everything after it), and the note says how many entries were cut.
- The compaction and context-update records of such a turn still do not take effect (the next turn recomputes them), and steering goes back to the input line and is not replayed.

### History folding

- Every request resends the earlier conversation, most of which is the model's own thinking content and whole-file writes.
- Turned on by size: `context.fold_at` (default `0`, off; `0.5` is recommended) — when the estimated size of this request before folding exceeds this fraction of the compaction threshold, folding starts for this segment, and stays on until the segment ends even if the size drops again; it is judged afresh after a segment (compaction / handoff).
- Once on, folding follows `context.fold_every` (default 0, which means every 10 steps when unset) and `context.fold_keep` (default 5, which means the most recent 6 steps are kept when unset): steps before the most recent few are sent without thinking content, and string arguments longer than 1000 characters (whole-file writes, long edits) are replaced by a one-line note.
- At the same time, only old tool results that have **since been superseded or gone stale** are replaced by a one-line note: before the fold boundary, a result of a local tool whose metadata is read-only, non-external and prefetchable (`file_read`, `file_grep`, `file_find`, `file_list`, `file_symbols`, `file_refs`) whose text exceeds 1000 characters, and which was later read again with the same tool and arguments (for `file_read` the same path with a covering line range; the note is `[已折叠：后面第 N 步重新读取了同一内容]`, i.e. "folded: the same content was read again at a later step N") or whose file was then modified by `file_edit`/`file_write`/`file_remove` (the note is `[已折叠：<path> 在后面第 N 步被修改，此处是修改前的内容]`, i.e. "folded: <path> was modified at a later step N; this is the content before the change"); the other old results are kept as they are, and error results, external tools such as `web_fetch`/`web_search`, and non-read-only tools such as `shell_exec` are not folded either; the arguments of tool calls (path, pattern, line numbers) are kept.
- The fold point moves forward only once per batch (`fold_every`), and the cache prefix stays valid in between. The stored session is unchanged; when turned on by size, `suga inspect trace` shows a `fold` event (`trigger: size`, `tokens`, `threshold`), and the event when the boundary moves forward carries `tool_results_folded` / `tool_chars_before` / `tool_chars_after`.
- In the T9 comparison the context of each request was halved and the total prompt volume dropped by 59% (see the repository's `docs/research/2026-10-11-suag-vs-omp-loop-analysis.md`).
- By default folding happens only in long sessions: in the P5 re-test, rebuilding the cache prefix after each fold accounted for about a third of the uncached input, so the estimated size before folding must exceed half of the compaction threshold (`fold_at: 0.5`) before it starts; `context.fold_at: 0` returns to the old behavior of "folding from the first step as soon as `fold_every` is set". Anthropic main models are not folded.

### Idle housekeeping (chat)

- When there has been no input for longer than `context.idle_after` (default 15m) and the context has reached `context.idle_min_ratio` (default 0.65) of the threshold, chat opens a new segment in the background.
- It does not trigger while a turn is in progress, and starting to type cancels it.
- The lines it prints begin with `✦`, to tell them apart from other notices.

### Plan

- The `update_plan` tool records the model's plan. In stream-json it is output as a `plan` event, and in ACP it is relayed as a plan update.

### System prompt and segment context

- The system prompt contains only stable content (identity and working conventions), and is byte-identical across sessions and workspaces in the same mode.
- The environment (system, shell, workspace), project rules (one file per level, `rules.file`, default `AGENTS.md`, plus `~/.suga/AGENTS.md`), `--append-system-prompt`, the memory index, the skills list and the deferred-tool list go in the context message at the start of each segment.
- When something changes within a segment (for example a rules file is edited), a "context update" message is appended and existing content is not rewritten.
- `--no-project-rules` skips the project rules.
- **Size of the resident context**: `suga inspect manifest` lists the bytes and estimated tokens of each part. Soft limits (warn only, nothing is dropped): rules 32KB, memory index 8KB, skills list 8KB, 64KB in total; exceeding marks `OVER` and gives ways to reduce. Rules also have hard limits: 64KB per file and 128KB in total, and when truncated the manifest shows `已截断（原 X 字节，保留 Y）` (the Chinese-locale text: "truncated (original X bytes, kept Y)"; the English locale prints "truncated (original X bytes, kept Y)").
- Keep the resident content small: put short general rules in `AGENTS.md`, write scenarios with a trigger as skills, and write deterministic steps as scripts or hooks.

### Delivery and hooks

- `suga send` delivers text into a running chat (short names, `--steer`, `--wait` and exit codes are in "Delivery" in `references/chat.md`).
- `hooks.command` receives chat lifecycle events as JSON on stdin (the keys and the event list are in `hooks.*` in `references/config.md`).

## Memory

Long-term memory shared across sessions, written by the model through the `memory` tool.

- **Four kinds of entries**: `user` (who the user is, preferences), `feedback` (corrections and approaches that were confirmed), `project` (goals, decisions and progress that cannot be seen in the code), `reference` (where external resources are). Do not record: what can be derived from the code or git, what the rule files already contain, temporary details of this session, secrets. Process-type content should be written as a skill.
- **User memory**: in `$SUGA_HOME/memory/user` (files).
- **Project memory backend selection order**: the `memory.project.backend` setting; a `MEMORY.md` at the repository root (files, repository mode); a `.gofer/tracker` at the repository root (gofer); otherwise files under `$SUGA_HOME/projects/<key>/memory`, where `<key>` is the repository directory name plus a short hash of the full path (such as `suga-5cb0fa32`, also shown as the scope `project:<key>`).
- **Repository mode**: the index is `MEMORY.md`, each memory is placed in `.suga/memory/<id>.md` and can be committed with the project; the `MEMORY.md` at the root is not created by suga.
- **Index lines carry a summary**: an index line is `- [title](path) — type: one-sentence summary`; the summary is optional metadata, and when empty the line is byte-identical to the old format, and old-format lines parse as before. The summary is folded onto one line and truncated with `…` beyond 120 characters. The `summary` parameter of the `memory` tool's add/replace writes it (required for add; when missing the first sentence of the body is used with a notice; for replace, leaving it empty keeps the original summary); the exec backend uses the `summary` field in the protocol (empty when an old script does not return it); the gofer backend (gofer v0.179.0 or later) stores the summary in `--summary` and the title in `--title`, and the index line carries the summary, while an older gofer falls back to the old behavior (title stored in `--summary`, no summary) and gives a notice once. The migration of old entries is in the next item.
- **Filling in summaries**: `suga memory summaries --missing` lists the entries lacking a summary, `--fill` previews with the first sentence of the body, and only `--fill --apply` writes; only the index lines of `MEMORY.md` are changed, not the entry bodies or titles (`--scope user|project` limits the scope).
- **Health check**: `suga memory lint [--scope user|project] [--json]` is read-only and does not call a model; it lists suspected duplicates (identical after normalization, or token similarity ≥ 0.70), suspected conflicts (same title, different body) and suspected stale entries (not updated for 365 days), and gives a suggested action (`merge`/`review`) without executing it, and the exit code is always 0; backends that cannot enumerate bodies (gofer, exec) compare only titles and summaries (`bodies_read: false`).
- **Migrating old gofer entries**: early versions stored the title in `--summary`; `suga memory gofer-titles` (preview by default, `--apply` to write) moves the old entries' summary slot to `--title` and replaces `--summary` with the first sentence of the body (with `-` to clear it when there is no first sentence); it only handles entries of the gofer project backend that carry the `suga` tag and have no `--title`.
- **gofer backend**: each project memory is a gofer memory with the `suga` tag, and only these entries are managed; a `.gofer/tracker` is required (or `memory.project.backend: gofer`), and the title/summary mapping of `memory` is described above.
- **exec backend**: each scope can also use `exec` (an external command); the keys are in `memory.*` in `references/config.md`.
- `suga inspect manifest` shows which backend was chosen and why.
- **Frozen index**: the memory index (id, type, title and one-sentence summary) is placed in the segment context message and does not change within the segment; what this session writes becomes visible only in the next segment, and it is refreshed when a new segment starts. Read the body with `memory get`.
- **Search**: `memory search` ranks by relevance for the files backend (using an FTS5 derived index in the session database; the title, body and `applies_when` all take part; words of 1–2 characters match as usual). Markdown remains the only source of truth: the index is synced incrementally by entry before a search and can be rebuilt at any time — after hand-editing or deleting entry files, or deleting the whole session database, the next search reflects / rebuilds automatically; when the index is unbound or syncing or querying fails, no error is raised and it falls back to the original substring search. The gofer backend does multi-word AND substring matching on title and body (newest first); the exec backend is decided by the external command.
- **Applicability conditions**: an entry may have an optional `applies_when`, stating the versions, environments and other conditions it applies to (an array, each item a single line of at most 200 characters, at most 10 items). `memory get` shows it and it takes part in search, but it does not go into the index line (it does not use the index budget); old entries and old versions are compatible with each other.
- **Taint and confirmation**: once a session has read external content (`web_fetch`, `web_search`, MCP tools, `session_search`, `recall`, and the tools in `memory.taint_tools` / `memory.taint_on_spill`), it is permanently marked as tainted, and from then on writing memory needs confirmation (`memory.write_tainted`): chat asks in the terminal (`y`, `n`, and `a` meaning stop asking for this session), ACP sends a permission request, and `run` refuses outright; `deny` never writes, and `allow` does not ask. `judge` takes effect only in chat at levels other than `trust`: a new memory is first assessed by the judge model, written directly when it is confident and asked about otherwise; rewriting, deleting, copying external content verbatim and the other entry points are all the same as `ask` (`models.decision` must be configured). An add allowed by the judge is shown on the end-of-turn line as `已记住（判断放行）` (Chinese-locale text; English locale: "Remembered (judge)"), and `suga memory judged` lists the memories recently written by judgment.
- Under `--read-only` (and ACP `read_only`) the tool is read-only. A normal `run` may write memory: it is suga's own state, not a workspace write.

## Skills

- **Scan order**: `<workspace>/.agents/skills`, `<workspace>/skills`, `<SUGA_HOME>/skills` (default `~/.suga/skills`) and `~/.agents/skills` are scanned in order; for the same name the one scanned first wins. The roots are scanned at startup and rescanned when a new segment starts (the skill listing in the segment context is built there), on every `skill` tool call (name, query or `*`) and on chat's `:skills`, so a skill installed, changed, renamed or removed while a session runs is seen without restarting. The listing in the prompt stays frozen for the current segment like the rest of the segment context: a skill installed mid-segment loads at once with the `skill` tool, while its listing line appears at the next segment; `:skills` lists what is installed now.
- **Built-in suga-guide**: `<SUGA_HOME>/skills/suga-guide` is the built-in configuration and usage guide: it is written here on first run, and after an upgrade it is refreshed as long as every file in the directory is still the one suga wrote.
- **Built-in marker**: the `.suga-builtin.json` beside it records what suga wrote (the version and the hash of each file): a directory in which you changed or added files, or a directory without this marker (your own skill of the same name), is never touched.
- **Listing rules**: when the number of skills does not exceed `skills.list_max`, all are listed in the system prompt; beyond that only the descriptions of the workspace skills are listed and the rest by name only (at most 3000 bytes of names in total, beyond which only the count is given). The model can load any one by name, or search with `skill(query=…)`.
- **Resident body**: to put a skill's body into the prompt every time, write `metadata: {always_load: true}` in its frontmatter, or add the name to `skills.always_load`.
