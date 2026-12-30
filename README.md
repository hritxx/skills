# skills

Agent skills that work across harnesses (Claude Code, Codex, opencode, Cursor, Gemini CLI and others).

| Skill | What it does |
|---|---|
| [agent-orchestration](skills/agent-orchestration/SKILL.md) | Plan, brief, guard and review headless worker agents (opencode, agy, Codex CLI, Claude Code) from one interactive session, then land their work as clean commits. |
| [session-handoff](skills/session-handoff/SKILL.md) | Write a verified handoff doc before a long session's context runs out, and resume from one in any harness. Its `relay` command starts the fresh session for you, so long tasks keep going. |

Also in this repo: [Aside](aside/README.md), a small program that shows one new idea from the task your coding agent is working on. It is not a skill and has [its own install steps](aside/README.md#using-it).

## Install

```bash
npx skills add hritxx/skills -g
```

`-g` installs for your user rather than one project; the CLI detects which agents you have and links the skill into each. Update with `npx skills update`.

To track this repo directly instead:

```bash
git clone git@github.com:hritxx/skills.git ~/skills
ln -s ~/skills/skills/agent-orchestration ~/.agents/skills/agent-orchestration   # Codex, opencode, Cursor and others
ln -s ~/skills/skills/agent-orchestration ~/.claude/skills/agent-orchestration   # Claude Code
```

## Keep working past the context limit: `relay`

`session-handoff` includes `relay`, a launcher for Claude Code, Codex, opencode and agy. Install it once, then start your CLI through it:

```bash
python3 ~/.agents/skills/session-handoff/scripts/relay.py setup
relay claude --model opus "build the importer"     # or: relay codex, relay opencode, relay agy
```

You get the normal CLI in your terminal. Then:

1. When the context passes 300k tokens, or 70% of a smaller window, a hook asks the agent for a handoff doc.
2. The agent writes it and ends its turn. relay checks the doc and files it in `.agents/handoffs/`.
3. relay closes that session and starts a fresh one from the doc, in the same terminal and with the same flags.

It stops for you, with a desktop notification and the session left open, when:

- the doc has a `Blocking:` item, meaning no useful work can go on without you;
- a session ends with the same next step it started with, or three in a row fill up within two minutes;
- 25 sessions have run (`RELAY_MAX_SESSIONS`).

Good to know:

- **Codex** runs new hooks only after you approve them: open `codex`, type `/hooks`, and trust the relay hooks.
- **Permissions** stay as you set them. If the CLI asks before each command, relay waits at that prompt too.
- **Only sessions started with relay** are handed over. To use it always: `alias claude='relay claude'`. Other uses, such as `claude -p` and `claude mcp`, pass straight through.
- **Changes made inside a session**, such as switching the model, do not carry over. Pass them as flags.
- Text typed but not sent is lost at a hand-over. relay waits until the keyboard has been quiet for three seconds, for at most two minutes.
- **A sleeping computer stops the work.** For a long unattended run, keep it plugged in with the lid open, and on macOS start it with `caffeinate -i relay claude`.
- `HANDOFF_GATE_THRESHOLD` changes the limit. Each session gets room to work beyond its starting size, even if the limit is set lower. `relay setup --remove` undoes the setup.

## Handoffs without relay (Claude Code, optional)

`session-handoff` also ships a Stop hook that makes the agent write the handoff once the context passes 300k tokens, then again every 100k. Add to `~/.claude/settings.json` (needs `jq`):

```json
{ "hooks": { "Stop": [ { "hooks": [ { "type": "command",
  "command": "bash \"$HOME/.claude/skills/session-handoff/hooks/handoff-gate.sh\" check" } ] } ] } }
```

Set `HANDOFF_GATE_THRESHOLD` below your model's auto-compact point (e.g. `150000` for a 200k-context model), or compaction fires first.

## How it compares

| | agent-orchestration | Typical orchestration skills |
|---|---|---|
| Who runs the tests after a worker finishes | The orchestrator, every time | The worker's own report is trusted (superpowers SDD tells its reviewer "Do not re-run the suite to confirm their report"; Orca re-runs "only for a gap or contradiction") |
| Tests the worker could edit to pass | Locked before dispatch | Not guarded |
| Research claims | Checked by script: every cited URL fetched, page dates read, unsourced numbers flagged | Read and accepted |
| Guards (sandbox, permissions) | Probed on your machine before a new or edited guard is trusted | Assumed from docs |

On seven orchestration tasks, a session with this skill passed 91 of 92 checks, against 75 with no skill and 81 with the previous version. The tasks were written alongside the skill and ran twice each: [benchmark](benchmarks/orchestration-evals/README.md).

`session-handoff` triggers itself: its hooks fire on context size, and `relay` starts the next session. mattpocock's `handoff` and `claude-handoff` skills are `disable-model-invocation: true`, so they run only when you remember to type the command. Against Claude Code's own `/compact`, a handoff doc scored level on a resume quiz, with fewer words and faster to write: [benchmark](benchmarks/handoff-vs-compact/README.md).

The closest rival is [delegate-skills](https://github.com/amelnagdy/delegate-skills): it supports more CLIs (19), Windows, and a structured `result.json` per run. Pick it if you need those.

## Roadmap

- `run-worker.sh`: hard timeout, process-group kill, structured `result.json`
- Windows support
- Stop hook without relay: check the doc was actually written before letting the session stop

## Requirements

`bash` (3.2 is fine), `git`, `python3` 3.8+, `curl`, `jq` (Stop hook only), and whichever worker CLIs you use.

## Tests

```bash
make -C aside test check   # Aside only; needs Go and Claude Code
bash tests/test_run_worker.sh
python3 -m unittest discover -s tests
bash skills/session-handoff/hooks/handoff-gate.test.sh
```

## License

MIT
