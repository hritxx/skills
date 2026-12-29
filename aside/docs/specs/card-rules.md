# Card rules

What a card is, what earns one, how it is written, and what may leave the computer. Read this before you change a prompt, a limit or the look. [agent-integration.md](agent-integration.md) covers the agents, and [design.md](../design.md) says why it is built this way. Terms are in the [glossary](../glossary.md).

While your agent works, one quiet line appears above the prompt. It names something worth knowing that is tied to the work going on right now. Open it and you get one short card. Every card is new, forever. All cards are saved in a GitHub repo that reads like a personal encyclopedia.

It never adds text to the chat, and the agent never reads the cards.

## 1. What earns a card

A card must come from one of these three places:

| Source | Example |
|---|---|
| The task | The code retries a failed payment, so: why retries wait longer each time |
| The agent's way of working | The agent searched the project, so: how the search tool skips most of the text |
| Another field with the same idea | The code handles network traffic, so: ants that control traffic the same way |

It must also pass all four checks:

1. **Specific.** "Bloom filter" is fine. "Databases" is not.
2. **Surprising.** You would tell a friend about it over lunch.
3. **Truly linked.** For another field, both sides must work by the same mechanism, and the source must support it. A loose "it's a bit like" does not count.
4. **Backed by a source.** There is a real page the card can be checked against.

If nothing passes, show nothing. A quiet day is better than a dull card.

Skip: definitions of common words, setup steps, product news, tips on using a coding agent, and anything about the user's private code.

## 2. Strictly new

A topic is used up the moment its line appears on screen, whether or not it is opened. It never appears again, not even as a reminder.

- The identity of a topic is the final title of its Wikipedia page after redirects. This catches the same thing under two names, because "Binary exponential backoff" and "Exponential backoff" end at one page.
- If there is no Wikipedia page, use the source URL without its query string and fragment.
- Do this check in code, against the files in the book. Do not trust the model to remember.
- Also give the model the list of past titles, so it doesn't offer a near copy, such as "retry backoff" after "exponential backoff".

## 3. What the user sees

**The line:**

    ◆ Ants worked out internet traffic control        1: open

- It shows from 10 seconds into a turn. It stays after the reply, until its card is opened or the next message is sent. If the card is ready late, hold it for the next turn in the same session.
- Key `1` opens it while the agent works and the prompt is empty. Letter keys do not work from the prompt, so do not use them here.
- After the reply the hint is `/aside: open` and `1` does nothing, because the user may want to answer the agent with `1`. `/aside` opens the card at any time.
- Never show it while the agent is asking a question or right after a failed command. It comes back when the work goes on or the reply is done. After an interrupted turn it stays away.
- Never use a toast, a sound or a notification. Never take keyboard focus unless the user opened the card.

**The card** (opened by the key or the command, closes on Esc) looks like the label of a museum specimen:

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

      1: tell me more   2: not my thing   esc: close

- **The top row** has the subject and the card's number. The number counts the cards in the order they were shown, so the first card is No.1.
- **Each subject has its own colour,** the same one every time, on the frame, the top row and the picture. There are five, taken from the user's own theme. The words keep the normal text colour.
- **In a small space** the frame gets narrower and the card scrolls. The keys stay visible.
- **In a terminal,** `aside` prints the same card, with the address of the source below the frame so that it can be opened. There is no colour in a pipe or when `NO_COLOR` is set.
- **Tell me more** opens a longer version in the same pane, at most 120 words, from the same source.
- **Not my thing** saves the subject area locally, and later picks lean away from it.

**The day's end:** `/aside today` lists the day's cards, one line each. Unopened cards can be opened from there.

This is the look inside an agent that can draw a line and take a key. [agent-integration.md](agent-integration.md) says how it looks elsewhere.

## 4. The card's limits

| Part | Limit |
|---|---|
| Title | 50 characters. Says the interesting thing, not just the name |
| Body | 60 words, short sentences |
| Picture | 6 lines by 44 characters, or none |
| Why now | One line about the current work |

