# Projects and new tickets proposal

Status: **accepted 2026-12-19 with every section 9 default.** The human asked for projects and person-created tickets, said "it's mostly a filter/grouping", and chose to QA the built feature instead of reviewing mocks ("no need to send more mocks. I'll qa when done"). The security defaults (7 to 11) are the conservative options and are shown to the human at QA, where any can be changed.

Base: `2db3a71` (tickets pages, unmerged). Date: 2026-12-19. It extends `docs/tracker-proposal.md`. There are no mocks: the human asked to check the built feature instead.

## 1. Summary

- A **project** is a name and a list of spaces. It filters tickets and does nothing else.
- A ticket remembers its space. It shows under every project that has that space, unless someone put it in one project.
- The person can create projects and tickets from the "⋮" menus and the Tickets page. Agents can create both too, within limits.
- Only the person links other spaces, renames or deletes projects, and moves tickets.
- A ticket the person creates is a **task**: a title, optional details, who it's for, and a project.

Nothing a project does can hide a ticket from the person. Home's **for you** count covers everything, and opening **Tickets** from Home's button or a notice shows everything.

## 2. What exists today

**Neither Herdr has projects.** I searched the source of Herdr TUI 0.9.5, Herdr Core 0.1.23 and the Herdr app 0.1.21. The closest thing is the TUI's worktree groups (`repo_key`, `internal/herdr/types.go:86`). They cover one repository and don't exist in Core, so they can't serve as projects. Section 3 does use them.

**A ticket's project is loose text.** An agent can type any `--project`, and the default is a copy of the space's name (`internal/tickets/agent.go:63`, `internal/tickets/text.go:193`). Two spaces with the same name mix, and renaming a space splits its tickets.

**A ticket doesn't record its space's ID.** The recorded terminal has only the space's name from that moment (`internal/shares/types.go:31`). Tickets made before this is fixed can never be filtered by space reliably.

### How stable a space's identity is

| | Herdr Core and the app | Herdr TUI |
| --- | --- | --- |
| ID | `sp` and 128 random bits, made by the app and kept in its layout document (`internal/herdr/core_project.go:67`) | A short counter: `w1`, `w2`, … |
| Rename | ID stays | ID stays |
| Herdr restart | *Tested:* the space ID, the document and Core's own ID survived a restart and a full stop | *Tested:* open workspaces keep their IDs |
| Closed, then a new one with the same name | A new ID | A new ID while the server keeps running |
| Can an old ID come back on another space? | No | **Yes.** *Tested on 0.9.5:* after closing `w3` and restarting the server, an unrelated new workspace got `w3` |

So a name is never enough, and for the TUI an ID alone isn't either.

## 3. The model

```
projects.json, in the tickets folder
  projects   ID, name, the spaces linked to it, who created it
  spaces     Shepherdr's own key, which Herdr, the Herdr ID, last known name, closed or not,
             and for a TUI worktree, the workspace it is grouped under

each ticket gains
  space      the key of its space, or none
  project    the ID of the project it was put in, or none
```

`spaces` holds only spaces that a ticket or a project refers to. It is how Shepherdr keeps a closed space's name. It isn't a second copy of Home.

### Which project a ticket is in

1. If it was put in a project that still exists, it is in that one only.
2. Otherwise it **follows its space**: it is in every project linked to that space.
3. Otherwise it is in **No project**.

Most tickets never need to be put anywhere. Linking a space brings in its existing tickets at once, and unlinking it or deleting the project changes no ticket.

### A ticket's space

- For a ticket an agent creates: the space its checked terminal is in. Terminals under **Other terminals** and callers from Outside Herdr have none.
- For a ticket the person creates: the space of the agent it is assigned to, otherwise the space whose menu was used, otherwise none.
- It never changes afterwards, even if the terminal moves or the ticket is reassigned.

### Linking rules

