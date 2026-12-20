# Tickets proposal

Status: **approved by the human 2026-12-19, with every section 10 recommendation.** Section 8's document changes are applied. Nothing here is built yet. It answers a request for a phone-first tracker for issues, decisions and approvals.

**Amended 2026-12-19 by `docs/projects-proposal.md`** (accepted): projects replace the loose `project` text, tasks join the first version, the project and space filter moves to the first version, and **Create and send** may type the fixed "assigned to you" line. See its section 7 for the exact changes to sections 4 to 7 here.

Base: `9277d81` (v0.9.0). Date: 2026-12-19. Mock names such as **mock 02b** refer to images delivered with this proposal. They use the real page's markup and CSS, captured from an isolated Shepherdr with herdr-core 0.1.23. The tests marked *tested* below ran on that same setup, with stand-in programs instead of real agents.

Second draft, after the person's feedback: tickets now have watchers and an assignee, waking watchers is a setting, and the person gets ticket notification choices. Mocks ending in `-v2` replace the earlier ones.

## 1. Summary

Agents open a **ticket** when they need a decision or a review. The person sees it under **For you** on the phone, looks at the linked files, picks an answer and sends it back.

Agents can also **watch** a ticket. The agent that asked and the agent it's assigned to watch by default. When **Wake watching agents** is on, Shepherdr types a short fixed notice to the watchers when the ticket changes.

Recommended first version: decisions and reviews, with files, notes, comments, an assignee, watchers, the trail, notifications and the reply. Tasks without a question, "waiting on" links and the project list come second.

Four rules carry the design:

1. **An answer goes only to the terminal that asked.** Shepherdr records that terminal itself. No agent can name another one.
2. **The person sees the exact answer and the terminal before the tap counts.** Shepherdr writes the text. An option's label is the only agent-written part, and it is shown as it will be sent.
3. **Only the person can answer.** The agent command has no way to record a choice or an approval.
4. **Waking is the person's choice.** It is one setting, on by default, and the person can turn it off (default changed by the human 2026-12-20). A wake is fixed Shepherdr text, never an agent's words. An agent can sign up only itself. Shepherdr never assigns, starts, schedules or retries an agent.

## 2. What exists today

| Area | Today | What it means here |
| --- | --- | --- |
| Storage | No database. Small owner-only JSON files, replaced atomically (`internal/shares/store.go:312`). The architecture says "no Home database" (`docs/architecture-proposal.md:17`). | Tickets can use the same method. |
| Shared files | Shepherdr copies each file and keeps it until the person deletes it. Shares survive restarts and have no expiry (`internal/shares/store.go:136`, `:427`). | Linked files are safe until someone deletes them. |
| Previews | Images, video and text preview. **Audio doesn't**: MP3 and WAV are download-only (`internal/shares/types.go:73`). So is HTML. Markdown shows as plain text. | Listening inside a ticket needs audio added to the fixed preview list. The page policy already allows it (`internal/server/server.go:552`). |
| Who shared | The command claims a terminal from its environment. Shepherdr then checks that the terminal's process is an ancestor of the caller (`internal/shares/service.go:96`). The key includes the process ID and start time, so a later terminal never matches (`internal/shares/types.go:44`). | Reuse unchanged for tickets. |
| Is it still there | `sharedCurrentTarget` finds the recorded terminal in live Home and checks its process (`internal/server/shared.go:41`). | Reuse before sending. |
| Notifications | Choices belong to one browser or installed app, not to the whole of Shepherdr (`internal/notifications/types.go:79`). One checkbox per agent status and per event (`web/src/notifications.ts:661`). | Ticket choices join the same form and the same record. |
| Agent-written text in notices | **File shared** never names the files, because agents write the names (`internal/notifications/types.go:252`). It names only the space and the tab name the person gave. | Same rule for tickets: no titles, options or comments. |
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

**Outside Herdr and waking.** A caller from Outside Herdr can't watch, because there is no checked terminal to wake. The person can add a Codex terminal as a watcher or assignee by picking it from the live list, and Shepherdr can then wake it. A change made from Outside Herdr wakes nobody: Shepherdr can't tell which agent made it, so it could wake an agent for its own change.

