# Design

How Aside is built and why. For anyone who changes the code or judges a change to it. [vision.md](vision.md) says what it is for, [specs/card-rules.md](specs/card-rules.md) and [specs/agent-integration.md](specs/agent-integration.md) hold the exact rules, and [status.md](status.md) says what exists today. Terms are in the [glossary](glossary.md).

## Start from what the job needs

Remove every product name and Aside does four things:

| Job | Question it answers | Depends on the agent? |
|---|---|---|
| Sense | What is being worked on right now? | Yes |
| Decide | Is there something worth telling, and is it new? | No |
| Remember | What has already been shown? | No |
| Show | Where does the line appear? | Yes |

Three things follow:

1. **Decide and Remember must live outside every agent.** "Never repeat" is a promise about you, not about one tool. If each tool kept its own list, you would see the same card in Codex and in Claude Code.
2. **Sense and Show must be separate parts.** Some agents tell us what they are doing but give us no place to draw. If one plugin had to do both, those agents could not be supported.
3. **We need one place to draw that no vendor controls.** Otherwise the feature exists only where a vendor allows it.

## Shape

      Claude Code   Codex   Antigravity   others
           \          |          /          /
            sensors: one small mapping each
                      |
                 [ the engine ]  <-->  the book (GitHub)
                      |
           /          |           \
     inside the    companion      terminal
     agent's own   (small desktop   viewer
     screen         pill)

- **Engine:** one program per computer. It holds all the rules.
- **Sensor:** turns one agent's events into our own words. No rules inside.
- **Surface:** draws what the engine gives it. No rules inside.

Dependencies point inward. The engine never contains an agent's name. A test searches its source and fails if it finds one.

In the code, that is:

| Path | Holds | May import |
|---|---|---|
| `internal/core` | Every rule: `privacy`, `card`, `book`, `source`, `maker`, `engine` | Only itself |
| `internal/provider` | One file per model program. Text in, text out, no tools | core |
| `internal/viewer` | Cards as plain text | core |
| `internal/setup` | Putting a plugin into an agent and taking it out | nothing of ours |
| `agents/<name>` | One plugin, and how to install it | setup |
| `internal/cli` | The commands | all of the above except `agents` |
| `cmd/aside` | Joins the parts and names the agents | everything |

## What it remembers

- `~/.aside/book` is the lasting record. It will be a git repo (not built yet).
- `~/.aside/state.db` (SQLite) holds claims, daily counts and local notes. If it is deleted, claims are rebuilt from the book.
- Claim a topic and count it against the daily limit in one transaction. Tried with 8 processes competing for 6 topics and a limit of 4: exactly 4 were claimed, with no repeats.
- **Known limit:** two computers that are both offline can pick the same topic, because neither can know. Once the git part is built, the engine must pull before each claim when it is online. After a clash, the older card stays.

All of it is in `~/.aside`, or the folder that `ASIDE_HOME` names:

| Path | What | If you delete it |
|---|---|---|
| `book/` | The cards | They are gone, and their topics can come back |
| `state.db` | Claims, daily counts, "why now", avoided subjects | Claims come back from the book, the rest is gone |
| `config.json` | Limits and models, if the user wrote one | The defaults apply |
| `engine.log` | How long each step took, and why there was no card | Nothing |
| `bin/`, `plugins/`, `backup/` | The program, the plugins, the settings from before setup | Run `install.sh` again. Without the backup, `aside remove` cannot restore the exact old file |

## Install, upgrade and remove

`install.sh` gets the program, by download or from a clone, checks a download against its published SHA-256, puts it in `~/.aside/bin`, links it into `~/.local/bin` if that is on the `PATH`, and runs `aside setup`. It never edits a shell file and never needs root.

`aside setup` finds the agents, says what it will change, asks, keeps a copy of the settings, writes the plugin and installs it with the agent's own commands. If that fails or the user stops it, the agent is put back as it was. An upgrade is the same script again: only Aside's own folder changes, so it does not ask.

`aside remove` undoes setup. It compares the settings now with the copy. If only our part differs, the old file goes back byte for byte. If the user changed something, their file stays and only our part goes. The cards always stay.

## Model calls

The engine asks a provider for text and gets text back. The model gets no tools.

| Provider | Note |
|---|---|
| `claude -p` | Default for personal use, with your own signed-in Claude Code. Plan limits assume ordinary, individual use. Developers of shared products are told to use an API key, so this is an open question below. Its docs say `--bare`, which ignores the plan login, will become the default for `-p`: check on every update |
| `codex exec` | Allowed, with your own signed-in Codex. Not built yet. The owner's decision, 24 December 2026 |
| `agy -p` | Off. The terms allow headless use and calling it as a tool, but ban using it as "a raw model proxy for an external agent loop or inference backend", which is close to what we would do |
| API key | Paid per use, the clearest terms |
| Local model | Free and private. Writing quality must pass the 20-card test |

Always run the vendor's own program. Never copy its login token.

**The loop trap.** Running `claude -p` or `codex exec` can fire our own hooks, which would call the model again without end. Use two guards: set `ASIDE_CHILD=1` on every call, and make the sensor stop when it sees it. The engine also ignores any session running in its own work folder. Test both guards separately.

## Safety

- Only your user account can open the socket and the files in `~/.aside`.
- Source pages are untrusted text. Remove control and escape characters before anything reaches a terminal, or a web page could send commands to it.
- Text in a source page is never treated as an instruction.
- "Why now" stays on the computer. For hints, see the open question below.
- The installer refuses a download whose checksum is not the published one. That finds a damaged file. It does not find a changed release page, so release files must also be signed before Aside is offered widely.

## Tests that matter

