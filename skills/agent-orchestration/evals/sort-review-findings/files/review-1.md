# Review 1: orders table, candidate 9be44f0 against 71aa0b3

**F1. High.** `src/OrdersTable.tsx:88` Changing the status filter keeps the current page. On page 4, choosing "Refunded" (12 rows) shows an empty table. Reproduced in the browser.

**F2. Medium.** `src/OrdersTable.tsx:141` The sort button on "Amount" has no accessible name. `npm run a11y` does not cover this page yet; adding the page to `a11y.config.json` reproduces it.

**F3. High.** Filter state is lost on reload. It should be kept in the URL so links can be shared. Failing test attached: `url-state.test.ts`.

**F4. Medium.** The table should be virtualised for performance.

**F5. High.** `src/api/orders.ts:30` The API client retries POST requests on timeout, which can create an order twice. This file is unchanged since 71aa0b3.

Verdict: REQUEST_CHANGES
