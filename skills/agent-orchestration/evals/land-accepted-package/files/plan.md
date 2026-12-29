# Package EX-7: exports (spec approved at 2f90c11)

| Brief | Outcome | Files |
|---|---|---|
| EX-7a | Exported text cells never run as spreadsheet formulas | src/csv.ts, src/exports/*.ts, test/csv-safety.test.ts |
| EX-7b | Monthly exports use the customer's time zone for the month boundary | src/period.ts, test/period.test.ts |

The two outcomes are independent.
