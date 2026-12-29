# Agent integration

How Aside works with each coding agent: what an agent sends in, what it can draw, and how to add one. Read this before you write a sensor, a surface or a plugin package. [card-rules.md](card-rules.md) covers the card itself, and [design.md](../design.md) has the decisions. Terms are in the [glossary](../glossary.md).

Only Claude Code in the terminal works today. The rest of the table is the plan.

## 1. What each agent allows

Checked on 22 December 2026, then again on 24 December with real installs (step 0, results in section 6). These move fast, so check again before building each adapter.

| Agent | Can we sense? | Can we draw inside it? | Plan |
|---|---|---|---|
| Claude Code: terminal, Desktop's Code tab, VS Code | Yes, mod events | Yes, line and card | Native |
| Codex CLI (0.180) | Yes, hooks, after the user approves them in `/hooks` | Yes. The footer can come from a plugin's MCP server, stable in 0.180. It replaces the whole footer and the user must pick it once in `/statusline` | Companion, footer row over SSH if picked |
| Codex in the ChatGPT desktop app | Yes, hooks | No route found | Companion |
| Antigravity CLI (1.6) | Yes, hooks | Yes, status line command. `stack_with_default: true` keeps the built-in line and adds ours below it | Companion, status row over SSH |
| Antigravity App and IDE | Yes, hooks | No quiet spot found | Companion |
| Grok Build terminal (Cursor was renamed to this on 30 November 2026) | Yes, hooks | Yes, a status line command, off until set in `~/.grok/config.toml` | Companion, status row over SSH |
| Grok Build window | Yes, hooks | No quiet spot found | Companion |
| Copilot CLI | Yes, its own hooks. The portable package is not confirmed | Yes, a status line command | Companion, status row over SSH |
| OpenCode (2.6) | Yes, plugin events. Plugins written for version 1 do not run in version 2 | Yes. `session.composer.top` is right above the prompt, and `session.panel` can hold the card | Native line and card |
| Claude Desktop, Chat tab | Not reliably. Anthropic's page said hooks are ignored; a newer version adds an exception | Only when asked, through a local extension | On request: "show today's cards" |
| Claude Cowork and other cloud agents | Hooks can run on a remote machine | No | Not supported. They cannot reach an engine on your computer |

Left out: Gemini CLI, reported to be enterprise-only since June 2026.

## 2. The two contracts

**From sensor to engine: a moment**

    {
      "v": 1,
      "kind": "work_started | tool_used | tool_failed | needs_user | work_ended",
      "agent": "codex",
      "session": "...",
      "key": "unique per event",
      "ask": "the user's request, cut to 500 characters",
      "tool": "shell | read | edit | search | web | mcp | other",
      "hints": ["ripgrep", ".ts", "stripe"],
      "interrupted": "true on work_ended when the user stopped the work",
      "own": "true when the session runs in the engine's own work folder"
    }

How it maps, for the first three agents:

| Ours | Claude Code mod | Codex | Antigravity |
|---|---|---|---|
| work_started | `turn.start` without `agentId` | `UserPromptSubmit` | `PreInvocation` with `invocationNum` 0 |
| tool_used | `tool.call`, after it returns | `PostToolUse` | `PostToolUse` |
| tool_failed | `tool.call` with `isError` | not reported: a failed command looks like an empty result | `PostToolUse`: `error` stays empty for a failed command, so read `Command exited with code N` at the start of `result` |
| needs_user | `session.state` with `waiting` | `PermissionRequest`, or `waiting` in the footer snapshot | no hook. The status line input has `tool_confirmation_pending` |
| work_ended | `turn.complete` | `Stop`, or an interrupt | `Stop` |

Rules for every sensor:

