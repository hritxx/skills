# Implementation review and repair

The reviewer finds faults and returns evidence. The orchestrator decides what each finding deserves. The owner decides changes to approved behavior.

A **package** is one approved spec with its own reviews. It passes through: audit → full review → decide → repair → repair review → final sweep. The loop ends when no blocker is left, never on a perfect score.

## Audit every output first

Before the first review or score, list every output the package can produce: views, periods, regions, roles, files, sizes, export formats. Test each one against the spec's rules, by script wherever a rule can be expressed as one. Run on real data as well as fixtures.

A reviewer who samples finds a different fault each round. An audit finds the whole class at once and leaves the reviewer the judgement calls.

Done when every output on the list has a result or is named as not examined.

## Brief the reviewer

Give a read-only assignment that pins the approved spec revision, the baseline before the package, the candidate revision, the previous candidate (for a repair), the audit results and the finding ledger. After the worker exits, inspect its diff and checkpoint it on the work branch, so every review compares exact revisions.

| Review | Covers |
|---|---|
| Full (review one) | The whole implementation against the spec, its invariants and the baseline. List every finding now. |
| Repair | The diff since the last reviewed candidate, each assigned finding, the repair's cut list, and every caller or output that depends on the changed code. |
| Final sweep | The whole result once more, including code no repair touched. Lead with scripts: links, counts, sizes, overflow, audit rules. If nothing changed since the last full review, that review is the sweep. |

Each finding states: ID, severity, the criterion or invariant it breaks, file and line, trigger, expected and observed behavior, whether the baseline already had it, the smallest acceptable correction, and how to verify it. The reviewer also names what it did not examine.

Tell the reviewer that an empty list is a valid result, that the spec, tests and code stay untouched, and that ledger entries marked `defer` or `reject` are settled: report one again only with new evidence.

It ends with one verdict: `APPROVE`, `REQUEST_CHANGES` (an evidenced blocker) or `ESCALATE_SPECIFICATION` (acceptance depends on an open product decision).

## Decide on every finding

Record a decision and its reason in the ledger before commissioning any test or repair.

| Decision | When | Next |
|---|---|---|
| `block` | The change breaks an approved criterion, or demonstrably harms correctness, security, compatibility, performance or maintainability | Repair, then another review |
| `fix` | A real but contained fault whose correction a command can prove | Repair, prove it with the command. The final sweep covers it; no extra review |
| `defer` | A fault the baseline already had, an optional improvement, or a new behavior | Record it for the owner |
| `reject` | Disproven, or a repeat with no new evidence | Record the disproof or link the earlier entry |

A plausible finding without evidence gets no decision yet: request the missing evidence, and settle it before acceptance.

A failing test shows a mismatch with an expectation, not that the expectation was approved. If the spec resets pagination on a filter change, a stale page is a `block`. Keeping filters in the URL is a new behavior, so it is a `defer` even when it arrives with a failing test. If delivery depends on the new behavior, the owner decides, the spec gets a new revision, and the test author updates only the affected expectations.

## Keep one ledger

One ledger per package, in the working area, in Markdown or JSON. Each entry keeps a stable ID through every round: first review and revision, criterion, evidence, decision with reason, **origin**, and on closure the fixing revision and verification result. Every new reviewer receives it.

| Origin | Meaning |
|---|---|
| `original` | In the first candidate, found now |
| `incomplete-fix` | The same rule still broken after a repair, or the repair's check cannot see it |
| `repair-regression` | Caused by a repair |
| `pre-existing` | In the baseline before the package |
| `unknown` | History does not settle it |

## Repair the class

Write the repair brief from [fix-brief-impl-template.md](../assets/fix-brief-impl-template.md). Group findings that share a cause.

1. **Name the broken rule, then list every place it applies**, including places the reviewer did not mention. "Print text is never smaller than on screen" applies to body text, tables and any element that replaces another in print.
2. **Cover all of those places with one check**, on real data where it exists. Have the independent test author write it. See it fail on the defective candidate for the expected reason, then lock it.
3. **When the repair must fit a limit** (pages, bytes, words, time), have the worker list what it cut and everything that pointed to it. A row cap that saves a page also strands every link to the dropped rows.

When no executable check fits, specify a repeatable inspection or measurement.

Done when every listed place passes the check and the cut list has no dangling reference.

## After three reviews, change the approach

Count every review of the package, the sweep and rechecks included. A new finding ID does not restart the count. If a blocker is still open after review three, the commonest origin in the ledger picks the next move:

| Commonest origin | Next move |
|---|---|
| `incomplete-fix` | Write the general check over every place before touching the code again |
| `repair-regression` | Split the repair, or change the implementer |
| `original` | Stop repairing and redo the audit over more outputs |
| Findings about new behavior | Take the scope decision to the owner |

Record the move and what would prove it before starting another round. The limit forces a new strategy. An evidenced blocker still blocks, whatever the count.

## Scored work

A score is information. It never starts a repair and never gates acceptance: two reviewers can differ by more than the gap being chased, and later rounds lower the score by finding older faults.

Start another round only for a fault that **misleads the reader or sends them to the wrong task**. List everything else as known gaps and give the list to the owner to accept. Prefer a count of wrong items over checked items ("3 wrong of 697") to a mark out of ten.

When a score is wanted, score in a fresh session and pin the commit hashes: a scorer that resumes anchors on its own earlier numbers.

## Accept

Accept the package when the final sweep has no open blocker, every `block` and `fix` entry has closure evidence, no material question is unanswered, and you have run the locked tests, path checks and done-means commands yourself on that candidate. If a verdict rests on a rejected finding, return the decision and evidence for a targeted recheck.

Then land it with the [commit policy](commit-policy.md).

## Measure the loop

For a machine-readable ledger, append one JSON object per review to `reviews.jsonl`: round, candidate, verdict, and a `findings` array (empty on approval) whose entries carry `id`, `decision` and `origin`. Put successful closure checks in a separate `verified` array.

```sh
jq -s '{reviews: length, by_origin: ([.[].findings[].origin] | group_by(.) | map({key: .[0], value: length}) | from_entries), by_decision: ([.[].findings[].decision] | group_by(.) | map({key: .[0], value: length}) | from_entries)}' reviews.jsonl
```

Compare similar packages over time before changing the three-review limit, which is a starting default.
