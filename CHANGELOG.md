# Changelog

All notable changes to Shepherdr are recorded here. The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and the project uses [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

### Changed

- Each agent's own row of shortcuts now starts with a key for a new line: **Ctrl + J**, or **Alt + Enter** for oh-my-pi. A row you edited stays as it is; **Restore defaults** in **Edit shortcuts** brings the new key.
- **Tab** is one of the default shortcuts below a terminal, right after **Enter**. If you changed that row, it stays as it is: add the key in **Keys** with **Edit shortcuts**.
- The buttons **Message** and **Send keys** are now called **Msg** and **Keys**, so more shortcuts fit on a phone.
- The full terminal is now drawn by [bloodterm](https://www.npmjs.com/package/bloodterm) instead of xterm.js. In the Herdr app's terminals it keeps 50,000 lines instead of 10,000. Letters stand a little closer, so more fits in a row. A long conversation shows sooner. After an update, the first visit loads more, and later ones less.
- On a phone, holding a finger on the terminal's text selects a word, and two fingers change the text size. Tapping a link shows its address with **Open** and **Copy** beside it. Addresses written as plain text are links too. After a quick swipe, a full-screen program that takes the mouse scrolls on for a moment, as pages do; a finger or a key stops it.
- On a phone, the keyboard button below the full terminal decides what a touch does: open the keyboard, or only click as a mouse would.
- The full terminal shows pictures that programs draw, and **Latest ↓** when you have scrolled up. The magnifying glass at the top searches its text, as do **Ctrl+Shift+F** and, on a Mac, **Cmd+F**.
- **Settings** no longer has **Screen reader support in the full terminal**. Emoji and a phone keyboard's suggestions arrive without it. The text for screen readers is always there too, but we haven't tried it with one yet.

### Fixed

- When Herdr has lost the Herdr app's layout or has an empty one, files you sent to agents are no longer deleted, spaces in tickets and projects are no longer marked **Closed**, and no notification says that a space closed. All of that waits until a layout shows that the space closed.
- A first start with an address sign-in can't use, such as `https://myhost`, now says so and saves nothing. If an earlier version saved one, start with a good `-public-origin` to replace it.
- Trusting a device now refuses a passkey that anyone could sign in with, or that could never sign in. No normal device makes one. If such a passkey was trusted before, it can't sign in any more, and you can revoke it in **Devices**.
- On a desktop, **Shift+Tab** in the full terminal keeps the focus there, so the keys you press next reach the program too.
- Signing in again in one tab is no longer undone by a late request from another tab.
- When a sign-out can't be saved, for example because the disk is full, you stay signed in and **Sign out** works again as soon as it can be saved. The same goes for the passkey check before you revoke a device or trust another one.
- When the passkey check before you revoke a device or trust another one fails, for example with an old passkey, you stay signed in and can try again. It used to show the sign-in screen, although you were still signed in.
- After the passkey check before you revoke a device or trust another one, Shepherdr's other tabs in that browser stay signed in. They could show the sign-in screen until you reloaded them.
- On a phone, buttons in a terminal and in its **Keys** sheet work at the first tap while the keyboard is open.
- **Send** on a ticket is no longer refused again and again with "What will be sent has changed; look at it again" while the ticket still shows the old text.
- If the list of shared files, `shared.json`, is lost or lists nothing, the next start no longer deletes the files. A warning in the log says where they are and how to show them again.
- A shared file that can't be opened when Shepherdr starts, for example because its permissions changed, is no longer deleted. It stays in the list, a warning in the log says why, and it opens again as soon as it can be read.
- With sign-in on, a browser that has lost its connection or reads slowly no longer holds up everybody else, and signing it out or revoking its device no longer waits for it.
- In Firefox, tickets, projects, deleting shared files, and creating, renaming and closing from Home now work instead of being refused.
- On a phone, typing in the full terminal no longer switches the keys and buttons around it off and on with every letter. A key, message or files you send while letters are still on their way go out right after them. A word the keyboard is still suggesting changes for goes out before the key or command you tap; it used to be lost.
- On a phone with a slow connection, typing without a pause no longer brings "delivery could not be confirmed" while your letters are arriving. It still comes when nothing has been confirmed for 2.5 seconds.
- What you type right after tapping a key, such as **Enter** or **Esc**, is no longer lost while Herdr holds that key back, which can take 3 seconds. It goes out in order behind the key. If the key doesn't arrive, it isn't sent, and Shepherdr says so. On a phone, tapping a key also leaves the keyboard open.
- On a phone, correcting a word you already typed in the full terminal, as keyboards offer to, now corrects it in the program too.
- In the full terminal, the line below the title no longer says **New output** while you are looking at the newest output. Only **Reader** says it, when there is output that it doesn't show yet.

## [0.10.3] - 2026-12-25

### Added

- The preview of a shared Markdown file has **Rendered** and **Raw**, and opens on **Rendered**. HTML and images stay as text, and links ask before they open.

### Changed

- After you answer or comment on a ticket, the pictures agents add next are the ones it opens on, and the list's thumbnail matches. **Files** on a ticket lists the newest first.

## [0.10.2] - 2026-12-24

### Added

- When a terminal closes for good, **Move its tickets** on any of its unfinished tickets gives them to a running agent you pick.

### Fixed

- Agents in the Herdr app keep their tickets when Herdr or the machine restarts. Once the same kind of agent runs in the terminal again, it can be woken, get your answers and carry on with its tasks. Update before your next Herdr restart: in v0.10.1, a restart ends the agents' watches for good.
- When an answer can't be sent, saving it now wakes the agents watching the ticket, and the page says who. If **Send** ends as **Not sent**, the agent that asked is woken too.

## [0.10.1] - 2026-12-21

### Added

- Claude Code's shortcut row has **Ctrl+Enter** (send now).

### Changed

- The note an agent adds when it asks you to review a task now shows Markdown, like the ticket's details and comments.
- Before you delete shared files linked to a ticket that isn't finished or dropped, Shepherdr names those tickets and lets you cancel, skip the linked files or delete them all.

## [0.10.0] - 2026-12-21

### Added

- **Tickets** let you and your agents handle decisions, reviews and tasks together. The [tickets guide](https://github.com/luiscleto/shepherdr/blob/v0.10.0/docs/tickets.md) has the details.
  - Agents ask you for a decision or a review with `shepherdr ticket`, and can link shared files. Pick an option, approve or ask for changes, and **Send** your answer to the agent's terminal in one tap.
  - Create tasks for an agent, for yourself or for nobody yet. Agents can create tasks too, and give tickets to each other. That is on by default and can wake the other agent. Turn it off with **Let agents assign tickets to each other** in **Settings → Tickets**.
  - **Projects** group the tickets of the spaces and workspaces you pick.
  - Details and comments show Markdown. Links ask before they open.
  - Ticket notifications are set for each browser in **Settings → Notifications**. **For you**, **Assigned to you** and **Waking agents too often** start on, also in browsers that already get notifications.
  - **Wake watching agents** is on by default. When a ticket changes, Shepherdr types one line into the terminals of the agents watching it, without a tap from you. That line, like **Send** and **Create and send**, can submit text someone left unfinished in that terminal. Turn waking off for every device in **Settings → Tickets**.
  - Paste the updated note from **Settings → For your agents** into your agents' instructions, so they know how to use tickets.
- Audio in **Shared files** plays in the page.

### Changed

- On a phone, the buttons at the top of Terminal are now behind one "⋮" button.
- **Screen reader support in the full terminal** is now under **Terminal** in **Settings**.

### Fixed

- Keys no longer reach a terminal while a sheet is open over it. Holding Enter or Escape to open or close something, or Enter on one of an agent's commands, no longer sends that key to the terminal.
- In Terminal, tapping twice, or tapping just as buttons move, no longer presses what appears under your finger, such as a key or **Release**.
- In notification settings, **unknown** now has the same lettering as the other agent statuses when you use the Herdr app.

### Compatibility

- Tickets type answers, new tasks and wake lines into a terminal only with the Herdr app and Herdr Core 0.1.20 or later, and never into Herdr TUI terminals. Agents can read them with `shepherdr ticket` either way.
- The supported versions haven't changed: Herdr 0.9.0–0.9.5, the Herdr app 0.1.10–0.1.21 and Herdr Core 0.1.15–0.1.23.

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

[Unreleased]: https://github.com/luiscleto/shepherdr/compare/v0.10.3...HEAD
[0.10.3]: https://github.com/luiscleto/shepherdr/compare/v0.10.2...v0.10.3
[0.10.2]: https://github.com/luiscleto/shepherdr/compare/v0.10.1...v0.10.2
[0.10.1]: https://github.com/luiscleto/shepherdr/compare/v0.10.0...v0.10.1
[0.10.0]: https://github.com/luiscleto/shepherdr/compare/v0.9.0...v0.10.0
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