**Limit.** Any process of the same account can still impersonate a terminal or edit the files on disk. Shepherdr already accepts this for shares. The check prevents mistakes, not a hostile program on the same account. With sign-in off, a local program can also use Shepherdr's own web requests, so "only the person can answer" or change the waking setting holds against it only when sign-in is on.

## 4. Data

One file per ticket in an owner-only `tickets` folder inside the `-share-dir` folder, replaced atomically (changed from "beside" by the orchestrator on 2026-12-19, a technical choice, so two Shepherdrs never share one tickets folder; the share store never lists, counts or deletes it, but deleting the share folder by hand deletes tickets too). Each file holds the ticket and its own trail, so one write is always complete.

```
number        12, shown as #12, counted across all projects, never reused
project       short text; defaults to the caller's space name
kind          decision | review | task (later)
title, body   plain text, with size limits
state         open | started | for_you | finished | dropped
asked_by      the checked terminal, or Outside Herdr
assignee      a checked terminal, You, or nobody; with who assigned it and when
watchers      checked terminals, each with why it watches and its last wake
removed       terminals the person removed, which can't add themselves again
options       2 to 5 labels (decisions only)
answer        choice or approval, note, time
files         share ID, name, size, type and an optional role
waits_on      ticket numbers (later)
revision      goes up when the question, options or files change
trail         time, who, what, from, to, text; entries are only added
```

- **No cycles.** Only the waiting ticket stores the link. Adding one walks `waits_on` from the other ticket and refuses if it leads back. "Unblocks" is worked out, not stored.
- **One switch** for waking is stored beside the tickets, not in each ticket. If it can't be read, waking is off.
- **Ready** is also worked out: open, with nothing unfinished to wait on.
- **A deleted file** stays on the ticket as its name, type and size with "Deleted from Shared files". The delete confirmation says which tickets link to it. A link never prevents deletion.
- **A closed space** doesn't close its tickets. They keep the project name.
- **Deleting a ticket** removes its trail too. Only the person can do it.

### Assignee

**Recommendation: include it in the first version.** Watching defaults to the assignee, and an answer is often for someone other than the agent that asked. The assignee is whoever acts on the answer.

- A new ticket is assigned to nobody. Then the person's answer finishes it, so a quick question leaves nothing to tidy up.
- With an assignee, a choice or approval moves the ticket to **Open** instead. The assignee starts and finishes it. **Ask for changes** always moves it to **Open**, and the agent that asked can ask again on the same ticket.
- An agent can take an unassigned ticket, assign it to the person, or give up its own. Only the person can assign another agent. Otherwise one agent could get another one woken.
- Finishing is not approving. An agent can't finish or drop someone else's question while it is **For you**, and the recorded answer never changes.
- **Assigned by** needs no field of its own beyond the name and time shown. The trail keeps every earlier assignment.

### Watchers

| Who | May do |
| --- | --- |
| An agent | Watch or unwatch for itself only, from a checked terminal |
| The person | Remove anyone, and add a terminal picked from the live list of agents |
| Shepherdr | Adds the agent that asked, and an agent when it is assigned |

- When the person removes a terminal, it stays removed. Only the person can add it back.
- A watcher is one exact terminal process, the same check as in section 3. When that terminal closes, it stops watching and the trail says so.
- If its agent exits, the watcher stays but isn't woken. If the same kind of agent starts again in that terminal, it counts as the watcher. Herdr Core's terminal facts don't show that it is a new conversation.
- A ticket has at most 20 watchers.

### State names

Herdr's words stay Herdr's. Tickets never use working, blocked, idle, done, unknown or error.

