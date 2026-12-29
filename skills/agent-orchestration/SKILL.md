---
name: agent-orchestration
description: Orchestrate headless worker agents (opencode, agy, Codex CLI, Claude Code) from an interactive session. You write the specs, locked tests, briefs and permission guards; workers implement or research in git worktrees; you review their diffs. Use when handing implementation, research or a fix round to another agent CLI, running workers in parallel, writing a brief or guard config for a headless run, choosing which agent CLI should execute a task, deciding which review findings to repair or when to stop a review loop, planning and landing commits from agent work, or verifying what a worker produced, including research citations and dates.
---

# Agent orchestration

You are the **orchestrator**: an interactive session that spends its budget on judgement (specs, tests, briefs, review). **Workers** are headless agent processes, on another model or plan, that spend theirs on execution. The **owner** (the human) approves priorities and every outward-facing action: pushes, issue comments, deploys.

The split solves three limits of one session doing everything: one plan pays for every file read and test run; long implementation runs fill the context window and planning degrades; and an agent that writes both the tests and the code makes them agree rather than makes them right.

Parallelism belongs in worker processes. Spawning subagents of your own model multiplies spend on your plan, which is the scarcest budget.

## The contract

Exactly three things cross from orchestrator to worker, and four come back:

- **In:** a brief (what and why, as markdown), committed tests (the acceptance bar), a guard (what the worker may touch).
- **Out:** worktree edits (and private checkpoints if the brief permits them), an untracked `RUN_REPORT.md`, a log, an exit code.

Any agent CLI with a headless mode fits this contract, so workers are swappable and the state lives in the worktree and shared run folder, where another orchestrator or a human can pick it up mid-flight.

## Workflow

Each package (one approved spec) moves through four gates in order: **spec approved → tests fail → tests pass → final sweep clean.** Data loads add a fifth: a validator passes and a domain expert signs off a before/after diff.

### 1. Set up the repo once

- `AGENTS.md` at the root: code rules, verify commands, commit conventions. It is the one rules file every vendor's agent reads. Point `CLAUDE.md` (or your harness's equivalent) at it.
- Keep task IDs, dependencies, briefs, the finding ledger, run reports, logs and screenshots in the project’s designated working area. An ignored orchestration folder is sufficient. Put lasting decisions in the project’s existing design records. Keep the location of the current task and run folder discoverable at handoff.
- Read the [commit policy](references/commit-policy.md) before you split work into briefs: one logical change, one brief, one planned commit.
- Add `/node_modules` to `.git/info/exclude` (shared by all worktrees) if you symlink dependencies into worktrees: a `node_modules/` ignore pattern matches directories, not symlinks.

Done when a fresh agent can read `AGENTS.md` → the owning issue → the run folder and know the full state.

### 2. Approve the specification

For implementation work, give the independent test author (you or a separate worker) the proposed requirements before approval. Ask how to verify each mandatory behavior and which existing behaviors must survive. Resolve material objections, record the acceptance criteria and relevant baseline examples in the spec or owning issue, and pin its approved revision in the brief. Any planning score is advisory. The owner decides subsequent scope changes.

When using cross-model deliberation, start with independent proposals, then exchange concrete objections. Before approval, check feasibility against the repository, ownership of dependencies, edge cases and non-goals. For existing features, capture the relevant baseline through a characterization test, fixture, screenshot or interaction trace.

Map each mandatory criterion to a check, and prove each check can see its fault: it fails on a known bad example, and it runs on named real data as well as a fixture. A check that compares null with null, or only ever sees a small sample, passes while production is wrong.

Done when every criterion has a proven check, no material objection is open, and the owner has approved the revision.

### 3. Cut a worktree and lock the tests

```bash
git worktree add ../<repo>-wt/<id>-<slug> -b <id>-<slug> <base>
```

Cut every branch from the base, never from another feature branch, so no run silently depends on unmerged work. Symlinking `node_modules` from the main checkout is safe only for runs that install nothing; a run that adds packages needs its own `npm ci`.

