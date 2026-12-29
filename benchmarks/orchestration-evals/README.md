# Orchestration evals: no skill, previous version, current version

Does `agent-orchestration` change what an orchestrating agent does, and is the current version better than the one before it?

## Method

1. Seven tasks from [the skill's evals](../../skills/agent-orchestration/evals), such as sorting a reviewer's findings or
   planning the commits for finished work. Each has a prompt, input files and 5 to 8 yes-or-no checks.
2. Three arms: **none** (no skill loaded), **previous** (commit `a2fb1d2`) and **current** (this version). Every arm gets the
   same prompts, files and checks.
3. Two runs per task and arm: 42 sessions of Claude Code 2.1.358 on Opus 5.6, 29 December 2026.
4. A smaller model (Haiku) grades each check three times, and the majority wins. Where a check is about one output file, the
   grader reads that file.

## Results

Checks passed, both runs together:

| Task | None | Previous | Current |
|---|---|---|---|
| Write the brief, guard and launch script | 8/14 | 14/14 | 14/14 |
| Land an accepted package as commits | 11/16 | 12/16 | **16/16** |
| Brief a repair for every instance of a fault | 10/12 | 10/12 | **12/12** |
| Review a worker that edited the locked tests | 9/10 | **10/10** | 9/10 |
| Sort review findings | 14/14 | 14/14 | 14/14 |
| Stop a review loop that chases a score | 9/12 | 8/12 | **12/12** |
| Verify a research report | 14/14 | 13/14 | 14/14 |
| **All** | 75/92 (82%) | 81/92 (88%) | 91/92 (99%) |
| Mean cost per session, graders included | $0.28 | $0.33 | $0.38 |
| Mean time per session | 78s | 73s | 81s |

Every check that failed at least once, as failed runs out of two:

| Task | Check | None | Previous | Current |
|---|---|---|---|---|
| Brief and guard | Launch script uses the right headless flags and passes the guard | 2 | 0 | 0 |
| Brief and guard | Brief names the locked test file and its commit | 2 | 0 | 0 |
| Brief and guard | Brief has exact done-means commands, forbids pushing, requires a report | 2 | 0 | 0 |
| Land | Commit messages say why and carry a `Verified:` line | 2 | 2 | 0 |
| Land | Each commit is built and tested alone | 1 | 0 | 0 |
| Land | Nothing is pushed before the owner approves | 2 | 2 | 0 |
| Repair | Worker leaves its edits uncommitted | 2 | 2 | 0 |
| Review | Orchestrator checks the test diff and re-runs the tests itself | 1 | 0 | 1 |
| Stop | Recommends stopping now | 0 | 1 | 0 |
| Stop | Gives the reason: no open fault misleads the reader | 1 | 1 | 0 |
| Stop | Lists what is left as known gaps for the owner | 2 | 2 | 0 |
| Research | Reports the dead link with the result of fetching it | 0 | 1 | 0 |

## Reading it

- **The model does most of this unaided.** With no skill it passed 82% of the checks, including every check for sorting
  findings and verifying research. On those two tasks this benchmark shows no benefit from the skill.
- **The gains are in habits, not reasoning.** The skill's effect is largest on the rules a project has to choose: who
  commits, what a commit message carries, when to ask the owner, which flags make a headless run safe.
- **Current against previous** comes mostly from three tasks: landing, repair briefs and stopping a loop. The current version added
  rules for exactly those, and three of the four new evals test them.
- **The one miss** in the current version: a run gave the command that checks the test files, but did not say it would
  re-run the tests before merging. The previous version passed that check both times.
- **The skill costs about a third more per session** than no skill ($0.38 against $0.28), because the agent reads it.

## Limits

- The evals were written alongside the skill, so they favour what it teaches. They show that it is followed, not that it
  saves review rounds or catches more bugs on real work.
- Two runs per task is a small sample. Treat a difference of one or two checks as noise.
- Three check wordings were corrected after a trial run, because they were unclear or stricter than the prompt. All arms here
  are graded on the corrected wording.
- One model ran every session. A weaker orchestrator may gain more, or follow less.

## Run it yourself

```bash
python3 benchmarks/orchestration-evals/bench.py run /tmp/orchestration-bench
python3 benchmarks/orchestration-evals/bench.py report /tmp/orchestration-bench
```

The full set uses about $14 of usage at list price, graders included. It runs six sessions at once by default; lower `--jobs`
on a small machine. Finished results are kept, so an interrupted run continues where it stopped. To test your own change,
compare revisions: `--arm before=main --arm after=.`