| Ticket state | Meaning |
| --- | --- |
| **Open** | Nobody has started. Later it also shows **Ready** or "waiting on #14". |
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
shepherdr ticket show 14 [12 …]     the ticket, its answer and its trail
shepherdr ticket wait 14            returns when the person has answered
shepherdr ticket list [--project P]
shepherdr ticket drop 14            the asker withdraws its question
shepherdr ticket ask 14 …           the asker asks again on the same ticket
shepherdr ticket watch 14           wake this terminal when it changes
shepherdr ticket unwatch 14
shepherdr ticket assign 14 me|you|none
shepherdr ticket start 14           the assignee only
shepherdr ticket finish 14          the assignee only, never while it's For you
shepherdr ticket wait 14 --change   returns at the next change, not only an answer
shepherdr ticket list --watching

Later: new, --waits-on, list --ready
```

- `--json` gives every command a stable form. The agent note and `--help` explain when to ask.
- `share --ticket` links files without agents handling share IDs. Agents still can't list or read shares.
- Only the checked terminal that asked can change or withdraw its question. Others can comment and link files, always labelled with who did it. Callers from Outside Herdr can't be told apart, so any of them can change a question asked from outside.
- `wait`, `show` and `list` are the base. They work with waking off, for Codex, and for anything else outside Herdr, without typing into a terminal.
- `watch` refuses a caller from Outside Herdr and says to use `wait --change`.
- When waking is off, `watch` still works and says that this terminal won't be woken.
- **No HTTP for agents.** An agent has no browser session, so HTTP would need a new secret and a way in from the network. The socket already means "same account".
- Output marks titles, comments and notes with who wrote them. One agent's ticket is not an instruction from the person to another agent. The agent note says so too, and says not to comment only to acknowledge.

## 6. Sending the answer and waking watchers

### What the person sees

Choosing an option only selects it. **What will be sent** then shows the terminal, its Herdr status and the full text (mock 02b). The main button names the terminal: **Send to lantern / art**. When waking is on, the same box names the other watchers it will wake (mock 02b-v2). **Save only** records the answer and types nothing anywhere, so it wakes nobody. No separate confirmation is needed, because the page is the confirmation.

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
5. It sends once and adds **Sent**, **Not sent** or **Couldn't confirm** to the trail. It never retries, and an answer that wasn't sent is not followed by a wake to that terminal. "Sent" means Herdr typed it, not that the agent read it.

### How it is typed

Use herdr-core's `terminal.send`. It pastes the text and presses Enter. Unlike **Message** today, it needs no control of the terminal and no resize. *Tested* on 0.1.23:

| Case | Result |
| --- | --- |
| Agent is blocked | Refused. Typing could answer its permission question. Never use `force`. |
| Only send if `idle`, but the terminal is `working`, `done` or a plain shell | Refused, nothing typed |
| Plain shell, with no status condition | **The text ran as a shell command** |
| Text containing the code that ends a paste | Code removed, text stayed inside the paste |
| Address after a terminal was removed, or after a core restart | Not reused in either case |
| Person is in the middle of typing there | Core waits until they send or clear it, at most 60 seconds after their last key. Then **it types anyway and submits both together** |
| The agent blocks, starts working or exits during that wait, with `if: idle` | Refused, nothing typed |
| The same with no status condition, and the agent exits | The notice ran in the shell: "command not found" |
| Shepherdr closes the connection during that wait | Nothing typed, then or later |
| No unfinished text | Typed within 0.3 seconds, confirmed after about 5 |

So nothing may go to a terminal without a current agent. Shepherdr reads the status fresh and sends only if that status still holds: `idle` or `working` for an answer, `idle` for a wake. It gives up after 15 seconds and closes the connection, so it doesn't wait out someone who is typing. The trail then says **Couldn't confirm**.

**Agents at `done`.** This is the usual state of an agent that finished and hasn't been looked at, so skipping it would miss most agents. Core has no condition for it, and the agent could exit to its shell during those 15 seconds. So a `done` agent gets only the fixed one-line notice, for answers too, and the page shows that line. The line was run in bash and did nothing but print an error.

The Herdr TUI has `agent.prompt`, which refuses when the agent has left its pane (`docs/herdr-integration-discovery.md:36`). It was not tested here. The first version saves answers for Herdr TUI terminals but doesn't send them, and doesn't wake Herdr TUI terminals.

### Waking watchers

**The setting.** **Wake watching agents** is one switch for all of Shepherdr, in **Settings**, shared by every device (mock 08b). Only the person can change it, in the browser. *Default: on (decided by the human 2026-12-20; the earlier recommendation was off).* It types without a tap, uses agents' paid time, and can submit text left unfinished, so its warning stays beside the switch. A person who turns it off keeps it off. Turning it off also drops anything waiting.

Per project would be weaker, not safer. A ticket's project is text an agent writes, so an agent could move a ticket to a project where waking is on. To quiet one ticket, remove its watchers. A choice per space can come later if one switch proves too blunt.

**The notice.** It is the same every time except for the numbers:

```
Shepherdr: automatic notice, ticket 14 changed. Read it with: shepherdr ticket show 14
Shepherdr: automatic notice, tickets 12 and 14 changed. Read them with: shepherdr ticket show 12 14
```

It is one line, with no title, comment, name or note, and no character that makes a shell do more than fail. "Automatic notice" tells the agent that the person didn't type it.

**What wakes a watcher**

| Change | Wakes |
| --- | --- |
| The person answers | Every watcher except the agent that asked, which gets the answer itself |
| Comment | Every other watcher |
| State change, or the question is changed or asked again | Every other watcher |
| Assigned | The new assignee only |
| Created | Nobody. The only watcher is the one that created it |
| File linked | Nobody. A comment can say why the file matters |
| Watching, unwatching, and wakes themselves | Nobody |

The agent that made a change is never woken for it.

**When it is typed**

1. The terminal must be the same process, in live Home, with the same kind of agent, at `idle` or `done`.
2. If the agent is `working`, `blocked`, in `error` or `unknown`, the wake waits until it is `idle` or `done`. Nothing has been typed yet, so this isn't a retry. A terminal has at most one waiting wake, which gathers every ticket that changed. **Exception, the assignee of a Started ticket** (decided by the human 2026-12-20; widened the same day to the assignee of any Open or Started ticket, because Claude Code reports `working` while a background command runs, so a waiting wake could wait forever): it is also woken while `working`, typed right away, because agents such as Claude Code and Codex read text typed mid-turn at their next step. It still waits while `blocked`, in `error` or `unknown`, because typing could answer the prompt on screen. It gets every change except its own, under the same switch, notice, gathering, once-a-minute limit and 10-wake stop.
3. Changes are gathered for 10 seconds. A terminal is woken at most once a minute.
4. After 10 wakes on one ticket since the person last acted on it, waking stops for that ticket. Two agents answering each other's comments would otherwise run forever. The person gets a notice, and any answer or comment from them starts it again. Wakes caused by the person's own changes don't count toward the 10, and only the person's answer or comment starts waking again; assigning, finishing or dropping doesn't (amended 2026-12-20, approved by the human).
5. Each wake is tried once. Nothing uses `force`.

**The trail** says what happened: "Woke lantern / art", or "Didn't wake lantern / qa" with one reason: its agent had ended, the terminal closed, waking was turned off, waking stopped after too many wakes, or Shepherdr restarted. If Herdr didn't confirm, it says "Couldn't confirm waking lantern / qa" (mock 09b). A wake that is still waiting shows on the watcher's row. The reasons also include: the watcher was removed, the ticket was deleted, and this Herdr Core is too old to type safely. Deleting a ticket ends an answer or new-ticket line that Herdr is still holding back for it; dropping it, or assigning it to someone else, ends a held new-ticket line; assigning it to someone else also ends a wake held for the former assignee (2026-12-20) (amended 2026-12-20, approved by the human).

### Risks and answers

| Risk | Answer |
| --- | --- |
| One agent makes the person's tap type into another agent | Answers go only to the checked terminal that asked. The project is a label, and an assignee or watcher only ever gets the fixed notice. |
| A label hides what is sent | There is no separate reply text. Labels are one line, at most 60 characters, without control or direction-changing characters. |
| An agent changes the options just before the tap | The revision and text must match what was shown. |
| The terminal closed, or another took its place | The process ID and start time must match. Otherwise the answer is saved, not sent (mock 07). |
| The agent exited and left a shell | No current agent means no send. |
| One agent wakes another | Only a terminal that signed itself up, or that the person picked, can be woken. The text is fixed. |
| A woken agent follows hostile text in the ticket | `show` marks who wrote what. The notice says it is automatic. This risk stays: waking makes an agent read another agent's words sooner. |
| Agents wake each other in a loop | No wake for its own change, one a minute, and a stop after 10 (above). |
| A wake submits text the person left unfinished | Shepherdr gives up after 15 seconds. It can't prevent this once about 45 seconds have passed since the last key, and Core doesn't report unfinished text. The setting says so. |
| An agent fakes a "[Shepherdr]" message | Any same-account process can already type into terminals. The ticket is the record, so the text points to `ticket show`. |
| A ticket contains hostile text | Shown as plain text: no Markdown, links or HTML. Files keep today's preview rules. |
| A prompt appears just as a wake reaches a working assignee | Herdr Core 0.1.23 checks the status, pastes, then presses Enter about 0.2 s later without checking again, so Enter could accept a prompt that appeared in between. Wakes come at most once a minute, and the person accepted this and asked to raise it with Herdr: re-check the status before Enter (decided by the human 2026-12-20). Answers sent after a tap have the same gap. |

## 7. The pages and notifications

| Mock | Shows | Version |
| --- | --- | --- |
| 01-home | **3 for you** in Home's bottom bar and a Tickets button beside Shared files | First |
| 01-needs-me | The **For you** list | First |
| 02a, 02b-v2 | A decision: images, options, note, what will be sent and who it wakes | First |
| 03a, 03b-v2, 03c-v2 | A review: audio, Markdown, answer, trail with wakes | First |
| 03-v2, 06-v2 | **Waiting on** and **Unblocks** cards | Second |
| 04-v2 | All tickets, grouped by state, with filters | Second |
| 05-v2, 06-v2 | Desktop: list with a ticket beside it, and the full ticket | First for the ticket, second for filters and links |
| 07 | Answer saved but not sent | First |
| 08a, 08b | Settings: ticket notifications, and **Wake watching agents** | First |
| 09a, 09b, 09c | Assignee and watchers, trail with wakes, adding a watcher | First |
| 10 | Desktop ticket with assignee and watchers | First |

- **For you** comes first, oldest first. In the second version, tickets that hold up the most others go first, as the mocks show.
- After an answer, the next ticket opens.
- The phone uses a list grouped by state instead of a board with columns. No graph view.
- Unfinished tickets assigned to the person also appear under **For you**, with **Mark finished**.
- The person can comment on any ticket. The page says who the comment will wake.
- When waking is off, the watchers list says "Waking is off. These agents see changes when they check."

### Notifications for the person

Agent-status choices today belong to **one browser or installed app**. A phone and a laptop can differ. Ticket choices work the same way, in the same form with the same **Save** (mock 08a). Only **Wake watching agents** is shared by all devices, and its text says so.

| Notify me when a ticket is | Default | Title |
| --- | --- | --- |
| **For you** | On | Ticket #14 for you from art |
| **Assigned to you** | On | Ticket #14 assigned to you by art |
| **Commented on** | Off | New comment on ticket #14 from engine |
| **Created** | Off | Ticket #14 created by art |
| **Open**, **Started**, **Finished**, **Dropped**: one choice each | Off | Ticket #14 is Started |
| **Waking agents too often** | On | Ticket #14 stopped waking agents |

- **The text.** The body is the space of the terminal that made the change, such as "lantern", or "Outside Herdr". "From art" is the tab name the person gave, and is left out when there is none. The ticket's project isn't used, because an agent writes it.
- **Keep today's rule for agent-written text.** Notices never contain titles, options, comments or file names. They show on a locked phone, and an agent could write one that looks like an alarm. The number is Shepherdr's own, and tapping opens the ticket.
- The person's own changes don't notify them.
- One change sends at most one notice, even when several choices match. The order in the table decides which.
- Comments and state changes send at most one notice per ticket per minute. **For you** and **Assigned to you** are never held back.
- Every ticket in the first version is created by asking, so **Created** matters mainly when **For you** is off, and more once tasks exist.
- Browsers that already have notifications on get the new choices with these defaults, as happened when **error** was added.

## 8. Conflicts and proposed document changes

| Document | Conflict | Proposed text |
| --- | --- | --- |
| `docs/north-star.md:97` | "Project planning" is outside the product. | Replace "Project planning" with "Project planning beyond tickets (schedules, estimates, sprints, automatic assignment)". |
| `docs/north-star.md`, new section | Tickets aren't described. | "**Tickets.** An agent can ask the person for a decision or a review with `shepherdr ticket`. The person answers in Shepherdr. An answer is sent only when the person taps, only to the terminal that asked, and only as the text shown. Only the person can answer. Agents can watch a ticket. While **Wake watching agents** is on (the default), Shepherdr types a fixed notice to an idle or done watcher when its ticket changes, and right away to the agent working on a Started ticket, never while it is blocked. Shepherdr never assigns, starts, schedules or retries agents." |
| `docs/ui-direction.md:29` | No other main screen. | Add: "Home also opens **Tickets**, the questions agents asked the person and their answers." |
| `docs/ui-direction.md:20` | Two sets of state words. | Add: "Ticket states are **Open**, **Started**, **For you**, **Finished** and **Dropped**. They never use Herdr's status words or style." Add **Wake watching agents** to Settings, which applies to every device, and the ticket choices to Notifications. Also allow ticket numbers such as #14 on screen. |
| `docs/architecture-proposal.md:17` | No stored product data beyond access, uploads and shares. | Add: "Tickets are stored by Shepherdr, one owner-only file each. They are not Herdr state." |
| `docs/herdr-core-plan.md:154` | `terminal.send` is listed as never used. | Allow it for ticket answers and wakes only, never with `force`. |
| `docs/shared-files-proposal.md` S5, S6 | Audio isn't previewed. Agents only add. | Add MP3, WAV, OGG and M4A previews. Note that tickets are readable by agents, while shared files still aren't. |
| `docs/notification-architecture-proposal.md` | No ticket events. | Add the events and text in section 7, with the same rule for agent-written text. |

**Is this a second agent runtime?** No, as long as Shepherdr only passes on that something changed. With the setting on, waking a watcher is a notification that happens to go to an agent: the agent or the person chose it, the text is fixed, and the agent decides what to do. It would become a runtime if Shepherdr assigned work, started agents, scheduled them, retried a wake, or enforced locks. Those stay out, setting or not.

The request's wake-up when a ticket's last blocker closes can follow the same rule in the second version, as one more change that wakes watchers.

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
6. **Notification defaults.** *Recommend For you, Assigned to you and Waking agents too often on, the rest off.*
7. **Assignee in the first version?** *Recommend yes. It says who acts on the answer, and watching depends on it.*
8. **Where does the waking setting live?** (a) One switch for all of Shepherdr. (b) One per project or space. (c) Both. *Recommend (a).*
9. **Is waking on or off at first?** *Recommend off, with the person turning it on once. On would match the request sooner, but every upgrade would start typing into terminals.*
10. **Which changes wake watchers?** *Recommend answers, comments, state changes and changed questions for all watchers, assignment for the new assignee only, and not files or creation.*

**Security**

11. **Where may a reply go?** (a) Only the terminal that asked. (b) Also one the person picks. (c) One the agent names. *Recommend (a) now, (b) later, never (c).*
12. **Is the page itself enough confirmation?** The alternative is an extra sheet on every answer. *Recommend the page: choose, read, send.*
13. **May callers Outside Herdr ask?** Their answers can't be sent, only read. *Recommend yes. Otherwise Codex can't ask.*
14. **May every same-account process read all tickets and your notes?** *Recommend yes. They could read the files anyway.*
15. **Preview audio from shares?** *Recommend yes, with today's protections.*
16. **May the person delete a ticket with its trail?** *Recommend yes, in case an agent writes a secret into one.*
17. **Who may add a watcher?** (a) An agent adds only itself, and the person can add any live agent terminal. (b) Agents can also add or assign other agents. *Recommend (a). With (b), one agent could have another one woken.*
18. **Accept that a wake can submit text left unfinished in a terminal?** The alternative is to leave waking out until Herdr Core can refuse in that case. *Recommend accepting it with the setting off by default and the warning beside it, and asking Herdr for that option.*
19. **May agents' titles or comments appear in notices?** *Recommend no, the same as shared files.*

## 11. Technical choices for the orchestrator

- One JSON file per ticket. SQLite would add a large dependency for a few hundred small records.
- Extend the share socket instead of adding a second one.
- Send the complete ticket list on the Home connection, as Shared files does. Load a ticket's trail when it opens.
- Use `terminal.send` only with Herdr Core 0.1.20 or newer. Older cores can type after Shepherdr gave up and submit unfinished text with it, so there answers, new-ticket lines and wakes are saved only, and the page says why (amended 2026-12-20, approved by the human; was "when Core offers it").
- Limits to start with: 120 characters for a title, 8 KiB for a body or note, 20 files, 20 watchers, and 20 unanswered questions per terminal.
- Keep waiting wakes in memory, at most one per terminal. The trail records one when it starts waiting, so a restart can close it as "Didn't wake".
- The ticket choices are new fields in each browser's saved notification events. A missing field must read as its default, as `error` does today, because a page still open from before the upgrade won't send them.
- The service worker needs the new event kinds and a check for ticket links. An old one shows "A workspace changed."

## 12. Risks

- Agents may ask too often. The agent note should say when to ask.
- Core waits for a person's unfinished text, then types and submits both (section 6). Save first, then show the result when it arrives.
- Each wake is a paid turn for the agent, and its next `done` can send the person one more agent notice.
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
9. **Waking, off.** Nothing is typed for any change. `wait --change`, `show` and `list --watching` still report it.
10. **Waking, on.** A comment by one Claude Code agent wakes another that is idle, and one that is done, with exactly the fixed text. The agent that commented isn't woken. The agent that asked gets the answer once and no wake.
11. Change a ticket while its watcher is working, then blocked. Nothing is typed until it is idle or done, then one notice covers every change. The assignee of an Open or Started ticket is the exception: it gets the notice right away while working, and nothing while blocked (2026-12-20).
12. Exit a watcher to its shell, close it, and start a new terminal. Nothing is typed, and the trail gives the reason. Repeat with someone typing in that terminal: they aren't interrupted.
13. A Codex terminal added by the person is woken by the person's comment. A comment from Outside Herdr wakes nobody.
14. Two agents that always comment when woken stop after 10 wakes. The person gets one notice, and a comment from them starts it again.
15. An agent can't add, remove or assign another terminal, change the setting, or watch again after the person removed it.
16. **Notifications.** On a real Android phone and a second browser with different choices, trigger every ticket event. Each arrives only where it was chosen, once, with the text in section 7 and no agent-written words, and opens its ticket. Upgrade a browser that already had notifications on and check the defaults.

## 14. Work split

One worker at a time, each with an independent review and separate integration.

- **A. Tickets on the server:** storage, socket requests, the command, `share --ticket`, the assignee, watching without waking, limits. Gate: checks 5, 8, 9 and 15, and the Codex part of 3.
- **B. Phone and desktop pages:** For you, the ticket, audio, comments, assignee and watchers, **Save only**, the notification choices. Gate: checks 2 and 16, with agents reading answers through `wait`. This is already useful without sending.
- **C. Sending:** section 6 only, with a security-focused review. Gate: checks 1, 4, 6 and 7.
- **D. Waking:** the setting and the rest of section 6, after C, because it uses the same sending code without a tap. Its own security-focused review. Gate: checks 10 to 14.
- **E. Second version:** tasks, links, Ready, all tickets with filters. Planned only after A to D are used for real.
