# Tickets proposal

Status: **proposal, not approved.** Nothing here is built. It answers a request for a phone-first tracker for issues, decisions and approvals. It changes product direction, so section 8 lists the document changes it would need.

Base: `9277d81` (v0.9.0). Date: 2026-12-19. Mock names such as **mock 02b** refer to images delivered with this proposal. They use the real page's markup and CSS, captured from an isolated Shepherdr with herdr-core 0.1.23. The tests marked *tested* below ran on that same setup, with stand-in programs instead of real agents.

## 1. Summary

Agents open a **ticket** when they need a decision or a review. The person sees it under **For you** on the phone, looks at the linked files, picks an answer and sends it back.

Recommended first version: decisions and reviews only, with files, a note, the trail, a notification and the reply. Tasks, "waiting on" links and the project list come second.

Four rules carry the design:

1. **A reply goes only to the terminal that asked.** Shepherdr records that terminal itself. No agent can name another one.
2. **The person sees the exact text and the terminal before the tap counts.** Shepherdr writes the text. An option's label is the only agent-written part, and it is shown as it will be sent.
3. **Only the person can answer.** The agent command has no way to record a choice or an approval.
4. **Nothing is sent without a tap.** Shepherdr never starts, assigns, wakes or schedules an agent.

## 2. What exists today

| Area | Today | What it means here |
| --- | --- | --- |
| Storage | No database. Small owner-only JSON files, replaced atomically (`internal/shares/store.go:312`). The architecture says "no Home database" (`docs/architecture-proposal.md:17`). | Tickets can use the same method. |
| Shared files | Shepherdr copies each file and keeps it until the person deletes it. Shares survive restarts and have no expiry (`internal/shares/store.go:136`, `:427`). | Linked files are safe until someone deletes them. |
| Previews | Images, video and text preview. **Audio doesn't**: MP3 and WAV are download-only (`internal/shares/types.go:73`). So is HTML. Markdown shows as plain text. | Listening inside a ticket needs audio added to the fixed preview list. The page policy already allows it (`internal/server/server.go:552`). |
| Who shared | The command claims a terminal from its environment. Shepherdr then checks that the terminal's process is an ancestor of the caller (`internal/shares/service.go:96`). The key includes the process ID and start time, so a later terminal never matches (`internal/shares/types.go:44`). | Reuse unchanged for tickets. |
| Is it still there | `sharedCurrentTarget` finds the recorded terminal in live Home and checks its process (`internal/server/shared.go:41`). | Reuse before sending. |
| Notifications | One **File shared** notice per command, without file names, because agents write them (`internal/notifications/types.go:252`). | Same pattern for tickets. |
| Sign-in | Every `/api/` route is refused unless listed (`internal/server/access_boundary.go:157`). Changes need the exact origin, and the session is checked again when they commit (`:62`). | Answers become listed, protected changes. |
| Navigation | Home opens Terminal, Shared files and Settings. The bar at the bottom of Home shows working and blocked counts (`web/src/home-view.ts:396`). | Tickets is a page like Shared files, reached from Home. |

## 3. Who did what

Tickets use the Shared files check. The result is one of:

- **a checked terminal**, shown as "lantern / art · claude-code";
- **Outside Herdr**, when there is no claim or the check fails; or
- **You**, for anything done in the browser.

| Caller | Shown as |
| --- | --- |
| An agent that runs commands under its own terminal, such as Claude Code | Its terminal |
| A worker started with `hc run --bg` | The worker's own terminal |
| Codex with its background server, its usual mode | Outside Herdr |
| A plain terminal, a detached helper, another machine | Outside Herdr |

**Codex.** The gap still applies. In the 0.179.0 source, normal launches use a shared background server, so commands don't run under the terminal. The same source has `codex --no-daemon`, which keeps commands under the Codex process. That should restore the check, but it is read from source, not tested.

Shepherdr should not show the failed claim as a hint. The background server keeps the terminal ID of whichever terminal first started it, so the hint would often name the wrong agent.

**Limit.** Any process of the same account can still impersonate a terminal or edit the files on disk. Shepherdr already accepts this for shares. The check prevents mistakes, not a hostile program on the same account.

## 4. Data

One file per ticket in an owner-only `tickets` folder beside the shared files, replaced atomically. Each file holds the ticket and its own trail, so one write is always complete.

