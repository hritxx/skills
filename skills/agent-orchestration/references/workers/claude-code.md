# Claude Code as a worker

Tested with Claude Code 2.1.337 and, for the guard, 2.1.358 on macOS, December 2026. Check `claude --help` after an upgrade.

From a Claude Code orchestrator, a Claude worker spends the same plan you are trying to save. Use it when the orchestrator is another agent (Codex, opencode), or when the worker runs on a different account or API key.

## Invocation (what `run-worker.sh claude` runs)

```bash
claude -p "<brief>" --settings <guard.json> --setting-sources project --permission-mode dontAsk \
  --output-format stream-json --verbose [--model <model>] [--resume <session-id>]
```

- `--permission-mode dontAsk` denies anything not pre-approved by `permissions.allow`, so a headless run never waits on a prompt.
- `--settings` loads the guard file on top of the chosen sources.
- `--setting-sources project` leaves out user-level settings, so the owner's hooks and plugins don't run inside the worker. Project `CLAUDE.md` and `.claude/settings.json` still apply.
- `--bare` skips even more, but accepts only `ANTHROPIC_API_KEY` auth (never OAuth or the keychain), so it doesn't work for subscription logins.
- `stream-json` needs `--verbose` in print mode. The first event carries `session_id`: pass it back as the resume id. The final event is `{"type":"result", "is_error": …}`.

## Guard

A Claude Code settings file: `permissions.allow` / `permissions.deny`, plus the OS sandbox.

```json
{ "permissions": {
    "allow": ["Read", "Edit", "Write", "Glob", "Grep", "Bash"],
    "deny": ["Edit(./tests/**)", "Bash(git push:*)", "Bash(gh:*)"] },
  "sandbox": { "enabled": true, "autoAllowBashIfSandboxed": true } }
```

`Edit(...)` rules cover every file-editing tool. `./path` is relative to the working directory; `/path` would be relative to the settings file. `sandbox.enabled` runs shell commands under the OS sandbox (Seatbelt on macOS): writes are confined to the working directory and network goes through a proxy that allows only listed domains. Add `sandbox.network.allowedDomains` when the task needs a registry, e.g. for `npm ci`.

## Probe results (2.1.358, `assets/guard-claude-impl.json`)

| Action | Result |
|---|---|
| File tool writes an allowed path | allowed |
| File tool writes `tests/` | refused: `File is in a directory that is denied by your permission settings` |
| Shell `echo x > tests/f` | refused, by permission or by the sandbox |
| Shell write outside the worktree | refused: `operation not permitted` (sandbox) |
| `git push` | refused: `Permission to use Bash with command git push … has been denied` |
| `git commit` | refused: `Permission to use Bash with command git commit … has been denied` |
| Network (`curl example.com`) | refused by the sandbox proxy (`CONNECT tunnel failed, response 403`) |

With the sandbox on, this is the tightest of the four guards. Without it, shell commands are matched by prefix only and can reach anything the user can.
