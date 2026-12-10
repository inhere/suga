# suga rule files: approval / output tidying / completion check / language

suga has four kinds of rule files that the model can read, write and adjust. This page is the only complete reference for them: each section gives the purpose, file locations and load order, a field table (matching the code) and one complete example. How to verify after a change, and the write-permission notes for "protected paths", are in the first two sections.

The standard flow when writing a new rule:

1. `suga inspect rules <kind> --builtin` prints the raw YAML of the built-in rules; adapt the closest built-in entry (nudge's built-in rules are printed in a form that can be put straight into a rule file; approval has no built-in rules).
2. Draft the rule and **show the content to the user first** (see the protected-path notes below), saying which layer it is written to and what it affects.
3. Only after the user agrees, write it to the user-level or project-level file with `file_write` (add or change only the entries you need; do not rewrite a file the user wrote by hand).
4. Verify (see "How to verify").

## Two things to know first

### Layering and override semantics (the same for all four kinds, except approval)

- Order: built-in (output/language/completion check have built-in rules; approval has none) → `$SUGA_HOME/<kind>-rules.yaml` (user level) → `<workspace>/.suga/<kind>-rules.yaml` (project level). The later layer wins.
- A rule with the same name is **replaced as a whole** (it does not inherit fields from the old entry); a new name is appended at the end; `enabled: false` turns off the entry of the same name. To "just add one pattern/field" to a built-in rule you must copy all the built-in's original fields, or start a new name.
- When a file is broken (YAML syntax, unknown field, bad regex, illegal field combination) the **whole file is skipped** and the reason is reported; suga keeps running with the rules of the other layers. This is why you must always verify after a change.
- Approval rules differ: the user-level and project-level files are two independent files (not "built-in"), and a project allow has a trust threshold (see the approval section); a corrupt file is a startup/reload failure, not a skip.

### How to verify

```bash
suga inspect rules <kind>            # effective rules: entries, source layer, skipped files and reasons
suga inspect rules <kind> --builtin  # raw text of the built-in rules (a template to copy)
suga inspect rules <kind> --json     # machine-readable, kind/rules/skipped structure
suga inspect manifest                # summary of the Output rules / Nudge rules / Language rules sections
```

`kind` values: `approval`, `output`, `nudge`, `lang`. Your new entry should appear in the effective list with the file you wrote as its source layer; `skipped` (in the manifest it is `output_rule_skips` / `lang_rule_skips`) must be empty, otherwise fix the file according to the error and check again.

### Protected paths (show the user first, then write)

`$SUGA_HOME` and `<workspace>/.suga/` are suga's control plane: writing files under these two directories (including every rule file on this page) first raises an approval prompt in chat / ACP, and is rejected outright in `run` (including sub-agents). This is intentional; do not try to get around it (for example by having the shell write the file). So the correct approach is: show the rule content to the user as a draft, and write it only after the user explicitly agrees. To avoid the prompt every time, you can suggest that the user put such writes into the allow list of approval-rules (an allow on a protected path is also rejected in non-interactive mode, see the protected-path notes in the approval section).

## Approval rules `approval-rules.yaml`

**Purpose**: preset approval policy: which tool calls are allowed directly (allow), must be asked about (ask), or are rejected directly (deny). Common operations that can be allowed by command/path no longer prompt each time, while dangerous targets are tightened.

**Location and settings**: user level `$SUGA_HOME/approval-rules.yaml`, project level `<workspace>/.suga/approval-rules.yaml`; when `tools.approval_rules.enabled` (default `true`) is turned off, neither file is read, and the old semantics of `tools.approval` apply. Related settings (written in `config.yaml`, not in the rule file):

| Setting | Default | Description |
|---|---|---|
| `tools.approval_rules.enabled` | `true` | Turn off to stop reading the rule files |
| `tools.approval_rules.always_prefix_tokens` | `2` | Number of tokens used when answering `a` in chat creates a session-level allow by command prefix |
| `tools.approval_rules.persist_ask` | `true` | Allow later ask answers to be written back to the rule file |
| `tools.approval_rules.project_trust` | none | Absolute workspace path → sha256 of that project's rule file; project allow rules take effect only after trust |

**Semantics**:

- Order: user-level rules first, project-level after; when judging, the **strongest** action among all matched rules is taken (deny > ask > allow), and for the same action the one earlier in file order wins.
- A `command` rule requires `tool: shell_exec`; tokens match exactly, and only a single standalone trailing `*` / `**` can expand to the following tokens (`[ "go test *", "git status" ]`). An allowed command must also pass the conservative ASCII whitelist of the shell in use (sh/bash, PowerShell, cmd); control characters, expansions, wrappers or an unknown shell never produce an allow.
- A `path` rule requires `tool` to be an explicit `file_write` / `file_edit` / `file_remove` (a glob over file-writing tools is not allowed), and the path is a glob relative to the workspace root (`docs/**`); `command` cannot be written together with `path`.
- `tool` is a glob over native tool names; MCP tools must be written in the `server/toolglob` form.
- `modes: [chat, run, acp]` restricts the entry points; when omitted it applies to all entry points.
- Asymmetric project-level trust: a project `deny` / `ask` always takes effect (it can only tighten), while a project `allow` takes effect only when both the absolute workspace path and the current file hash are written into `project_trust`; if the hash changes it stops taking effect. The Approval rules section of `suga inspect manifest` shows the two file paths, the hashes, the trust reason and the ignored entries.
- One file is limited to 64 KiB and 256 rules; YAML anchors/aliases, unknown fields and illegal combinations fail startup directly (fail-closed, never skipped).
- Rules cannot override read-only mode, the sandbox, dangerous-delete blocking and protected paths: an allow that hits `$SUGA_HOME`, `.suga/` under the workspace, or `.git/` is clamped to an ask in chat/ACP and a deny in non-interactive run/sub-agents.

**Field table** (each `rules:` entry):

| Field | Required | Description |
|---|---|---|
| `action` | yes | `allow` / `ask` / `deny` |
| `tool` | no | Tool-name glob; MCP uses `server/toolglob`; a `command` rule must be `shell_exec`, a `path` rule must be one of the three file tools |
| `command` | no | List of command patterns for shell_exec; across one file it is mutually exclusive with another entry's `path`, and within one entry `command`/`path` are mutually exclusive |
| `path` | no | List of path globs relative to the workspace root (targets of file write/edit/remove) |
| `modes` | no | Subset of `chat`/`run`/`acp`; omitted = all entry points |

**Complete example** (a project-level file; show it to the user before writing; an allow needs its hash put into `project_trust`):

```yaml
# <workspace>/.suga/approval-rules.yaml
rules:
  - tool: shell_exec
    command: ["git status", "git diff *", "git log *"]
    action: allow
  - tool: file_write
    path: ["docs/**"]
    action: ask
  - tool: file_remove
    path: [".git/**"]
    action: deny
  - tool: "myserver/*_delete"
    action: deny
```

**Verify**: `suga inspect rules approval` lists the effective entries (source layer `user` / `project`) and the project allows ignored by the trust threshold; `suga inspect manifest` shows the two file paths, hashes and trust reasons. There are no built-in rules to print: `--builtin` explains that the default actions come from the entry-point defaults and `tools.approval`.

## Output rules `output-rules.yaml`

**Purpose**: tidying rules for `shell_exec` results before they are handed to the model (`tools.minimize_output`, on by default): drop lines, fold repeated noise, rewrite, group, keep head and tail, and generate a one-line summary for test/build output. The original is always saved as a ref; tidying only makes the context take less room; it is not applied when the command carries its own pipe filter (`| grep` etc.).

**Location and built-in files**: the built-in rules are embedded in the binary as one file per language/tool family, read in the order `go, rust, js, python, java, git, grep, docker, make, gh, php, dart` (`suga inspect rules output --builtin` prints the original of each, every one an independent document). After that `$SUGA_HOME/output-rules.yaml` → `<workspace>/.suga/output-rules.yaml` are read (same name replaces, new name appends, `enabled: false` turns off).

**Field table** (the `rules:` list; all regexes are Go regexp; `drop`/`failure`/`count`/`sum`/`fold` match line by line, `match_output`/`replace` look at the whole output):

| Field | Description |
|---|---|
| `name` | Unique key; the same name replaces |
| `enabled` | Omitted means true; `false` turns off the rule of the same name |
| `match` | Required; regex on the command line; the rule applies only on a hit |
| `match_output` | Optional second condition: the output must also match it (matches the whole output; write `(?m)` for `^`/`$`) |
| `drop` | Lines to drop (not dropped inside a failure block) |
| `block` | Group by test: `start`/`body`/`pass`/`fail`: `body` lines follow the nearest `start`; a `pass` line is dropped together with the `body` after it, a `fail` line is kept |
| `failure` | Lines that denote failure: kept, and no summary is output any more |
| `count` | Name → line regex; matched lines are counted into the summary |
| `sum` | Name → line regex with a capture group; captured numbers are added up into the summary |
| `fold` | Fold repeated noise: `start` matches the first line, `body` matches the following lines, `text` is the stand-in (`{lines}` = number of folded lines, `{1}`/`{name}` = a capture group of the first line; if `text` is empty the whole block is deleted) |
| `replace` | Rewrites of the kept text: `pattern` (multi-line mode, `^`/`$` anchor on lines) / `with` (`$1`, `${name}` refer to capture groups; write a literal `$` as `$$`); several entries run in order |
| `group_by` | Regex with a capture group: adjacent lines with the same captured value are merged into one group header + indented lines |
| `head` / `tail` | Keep the first/last N lines of the result, the middle becomes `[... N lines omitted ...]` |
| `min_bytes` / `min_saving` | The rule's own thresholds; 0/omitted uses the global defaults (a result under 600 bytes is left alone, savings under 20% are abandoned); when several rules hit the same command the most lenient value is taken |
| `summary` | Summary template: `{name}` is filled with the count/sum value, `[, part containing all zeros]` is omitted as a whole; if everything is zero no summary is produced |

Execution order: fold → block/drop/failure with count/sum counting → replace → group_by → head/tail → summary (appended last, so head/tail cannot cut it off); the tidied result is adopted only if it is shorter than the original and reaches the saving threshold.

**Complete example** (write a tidying rule for `terraform plan`):

```yaml
# <workspace>/.suga/output-rules.yaml
rules:
  - name: terraform-plan
    match: '\bterraform\s+plan\b'
    match_output: 'Plan: [0-9]+'          # apply only if the output really has a plan summary
    drop: ['^\s*$']                       # blank lines
    count:
      added: '^\s*\+ '                    # count the changed lines of each kind
      changed: '^\s*[-~] '
    failure: ['Error:', 'failed']
    head: 40                              # the detailed resource list is too long: keep head and tail
    tail: 10
    summary: 'terraform plan: {added} to add, {changed} to change'
```

**Verify**: `terraform-plan` should appear in `suga inspect rules output` (source layer is the file you wrote); the `Output rules` section of `suga inspect manifest` lists all effective rules by name and source layer, and `output_rule_skips` lists skipped files.

## Completion-check rules `nudge-rules.yaml`

**Purpose**: the "stopped too early" check before a chat answer ends: the end of the answer promised "next I will..." with no follow-up action, files were written without verification, or the session plan still has unfinished items. There are exactly three kinds (kind); a rule file can only tune parameters, add patterns and switch things on or off; it cannot teach it new logic.

**Location**: 4 built-in rules (`promise-zh`, `promise-en`: Chinese and English promise patterns; `unverified-write`: the verification whitelist of common test/build commands; `plan-open`: plan not finished), then `$SUGA_HOME/nudge-rules.yaml` → `<workspace>/.suga/nudge-rules.yaml`.

**Semantics**:

- An entry with the same name is **replaced as a whole**; when the config omits `kind` the kind of the same-named built-in rule is kept; a new rule must write `kind`.
- In a new rule (or a replacing entry) empty fields fall back to the defaults of that kind: for `unverified_write`, `write_tools` defaults to `file_edit/file_write/file_remove` (omitted means all three count as changing the workspace), `check_tools` defaults to `shell_exec` (omitted means any shell call counts as verification, unless `check_command` is written), and `ignore_paths` defaults to documents and plain text (a turn that only changed documents is not prompted).
- A file with an error (bad regex, unknown kind, new rule missing kind, parse failure) is skipped as a whole and reported by file path.
- For `kind: promise`, `patterns` are Go regexes matched against the **last paragraph** of the answer; any one of the patterns is enough.

**Field table** (the `rules:` list):

| Field | Description |
|---|---|
| `name` | Unique key; the same name replaces the whole entry |
| `kind` | `promise` / `unverified_write` / `plan_open`; may be omitted when replacing a same-named built-in entry (its kind is kept) |
| `enabled` | Omitted means true; `false` turns off the rule of the same name |
| `patterns` | For `promise`: list of regexes for promise patterns (on replacement this is a rewrite, not an append) |
| `write_tools` | For `unverified_write`: tools whose successful call counts as having changed the workspace; empty = the default three file tools |
| `check_tools` | For `unverified_write`: tools that can verify a change; empty = the default `shell_exec` |
| `check_command` | Optional regex: the check tool's command must match it to count as verification; omitted = any check-tool call counts |
| `ignore_paths` | For `unverified_write`: changing these files does not require verification; a pattern without `/` matches by file name (`*.md`), `<dir>/**` matches files under that directory at any level; empty = the default `*.md`, `*.markdown`, `*.txt`, `*.rst`, `*.adoc`, `docs/**`. The judgment looks at whether there was a verification after the last write that changed a non-ignored file |

**Complete example** (add one pattern, turn off one built-in, and add a write rule that only accepts test commands):

```yaml
# $SUGA_HOME/nudge-rules.yaml
rules:
  - name: promise-later
    kind: promise
    patterns: ['(我|让我)稍后(再)?(会|来|去)?', '待会(儿)?再(说|看|跑)']   # Chinese promise phrases ("I'll ... later"), matched against Chinese answers
  - name: plan-open
    enabled: false
  - name: unverified-write
    check_command: '(go +(test|vet|build)|make +(check|test)|pytest)'
```

**Judgments not in the rule file**: the "stopped midway judgment" (kind `stall`, rule name `stall-judge`) is not a kind of the rule file; writing `stall-judge` or `kind: stall` in a rule file has no effect (an unknown kind makes the whole file skipped); it is switched only by the config `agents.nudge_judge` (`on`/`off`, default `on`); for its behavior see `agents.nudge_judge` on the config page.

**Verify**: `suga inspect rules nudge` lists all effective rules by name, kind and source layer; a broken file appears in `skipped`.

## Language rules `lang-rules.yaml`

**Purpose**: the language recognition of `file_symbols` / `file_refs` and the test-command recognition of trace analysis are decided by the language registry: the implementations of the built-in Go/PHP/YAML/TOML are in the code (a rule cannot take their `.go`/`.php`/`.yaml`/`.toml` extensions away; a file that tries is reported as an error and skipped as a whole); the other languages, namely the built-in JavaScript/TypeScript, Python, Java, C#, Kotlin, Ruby, C/C++, Dart (including Flutter) and the ones you add, are all described by rule files.

**Location**: one built-in file per language (`javascript, python, java, csharp, kotlin, ruby, cpp, dart`), then `$SUGA_HOME/lang-rules.yaml` → `<workspace>/.suga/lang-rules.yaml` (same name replaces the whole entry, a new name appends, `enabled: false` turns off, including built-in languages).

**Semantics**:

- When a later-loaded rule takes an extension of another language with the same extension name, the later one wins and a warning is logged; so replacing a language (rather than adding one) needs the **same name**.
- An unknown field is reported as an error (not silently ignored); the file contains only regexes and fixed enums and cannot execute commands.
- The symbol results of rule languages are approx (approximated by declaration lines, not parsed); same-named words in comments and strings do not count as references; when `ctags` is declared, an environment with universal-ctags installed prefers ctags.
- Known misses for Dart: `/* */` block comments can nest in Dart, but rules can only treat them as non-nesting (an inner `/*` is counted into the outer comment); that backslashes in raw strings `r'...'` are not escaped cannot be expressed; implicitly typed fields without a modifier (`int retries = 0;`) are not reported, only `final`/`const`/`var`/`late`/`static` fields are; real calls inside string interpolation `${...}` do not count as references of `file_refs` after masking.
- The dependency-source root detection and the dependency API clause in the base prompt are in the code (part of the prompt-cache prefix) and cannot be changed by rules.

**Field table** (the `languages:` list):

| Field | Description |
|---|---|
| `name` | Unique key; the same name replaces; also the name shown in tool descriptions |
| `enabled` | Omitted means true; `false` turns off the language of that name |
| `exts` | List of lower-case extensions including the dot |
| `markers` | Project marker files (declarative) |
| `test_commands` | Full regex recognizing "run tests" (used by trace analysis) |
| `focused_flags` | Arguments that run only part of the tests (regex fragments) |
| `ctags` | Language name for universal-ctags; or a mapping by extension, such as `{.h: C++}` |
| `syntax` | Masking: `line_comment`, `block_comment` (in pairs), `strings` (single-line quotes), `multiline_strings` (multi-line delimiters), `line_start` (block-comment openers that only take effect at line start, such as Ruby's `=begin`) |
| `blocks` | `brace` (curly braces, default) / `indent` (indentation, Python) / `end_keyword` (closed by a keyword, Ruby) |
| `body_brace_next_line` | Brace style: the `{` of a type body is written on the next line (C# Allman) |
| `end_keyword` | Used with `blocks: end_keyword`: `open` is the regex of block-opening lines, `close` the regex of the closing keyword |
| `decls` | List of declaration-line rules, see below |

Each `decls` entry: `pattern` (a Go regex matched against the whole line with leading and trailing whitespace removed), `kind` or `kind_group` (choose one; the latter is a capture-group number, for lines with several keywords such as `class|interface|enum`), `name` (the capture-group number holding the name), `member` (applies only inside a type body), `body` (the line opens a type body).

**Complete example** (add a new language, Lua):

```yaml
# <workspace>/.suga/lang-rules.yaml
languages:
  - name: Lua
    exts: [.lua]
    test_commands: '\bbusted\b'
    ctags: Lua
    syntax:
      line_comment: ['--']
      block_comment: [['--[[', ']]']]
      strings: ['"', "'"]
    blocks: end_keyword
    end_keyword:
      open: '^\s*(function|if|for|while|do)\b'
      close: '^\s*end\b'
    decls:
      - {pattern: '^\s*function\s+([A-Za-z_][\w.:]*)', kind: func, name: 1}
      - {pattern: '^\s*local\s+function\s+([A-Za-z_]\w*)', kind: func, name: 1}
```

**Verify**: `suga inspect rules lang` lists all effective languages (name, extensions, block style, source layer, whether ctags is used), and the `Language rules` section of `suga inspect manifest` lists them too and shows the skipped rule files.