```
number        12, shown as #12, counted across all projects, never reused
project       short text; defaults to the caller's space name
kind          decision | review | task (later)
title, body   plain text, with size limits
state         open | started | for_you | finished | dropped
owner         short text, such as "engine"; a label only (later)
asked_by      the checked terminal, or Outside Herdr
options       2 to 5 labels (decisions only)
answer        choice or approval, note, time
files         share ID, name, size, type and an optional role
waits_on      ticket numbers (later)
revision      goes up when the question, options or files change
trail         time, who, what, from, to, text; entries are only added
```

- **No cycles.** Only the waiting ticket stores the link. Adding one walks `waits_on` from the other ticket and refuses if it leads back. "Unblocks" is worked out, not stored.
- **Ready** is also worked out: open, with nothing unfinished to wait on.
- **A deleted file** stays on the ticket as its name, type and size with "Deleted from Shared files". The delete confirmation says which tickets link to it. A link never prevents deletion.
- **A closed space** doesn't close its tickets. They keep the project name.
- **Deleting a ticket** removes its trail too. Only the person can do it.

### State names

Herdr's words stay Herdr's. Tickets never use working, blocked, idle, done, unknown or error.

| Ticket state | Meaning |
| --- | --- |
| **Open** | Nobody has started. Also shows **Ready** or "waiting on #14". |
| **Started** | Someone is on it. |
| **For you** | It needs the person's answer. |
| **Finished** | Complete. A decision says "Decided by you". |
| **Dropped** | Won't be done. |

They look different too. A ticket state is a square tag in the ordinary typeface. A terminal status keeps its ring, color and monospace word, and appears only beside a terminal's name. A question is only a proposal until it says **Decided by you**, which no agent can set.

## 5. What agents use

A `shepherdr ticket` command over the existing owner-only share socket, with the same opening claim.

```
shepherdr ticket ask --title T [--body TEXT] --option "A. …" --option "B. …"
shepherdr ticket ask --title T [--body TEXT] --review
shepherdr share --ticket 14 harbour-a.png harbour-b.png
shepherdr ticket comment 14 TEXT
shepherdr ticket show 14            the ticket, its answer and its trail
shepherdr ticket wait 14            returns when the person has answered
shepherdr ticket list [--project P]
shepherdr ticket drop 14            the asker withdraws its question

Later: new, set --state, --waits-on, --owner, list --ready
```

- `--json` gives every command a stable form. The agent note and `--help` explain when to ask.
- `share --ticket` links files without agents handling share IDs. Agents still can't list or read shares.
- Only the checked terminal that asked can change or withdraw its question. Others can comment and link files, always labelled with who did it. Callers from Outside Herdr can't be told apart, so any of them can change a question asked from outside.
- `wait` gives Codex and anything else outside Herdr an answer without typing into a terminal.
- **No HTTP for agents.** An agent has no browser session, so HTTP would need a new secret and a way in from the network. The socket already means "same account".
- Output marks titles, comments and notes with who wrote them. One agent's ticket is not an instruction from the person to another agent.

## 6. Sending the answer back

### What the person sees

Choosing an option only selects it. **What will be sent** then shows the terminal, its Herdr status and the full text (mock 02b). The main button names the terminal: **Send to lantern / art**. **Save only** records the answer without sending. No separate confirmation is needed, because the page is the confirmation.

```
[Shepherdr] Ticket #14 was answered.
Choice: B. Lit windows
Note: Keep the moon where it is. Fewer lit windows near the mast.
Details: shepherdr ticket show 14
```

For reviews, **Approve** and **Ask for changes** are Shepherdr's own words. Asking for changes needs a note.

### What happens on the tap

1. The browser sends the ticket's revision, the answer, the terminal and the exact text shown.
2. Shepherdr builds the text again. If the ticket, terminal or text differs, it saves and sends nothing, and the page asks the person to look again.
3. It saves the answer.
4. It checks that the same terminal process is still in live Home and still has the same agent.
5. It sends once and adds **Sent**, **Not sent** or **Couldn't confirm** to the trail. It never retries. "Sent" means Herdr typed it, not that the agent read it.

### How it is typed

Use herdr-core's `terminal.send`. It pastes the text and presses Enter. Unlike **Message** today, it needs no control of the terminal and no resize. *Tested* on 0.1.23:

| Case | Result |
| --- | --- |
| Agent is blocked | Refused. Typing could answer its permission question. Never use `force`. |
| Only send if `idle`, but the terminal is `working`, `done` or a plain shell | Refused, nothing typed |
| Plain shell, with no status condition | **The text ran as a shell command** |
| Text containing the code that ends a paste | Code removed, text stayed inside the paste |
| Address after a terminal was removed, or after a core restart | Not reused in either case |

So a reply must never go to a terminal without a current agent. Shepherdr reads the status fresh and passes `idle` or `working` as the condition. Core has no such condition for `done`. There, a very small gap remains between the check and the typing, during which an agent could exit to its shell.

The Herdr TUI has `agent.prompt`, which refuses when the agent has left its pane (`docs/herdr-integration-discovery.md:36`). It was not tested here. The first version saves answers for Herdr TUI terminals but doesn't send them.

### Risks and answers

| Risk | Answer |
| --- | --- |
| One agent makes the person's tap type into another agent | Replies go only to the checked terminal that asked. Owner and project are labels. |
| A label hides what is sent | There is no separate reply text. Labels are one line, at most 60 characters, without control or direction-changing characters. |
| An agent changes the options just before the tap | The revision and text must match what was shown. |
| The terminal closed, or another took its place | The process ID and start time must match. Otherwise the answer is saved, not sent (mock 07). |
| The agent exited and left a shell | No current agent means no send. |
| An agent fakes a "[Shepherdr]" message | Any same-account process can already type into terminals. The ticket is the record, so the text points to `ticket show`. |
| A ticket contains hostile text | Shown as plain text: no Markdown, links or HTML. Files keep today's preview rules. |

## 7. The pages

| Mock | Shows | Version |
| --- | --- | --- |
| 01-home | **3 for you** in Home's bottom bar and a Tickets button beside Shared files | First |
| 01-needs-me | The **For you** list | First |
| 02a, 02b | A decision: images, options, note, what will be sent | First |
| 03a–03c | A review: audio, Markdown, answer, trail | First |
| 03b, 03c | **Waiting on** and **Unblocks** cards | Second |
| 04 | All tickets, grouped by state, with filters | Second |
| 05, 06 | Desktop: list with a ticket beside it, and the full ticket | First for the ticket, second for filters and links |
| 07 | Answer saved but not sent | First |

- **For you** comes first, oldest first. In the second version, tickets that hold up the most others go first, as the mocks show.
- After an answer, the next ticket opens.
- The phone uses a list grouped by state instead of a board with columns. No graph view.
- A new **Ticket for you** notification gives the space name but not the title, which an agent wrote. It opens that ticket.

## 8. Conflicts and proposed document changes

| Document | Conflict | Proposed text |
| --- | --- | --- |
| `docs/north-star.md:97` | "Project planning" is outside the product. | Replace "Project planning" with "Project planning beyond tickets (schedules, estimates, sprints, automatic assignment)". |
| `docs/north-star.md`, new section | Tickets aren't described. | "**Tickets.** An agent can ask the person for a decision or a review with `shepherdr ticket`. The person answers in Shepherdr. An answer is sent only when the person taps, only to the terminal that asked, and only as the text shown. Only the person can answer. Shepherdr never starts, assigns or schedules agents from a ticket." |
| `docs/ui-direction.md:29` | No other main screen. | Add: "Home also opens **Tickets**, the questions agents asked the person and their answers." |
| `docs/ui-direction.md:20` | Two sets of state words. | Add: "Ticket states are **Open**, **Started**, **For you**, **Finished** and **Dropped**. They never use Herdr's status words or style." Also allow ticket numbers such as #14 on screen. |
| `docs/architecture-proposal.md:17` | No stored product data beyond access, uploads and shares. | Add: "Tickets are stored by Shepherdr, one owner-only file each. They are not Herdr state." |
| `docs/herdr-core-plan.md:154` | `terminal.send` is listed as never used. | Allow it for ticket answers only, never with `force`. |
| `docs/shared-files-proposal.md` S5, S6 | Audio isn't previewed. Agents only add. | Add MP3, WAV, OGG and M4A previews. Note that tickets are readable by agents, while shared files still aren't. |
| `docs/notification-architecture-proposal.md` | No ticket event. | Add **Ticket for you**. |

**Is this a second agent runtime?** Not while Shepherdr only records, shows and sends what the person taps. It would become one if it assigned work, woke agents when a ticket became ready, retried, started agents or enforced locks. The request's automatic wake-up crosses that line, so it is left out. An agent can read what is ready instead.