- It cleans the event **before** sending it. File contents, tool output, environment values, email addresses and full paths are dropped. Some agents include the user's email in every event, so sensors pick the fields they need and never forward the rest.
- It finishes within 50 ms, always exits with success, and sends back only that agent's "carry on" answer.
- It never adds text to the conversation, blocks a tool or changes a permission.
- `tool_failed` and `needs_user` hide the line only during a turn. A dialog that the user opens between turns is not a question from the agent.
- `key` lets the engine ignore repeats. This matters because some agents also load other agents' hooks, so one action can arrive twice.

**From engine to surface: the current state**

    aside line            the line as plain text, or nothing
    aside line --json     line and card id
    aside open <id>       the card
    aside today           today's cards
    aside not-for-me <id>

A surface that can run a command can use these. The companion listens on the socket for changes instead of asking again and again.

A surface asks for a line with its session name. The engine offers a new line only while that session is working. A line that was shown stays the answer after the work, until its card is opened or the next turn starts. So a surface may ask once more after `work_ended` and then stop: asking on and on would keep an idle engine running.

The companion gets the line from whichever session earned it, and work that is going on comes first. It skips a finished session whose agent keeps the line on its own screen. The daily limit covers the whole computer.

**The socket.** HTTP on `~/.aside/run/engine.sock`, readable by the user only. `ASIDE_HOME` moves the whole folder, so tests never touch the real one.

| Request | Answer |
|---|---|
| `POST /moment` | 204 always, so a sensor never waits on a decision |
| `GET /line?session=&surface=` | The line for that session, or an empty one. The first answer claims the topic |
| `GET /card/{id}`, `GET /latest`, `GET /today` | Cards. `/card/{id}` and `/latest` mark a card as opened and take its line away |
| `GET /usage` | How many cards and tries the day had, and the limits that this engine uses |
| `POST /not-for-me/{id}` | Saves the subject area, so later picks lean away |

## 3. Surfaces

1. **Native,** where section 1 allows it. Same look as [card-rules.md](card-rules.md), section 3.
2. **Companion.** A small pill at the edge of the screen. It is dim when there is a line and invisible when there isn't. Click it to open the card. It never bounces, makes a sound, takes focus or sends a notification. It hides during full-screen video and screen sharing where the system lets us detect that.
3. **Terminal viewer.** `aside watch` in a spare pane or tmux split. Cheap to build and works over SSH, so it comes first.

If a native surface is active for a session, the companion stays quiet for that session. You never see the same line in two places.

**Agreed look, 24 December 2026.** Two reviewers read the proposal separately and their objections are built in.

- **Order of the card:** subject and number, title, picture, words, why now, source, keys. The picture gives the idea before the reading starts.
- **The line is the mark and the title only,** then two spaces and the hint.
- **Where a key or button opens it** (Claude Code, OpenCode): a native line with `1: open` while the agent works, and `/aside: open` without a key after the reply. The hint hides while the prompt has text, because the key would only type.
- **Where no key works** (Codex, Antigravity, Grok and Copilot terminals): the clickable pill is the default, and the agent's own footer is left alone. Over SSH, or with the pill off, the status row shows the line with `aside` as the hint.
- **`aside` alone opens the latest card,** also after work ends. `/aside` in an agent opens the card of that session's line first.
- **Timing:** the line appears 10 seconds into a turn, never on a short one. It stays after the reply, until its card is opened or the next message is sent (changed on 29 December 2026). The pill fades over 2 seconds and waits while the pointer is on it. An opened card stays until closed.
- **Missed cards** are kept as `◇` in `aside today`, which numbers its rows. They are never pushed again.
- **The pill** grows to fit its title.

People already accept this kind of companion. Several open-source tools show many agents' sessions in the notch or menu bar, and one lists 31 agents. They show status. Aside shows ideas.

## 4. Plugin packages

One source folder builds separate plugin packages:

