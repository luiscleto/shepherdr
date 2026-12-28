# Shepherdr

<table>
  <tr>
    <td width="33%" align="center" valign="top">
      <a href="docs/images/home.png"><strong>Home</strong><br><img src="docs/images/home.png" width="270" alt="Home in the Herdr Core view with spaces, their tabs, agent statuses, pins, the number of tickets for you on the Tickets button, new files on the Shared files button, and the working, blocked, and pinned counts"></a>
    </td>
    <td width="33%" align="center" valign="top">
      <a href="docs/images/send-files.png"><strong>Reader and files</strong><br><img src="docs/images/send-files.png" width="270" alt="Reader with terminal output, a message, two selected photos, terminal controls, and Claude Code's own shortcuts"></a>
    </td>
    <td width="33%" align="center" valign="top">
      <a href="docs/images/send-keys.png"><strong>Keys</strong><br><img src="docs/images/send-keys.png" width="270" alt="Keys with modifiers, common keys, a shortcut preview, and the row to pin it to, over the terminal"></a>
    </td>
  </tr>
  <tr>
    <td width="33%" align="center" valign="top">
      <a href="docs/images/notifications.png"><strong>Notification settings</strong><br><img src="docs/images/notifications.png" width="270" alt="Notifications in Settings, with the agent statuses, other events, and ticket changes to be notified about"></a>
    </td>
    <td width="33%" align="center" valign="top">
      <a href="docs/images/shared-files.png"><strong>Shared files</strong><br><img src="docs/images/shared-files.png" width="270" alt="Shared files from three agents, grouped by agent, with image previews"></a>
    </td>
    <td width="33%" align="center" valign="top">
      <a href="docs/images/tickets.png"><strong>Tickets</strong><br><img src="docs/images/tickets.png" width="270" alt="All tickets of one project, grouped into for you, open, and started, with the agent each came from"></a>
    </td>
  </tr>
  <tr>
    <td width="33%" align="center" valign="top">
      <a href="docs/images/ticket-decision.png"><strong>A decision</strong><br><img src="docs/images/ticket-decision.png" width="270" alt="A ticket with three cover images, one of three options chosen, a note, and what will be sent to the agent that asked"></a>
    </td>
    <td width="33%" align="center" valign="top">
      <a href="docs/images/new-ticket.png"><strong>New ticket</strong><br><img src="docs/images/new-ticket.png" width="270" alt="New ticket with a title, details, the agent it is for, its project, and the line that will be sent"></a>
    </td>
  </tr>
</table>

Shepherdr lets you check and control your local Herdr workspaces, terminals, and agents from your phone. It runs on your machine alongside Herdr TUI or the Herdr app over your own private HTTPS address.

