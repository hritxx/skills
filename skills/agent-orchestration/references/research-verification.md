# Verifying research output

Research workers invent sources. Across several parallel research lanes, checks found invented news items on pages that don't exist (one cited a git commit hash 44 hex characters long), unsourced statistics ("over 60% of…"), and precise-looking percentages with no source. Brief rules ("never invent URLs", evidence labels) reduced this but didn't prevent it. Workers also reported "all sources TESTED live" and meant it. The fix is mechanical, and it is the orchestrator's job, never the worker's self-report.

## The lane contract (put this in research briefs)

- Each lane writes only in its own folder, e.g. `research/<lane>/`: `REPORT.md`, optional `candidates.jsonl`, and the untracked `RUN_REPORT.md`.
- Every claim carries an **evidence label**, and every label except `ASSUMED` comes with the URL the worker actually fetched:
  - `TESTED`: the worker ran or fetched it and saw the result itself.
  - `DOCUMENTED`: the provider's own docs or terms.
  - `REPORTED`: a third party (article, paper, post) says so.
  - `ASSUMED`: inference; no source.
- Every number (percentage, count, multiplier) has a label other than `ASSUMED` and a URL, or it is deleted.
- `candidates.jsonl`, when the lane collects items: one JSON object per line with at least `url`, and `published_at` when a date window applies.
- Write the report progressively, so a crashed run leaves partial work.
- Downloads go to `research/<lane>/sources/` (git-ignored) with a manifest of URL, date, size and checksum per file.

## The checks

`$SKILL_DIR/scripts/research_checks.py` (Python 3.8+ stdlib plus `curl`) fetches politely: in parallel across hosts, one request per second per host.

If the shell has no network, the script marks every URL unreachable, which says nothing about the links. Fetch each URL with your harness's web tool instead and record the status it returns. Report a link as unchecked only when that fails too.

1. **Links and claims**, after every research run:
   ```bash
   python3 "$SKILL_DIR/scripts/research_checks.py" links research/<lane> [--window 2027-03-01 2027-03-07] [--required url,title,published_at]
   ```
   Fetches every cited URL; buckets each one as dead (404/410/DNS), unreachable, other HTTP error, or blocked (401/403/429…, not necessarily wrong); flags numeric claims missing a label or a URL (a heuristic: percentages, multipliers and counts of 10 or more; small counts and bare years are not flagged); checks candidate rows for shape and window. Writes `research/<lane>/VERIFY.md`; exits 1 when anything needs fixing.

2. **Page dates**, when items must fall inside a window:
   ```bash
   python3 "$SKILL_DIR/scripts/research_checks.py" dates research/<lane>/candidates.jsonl --window 2027-03-01 2027-03-07
   ```
   A page that loads is not proof of its date. One lane attributed many "this week" links to archive pages from previous years: the URLs were real, so the link check passed. This reads each page's own date. Structured dates (meta `article:published_time`, JSON-LD `datePublished`, API `published_at`) are trusted. A `<time>` element, an RSS `pubDate`, or the first date in the text is only a **hint**: in practice those matched dates inside an advisory's body and on an embedded tweet. Hints land in `hint_only` / `hint_outside_window` for a human look, never in `outside_window`.

3. **Independent audit**, before you rely on a lane's conclusions:
   ```bash
   python3 "$SKILL_DIR/scripts/research_checks.py" sample 10 audit.jsonl research/<lane-a> research/<lane-b>
   ```
   A reproducible random sample of cited claims. Give it to a worker from a **different model family**, read-only, with the brief "re-fetch each URL and say whether the page supports the claim as stated". This is what catches claims whose links work but don't say what the worker says they say.

## The fix round

Fill in [../assets/fix-brief-template.md](../assets/fix-brief-template.md) with the lane's `VERIFY.md` and your own notes, run it (resume the lane's session when its earlier reasoning matters), then run the checks again. A single round typically takes a lane's dead links to zero, with every change logged in `RUN_REPORT.md`.

## Rankings and summaries

An LLM ranking follows popularity unless you steer it: given scores, sources and an impact rubric, a first "top ten" nearly matched a popular aggregator's order and missed a whole category. A steering brief that named the lens (reach among the target audience, not audience size), suggested merges, and required every headline number to be quoted from a fetched page fixed it in one round. Treat the owner's approved rankings as calibration data for the next brief.