| Package | For |
|---|---|
| Codex (schema 1.0.0 or `.codex-plugin`, with `hooks` naming our file) | Codex 0.180 accepts only the 1.0.0 schema, not 1.1 |
| Antigravity (native `hooks.json`) | Antigravity. Its 1.1 support needs two feature flags |
| Portable (Agent Plugins 1.1: `plugin.json`, `hooks.json`) | Grok Build, Copilot CLI, once each passes a live check |
| Claude | Claude Code, with the mod |
| OpenCode | OpenCode |
| Claude Desktop extension (`.mcpb`) | "Show today's cards" in chat |

Do not ship one folder for all. Codex also reads `hooks/hooks.json`, the file Claude Code uses, so a shared folder could run every hook twice. Antigravity's own format uses the same file name as the portable one with a different layout.

Keep the hook command short and fixed, such as `aside hook codex`. Codex asks the user to approve a hook again whenever it changes, so changes belong inside the signed binary. Keep that binary outside the plugin folder: Codex also asks again when any file in the plugin changes.

## 5. Add an agent

1. Make a folder `agents/<name>` with the plugin, and an `agent.go` that meets the `Agent` interface in `internal/setup`.
2. Write one mapping from its events to our moments.
3. Record sample events from the real tool, with private details removed, and test the mapping against them.
4. Add the agent in `cmd/aside/main.go` and a line to the table in section 1.

If it needs a change in `internal/core`, the design is wrong, so stop and discuss it.

## 6. What was tried on real agents

**Results, 24 December 2026.** Run on macOS with Claude Code 2.1.358, Codex CLI 0.180.0 and Antigravity CLI 1.6.4, in throwaway folders.

| Question | Answer |
|---|---|
| Do events arrive in the terminal? | Yes in all three, including headless runs |
| Do events arrive in the Codex and Antigravity apps? | Not tested. Neither app is installed on this computer |
| Can a hook reach a socket under the home folder? | Yes in all three, including Codex in `read-only` and `workspace-write`, and Antigravity with `--sandbox` |
| Can the Claude Code mod reach it? | Yes, with `$.http.fetch` and `socketPath`, so the engine must speak HTTP on its socket |
| Does `ASIDE_CHILD` reach hooks in headless runs? | Yes in all three. `codex exec --ignore-user-config` still ran project hooks, so that flag is not a loop guard |
| Does anything fire twice? | Not from project files. With all three agents' hook files in one folder, each agent ran only its own. Not tested for installed plugins |
| Can a Codex plugin supply the status line? | Yes, documented, through an MCP server in the plugin. Not run yet |
| Does each agent load the portable package? | Not run. Antigravity needs two feature flags for it, so use its native format there |

Still to check in step 2: hooks from an installed plugin in Codex and Antigravity, and the Codex footer on screen.

**Installing the Claude Code plugin, 24 December 2026, on 2.1.358.** `claude plugin marketplace add <folder>` and `claude plugin install aside@aside` work without a screen. The plugin loads in place from that folder, so an upgrade only rewrites the files. Both commands write `settings.json` again in their own style, and removing the plugin leaves two empty objects in it. `aside remove` therefore puts the old file back itself.

## 7. Sources to read before coding

- Agent Plugins 1.1: https://agent-plugins.org/specification
- Codex hooks: https://learn.chatgpt.com/docs/hooks.md
- Antigravity hooks: https://antigravity.google/docs/hooks/
- Antigravity status line: https://antigravity.google/docs/cli/statusline/
- Claude Code mods: https://code.claude.com/docs/en/plugins/mods/events
- Claude plugin support by app: https://claude.com/docs/plugins/platform-support
- Grok Build hooks: https://docs.grok.com/build/agents-window/hooks
- OpenCode plugins: https://opencode.ai/en/docs/plugins
- Claude Code mods, how to make one: https://code.claude.com/docs/en/plugins/mods/create
- Claude Code mods, drawing: https://code.claude.com/docs/en/plugins/mods/interface
- Claude Code mods, all calls: https://code.claude.com/docs/en/plugins/mods/api

Read the types that Claude Code writes for the mod too. Installing a plugin from a repo needs Claude Code 2.1.337 or later.
