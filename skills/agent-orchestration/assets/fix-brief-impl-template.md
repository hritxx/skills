# <ID> repair <N>: <title>

Repairs the accepted findings below. The approved spec at `<spec revision>` still governs. Edits from earlier rounds are in this worktree: keep them.

- **Baseline:** `<commit before the package>`
- **Last reviewed candidate:** `<commit>`
- **Planned commit this belongs to:** `<area>: <change>`

## Repairs

<One block per cause. Group findings that share a cause.>

### <Finding IDs>: <the fault in one line>

- **Decision:** <`block` or `fix`>
- **Evidence:** <file:line, trigger, expected and observed>
- **Broken rule:** <the rule in general form, e.g. "every comparison source equals the report's baseline">
- **Every place it applies:** <all of them, reported or not. Mark which ones the reviewer named.>
- **Check that covers them all:** <locked test path and commit, or the exact command. Say which real data it runs on.>
- **Smallest acceptable correction:** <observable result, not a design>

If you find another place where the broken rule applies, repair it too and add it to the report.

## Limits

<Pages, bytes, words or time this repair must stay inside. Otherwise delete this section.>

If you cut or cap anything to stay inside a limit, list in the report what was cut and every link, count, note or caller that referred to it, and what each one points to now. If nothing acceptable fits, stop and report two or three ways to fit.

## Leave alone

- Locked tests: <paths> at `<tests-commit>`
- Deferred and rejected findings: <IDs>
- <Other paths or behavior out of scope>

## Done means

1. <The check for each repair above>
2. `<test command>`
3. `<lint or typecheck command>`

## Rules

- Read `AGENTS.md` first and follow it.
- Stay inside this working directory. Never push or write to a remote service.
- Leave edits uncommitted. The orchestrator owns checkpoints, commits and landing.
- Never put secrets in files, logs or the report.
- Finish by writing an untracked `RUN_REPORT.md`: per finding, every place checked and its result; the cut list; each done-means command with its output; anything not done.
