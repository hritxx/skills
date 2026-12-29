# Review 1: CSV exports, candidate 5d0c7aa

**R1. Blocker.** `src/exports/orders.ts:6` A customer name that starts with `=` is written to the CSV as is, so a spreadsheet runs it as a formula. Input: name `=HYPERLINK("http://x","y")`. Expected: the cell starts with a single quote. Spec AC-2: exported text never runs as a formula.

Verdict: REQUEST_CHANGES
