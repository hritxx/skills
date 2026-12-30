---
name: session-handoff
description: Use when a session's context has grown large (past ~300k tokens, a HANDOFF GATE or context-limit notice, a compaction), when the user asks for a handoff, wrap-up or summary for another agent or a fresh session, or when starting a session that is asked to continue, resume or pick up earlier work.
---

# Session Handoff

A handoff doc lets an agent with **no memory of this session** continue the work. That reader may be a
different model in a different harness. It cannot ask you anything, and it will act on what you write.

Everything below follows from that: the doc is complete on its own, exact, and honest about what was
checked versus what is only believed.

## Writing a handoff

1. **Reach a safe point.** Finish or cleanly stop the step in hand. Never hand off a half-applied edit
   without saying exactly which half is applied.
2. **Check the state on disk before describing it.** Run `git status` and `git log --oneline -5` in each
   repo touched, and re-check anything you are about to call done. A long session's memory of its own
   work drifts; the doc must describe what is there, not what you remember doing.
3. **Write the file** at `.agents/handoffs/YYYY-MM-DD-HHMM-<topic>.md` under the directory the session
   started in (create the directory). `<topic>` is two to four lowercase words, hyphenated.
   If this session already wrote a handoff doc, rewrite that file instead of adding a second.
4. **Keep it out of version control.** In a git repo, add `.agents/handoffs/` to `.git/info/exclude`.
   Commit a handoff doc only if the user asks.
5. **Hand over.** If `$RELAY_DIR` is set, the session was started with `relay` and a fresh session takes
   over by itself: follow [Handing over with relay](#handing-over-with-relay). Otherwise tell the user the
   path and the prompt that resumes from it:
   `Read .agents/handoffs/<file> and continue from "Resume here".`
   Mention once that starting the CLI as `relay <claude|codex|opencode|agy>` makes this step automatic.

## The doc

These sections, in this order. Every section is REQUIRED; write `None.` rather than dropping one, so the
reader knows it was considered.

```markdown
# Handoff: <topic>

Written <YYYY-MM-DD HH:MM timezone> by <harness and model>, session `<session id>`.
Working directory `<absolute path>`. Repos and branches: `<repo>` on `<branch>` at `<short SHA>`.

## Resume here
The one next action, exact enough to run: the command, or the file and line and the change to make.
Then the two to four steps after it, in order.

## Goal
What the user is trying to achieve and how they will judge it done — in their words where possible.
Standing instructions they gave this session that the next agent must keep following.

## State
**Done:** each item with how it was verified (the command and its result).
**In progress:** the exact stopping point, including anything half-applied.
**Not started:** what remains, in the order it should be done.

## Decisions
Each choice made, with the reason, and each approach rejected, with the reason — so it is not re-argued
or re-tried.

## Gotchas
Facts that cost time to learn: approaches that failed and why, environment quirks, things that look
wrong but are deliberate, anything destructive to avoid.

## Waiting on the user
Questions asked and not yet answered; actions only the user can take. Start each item with `Blocking:`
(no useful work can go on until the user acts) or `Can wait:` (there is other work to do meanwhile).

## Pointers
Files, specs, runbooks, dashboards, memory entries, and the commands that show current state.
Background processes left running, and how to check or stop them.
```

## Rules for the content

- **Zero-context test.** Every sentence must make sense to someone who never saw the conversation.
  "The fix", "the second approach", "as discussed", "that bug" all fail it: name the thing.
- **Exact identifiers.** Absolute or repo-relative paths, full commands, branch names, commit SHAs,
  error text quoted verbatim. Paraphrased errors cannot be searched for.
- **Verified or believed.** Mark each state claim as verified (say how) or as unverified. An unmarked
  claim reads as fact, and the next agent will build on it.
- **No secrets.** Passwords, tokens, keys and connection strings never go in the doc — even if the user
  pasted one into the session. Say where the credential lives (`.env` key name, secret store, which
  person holds it).
- **Link, don't paste.** Point at files and specs rather than copying them. Aim for a doc the reader
  finishes in three minutes; past about 150 lines, cut narration, not facts.
- **State, not story.** Record where things stand and why. The order in which the session discovered
  things belongs in the doc only when it is itself a gotcha.

## Handing over with relay

`relay` runs the CLI, watches the context size, and replaces a full session with a fresh one that starts
from the doc. When its message says the limit is passed:

1. Reach a safe point. Background commands and subagents end with the session: wait for them, stop them,
   or detach what must survive and list it under Pointers.
2. Write the doc to the path in the message, not to `.agents/handoffs/`. relay files it there; a sandbox
   may stop you from doing so.
3. Run the `relay next` command from the message as your last action, then end your turn. It checks the
   doc and answers:
   - `READY`: the fresh session starts when your turn ends.
   - `PAUSED`: the user is needed, and this session stays open. Tell them exactly what for. After they
     answer, update the doc and run the command again.
   - an error: fix what it names and run it again.

Mark an item `Blocking:` only when no useful work is left without the user. A wrong `Blocking:` stops the
work until someone looks; a wrong `Can wait:` lets the next session act without a decision it needed.
If all the work is finished, say so and stop. There is nothing to hand over.

## Resuming from a handoff

1. Read the newest file in `.agents/handoffs/` in full before doing anything else.
2. **Treat it as a claim about the past, not as current fact.** Re-run its verification commands, and
   check `git status` and `git log` against the SHAs it names. Other sessions or the user may have
   changed things since it was written.
3. Tell the user in two or three lines what you understand the state and next action to be, noting
   anything that no longer matches, then carry on from "Resume here".

## Common mistakes

| Mistake | Fix |
|---|---|
| Summarising the conversation instead of the state | Write what is true now and what happens next |
| "Tests pass" with no command | Give the command and the result you saw |
| Next step is a theme ("finish the build") | Next step is an action ("add `EXCLUDED_ARCHS` to `ios/Podfile` `post_install`, then `npx pod-install`") |
| Leaving out the failed attempts | They go in Gotchas — otherwise the next agent repeats them |
| Copying a pasted credential into the doc | Name where it lives |
| Trusting an old handoff's "Done" list on resume | Re-verify before building on it |
