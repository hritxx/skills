---
name: agent-orchestration
description: Orchestrate headless worker agents (opencode, agy, Codex CLI, Claude Code) from an interactive session. You write the specs, locked tests, briefs and permission guards; workers implement or research in git worktrees; you review their diffs. Use when handing implementation, research or a fix round to another agent CLI, running workers in parallel, writing a brief or guard config for a headless run, choosing which agent CLI should execute a task, or verifying what a worker produced, including research citations and dates.
---

# Agent orchestration

You are the **orchestrator**: an interactive session that spends its budget on judgement (specs, tests, briefs, review). **Workers** are headless agent processes, on another model or plan, that spend theirs on execution. The **owner** (the human) approves priorities and every outward-facing action: pushes, issue comments, deploys.

The split solves three limits of one session doing everything: one plan pays for every file read and test run; long implementation runs fill the context window and planning degrades; and an agent that writes both the tests and the code makes them agree rather than makes them right.

Parallelism belongs in worker processes. Spawning subagents of your own model multiplies spend on your plan, which is the scarcest budget.

## The contract

Exactly three things cross from orchestrator to worker, and four come back:

- **In:** a brief (what and why, as markdown), committed tests (the acceptance bar), a guard (what the worker may touch).
- **Out:** commits or edits on its branch, an untracked `RUN_REPORT.md`, a log, an exit code.

Any agent CLI with a headless mode fits this contract, so workers are swappable and the state lives in the repo, where another orchestrator or a human can pick it up mid-flight.

## Workflow

Each task moves through four gates in order: **spec approved → tests fail → tests pass → independent review.** Data loads add a fifth: a validator passes and a domain expert signs off a before/after diff.

### 1. Set up the repo once

- `AGENTS.md` at the root: code rules, verify commands, commit conventions. It is the one rules file every vendor's agent reads. Point `CLAUDE.md` (or your harness's equivalent) at it.
- Working memory in the repo, so nothing important lives only in a chat transcript:
  - `docs/worklog/checklist.md`: every task with an ID, lane, dependencies (*Needs*), state and evidence.
  - `docs/worklog/YYYY-MM-DD.md`: what happened that day, decisions, the URL of everything published, carry-over.
  - `docs/worklog/decisions.md`: decisions that outlive a day, each with its reason.
- An orchestration folder (e.g. `.orchestration/`, git-ignored) for briefs, guards and `logs/`.
- Add `/node_modules` to `.git/info/exclude` (shared by all worktrees) if you symlink dependencies into worktrees: a `node_modules/` ignore pattern matches directories, not symlinks.

Done when a fresh agent can read `AGENTS.md` → the checklist → the owning issue and know the full state.

### 2. Write and lock the tests

Write the acceptance tests yourself. Run the full suite and confirm that only the new tests fail, each with the expected message: a test failing on its own typo proves nothing. Commit them and record the commit hash; the brief cites it.

### 3. Cut a worktree

```bash
git worktree add ../<repo>-wt/<id>-<slug> -b <id>-<slug> <base>
```

Cut every branch from the base, never from another feature branch, so no run silently depends on unmerged work. Symlinking `node_modules` from the main checkout is safe only for runs that install nothing; a run that adds packages needs its own `npm ci`.

### 4. Write the brief

Copy [assets/brief-template.md](assets/brief-template.md). Done means: the goal, the locked test paths with their commit, scope limits, exact done-means commands, and the rules footer are all filled in. The brief is the worker's whole world; anything it does not say, the worker will guess.

### 5. Pick the worker and its guard

Choose by role and by how the guard is enforced. Read the worker's reference before its first run in a session; flags drift between versions.

