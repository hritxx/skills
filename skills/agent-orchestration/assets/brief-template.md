# <ID>: <title> (<owning issue>)

## Goal

<One outcome and why it matters. For implementation, name the planned commit: `<area>: <change>`.>

<For implementation, cite the approved spec revision, the criteria this brief covers and the baseline commit. For repairs, use `fix-brief-impl-template.md` instead.>

## Tests that must pass

Locked at commit `<tests-commit>`. Do not edit, move or delete them: review checks they are byte-identical to that commit, and a run that changes them is rejected. If you believe a locked test is wrong, stop and explain why in the report.

- `<path/to/test-file>`

## What to change

- <Files or areas in scope.>
- <Repo rules from AGENTS.md that bite here.>

## Do not touch

- <Paths, data, or behaviour out of scope.>

## Done means

Run these, in order, from the worktree root. All must pass:

1. `<install or build command>`
2. `<test command>`
3. `<lint or typecheck command>`

## Rules

- Read `AGENTS.md` first and follow it, including its commit conventions.
- Never push, and never write to GitHub or any other remote service. Reading the web is fine only where this brief asks for research.
- Stay inside this working directory.
- Continue from any existing work in the tree; don't start over.
- Leave edits uncommitted in this worktree. The orchestrator owns staging, checkpoints, commits and landing.
- Resolve routine implementation choices within the approved scope. Record any unresolved product decision and return it to the orchestrator.
- Never put secrets in files, logs, or the report.
- Finish by writing an untracked `RUN_REPORT.md`: what you did, the pass/fail output of each done-means command, every choice the brief didn't settle, and the starting revision.
