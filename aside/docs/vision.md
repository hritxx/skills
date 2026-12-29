# Vision

Why Aside exists, who it is for, where it stops, and how we know it works. Judge every design choice and every new feature against this page.

This is a draft made from the owner's own words in the first spec and the README. The owner has not confirmed it yet, and the exit criteria are open.

## In one line

For people who finish work with a coding agent without knowing the ideas behind it, Aside is a small encyclopedia that grows from the task at hand, one new idea at a time.

## Problem

Coding agents make it easy to deliver work built on ideas you never stopped to understand. Stopping to ask turns into an exploration of its own, and there is something to deliver. Afterwards you cannot honestly say you own the work.

Lists of tips and flashcards do not solve this. They are not about the task you are on, and they repeat.

## Where it fits

Aside sits beside a coding agent. It reads what the agent is working on through that agent's own plugin or hook system. It never writes to the chat, and the agent never reads the cards.

It uses the model program that the user is already signed in to, and Wikipedia and a short list of known sites as sources. It keeps its own record of what was shown, outside every agent, because "never repeat" is a promise about the person and not about one tool.

It stops at the idea. Explaining the user's own code belongs to the agent.

## Who it serves

**A person who works with a coding agent.** They install it with one script, agree to the change in their agent, and work as before. They read a card or ignore it.

**A person who adds an agent.** They write one mapping and one plugin, and change nothing in the engine ([specs/agent-integration.md](specs/agent-integration.md), section 5).

**One path through it.** Someone asks their agent for a nightly database backup. The plugin tells the engine that work has started, without paths, code or keys. While the agent works, the engine picks a topic, finds its page, has a card written from that page, and has it checked. One line appears above the prompt: "A puzzle can tell you which tape to erase". They press `1`, read 60 words about the Tower of Hanoi, and go back to work. That topic never appears again.

## Must satisfy

- **New every time.** A topic that was shown never comes back, also not under another name.
- **Quiet.** No sound, no notification, no focus taken. If nothing is worth telling, nothing shows.
- **True to a source.** Every card names a page that it was written from and checked against.
- **Private.** Paths, project names, code and "why now" never leave the computer.
- **Harmless.** The agent works the same with Aside on, off or broken, and `aside remove` puts its settings back.
- **Not tied to one agent.** The engine knows no agent by name.

## Success and exit

It works when, after 20 real cards, the user would tell a friend about at least 15.

**Open, for the owner:** when is Aside done, and what would make you stop it? A proposal to react to:

- Done, for now: it works in three agents with one shared history, and the 20-card test passes in each.
- Stop: after two rounds of work on the picking prompt fewer than 15 of 20 cards pass, or you notice that you have ignored every line for a month.

## Not for

- Tips on using a coding agent, product news, or definitions of common words.
- Teaching a subject from start to end, or repeating things so that you remember them.
- Teams, accounts, or agents that run in the cloud.
