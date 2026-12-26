# Changelog of Bloodhound

What a user notices, by [version](https://semver.org/spec/v2.0.0.html). Shepherdr in Go has [its own](../CHANGELOG.md).

## [Unreleased]

Bloodhound is an experiment: the cryptography it uses for passkeys and notifications hasn't been audited.

Compared with Shepherdr 0.10.3:

### Added

- **Theme** in **Settings** changes the colours of the page and the terminal, for each browser: **Shepherdr** or **Bloodhound**.
- **Search** in a terminal's header finds text in its output: with the Herdr app the last 2,000 rows and what comes after them, with Herdr TUI what is on the screen.
- With the Herdr app, the terminal shows pictures that programs draw.
- On a phone, a button beside **Message** and **Attach files** turns touch into a mouse for the program, and back into the keyboard.
- On a phone, **Message** opens over the terminal too, with the same draft as in Reader. **Insert** puts its text and files at the cursor without sending them.
- On a phone, two fingers change the size of the terminal's text.
- Web addresses that a program only prints are links too. They ask before they open.

### Changed

- Each agent's own row of shortcuts now starts with a key for a new line: **Ctrl + J**, or **Alt + Enter** for oh-my-pi. A row you edited stays as it is; **Restore defaults** in **Edit shortcuts** brings the new key.
- **Terminal** is a new terminal in the place of **Full terminal**. **Reader** stays.
- With the Herdr app, a key tapped right after typing goes out at once instead of after up to 3 seconds. **Ctrl + Enter** and **Shift + Enter** can still take that long.
- The wheel and a swipe scroll programs like `less` too.
- On a phone, a tapped link asks in a bar of the terminal instead of a sheet.
- For screen readers, the terminal is always readable, without a setting. They find the rows in view, not the whole history.
- **Alt** and a click no longer moves the cursor.
- After a crash, Shepherdr starts again by itself.
- On Linux it needs Ubuntu 22.04, Debian 12, Fedora 35, RHEL 9, Arch, or newer (glibc 2.34). On an older one it doesn't start and says ``version `GLIBC_2.34' not found``. It doesn't run on Alpine.

### Fixed

- When Herdr has lost the Herdr app's layout or has an empty one, files you sent to agents are no longer deleted, spaces in tickets and projects are no longer marked **Closed**, and no notification says that a space closed. All of that waits until a layout shows that the space closed.
- A first start with an address sign-in can't use, such as `https://myhost`, now says so and saves nothing. If an earlier version saved one, start with a good `-public-origin` to replace it.
- Trusting a device now refuses a passkey that anyone could sign in with, or that could never sign in. No normal device makes one. If such a passkey was trusted before, it can't sign in any more, and you can revoke it in **Devices**.
- On a desktop, **Shift+Tab** in the full terminal keeps the focus there, so the keys you press next reach the program too.
- Signing in again in one tab is no longer undone by a late request from another tab.
- When a sign-out can't be saved, for example because the disk is full, you stay signed in and **Sign out** works again as soon as it can be saved. The same goes for the passkey check before you revoke a device or trust another one.
- When the passkey check before you revoke a device or trust another one fails, for example with an old passkey, you stay signed in and can try again. It used to show the sign-in screen, although you were still signed in.
- After the passkey check before you revoke a device or trust another one, Shepherdr's other tabs in that browser stay signed in. They could show the sign-in screen until you reloaded them.
- On a phone, buttons in a terminal and in its **Send keys** sheet work at the first tap while the keyboard is open.
- **Send** on a ticket is no longer refused again and again with "What will be sent has changed; look at it again" while the ticket still shows the old text.
- If the list of shared files, `shared.json`, is lost or lists nothing, the next start no longer deletes the files. A warning in the log says where they are and how to show them again.
- A shared file that can't be opened when Shepherdr starts, for example because its permissions changed, is no longer deleted. It stays in the list, a warning in the log says why, and it opens again as soon as it can be read.
- With sign-in on, a browser that has lost its connection or reads slowly no longer holds up everybody else, and signing it out or revoking its device no longer waits for it.
- In Firefox, tickets, projects, deleting shared files, and creating, renaming and closing from Home now work instead of being refused.
- On a phone, typing in the full terminal no longer switches the keys and buttons around it off and on with every letter. A key, message or files you send while letters are still on their way go out right after them. A word the keyboard is still suggesting changes for goes out before the key or command you tap; it used to be lost.
- On a phone with a slow connection, typing without a pause no longer brings "delivery could not be confirmed" while your letters are arriving. It still comes when nothing has been confirmed for 2.5 seconds.
- What you type right after tapping a key, such as **Enter** or **Esc**, is no longer lost while Herdr holds that key back, which can take 3 seconds. It goes out in order behind the key. If the key doesn't arrive, it isn't sent, and Shepherdr says so. On a phone, tapping a key also leaves the keyboard open.