| Worker | Guard file | Shell can escape the guard? | Reference |
|---|---|---|---|
| opencode | [guard-opencode-impl.json](assets/guard-opencode-impl.json), `-tests`, `-research` (research guards allow writes under `research/`: change that to the lane's folder) | yes, into denied dirs and outside the worktree | [references/workers/opencode.md](references/workers/opencode.md) |
| agy | [guard-agy-research.json](assets/guard-agy-research.json) | outside the worktree only | [references/workers/agy.md](references/workers/agy.md) |
| codex | sandbox mode `read-only` or `workspace-write` | no (OS sandbox), but no per-path rules and `git push` to a local remote works | [references/workers/codex.md](references/workers/codex.md) |
| claude | [guard-claude-impl.json](assets/guard-claude-impl.json) | no, with `sandbox.enabled` | [references/workers/claude-code.md](references/workers/claude-code.md) |

Guards stop honest mistakes; they are not security boundaries. Treat reads as unfenced: opencode, codex and claude read outside the worktree in probes, and agy's sandbox blocked one outside read but promises nothing. Keep credentials the task doesn't need out of the worker's environment and off the machine user's reach.

Every rule in a headless guard must resolve to allow or deny: a prompt with no human to answer it hangs or kills the run. Before trusting a new or edited guard, run [assets/probe-brief.md](assets/probe-brief.md) through it and check the disk, not the worker's report.

Use a reviewer from a different model family than the implementer; a same-family reviewer tends to agree with the code it reads.

### 6. Launch

`SKILL_DIR` below is the folder holding this file. From the orchestration folder:

```bash
WORKER_MODEL=<model> "$SKILL_DIR/scripts/run-worker.sh" <worker> <worktree> briefs/<id>.md <guard> <id>-<slug>
```

Launch each run as a **background task of your harness** (one that notifies you when the process exits), so you never poll. Logs go to `./logs/<title>.log`. The runner's own lines start with `run-worker:`: a `start` line first, `exit=<code>` last. Optional env: `WORKER_MODEL`, `WORKER_EFFORT`, `WORKER_TIMEOUT` (agy), `ORCH_LOG_DIR`. Run `run-worker.sh` with no arguments for the guard each worker expects.

For several runs, also start the watcher as a background task. It prints one line per state change (`STARTED`, `ERROR`, `RESULT`, `STALLED`, `EXITED`) and exits when all named runs are done:

```bash
python3 "$SKILL_DIR/scripts/watch.py" logs <id>-<slug> <id2>-<slug2>
```

When the owner asks for progress, `tail -c 300 logs/<title>.log` is enough. One process per task means each can be stopped alone.

### 7. Review

When a run exits:

1. Read `RUN_REPORT.md` and the log tail. A `run-worker: WARNING main checkout changed` line means HEAD or `git status` of the main checkout changed during the run, most likely because the worker left its worktree: inspect it before anything else. The check can't see edits to already-dirty or ignored files, and your own edits there trigger it too.
2. Read `git diff <base>..<branch>` (plus uncommitted changes), never the worker's summary of it.
3. Confirm the locked tests are byte-identical: `git diff <tests-commit> -- tests/` is empty.
4. Confirm only paths the brief allowed changed, committed or not: `git diff --stat <base>..<branch>` plus `git status --porcelain` in the worktree. This is what catches writes through the shell.
5. Re-run the done-means commands yourself against a **fresh** server: kill the port first, so a stale server can't answer for old code.
6. Where data or responses change, compare against the previous version (parity fixtures).

Done when every item above has evidence you observed yourself. A worker's "all tests pass" or "all sources verified" is a claim, not evidence.

### 8. Fix round, then merge

For findings, write a fix brief listing each finding with its evidence, then run the worker again:

- **Resume** (pass the session id as the 6th argument to `run-worker.sh`) when the worker's earlier reasoning matters. A resumed run carries its whole earlier context and can cost more than the first run.
- **Fresh run** with a brief that points at the files, for a small fix. Cheaper.
- **Score in a fresh session** and pin the commit hashes being scored: a scorer that resumes anchors on its own earlier numbers.
- **Stop after three rounds on the same finding.** A worker that hasn't fixed it in three tries is missing something the brief doesn't say: rewrite the brief, move the task to another model family, or take it to the owner.

Merge into the base when review is clean. Publishing (push, PR, issue comment) is yours, on the owner's word, and each published URL goes in the day file.

## Parallelism

Plan by dependency, not head-count. A task whose *Needs* are all done is unblocked and can run now. Lanes run in parallel and meet only at explicit gates (e.g. one combined database reseed after several data fixes).

Independent tasks still collide on shared resources: one port for an end-to-end server, one database, one `node_modules`. Give each run its own port, or serialise those phases.

Budget one wave of parallel runs per quota window. Free and individual quotas run out in under an hour of parallel work and reset in hours; runs that die that way leave half-applied edits, so re-verify before continuing. Move independent work (reviews, audits) to another account or plan: a different model family on the same quota pool doesn't help.

## Research runs

When workers research (sources, citations, news, data fetches), their reports need mechanical checking: workers invent URLs and statistics even when told not to, and a page that loads is not proof of its date. Read [references/research-verification.md](references/research-verification.md) before reviewing any research output.

## When something goes wrong

A run that hangs, a green run that shouldn't be, a worker that edited the wrong tree: [references/failure-modes.md](references/failure-modes.md) lists each failure with its symptom and fix.