- A project can have any number of spaces from either Herdr, including none. A space can be in several projects.
- **A closed space stays linked**, marked **Closed**, so its tickets stay in the project until the person unlinks it.
- **A new space with the same name is not linked.** Names prove nothing, and an agent can choose them. The person links it.
- For Herdr Core, the ID alone decides.
- For the Herdr TUI, a workspace that Shepherdr has seen close stays closed for good, even if its ID returns. While Shepherdr stays connected, the ID alone says which workspace it is, also when its name changes. After Shepherdr starts or reconnects to Herdr, the ID must match, and so must either the name or the Herdr terminal ID of one of its panes. Otherwise it counts as closed. (The terminal IDs were added 2026-12-20: a workspace nobody named takes its folder's name, which changes by itself.)
- A Herdr that isn't running closes nothing.
- In the TUI, linking a workspace also covers the worktrees Home groups under it. Each new worktree is a new workspace, so otherwise the person would link every one.

### No space, or no project

| Case | What happens |
| --- | --- |
| Project created before any space exists | Only a name. Link spaces later, or put tickets in it by hand. |
| Project whose spaces all closed | Keeps its tickets. |
| Ticket whose space closed | Keeps its project. The **Closed spaces** filter also finds it. |
| Ticket from Outside Herdr, or created without a space | **No project**, until the person puts it in one. |

### Tasks

A task is the third ticket kind, already planned as "later". It has a title, details, a project and an assignee, and no options or answer. It starts **Open**, and its assignee starts and finishes it. The existing rules for comments, watching and assigning apply. The person can also mark it finished.

The person doesn't create decisions or reviews, because those are questions for the person. A note to an agent is a comment, or a task with details.

## 4. Who may do what

| Action | Person, in the browser | Agent in a checked terminal | Outside Herdr |
| --- | --- | --- | --- |
| See projects and filter by them | Yes | Yes | Yes |
| Create a project | Yes, with any spaces or none | Yes, linked to its own space only | No |
| Link or unlink a space | Yes | No | No |
| Rename or delete a project | Yes | No | No |
| Create a ticket | Yes | Yes | Yes, in **No project** |
| Choose a ticket's project | Any, at any time | Only when creating it, and only one of its space's projects | No |
| Assign a new ticket | Anyone in the live list, You, or nobody | Itself, the person, or nobody | The person or nobody |

**What an agent could mislead with:**

- **A project with a misleading name.** The name is one plain line of at most 40 characters, can't look the same as an existing one, and appears only after fixed words such as "Tickets in". The projects list says which terminal created it.
- **Pulling in other work.** It can't link another space. Its new project does show all tickets of its own space, but they also stay where they were.
- **Hiding its own ticket** by putting it in another of its space's projects. The unfiltered list, Home's count and notices still show it.
- **Too many projects.** An agent can't create one when its space is already in 5. There are at most 50 in all.
- **Too many tasks.** One terminal can have at most 20 unfinished tasks it created, like today's limit on questions.

A project never grants anything. It doesn't choose who is woken or where text is sent. The limit in the tickets proposal still applies: another program on the same account can edit the files, and with sign-in off it can also use the person's web requests.

## 5. What the person sees

No new page. The wording is **space**, or **workspace** when only the Herdr TUI is present.

### The "⋮" menus on Home

| Menu | Gains |
| --- | --- |
| A space's top-level menu | **New ticket**, **New project**, **Tickets for this space**, and **Tickets in _name_** for each of its projects |
| An agent's row inside a space | **New ticket**, for that agent |
| A space shown as one row | The space's items, with **New ticket** for that row's agent if it has one |

The new items come after today's and before **Close space**. **New project** opens with this space already ticked. A row without an agent doesn't get **New ticket**.

**"Top level" is read as the space's own menu.** The approved interface already uses "top-level menu" that way (`docs/ui-direction.md:75`), and Home has no page-wide "⋮". Creating something without a space happens on the Tickets page.

### Terminal

A Tickets button beside Shared files opens a short menu for the terminal's current space: **New ticket**, **Tickets for this space**, and **Tickets in _name_**. If the phone header has no room for a fifth control, **New ticket** and the filters stay on Home's menus, and the button opens **Tickets for this space** directly. The build checks this at 360 pixels wide.

It also has **Assigned to this agent**, or **Assigned to this terminal** when it has no agent. That opens All tickets, filtered to this exact terminal. A terminal started later in the same place is another one. (Asked by the human 2026-12-20.) Home's **⋮** menu for each terminal offers the same entry, with the same name and filter (asked by the human 2026-12-20). **Back** on a ticket, or on a ticket list, returns to the page the person came from (Terminal, Home, another list or ticket), with its place kept. Only a page opened directly, such as from a notification, an address or a reload, falls back to the ticket list, or to Home from a list (asked by the human 2026-12-20).

### Tickets

- One button above **For you** | **All tickets** names the filter: **All projects and spaces**, or for example **Lantern game**.
- It opens a list: **All projects and spaces**; each project; **No project**; each open space; **Closed spaces**. Each shows its **for you** count when it isn't zero. **Edit projects** is at the end.
- Then **Assigned to you**, **Assigned to _terminal name_** for each terminal with unfinished tickets (marked **Closed** when it has closed), and **Assigned to nobody**. One filter applies at a time (asked by the human 2026-12-20).
- The filter applies to both lists and to which ticket opens after an answer. When it has nothing for the person but others do, the page says so and offers **Show all**.
- The filter is part of the address, so Back works. It isn't remembered: opening Tickets from Home or a notice shows everything.
- Rows show the project names where the loose text is today, or the space's name when there is no project.
- **New ticket** is in the list's header.

### A ticket

- A **Project** row, like **Assigned to**, shows the names and why: "From its space, lantern", "Put here by you" or "Put here by lantern / art". **Change** opens a list with **Follow its space** (or **No project** when it has no space) and every project.
- Moving a ticket adds one line to its trail. It wakes and notifies nobody.
- The ticket's "⋮" menu gains **Tickets for this space** and **Tickets in _name_**.
- **Open terminal** is beside who asked, who it is assigned to and each watcher, while that exact terminal is there (asked by the human 2026-12-20).
- On a phone (up to 520 px wide), **Watchers** and **Trail** start collapsed with their counts; wider screens show them open (asked by the human 2026-12-20).

### Edit projects

One sheet lists the projects with their spaces, and **New project**. Choosing one opens the only editor:

- the name;
- every open space, and closed spaces that are linked or have tickets, with a tick beside the linked ones;
- **Save**, **Cancel** and **Delete project**.

Creating, renaming, linking and unlinking are all this one form. The delete confirmation says how many tickets it shows and that they all stay: "They follow their spaces again, or have no project."

### New ticket

A sheet with **Title**, **Details (optional)**, and two dropdowns:

| Opened from | **Assign to** | **Project** |
| --- | --- | --- |
| An agent's row, or its Terminal page | That agent | Its latest active project |
| A space's top-level menu | Nobody yet | Follow its space |
| The Tickets page | Nobody yet | The project in the filter, otherwise No project |

**Assign to** lists the live agents with their status, **You** and **Nobody yet**. Changing the agent updates the project default, unless the person already chose a project.

**Latest active project** means the project of the ticket that this exact terminal most recently created, changed, commented on, started, finished or was assigned. If that ticket is in several projects or none, or there is no such ticket, the default is **Follow its space**, and the form names the projects that means. A new terminal starts without history.

Creating a ticket closes the sheet and leaves the person where they were. **Ticket #N created**, with **Open**, shows for a few seconds and never takes the focus; after **Create and send** it also says whether the line was sent (asked by the human 2026-12-20).

### How a new ticket reaches the agent

- **At first it isn't typed anywhere.** The button is **Create ticket**. The form says the agent sees it when it checks. The agent watches the ticket, so `shepherdr ticket list --watching` shows it.
- **Once sending exists (work item C)**, the form shows **What will be sent**, with **Create and send** and **Create only**. The text is one fixed line, and only the number changes:

```
Shepherdr: ticket 17 is assigned to you. Read it with: shepherdr ticket show 17
```

- The title and details are never typed. `ticket show` marks them as written by the person.
- The tickets proposal's sending checks apply unchanged: the exact terminal process, a current agent, never when blocked, one try, and the result in the trail. The ticket is created first, so a failed send loses nothing.
- It is a tap, so it doesn't need **Wake watching agents**. An agent that gets this line isn't also woken for the assignment. **Create only** types nothing, even with waking on.

This widens one approved rule. Today a tap may type only into the terminal that asked. Here it types a fixed line into a terminal the person picked.

### Notifications

No project names in notices. Agents can now create projects, so a name may be an agent's words, and notices show on a locked phone. The existing text already names the space. Agents' tasks use the existing **Created** and **Assigned to you** choices.

## 6. What agents use

```
shepherdr ticket new --title T [--body TEXT] [--project P] [--for me|you]
shepherdr ticket ask … [--project P]       P must now be one of this space's projects
shepherdr ticket list [--project P] [--space]   --space is this terminal's own space
shepherdr ticket projects                  every project, and which include this space
shepherdr ticket new-project NAME          creates it and links this space
```

- `--project` takes an existing project's name. A wrong one is refused, with the names that would work. It no longer creates anything.
- `ask N --project` is refused. Only the person moves a ticket.
- Project names are shown in quotes, like other names an agent may have chosen.
- A creator can drop its own task until somebody else has started it.
- The agent note says to use the space's projects and not to create one for each piece of work.

## 7. Proposed document changes

| Document | Change |
| --- | --- |
| `docs/tracker-proposal.md` section 4 | Replace the loose `project` text with the `space` and `project` fields here. Tasks join the first version. "Waiting on" and Ready stay later. |
| Section 5 | The commands above. |
| Section 6 | Allow the fixed "assigned to you" line when the person taps **Create and send**. The reason against waking per project becomes: agents can create projects and choose between them, so one switch stays. |
| Section 7 | The project and space filter moves to the first version. The state filter is dropped, because **All tickets** already groups by state. **Assigned to** and Ready stay later. Project names stay out of notices because agents can create projects. |
| `docs/architecture-proposal.md:17` | "no stored grouping" conflicts. Add: "Projects group tickets only. Shepherdr stores them with tickets. They never change how Home groups spaces." |
| `docs/ui-direction.md` | Add **project** to the familiar words, the menu items in section 5, and the Terminal button. |
| `docs/north-star.md`, Tickets | "The person and agents can also create tasks and projects. A project is a name and a list of spaces that filters tickets. Only the person links other spaces." |
| `AGENTS.md:89` | "Tickets and the projects that filter them (`docs/tracker-proposal.md`, `docs/projects-proposal.md`) are the only planning feature". |

## 8. Left out

Because a project is only a filter: project pages, descriptions, colors, owners, states, order, archiving, project settings, projects inside projects, and filtering Home or Shared files by project.

Also left out:

- grouping the list under project headings, because a ticket in two projects would appear twice;
- putting a ticket in several projects by hand, or taking one out of all its space's projects;
- linking a new space automatically by name or folder;
- editing a ticket after creating it (comment instead), and attaching files from the form.

## 9. Decisions for the human

**Product and interface**

1. **How does a ticket get its project?** (a) It follows its space unless put in one. (b) Each ticket stores its own list. *Default: (a). With (b), linking a space would leave its existing tickets behind.*
2. **Where do New project and New ticket go?** (a) The space's top-level menu, the agent's row and the Tickets page. (b) Also a new page-wide "⋮" on Home. *Default: (a).*
3. **What does the person create?** *Default: a task only, as in section 3.*
4. **What is the latest active project?** *Default: section 5's rule, based on that exact terminal's last ticket.*
5. **Does linking a TUI workspace cover its worktrees?** *Default: yes.*
6. **Does a closed space stay linked?** *Default: yes, until the person unlinks it.*

**Security**

7. **[Security] What may agents do with projects?** (a) Create one linked to their own space, and use their space's projects for new tickets. (b) Only read them. (c) Also link other spaces. *Default: (a), with section 4's limits. It is the smallest choice that lets agents create projects.*
8. **[Security] May Outside Herdr callers choose or create projects?** *Default: no. Shepherdr can't tell which space they are in. The cost is that Codex in its usual mode always lands in No project, and the person moves those tickets.*
9. **[Security] May Create and send type into an agent the person picked?** *Default: yes, only the fixed line, only on that tap, with work item C's checks. The alternative is that a new ticket waits until the agent looks.*
10. **[Security] May project names appear in notices?** *Default: no.*
11. **[Security] Is a name match ever enough to link a space?** *Default: never.*

## 10. Technical choices for the orchestrator

- One `projects.json` in the tickets folder: owner-only and replaced atomically. The ticket loader already skips names that aren't numbers (`internal/tickets/store.go:125`).
- Save a new space's record before the ticket that uses it. If `projects.json` can't be read, leave it untouched, keep tickets working by space name, and refuse project changes.
- Put the space key on the ticket, not in the terminal record. Shared files store that record too, and released versions refuse unknown fields (`internal/shares/store.go:262`).
- Read the space ID, and the TUI parent workspace, in the same fresh read that checks the terminal (`internal/server/shared.go:388`, `:413`).
- Take open Core spaces from the snapshot's list, not from Home's rows. Home leaves out a space with no live terminal (`internal/herdr/core_project.go:254`).
- Use the published-Home signal that upload cleanup uses to see a space close (`internal/uploads/manager.go:398`).
- Project IDs are random and never reused. A ticket pointing to a deleted project follows its space again, so deleting rewrites no ticket.
- Send projects and spaces with the ticket list on the Home connection, and work out membership in one place on the server.
- Ticket files from unreleased builds hold the loose text. Read and ignore it, so tickets made while testing stay readable.
- The person's changes are listed, protected routes like the other ticket changes.

## 11. Risks

- Menus get longer. A space in four projects gets seven new items.
- Many closed worktrees make the editor's list long. Closed spaces go last, newest first.
- If Shepherdr is off while a TUI workspace closes, its ID is reused and the new workspace has the same name, Shepherdr takes it for the old one: it keeps the link and shows the old tickets. The person can untick it, but those tickets stay under that space.
- Restarting the Herdr TUI gives every pane a new terminal ID. A workspace nobody named takes its name from its folder, and Herdr TUI 0.9.5 sends no event when a shell changes folder, so Shepherdr can hold an old name even when the restart keeps the TUI's current one. Nothing is then left to recognize that workspace by, so its link shows **Closed** and the person ticks it again. Its earlier tickets stay in the project. Workspaces with a name of their own aren't affected.
- A task can sit unread until item C ships, because agents don't check on their own.
- The sent line hasn't been tried with a real agent.

## 12. Acceptance checks

With the production build, real Herdr Core, real Herdr TUI, a real phone and a real Claude Code agent:

1. Create a project with no space, link a space, and see its earlier tickets appear. Unlink it, and they leave. Delete the project, and every ticket remains.
2. Put one space in two projects. A new ticket shows in both. Move it to one, then back to **Follow its space**.
3. Restart Core, the TUI and Shepherdr in turn. Links stay.
4. Close a linked space and open one with the same name. The old one shows **Closed** and keeps its tickets. The new one isn't linked.
5. In the TUI, close the newest workspace, restart the server and create an unrelated one that gets the same ID. It has no project and no old tickets. Repeat with Shepherdr stopped throughout and a different name.
6. A ticket from a TUI worktree shows in its parent workspace's project, also after the worktree closes.
7. From an agent's row, **New ticket** has that agent and its latest active project. Change both. Repeat from a space's menu, the Tickets page and Terminal.
8. An agent creates a project and a task. It can't link another space, rename, delete, move a ticket, use another space's project or assign another agent. A caller from Outside Herdr can create a ticket but not choose a project.
9. Hostile project names with control codes, direction marks, HTML and quotes stay plain text in menus, lists and the command's output. None appears in a notice.
10. With a filter on, a new ticket elsewhere still raises Home's count, and opening Tickets from Home shows it.
11. Two devices edit the same project. The second is told it changed, and nothing is lost silently.
12. **With item C:** **Create and send** types exactly the fixed line into the picked agent once. Repeat with the agent blocked, exited to its shell, and closed: nothing is typed, the ticket exists, and the trail says why.

## 13. Work split

Two items, one worker at a time, each with an independent review and separate integration. Both start from the integrated result of item B.

- **F. Projects:** the space record, `projects.json`, links, the filter, the editor, moving a ticket, the menu and Terminal entries, `projects`, `new-project` and `--project`. Gate: checks 1 to 6 and 9 to 11, and the project part of 8.
- **G. New tickets:** tasks, `ticket new` and the form. Gate: check 7 and the rest of 8.

Item C then adds **Create and send** to the form, with check 12 in its security review.

**F should come before the release.** It changes what a ticket file stores, and tickets created by a released version would lack their space for good. G only adds a kind, so it could follow later, but the human asked for it now. Recommended order: B, F, G, release, C, D.
