# Changelog

All notable changes to Shepherdr are recorded here. The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and the project uses [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

### Added

- Audio files in Shared files now play in your browser's own player: MP3, M4A, AAC, WAV, OGG, Opus and FLAC. If your browser can't play one, the page says so and you can download it.
- Tickets. An agent that needs you can open a ticket with `shepherdr ticket`, to ask for a decision or a review, and link shared files to it. Home shows how many are **for you**, and the new Tickets button opens them, with a switch to **All tickets**, grouped by state. A ticket has the question, its images, audio and text, and your answer: pick an option, approve, or ask for changes, with a note. The next ticket opens when you save. Only you can answer. The agent gets your answer when it waits for it or checks the ticket, or at once if you send it.
- **Send** on a ticket types your answer into the Herdr app terminal of the agent that asked, and presses Enter. **What will be sent** shows the exact text first. A character you couldn't see, such as one hidden in text you pasted, shows as a code. If it isn't all in view, the first tap on **Send** brings it there, or its start if it is longer than the screen, and the next one sends. **Save only** types nothing. An agent that is **done** gets one line that says how to read the answer. Shepherdr doesn't type into a terminal that is blocked or in error, has closed, or has no agent or a different one, nor into Herdr TUI terminals, nor with a Herdr Core older than 0.1.20, which can type a text late or together with what someone left unfinished; then your answer is only saved, and the page says why. It tries once, and stops after 15 seconds if someone is typing there, or at once if you delete the ticket. The ticket says whether it was **Sent**, **Not sent**, or that Shepherdr **couldn't confirm** it, such as when the agent ended just before.
- **Wake watching agents**, in **Settings → Tickets**, on by default and shared by every device. While it is on, Shepherdr types one line into the Herdr app terminal of each agent that watches a ticket when the ticket changes, once that agent is **idle** or **done**, or right away, even while it is **working**, if the ticket is assigned to it and **Open** or **Started**. The line only says which tickets changed and how to read them. Nobody is woken for their own change, and only for an answer that you send, a comment, a question asked again, a task edited, work started, paused, finished or dropped, a review asked for or taken back, a ticket assigned to them, or the last ticket theirs waits on being finished or dropped. It gathers changes for 10 seconds, wakes a terminal at most once a minute, and tries once. After 10 wakes on one ticket, not counting the ones for your own changes, it stops until you answer or comment, and a notification, **Waking agents too often**, tells you. Removing a watcher, assigning the ticket to someone else, deleting it or turning the setting off also stops a line that is waiting because someone is typing in that terminal. A ticket says who a comment or an answer wakes, who is still waiting to be woken, and who was or wasn't. It types without a tap from you, uses your agents' time, and can submit text that someone left unfinished in that terminal. Herdr TUI terminals are never woken, nor any with a Herdr Core older than 0.1.20.
- On a ticket you can also say who acts on it, add or remove agents that watch it, comment, see everything that happened to it, and finish, drop or delete it. Shepherdr keeps tickets on this machine until you delete them.
- Tasks, a third kind of ticket, for work to do rather than a question. **New ticket** creates one from a space's or an agent's "⋮" menu on Home, the Tickets button in Terminal, or the top of Tickets. It has a title, details if you like, who it is for (an agent, you, or nobody yet) and a project, already filled in from where you opened it. The agent it is for watches it, sees it when it checks its tickets, and starts and finishes it. **Create and send** also types one line about it into that agent's Herdr app terminal, and drops a line that is waiting because someone is typing there if you drop the ticket or it is no longer assigned to that agent; **Create only** types nothing. Agents can create tasks with `shepherdr ticket new`, for themselves, for you, for another agent or for anyone to take, at most 50 unfinished ones from each terminal.
- More for working through tasks together:
  - **Reviews.** An agent can ask you to review a task it started, with `shepherdr ticket ask N --review`. **Approve** finishes the task, and **Ask for changes** gives it back as **Started**. The answer goes only to the agent that asked for the review, also when someone else created the task.
  - **Paused**, a new state for a task its agent keeps but isn't working on now. Its changes wait until that agent is **idle** or **done**. A **Paused** notification is there too, off at first.
  - **Waiting on.** A task can wait on other tickets. **Waiting on** and **Unblocks** on a ticket open them, and the lists show both. Nothing is locked. When the last ticket it waits on is finished or dropped, the agent it is assigned to is woken.
  - **Agents can assign tickets to each other**, by a terminal's ID from `shepherdr ticket agents`: a ticket nobody has, their own, or a task they created, unless you assigned it or the other agent has started it. The other agent is then woken with the same one line once it is **idle** or **done**. This is on by default. **Let agents assign tickets to each other**, in **Settings → Tickets**, turns it off for every device. `shepherdr ticket agents` shows a terminal's own Herdr name when it has one, and `--space` lists only the agents in the same space. Once the terminal a ticket is assigned to has closed, the agent that created the ticket can leave it for nobody again, even if it was started, unless you assigned it.
  - **Editing.** **Edit** in the "⋮" menu changes the title and details of a task you created. Agents can edit the ones they created.
  - **Shorter lists.** In **All tickets**, **Finished** and **Dropped** start closed with their counts. `shepherdr ticket list` leaves them out unless you add `--all`, also with `--json`, and can filter by state, assignee, kind and `--ready`.
  - **Linking.** Agents can link a file that is already shared to a ticket by its ID, without another copy. A ticket says who linked each file and who first shared it.
- Projects, to filter tickets. A project is a name and a list of spaces, from the Herdr app, the Herdr TUI or both, and it shows the tickets of those spaces together. The button above the ticket lists picks a project or a space, and **Edit projects** there creates, renames and deletes projects and picks their spaces. A space that closes stays in its projects, marked **Closed**, until you take it out. If you never named a workspace and its folder has changed, restarting the Herdr TUI can show it as **Closed**; tick it again to add it back. You can also put a ticket in one project yourself. A project can't have the name of one of Shepherdr's own choices, such as **No project**. Deleting a project keeps its tickets. Home still counts every ticket that is **for you**, whatever the filter.
- A space's "⋮" menu on Home also has **New project**, **Tickets for this space** and **Tickets in** each of its projects. Terminal has a Tickets button with the same tickets.
- See who tickets are assigned to. Terminal's Tickets button and each terminal's "⋮" menu on Home have **Assigned to this agent**, and the button above the ticket lists also picks the tickets assigned to you, to each terminal with unfinished ones, or to nobody.
- On a ticket, **Open terminal** beside the agent that asked, the one it is assigned to and each watcher, while that terminal is there.
- On a phone, a ticket's **Watchers** and **Trail** start closed, each with its count, so the comment box is close. Tap a heading to open or close it. **Watchers** opens by itself when a ticket stopped waking agents, to say why. While you write a comment it stays closed, so the box doesn't move, and the reason shows below the box.
- Creating a ticket leaves you where you were, in Terminal, on Home or in Tickets. A short notice says **Ticket #N created**, with **Open** to go to it and a button to dismiss it. After **Create and send**, it also says whether the agent was told.
- **Back** on a ticket, or on a ticket list, returns to the page you came from, such as Terminal, Home or another list, where you left it. A ticket opened directly, such as from a notification, goes to the list instead, and a list to Home.
- Agents can see projects with `shepherdr ticket projects`, filter with `shepherdr ticket list --project` and `--space`, and put a new ticket in one of their own space's projects. `shepherdr ticket new-project` creates one with only their own space in it. Only you can add other spaces, rename or delete a project, or move a ticket.
- Notifications for tickets, chosen separately in each browser under **Settings → Notifications**. **For you**, **Assigned to you** and **Waking agents too often** start on, also in browsers that already get notifications. The others start off. They say which ticket, and never what an agent wrote in it.
- Deleting a shared file that tickets link to says which tickets.
- The note in **Settings → For your agents** now covers tickets, projects, running in a sandbox, and answers and notices typed into a terminal, so paste it into your agents' instructions again.

### Changed

- In **Settings**, **Screen reader support in the full terminal** is now in a **Terminal** section, closed at first like the others.
- On a phone, the buttons at the top of Terminal are now behind one "⋮" button, so the title has room. It opens them in a strip below it, and has a dot while Shared files has something new from that terminal. Wider screens keep the buttons side by side.

### Fixed

- While **Settings** or another sheet is open over a terminal, what you type stays out of the terminal. On a computer, going back to a terminal with Settings still open sent your typing to the program running there.
- Tapping twice on a button that closes **Settings**, **Send keys** or another sheet over a terminal no longer presses the key under it. Nor does tapping a terminal twice on Home.
- Holding Escape or Enter to close **Open link?**, or Enter to open a terminal from Home, no longer sends that key to the terminal.
- In Terminal, a tap just as an agent's row of shortcuts, 📎 or another button comes or goes no longer presses the button that moved into its place, such as **Release** or **Message**, or clicks in the terminal. Nor does tapping the × of **Shared from here** twice, or, on a phone, tapping a button behind "⋮" twice: the second tap on **Tickets** opened **New ticket**, and on **Settings** it closed Settings again.
- On a phone, tapping "⋮" twice beside a terminal in a list of several no longer presses an action in the menu that opens, such as **Close terminal**.

## [0.9.0] - 2026-12-19

### Added

- While Claude Code, Codex, Gemini, Antigravity, Grok, oh-my-pi or OpenCode runs in the open terminal, a second row under the shortcuts has that agent's own keys and slash commands. Keys are sent at once. A command is filled into Message, or typed at the cursor in the full terminal, for you to send. Send keys and Edit shortcuts can pin to that row and change it. Your existing shortcuts stay as they are.

### Fixed

- In a Herdr app terminal, typing and then pressing Enter or another key no longer says "Could not confirm the key" for a key that did arrive. Herdr waits about 3 seconds after the last typing before it presses a key, and Shepherdr now waits long enough to hear back. The message can still appear if someone keeps typing in the same terminal in another window at the same time.

### Security

- Shepherdr's dependencies are updated to their latest versions. That includes fixes for advisories in golang.org/x/net and golang.org/x/crypto, in code Shepherdr doesn't use.
- The passkey library is updated too. Your existing passkeys keep working, and passkeys that send extra information Shepherdr didn't ask for still sign in.

## [0.8.6] - 2026-12-18

### Changed

- Shared files opens faster on a slow connection: the list shows small previews of PNG, JPEG, GIF and WebP images instead of the full images. A GIF shows its first frame there. Opening an image still shows the original, and a GIF still plays.
- Files in Shared files stay in your browser once they've loaded, so they open quickly next time. Deleting a file also removes the copy kept by the browser you delete it from. Other devices keep theirs, signing out or removing a device doesn't remove any, and files you downloaded stay where you saved them.

### Security

- Shepherdr is built with Go 1.27.5, which fixes problems in Go's web and JSON code, including some that could make it use too much CPU or memory.

### Compatibility

- Support the Herdr app 0.1.21.

## [0.8.5] - 2026-12-06

### Changed

- In Herdr app spaces, a tab nobody named now shows the name the Herdr app gives it, after the program or agent running in it, instead of its number.

### Compatibility

- Support Herdr Core 0.1.23 and the Herdr app 0.1.20.

## [0.8.4] - 2026-11-24

### Changed

- On a phone or tablet, emoji, suggestions and dictation from your keyboard now reach the program in the full terminal. If you use a screen reader there, turn on **Screen reader support in the full terminal** in Settings.

### Security

- Shepherdr uses a newer version of its WebSocket library, which fixes a weakness flagged in it.

### Compatibility

- Support Herdr Core 0.1.22 and the Herdr app 0.1.18.

## [0.8.3] - 2026-11-22

### Fixed

- Opening a shared PDF on a phone no longer signs you out of Shepherdr.
- You now download a shared PDF to open it in your phone's or computer's PDF viewer, instead of opening a new tab that could say "Sign in again." on a phone.

## [0.8.2] - 2026-11-17

### Changed

- **Reader** shows "This program keeps its own history. Scroll it in Terminal." as soon as it opens on a Herdr app terminal running a full-screen program, such as Codex, vim or less, so you don't have to scroll through older shell output first. If the program starts while you're reading, it replaces "More history may be available in Terminal." when you scroll to the top.

### Fixed

- In the full terminal for a Herdr app terminal, a full-screen program such as Codex, or less run with --mouse, now scrolls its own history when you scroll or swipe while you control the terminal. Other scrolling still stays in the page and never sends keys to the program.
- In the full terminal for a Herdr app terminal, when the terminal gets smaller again after the Herdr app window made it taller, the page keeps the terminal in view instead of leaving you scrolled into empty space below it.

### Compatibility

- Support the Herdr app 0.1.16.

## [0.8.1] - 2026-11-14

### Fixed

- **Reader** starts a full-screen program, such as vim or less, on its own line instead of joining its first line to the last line of the screen underneath.

### Security

- Shepherdr is built with Go 1.27.4, which fixes a crash in Go's web server that a crafted request could trigger.

### Compatibility

- Support Herdr Core 0.1.21.

## [0.8.0] - 2026-11-11

### Added

- **New tab** in each Herdr app space's menu adds a tab at the end of the space and opens its terminal. With the Herdr app window open, the window shows the new tab's space. It works while the Herdr app is closed too; the app adds the tab when it next opens, and its place among the space's tabs may change then.
- **Rename tab** in the menu of each tab of a Herdr app space that lists its tabs, while the Herdr app window is open. Leave the name blank to call the tab by its number again.

### Fixed

- **Shared files** keeps naming the agent that shared a file, as in "delta · claude", after that agent exits and its terminal stays open.

### Compatibility

- Support Herdr Core 0.1.20 and the Herdr app 0.1.15.

## [0.7.2] - 2026-11-08

### Compatibility

- Support Herdr Core 0.1.19 and the Herdr app 0.1.14.

## [0.7.1] - 2026-11-06

### Removed

- The developer-only terminal lab and its `-terminal-lab` flag.

### Fixed

- The full terminal for a Herdr app terminal now scrolls back through up to 2,000 lines of earlier output, with the wheel or a swipe, on phones and computers. Scrolling never sends keys to the program.
- A file send stopped because its workspace closed or Shepherdr shut down can no longer close the browser's connection afterwards.

## [0.7.0] - 2026-11-04

### Added

- Agents can share files with you: `shepherdr share FILE...` copies them to Shepherdr, and **Shared files**, from Home or a terminal, lists them to preview, download or delete, with a number for files nobody has looked at yet. Agents need `shepherdr` on their `PATH`.
- An optional **File shared** notification, off by default, opens the files that terminal shared.
- `shepherdr --skill` and **Settings → For your agents** give a short note to paste into your agents' instructions so they know about `shepherdr share`.
- `-share-dir` sets where shared files are kept until deleted, `-share-limit` (1 GiB) caps one shared file, `-share-total` (10 GiB) caps them all, and `-share-socket` names the socket `shepherdr share` uses.

### Compatibility

- Support Herdr Core 0.1.18 and the Herdr app 0.1.13.

## [0.6.1] - 2026-11-03

### Added

- In Herdr Core, an agent that finished shows **done** until you look at it, in the Herdr app or on a Shepherdr terminal page you have open, then **idle**, as it does in the app. Looking at an agent doesn't change when you're notified.
- In Herdr Core, pins are shared with the Herdr app: a pinned agent's row shows a pin, its menu offers **Pin** or **Unpin**, and **N pinned** opens a **Pinned** view with only those agents.
- Release archives and the checksum file carry signed build provenance. `gh attestation verify` with `--signer-workflow luiscleto/shepherdr/.github/workflows/release.yml` confirms that Shepherdr's release workflow built them.

### Changed

- An agent's notification leads with the name you gave its tab or terminal, such as "Review PR17 CI is done", and its text is the space or workspace name alone. Without a given name it still says "Agent is done".
- Sent files stream straight to disk as they arrive. A send can carry up to 1 GiB by default, enough for a video.

### Fixed

- The full terminal gives characters the same widths as Herdr Core 0.1.17 and the Herdr TUI, so emoji such as ✍️, ❤️, 👍, 🇵🇹 and 👩‍💻 take two columns and no longer cover the next character or push a full-screen program's layout a column off.

### Security

- Release builds use Go 1.27.3, which fixes security issues in Go's HTTP, TLS and certificate handling.
- With sign-in off, Shepherdr accepts only loopback and the one private address you name with `-no-sign-in-origin`, so a website can no longer reach it through DNS rebinding. Add that flag if you open Shepherdr from another device with sign-in off.
- Someone who can reach Shepherdr can no longer block sign-in, passkey checks or trusting a new device by starting many sign-ins.
- Browsers are told to keep Shepherdr's window apart from pages it opens, and to turn off features such as location and USB that Shepherdr never uses.
- Several large file sends at once can no longer exhaust Shepherdr's memory.
- Sent files are saved without characters a shell could act on, such as `$`, `;`, `|`, `&`, `<`, `>`, parentheses, quotes and `!`, so their pasted paths stay harmless if a shell reads them.
- A client that sends a request slowly is cut off instead of holding a connection open: after 30 seconds (`-request-body-time`), or for a file send once it falls below 8 KiB a second after its first 30 seconds (`-upload-min-rate`).
- A reply from the Herdr TUI, Herdr Core or the Herdr app larger than 64 MiB (`-herdr-reply-limit`) is refused with a clear error instead of growing Shepherdr's memory without limit.
- Notifications drop control and text-direction characters from workspace names and trusted sign-in labels, so a name can't disguise or break the notification text.
- Shepherdr refuses notification state that is a link, has another owner or extra hard links, or isn't private, instead of repairing it. Notifications stay off until it's fixed; a normal install is unaffected.

### Compatibility

- Support Herdr Core 0.1.17 and the Herdr app 0.1.12.
- Building from source needs Node.js 26 or later.

## [0.5.2] - 2026-11-02

### Changed

- In Herdr Core, a space with several tabs lists them as rows under the space, which opens and closes like a worktree group, instead of one row with a picker of all its terminals. A tab with one terminal opens it from its row; a split tab opens the picker for its own terminals.

## [0.5.1] - 2026-11-01

### Added

- Shepherdr also follows herdr-core, the runtime behind the Herdr desktop app, whenever it runs. When the Herdr TUI and Herdr Core are both running, a switch on Home picks which one to show, and each browser remembers its choice. For Herdr Core, Home lists the app's spaces and tabs with the app's names, and terminals that no space holds appear once under **Other terminals**. Home keeps working while the app window is closed.
- Notifications come from both the Herdr TUI and Herdr Core, whatever Home shows, and an agent's notification opens that Herdr's terminal.
- **New space** suggests the repository folders open in Herdr TUI and Herdr Core, whichever one Home shows.
- With the Herdr app, an agent's **error** status shows on Home, **N error** opens an **Error** view, and a new **error** notification choice starts on.
- Herdr Core terminals open from Home, with Reader, the full terminal, **Message**, **Send keys** and files. They open in control, so you can type at once, and take your screen's size. While you control a terminal and the page is in view, Shepherdr takes your screen's size back when the app window takes it, such as when the app window is focused or a program in it replies. If the app window takes the size again before you next use the page, it keeps it until then. **Release** goes back to observing and gives the size to the app window, as leaving the terminal does; out of view, the app window can take the size when it's next used. **Control** takes control again.
- With the Herdr app, **Close terminal** and **Close space** work from Home, whether or not the app window is open. The confirmation counts the agents that may be interrupted, including any reporting **error**, and the terminals a closing terminal started that will close with it. Closing a space's last terminal closes the space. Terminals under **Other terminals** can be closed one at a time.
- While the Herdr app window is open, **New space**, **New terminal** and **Rename space** work from Home too. The app window shows the new space, and moves to a new terminal when its tab is showing. If the window is closed, Shepherdr says so and sends nothing. If it closes or stops answering after the action is sent, Shepherdr says the result is unknown.
- While the Herdr app window is closed, **New space** and **New terminal** still work, with a warning: Shepherdr starts them in Herdr Core, and the app adds them when it next opens. Home shows them at once where the app will put them. New space has no label then, and the app names the space after its folder; New terminal starts in the terminal's current folder and opens, and the app adds it at the end of the tab. **Rename space** still needs the window open.
- `-herdr-core-socket` names herdr-core's socket when it isn't at `$XDG_RUNTIME_DIR/herdr-core/default.sock`. Without either, Shepherdr follows only the Herdr TUI. With another socket, the Herdr app actions are off.

### Changed

- `herdr` on `PATH` is needed only to open Herdr TUI terminals; Shepherdr starts without it.
- The masthead names the Herdr it shows: **Herdr TUI 0.9.5** or **Herdr Core 0.1.16**.

### Fixed

- Leaving a terminal page for another page no longer keeps control of the terminal, or its size, while the browser holds the page for **Back**. Going back opens the terminal again as usual. As with any other leave, unsent text and files in **Message** are not kept.
- **Delete checkout** no longer says "and 0 agents" when a checkout has no agents.
- When nothing is open, **No terminals** now shows below the filter, where the list goes.

### Compatibility

- Support herdr-core 0.1.15–0.1.16 with the Herdr app 0.1.10–0.1.11. Newer versions run best effort with a warning. For Herdr Core there is no **Take over**, and **Send keys** offers only keys it can send. **New space**, **New terminal** and **Rename space** need `herdr-app` on `PATH`, and **Rename space** needs the app window open; there are no worktree actions and no terminal rename.
- Herdr TUI support is unchanged: 0.9.0–0.9.5, with 0.9.0 the minimum.

## [0.4.3] - 2026-10-16

### Changed

- Links in the full terminal ask before opening. The sheet shows the full address, and **Open** uses a new tab. Only web addresses open.
- **Send keys** no longer offers Hyper, which recent Herdr versions do not send. Saved shortcuts that use Hyper are removed.
- **Send keys** explains that Super / Command reaches only apps that turn on enhanced keyboard input.

### Compatibility

- Support Herdr 0.9.0–0.9.5, keeping the 0.9.0 minimum. Newer or unknown versions still run best effort with a warning.
- Keep Split, Rename, and Close available on every supported Herdr version.

## [0.4.2] - 2026-09-17

### Compatibility

- Support Herdr 0.9.0–0.9.1, retaining the 0.9.0 minimum. Newer or unknown versions still run best effort with a warning.
- Keep Split, Rename, and Close available on both validated Herdr versions.

## [0.4.1] - 2026-09-16

### Added

- **Send keys** for common keys, F1–F12, and character/modifier combinations. Save and reorder your own shortcuts in this browser.
- Reader offers a dismissible **Open Terminal** hint when no more history is available. This helps with Grok and other agents that require scrolling inside the terminal app to reach older output.

### Changed

- Remember your last Reader or Terminal view in this browser.
- Update the default bar with Esc, Enter, Up, Down, Backspace, and Ctrl+C. Saved shortcuts stay unchanged.
- **Send keys** closes after a successful send and leaves message drafts and attachments untouched.

### Compatibility

- Requires Herdr 0.9.0 or later (0.9.0 validated).

## [0.3.1] - 2026-09-13

### Changed

- Bundle IBM Plex Mono regular and bold for consistent text, tables, and separators in Reader and the full terminal.

### Fixed

- Wait for fonts to load before measuring the terminal for the first time.

## [0.3.0] - 2026-09-13

### Added

- Switch from Reader to a full terminal on your phone for direct typing, then return without losing your reading place, message draft, or selected files.
- Insert file paths at the full terminal's cursor from a compact files-only panel, without pressing Enter. Reader's **Send** still submits messages and files together.

### Changed

- Reader and the full terminal retain the same control and use the terminal's actual available size, without taking control from someone else automatically.
- Smaller side gutters leave more room for terminal output. Terminal and phone icons beside Settings switch views.

### Fixed

- Explicit paste preserves multiline text and inserts it once without adding Enter.

### Compatibility

- **Breaking:** Herdr 0.9.0 is now the minimum. Update Herdr before upgrading Shepherdr. Herdr 0.9.0 is validated; newer or unknown versions run best effort with a warning.

## [0.2.2] - 2026-09-09

### Fixed

- Use Herdr's default socket path on macOS instead of Application Support.

## [0.2.1] - 2026-09-08

### Compatibility

- Support Herdr 0.9.0 while retaining support for 0.8.0–0.8.2.

### Fixed

- Fix closing a workspace group on Herdr 0.9.0 after confirmation.

## [0.2.0] - 2026-09-02

### Added

- Split, rename, or close terminals from Home. When a workspace has several terminals, a terminal picker lists every one.
- On a phone, terminal actions stay on screen even when a workspace has many terminals.

### Changed

- Routine terminal connection and notification details now appear in the log only when debug logging is enabled.

### Fixed

- Recovered Home after returning from the background so it no longer reconnects repeatedly.
- Restored wheel and trackpad scrolling in the desktop terminal.
- Improved terminal line layout on phones so output fits the screen, without taking over a terminal someone else is using.

## [0.1.1]

### Fixed

- Corrected release validation portability for macOS and Linux ARM64 candidates.
- Corrected draft-release lookup so API failures cannot be mistaken for a missing draft.

## [0.1.0]

### Added

- See Herdr workspaces, worktrees, terminals, agents, and attention from a phone.
- Read terminals, send input, and send local file paths to recognized agents.
- Create and close workspaces, create worktrees, and delete clean linked checkouts.
- Protect access with passkeys or deliberately run with sign-in off, manage trusted sign-ins, and choose notifications for each browser.
- Downloadable builds for supported Linux and macOS computers; the release page lists the available systems.

### Security

- Shepherdr listens on loopback and is intended only for a trusted private network; passkeys add protection but do not make public exposure supported.
- Shepherdr, Herdr, and Herdr agents must run as the same operating-system account so the owner-only local socket and staged files remain usable.

### Compatibility

- Works with Herdr 0.8.0 through 0.8.2. Older versions do not start; newer versions start with a warning that they have not been tested.
- macOS downloads are unsigned and not notarized, so macOS may show a system warning before the first run.

[Unreleased]: https://github.com/luiscleto/shepherdr/compare/v0.9.0...HEAD
[0.9.0]: https://github.com/luiscleto/shepherdr/compare/v0.8.6...v0.9.0
[0.8.6]: https://github.com/luiscleto/shepherdr/compare/v0.8.5...v0.8.6
[0.8.5]: https://github.com/luiscleto/shepherdr/compare/v0.8.4...v0.8.5
[0.8.4]: https://github.com/luiscleto/shepherdr/compare/v0.8.3...v0.8.4
[0.8.3]: https://github.com/luiscleto/shepherdr/compare/v0.8.2...v0.8.3
[0.8.2]: https://github.com/luiscleto/shepherdr/compare/v0.8.1...v0.8.2
[0.8.1]: https://github.com/luiscleto/shepherdr/compare/v0.8.0...v0.8.1
[0.8.0]: https://github.com/luiscleto/shepherdr/compare/v0.7.2...v0.8.0
[0.7.2]: https://github.com/luiscleto/shepherdr/compare/v0.7.1...v0.7.2
[0.7.1]: https://github.com/luiscleto/shepherdr/compare/v0.7.0...v0.7.1
[0.7.0]: https://github.com/luiscleto/shepherdr/compare/v0.6.1...v0.7.0
[0.6.1]: https://github.com/luiscleto/shepherdr/compare/v0.5.2...v0.6.1
[0.5.2]: https://github.com/luiscleto/shepherdr/compare/v0.5.1...v0.5.2
[0.5.1]: https://github.com/luiscleto/shepherdr/compare/v0.4.3...v0.5.1
[0.4.3]: https://github.com/luiscleto/shepherdr/compare/v0.4.2...v0.4.3
[0.4.2]: https://github.com/luiscleto/shepherdr/compare/v0.4.1...v0.4.2
[0.4.1]: https://github.com/luiscleto/shepherdr/compare/v0.3.1...v0.4.1
[0.3.1]: https://github.com/luiscleto/shepherdr/compare/v0.3.0...v0.3.1
[0.3.0]: https://github.com/luiscleto/shepherdr/compare/v0.2.2...v0.3.0
[0.2.2]: https://github.com/luiscleto/shepherdr/compare/v0.2.1...v0.2.2
[0.2.1]: https://github.com/luiscleto/shepherdr/compare/v0.2.0...v0.2.1
[0.2.0]: https://github.com/luiscleto/shepherdr/compare/v0.1.1...v0.2.0
[0.1.1]: https://github.com/luiscleto/shepherdr/compare/v0.1.0...v0.1.1
[0.1.0]: https://github.com/luiscleto/shepherdr/releases/tag/v0.1.0
