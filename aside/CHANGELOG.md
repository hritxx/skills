# Changelog

What changed for people who use Aside. Nothing has been released yet.

## Unreleased

- Real cards from the task at hand, in the Claude Code terminal: a line above the prompt, and the card behind it.
- The card looks like a museum specimen label: a frame, the subject and the card's number on top, and a colour for each subject.
- The line stays after the reply, until you open its card or send your next message. While the agent works `1` opens it, and after the reply `/aside` does.
- Up to 10 cards and 30 tries a day. `aside doctor` says how much of the day is used, and when no more cards will come until tomorrow.
- `sh install.sh` installs or upgrades Aside. `aside setup` adds it to the agent and asks first, `aside doctor` says what works, `aside remove` takes it out again.
- `--help` with examples for every command, `--json` for programs, and `--version`.
- `aside today` prints one line per card with tabs when a program reads it.
- Changed: `aside` ends with 2 when it is called in a wrong way, and with 1 when something fails.
