# Commit policy

The goal is a history people and agents can read, review, bisect and revert. That means fewer commits **that mean nothing**, not fewer commits.

The project's own policy wins wherever it speaks: read `AGENTS.md` and any commit policy it names for the integration branch, message form, checks, merge method and who may commit. The rules below fill the gaps.

| Term | Meaning |
|---|---|
| Integration branch | The shared branch releases come from, such as `main` |
| Work branch | A short-lived branch for one change, usually one per worktree |
| Logical change | One change a reviewer can understand, build, test and revert alone |
| Checkpoint | A commit that saves progress rather than describing a finished change |

## Keep three kinds of state apart

| Kind | Examples | Lives in | Kept |
|---|---|---|---|
| Working state | Briefs, ledgers, run reports, review rounds, logs, screenshots, checkpoints | Work branch, worktree, ignored folder or the PR | Until the change lands |
| Durable knowledge | `AGENTS.md`, decision records, open specs, runbooks, the glossary | The repository | While it is true: update in place, delete when superseded |
| Product history | Commits on the integration branch | The integration branch | Forever |

Review conclusions go in the decision record with the evidence that decided them. The rounds themselves stay out of the tree.

## Plan the commits before the work

One logical change, one brief, one commit. Name the planned commit in the brief's goal. Two independent fixes found together get two briefs, so either can be reverted alone. A package may hold several briefs.

Agents split a finished diff badly, so the boundaries come from the plan and are never worked out at the end.

An approved spec, decision record or runbook earns its own commit when it is approved, with no code attached.

## Checkpoint during the work

Workers leave edits uncommitted. The orchestrator checkpoints the work branch: the failing test lock, then each reviewed candidate. If a project lets workers checkpoint, name the branch in the brief, loosen the guard for that run and inspect the commits at exit.

Checkpoints never reach the integration branch. Land or delete a work branch within two working days.

## Land once, after acceptance

Build the product commits one time, when the final sweep has passed. Rebuilding them after every review round creates new faults in the split and its notes.

1. Bring in the current integration branch. If that changes behavior, review the affected delta and verify again.
2. Assemble the planned commits on a clean branch, each with its tests, changelog line and docs. Every commit builds and passes tests alone.
3. Compare the final tree with the accepted candidate. Explain any difference by the upstream changes.
4. Inspect the staged paths and leave out all working state.
5. Run the repository's commit check over the branch range, or check messages and diffs by hand.
6. Publish only with the owner's authorization. Squash-merge a PR that holds one logical change. Rebase-merge one that holds several. Keep merge commits off the integration branch.
7. Confirm the result, then remove the branch and worktree once nothing unmerged is left in them.

## Write the message

```
<area>: <what changed, for the person who uses or maintains it>

<What was wrong or missing, and what happens now. 1-4 lines.>

Verified: make test (315 of 315); browser check at 1440 and 390 px
Refs: #230, docs/design.md "Crawl budgets"
```

- **Subject:** at most 72 characters, no final period, plain words. Ticket numbers, round numbers and scores go in `Refs:` or stay out.
- **Body:** required for anything but a typo. Say why; the diff already lists the files.
- **Trailers:** `Verified:` carries commands and observed results. `Refs:` carries tickets, decisions and specs.
- **Agent attribution** is the team's choice. Follow the written rule. If there is none, ask the owner once and write the answer in `AGENTS.md`.

| Earns a commit | Stays on the work branch |
|---|---|
| `reports: stop CSV cells from running as formulas` | `WIP`, `fix tests`, `address review` |
| `docs: adopt the deployment runbook for the new host` | `review round 3 scores`, `handoff: update notes` |

## Enforce it

A rule that lives only in a document drifts. Where the project allows, add a commit check (subject, body, `Verified:`, banned words) that runs locally and in CI, a docs check for working-state files and broken links, ignore rules for worker files, and branch protection. In a monorepo, scope each check to the project's path.

## Rewrite shared history only with proof and permission

Applying the policy from now on is usually better than repairing old history. When a rewrite is worth it:

1. Push an annotated archive tag at the current tip. Confirm every commit cited in docs, tickets and deployments is reachable from it.
2. Rebuild on a temporary branch, with boundaries by logical change and deployment. Every deployed version keeps a commit with an identical tree.
3. Prove it: `git diff --quiet <old> <new>` on the tips, matching trees for each deployed version, passing tests on every commit claimed to build.
4. Publish an old-to-new table. Keep new work out of the rewrite.
5. Show the history, proofs and table, and get explicit approval before `git push --force-with-lease`. Tell everyone with a clone.
