# Status

What works today and what comes next. Update it with every change that a user would notice.

## Works today

| Part | State | Checked by |
|---|---|---|
| Real cards from the task at hand | Works | Tests, three live sessions, `aside try` |
| Line and card in the Claude Code terminal | Works, on macOS | Tests, three live sessions started with `--plugin-dir` |
| The line stays after the reply | Works, on macOS | Tests, and a real session with a stand-in for the engine and the model, 29 December 2026 |
| `install.sh`, `aside setup`, `doctor`, `remove` | Works, on macOS with Apple chips | Tests, and a full run in a temporary home on 24 December 2026 |
| Builds for Linux and for Macs with Intel chips | Built, never run | Nobody yet |
| A session that uses the installed plugin while signed in | Made 10 cards from 25 to 29 December 2026. Whether each line was drawn is not known | The owner's install |

## Next

1. The owner installs Aside and judges 20 real cards. At least 15 must be worth telling a friend. If not, fix the picking prompt first.
2. The owner answers the open questions in [design.md](design.md).
3. The first release with downloads: a release page, and its address in `install.sh`. The source is public in `hritxx/skills`, in the folder `aside`.
4. The GitHub book: pull, commit, push and the index ([card-rules.md](specs/card-rules.md), section 7). On a new computer the user installs Aside and names the book repo, and the full history arrives with the first pull. Settings to add then: the book repo and subjects to avoid.
5. The steps below.

## Build order

Stop after each step so the user can try it. Step 0, checking what each agent allows, is done. Its results are in [agent-integration.md](specs/agent-integration.md), section 6.

**Step 1. Engine, viewer and Claude Code.** The full path with real cards. Reuse the agreed look. The code is done, the 20 cards are not judged yet.

**Step 2. Codex CLI and Antigravity CLI.** This proves the design. Freeze the sensor contract after this step, not before.

**Step 3. Companion.** This brings in the Codex app, the Antigravity App and Grok Build. Spend one day comparing Tauri and Wails for the window, then pick one.

**Step 4. The rest.** OpenCode, Copilot CLI, the Claude Desktop extension, installers and signing.

## Done when

The card:

- [ ] Typing is never interrupted, and the agent's replies are the same with Aside on or off
- [ ] The same topic under two names produces one card
- [ ] A topic shown on one machine never shows on the other after a sync
- [ ] Two sessions open at once don't show the same card or go past the daily limit
- [ ] With the network off, there is no error on screen
- [ ] A search of the book repo finds no project names, paths or code
- [ ] After 20 real cards, the user would tell a friend about at least 15. If not, fix the picking prompt first

The agents:

- [ ] A topic shown in Claude Code never appears in Codex or Antigravity on the same computer
- [ ] Removing any one agent changes nothing for the others
- [ ] Adding OpenCode in step 4 needed no change in `internal/core`
- [ ] 95 of 100 hook calls finish within 10 ms
- [ ] With the engine stopped, no agent shows an error or slows down
- [x] `aside remove` leaves every agent's settings as they were (one agent so far)
- [ ] The private data test finds nothing