Choose the picture by the kind of idea. If words are clearer, leave it out.

| Idea | Picture |
|---|---|
| Steps or a loop | Small flow with arrows |
| A choice | Two columns |
| Right and wrong | Two short snippets |
| Size or speed | Bars |

## 5. How the writing should sound

Write like a friend who knows the subject and is explaining it across a table.

- Use everyday words. If a technical word is needed, explain it in the same sentence.
- Start with the interesting part: a person, a place, a problem or an odd fact.
- Use real numbers, names and dates when the source has them.
- One idea per card.
- Do not use: "delve", "leverage", "crucial", "fascinating", "game-changer", "in essence", "it's not just X, it's Y", rhetorical questions, exclamation marks or long dashes.
- Do not tell the reader that something is interesting. Show it.

**Bad:** "Exponential backoff is a crucial resilience strategy that leverages progressively increasing delays to mitigate contention."

**Good, from the task. Title: Why retries wait a random moment**
"In 1971 the University of Hawaii began linking its islands by radio. When two computers sent at once, both messages were lost. So each one waited a random moment and tried again. Retry code still does this, so that a thousand failed requests don't all come back in the same second."
Source: Wikipedia, ALOHAnet

**Good, from the agent's way of working. Title: Look for the rarest letter first**
"To find a word in a huge project, you could check every letter. ripgrep usually doesn't. It guesses which letters in your word are the least common and hunts for those first. For 'lazy' that probably means the z. Only when it finds one does it check the rest."
Source: README of memchr, the search library ripgrep uses

**Good, from another field:** the ant card above.

Put these examples in the writing prompt.

## 6. How a card gets made

Run this in the background. It must never delay the agent, and any failure ends quietly with no card.

1. **Collect.** From the moments that a sensor sends ([agent-integration.md](agent-integration.md)), keep the user's request, tool names, file types and libraries. Ignore subagents. Do not collect file contents, environment values or anything that looks like a secret.
2. **Pick** (small model). Offer up to three topics with a source page and a one-line reason, or say "none".
3. **Check it's new** (code). Look up the page, follow redirects and compare with the book.
4. **Read the source.** Fetch the page text. Only the page title or URL leaves the machine in this step.
5. **Write** (stronger model). Use only facts from the fetched text. This step never sees the request.
6. **Check the limits** (code). Word count, line width and banned words. One rewrite is allowed, then drop it.
7. **Verify** (small model, separate call). Is every sentence supported by the text? Is the link to the work real? If not, drop the card. One more topic then gets a chance.

Model calls count against the user's plan. Stop at 10 cards or 30 pick calls a day, whichever comes first. Count these in the local folder so that all open sessions share the limit. The user can change both numbers. When a turn gets no card because the day is full, say so in the log. `aside doctor` shows how much of the day is used.

## 7. The book: a GitHub repo

Not built yet. Today the cards are files in `~/.aside/book`, in the layout below, without git and without the index.

Use two repos, so that Aside can be shared without sharing what you have read:

- `hritxx/skills`, folder `aside`: the program and its plugins, public
- `aside-book`: your cards. Keep it **private** to start with

Layout of the book:

    README.md            the index, newest first, rebuilt from the cards
    cards/
      alohanet.md
      ant-foraging.md

One card is one file:

    ---
    title: Ants worked out internet traffic control
    topic: <final page title or source URL>
    field: biology
    source: https://doi.org/10.1371/journal.pcbi.1002670
    date: 2026-12-22
    ---
    (body and picture)

Rules:

- **"Why now" is never written to the book.** It describes your work, so it stays in a local file outside the repo. No project names, file paths or code go to GitHub.
- Clone to `~/.aside/book`. Pull when a session starts. Commit and push in the background after each new card. Do not wait for the session to end, because that hook has very little time.
- Save the file and commit before showing the line.
- If two machines make the same topic, keep the older card.
- Never force-push. Never ask for a password. If GitHub can't be reached, keep working locally and push next time.
- With no repo set, everything works from the local folder.
