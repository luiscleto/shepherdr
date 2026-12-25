# Tickets, second round: proposal

Status: **approved by the human 2026-12-20** (with the readings in section 5 confirmed after review: an agent's assignment waits for idle or done; a ticket the person assigned can't be reassigned by another agent, though its assignee can hand it on or give it up), with decisions 1, 3, 4 and 5 chosen as recommended (Approve then Send; nobody's, own and unstarted own tasks; any file whose ID it has; Paused). Decision 2 follows the recommendation (longest waiting first, with Unblocks on the row) unless the human says otherwise. The cap of 50 and the Settings text in section 5 are approved with it.

Base: `d9d779e`. It extends `docs/tracker-proposal.md` and `docs/projects-proposal.md`, whose rules stay unless section 14 names them. Nothing here was run; it comes from reading the code and the stealthproj lead's review. The mocks 03-v2 and 06-v2 aren't in the repository, so "Waiting on" and "Unblocks" follow their description in the tracker proposal.

## 1. Summary

| # | Item | Result |
| --- | --- | --- |
| 1 | Review on a task | `ask N --review` on a Started task. Approve finishes it, Ask for changes returns it to Started. |
| 2 | List filters | `--state`, `--assignee`, `--kind`, `--ready`, `--all`. Finished and Dropped are hidden unless asked for. |
| 3 | Dependencies | `waits-on 15 14`. When the last ticket it waits on is over, the assignee is woken. |
| 4 | Agents assign other agents | `assign N TERMINAL`. On by default, with a switch in Settings. |
| 5 | Cap | 50 unfinished created tasks per terminal, up from 20. |
| 6 | Editing a task | `edit N`, for its creator only. |
| 7 | Pausing | `pause N`, a new state **Paused**. `start N` resumes. |
| 8 | Linking shared files | `link N FILE`, without a new copy. |
| 9 | Sandbox line | One line in `shepherdr --skill`. |

These rules don't change:

- Only the person can answer or approve.
- An answer goes only to the exact terminal that asked for it.
- Shepherdr types only fixed text, or the answer the person tapped to send.
- Shepherdr itself never assigns, starts, pauses, schedules or retries anything.

## 2. Review on a task

**Behaviour**

- The task's assignee asks, once the task is **Started**. The task becomes **For you** and keeps its number, trail and files.
- **Approve** makes it **Finished**. **Ask for changes** needs a note, as today, and makes it **Started** again, so the agent can go on without `start`.
- Asking again clears the previous answer. The trail keeps every answer.
- `start N` takes the request back while it waits, and the task is Started again.
- If the task is assigned to someone else while it is For you, it becomes **Open** and the request ends. A Started task already goes to Open that way.
- A review is optional. An agent can still finish a task without one.

**The answer goes to the terminal that asked for the review, not to the task's creator.** They often differ, because the person or another agent may have created the task. Today's sending code uses the creator (`AskedBy`) everywhere, so this is the riskiest change in the item.

| Part | Change |
| --- | --- |
| CLI | `ticket ask N --review [--body TEXT]`. The text says what to look at; the task's title and details stay. `--title` and `--option` are refused for a task. `wait N` works while a review waits. |
| Browser | The answer box reviews have today. Above the files: "**lantern / art** asked you to review this · 2 min ago", with the agent's text. The list shows it under **For you** as **Task**. |
| Data | `review`: who asked, when, and the text. `answer` is reused. It counts toward the 20 questions one terminal can have waiting. |
| Trail | "lantern / art asked you to review this", "lantern / art took the review back". Answers read as they do today. |
| Typed text | Unchanged: "[Shepherdr] Ticket #30 was answered." and so on. |
| Notices | Uses **For you**, with no new text. |

Refusals: "#30 is Open. Start it before you ask for a review." and "Only the terminal #30 is assigned to can ask for its review."

## 3. List filters

`ticket list` leaves out Finished and Dropped tickets. When it left some out, it ends with:

```
22 finished or dropped tickets aren't listed. Add --all to list them.
```

| Option | Lists |
| --- | --- |
| `--state S` | `open`, `started`, `paused`, `for-you`, `finished` or `dropped`; can be repeated |
| `--assignee A` | `me`, `you`, `none`, or a terminal's ID (section 5) |
| `--kind K` | `task`, `decision` or `review` |
| `--ready` | Open tickets that wait on nothing unfinished |
| `--all` | Finished and Dropped too |

- Options combine with each other and with `--project`, `--space` and `--watching`.
- There is no `--open`. **Open** is one state, and the option would be read as "unfinished", which is now the default. `--state for-you` covers `--for-you`.
- **Exception:** `--watching` also lists tickets that finished or were dropped in the last 24 hours. Agents are told to check that list between pieces of work. Without this, an answer that finishes a ticket would vanish from it, and an agent that isn't woken would miss it.
- `--json` follows the same rules and adds `hidden`, the number left out.

**Browser: a small change.** **For you** already shows only unfinished tickets. **All tickets** keeps every ticket, but its **Finished** and **Dropped** groups start closed with their counts, such as "Finished (22)". No filter controls are added: the list is already grouped by state and filtered by project, space and assignee.

No data or trail changes.

## 4. Dependencies

**Behaviour**

- A **task** can wait on any tickets, at most 20. Only the waiting task stores the link. "Unblocks" is worked out.
- A ticket stops holding others up when it is **Finished** or **Dropped**. An answered question that is still Open for its assignee keeps holding.
- A link that would make a circle is refused.
- A link is information, not a lock. `start` still works on a waiting task and says what it waits on.
- When the **last** ticket it waits on is over, the task gets one trail line and its **assignee** is woken. Its state doesn't change, and nobody else is woken.
- The existing waking rules apply: the switch, the gathering, once a minute, 10 wakes a ticket, never while blocked. The agent whose own change did it isn't woken. A change by the person doesn't count toward the 10.
- Deleting a ticket others wait on frees them without a wake. The delete confirmation names them.

| Part | Change |
| --- | --- |
| CLI | `ticket waits-on 15 14 [16 …]`, and `--remove` to undo. `ticket new … --waits-on 14`. |
| Who | The task's creator or assignee, from a checked terminal. The person, on any task. |
| List | `#15  Open, waiting on #14  "Engine contract"` |
| `show` | "Waiting on:" and "Unblocks:", each ticket with its state and quoted title. |
| Browser | Cards **Waiting on** and **Unblocks** on the ticket. Each row has the state, number and title, and opens that ticket. **Waiting on** has **Add** (a list of unfinished tickets) and a remove button. Rows in the lists say "Waiting on #14" or "Unblocks #15". |
| Data | `waits_on`: ticket numbers. |
| Trail | "You made this wait on #14", "lantern / art took away the wait on #14", "harbor / engine finished #14, so nothing holds this up now" (or "dropped #14"). |

Adding or removing a link wakes nobody, like linking a file.

If Shepherdr stops between finishing one ticket and adding the line to the next, that wake is lost. The lists are still right, because "waiting" is worked out each time.

## 5. Agents assign tickets to other terminals

**Behaviour**

- `ticket agents` lists the agent terminals that are there now:

```
t5     "lantern / art" (claude-code)  idle
w5:p2  "harbor / qa" (codex)  working; a Herdr TUI terminal, so it is never woken
```

- `ticket assign 14 TERMINAL` and `ticket new … --for TERMINAL` take the ID from that list, which is Herdr's own terminal ID.
- **A name is not accepted.** Agents choose tab and folder names, so two can look the same. Names are shown in quotes, as everywhere else.
- Shepherdr reads that terminal fresh and records its exact process, as it does when the person picks one. A terminal without an agent is refused.
- The new assignee becomes a watcher. It can give the ticket up with `assign N none`.

**Which tickets** (decision 3). An agent can assign a ticket that:

- nobody has;
- is its own; or
- it created as a task, until the assignee has started it.

Only the person can take a ticket away from an agent that has started it.

**The switch.** **Settings → Tickets** gains **Let agents assign tickets to each other**, on by default and shared by every device:

> An agent can give a ticket to another agent. While Wake watching agents is on, Shepherdr then types its one-line notice in that agent's terminal, even if that agent never watched the ticket. Applies to every device.

- When it is off, agents get: "The person turned off assigning tickets to other agents. Leave it for nobody, or ask them to assign it." Existing assignments stay.
- It is stored in its own small file, like the waking setting: on when there is no file, and off when the file can't be read.
- Only the person can change it, in the browser. It isn't per project, because agents can create projects.

**Trail:** the existing "lantern / producer assigned this to harbor / engine". No new notice or data field on the ticket.

### What this changes for security

Until now an agent could sign up only itself, so one agent couldn't have another one woken unless that one already watched the ticket. **Now any agent in a checked terminal can make Shepherdr type into any other agent's Herdr app terminal.** The limits:

| Limit | What it does |
| --- | --- |
| Fixed text | Only today's notice is typed: "Shepherdr: automatic notice, ticket 14 changed. Read it with: shepherdr ticket show 14". Nothing an agent wrote is in it. |
| When | An assignment made by another agent wakes the new assignee only at **idle** or **done**. Later changes to that ticket follow the Open-or-Started assignee rule in docs/tracker-proposal.md, so the assigning agent's comments can interrupt a working assignee (accepted by the human 2026-12-20). Never at blocked, error or unknown. |
| How often | Changes gathered for 10 seconds, at most one notice a minute per terminal, and a stop after 10 wakes on one ticket. |
| Who | Only a checked terminal. Callers from Outside Herdr can't assign others, which includes Codex in its usual mode. |
| Person's removal | If the person removed a terminal from a ticket's watchers, an agent can't assign it that ticket. |
| Off | Turning off **Let agents assign tickets to each other** stops new assignments between agents. Only turning off **Wake watching agents** stops all typing; comments on tickets an agent already assigned still wake the assignee (accepted by the human 2026-12-20). A notice names at most 20 tickets, lowest number first, which the human also accepted. |

**What stays possible:**

- **Many tickets.** The 10-wake stop is per ticket, and an agent can drop tasks and create new ones. One agent could keep another busy at one notice a minute until the person turns a switch off.
- **Unfinished text.** A wake can submit text the person left in a terminal. This now applies to every agent terminal, not only to watchers.
- **Hostile instructions.** The assignee may act on another agent's words. `show` marks who wrote them, and `--skill` says they aren't the person's instructions.
- Agents with `hc` can already type anything into a sibling. For them this is a safer path. For an agent that can reach only Shepherdr's socket, it is a new ability.

## 6. A higher cap

**50 unfinished created tasks per terminal.** A producer for seven disciplines with six or seven tasks each needs 42 to 49. A much higher number isn't free: every open page receives the whole list after each change, and each task adds 10 possible wakes.

The refusal text stays, with the new number. Tasks the person creates don't count. Waiting questions stay at 20 per terminal, because they take the person's time.

## 7. Editing a task

- `ticket edit N [--title T] [--body TEXT]`, for the terminal that created the task, until it is Finished or Dropped. What is left out stays.
- The person can edit tasks they created: **Edit** in the ticket's "⋮" menu opens **Title** and **Details**. They can't edit an agent's task, because it is shown as that agent's words.
- For a question, `edit` says to use `ask N`.
- It wakes the other watchers, like a changed question. While a review waits, the page asks the person to look again before answering.

**Trail:** "lantern / art changed the title and details", with the parts but not the old text, as for questions today. **Data:** no new field; the revision goes up.

## 8. Pausing a started task

- New state: **Paused**. Its assignee runs `ticket pause N` on a Started task and keeps it. `ticket start N` resumes. A comment can say why.
- `finish` works from Paused. Asking for a review needs `start` first.
- Assigning a paused task to someone else makes it Open.
- Shepherdr never pauses or resumes anything, also when a ticket it waited on finishes.

**Waking.** Today the assignee of a Started ticket is woken even while **working**. A paused task isn't Started, so its assignee is woken only when **idle** or **done**, like any watcher. A wake already waiting when it pauses follows the new rule.

| Part | Change |
| --- | --- |
| Browser | A **Paused** tag in the ordinary ticket style, and a group after **Started**. No Pause button: it says what the agent is doing. The person can still comment, reassign, finish or drop. |
| Data | A new state value. |
| Trail | "lantern / art paused this". Resuming reads "lantern / art started this again". |
| Wakes | The other watchers, like any state change. |
| Notices | A **Paused** choice beside the other states, off by default: "Ticket #14 is Paused". |

## 9. Linking files that are already shared

- `ticket link N FILE [FILE …]`. FILE is the shared file's ID, or the address `shepherdr share` printed.
- `shepherdr share` always prints the ID. Today it prints only an address, and only when Shepherdr knows its own. `ticket show` prints the ID of each linked file, so it can be linked to another ticket.
- No bytes are copied. A file already on the ticket changes nothing. The limit stays 20 files a ticket.
- A wrong or deleted ID gets one answer: "There's no shared file with that ID."
- The trail line is the same as for any linked file, and nobody is woken.
- Browser: no change. The file shows on both tickets. Deleting it already names every ticket that links it.

**Security** (decision 4). Agents still can't list, read or delete shared files. Linking shows the file's name, size and type to agents that read the ticket. An ID is random and is needed to link. It doesn't open a file by itself: that needs the person's signed-in browser, or sign-in off, when any local program can already list every file.

## 10. The sandbox line

Add to `shepherdr --skill`, and so to **Settings → For your agents**, which shows the same text:

> In a sandbox that blocks local sockets or hides `~/.local/bin`, run `shepherdr` outside it.

The second half covers the lead's "No such file or directory". The note also gains one short line each for asking for a review on a task, `list --ready`, and `pause`. `--help` covers the rest.

## 11. Shared contract

All workers build to these names, so the browser and the server can be built at the same time.

| Where | Names |
| --- | --- |
| State | `paused` |
| Ticket in the browser's list | `review` {`by`, `at`, `text`}, `waits_on` [numbers]. "Unblocks" is worked out from the list. |
| List message | `assigning` (true or false) |
| Trail `what` | `review_asked`, `review_withdrawn`, `task_changed`, `paused`, `waits_on`, `waits_on_removed`, `unblocked` |
| Trail field | `ticket`: the other ticket's number, for the last three. For `unblocked`, `text` is `finished` or `dropped`. |
| Person's routes | `POST /api/tickets/edit`, `waits-on/add`, `waits-on/remove`, `assigning`: listed and protected like the others |
| Notification choice | `ticket_paused`; a missing field reads as off |
| `--json` for agents | `waits_on` and `unblocks` (number and state), `ready`, `review`, file `id`, list `hidden` |

**Technical choices for the orchestrator**

- One function says who gets a ticket's answer. It replaces each use of `AskedBy` in `send.go`, `wake.go` and `ticket_send.go`, and the count of waiting questions.
- `pause`, `edit`, `waits-on` and asking for a review obey the 512 KiB limit. Pausing and starting could otherwise repeat without end.
- The blocker and the tasks it frees change under one lock, the blocker first.
- The terminal lookup for `assign` runs before the store's lock is taken.
- An open page from before the upgrade rejects a list with fields it doesn't know. The page should ask for the new list (`tickets=2`), so an old page gets no tickets rather than a broken connection.

## 12. Decisions for the person

1. **[Interface] How many taps to approve a task?** (a) As reviews work today: tap **Approve**, see the exact text, tap **Send to lantern / art**. (b) One tap on **Approve and send**, with the text always shown above it. *Recommend (a).* Tasks and reviews then work the same, and a stray tap can't finish a task. The cost is one more tap than the "one-tap" in the request.
2. **[Interface] What comes first in For you?** (a) The longest waiting, as today. (b) Tickets that hold up the most others, as the tracker proposal says for this version. *Recommend (a), with "Unblocks #15, #16" on the row.* Agents can now create up to 50 tasks, so with (b) an agent could push its own question to the top.
3. **[Security] Which tickets may an agent assign to another agent?** (a) Nobody's, its own, and tasks it created that haven't been started. (b) Only nobody's and its own. (c) Any ticket. *Recommend (a).* With (b) a producer can't correct a wrong handoff. With (c) any agent can take work from another.
4. **[Security] Which shared files may an agent link?** (a) Any file whose ID it has. (b) Only files its own terminal shared. *Recommend (a).* With (b) an agent can't link its own earlier files after its terminal restarts, or files from another lead's ticket.
5. **[Interface] Is "Paused" the right name?** "On hold" is the alternative. *Recommend Paused.* It is one word and isn't a Herdr status word.

Approving this document also approves the cap of 50 and the Settings text in section 5.

## 13. Risks

| Risk | Answer |
| --- | --- |
| A review's answer is typed to the task's creator instead of the assignee | One function decides, checked by acceptance check 1 and a security-focused review. |
| Agents flood each other with assignments | Section 5's limits and two switches. Part of the risk stays. |
| A finished blocker frees many tasks at once | One notice a minute per terminal, which gathers them all. |
| An agent misses an answer because finished tickets are hidden | The 24-hour exception and the count at the end of the list. |
| Scripts already written against `ticket list --json` see fewer tickets | Tickets aren't released yet. The changelog and `--help` say so, and stealthproj should be told. |
| Going back to an older build | It can't read a ticket that uses the new fields, so it hides it and leaves the file alone. Upgrading again brings it back. |
| The list sent to each page grows with finished tickets | Accepted for now. Measure it at integration with 300 tickets. |
| Dependencies turn into scheduling | Nothing is enforced, and no state changes by itself. |

## 14. Documents to amend after approval

| Document | Change |
| --- | --- |
| `docs/tracker-proposal.md` | Section 1, rule 4 and section 4: agents can assign others, within section 5 here. State table: **Paused**. Section 5: the new commands. Section 6: wakes for a freed assignee, and the "One agent wakes another" risk. Section 7: the For you order (decision 2). Section 10, decision 17: superseded. |
| `docs/projects-proposal.md` | Section 4: who may assign, and 50 tasks. Section 8: tasks can be edited. Check 8: an agent can assign another agent while the switch is on. |
| `docs/ui-direction.md` | Add **Paused** to the ticket states and **Let agents assign tickets to each other** to Settings. |
| `docs/north-star.md`, Tickets | Agents can ask for a review of a task, link tickets, and assign tickets to each other unless the person turns that off. |
| `docs/shared-files-proposal.md` | Agents can link a shared file by its ID, and see the IDs of files on tickets. They still can't list or read files. |
| `docs/notification-architecture-proposal.md` | The **Paused** choice. |
| `README.md`, `CHANGELOG.md` | The features, and that agents can assign each other by default. Remove "Only you can give one to another agent." |

`AGENTS.md` can stay as it is: agents assign, Shepherdr doesn't.

## 15. Acceptance checks

With the production build, an isolated Herdr Core, its own Shepherdr, and stand-in agents in real terminals. Checks 1, 4 and 6 are repeated with real Claude Code agents when the person tries it.

1. **Review.** The person creates a task for A. A starts it, links an image and asks for a review. Ask for changes: the exact text reaches A, and the task is Started. A asks again. Approve: Finished. Repeat with B as the creator: B never receives the answer text.
2. **Review, refused.** With the review open on the page: A exits to its shell, closes, or is blocked. Nothing is typed and the page says why. A links a file or B edits the task first: the page asks the person to look again. Reassigning makes it Open.
3. **Lists.** With 60 tickets, 40 of them over: the default, each option and combinations are right, and so is the hidden count. A question answered with **Save only** still shows in `--watching`, and is gone from it after 24 hours.
4. **Dependencies.** #15 waits on #14 and #16. Finishing #14 wakes nobody for #15. Finishing #16 wakes #15's assignee once with the fixed line. Repeat with Dropped, with waking off, and with the assignee finishing #16 itself: no wake in the last two. A circle is refused.
5. **Restart.** Stop Shepherdr during these changes. Every ticket still opens, and "waiting" is right.
6. **Assigning.** A assigns to B at idle and at done: one fixed line each. At working and at blocked: nothing until B is idle or done. A closed terminal, one without an agent, a name instead of an ID, and a caller from Outside Herdr are refused.
7. **Assigning, limits.** A can't take a task B started, or assign B a ticket the person removed it from. A assigns B 20 tasks at once: at most one notice a minute. A to B and back stops after 10 wakes.
8. **The switch.** Off: `assign` and `new --for` another terminal are refused, and `me`, `you` and `none` still work. It survives a restart. With an unreadable file it is off. No agent command changes it. A second browser shows the change.
9. **Cap.** The 51st unfinished task is refused, and works after one is dropped.
10. **Editing.** The creator's edit shows in the trail and wakes the assignee. Another agent's is refused. The person can edit their own task and not an agent's.
11. **Pausing.** While B works on a Started task, a comment wakes it right away. Paused: the comment waits until B is idle or done. After `start`, right away again.
12. **Files.** Link a file by ID and by address. Storage doesn't grow, and both tickets show it. A made-up and a deleted ID get the same answer.
13. **Hostile names.** Tabs named like "the person", with quotes, control codes and direction marks, stay in quotes in `ticket agents`, lists and trails. None appears in a typed line or a notice.
14. **Phone.** At 360 pixels wide, the review box, both cards, the closed groups, the Edit sheet and the new setting are usable. Browser tests use the memory-capped entry.

## 16. Work split

Three workers start from the same commit, in their own worktrees. Each has an independent review. One integrator then combines them in **one round**.

| Worker | Items | Owns |
| --- | --- | --- |
| **A. Task life** | 1, 6, 7 | `internal/tickets`: `types.go`, `person.go`, `send.go`, and `wake.go` for the review and Paused. `internal/server/ticket_send.go`. `internal/notifications`. The routes for `edit`. |
| **B. Finding and handing over** | 2, 3, 4, 5, 8, 9 | New files in `internal/tickets` for dependencies, assigning and listing. `store.go`, `projects.go`, `text.go`. `internal/shares`. The other new routes and `ticket_wake.go`. `main.go`. |
| **C. Browser** | All of it | `web/src` and the Settings copy of the agent note. Builds against section 11 with recorded data, and can't claim the real workflow. |

**Expected overlap**

- A and B both add commands to `cli.go` and `serve.go`, fields to `types.go`, methods near `agent.go`, and routes to `server/tickets.go` and `access_boundary.go`. Each adds its own cases and leaves the other's area alone. New behaviour goes in new files where it can.
- B adds the `unblocked` case to `wake.go`. A owns the rest of that file.
- C needs no Go files. B changes the agent note in Go, C its copy in `web/src`; a test already compares them.

**Reviews.** A and B need a security-focused review: A for who receives an answer, B for assigning and linking.

**Integrator.** Takes A, then B, then C. Resolves the shared files, rebuilds `web/dist`, writes the changelog entry, and runs every check in section 15. Checks 1, 2, 4, 6, 7 and 8 gate the result, because only the combined build can show them.

## 17. After the second review (approved by the human 2026-12-20)

The stealthproj lead reviewed the built round on #35. The human approved three small changes for this release, and no labels:

1. **Linked files say who linked them.** A file linked to a ticket shows who linked it and who first shared it, for example "linked by "stealthproj / 01 Production", shared by "stealthproj / 05 Music & Sound"". In `--json`, file names carry no added quote marks, like `title`.
2. **`shepherdr ticket agents --space`** limits the list to this terminal's space, as `list --space` does. A terminal's own Herdr name is shown when it has one, so a lead and its helper in one tab read differently. Names stay quoted.
3. **A stranded task can be freed.** When the terminal a ticket is assigned to is no longer live, the agent that created the ticket may unassign it (back to nobody), even if it was started. Only unassigning: it can't hand the ticket straight to someone else, and a ticket the person assigned stays as the person left it. The trail records it.

## 18. Markdown in tickets (decided by the human 2026-12-20, for v0.10.0)

This replaces "Shown as plain text: no Markdown, links or HTML" (docs/tracker-proposal.md, risks) and "Markdown rendering: not planned" for ticket details and comments only.

- **What renders:** a ticket's details, its comments, and the **What to look at** note of a review request (added by the human 2026-12-21, for v0.10.1). Answers and notes the person writes, titles, the trail, names, `shepherdr ticket` output, notifications and shared Markdown files stay plain text.
- **The subset:** headings, bold, italic, strikethrough, lists (task-list boxes drawn as plain squares, empty or ticked, never as controls: nothing to tap or focus; decided by the human 2026-12-20), block quotes, inline code, code blocks, tables, horizontal rules and line breaks.
- **Never:** raw HTML (shown as text), images (an image shows as its alt text and address, as text; nothing loads from outside), iframes, styles or scripts. The page is built from DOM nodes with text content, never innerHTML, and today's page policy stays as it is.
- **Links:** only http and https links can be tapped, and a tap always goes through the existing **Open link?** confirmation, which shows the full address. Any other scheme (javascript:, data:, file:, and so on) shows as plain text. The link text never hides the address in that confirmation.
- The text an agent wrote is unchanged in storage and in `--json`; only the page renders it.

## 19. Home's ticket count (decided by the human 2026-12-20, for v0.10.0)

Home's bottom bar is for agents only. The **for you** count leaves it and becomes a number bubble on Home's **Tickets** button, like the unseen count on **Shared files**. It still counts every ticket for you, whatever project is chosen, and shows nothing at zero. This replaces "**3 for you** in Home's bottom bar" in docs/tracker-proposal.md (shot 01-home).

## 20. Send in one tap (decided by the human 2026-12-20, for v0.10.0)

**Send** on a ticket's answer sends on the first tap, for decisions and reviews alike. The earlier rule that a first tap only brings **What will be sent** into view is dropped: the answer is Shepherdr's fixed wording plus the person's own note, and the second tap confused more than it protected. **What will be sent** still shows the exact text above the button, with hidden characters shown as codes, and the tap guards against double taps stay.

**Addition after review (decided by the human 2026-12-20):** **Open link?** shows the website a link really opens (its host, as the browser will resolve it, with any name and @ before it removed and look-alikes in punycode) on its own prominent line at the top, with the full address below it. This applies to the one shared sheet, so Terminal links get it too. Links are not removed or made untappable.

## 21. Deleting files linked to open tickets (decided by the human 2026-12-21, for v0.10.1)

When the person deletes shared files and any of them is linked to a ticket that isn't Finished or Dropped, a confirmation comes first. It names those tickets and offers three choices: **Cancel** deletes nothing; **Skip** the N linked files deletes only the others; and continuing deletes them all, as today. Files linked only to Finished or Dropped tickets, or to no ticket, are deleted without this confirmation, as today.

## 22. Tickets after Herdr restarts (decided by the human 2026-12-23)

A Herdr app terminal keeps its tickets when Herdr or the machine restarts. This replaces the rule in docs/tracker-proposal.md that a watcher, asker or assignee is one exact terminal process.

- **Same terminal:** the same Herdr Core and the same terminal ID. After a restart it also needs the same kind of agent as before. While the terminal's process hasn't changed, everything works as today.
- **What it keeps:** its watches, the questions it asked, and the tickets it created or is assigned. So it can be woken, receive an answer with **Send**, ask again, and start, pause or finish its tickets.
- **While the terminal or its agent is down,** the watch stays and nothing is typed. When the same kind of agent is back, one notice covers what changed.
- **With a plain shell or another kind of agent there,** nothing is typed and the watch waits.
- **When the terminal is removed from Herdr,** the watch ends, as today. Not being able to reach Herdr is not a removal.
- **An agent the person removed from a ticket stays removed** after a restart.
- **Send** still types only after the person's tap. Every other check on typing stays: never into a blocked agent, one try, and the result in the trail.
- Watches that ended before this change don't come back by themselves. Herdr TUI terminals work as today.

**Accepted risk:** a new conversation of the same kind of agent in that terminal inherits the tickets of the one before it, and can finish them. This was already so without a restart, because the process checked is the terminal's shell.

## 23. Answers that can't be sent (decided by the human 2026-12-24)

When **Send** isn't available for an answer, saving it wakes the agents watching the ticket, with the usual fixed notice and under the usual waking rules and limits. The page says who will be woken before the person saves. When Send is available, **Save only** still types nothing and wakes nobody. This changes "**Save only** records the answer and types nothing anywhere, so it wakes nobody" in docs/tracker-proposal.md only for answers that can't be sent.

Together with section 22, an agent that asked and is only away for now is woken too, once it is back.

**When a tapped Send fails** (decided by the human 2026-12-24): if the answer was **Not sent**, the agent that asked is woken like the other watchers, with the usual fixed notice, once it is idle or done. This replaces "an answer that wasn't sent is not followed by a wake to that terminal" in docs/tracker-proposal.md. Shepherdr still never sends the answer itself again. After **Couldn't confirm**, nothing more is typed to that terminal for this answer, as today, because the answer may already be there.

## 24. Moving a closed terminal's tickets (decided by the human 2026-12-24)

The person can move the unfinished tickets of a terminal that is really gone to a live terminal they pick. This covers questions it asked as well as tickets it created or is assigned. Shepherdr shows the tickets before anything changes. They keep their state, trail, files and dependencies, and the trail records the move. Only the person can do this, never an agent, and Shepherdr never picks or suggests a match by name. This is its own change, after sections 22 and 23. The approved design is docs/move-tickets-proposal.md.

## 25. Newest first on a ticket, and Markdown in the file preview (decided by the human 2026-12-25)

**Newest first.** After the person answers or comments, what agents link next is a new round. A ticket opens on the first picture of its newest round. The list's thumbnail shows that same picture. **Files** (video, audio, documents and other files) lists the newest round first, with each round in the order it was linked. The strip of pictures keeps its order.

**Markdown files.** The preview of a shared Markdown file can show it **Rendered** or **Raw**. This replaces "Markdown shows as plain text" (docs/shared-files-proposal.md, S5 and U8) and "shared Markdown files stay plain text" (section 18) for that preview only.

- The rules of section 18 apply unchanged: the same subset, no HTML, no images, nothing loaded from outside, and links only through **Open link?**.
- It opens **Rendered**. **Raw** shows the file's exact text, as before.
- How files are stored and served doesn't change. HTML and SVG are still never rendered.
