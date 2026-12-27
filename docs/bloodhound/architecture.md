# Architecture

Shepherdr is one program on your machine. It shows your Herdrs on a page and passes on what you do there. Herdr runs the terminals and agents; Shepherdr has no agents of its own.

## The parts

<img src="diagrams/parts.svg" width="880" alt="The page on your phone or computer reaches Shepherdr through your private HTTPS address. On your machine, Shepherdr talks to Herdr Core, the Herdr TUI and agents, and keeps sign-ins, tickets and shared files. Notifications go out encrypted through the push services of the browser makers.">

- **Shepherdr** listens only on the machine's loopback address. The HTTPS in front of it is somebody else's, such as Tailscale Serve.
- **The page** is inside the program. Its logic is WebAssembly made from Blood; a small JavaScript file passes on what happens in the browser and draws what it is told. The browser keeps these files, so a later visit only asks for the page itself. Their address has a hash of their contents in it, so after an update an ordinary reload brings the new ones.
- **The terminal** on that page is [bloodterm](https://github.com/luiscleto/bloodterm), a program of its own: JavaScript and WebAssembly that the build downloads and checks. The browser loads it once Home is drawn, or when you open a terminal before that. If it can't start there, the page says so and shows the terminal in Reader.
- **Herdr Core and the Herdr TUI** are followed at the same time, each over its own socket. A terminal of the TUI is opened with the `herdr` command. When a Herdr says that something changed, Shepherdr reads its whole state again and sends the page the whole of Home.
- **Agents** reach Shepherdr with `shepherdr share` and `shepherdr ticket`, over a socket that only your account can open.

Shepherdr runs as two processes. A small one starts the other, which does the work, and starts it again after a fault. Open pages reconnect by themselves. After five faults in a minute it stops and says so. Small previews of shared pictures are made in a process of their own, so a damaged picture can't stop Shepherdr.

## Who may do what

<img src="diagrams/trust.svg" width="880" alt="Anyone who reaches your address can load the page and sign in, or use an invitation, and nothing else. A trusted device that is signed in can see and control terminals, send and open files, and answer tickets; to invite or remove devices it has to use its passkey again. At the machine, with Shepherdr stopped, you can invite, revoke and reset with shepherdr access. An agent can share files, ask and comment. Text from terminals, files and tickets is only shown and allows nothing.">

- **Every request is checked** for the exact address, for coming from Shepherdr's own page if it changes something, and for a sign-in that still counts.
- **Signing out, removing a device and running out of time** end that device's pages and terminals. Once a sign-out is answered, nothing more is typed for it or shown to it.
- **Reaching Shepherdr never trusts a device.** That takes an invitation from a trusted device or from the machine itself.
- **What terminals, agents and files contain is only shown.** It can't press a button or open a link; links ask first.
- **Agents run under your account.** Shepherdr doesn't let them answer your tickets, but it can't keep them from your files.
- **With sign-in off** (`-no-sign-in`), anyone who can reach Shepherdr may do everything.

## From a key to the terminal and back

<img src="diagrams/key.svg" width="880" alt="You press a key. The page sends Shepherdr what the key means to a terminal. Shepherdr checks that you are still signed in and that this page has control, and passes the bytes to Herdr Core, which types them. The program's output comes back through Herdr Core and Shepherdr, which checks the sign-in again. The page works out the screen and draws the rows that changed.">

The page has a whole terminal in it: Shepherdr passes the output on unchanged, as bytes. Only the long output that comes when a terminal is opened or gets another size is compressed on the way. If the page is slow, Herdr Core sends less, so nothing piles up. The way through the Herdr TUI is the same, with a `herdr` process in the place of Herdr Core.

## The way of a ticket

<img src="diagrams/ticket.svg" width="617" alt="An agent asks with shepherdr ticket ask. Shepherdr keeps the ticket on your machine and notifies you. You read it and answer. Send types your answer into the agent's Herdr app terminal. Save only types nothing, and the agent reads the answer when it checks. The agent then starts, comments or finishes, and with Wake watching agents on, Shepherdr types one line to the agents watching the ticket.">

## What it keeps

All of it is on your machine and readable only by your account. On a Mac it is in `~/Library/Application Support/shepherdr`; `XDG_DATA_HOME` moves only the shared files and tickets.

| Where | What |
|---|---|
| `~/.config/shepherdr/access.json` | Your address, trusted devices, sign-ins and invitations. No passkey secrets: those never leave your devices. |
| `~/.config/shepherdr/notifications.json` | The browsers that want notifications, and the keys that sign them |
| `~/.config/shepherdr/uploads.json`, `uploads-core.json` | Which folder of sent files belongs to which space, for the Herdr TUI and for Herdr Core |
| `~/.config/shepherdr/access.lock` | Nothing. It keeps a second Shepherdr from using the same sign-ins. |
| `~/.local/share/shepherdr/shared` | Shared files, and tickets in `tickets` |
| The folder of `-upload-parent` | Files you sent to a terminal, until its space closes |

Home and terminal output are never saved.

The [tickets guide](../tickets.md) and the [shared files guide](shared-files.md) say how those two work.

## What to be careful with

- Blood's cryptography hasn't been audited. Shepherdr uses it to check passkeys and to encrypt and sign notifications.
- Blood's compiler still lets some memory mistakes through. Shepherdr's own source has no unsafe code.
- The terminal's code runs inside the page, so it could do everything the page can. Herdr answers nearly everything that programs ask a terminal. While this page controls the terminal, it passes on only four kinds of answer, each written anew from numbers and fixed words: whether a picture could be shown, where the cursor is, whether the terminal has the focus, and the size that the page set.
- Notifications need TLS 1.3 at the push service.

## The pictures

They are Mermaid text in [`diagrams`](diagrams), drawn with [Pele](https://pele.run). Their colours are in `theme.css`. After a change, unpack the npm package `pele` 1.13.0 somewhere and run `node docs/bloodhound/diagrams/draw.mjs FOLDER_OF_PELE`.