## 9. Left out or later

- **Line comments on Markdown: later.** A changed spec is a new share, so comments would point at the old copy, and Shepherdr shows Markdown as plain text. The note covers the first need. A small next step would be tapping a line to quote it in the note.
- **Resource locks: drop.** A tag that nothing enforces looks like protection but isn't. Enforcing it would be scheduling. Use "waiting on".
- **Sending to another terminal, such as a producer: later.** Only if the person picks it from the live list.
- **A separate "bug" kind, boards, graphs, search, an activity feed, Markdown rendering: not planned.**

## 10. Decisions for the person

**Product and interface**

1. **Should Shepherdr have tickets at all?** It reverses an approved boundary. *Recommend yes, within section 8's limits.*
2. **First version: decisions and reviews only, or tasks and links too?** *Recommend decisions and reviews only.*
3. **Name: For you, or Needs me?** The interface already says a blocked agent "needs you". *Recommend For you.*
4. **State names** in section 4. *Recommend as listed.*
5. **Entry: Home's bottom bar plus a button at the top.** *Recommend both. The button also works when nothing is waiting.*
6. **Ticket for you notification on by default?** *Recommend on. It is the point of the feature.*

**Security**

7. **Where may a reply go?** (a) Only the terminal that asked. (b) Also one the person picks. (c) One the agent names. *Recommend (a) now, (b) later, never (c).*
8. **Is the page itself enough confirmation?** The alternative is an extra sheet on every answer. *Recommend the page: choose, read, send.*
9. **May callers Outside Herdr ask?** Their answers can't be sent, only read. *Recommend yes. Otherwise Codex can't ask.*
10. **May every same-account process read all tickets and your notes?** *Recommend yes. They could read the files anyway.*
11. **Preview audio from shares?** *Recommend yes, with today's protections.*
12. **May the person delete a ticket with its trail?** *Recommend yes, in case an agent writes a secret into one.*

## 11. Technical choices for the orchestrator

- One JSON file per ticket. SQLite would add a large dependency for a few hundred small records.
- Extend the share socket instead of adding a second one.
- Send the complete ticket list on the Home connection, as Shared files does. Load a ticket's trail when it opens.
- Use `terminal.send` when Core offers it. Without it, answers are saved only.
- Limits to start with: 120 characters for a title, 8 KiB for a body or note, 20 files, and one notification a minute.

## 12. Risks

- Agents may ask too often. The agent note should say when to ask.
- Core waits up to 60 seconds for a person's unfinished draft before typing. Save first, then show the result when it arrives.
- An agent may act on the message without reading the ticket, or may miss it. The trail shows only what Shepherdr knows.
- A message sent to a working agent is queued or handled in that agent's own way.
- iPhone audio in a home-screen app is untested.

## 13. Acceptance checks

With the production build, real Herdr Core, a real phone, and real Claude Code and Codex agents:

1. Claude Code asks with three images. The phone gets the notice, shows them, and the answer arrives in that exact terminal as shown.
2. A review plays its audio and opens its Markdown on Android and iPhone.
3. Codex asks in its usual mode and shows **Outside Herdr**. `ticket wait` returns the answer. Repeat with `--no-daemon`.
4. While a ticket is open on the phone: change its options, exit the agent to its shell, close the terminal, and block the agent. In every case nothing is typed and the page says why.
5. A forged terminal ID shows **Outside Herdr**. The agent command can't answer, approve or change another terminal's question.
6. Hostile titles and labels with control codes, direction marks, HTML and shell commands stay plain text. Nothing runs.
7. Answer the same ticket from two devices. The first wins, and the second sees that answer.
8. Delete a linked file, restart Shepherdr, and stop it during a write. Tickets and trails stay whole.

## 14. Work split

One worker at a time, each with an independent review and separate integration.

- **A. Tickets on the server:** storage, socket requests, the command, `share --ticket`, limits. Gate: checks 5 and 8, and the Codex part of 3.
- **B. Phone and desktop pages:** For you, the ticket, audio, **Save only**, the notification. Gate: check 2, with agents reading answers through `wait`. This is already useful without sending.
- **C. Sending:** section 6 only, with a security-focused review. Gate: checks 1, 4, 6 and 7.
- **D. Second version:** tasks, owners, links, Ready, all tickets with filters. Planned only after A to C are used for real.
