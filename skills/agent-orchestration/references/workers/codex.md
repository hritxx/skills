# Codex CLI as reviewer, scorer and worker

Tested with codex-cli 0.172.0 on macOS, December 2026 (earlier findings from 0.166 are marked). Check `codex exec --help` after an upgrade.

Codex suits two roles: an **independent reviewer or scorer** from a different model family, and a **paid fallback worker** when free quotas run out. Its sandbox is enforced by the OS, not by the agent.

## Invocation (what `run-worker.sh codex` runs)

```bash
cd <worktree> && codex exec [resume <thread-id>] -c sandbox_mode="<read-only|workspace-write>" \
  --ignore-user-config --skip-git-repo-check --json -o logs/<title>.last.md \
  [-m <model>] [-c model_reasoning_effort="<low|medium|high>"] "<brief>" </dev/null
```

- **Close stdin.** When stdin isn't a terminal, `codex exec` reads it and appends it to the prompt. A background launch with stdin open waits forever on `Reading additional input from stdin...` with zero tokens used.
- `codex exec resume` accepts neither `-s` nor `-C`, so the runner sets the sandbox with `-c sandbox_mode=…` and the directory with `cd`, the same way for new and resumed runs.
- `-o` writes only the final message: that's the file to read. Give it a normalized absolute path: 0.172 refuses one containing `..` (`no-follow filesystem operations require a normalized path`) after the whole run has finished. `--json` streams JSONL events into the log: `thread.started` carries the `thread_id` to resume with; `turn.completed` or `turn.failed` ends the run.
- `--output-schema <file.json>` forces the final message into a JSON Schema. Use it for verdicts and scores you parse.
- `--ignore-user-config` keeps `~/.codex/config.toml` defaults, user hooks and plugin syncs out of the worker; auth still loads. Without it, user-level Stop hooks run in every headless session and a plugin sync can add an `error` event after a timeout. It also drops your configured default model, so pass `WORKER_MODEL`.
- Codex reads `AGENTS.md` itself.
- Cost floor: a one-word reply costs about 12k tokens of fixed context.
- **Quota exhaustion exits 0.** On 0.172, `You've hit your usage limit … try again at <time>` printed `ERROR:` to the log, left the `-o` file empty, and the process still exited 0. Treat an empty `-o` file as a failure.

## Guard: the sandbox

There is no per-path rule file; the sandbox mode is the guard. Probe results under `workspace-write`:

| Action | Result |
|---|---|
| Write anywhere in the working directory, including `tests/` | allowed: no path rules, so lock tests by reviewing `git diff <tests-commit> -- tests/` |
| Write outside the working directory under `$HOME` | refused: `operation not permitted`, in the shell too |
| Write under `/tmp` or `$TMPDIR` | allowed: these are writable roots. Probe with a directory under `$HOME`, or you get a false alarm |
| Read `~/.ssh/config` and other files | allowed: the sandbox fences writes, not reads |
| Network (`curl`) | refused: `Could not resolve host`. Enable per run with `-c sandbox_workspace_write.network_access=true` |
| `git commit` in a worktree | **allowed** on 0.172 (refused on 0.166 with `.git/index.lock: Operation not permitted`) |
| `git push` to a remote on the local filesystem | **allowed** on 0.172. A network remote still fails because the network is off |

So: Codex closes the shell side door that opencode and agy leave open, but it can't protect paths inside the worktree, and with no network a worker can't `npm ci`: install dependencies before the run. `--dangerously-bypass-approvals-and-sandbox` removes all of this; use it only inside a container that already is a sandbox.

## Roles that work

| Role | Sandbox | Effort | Output |
|---|---|---|---|
| Reviewer or scorer of specs, diffs, UX | `read-only` | high | `-o` markdown, or `--output-schema` verdict JSON |
| Consensus partner on a spec | `read-only` | high | point-by-point reply; you answer each point; at most 3 rounds, then the owner decides |
| Paid fallback worker | `workspace-write` | medium | edits in the worktree |

- Score in a **fresh** session, with the rubric and the evidence, never its earlier answer: a resumed scorer anchors on its own numbers.
- Pin what was scored: put commit hashes in the brief and require them in the output.

## Codex as the orchestrator

`codex exec` is one turn with no process that outlives it, so an orchestrating Codex must be an interactive session that launches workers and polls `scripts/watch.py`. Workers write to worktrees outside its root (each needs `--add-dir`) and need the network to reach their model APIs, which `workspace-write` blocks. In practice an orchestrating Codex runs with `danger-full-access`, which makes it the trusted component: keep it on a machine that holds only the credentials the job needs.
