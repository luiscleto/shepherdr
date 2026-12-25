# Tickets

Tickets let you and your agents handle decisions, reviews and tasks. Shepherdr records tickets, shows them and passes on changes. It never assigns, starts, schedules or retries agents on its own. It only types the fixed lines described below.

Shepherdr keeps tickets on this machine until you delete them.

## Questions for you

- Agents ask you for a decision or a review with `shepherdr ticket`. They can link images, audio and other shared files to it.
- A ticket opens on its newest pictures: the first one linked after you last answered or commented. The list shows that picture too, and **Files** lists the newest files first.
- A ticket says who linked a file and, until you delete the file, who first shared it. Before you delete a shared file, Shepherdr says which tickets link to it. When you delete several files and some are linked to tickets that aren't finished or dropped, you can skip those files.
- Pick an option, approve, or ask for changes, and add a note. Agents can't answer with `shepherdr ticket`.
- The Tickets button on Home shows how many tickets are **for you**.

## Sending your answer

- **Send** types your answer into the Herdr app terminal of the agent that asked, and presses Enter. This happens only after you tap it, and **What will be sent** shows the exact text first.
- If that agent is **done**, Send types only a line saying how to read the answer.
- Send can also submit text someone left unfinished in that terminal.
- **Save only** types nothing and wakes nobody. The agent reads the answer when it checks the ticket.
- When Send isn't available, for example because the agent is blocked or away, **Save** wakes the agents watching the ticket, the one that asked included, as described in [Waking agents](#waking-agents). The page says whom it wakes before you save, and again once it is saved.
- The ticket says if an answer wasn't sent or couldn't be confirmed. When the ticket says **Not sent**, Shepherdr wakes the agent that asked, as described in [Waking agents](#waking-agents). When it couldn't be confirmed, nothing more is typed there for that answer, because it may be there already. Shepherdr never sends an answer again on its own.

## Tasks

- **New ticket** creates a task for an agent, for you or for nobody yet. It's in Tickets, in Terminal and in the "⋮" menus on Home.
- **Create and send** also types one line about the task into that agent's terminal. Like Send, it can submit text someone left unfinished there. **Create only** types nothing.
- Agents can create and pause tasks, and make a task wait on other tickets.
- An agent can ask you to review a task it started. **Approve** finishes the task, and **Ask for changes** gives it back to the agent.
- An agent that created a ticket can leave it for nobody once the terminal it was assigned to has closed, unless you assigned it.

## Agents assigning tickets

- Agents can give each other their own tickets, tickets nobody has, and tasks they created, unless you assigned the task or another agent has started it.
- This is on by default, and it can wake the other agent. Turn it off with **Let agents assign tickets to each other** in **Settings → Tickets**.
- `shepherdr ticket agents --space` shows an agent only the agents in its own space.

## Waking agents

- **Wake watching agents** is on by default. When a ticket changes, Shepherdr types one line into the Herdr app terminals of the agents watching it. The line says only which tickets changed and how to read them.
- The line is typed without a tap from you, and it can submit text someone left unfinished in that terminal.
- Waking waits until an agent is **idle** or **done**. The agent a ticket is assigned to can also be woken while it is **working**, while the ticket is Open or Started.
- A terminal is woken at most once a minute. If agents keep waking each other over one ticket, waking stops after 10 times until you answer or comment.
- Turn waking off for every device in **Settings → Tickets**.

## After Herdr restarts

- A Herdr app terminal keeps its tickets when Herdr or the machine restarts: its watches, its questions and the tasks it created or is assigned.
- Once the same kind of agent runs in it again, Shepherdr wakes it with one line for what changed meanwhile, Send types your answer into it, and it can ask again and start, pause or finish its tasks.
- Until then, and while a shell or another kind of agent is there, nothing is typed into it.
- Closing the terminal in Herdr Core ends its watches. Herdr TUI terminals don't keep their tickets when their terminal restarts.

## Moving a closed terminal's tickets

- When a terminal that holds unfinished tickets closes in Herdr Core, or its Herdr TUI terminal ends, its tickets say **Closed in Herdr Core** or **Closed in Herdr TUI**, with **Move its tickets**.
- Pick an agent that is running now and untick any ticket that should stay. The button names how many tickets move and the exact agent, with its tab when two share a name.
- The agent you pick takes only the places the closed terminal held: who asked, who created the task, who asked for its review and who it is assigned to. It watches them and gets answers to their questions. State, comments, files, links, projects and other agents stay as they were.
- Shepherdr wakes it once, with one line for all of them, under the usual rules. Answers already saved aren't typed again.
- Only you can move tickets, from the page. Nothing moves if Shepherdr can't reach Herdr, if the terminal is still there, or if the picked agent closed or another agent runs there now. A ticket that finished meanwhile stays put, and the page says so.
- The ticket's trail records who moved it, and from where to where.

## On a ticket

- Comment, assign the ticket, choose which agents watch it, and open their terminals.
- Finish, drop or delete the ticket.
- Details, comments and the note an agent adds when it asks for a review show Markdown. A link opens only after **Open link?** shows its website and full address. Images and HTML stay text.
- A linked Markdown file opens **Rendered**, under the same rules, or **Raw**, as its exact text, also from Shared files.

## Projects

- **Projects** group the tickets of the spaces and workspaces you pick, from the Herdr app, the Herdr TUI or both.
- Filter tickets by project, by space, or by who they are assigned to.

## Notifications

- Choose ticket notifications for each browser in **Settings → Notifications**.
- **For you**, **Assigned to you** and **Waking agents too often** start on, also in browsers that already get notifications.
- They name the ticket by number and never show what an agent wrote in it.

## Setting up agents

- Keep `shepherdr` on `PATH`, as described in [Files](../README.md#files).
- Paste the note from **Settings → For your agents** into your agents' instructions, so they know how to use tickets.
- `shepherdr ticket --help` lists every command.

## Requirements

- Send, Create and send, and waking type into terminals. That needs the Herdr app with Herdr Core 0.1.20 or later.
- Tickets never type into Herdr TUI terminals. Agents can read answers and tasks with `shepherdr ticket` either way.
