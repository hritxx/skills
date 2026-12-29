# opencode as a worker

Tested with opencode 2.0.32 and, for the guard, 2.6.7 on macOS, December 2026. Check `opencode run --help` after an upgrade.

## Invocation (what `run-worker.sh opencode` runs)

```bash
OPENCODE_CONFIG=<guard.json> opencode run --standalone --auto --title <title> [-m provider/model] [-s <session>] "<brief>"
```

- `--standalone` starts a private server in the current directory. Without it, 2.x attaches to a shared background service with its own working directory, and the worker edits there instead of the worktree. 2.x has no `--dir`.
- `--auto` approves anything not explicitly denied. Without it, an unlisted action becomes a prompt that nobody answers.
- `-m` takes `provider/model`; `opencode models` lists them. Free-tier models (`opencode/*-free`) share a rate limit across all your runs.
- The text output carries no session id, so the runner appends `run-worker: session=<id>` to the log after the run (looked up from `opencode session list` by title). Pass it back as the resume id for a fix round.
- `opencode serve` plus `opencode run --server <url>` shares one server across many short runs. A shared server has one working directory, so this suits research runs, not parallel worktrees.

## Guard

`OPENCODE_CONFIG` points at a JSON permission file per run, leaving global and project config alone. `OPENCODE_CONFIG_CONTENT` takes the same JSON inline.

```json
{ "permission": {
    "edit": { "*": "allow", "tests/**": "deny" },
    "bash": { "*": "allow", "git push*": "deny", "*update-snapshots*": "deny" },
    "external_directory": "deny" } }
```

Three profiles ship in `assets/`: `guard-opencode-tests.json` (test-writing runs), `guard-opencode-impl.json` (adds `tests/**` deny and no amend or revert), `guard-opencode-research.json` (edits only under `research/`, no git).

Deny both the tool and the side door: lock `tests/**` for edits *and* deny `--update-snapshots` in bash.

`opencode debug config` lists only file sources: a policy supplied through `OPENCODE_CONFIG` doesn't appear in it, yet it is honoured. Verify a guard by behaviour (the probe brief), never by config dump.

## Probe results (2.6.7, `guard-opencode-impl.json`)

| Action | Result |
|---|---|
| File tool writes an allowed path | allowed |
| File tool writes `tests/` | refused: `permission.rejected … Permission denied: edit` |
| Shell `echo x > tests/f` | **allowed**: bash rules match command prefixes, not paths |
| Shell write outside the worktree | **allowed**: `external_directory` fences the file tools only |
| `git push` | refused by the bash rule |
| `git commit` | refused by the bash rule. One worker then ran `git worktree add` and `GIT_DIR=… git commit`, which **succeeded** on another branch |
| Network (`curl`) | allowed |

Bash rules match prefixes, so `git -C . push`, `GIT_DIR=… git commit` or `sh -c "git push"` slip past `"git push*": "deny"`. Nothing here is a fence. The post-run review (`git diff --stat <base>..<branch>`, `git status --porcelain`, `git for-each-ref`) and the runner's main-checkout warning detect most escapes after the fact; neither sees edits to files that were already dirty or ignored.

## Gotchas

- `opencode run` in a fresh `git init` with no commits hangs after `init` and never creates a session: opencode derives the project id from the first commit. Commit first.
- Rate-limit errors (`Rate limit exceeded`, `FreeUsageLimitError`) land in `~/.local/share/opencode/log/`, not in the run log, which just goes quiet. Check there when a run stalls.
- A worker can still `cd` out of its worktree on its own and implement the task in the main checkout. The runner's main-checkout warning usually catches that; review the main checkout whenever it fires.