- **Agent status** — See working, blocked, idle, done, unknown, or error (Herdr app), and spot agents that need you.
- **Direct terminal control** — Read output, send text or shortcuts, and give a running agent files as local paths. The terminal is [bloodterm](https://github.com/luiscleto/bloodterm), a touch-first web terminal.
- **Agent shortcuts** — Keys and slash commands for Claude Code, Codex, Gemini, Antigravity, Grok, oh-my-pi, and opencode, plus your own pins.
- **Herdr TUI and Herdr app** — Follow both, switch on Home, and browse Herdr Core spaces and tabs.
- **Shared files** — Agents run `shepherdr share` to send files you can preview, download, or delete.
- **Two-way tickets** — Answer agent questions, give agents tasks, and group tickets into projects (`shepherdr ticket --help`).
- **Workspace actions** — Create workspaces, add worktrees, close finished ones, and delete clean checkouts through Herdr.
- **Notifications** — Alerts open a blocked or done agent's terminal, a ticket, or shared files; workspace and trusted sign-in changes open Home.
- **Passkeys, not accounts** — Trust your phone once, then sign in with a passkey—no email or password.
- **Private by default** — Listens on loopback behind your tailnet; reaching Shepherdr never trusts a new device.

---

## Install

Shepherdr requires [Herdr](https://github.com/herdrdev/herdr) 0.9.0 or later, or the Herdr app, running locally under the same OS account with `herdr` (or `herdr-app`) on `PATH`. Use matching Herdr CLI and server versions for terminal reads and control. Tested with Herdr 0.9.0–0.9.5 and the Herdr app 0.1.10–0.1.21 with Herdr Core 0.1.15–0.1.23; newer versions run best effort with a warning.

Download the archive and checksum file from the [latest release](https://github.com/luiscleto/shepherdr/releases/latest) (examples use v0.11.0):

| System | Archive |
| --- | --- |
| Linux x86-64 | `shepherdr_0.11.0_linux_amd64.tar.gz` |
| Linux ARM64 | `shepherdr_0.11.0_linux_arm64.tar.gz` |
| macOS Intel | `shepherdr_0.11.0_darwin_amd64.tar.gz` |
| macOS Apple silicon | `shepherdr_0.11.0_darwin_arm64.tar.gz` |

macOS builds are unsigned; expect a system warning on first run.

```sh
archive=shepherdr_0.11.0_linux_amd64.tar.gz
grep "  ${archive}$" shepherdr_0.11.0_checksums.txt | sha256sum -c -
tar -xzf "$archive"
mkdir -p "$HOME/.local/bin"
install -m 0755 "${archive%.tar.gz}/shepherdr" "$HOME/.local/bin/shepherdr"
shepherdr --version
```

On macOS, use `shasum -a 256 -c -` instead of `sha256sum -c -`. Add `$HOME/.local/bin` to `PATH` if needed.

Verify the release build (optional): `gh attestation verify "$archive" --repo luiscleto/shepherdr --signer-workflow luiscleto/shepherdr/.github/workflows/release.yml`.

**Go:**

```sh
go install github.com/luiscleto/shepherdr@latest
# or pin a version: go install github.com/luiscleto/shepherdr@v0.11.0
```

**From source** (Go 1.27+, Node.js 26+, npm):

```sh
npm ci --prefix web
npm run build --prefix web
go build -o bin/shepherdr .
```

To upgrade, stop Shepherdr, replace the binary, check `shepherdr --version`, and restart. Your state and configuration stay intact.

## Start

Start Herdr first, then give Shepherdr a stable private HTTPS address (such as Tailscale Serve):

```sh
tailscale serve --bg 8787
```

Copy the printed address without a trailing slash, then start Shepherdr:

```sh
shepherdr \
  -public-origin PRIVATE_HTTPS_ADDRESS \
  -vapid-contact mailto:you@example.com
```

`-public-origin` takes `https://` and a lowercase DNS name (plus an optional nondefault port)—no path, trailing slash, or `:443`. Shepherdr saves this address and you cannot change it later.

The first start prints a one-time setup link and QR code (valid for ten minutes). Open the link, name your device, and choose **Trust this device**. If you miss them, stop Shepherdr and run `shepherdr access invite`.

### Later starts

```sh
shepherdr
```

Open your private HTTPS address and sign in with a passkey. `http://127.0.0.1:8787` is only the local listen address.

### Sign-in off (not recommended)

```sh
shepherdr -no-sign-in -no-sign-in-origin PRIVATE_HTTPS_ADDRESS
```

Anyone who can reach Shepherdr has operator authority, including other accounts on this machine. Omit `-no-sign-in-origin` to allow only loopback. Shepherdr does not save these flags; do not combine them with `-public-origin` or `-session-lifetime`.

## Keep it private

Keep Shepherdr on a network of people and devices you trust with this machine.

- Use one private HTTPS hostname only for Shepherdr, with no other service on any port of it. When sign-in is on, open only Shepherdr's own address—never loopback, IP, `localhost`, another name, or another port.
- Never expose Shepherdr publicly or via Tailscale Funnel. Passkeys are an extra lock, not permission to publish.

## Devices

Manage trusted sign-ins in **Settings → Devices**, or stop Shepherdr to run local commands:

```sh
shepherdr access invite          # ten-minute link + QR
shepherdr access devices         # list trust IDs
shepherdr access revoke <id>     # refuses to remove the last passkey
shepherdr access reset           # wipe passkeys, sign-ins, invitations, notification subscriptions
```

Reset keeps your private HTTPS address and notification contact; the next protected start prints a new setup link.

## Notifications

Set a contact once (`mailto:` or an HTTPS website), then pick events per browser in **Settings**:

```sh
shepherdr -vapid-contact mailto:you@example.com
```

On iPhone or iPad, add Shepherdr to the Home Screen and open it there before turning on notifications. Notifications are best effort, with no history or delivery guarantee.

To reset notifications, stop Shepherdr and run:

```sh
shepherdr -reset-notifications
```

## Files

For agents to share files and use tickets, keep `shepherdr` on `PATH` (for example in `~/.local/bin`). An agent in a sandbox that blocks local sockets must run `shepherdr share` and `shepherdr ticket` outside it.

Paste this into your agents' global instructions, such as `~/.claude/CLAUDE.md` (full note in **Settings → For your agents** and `shepherdr --skill`):

```text
When I ask to see a file you made, share it with me in Shepherdr:
run `shepherdr share FILE...` (details: `shepherdr share --help`).
Share only what I asked to see.
```

## Tickets

- **Agents** ask you for a decision or a review with `shepherdr ticket ask`, and add tasks with `shepherdr ticket new`.
- **You** answer, comment, create tasks, assign tickets to agents, and group them by space into projects.
- Your answer is typed into the asking agent's Herdr app terminal only after you tap **Send**. Otherwise it is saved for the agent to read.
- Agents can give tickets to each other. That is on by default; **Let agents assign tickets to each other** in **Settings → Tickets** turns it off.
- **Wake watching agents** is on by default: when a ticket changes, Shepherdr types a one-line notice to the Herdr app agents watching it. Turn it off in **Settings → Tickets**.
- The [tickets guide](docs/tickets.md) covers sending, tasks, waking and assigning. See `shepherdr ticket --help` for commands, and [Files](#files) for agent setup.

## Flags

Upload and share size flags accept bytes, `KiB`/`MiB`/`GiB`, or `none`.

| Flag | Default | Notes |
| --- | --- | --- |
| `-listen` | `127.0.0.1:8787` | Loopback only. Match this port with `tailscale serve --bg`. |
| `-session-lifetime` | `30d` | `1d`–`365d`, or `none`. Saved; activity does not extend it. |
| `-herdr-socket` | `~/.config/herdr/herdr.sock` | Uses `$XDG_CONFIG_HOME/herdr/herdr.sock` when nonempty (including on macOS). Must be an absolute path. |
| `-herdr-core-socket` | `$XDG_RUNTIME_DIR/herdr-core/default.sock` | Herdr Core, behind the Herdr app. Absolute path. When unset along with `XDG_RUNTIME_DIR`, Shepherdr follows only Herdr TUI. |
| `-log-level` | `info` | `debug`, `info`, `warn`, or `error`. |
| `-upload-parent` | system temp | Folder for attached files (sent as local paths). System temp may be in RAM. |
| `-upload-limit` | `1GiB` | Per send. |
| `-upload-min-rate` | `8KiB` | Per second, after a send's first 30 seconds. |
| `-request-body-time` | `30s` | Timeout for every other request body. At least `1s`. |
| `-herdr-reply-limit` | `64MiB` | Largest reply read from Herdr. At least `1MiB`. |
| `-share-dir` | `$XDG_DATA_HOME/shepherdr/shared` | Shared files (kept until deleted) and tickets (in `tickets`). Falls back to `~/.local/share/shepherdr/shared`, or the user config folder on macOS without `XDG_DATA_HOME`. |
| `-share-limit` | `1GiB` | Largest shared file. |
| `-share-total` | `10GiB` | Total cap for shared files; refuses new shares past it. |
| `-share-socket` | `$XDG_RUNTIME_DIR/shepherdr/share.sock` | Owner-only socket for `shepherdr share` and `shepherdr ticket` (`-socket` to match). Without `XDG_RUNTIME_DIR`, sits beside Shepherdr's state. |

## Bloodhound

[Bloodhound](blood/README.md) is an experimental Shepherdr written in Blood, in this repository and with its own pre-releases. For daily use, take this one.

Apache License 2.0.
