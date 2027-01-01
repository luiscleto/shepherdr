# Bloodhound

Shepherdr written in [Blood](https://github.com/anomalyco/blood), page included. It does what [Shepherdr](../README.md) does, with a new terminal, and is released beside it. That terminal is [bloodterm](https://github.com/luiscleto/bloodterm), which draws with WebGPU where the browser has it and with page text elsewhere.

Shepherdr lets you check and control your local Herdr workspaces, terminals, and agents from your phone. It runs on your machine alongside Herdr TUI or the Herdr app over your own private HTTPS address.

- **Agent status** — See working, blocked, idle, done, unknown, or error (Herdr app), and spot agents that need you.
- **Direct terminal control** — Type, search, and send shortcuts in the terminal; on a phone, also read in Reader, write messages, and use touch as a mouse.
- **Files for agents** — Give a running agent photos and files as local paths.
- **Agent shortcuts** — Keys and slash commands for Claude Code, Codex, Gemini, Antigravity, Grok, oh-my-pi, and OpenCode, plus your own pins.
- **Herdr TUI and Herdr app** — Follow both, switch on Home, and browse Herdr Core spaces and tabs.
- **Shared files** — Agents run `shepherdr share` to send files you can preview, download, or delete.
- **Two-way tickets** — Answer agent questions, give agents tasks, and group tickets into projects (`shepherdr ticket --help`).
- **Workspace actions** — Create workspaces, add worktrees, close finished ones, and delete clean checkouts through Herdr.
- **Notifications** — Alerts open a blocked or done agent's terminal, a ticket, or shared files; workspace and trusted sign-in changes open Home.
- **Themes** — Pick **Shepherdr** or **Bloodhound** in **Settings**.
- **Passkeys, not accounts** — Trust your phone once, then sign in with a passkey—no email or password.
- **Private by default** — Listens on loopback behind your tailnet; reaching Shepherdr never trusts a new device.

## Install

> [!WARNING]
> **Bloodhound is an experiment.** Blood is very new and says itself not to use it in production. The cryptography for passkeys and notifications hasn't been audited. For daily use, take [Shepherdr](../README.md).

- **Used by a person:** for a day, on an Android phone with Chrome and Shepherdr on Linux x86-64. A real push notification arrived there.
- **Only checked by automated tests:** a computer's browser and keyboard, in Chromium and Firefox.
- **Not tried by a person:** iPhone, Safari, macOS, a real ARM64 computer, and push notifications in other browsers or on Apple's devices.
- **Needs:** [Herdr](https://github.com/herdrdev/herdr) 0.9.0 or later, or the Herdr app, under the same OS account, with `herdr` (or `herdr-app`) on `PATH` in the version that is running. On a Mac, macOS 15 or later.
- **Linux:** Ubuntu 22.04, Debian 12, Fedora 35, RHEL 9, Arch, or newer (glibc 2.34). An older one says ``version `GLIBC_2.34' not found``, and Alpine doesn't find the program at all: neither can run it.
- **Known versions:** Herdr up to 0.9.5, the Herdr app up to 0.1.21, and Herdr Core up to 0.1.23. Newer ones run best effort with a warning.
- The program is called `shepherdr`, like the Go version's, because agents call it by that name. Install one of the two.
- Both use the same saved state. Run only one of them at a time, and before you try this one, stop Shepherdr and back up `~/.config/shepherdr` and `~/.local/share/shepherdr`, or `~/Library/Application Support/shepherdr` on macOS.

### Download

Its [releases](https://github.com/luiscleto/shepherdr/releases?q=bloodhound) are named **Bloodhound** and marked as pre-releases. Download the archive for your machine and the file of checksums (examples use 0.2.1):

| System | Archive |
| --- | --- |
| Linux x86-64 | `bloodhound_0.2.1_linux_amd64.tar.gz` |
| Linux ARM64 | `bloodhound_0.2.1_linux_arm64.tar.gz` |
| macOS Apple silicon | `bloodhound_0.2.1_darwin_arm64.tar.gz` |
| macOS Intel | `bloodhound_0.2.1_darwin_amd64.tar.gz` |

If a release has none for your machine, build it. In the folder with both files:

```sh
archive=bloodhound_0.2.1_linux_amd64.tar.gz
grep "  $archive$" bloodhound_0.2.1_checksums.txt | sha256sum -c -
tar -xzf "$archive"
mkdir -p "$HOME/.local/bin"
install -m 0755 "${archive%.tar.gz}/shepherdr" "$HOME/.local/bin/shepherdr"
"$HOME/.local/bin/shepherdr" --version
```

- On macOS, use `shasum -a 256 -c -` instead of `sha256sum -c -`.
- Add `$HOME/.local/bin` to `PATH` if needed.
- If macOS won't open it because it can't check who made it: `xattr -d com.apple.quarantine "$HOME/.local/bin/shepherdr"`.
- To check that this repository built it: `gh attestation verify "$archive" --repo luiscleto/shepherdr --signer-workflow luiscleto/shepherdr/.github/workflows/bloodhound-release.yml`.

### Build it

- **Needs:** [Blood 0.0.30](https://github.com/anomalyco/blood#readme), which there isn't for Intel Macs, Clang 16 or later (18 on ARM64, or Apple's 17) with `wasm-ld` (in a package often named `lld`, also with Homebrew: Apple's tools don't have it), Git, Bash, `curl`, `tar`, and the network the first time. With the `brotli` command, browsers have less to download.
- **Intel and AMD:** Haswell, Zen, or newer. Set `BLOOD_CPU=generic` when building for an older one.
- **Clang 23.1.0 to 23.1.6:** they can get some loops wrong. Blood warns about it, and `build.sh` leaves those loops alone, so you can go on. If you set `BLOOD_CC` yourself, name another Clang. With libLLVM 23.1.0 to 23.1.6 installed, set it: Blood then doesn't use that library.

From a checkout of this repository, into a folder that doesn't exist yet:

```sh
(cd blood && blood pkg fetch)
sh blood/app/build.sh "$HOME/shepherdr-build" --release
mkdir -p "$HOME/.local/bin"
install -m 0755 "$HOME/shepherdr-build/shepherdr" "$HOME/.local/bin/shepherdr"
"$HOME/.local/bin/shepherdr" --version
```

To upgrade, stop Shepherdr, install the new one, and start it again. Your state and settings stay.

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

- `-public-origin` takes `https://` and a lowercase DNS name with a dot, such as `https://shepherdr.example.com`, plus a port if it isn't 443—no path or trailing slash. You cannot change it later.
- The first start prints a one-time setup link and QR code (valid for ten minutes). Open the link, name your device, and choose **Trust this device**.
- If you miss them, stop Shepherdr, run `shepherdr access invite`, and start Shepherdr again before you open the link.

### Later starts

```sh
shepherdr
```

Open your private HTTPS address and sign in with a passkey. `http://127.0.0.1:8787` is only the local listen address.

### Sign-in off (not recommended)

```sh
shepherdr -no-sign-in -no-sign-in-origin PRIVATE_HTTPS_ADDRESS
```

- Anyone who can reach Shepherdr, including other accounts on this machine, can do everything in it.
- Omit `-no-sign-in-origin` to allow only loopback.
- Shepherdr does not save these flags. Do not combine them with `-public-origin` or `-session-lifetime`.

## Keep it private

Keep Shepherdr on a network of people and devices you trust with this machine.

- Use one private HTTPS hostname only for Shepherdr, with no other service on any port of it. When sign-in is on, open only Shepherdr's own address—never loopback, IP, `localhost`, another name, or another port.
- Never expose Shepherdr publicly or via Tailscale Funnel. Passkeys are an extra lock, not permission to publish.

### Compressed terminal output

With the Herdr app, Shepherdr compresses the long output that follows when you open a terminal, connect to it again or change its size, so a long conversation shows sooner on a slow connection. It does that at most 20 times in a row for one terminal, and then once every 10 seconds.

The size of compressed data can give a little away about what is on screen. Somebody would have to watch your encrypted traffic, get text of their own printed beside a secret in that terminal, and have it sent to you a great many times. Shepherdr adds random bytes to what it compresses, which makes this slower, not impossible.

It is on because Shepherdr is mainly for working with agents, and secrets don't typically show up in their terminals. For extra security, turn it off:

```sh
shepherdr -no-output-compression
```

## Devices

Manage trusted sign-ins in **Settings → Devices**, or stop Shepherdr to run local commands:

| Command | |
| --- | --- |
| `shepherdr access invite` | A link and QR code, valid for ten minutes |
| `shepherdr access devices` | Lists the trusted devices with their IDs |
| `shepherdr access revoke ID` | Removes one, but never the last passkey |
| `shepherdr access reset` | Removes all passkeys, sign-ins, invitations and notification subscriptions |

- `reset` keeps your private HTTPS address and notification contact. The next protected start prints a new setup link.

## Notifications

- Pick events per browser in **Settings**. That needs a contact (`mailto:` or an HTTPS website): if you left out `-vapid-contact` above, start Shepherdr with it once.
- On iPhone or iPad, add Shepherdr to the Home Screen and open it there before turning on notifications.
- Notifications are best effort, with no history or delivery guarantee.
- To reset them, stop Shepherdr and run `shepherdr -reset-notifications`.

## Files

- For agents to share files and use tickets, keep `shepherdr` on `PATH`. An agent in a sandbox that blocks local sockets must run `shepherdr share` and `shepherdr ticket` outside it.
- Paste the note from **Settings → For your agents** (or `shepherdr --skill`) into your agents' global instructions, such as `~/.claude/CLAUDE.md`.
- The [shared files guide](../docs/bloodhound/shared-files.md) says what happens to a file.

## Tickets

- **Agents** ask you for a decision or a review with `shepherdr ticket ask`, and add tasks with `shepherdr ticket new`.
- **You** answer, comment, create tasks, assign tickets to agents, and group them by space into projects.
- Your answer is typed into the asking agent's Herdr app terminal only after you tap **Send**. Otherwise it is saved for the agent to read.
- Agents can give tickets to each other. That is on by default; **Let agents assign tickets to each other** in **Settings → Tickets** turns it off.
- **Wake watching agents** is on by default: when a ticket changes, Shepherdr types a one-line notice to the Herdr app agents watching it. Turn it off in **Settings → Tickets**.
- The [tickets guide](../docs/tickets.md) covers sending, tasks, waking and assigning. See `shepherdr ticket --help` for commands, and [Files](#files) for agent setup.

## Flags

Upload and share size flags accept bytes, `KiB`/`MiB`/`GiB`, or `none`.

| Flag | Default | Notes |
| --- | --- | --- |
| `-listen` | `127.0.0.1:8787` | Loopback only. Match this port with `tailscale serve --bg`. |
| `-session-lifetime` | `30d` | `1d`–`365d`, or `none`. Saved; activity does not extend it. |
| `-herdr-socket` | `~/.config/herdr/herdr.sock` | Uses `$XDG_CONFIG_HOME/herdr/herdr.sock` when nonempty (including on macOS). Must be an absolute path. |
| `-herdr-core-socket` | `$XDG_RUNTIME_DIR/herdr-core/default.sock` | Herdr Core, behind the Herdr app. Absolute path. When unset along with `XDG_RUNTIME_DIR`, Shepherdr follows only Herdr TUI. |
| `-no-output-compression` | off | Sends terminal output without compressing any of it, for all devices. See [Compressed terminal output](#compressed-terminal-output). |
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

## How it works

[Architecture](../docs/bloodhound/architecture.md) has pictures of the parts, of who may do what, and of a key's way to the terminal and back. [The source](SOURCE.md) says what is where and how to test it. [Changes](CHANGELOG.md) lists what differs from the Go version.

Apache License 2.0.
