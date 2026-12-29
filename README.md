# skills

Agent skills that work across harnesses (Claude Code, Codex, opencode, Cursor, Gemini CLI and others).

| Skill | What it does |
|---|---|
| [agent-orchestration](skills/agent-orchestration/SKILL.md) | Plan, brief, guard and review headless worker agents (opencode, agy, Codex CLI, Claude Code) from one interactive session, then land their work as clean commits. |
| [session-handoff](skills/session-handoff/SKILL.md) | Write a verified handoff doc before a long session's context runs out, and resume from one in any harness. Optional Claude Code hook triggers it automatically. |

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

## Automatic handoffs (Claude Code, optional)

`session-handoff` ships a Stop hook that makes the agent write the handoff once the context passes 300k tokens, then again every 100k. Add to `~/.claude/settings.json` (needs `jq`):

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

`session-handoff` triggers itself: the Stop hook fires on context size. mattpocock's `handoff` and `claude-handoff` skills are `disable-model-invocation: true`, so they run only when you remember to type the command. Against Claude Code's own `/compact`, a handoff doc scored level on a resume quiz, with fewer words and faster to write: [benchmark](benchmarks/handoff-vs-compact/README.md).

The closest rival is [delegate-skills](https://github.com/amelnagdy/delegate-skills): it supports more CLIs (19), Windows, and a structured `result.json` per run. Pick it if you need those.

## Roadmap

- `run-worker.sh`: hard timeout, process-group kill, structured `result.json`
- Windows support
- Handoff hook: check the doc was actually written before letting the session stop

## Requirements

`bash` (3.2 is fine), `git`, `python3` 3.8+, `curl`, `jq` (handoff hook only), and whichever worker CLIs you use.

## Tests

```bash
make -C aside test check   # Aside only; needs Go and Claude Code
bash tests/test_run_worker.sh
python3 -m unittest discover -s tests
bash skills/session-handoff/hooks/handoff-gate.test.sh
```

## License

MIT
