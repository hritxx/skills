# RUN_REPORT: #17 CSV export

## Done
- Added `exportReportCsv()` in `src/reports/export.ts` and a `GET /reports/:id/export.csv` route.
- Streamed rows with `csv-stringify` so large reports don't load into memory.

## Done-means
1. `npm ci` ✅
2. `npm test` ✅ 48 passed, 0 failed
3. `npm run lint` ✅

## Choices the brief didn't settle
- Dates are written as ISO 8601 in UTC.

## Commits
- 4c5d6e7 feat(reports): CSV export (#17)
