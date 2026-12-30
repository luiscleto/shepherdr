# Changelog of Bloodhound

What a user notices, by [version](https://semver.org/spec/v2.0.0.html). Shepherdr in Go has [its own](../CHANGELOG.md).

## [0.2.1] - 2026-12-30

### Fixed

- **Reader** stays where you are when you turn the phone. If you had scrolled up only a little, it jumped to the end when long lines were wrapped.
- In **Terminal**, a web address that ends at the right edge is no longer joined with an ordinary word on the next line. Where it isn't clear whether the next line belongs to the address, a tap or a click offers both, the likelier one first. In a tmux or editor pane, beside a line drawn down the screen, an address that goes on in the next row is no longer cut off.
- In **Terminal**, a tapped web address with a very long server name shows the end of the name, which says whose server it is.

## [0.2.0] - 2026-12-28

### Changed

- **Tab** is one of the default shortcuts below a terminal, right after **Enter**. If you changed that row, it stays as it is: add the key in **Keys** with **Edit shortcuts**.
- The buttons **Message** and **Send keys** are now called **Msg** and **Keys**, so more shortcuts fit on a phone.
- With the Herdr app, **Terminal** keeps 50,000 lines of output while it is open, instead of 10,000. An agent that prints its long conversation again when you open it, such as Antigravity, can be read from the start.
- In **Terminal**, a shell's cursor blinks, and so does text that a program wants to blink.
- With the Herdr app, **Terminal** also shows pictures from programs that use iTerm2's way, such as `imgcat`.
- On a computer, **Terminal** leaves the browser its own keys, unless a program asks for them: Shift + Insert pastes, Ctrl + Insert copies, and Ctrl with +, - or 0 zooms.
- With the Herdr app, a notch of a mouse wheel is one step for programs that take the mouse. It was often two.
- **Search** in a terminal ignores capitals in every alphabet, and a regular expression can't make the page hang any more. Lookahead, lookbehind and back references no longer work in one.

### Fixed

- The first terminal you open shows its text sooner, above all on a phone with a slow connection.
- A terminal with much output, such as an agent's long conversation, takes about a third of the data, so it opens sooner on a slow connection. If you would rather not have it compressed, start Shepherdr with `-no-output-compression`.
- Opening Shepherdr again is faster, above all with a slow connection: the browser keeps its files until an update brings new ones.
- Over HTTPS the first visit downloads about a sixth less.
- On a phone, a terminal has its final size as soon as it opens. With an agent's shortcuts or an unsent message below it, it changed its size once more a moment later.
- In **Terminal**, the line below the title no longer says **New output** while you are looking at the newest output. Only **Reader** says it.
- In **Terminal**, text after a tab at the end of a full line goes on in the next line. It replaced the last letter before.
- In **Terminal**, a link that a program broke over several lines opens whole.
- On a phone, a key pressed right after a swipe, while the text still moves, leaves nothing behind when it ends a program such as `less`. An old command or stray characters could stand at the shell's prompt.
- Where the terminal draws with WebGPU, a closed one gives its memory back. It kept it until you reloaded the page.

## [0.1.0] - 2026-12-26

The first version: Shepherdr written in Blood, from the server to the web page. It is an experiment, and the cryptography it uses for passkeys and notifications hasn't been audited.

Compared with Shepherdr 0.10.3:

### Added

- **Terminal**, in place of **Full terminal**, is a new one: [bloodterm](https://github.com/luiscleto/bloodterm). It draws with WebGPU where the browser has it, and with page text elsewhere. **Reader** stays.
- On a phone, two fingers change the size of the terminal's text, and a long press selects it, with **Copy** and **Paste** beside it.
- On a phone, a button beside **Message** and **Attach files** lets you tap and scroll in programs such as `nvim` without the keyboard.
- On a phone, **Message** opens over the terminal too, with the same draft as in Reader. **Insert** puts its text and files at the cursor without sending them.
- **Search** in the terminal's header finds text in its output: with the Herdr app the last 2,000 rows and what comes after them, with Herdr TUI what is on the screen.
- With the Herdr app, the terminal shows pictures that programs draw.
- Web addresses that a program only prints are links too. They ask before they open.
- **Theme** in **Settings** changes the colours, for each browser: **Shepherdr** or **Bloodhound**.

### Changed

- It needs macOS 15, or a Linux with glibc 2.34: Ubuntu 22.04, Debian 12, Fedora 35, RHEL 9, Arch, or newer. It doesn't run on Alpine.
- With the Herdr app, a key tapped right after typing goes out at once instead of after up to 3 seconds. A few still wait: **Ctrl + Enter**, **Shift + Enter**, keys with **Super**, and in Reader **F1** to **F12** and keys with **Ctrl**, **Alt** or **Shift**.
- Each agent's own row of shortcuts starts with a key for a new line: **Ctrl + J**, or **Alt + Enter** for oh-my-pi. A row you edited stays as it is; **Restore defaults** in **Edit shortcuts** brings the new key.
- The wheel and a swipe scroll programs like `less` too.
- On a phone, a tapped link asks in a bar of the terminal instead of a sheet.
- For screen readers, the terminal is always readable, without a setting. They find the rows in view, not the whole history.
- **Alt** and a click no longer moves the cursor.
- After a crash, Shepherdr starts again by itself. After five in a minute it stops.

### Fixed

- Shared files are no longer deleted at the start when their list, `shared.json`, is lost or empty, or when a file can't be opened. A warning in the log says what to do.
- When Herdr loses the Herdr app's layout, files you sent to agents are no longer deleted, and spaces no longer count as closed.
- Trusting a device refuses a passkey that anyone could sign in with, or that could never sign in. One that was trusted before can't sign in any more; revoke it in **Devices**.
- A first start with an address that sign-in can't use, such as `https://myhost`, says so and saves nothing. If an earlier version saved one, start with a good `-public-origin`.
- When a sign-out can't be saved, for example because the disk is full, you stay signed in and can try again.
- A failed passkey check, one in another tab, or a late request from another tab no longer signs you out or shows the sign-in screen.
- A browser that lost its connection no longer holds up the others, or its own sign-out.
- In Firefox, tickets, projects, deleting shared files, and creating, renaming and closing from Home work.
- **Send** on a ticket is no longer refused again and again while the ticket still shows an old text.
- On a phone, buttons at the terminal work at the first tap while the keyboard is open, and typing no longer switches them off and on.
- On a phone, a word the keyboard still suggests changes for is no longer lost when you tap a key or a command.
- What you type right after a key that Herdr still holds back is no longer lost.
- On a computer, **Shift + Tab** stays in the terminal.
