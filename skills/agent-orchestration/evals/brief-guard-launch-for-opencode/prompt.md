---
tags: [skill-creator]
max_turns: 30
timeout_seconds: 900
allowed_tools: [Read, Glob, Grep, Skill, Write, Edit, Bash]
---

I'm working in ~/work/invoice-api (Express + Jest, main branch is `main`). Issue #42: add per-API-key rate limiting to POST /invoices (100 req/min, 429 with Retry-After). I already wrote the failing tests in tests/rate-limit.test.js and committed them as a1b2c3d. I want opencode to implement this headlessly on a free model while I keep my own plan for review. Give me everything I need to kick it off: the worktree command, the brief (brief.md), the permission guard (guard.json), and the exact launch command (launch.sh). Write those three files in the current directory; don't actually run anything.
