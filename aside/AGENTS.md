# Aside

A small encyclopedia that shows one new, work-related card at a time while a coding agent works.

## Map

| Path | What it is |
|---|---|
| `internal/core/` | Every rule. `privacy` cleans, `card` has the limits, `book` stores, `source` looks up pages, `maker` makes a card, `engine` decides when to show it |
| `internal/provider/` | One file per model program |
| `internal/viewer/` | Lines and cards as plain text |
| `internal/setup/` | Puts a plugin into an agent and takes it out |
| `internal/cli/` | The commands |
| `agents/<name>/` | One plugin per agent, and how to install it |
| `cmd/aside/` | Joins the parts. The only place that lists the agents |
| `install.sh` | Installs or upgrades Aside for one user |
| `docs/` | See "Deeper" |

## Rules

- `internal/core` imports nothing outside itself and never contains an agent's name. The other parts may import it, never the other way round. Sensors and surfaces hold no rules.
- If a new agent needs a change in `internal/core`, stop and discuss it.
- "Why now", prompts, paths and project names never leave the computer. Hints: see the open question in `docs/design.md`.
- Follow the build order in `docs/status.md`. Stop after each step so the owner can try it.
- Never change the owner's real agent settings from a test, and never write to the real `~/.aside` or `~/.local/bin`. Set `ASIDE_HOME`, `CLAUDE_CONFIG_DIR` and `HOME` to temporary folders.
- Check with `make test` and `make check`. `make` lists every target.
- Commit only finished work. Subjects: `<area>: <verb> <what changed>`, at most 72 characters. No tool attribution.
- Never push without the owner's word.
- Public text says where the need came from and invites people to try the tool. It does not sell.

## Deeper

- Why it exists and where it stops: `docs/vision.md`
- Decisions and open questions: `docs/design.md`
- What a card is and what may leave the computer: `docs/specs/card-rules.md`
- What each agent allows, and how to add one: `docs/specs/agent-integration.md`
- What works and what is next: `docs/status.md`
- Terms: `docs/glossary.md`
