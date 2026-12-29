# Failure modes

Each row was seen in practice. Worker-specific detail is in `workers/<worker>.md`.

## Runs that hang or die

| Failure | Seen as | Fix |
|---|---|---|
| Headless run meets a permission prompt | Run hangs forever, or ends at the first refusal | Every guard rule explicit allow or deny; opencode `--auto`, claude `dontAsk`, agy `request-review` |
| `codex exec` launched in the background with stdin open | Log shows only `Reading additional input from stdin...`; no tokens, no exit | `</dev/null` (the runner does this) |
| Laptop sleeps mid-run | Run stalls, then resumes broken | `caffeinate -i` (the runner uses it when present) |
| Rate limit or silent stall | Process alive, log static | `watch.py` reports `STALLED`; stop the run and resume it, or hand it to another model family |
| Codex usage limit reached | `ERROR: You've hit your usage limit` in the log, empty `-o` file, exit 0 | Check the `-o` file is non-empty; move the job to another account or plan until the stated reset time |
| Free-tier or individual quota ends mid-programme | `FreeUsageLimitError` (opencode) or `RESOURCE_EXHAUSTED` 429 (agy) after a few jobs; a one-word probe still answers | Don't auto-resume those rounds; re-verify half-applied edits; hand the job to another account or plan (a different model on the same exhausted quota doesn't help) and log the hand-off |
| Runner script edited while runs are in flight | In-flight runs die with `unexpected EOF`; no `run-worker: exit=` marker | bash reads scripts as it executes them. The runner body is one function, parsed whole; still replace it by write-then-`mv`, never in place. `watch.py` reports a final event without an exit marker as a stall |
| `opencode run` in a repo with no commits | Hangs after `init`; no session created | Make an initial commit |
| agy timeout | Partial output with exit 0 | Read the last event in the log, not just the exit code |
| Watcher uses bash 4 features on macOS | `declare: -A: invalid option` (macOS ships bash 3.2) | Watchers in Python (`watch.py`) |
| GNU-only tools in scripts on macOS | `timeout: command not found`, step silently skipped | Use only tools macOS ships, or check for them |

## Runs that pass but shouldn't

| Failure | Seen as | Fix |
|---|---|---|
| Implementer edits the tests to pass | Green run, weaker tests | Commit tests first; deny `tests/**` and `--update-snapshots`; verify `git diff <tests-commit> -- tests/` is empty |
| Stale server answers the end-to-end run | Tests "pass" against old code | Kill the port, start a fresh server from the commit under test |
| Tolerant visual gate | Regressions hidden under a % threshold | Strict screenshots, plus parity against the previous live version |
| Spec rules that contradict each other | The agent obeys the letter and breaks something | Scope every mechanical check explicitly (e.g. "no names outside the registry, except tests/") |
| Worker self-report trusted | "All sources verified" with invented sources | The orchestrator checks; see `research-verification.md` |
| Green check that cannot see the fault | Test passes on a small fixture, compares null with null, or skips the element that broke; production is wrong | Make each check fail on a known bad example, and run it on real data |
| Rescore resumes the scorer's earlier session | New score anchored on the old one | Fresh session; pin commits; rubric and evidence only |

## Reviews that never finish

| Failure | Seen as | Fix |
|---|---|---|
| Repair corrects only the reported place | The same fault returns next round somewhere else | Name the broken rule, list every place it applies, cover them all with one check |
| Repair cuts something to fit a limit | New dead links, wrong counts or missing rows after a "small" fix | The repair report lists what was cut and what pointed to it |
| Score stalls while rounds continue | Marks move by a tenth, new findings are old faults or cosmetic | Stop unless a fault misleads the reader or sends them to the wrong task; list the rest as known gaps for the owner |

## Workers that touch the wrong thing

| Failure | Seen as | Fix |
|---|---|---|
| Worker writes through the shell | `echo > protected/file` succeeds despite file-tool deny rules (opencode; agy outside the worktree) | After the run, `git diff --stat <base>..<branch>` and `git status --porcelain` show only allowed paths; prefer claude with sandbox when paths matter |
| Worker `cd`s out of its worktree | Task implemented in the main checkout | The runner logs `run-worker: WARNING main checkout changed`; inspect before merging |
| opencode 2.x run without `--standalone` | The run edits the background service's directory, not the worktree | `--standalone` with cwd = worktree (the runner does this) |
| Two runs install packages into one `node_modules` | Corrupted shared dependencies | Symlink only for runs that install nothing; otherwise `npm ci` per worktree |
| Parallel end-to-end runs on one port | Flaky or cross-wired results | A port per run, or serialise those phases |
| agy guard in `always-proceed` | Writes outside the allowed folder succeed | `request-review` with explicit rules |
| agy guard in `strict` | `no output produced … auto-denied`; run ends at the first refusal | `request-review` |
| Codex probe directory under `/tmp` | "Sandbox allows writes outside the workspace" (false alarm) | `/tmp` is a writable root; probe under `$HOME` |
| Commit conventions broken (missing issue reference, unwanted tool attribution) | Public history the owner didn't want | Put the convention in `AGENTS.md` and grep before publishing |

## The orchestrator itself

| Failure | Seen as | Fix |
|---|---|---|
| Orchestrator does execution itself, or spawns same-model subagents | Owner's plan exhausted | Write, launch, review; execution goes to worker processes |
| Orchestrator polls logs in a loop | Tracking costs more than the work | Background launch with exit notification; `tail -c 300` only when asked |
