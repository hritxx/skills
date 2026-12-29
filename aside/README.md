# Aside

Aside shows one new idea at a time, tied to what your coding agent is working on.

"Aside" is a working name.

## Where it came from

Some days I work on things I know. Other days I have no idea about the technology in front of me, or even what a scientific term means. I go along with it anyway. Stopping to ask turns into a whole exploration of its own, and there is something to deliver.

Coding agents make that easier to do. The work gets finished, and then I can't honestly say I own it, because I don't know the key ideas behind it.

I wanted something for the curious part of me that wouldn't get in the way of the work:

- It comes from the task I'm on, not from a random list of tips.
- It is new every time. Nothing I've seen comes back.
- It is short, in plain words, with a small drawing when that helps.
- It can come from any field. The best explanation of a computer problem may be about ants.
- It waits to be asked. By the end of the day I should feel that I learned a lot, not that I was interrupted a lot.

I couldn't find a tool that did all of that, so I'm building one. If you know the feeling, I'd like you to use it too.

## What you see

After a while, one line appears above the prompt:

```text
◆ A puzzle can tell you which tape to erase  1: open
```

Press `1` and you get the card. The line is still there when the reply is done, and then `/aside` opens it, so that `1` is free for your answer. Ignore it and it goes away with your next message. Aside made this one for the request "set up a cron job that backs up the database every night":

```text
╭────────────────────────────────────────────────────╮
│ ASIDE · COMPUTING                            No.12 │
├────────────────────────────────────────────────────┤
│ A puzzle can tell you which tape to erase          │
│                                                    │
│    Day   1  2  3  4  5  6  7                       │
│    Tape  A  B  A  C  A  B  A                       │
│                                                    │
│ The Tower of Hanoi puzzle moves disks between pegs │
│ in a set, repeating order. Some backup plans copy  │
│ it. Tape A gets every second day, B every fourth,  │
│ C every eighth. So a few tapes keep some old       │
│ copies and many fresh ones.                        │
│                                                    │
│ Why now ... Your agent is choosing how many        │
│             nightly backups to keep.               │
│ Source .... Wikipedia, Backup rotation scheme      │
╰────────────────────────────────────────────────────╯
  https://en.wikipedia.org/wiki/Backup_rotation_scheme
```

The frame has a colour for each subject, and the number counts the cards you have been shown.

For "rename the button from Save to Submit" it showed nothing. That is on purpose.

## Using it

Today it works in the Claude Code terminal, and it has been tried on macOS only. There are builds for Linux that nobody has tried yet. You need Claude Code, installed and signed in.

There is no download page yet, so for now you build it, which needs Go 1.27 or later:

```sh
git clone https://github.com/hritxx/skills.git
cd skills/aside
sh install.sh
```

The script puts the program in `~/.aside` and never edits your shell files. Then it shows what it wants to change in your coding agent, and asks. Say no and your agent stays as it was. To upgrade, run `git pull` and then the script again.

Then work as usual. A card takes about 20 to 45 seconds to make, so expect the first line in a long turn. If the turn ends first, the card waits for the next one.

| In Claude Code | Use |
|---|---|
| Open the card of the line, or the latest one if there is no line | `/aside` |
| List today's cards | `/aside today` |
| See less of a subject | `2: not my thing` in the card |

| In a terminal | Use |
|---|---|
| Find out what works, how to fix what does not, and how much of the day is used | `aside doctor` |
| Make a card for any request, to judge the quality | `aside try "add a retry to the upload"` |
| See everything it can do | `aside --help` |
| Take it out of your agent again | `aside remove` |

If your computer says it cannot find `aside`, use `~/.aside/bin/aside`. That happens when `~/.local/bin` is not on your `PATH`.

`aside remove` puts your agent's settings back exactly as they were, or, if you changed them since, takes out only its own part. Your cards stay in `~/.aside` until you delete that folder. If a turn brought no card, `~/.aside/engine.log` says why.

## How a card is made

1. A few seconds into a turn, a small model suggests up to three topics, or none.
2. Code looks up each topic's page and drops any topic you have seen, also under another name.
3. A stronger model writes the card from that page alone.
4. A separate call checks the facts and the link to your work. If the check fails, one more topic gets a chance. After that, nothing is shown.

It stops at 10 cards or 30 tries a day, because many tries do not end in a card. A card usually takes three model calls, and they count against your own plan. You can change the limits and models in `~/.aside/config.json`, and then run `aside stop` so that they are read again:

```json
{"cards_per_day": 10, "tries_per_day": 30, "small_model": "haiku", "strong_model": "sonnet"}
```

A checked card can still be wrong. The source is on every card so you can look for yourself.

## What leaves your computer

| What | Where it goes |
|---|---|
| Your request, cut to 500 characters, with code, paths, file names, addresses and keys removed | The model that picks a topic, through your own signed-in Claude Code |
| The names of programs and file types, such as `rg` or `.ts` | The same model |
| The name or address of a source page | Wikipedia, or one of a short list of known sites such as GitHub (`knownSites` in `internal/core/source/source.go`) |

The cleaning looks for shapes, such as a path or a key. A name written as an ordinary word can still reach the model, and in rare cases a page lookup. Your cards, and the "why now" line, stay in `~/.aside`.

## Developing it

```sh
make          # lists everything you can run
make test     # needs Claude Code too, for the plugin's own tests
make check
```

`AGENTS.md` has the map of the code and the rules, and `docs/design.md` has the reasons. No test touches your real `~/.aside` or your agent's settings.

## What comes next

- A private GitHub repo for your cards, so they follow you to another computer.
- Codex CLI and Antigravity CLI, sharing one history, so no topic repeats between agents.
- A small desktop pill for apps that leave no room for a line.

`docs/specs/card-rules.md` says what earns a card. `docs/specs/agent-integration.md` says how it will work with other agents.

## License

MIT, see [LICENSE](https://github.com/hritxx/skills/blob/main/LICENSE).
