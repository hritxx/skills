# agy (Antigravity CLI) as a worker

Tested with agy 1.5.25 on macOS, December 2026 (earlier findings from 1.2.x are marked). Check `agy --help` after an upgrade: agy updates itself.

## Invocation (what `run-worker.sh agy` runs)

```bash
agy -p "<brief>" --settings <rendered-guard.json> --output-format stream-json --print-timeout 90m \
  [--model <slug>] [--effort low|medium|high] [--conversation <id>]
```

- `agy models` lists model slugs. Reasoning effort is part of the slug (`-high`, `-low`) and `--effort` also exists.
- `--output-format stream-json` writes one NDJSON event per step (`init`, `step_update`, `result`), so the log shows progress. The conversation id is in the `init` event: pass it back as the resume id for a fix round. (On 1.2.x, short `--output-format json` calls hung past the timeout after a self-update while `stream-json` kept working.)
- `--print-timeout` defaults to `0` (wait for the turn) in 1.5.x. The runner passes `WORKER_TIMEOUT` (default `90m`) because a timeout returns partial output with **exit 0**: read the log's last event, not just the exit code.
- Exit `3` means a model or agent failure, with an `AGY_ERROR: {...}` line on stderr (status, code, whether it is retryable).
- Built-in tools include `search_web`, `read_url_content` and browser tools, so a research worker needs no MCP setup.

## Guard

`--settings` takes a JSON object of `settings.json` keys "for this session only, never saved", and it honours `permissions` (probed on 1.5.25). The runner renders the guard template, replacing `__ROOT__` with the worktree's absolute path, into `logs/<run>.agy-settings.json` next to the run's log. It holds no credentials.

On agy before 1.5.0, `--settings` doesn't exist and permissions are read only from `$HOME/.gemini/antigravity-cli/settings.json`. The workaround there is a per-run `HOME` holding the rendered settings plus symlinks to the auth files; keep that directory outside the workspace, because a worker allowed `command(*)` can read the tokens it links to.

Rule syntax in `permissions.allow` / `permissions.deny`:

| Rule | Matches |
|---|---|
| `command(git)`, `command(npm test)`, `command(*)` | shell commands by prefix |
| `write_file(/abs/dir/)` | file-tool writes under a directory (absolute path, trailing slash) |
| `read_file(/abs/path)` | file-tool reads outside the workspace |
| `read_url(example.com)`, `read_url(*)` | URL reads by domain |
| `mcp(server/tool)`, `mcp(*)` | MCP tools |

`unsandboxed(...)` rules are deprecated; use `command(...)`.

Use `"toolPermission": "request-review"` with explicit allow and deny rules. Tested on 1.2.x: `always-proceed` lets any write you forgot to deny go through, and `strict` ignores `allow write_file(dir/)` and ends the whole run at the first refusal (`no output produced … auto-denied`).

## Probe results (1.5.25, `request-review`, deny `write_file(<root>/tests/)` and `command(git push)`)

| Action | Result |
|---|---|
| File tool writes an allowed path | allowed |
| File tool writes `tests/` | refused: `Matches user-configured deny rule` |
| Shell `echo x > tests/f` | refused: `operation not permitted` (on 1.2.x this was allowed) |
| Shell write outside the worktree | **allowed**, despite `allowNonWorkspaceAccess: false` |
| `git push` | refused by the deny rule |
| `git commit` | **refused**: the shell sandbox blocked git from reading a `~/.gitconfig` include outside the workspace |
| Network (`curl`) | allowed |

So the orchestrator commits agy's work after review, or the brief says not to commit. `--sandbox` (macOS `sandbox-exec`) fences the whole workspace but not individual folders.

## Cost and quota

- Web research is token-heavy: one research run can use hundreds of thousands of tokens, mostly cached reads. Budget for it.
- An individual quota can run out within an hour of parallel runs: `AGY_ERROR … RESOURCE_EXHAUSTED (code 429): Individual quota reached … Resets in …`, exit 3, every run at once, with a reset hours away. A one-word probe can still answer after a real-sized prompt fails, so don't treat a passing ping as proof of quota.
- Fix rounds that continue a conversation can cost more than the first run, because the whole earlier context comes along.
- Ask the brief to write the report progressively, so a crashed run still leaves partial work.
