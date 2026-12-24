# Moving a closed terminal's tickets: proposal

Status: **approved by the human 2026-12-24** (ticket #104), with every recommendation in section 13. Not built yet.

Base: `49d6b50`. It designs `docs/tickets-v2-proposal.md` section 24 and keeps what that section already decided: only the person moves, only from a terminal that is really gone, to a live terminal the person picks, with no suggestion by name, the tickets shown first, questions moving with tasks, and state, trail, files and dependencies kept. It comes from reading the code. Mocks are static pages built from the real Tickets page markup and `web/src/style.css`, with made-up names; they aren't in the repository. Shepherdr has no dark theme, so the dark shots use Chromium's automatic dark mode.

Mocks, at 390 and 1280 pixels wide (kept outside the repository): 01 where the person finds it, 02 the sheet, 03 an agent picked and one ticket left out, 04 and 04b the ticket and its trail after the move, 05 a refusal.

## 1. Summary

- A ticket that names a terminal Shepherdr knows is gone shows **Move its tickets** under that name.
- One sheet lists the running agents and that terminal's unfinished tickets. The person picks one agent, can untick tickets, and taps **Move 19 tickets to harbor / 02 World Art · codex (Tab 2)**.
- Each moved ticket puts the picked terminal in every role the gone one held, keeps everything else, and gains one trail line. The picked agent is woken once with the existing notice.

## 2. How Shepherdr knows a terminal is gone (question 1)

The server decides, from its own reads, never from the page or from ticket text. It sends the result with the ticket list and checks again on the tap.

| Terminal | Gone when | Can't tell, so no move |
| --- | --- | --- |
| Herdr app (Herdr Core) | Shepherdr's live Home of the same Herdr Core, by its Core ID, has no terminal with that terminal ID. Core never gives an ID back. This is the check that already ends watches (`ticketTerminalGone`), used here for every Core record, with or without an agent. | Core can't be reached, Home isn't live, or Core has another ID (its state was wiped, or it is another Core) |
| Herdr TUI | Its process ended (process ID and start time). The TUI reuses IDs and gives new ones on restart, so its tickets never follow a terminal (approved). | Never: the check is local |

When Shepherdr can't tell, the page shows nothing new and the tickets stay as they are. Today's actions still work on each ticket: change the assignee, drop, finish, answer and save. For a wiped Core, see H2.

## 3. Where the person finds it (question 2)

On a ticket, beneath the place that names the gone terminal: the **Assigned to** card, the **From** line, and the review line. The name's reason says "Closed in Herdr Core." (or "Closed in Herdr TUI."), then a hint, "20 of its tickets aren't finished. You can give them to an agent that is running now.", and the button **Move its tickets** (mock 01). It shows only on unfinished tickets, only while the server says the terminal is gone and it still has unfinished tickets. Home, the filter list and every other screen are unchanged.

## 4. The flow (question 3)

Three taps: **Move its tickets**, an agent, then the button. The sheet is the confirmation, as a ticket's answer box is for Send (mocks 02 and 03). It holds:

- One sentence naming the gone terminal and saying the tickets keep their state, files, links and trail.
- **Give them to**: every live agent terminal of both Herdrs in Home's order, with its agent kind and status. Nothing is chosen at first, and no row is marked or ordered by name. Terminals without an agent aren't listed. When two terminals have the same place and tab name, each shows its tab ("Tab 2", "Tab 3") even if their agent kinds differ; today that hint appears only when the agent kind matches too.
- **Tickets (20 of 20)**: each unfinished ticket where the gone terminal is the asker, the creator, the asker of a review, or the assignee, grouped as the list groups them, with state, number, title and its roles ("Asked you", "Created · Assigned"). All are ticked.
- A line saying who is woken, then **Move N tickets to NAME**, disabled until an agent is picked, and **Cancel**.

The whole sheet scrolls as one page on a phone. The ticket list doesn't scroll inside it, unlike in the mocks.

The person can leave tickets out. They stay with the gone terminal and keep the button, so its work can be split between the two "02 World Art" agents in two moves.

## 5. What moves (question 4)

| Role of the gone terminal | After the move |
| --- | --- |
| Created the task | The picked terminal is the creator: it can edit the task, drop it until someone else starts it, add waits, and free it if its assignee closes. |
| Asked a decision or review | The picked terminal is the asker: **Send** types the answer into it, and it can change, withdraw or ask again. |
| Asked for a task's review | The picked terminal is that review's asker, and the review stays **For you**. |
| Assignee | The picked terminal is the assignee and the state stays: Started stays Started, Paused stays Paused. (**Change** would make it Open.) |

- Only the roles it held move. If it only created a ticket that Production is assigned, Production stays the assignee.
- **Assigned by** and its time don't change: the move fixes who holds the ticket and doesn't decide who gave it. Who may reassign stays as it was. The card adds "Moved here by you at 09:21." (mock 04).
- **Watches.** The gone terminal's watches ended when it closed. The picked terminal watches every moved ticket, as an asker, creator or assignee does. One that already watches or is already assigned gets nothing twice.
- **Removed by the person.** If the person removed the picked terminal from a ticket's watchers, moving it there lifts that removal, as **Assign** already does. Once an agent is picked, that row says so (mock 03). See H4.
- **Who wrote it.** The trail keeps every author. The ticket's **From** line and the list rows name who wrote the title and details, which the list takes from the ticket's first trail line, so the new agent never appears as the writer of the old agent's words.
- The limits of 50 created tasks and 20 waiting questions bind agents, not this move. A terminal over a limit just can't add more until it is under.

## 6. Waking (question 5)

The picked agent is woken with the existing fixed notice, once for all moved tickets: "Shepherdr: automatic notice, tickets 14, 20 and 23 changed. Read them with: shepherdr ticket show 14 20 23". It follows the usual rules: **Wake watching agents**, the 10-second gathering, one notice a minute, idle or done, the assignee exception for Open and Started tickets, and never while blocked. A notice names at most 20 tickets, lowest first (already accepted), and `list --watching` shows the rest. It is the person's change, so it doesn't count toward the 10 wakes. Nobody else is woken. With waking off, nothing is typed and the sheet says the agent sees them when it checks. There is no tapped "Move and send".

## 7. Saved answers the gone agent never saw (question 6)

A moved question with a saved answer (**Save only**, **Not sent**, or answered after it closed) is in that one notice, and `ticket show` prints the answer. Shepherdr never types the saved answer again by itself. A question still **For you** is answered later as usual, and **Send** goes to the new asker. Finished questions don't move (section 24 covers unfinished tickets), so an answer that finished a question after its asker closed reaches nobody unless the person tells the new agent. See H3.

## 8. Between showing and tapping (question 7)

The tap sends the gone terminal, the picked terminal with the agent kind shown, the ticket numbers shown, and a key. The server reads the picked terminal fresh before its lock, as assigning does, then:

| Case | Result |
| --- | --- |
| The gone terminal can't be confirmed gone now (Core unreachable) | Nothing moves: "Shepherdr can't reach Herdr Core now, so nothing moved. Try again once it's running." It can't really come back: Core never reuses an ID, and an ended process doesn't return. |
| The picked terminal closed or has no agent | Nothing moves: "harbor / 02 World Art · codex isn't there now, so nothing moved. Pick another agent." Its row leaves the list (mock 05). |
| Another kind of agent is in the picked terminal now | Nothing moves: "A different agent is in harbor / 02 World Art now, so nothing moved." |
| A listed ticket finished, was dropped or deleted, or no longer names the gone terminal | That ticket is skipped and the result names it: "Moved 18 tickets. #14 and #15 had finished, so they didn't move." A ticket not shown is never moved. |
| Two taps, or two devices | The key makes a repeat do nothing, and the existing double-tap guard applies. The second device finds nothing left: "These tickets were already moved." |

Each ticket is its own file, so the move is whole per ticket, not across all of them. If Shepherdr stops halfway, the rest keep the button.

## 9. Trail and compatibility (question 8)

- **Page:** "You moved this from **harbor / 06 Engine · claude-code** to **harbor / 02 World Art · codex**". **`ticket show`:** `You moved the ticket from "harbor / 06 Engine · claude-code" to "harbor / 02 World Art · codex"`. Names stay bold or quoted, as elsewhere.
- **Data:** a trail entry `terminal_moved` with `whom` the picked terminal and a new field `was` the gone one. The roles change in place (`asked_by`, `review.by`, `assignee.who`). Tickets gain no other field.
- **Old pages:** a page from before the upgrade rejects an unknown trail kind or field. The page asks for `tickets=4` instead of `tickets=3`, so an old page gets no tickets rather than a broken one. The list gains `gone`, the handles of terminals Shepherdr knows are gone, and each ticket's `written_by`, from its first trail line.
- **v0.10.1 files:** a moved ticket has a field v0.10.1 doesn't know. After a downgrade it hides that ticket and leaves the file alone, and upgrading brings it back, the risk already accepted in v2 section 13. Other tickets, and files written by v0.10.1, read as today.

## 10. Security (question 9)

- **Only the person.** One browser route, `POST /api/tickets/move`, listed and protected like the other ticket changes: exact origin, session checked again on commit. There is no `shepherdr ticket` command or socket request for it, so no agent can name a gone terminal or a target.
- **No faked "gone".** Gone is Shepherdr's own Herdr read or process check, checked again on the tap. An agent with `hc` could close a sibling's terminal, and the person still decides, with the tickets in front of them.
- **What the picked agent gains:** for the moved tickets only, what any asker, creator or assignee has: answers after the person's tap, wakes, editing, dropping and adding waits on tasks it now created, and starting and finishing tickets it is assigned. Nothing for other tickets. It is recorded by its exact process, as **Assign** does.
- **Typed text and notices** stay fixed: no names or titles. Names are untrusted and shown in their own direction.
- **Unchanged limit:** with sign-in off, a local program can use the person's routes (tracker proposal section 3).
- **Risk:** a wrong pick sends future answers to that agent. The tab hint, the agent kind and the target named on the button guard against it. While that agent is there, its questions can't be moved again, though **Change** still reassigns each assigned ticket.

## 11. Acceptance checks and work split (question 10)

These use the production build, an isolated Herdr Core, its own Shepherdr, and stand-in agents in real terminals, including two "02 World Art" tabs with different agent kinds.

1. **Gone.** Close a terminal that is asker, creator, assignee and review asker across 20 tickets. The button appears on them, not before. Stop Core: it goes, and a tap is refused. Start Core: it is back. Start a Core with a fresh state: it never appears. End a TUI terminal's process: it appears.
2. **Move.** Pick the Codex "02 World Art" and untick one ticket. The moved ones keep state, files, waits, project and **Assigned by**, have the roles swapped and one trail line, and show the right **From**. The unticked one keeps the button.
3. **Send.** Answer a moved **For you** question: the exact text reaches only the picked terminal.
4. **Wake.** One fixed notice covers every moved ticket. With waking off, nothing is typed. While the agent is blocked, the notice waits.
5. **Races.** Each case in section 8, including a double tap and two devices.
6. **Agents.** No command moves tickets. With sign-in on, a request without a session is refused.
7. **Compatibility.** An old open page gets no tickets. v0.10.1 hides only moved tickets and keeps their files.
8. **Phone and names.** At 360 and 390 pixels wide the sheet works with 20 tickets and 15 agents. Hostile names stay bold or quoted, and none is typed. Browser tests use the memory-capped entry.
9. **Restart.** Stop Shepherdr during a move: every ticket opens whole, and the rest can still be moved.

**Work split:** one worker, starting from the integrated commit after the failed-Send change, because the server and the page are small and share the new names. It owns a new `internal/tickets/move.go`, a new `internal/server/ticket_move.go`, the `gone` list field, the `terminal_moved` case in `cli.go`, a new `web/src/move-sheet.ts`, small edits to `ticket-view.ts` (button, trail line, **From**), the `web/dist` rebuild, and `docs/tickets.md`. It needs a security-focused review. The integrator runs checks 1 to 7, which gate the result.

## 12. Left out on purpose

- Moving from a live terminal, or from one Shepherdr can't confirm is gone.
- Suggesting, ordering or preselecting a target by name, space or agent kind.
- Finished or dropped tickets, and watches alone.
- An undo, or splitting one ticket's roles between two agents.
- An agent command, a typed "Move and send", and notices to the person.
- Anything new on Home, a new filter, page or setting, and enforcing the task and question limits on a move.

## 13. Decided by the human 2026-12-24

The human approved the recommended choice, (a), for all five.

1. **H1 [Interface] Is the sheet enough confirmation?** (a) Yes: one sheet whose button names the count and the target with its tab. (b) Add a second "Move 19 tickets to …?" step. *Recommend (a).* It matches Send, and the list shown is already the check. (b) adds a tap for a move that can't easily be undone.
2. **H2 [Interface] A Herdr Core whose state was wiped.** (a) Never offer the move: Shepherdr can't tell a wiped Core from another one. (b) Offer it once the person confirms the old Core is gone for good. *Recommend (a) for now.* (b) means a new kind of confirmation, and the real case doesn't need it.
3. **H3 [Interface] Finished questions answered after their asker closed.** (a) Don't move them; the new agent finds them with `ticket list --all`. (b) List them in the sheet too, unticked. *Recommend (a),* because section 24 covers unfinished tickets. Choose (b) if those answers matter in the stealthproj case.
4. **H4 [Security] A terminal the person removed from a ticket.** (a) Moving it there lifts the removal, as **Assign** does, and the row says so. (b) The removal stays: that ticket isn't moved to it. *Recommend (a).* Picking it is the person's newer choice, and the row warns first.
5. **H5 [Interface] The From line after a move.** (a) It keeps naming who wrote the ticket. (b) It names the new holder. *Recommend (a).* The trail and the cards show who holds it now.

**Accepted risk** (decided by the human 2026-12-24): the tab shows only when two terminals have exactly the same place and tab name. A name with look-alike letters gets no tab hint, so the person could pick the wrong row. The tickets still go only to the row they tap.
