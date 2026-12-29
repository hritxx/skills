# Ledger: orders table

| ID | First seen | Finding | Decision | Reason |
|---|---|---|---|---|
| P-1 | test-author check, before build | Table should use a virtualised list | reject | Orders never exceed 200 rows per page; measured 14 ms render |
