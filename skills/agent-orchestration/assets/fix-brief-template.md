# Fix round: <lane>

An independent checker fetched every URL you cited and scanned your report. Its findings are below. Fix every item, in place, in `<lane-folder>/`. Same rules as before (`AGENTS.md`); write only in your lane folder.

<If a date window applies: items must be published between YYYY-MM-DD and YYYY-MM-DD inclusive. Otherwise delete this line and the window clause in step 2.>

## What to do

1. **Dead links (404/410/DNS).** If the dead link is itself a finding (you tested it and the report says it returns 404, e.g. a broken advertised feed), keep it and make sure the report states the 404 with a `TESTED` label. Otherwise, search for the correct page and fetch it yourself. If it supports the claim, replace the link. If no live page supports the claim, delete the claim and any candidate row resting on it.
2. **Candidate rows.** Re-fetch every `url` in `candidates.jsonl`. Remove any row whose page you can't load or, when a window applies, whose page doesn't show a publication date inside it.
3. **Numeric claims.** Every number, percentage or statistic needs an evidence label and a source URL you actually fetched. If you can't source it, delete it or rewrite the sentence without the number. Never present an estimate as a fact.
4. **Evidence labels.** `DOCUMENTED` means the provider's own docs or terms; a paper or article about a product is `REPORTED`. Fix mislabelled rows.
5. **Blocked links** are not necessarily wrong. Leave them unless you know they are, but make sure no claim rests only on a page you couldn't read.
6. Append a `## Fix round` section to `RUN_REPORT.md`: every change and every deleted claim, one line each.

## Orchestrator notes

<Your own findings: wrong rankings, dates that the page contradicts, claims the audit found unsupported.>

## Checker findings

<Paste the lane's VERIFY.md here.>
