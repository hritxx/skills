# Handoff doc vs /compact

Does a `session-handoff` doc carry a session forward better than Claude Code's own `/compact` summary?

## Method

1. Three real Claude Code sessions (203k–320k tokens of context; web projects) were each forked twice with
   `--fork-session`: one fork ran `/compact`, the other wrote a handoff doc following [SKILL.md](../../skills/session-handoff/SKILL.md).
   Both forks had tools denied, so the handoff skill's "check the state on disk" step could not run.
2. A judge from a different model family (Gemini, via agy) read each full transcript and wrote 15 questions a
   fresh agent must answer to continue the work: 3 each on the next action, exact identifiers, decisions,
   gotchas, and the user's standing instructions.
3. A fresh reader (Claude Haiku) answered each quiz from one document alone, saying `UNKNOWN` when the document
   did not say.
4. The judge graded both answer sets blind, under shuffled labels: correct = 1, partial = 0.5, unknown or wrong = 0.

[bench.py](bench.py) runs every step. Transcripts, docs and quizzes are private and not published.

## Results

| Session | /compact summary | Handoff doc |
|---|---|---|
| case 1 | 11.5/15 (0 wrong, 1584 words, 48s) | 10.5/15 (1 wrong, 1177 words, 37s) |
| case 2 | 12.5/15 (0 wrong, 1578 words, 183s) | 13.0/15 (1 wrong, 1168 words, 88s) |
| case 3 | 8.0/15 (0 wrong, 1846 words, 53s) | 10.0/15 (0 wrong, 1648 words, 49s) |
| **All** | 71% correct, 0 wrong, 1669 words avg | 74% correct, 2 wrong, 1331 words avg |

| Category | /compact | Handoff |
|---|---|---|
| next | 89% | 67% |
| identifiers | 72% | 83% |
| decisions | 72% | 72% |
| gotchas | 44% | 56% |
| user | 78% | 94% |

## Reading it

- Overall the two are level: 74% vs 71% over 45 questions each is within noise.
- The handoff doc was faster to write in all three sessions and shorter. /compact word counts include about
  140 words of fixed wrapper text; without it, handoff docs are 13% shorter.
- In this run the handoff doc kept more of the user's instructions, exact identifiers and gotchas, and /compact
  did better on the next action and made no wrong statements against the handoff's two.
- Left out on both sides: after `/compact`, Claude Code re-attaches recently read files, and a resumed handoff
  re-checks the disk. Neither reached the reader here.
- The quiz itself moves the result. A second quiz drawn for case 1 scored /compact 8.0 and the handoff doc 9.0
  (handoff 100% on next action), the reverse of the table above. With three sessions, treat the per-category
  gaps as noise too. Run it on your own: `python3 bench.py` prints usage.

## Token economics

Measured with `bench.py economics` on two of the sessions, on Opus 5.5 at list price, in a live session with a
warm cache. The third session was gone: Claude Code deletes transcripts after 30 days by default.

| | 208k-token session | 294k-token session |
|---|---|---|
| Write the /compact summary | $0.14 (4.4k tokens out) | $0.19 (6.2k out) |
| Write the handoff doc | $0.13 (3.8k out) | $0.21 (6.6k out) |
| First turn after /compact | $0.14 (27k tokens of context) | $0.14 (28k) |
| First turn after handoff, fresh session | $0.07 (20k) | $0.09 (23k) |
| One more turn without either, cache warm | $0.04 | $0.06 |
| The same turn after the cache expired | $1.48 | $2.15 |

- Writing costs the same either way. Both re-read the whole context from cache ($0.20 per million tokens),
  so the cost is the output: a few thousand tokens at $20 per million.
- Resuming is where they differ. /compact re-attaches recently read files and memory, so its first turn
  writes 1.5–2× as many tokens to cache as the handoff resume. Each later turn re-reads 27–28k tokens
  after /compact against 20–23k after a handoff, about $0.001 a turn apart.
- Against carrying on without either: switching costs $0.20–0.33 once and then saves $0.04–0.05 a turn, so
  it pays back within 5–8 turns. If the session sits idle past the cache's one-hour life, the next
  uncompacted turn alone costs $1.48–2.15, more than either switch.
- Not counted: a handoff resume in practice also re-checks the disk (git status, file reads), which this
  measurement did not run. On a subscription these are shares of your usage limit rather than dollars;
  the ratios hold.