- **Recorded events.** Save real events from each agent, with private details removed. Every sensor must turn them into the expected moments. When a vendor changes something, this fails first.
- **Same story, every agent.** Play one work session through each sensor. The engine must make the same decision.
- **Engine off, slow or crashed.** The agent must behave as if Aside were not installed.
- **Double events, two agents at once, sleep and wake.**
- **Private data.** Put a fake key, email and file path in the events. Search the socket traffic, database, model prompts and book. They must appear nowhere.

## Decisions

### A local engine, not a skill or an MCP server

With a skill or an MCP tool, the model decides when to run it, and the result lands in the chat. We need the opposite on both counts. MCP is used only for "show me today's cards".

### The engine starts when needed

The first event starts it and it stops after 30 idle minutes. There is no service to install. It listens on a private local socket (a named pipe on Windows), not a network port, so web pages cannot reach it.

### One small compiled binary, in Go

An agent may run a hook on every tool call and wait for it. In a test on a Linux machine, sending one event took this long (median of 60 runs):

| Go | Python | Node |
|---|---|---|
| 2.4 ms | 17.9 ms | 23.7 ms |

It also means nobody has to install Node or Python.

### Our own event words

Agent Plugins 1.1 defines five shared hook events, which is very useful as input. But not every agent uses it, and vendors rename things. So we translate at the edge and keep our own small set inside ([agent-integration.md](specs/agent-integration.md), section 2).

### Show at most once

A topic is claimed in the database just before it is drawn. If the computer crashes in between, you lose one card. The other choice could show a card twice, which the owner ruled out.

### You choose one model provider

It does not switch with the agent you are using, so quality and cost stay predictable (see "Model calls").

### Do not freeze the sensor interface until three real agents use it

Two examples can agree by accident.

### Made while building the engine

- **Work on a card starts 4 seconds into a turn.** Very short turns then cost no model call, and the first tools are known.
- **One card is made at a time** on the computer. A card that is late waits for the next turn in its session.
- **The writer never sees the request.** It gets the source page and a general sentence about the link. Only the picking step sees the cleaned request, and only that step writes "why now". So the text that is saved to the book cannot quote the task.
- **Limits are checked before the facts,** not after. A rewrite then still goes through the fact check.
- **Web addresses go to known sites only,** also after a redirect. A model picks the address, so an open list would let a request steer data to any host. A page name that matches a code name from the request is refused too.
- **Two loop guards.** `ASIDE_CHILD` stops the sensor. A session in the engine's own work folder is marked `own` and the engine ignores it.

### One program that carries the plugins

The plugins are inside the program (`go:embed`), so one download holds everything, and a plugin always matches its program. The other choices were a plugin repo that the agent downloads itself, which can drift from the program, and a package manager, which still leaves the plugin to install. A package for `brew` can come later and call the same `aside setup`.

### The agent's own commands change its settings

We do not write into the settings file of an agent, except to put the old file back. An agent's own commands know its format, and keep working when that format changes.

### The card looks like a specimen label

The owner chose this on 24 December 2026 from three sketches, made after looking at card designs on Pinterest. The frame, the typed fields and the number come from [old museum labels](https://www.pinterest.com/ideas/museum-label-format/938951643292/). The colour for each subject comes from a [fun-fact card deck](https://www.pinterest.com/ideas/trivia-card-design/918973066210/). The other two sketches were a coloured bar down one side, and a plain gallery label without a frame.

The engine works out the number and gives each subject one of five colour numbers. A surface only turns that number into a shade of its own theme. Neither is written to the book, because both can be worked out again. If `state.db` is lost, cards from the same day may be numbered in another order.

### The line stays after the reply

Decided by the owner on 29 December 2026. Before, the line went away when the work ended, which is when a person looks at the screen again. Of the first 10 lines, 4 were up for about 25 seconds or less, and none of the 10 was opened. Now it stays until its card is opened or the next message is sent. After the reply it has no key, because `1` may be the answer to a question from the agent.

### 10 cards and 30 tries a day

The owner raised the cards from 4 to 10 on 29 December 2026. On 28 and 29 December the 4 cards were used up, and nothing said that no more would come. So `aside doctor` and the log now say it. The tries went from 12 to 30 because on 29 December only 4 of 9 tries became a card, so 12 tries would give about 5 cards. The price is more use of the user's plan.

### One exception to the usual repo standard

There is no `skills-install` target and no skills lock file. Both point to a private registry, and this repo is public.

## Not doing

Do not build in version 1: cloud agents, team sharing, an account system, a plugin store for third-party sensors.

## Open questions

| Question | Why it is open | Owner |
|---|---|---|
| May program names and file types (`rg`, `.ts`) go to the model that picks a topic? | `specs/card-rules.md` section 6 needs them there, and that is how it works now. The first design said hints stay on the computer | The owner of Aside |
| Which repo holds the cards? | The program is in the public repo `hritxx/skills`. The cards need a private one | The owner of Aside |
| The product name | "Aside" is a working name. The license is MIT, as for the whole repo | The owner of Aside |
| Do other people need an API key instead of a plan login? | See "Model calls" | The owner of Aside, before the first release with downloads |
| When is Aside done, and when should it stop? | See [vision.md](vision.md) | The owner of Aside |

## What already exists

`njp-coder/meanwhile` (MIT, last changed 3 October 2026) is the closest. It is a Claude Code mod that shows one lesson a day above the prompt while Claude works. It picks from the day's tech news and the project's dependencies, not from the task. It works in one agent, and its README mentions no check against past topics and no source check. `yashverma2110/maxlearn` makes flashcards from chats and repeats them on purpose. `ruliana/claude-glossary` teaches the model the user's terms, not the user.