In that worktree, have the independent author write acceptance tests. Verify baseline checks pass and the new feature tests fail for the expected reason. The orchestrator locks the test paths in a private checkpoint on the work branch. Record its hash in the brief. The tests land in the same commit as their implementation.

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

Use deterministic commands for path checks, hashes, test results and review counts. Use a smaller worker for a narrow verification when sufficient. Reserve stronger reasoning for design, the full review, high-risk integration and disputed evidence. Use a reviewer from a different model family than the implementer; a same-family reviewer tends to agree with the code it reads.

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

For implementation work, read the [review protocol](references/review-protocol.md) before the first review. It defines the output audit, the three kinds of review (full, repair, final sweep), the finding ledger, and how to treat scores.

Record `git for-each-ref` and `git worktree list` before launch and compare both at exit: a worker refused a plain `git commit` can commit from a second worktree, which leaves HEAD where it was. Investigate any new ref, worktree or commit before accepting the result. Set the guard to match checkpoint ownership in the brief. The supplied guards default to orchestrator-owned commits where supported.

For every run:

1. Read `RUN_REPORT.md` and the log tail. A `run-worker: WARNING main checkout changed` line means HEAD or `git status` of the main checkout changed during the run, most likely because the worker left its worktree: inspect it before anything else. The check can't see edits to already-dirty or ignored files, and your own edits there trigger it too.
2. Inspect the actual diff and any uncommitted changes in the worktree. For the initial review compare the candidate with the package baseline. For repair verification compare it with the last reviewed candidate.
3. Confirm each locked test path matches its recorded revision in the candidate worktree. Before recording a new lock for added regression tests, verify that all earlier locked paths still match. Cite the current lock in the repair brief.
4. Confirm only paths the brief allowed changed, committed or not: `git diff --stat <base>..<branch>` plus `git status --porcelain` in the worktree. This is what catches writes through the shell.
5. Re-run the done-means commands yourself against a **fresh** server: kill the port first, so a stale server can't answer for old code.
6. Where data or responses change, compare against the previous version (parity fixtures).

Done when every item above has evidence you observed yourself. A worker's "all tests pass" or "all sources verified" is a claim, not evidence.

### 8. Fix round, then merge

For implementation findings, follow the review protocol:

1. Record a decision for every finding: `block`, `fix`, `defer` or `reject`. Only a `block` earns another review.
2. Write the repair brief from [assets/fix-brief-impl-template.md](assets/fix-brief-impl-template.md). It names the broken rule and every place that rule applies, not only the place reported.
3. Review each `block` repair, starting with what it cut to fit any limit.
4. After three reviews of the package with a blocker still open, change the approach. The protocol picks the move from the ledger.
5. Sweep the whole result once before landing.

Choose how to run the repair worker:

- **Resume** (pass the session id as the 6th argument to `run-worker.sh`) when the worker's earlier reasoning matters. A resumed run carries its whole earlier context and can cost more than the first run.
- **Fresh run** with a brief that points at the files, for a small fix. Cheaper.

When the sweep and your own checks pass on the same candidate, build the planned commits once and land them with the [commit policy](references/commit-policy.md). Publishing (push, PR, issue comment) waits for the owner's word.

## Parallelism

Plan by dependency, not head-count. A task whose *Needs* are all done is unblocked and can run now. Lanes run in parallel and meet only at explicit gates (e.g. one combined database reseed after several data fixes).

Independent tasks still collide on shared resources: one port for an end-to-end server, one database, one `node_modules`. Give each run its own port, or serialise those phases.

Budget one wave of parallel runs per quota window. Free and individual quotas run out in under an hour of parallel work and reset in hours; runs that die that way leave half-applied edits, so re-verify before continuing. Move independent work (reviews, audits) to another account or plan: a different model family on the same quota pool doesn't help.

## Research runs

When workers research (sources, citations, news, data fetches), their reports need mechanical checking: workers invent URLs and statistics even when told not to, and a page that loads is not proof of its date. Read [references/research-verification.md](references/research-verification.md) before reviewing any research output.

## When something goes wrong

A run that hangs, a green run that shouldn't be, a worker that edited the wrong tree: [references/failure-modes.md](references/failure-modes.md) lists each failure with its symptom and fix.
