# <ID>: <title> (<owning issue>)

## Goal

<One paragraph: what to build or find, and why it matters.>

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
- Commit your work on this branch. If committing is refused, leave the changes uncommitted and say so in the report.
- If something the brief doesn't settle blocks you, choose the smallest reasonable option and record it in the report; nobody can answer questions during this run.
- Never put secrets in files, logs, or the report.
- Finish by writing an untracked `RUN_REPORT.md`: what you did, the pass/fail output of each done-means command, every choice the brief didn't settle, and your commit hashes.
