# Where each row stands

All 995 rows of the checklists, on 2026-12-27. The whole program is joined.

| State | Rows | What it means |
|---|---|---|
| program | 609 | Proved with the whole Blood program, beside today's |
| its part | 349 | Proved for its own part: by its tests, or as a page on today's server. The whole program still has to show it |
| partly | 8 | Some of it is proved; the note or the report says what is missing |
| open | 0 | Not there yet, or nobody has looked |
| difference | 29 | Different on purpose, or as agreed in decisions.md. For the terminal see its list below |

## What is left: 8 rows

### All 8 only the human can show or decide

| Row | What is missing |
|---|---|
| AUTH-86 | Phone: sign in with a notch and the keyboard open |
| LOOK-42 | Phone: buttons and fields under a finger. Emulated the sizes match |
| LOOK-50 | Phone: address bar scrolled away, keyboard open |
| LOOK-51 | Phone: scrolling past the end of a panel |
| FULL-48 | Phone: Japanese input, and Gboard again. With the new terminal nothing was tried on one |
| FULL-54 | Screen reader: Orca or NVDA while `ls` runs |
| PUSH-30 | Push service: a real push arrives in Firefox and on an iPhone. In Chrome on Android one did (the human, 2026-12-26) |
| REL-08 | GitHub: a release run with a wrong commit. Only linted |

On a Mac also the macOS halves of SHARE-14, 17, 31, 35 and UP-19, which count here for Linux. `docs/bloodhound/on-a-mac.md` is the list.

## The terminal's differences

On 2026-12-26 the human made bloodterm the terminal, in the place of the page's own copy of today's. Every FULL row was gone through again. What today's terminal can do still works, except for the first two points of 5 and all of 6. What is different in use:

1. **Links on a phone** ask in a bar of the terminal, with the address, **Open** and **Copy**, not in the sheet **Open link?**. `docs/ui-direction.md` still says the sheet. On a computer it is the sheet (FULL-41).
2. **Addresses in plain text are links too,** and ask in the same way. Today only a program's own links are (FULL-40).
3. **The wheel and a swipe scroll programs like `less`** that fill the screen and don't ask for the mouse: they get arrow keys. Today nothing happens there (FULL-33).
4. **Programs that ask for the mouse the old way get clicks too.** Today they get only the wheel (FULL-34).
5. **Screen readers:** support is always on, so the choice in a phone's Settings is gone. A screen reader finds the rows in view, not the whole history, and has to scroll for more (FULL-53). New output waits for a pause in the speech, where today it interrupts, and long output ends in the number of rows left out (FULL-54). Nobody has listened to it yet.
6. **Alt+click** no longer moves the cursor (FULL-03). Alt+drag still selects a block.
7. **The letters are a little narrower,** so more columns fit: 146 where today has 139, and 45 for 44 on a phone. Herdr gets that size (FULL-18).
8. **Two fingers** change the size of the text on a phone, and with it the columns and rows.
9. **Programs learn more:** whether a picture could be shown, and a new size if they asked for it. Programs that ask for Kitty's keyboard protocol get it.
10. **The terminal's files** (801 KB, 293 KB with Brotli) load with every terminal's page, also when Reader shows. A search for a regular expression loads 602 KB more (179 KB with Brotli), once.
11. **New besides:** pictures, a **Latest** button after scrolling up, a search, with the magnifying glass left of More or Ctrl+Shift+F (with Herdr Core it finds the last 2,000 rows and what comes after them, with the Herdr TUI only what is on the screen; Reader has none), Ctrl+Shift+C to copy, a bar with Copy and Paste after selecting with a finger, marks beside commands that failed.
12. **Typing on a phone** switches no key or button off. What is tapped while letters are on their way goes out after them. Today each letter switches the keys off until it has arrived, and a tap meanwhile does nothing. What is typed while a key waits goes out behind it, or not at all if the key isn't confirmed, and the page says so (ODD-83).
13. **Keys don't wait for Herdr Core.** Keys from the rows and the sheet, also with Ctrl, Alt or Shift, go out as a keyboard's would, in 0.02 to 0.05 s instead of up to 3 s after typing (KEYS-03). Such a key counts as delivered once Herdr has it, like a typed letter; nobody says whether the program did something with it. A key that the terminal would make something else of is still pressed by Herdr Core: Ctrl + Enter and Shift + Enter for a program that hasn't asked for more, which would be a plain Enter. So is every one with Super, and in Reader every one with something held, and F1 to F12. A program that asked for xterm's way (modifyOtherKeys) gets that form of a key, and also keys that Herdr Core refuses there. With the Herdr TUI, Herdr presses all of them, as before.
14. **The row says Msg and Keys, and has Tab** (decided by the human, 2026-12-27). Today's buttons are **Message** and **Send keys**; for a screen reader the first is "Msg, write a message", and the sheet is called **Keys** too. **Tab** is a default shortcut, right after Enter (KEYS-01, KEYS-02, KEYS-07). A browser that saved its shortcuts keeps those.
15. **Output comes as bytes,** without base64, and the long output that follows an opening or a new size is compressed, with Herdr Core, at most 20 times in a row for a terminal (`blood/terminal/core/README.md`). The start option `-no-output-compression` turns that off (CLI-04). The page asks for it with `output=bytes`; a page of the Go version, or one from before an update, doesn't and gets today's messages, and this page takes those too (TERM-06, TERM-08, FULL-69).
16. **It keeps 50,000 lines** where today keeps 10,000 (FULL-04), because some agents print their whole conversation again at each new size.

If the terminal can't be loaded, the page says so and shows Reader, also on a computer.

## How far to trust this

- **"program"** needs a run of the whole program in a report. These runs were on different states; no single run covers every row. Where only tests show a part of the row, the note says so.
- **"its part", 349 rows:** nothing is known to be missing, but no report shows that row in the whole program. Most of them are the server's rules for sign-in, Herdr, terminals, shared files and notifications, and the terminal itself.
- **"side by side"** is one run of 13 scripts at computer and phone size, in Chromium and Firefox 162. That was with the page's first terminal. What differed is known: Theme in Settings, the old name of a hidden button on today's page, and the character that today's terminal loses from a full row (ODD-58).
- **"side.go over HTTP" and "actions.py"** name no rows. I compared their steps with each row; what they don't do is in the note, or the row stays "its part". The Herdr app is a stand-in in both.
- On a real phone (Android with Chrome), only these were tried row by row: typing in the terminal, also swipe typing, an emoji, a suggested word and dictation; a push that arrives, and a tap on it that opens a terminal; Settings upright and sideways; large system text; and in a terminal the last rows with the message box open, and the key bar above the keyboard. No person has tried an iPhone, a Mac or Safari.
- **Firefox 162:** also signing in with a virtual passkey, the theme and the terminal. Changing tickets, deleting shared files and Home's actions work there since ODD-63 was fixed.

**Different from today since the audit, in no row's state:** `herdr` has 5 s to print Reader's text (ODD-71). While room is short, a page that takes its answer too slowly is dropped, and others may hear 503 (ODD-72). A folder or argument that isn't UTF-8 stops the start. The reports are audit-herdr.md and audit-serve.md.

Also in no row: a sign-out keeps the last terminal and Home's filter, as today (ODD-60, for the human to decide).

## Every row

"run" is a check that I ran for this list. Other names are reports or checks in `blood/app/check`; the reports are only on the machine where this was built.

### Access, program and notifications ([access.md](access.md))

| Row | State | Proof | Left to |
|---|---|---|---|
| CLI-01 | program | serve.md |  |
| CLI-02 | program | serve.md |  |
| CLI-03 | program | serve.md |  |
| CLI-04 | difference | serve.md, squeeze. One flag more, `-no-output-compression`: difference 15 |  |
| CLI-05 | program | serve.md |  |
| CLI-06 | program | serve.md |  |
| CLI-07 | program | serve.md |  |
| CLI-08 | program | serve.md |  |
| CLI-09 | program | serve.md |  |
| CLI-10 | program | run: commands.py. Devel there; the release stamp on the packed program (release.md) |  |
| CLI-11 | program | serve.md |  |
| CLI-12 | program | serve.md |  |
| CLI-13 | program | serve.md |  |
| CLI-14 | program | run: signed_in.py |  |
| CLI-20 | program | serve.md |  |
| CLI-21 | program | serve.md |  |
| CLI-22 | program | serve.md |  |
| CLI-23 | program | serve.md |  |
| CLI-24 | program | serve.md |  |
| CLI-25 | program | serve.md |  |
| CLI-26 | program | serve.md |  |
| CLI-27 | program | serve.md |  |
| CLI-28 | program | uploads-join.md |  |
| CLI-30 | program | serve.md |  |
| CLI-31 | program | herdr-rows.md, release.md |  |
| CLI-32 | program | serve.md |  |
| CLI-33 | program | run: signed_in.py |  |
| CLI-34 | program | run: signed_in.py |  |
| CLI-35 | program | shares-rows.md |  |
| CLI-36 | program | herdr-rows.md, release.md |  |
| CLI-37 | program | herdr-rows.md, release.md |  |
| CLI-38 | program | herdr-rows.md, release.md |  |
| CLI-39 | program | herdr-rows.md, release.md |  |
| CLI-40 | program | herdr-rows.md, release.md |  |
| CLI-45 | program | herdr-rows.md, release.md |  |
| CLI-46 | program | serve.md |  |
| CLI-50 | program | herdr-rows.md, release.md |  |
| CLI-51 | program | run: signed_in.py |  |
| CLI-52 | program | run: signed_in.py |  |
| CLI-53 | program | run: signed_in.py |  |
| CLI-54 | program | herdr-rows.md, release.md |  |
| CLI-55 | program | run: signed_in.py |  |
| CLI-56 | program | push-join.md |  |
| WEB-01 | program | serve.md |  |
| WEB-02 | program | serve.md |  |
| WEB-03 | program | run: compare.py |  |
| WEB-10 | program | run: signed_in.py |  |
| WEB-11 | program | run: joined.py |  |
| WEB-12 | program | shares-join.md |  |
| WEB-13 | program | run: signed_in.py |  |
| WEB-14 | program | herdr-last-rows.md, actions-join.md |  |
| WEB-15 | program | herdr-rows.md, release.md |  |
| WEB-16 | program | tickets-rows.md |  |
| WEB-17 | program | herdr-last-rows.md, actions-join.md |  |
| WEB-18 | program | run: joined.py |  |
| WEB-19 | program | run: joined.py |  |
| WEB-20 | program | run: two faults at once |  |
| WEB-21 | program | herdr-last-rows.md, actions-join.md |  |
| WEB-30 | program | run: signed_in.py |  |
| WEB-31 | program | run: signed_in.py |  |
| WEB-32 | program | run: signed_in.py |  |
| WEB-33 | program | run: signed_in.py |  |
| WEB-34 | program | run: signed_in.py |  |
| WEB-35 | program | run: signed_in.py |  |
| WEB-36 | program | serve.md |  |
| WEB-37 | program | serve.md |  |
| WEB-38 | program | herdr-rows.md, release.md |  |
| WEB-39 | program | serve.md |  |
| WEB-40 | program | serve.md |  |
| WEB-41 | program | run: signed_in.py |  |
| WEB-50 | program | serve.md |  |
| WEB-51 | program | serve.md |  |
| WEB-52 | program | serve.md |  |
| WEB-53 | program | serve.md |  |
| WEB-54 | difference | serve.md, keep-files. ETags, gzip and Brotli, and the browser keeps scripts, WebAssembly, styles and fonts, whose address changes with their content (approved by the human, 2026-12-27). index.html, the service worker, the manifest and the icons are asked for each time, as today. Below `/kept/` a name without a file is a 404, not index.html |  |
| WEB-55 | program | run: pages.py |  |
| WEB-56 | program | serve.md |  |
| WEB-57 | program | serve.md |  |
| WEB-58 | difference | home-review-1.md. Names its own files and WebAssembly (D4); the rest is the same |  |
| WEB-59 | program | run: pages.py |  |
| WEB-65 | program | serve.md |  |
| WEB-66 | program | serve.md |  |
| WEB-67 | program | run: joined.py |  |
| WEB-68 | program | run: joined.py |  |
| WEB-69 | program | tickets-rows.md |  |
| WEB-70 | program | run: joined.py |  |
| WEB-71 | program | run: signed_in.py |  |
| WEB-75 | its part | ticket-pages.md. Without Shared files |  |
| AUTH-01 | its part | access.md |  |
| AUTH-02 | its part | access.md |  |
| AUTH-03 | its part | access.md |  |
| AUTH-04 | its part | access.md |  |
| AUTH-05 | its part | access.md |  |
| AUTH-10 | its part | access.md |  |
| AUTH-11 | its part | access.md |  |
| AUTH-12 | its part | access.md |  |
| AUTH-13 | program | herdr-rows.md, release.md |  |
| AUTH-14 | its part | access.md |  |
| AUTH-15 | its part | access.md |  |
| AUTH-16 | its part | access.md |  |
| AUTH-17 | its part | access.md |  |
| AUTH-18 | its part | access.md |  |
| AUTH-19 | its part | access.md |  |
| AUTH-20 | its part | access.md |  |
| AUTH-21 | its part | access.md |  |
| AUTH-30 | its part | access.md |  |
| AUTH-31 | its part | access.md |  |
| AUTH-32 | its part | access.md |  |
| AUTH-33 | its part | access.md |  |
| AUTH-34 | its part | access.md |  |
| AUTH-35 | its part | access.md |  |
| AUTH-36 | its part | access.md |  |
| AUTH-37 | its part | access.md |  |
| AUTH-38 | its part | access.md |  |
| AUTH-39 | difference | access.md. D2 |  |
| AUTH-40 | its part | access.md |  |
| AUTH-41 | its part | access.md |  |
| AUTH-42 | its part | access.md |  |
| AUTH-50 | its part | access.md |  |
| AUTH-51 | its part | access.md |  |
| AUTH-52 | its part | access.md |  |
| AUTH-53 | its part | access.md |  |
| AUTH-54 | its part | access.md |  |
| AUTH-55 | its part | access.md |  |
| AUTH-56 | its part | access.md |  |
| AUTH-60 | its part | access.md |  |
| AUTH-61 | its part | access.md |  |
| AUTH-62 | its part | access.md |  |
| AUTH-63 | its part | access.md |  |
| AUTH-64 | its part | access.md |  |
| AUTH-65 | its part | access.md |  |
| AUTH-66 | its part | access.md |  |
| AUTH-70 | its part | access.md |  |
| AUTH-71 | its part | access.md |  |
| AUTH-72 | its part | access.md |  |
| AUTH-73 | its part | access.md |  |
| AUTH-74 | its part | access.md |  |
| AUTH-75 | program | push-join.md |  |
| AUTH-76 | its part | access.md |  |
| AUTH-80 | program | run: signed_in.py |  |
| AUTH-81 | program | run: signed_in.py |  |
| AUTH-82 | program | run: signed_in.py |  |
| AUTH-83 | program | home-rows.md |  |
| AUTH-84 | program | home-rows.md |  |
| AUTH-85 | program | home-rows.md |  |
| AUTH-86 | partly | settings, part 1. Phone: sign in with a notch and the keyboard open | only the human |
| AUTH-90 | program | home-rows.md |  |
| AUTH-91 | program | home-rows.md |  |
| AUTH-92 | program | home-rows.md |  |
| AUTH-93 | program | home-rows.md |  |
| AUTH-94 | program | home-rows.md |  |
| PUSH-01 | its part | push store |  |
| PUSH-02 | its part | push store |  |
| PUSH-03 | its part | push store |  |
| PUSH-04 | its part | push store |  |
| PUSH-05 | its part | push store |  |
| PUSH-06 | its part | push store |  |
| PUSH-07 | its part | push store |  |
| PUSH-08 | its part | push store |  |
| PUSH-15 | its part | push store |  |
| PUSH-16 | its part | push.md |  |
| PUSH-17 | its part | push.md |  |
| PUSH-18 | its part | push store |  |
| PUSH-19 | its part | push store |  |
| PUSH-20 | its part | push.md |  |
| PUSH-25 | program | push-join.md |  |
| PUSH-26 | program | push-join.md |  |
| PUSH-27 | program | push-join.md |  |
| PUSH-30 | partly | push-join.md. In Chrome on Android a real push arrived (the human, 2026-12-26). Push service: one arrives in Firefox and on an iPhone | only the human |
| PUSH-31 | its part | push.md |  |
| PUSH-32 | its part | push.md |  |
| PUSH-33 | its part | push.md |  |
| PUSH-34 | its part | push.md |  |
| PUSH-35 | its part | push.md |  |
| PUSH-36 | its part | push.md |  |
| PUSH-37 | its part | push.md |  |
| PUSH-45 | its part | push.md |  |
| PUSH-46 | its part | push.md |  |
| PUSH-47 | its part | push.md |  |
| PUSH-48 | its part | push.md |  |
| PUSH-49 | its part | push.md |  |
| PUSH-50 | its part | push.md |  |
| PUSH-51 | its part | push.md |  |
| PUSH-52 | program | shares-join.md |  |
| PUSH-53 | its part | push.md |  |
| PUSH-54 | its part | push.md |  |
| PUSH-60 | program | push-join.md |  |
| PUSH-61 | its part | push-join.md. The service worker is today's file, unchanged |  |
| PUSH-62 | program | notices.py |  |
| PUSH-63 | its part | push-join.md. The service worker is today's file, unchanged |  |
| PUSH-64 | its part | push-join.md. The service worker is today's file, unchanged |  |
| PUSH-65 | program | push-join.md; the service worker is today's file. Phone (the human, Android with Chrome, 2026-12-26): a tap on a real notice opened the right terminal |  |
| PUSH-70 | program | push-join.md |  |
| PUSH-71 | program | push-join.md |  |
| PUSH-72 | program | push-join.md |  |
| PUSH-73 | its part | settings, part 1 |  |
| PUSH-74 | its part | settings.md |  |
| PUSH-75 | its part | settings.md |  |
| PUSH-76 | its part | settings.md |  |
| PUSH-77 | its part | settings.md |  |
| PUSH-78 | program | settings, part 1. Phone (the human, Android with Chrome, 2026-12-26): Settings upright and sideways |  |
| REL-01 | program | release.md. In the release run of 0.1.0 (2026-12-26) the four programs ran on GitHub's machines: Linux on Intel/AMD and ARM, macOS on Apple silicon and Intel |  |
| REL-02 | its part | release.md |  |
| REL-03 | its part | release.md |  |
| REL-04 | its part | release.md |  |
| REL-05 | its part | release.md |  |
| REL-08 | partly | release.md. GitHub: a release run with a wrong commit. Only linted | only the human |
| REL-09 | its part | release.md |  |
| REL-10 | program | release.md. smoke.sh passed on all four in the release run of 0.1.0 (2026-12-26) |  |
| REL-11 | program | report-ship-both.md. Blood has no check of its own, so `scripts/release/vulnerabilities.py` asks osv.dev and GitHub about the list. It and the other checks pass in `bloodhound.yml` and the release run |  |
| REL-12 | program | release.md. The release run of 0.1.0 (2026-12-26), then `gh attestation verify` on all four files |  |
| REL-13 | program | release.md. The release run of 0.1.0 (2026-12-26) made the draft, with the checksums and notes |  |

### Herdr, terminals and uploads ([herdr.md](herdr.md))

| Row | State | Proof | Left to |
|---|---|---|---|
| TUI-01 | its part | herdr-tui.md |  |
| TUI-02 | program | herdr-rows.md, release.md |  |
| TUI-03 | its part | herdr-tui.md |  |
| TUI-04 | its part | herdr-tui.md |  |
| TUI-05 | its part | herdr-tui.md |  |
| TUI-06 | its part | herdr-tui.md |  |
| TUI-07 | its part | herdr-tui.md |  |
| TUI-08 | its part | herdr-tui.md |  |
| TUI-09 | its part | herdr-tui.md |  |
| TUI-10 | program | herdr-rows.md, release.md |  |
| TUI-11 | its part | herdr-tui.md |  |
| TUI-12 | its part | herdr-tui.md |  |
| TUI-13 | its part | herdr-tui.md |  |
| TUI-14 | its part | herdr-tui.md |  |
| TUI-15 | its part | herdr-tui.md |  |
| TUI-16 | its part | herdr-tui.md |  |
| TUI-17 | its part | herdr-tui.md |  |
| TUI-18 | its part | herdr-tui.md |  |
| TUI-19 | program | shares-rows.md |  |
| TUI-20 | its part | herdr-tui.md |  |
| TUI-21 | its part | herdr-tui.md |  |
| TUI-22 | its part | herdr-tui.md |  |
| TUI-23 | its part | herdr-tui.md |  |
| TUI-24 | its part | herdr-tui.md |  |
| TUI-25 | its part | herdr-tui.md |  |
| TUI-26 | its part | herdr-tui.md |  |
| TUI-27 | its part | herdr-tui.md |  |
| TUI-28 | its part | herdr-tui.md |  |
| TUI-29 | its part | herdr-tui.md |  |
| TUI-30 | its part | herdr-tui.md |  |
| TUI-31 | its part | herdr-tui.md |  |
| TUI-32 | its part | herdr-tui.md |  |
| TUI-33 | its part | herdr-tui.md |  |
| TUI-34 | its part | herdr-tui.md |  |
| TUI-35 | its part | herdr-tui.md |  |
| TUI-36 | its part | herdr-tui.md |  |
| TUI-37 | its part | herdr-tui.md |  |
| CORE-01 | program | herdr-rows.md, release.md |  |
| CORE-02 | its part | herdr.md |  |
| CORE-03 | its part | herdr.md |  |
| CORE-04 | its part | herdr.md |  |
| CORE-05 | program | herdr-rows.md, release.md |  |
| CORE-06 | its part | herdr.md |  |
| CORE-07 | its part | herdr.md |  |
| CORE-08 | its part | herdr.md |  |
| CORE-09 | its part | herdr.md |  |
| CORE-10 | its part | herdr.md |  |
| CORE-11 | its part | herdr.md |  |
| CORE-12 | its part | herdr.md |  |
| CORE-13 | its part | herdr.md |  |
| CORE-14 | its part | herdr.md |  |
| CORE-15 | its part | herdr.md |  |
| CORE-16 | its part | herdr.md |  |
| CORE-17 | its part | herdr.md |  |
| CORE-18 | its part | herdr.md |  |
| CORE-19 | its part | herdr.md |  |
| CORE-20 | its part | herdr.md |  |
| CORE-21 | its part | herdr.md |  |
| CORE-22 | its part | herdr.md |  |
| CORE-23 | its part | herdr.md |  |
| CORE-24 | its part | herdr.md |  |
| CORE-25 | its part | herdr.md |  |
| CORE-26 | its part | herdr.md |  |
| CORE-27 | its part | herdr.md |  |
| CORE-28 | its part | herdr.md |  |
| CORE-29 | its part | herdr.md |  |
| CORE-30 | its part | herdr.md |  |
| CORE-31 | its part | herdr.md |  |
| CORE-32 | its part | herdr.md |  |
| CORE-33 | its part | tickets-wake.md |  |
| CORE-34 | its part | tickets-wake.md |  |
| CORE-35 | its part | herdr.md |  |
| CORE-36 | its part | herdr.md |  |
| CORE-37 | its part | herdr.md |  |
| CORE-38 | its part | herdr.md |  |
| CORE-39 | its part | herdr.md |  |
| CORE-40 | its part | herdr.md |  |
| CORE-41 | its part | herdr.md |  |
| CORE-42 | its part | actions-server.md |  |
| CORE-43 | its part | actions-server.md |  |
| CORE-44 | its part | actions-server.md |  |
| CORE-45 | program | actions-join.md: side.go over HTTP. An app that can't be started: by tests |  |
| CORE-46 | program | run: window.py |  |
| HOME-01 | program | shares-join.md |  |
| HOME-02 | program | run: joined.py |  |
| HOME-03 | program | run: joined.py |  |
| HOME-04 | program | run: joined.py |  |
| HOME-05 | program | run: joined.py |  |
| HOME-06 | program | herdr-rows.md, release.md |  |
| HOME-07 | its part | herdr.md |  |
| HOME-08 | program | run: joined.py |  |
| HOME-09 | program | herdr-rows.md, release.md |  |
| HOME-10 | program | run: joined.py |  |
| HOME-11 | program | run: signed_in.py |  |
| HOME-12 | program | tickets-rows.md |  |
| HOME-13 | program | tickets-rows.md |  |
| HOME-14 | program | tickets-rows.md |  |
| TERM-01 | program | run: joined.py |  |
| TERM-02 | program | run: joined.py |  |
| TERM-03 | program | run: two faults at once |  |
| TERM-04 | its part | core tests |  |
| TERM-05 | its part | herdr.md |  |
| TERM-06 | difference | herdr.md, squeeze. Output goes to this version's page as binary messages: difference 15. A page that doesn't ask for them gets exactly today's |  |
| TERM-07 | program | run: joined.py |  |
| TERM-08 | difference | herdr-tui.md, squeeze. The same checks, but only a page that doesn't ask for bytes gets Herdr's own line: difference 15 |  |
| TERM-09 | its part | herdr-tui.md |  |
| TERM-10 | program | run: joined.py |  |
| TERM-11 | program | last-term.md. rows.py pipes: with no free file places left, both programs say the same three texts | |
| TERM-12 | its part | herdr.md |  |
| TERM-13 | program | herdr-rows.md, release.md |  |
| TERM-14 | program | herdr-rows.md, release.md |  |
| TERM-15 | program | run: signed_in.py |  |
| TERM-16 | program | run: joined.py |  |
| TERM-17 | program | run: joined.py |  |
| TERM-18 | program | run: joined.py |  |
| TERM-19 | its part | herdr.md |  |
| TERM-20 | its part | herdr.md |  |
| TERM-21 | its part | herdr.md |  |
| TERM-22 | program | run: joined.py |  |
| TERM-23 | its part | herdr-tui.md |  |
| TERM-24 | its part | herdr-tui.md |  |
| TERM-25 | its part | herdr.md |  |
| TERM-26 | its part | herdr.md |  |
| TERM-27 | its part | herdr.md |  |
| TERM-28 | its part | herdr.md |  |
| TERM-29 | program | run: joined.py |  |
| TERM-30 | its part | herdr-tui.md |  |
| TERM-31 | program | run: joined.py |  |
| TERM-32 | its part | core tests |  |
| TERM-33 | its part | herdr.md |  |
| TERM-34 | its part | core tests |  |
| TERM-35 | its part | herdr.md |  |
| TERM-36 | its part | herdr-tui.md |  |
| WORK-01 | program | herdr-last-rows.md, actions-join.md |  |
| WORK-02 | program | actions-join.md: side.go over HTTP |  |
| WORK-03 | program | actions-join.md: side.go over HTTP. That the two Herdrs don't block each other: by tests |  |
| WORK-04 | program | herdr-last-rows.md, actions-join.md |  |
| WORK-05 | its part | actions-server.md |  |
| WORK-06 | program | actions-join.md: side.go over HTTP |  |
| WORK-07 | program | actions-join.md: side.go over HTTP |  |
| WORK-08 | program | actions-join.md: side.go over HTTP |  |
| WORK-09 | program | actions-join.md: side.go over HTTP |  |
| WORK-10 | program | actions-join.md: side.go over HTTP. A change that Herdr accepts and then doesn't show: by tests |  |
| WORK-11 | program | actions-join.md: side.go over HTTP |  |
| WORK-12 | its part | actions-server.md |  |
| WORK-13 | program | actions-join.md: side.go over HTTP |  |
| WORK-14 | program | actions-join.md: side.go over HTTP |  |
| WORK-15 | program | actions-join.md: side.go over HTTP. Without a home folder: by tests |  |
| WORK-16 | program | actions-join.md: side.go over HTTP |  |
| WORK-17 | program | actions-join.md: side.go over HTTP |  |
| WORK-18 | program | actions-join.md: side.go over HTTP |  |
| WORK-19 | program | actions-join.md: side.go over HTTP. Without the app: by tests |  |
| WORK-20 | program | herdr-last-rows.md, actions-join.md |  |
| WORK-21 | program | actions-join.md: side.go over HTTP |  |
| WORK-22 | program | actions-join.md: side.go over HTTP |  |
| WORK-23 | program | actions-join.md: side.go over HTTP |  |
| WORK-24 | program | actions-join.md: side.go over HTTP. The 5 s running out: by tests |  |
| WORK-25 | program | actions-join.md: side.go over HTTP |  |
| WORK-26 | program | actions-join.md: side.go over HTTP |  |
| UP-01 | program | shares-rows.md |  |
| UP-02 | program | shares-rows.md |  |
| UP-03 | program | shares-rows.md |  |
| UP-04 | program | shares-rows.md |  |
| UP-05 | program | shares-rows.md. A body that stops arriving gets 409, as today; the row says 400 |  |
| UP-06 | program | shares-rows.md |  |
| UP-07 | program | shares-rows.md |  |
| UP-08 | program | shares-rows.md |  |
| UP-09 | program | shares-rows.md |  |
| UP-10 | program | shares-rows.md |  |
| UP-11 | program | shares-rows.md |  |
| UP-12 | program | shares-rows.md |  |
| UP-13 | program | shares-rows.md |  |
| UP-14 | program | shares-rows.md |  |
| UP-15 | program | shares-rows.md |  |
| UP-16 | program | shares-rows.md |  |
| UP-17 | program | shares-rows.md |  |
| UP-18 | program | shares-rows.md |  |
| UP-19 | program | shares-rows.md. Linux only |  |
| UP-20 | program | shares-rows.md. Another owner of the folder needs a second user |  |
| UP-21 | program | shares-rows.md. Names and modes; the order of the syncs only read |  |
| UP-22 | program | shares-rows.md |  |
| UP-23 | program | shares-rows.md |  |
| UP-24 | program | shares-rows.md |  |
| UP-25 | program | shares-rows.md. Sends side by side only in the store's tests |  |

### Shared files, tickets and projects ([tickets.md](tickets.md))

| Row | State | Proof | Left to |
|---|---|---|---|
| SHARE-01 | program | shares-join.md |  |
| SHARE-02 | its part | files, first report |  |
| SHARE-03 | its part | files, first report |  |
| SHARE-04 | its part | files, first report |  |
| SHARE-05 | its part | files, first report |  |
| SHARE-06 | its part | files, first report |  |
| SHARE-07 | its part | files, first report |  |
| SHARE-08 | its part | files, first report |  |
| SHARE-09 | its part | files, first report |  |
| SHARE-10 | its part | files, first report |  |
| SHARE-11 | its part | files, first report |  |
| SHARE-12 | program | herdr-rows.md, release.md |  |
| SHARE-13 | program | run: commands.py. The lines in Settings: day.py |  |
| SHARE-14 | its part | files, first report |  |
| SHARE-15 | its part | files, first report |  |
| SHARE-16 | program | shares-rows.md |  |
| SHARE-17 | program | herdr-rows.md, release.md |  |
| SHARE-18 | its part | files, first report |  |
| SHARE-19 | its part | files, first report |  |
| SHARE-20 | its part | files, first report |  |
| SHARE-21 | its part | files, first report |  |
| SHARE-22 | its part | files, first report |  |
| SHARE-23 | its part | files, first report |  |
| SHARE-24 | its part | files, first report |  |
| SHARE-25 | its part | files, first report |  |
| SHARE-26 | its part | files, first report |  |
| SHARE-27 | program | shares-join.md |  |
| SHARE-28 | its part | files, first report |  |
| SHARE-29 | its part | files, first report |  |
| SHARE-30 | its part | files, first report |  |
| SHARE-31 | its part | files, first report |  |
| SHARE-32 | its part | files, first report |  |
| SHARE-33 | program | shares-join.md |  |
| SHARE-34 | its part | files, first report |  |
| SHARE-35 | its part | files, first report |  |
| SHARE-36 | its part | files, first report |  |
| SHARE-37 | program | shares-join.md |  |
| SHARE-38 | its part | files, first report |  |
| SHARE-39 | its part | files, first report |  |
| SHARE-40 | its part | files, first report |  |
| SHARE-41 | its part | files, first report |  |
| SHARE-42 | program | herdr-rows.md, release.md. 25 kills during shares; the order of fsync only read in the code |  |
| SHARE-43 | program | herdr-rows.md, release.md. 25 kills during shares; the order of fsync only read in the code |  |
| SHARE-44 | its part | files, first report |  |
| SHARE-45 | its part | files, first report |  |
| SHARE-46 | its part | files, first report |  |
| SHARE-47 | its part | files, first report |  |
| SHARE-48 | its part | files, first report |  |
| SHARE-49 | its part | files, first report |  |
| SHARE-50 | its part | files, first report |  |
| SHARE-51 | its part | files, first report |  |
| SHARE-52 | its part | files, first report |  |
| SHARE-53 | its part | files, first report |  |
| SHARE-54 | its part | files, first report |  |
| SHARE-55 | program | shares-join.md |  |
| SHARE-56 | program | shares-join.md |  |
| SHARE-57 | its part | core tests |  |
| SHARE-58 | program | shares-join.md |  |
| SHARE-59 | program | shares-join.md |  |
| SHARE-60 | program | shares-join.md |  |
| SHARE-61 | program | shares-join.md |  |
| SHARE-62 | program | shares-join.md |  |
| SHARE-63 | program | shares-join.md |  |
| SHARE-64 | program | shares-join.md |  |
| SHARE-65 | program | shares-join.md |  |
| SHARE-66 | program | shares-join.md |  |
| SHARE-67 | its part | core tests |  |
| SHARE-68 | its part | core tests |  |
| SHARE-69 | program | shares-join.md |  |
| TICK-01 | program | tickets-rows.md |  |
| TICK-02 | program | tickets-rows.md |  |
| TICK-03 | program | tickets-rows.md |  |
| TICK-04 | program | tickets-rows.md |  |
| TICK-05 | program | tickets-rows.md |  |
| TICK-06 | program | tickets-rows.md |  |
| TICK-07 | program | tickets-rows.md |  |
| TICK-08 | program | tickets-rows.md |  |
| TICK-09 | program | tickets-rows.md |  |
| TICK-10 | program | tickets-rows.md |  |
| TICK-11 | program | tickets-rows.md |  |
| TICK-12 | program | tickets-rows.md |  |
| TICK-13 | program | tickets-rows.md |  |
| TICK-14 | program | tickets-rows.md |  |
| TICK-15 | program | tickets-rows.md |  |
| TICK-16 | program | tickets-rows.md |  |
| TICK-17 | program | tickets-rows.md |  |
| TICK-18 | program | tickets-rows.md |  |
| TICK-19 | program | tickets-rows.md |  |
| TICK-20 | program | tickets-rows.md |  |
| TICK-21 | program | tickets-rows.md |  |
| TICK-22 | program | tickets-rows.md |  |
| TICK-23 | program | tickets-rows.md |  |
| TICK-24 | program | tickets-rows.md |  |
| TICK-25 | program | tickets-rows.md |  |
| TICK-26 | program | tickets-rows.md |  |
| TICK-27 | program | tickets-rows.md |  |
| TICK-28 | program | tickets-rows.md |  |
| TICK-29 | program | tickets-rows.md |  |
| TICK-30 | program | tickets-rows.md |  |
| TICK-31 | program | tickets-rows.md |  |
| TICK-32 | program | tickets-rows.md |  |
| TICK-33 | program | tickets-rows.md |  |
| TICK-34 | program | tickets-rows.md |  |
| TICK-35 | program | tickets-rows.md |  |
| TICK-36 | program | tickets-rows.md |  |
| TICK-37 | program | tickets-rows.md |  |
| TICK-38 | program | tickets-rows.md |  |
| TICK-39 | program | tickets-rows.md |  |
| TICK-40 | program | tickets-rows.md |  |
| TICK-41 | program | tickets-rows.md |  |
| TICK-42 | program | tickets-rows.md |  |
| TICK-43 | program | tickets-rows.md |  |
| TICK-44 | program | tickets-rows.md |  |
| TICK-45 | program | tickets-rows.md |  |
| TICK-46 | program | tickets-rows.md |  |
| TICK-47 | program | tickets-rows.md |  |
| TICK-48 | program | tickets-rows.md |  |
| TICK-49 | program | tickets-rows.md |  |
| TICK-50 | program | tickets-rows.md |  |
| TICK-51 | program | tickets-rows.md |  |
| TICK-52 | program | tickets-rows.md |  |
| TICK-53 | program | tickets-rows.md |  |
| TICK-54 | program | tickets-rows.md |  |
| TICK-55 | program | tickets-rows.md |  |
| TICK-56 | program | tickets-rows.md |  |
| TICK-57 | program | tickets-rows.md |  |
| TICK-58 | program | tickets-rows.md |  |
| TICK-59 | program | tickets-rows.md |  |
| TICK-60 | program | tickets-rows.md |  |
| TICK-61 | program | tickets-rows.md |  |
| TICK-62 | program | tickets-rows.md |  |
| TICK-63 | program | tickets-rows.md |  |
| TICK-64 | program | tickets-rows.md |  |
| TICK-65 | program | tickets-rows.md |  |
| TICK-66 | program | tickets-rows.md |  |
| TICK-67 | program | tickets-rows.md |  |
| TICK-68 | program | tickets-rows.md |  |
| TICK-69 | program | tickets-rows.md |  |
| TICK-70 | program | tickets-rows.md |  |
| TICK-71 | program | tickets-rows.md |  |
| TICK-72 | program | tickets-rows.md |  |
| TICK-73 | program | tickets-rows.md |  |
| TICK-74 | program | tickets-rows.md |  |
| TICK-75 | program | tickets-rows.md |  |
| TICK-76 | program | tickets-rows.md |  |
| TICK-77 | program | last-tick.md. tickets.py: waking and assigning switched off, and the other four endings, while Herdr Core holds the line back | |
| TICK-78 | program | tickets-rows.md |  |
| TICK-79 | program | tickets-rows.md |  |
| TICK-80 | program | tickets-rows.md |  |
| TICK-81 | program | tickets-rows.md |  |
| TICK-82 | program | tickets-rows.md |  |
| TICK-83 | program | tickets-rows.md |  |
| TICK-84 | program | tickets-rows.md |  |
| TICK-85 | program | tickets-rows.md |  |
| TICK-86 | program | tickets-rows.md |  |
| TICK-87 | program | tickets-rows.md |  |
| TICK-88 | program | tickets-rows.md |  |
| TICK-89 | program | tickets-rows.md |  |
| PROJ-01 | program | tickets-rows.md |  |
| PROJ-02 | program | tickets-rows.md |  |
| PROJ-03 | program | tickets-rows.md |  |
| PROJ-04 | program | tickets-rows.md |  |
| PROJ-05 | program | tickets-rows.md |  |
| PROJ-06 | program | tickets-rows.md |  |
| PROJ-07 | program | tickets-rows.md |  |
| PROJ-08 | program | tickets-rows.md |  |
| PROJ-09 | program | tickets-rows.md |  |
| PROJ-10 | program | tickets-rows.md |  |
| PROJ-11 | its part | tickets-rows.md. Only by its tests; it can't be told apart from outside |  |
| PROJ-12 | program | tickets-rows.md |  |
| PROJ-13 | program | tickets-rows.md |  |
| PROJ-14 | program | tickets-rows.md |  |
| PROJ-15 | program | tickets-rows.md |  |
| PROJ-16 | program | tickets-rows.md |  |
| PROJ-17 | program | tickets-rows.md |  |
| PROJ-18 | program | tickets-rows.md |  |
| PROJ-19 | program | tickets-rows.md |  |
| PROJ-20 | program | tickets-rows.md |  |

### Page, Home and looks ([home.md](home.md))

| Row | State | Proof | Left to |
|---|---|---|---|
| SHELL-01 | difference | home-review-1.md. Names its own files and WebAssembly (D4); the rest is the same |  |
| SHELL-02 | program | home-rows.md |  |
| SHELL-03 | difference | home-rows.md. The sheets and the notice are in one element, #over, with the same order on the screen |  |
| SHELL-04 | program | home-rows.md |  |
| SHELL-05 | difference | home-review-1.md. Names its own files and WebAssembly (D4); the rest is the same |  |
| SHELL-06 | program | home-rows.md |  |
| SHELL-07 | program | home-rows.md |  |
| SHELL-08 | program | home-rows.md |  |
| SHELL-09 | program | home-rows.md |  |
| SHELL-10 | program | home-rows.md |  |
| SHELL-11 | program | home-rows.md |  |
| SHELL-12 | program | home-rows.md |  |
| SHELL-13 | program | home-rows.md |  |
| SHELL-14 | program | home-rows.md |  |
| SHELL-15 | program | home-rows.md |  |
| SHELL-16 | program | home-rows.md |  |
| SHELL-17 | program | home-rows.md |  |
| SHELL-18 | program | home-rows.md |  |
| SHELL-19 | program | home-rows.md |  |
| SHELL-20 | program | home-rows.md |  |
| SHELL-21 | program | home-rows.md |  |
| SHELL-22 | program | home-rows.md |  |
| SHELL-23 | program | home-rows.md |  |
| SHELL-24 | program | shares-rows.md: shares.py |  |
| SHELL-25 | program | home-rows.md |  |
| SHELL-26 | program | home-rows.md |  |
| SHELL-27 | program | home-rows.md |  |
| SHELL-28 | program | home-rows.md |  |
| SHELL-29 | program | home-rows.md |  |
| SHELL-30 | program | home-rows.md |  |
| SHELL-31 | program | home-rows.md |  |
| SHELL-32 | program | home-rows.md |  |
| SHELL-33 | program | home-rows.md |  |
| SHELL-34 | program | home-rows.md |  |
| SHELL-35 | program | home-rows.md |  |
| SHELL-36 | program | home-rows.md |  |
| SHELL-37 | program | home-rows.md |  |
| SHELL-38 | program | home-rows.md |  |
| SHELL-39 | program | home-rows.md |  |
| SHELL-40 | program | home-rows.md |  |
| SHELL-41 | program | shares-rows.md |  |
| SHELL-42 | program | home-rows.md |  |
| SHELL-43 | its part | shared-page.md, shared-page-2.md |  |
| SHELL-44 | program | home-rows.md |  |
| SHELL-45 | program | home-rows.md |  |
| SHELL-46 | program | home-rows.md |  |
| SHELL-47 | program | home-rows.md |  |
| SHELL-48 | difference | one-terminal. The setting is gone: difference 5 |  |
| SHELL-49 | program | home-rows.md |  |
| SHELL-50 | program | home-rows.md |  |
| SHELL-51 | its part | shared-page.md, shared-page-2.md |  |
| SHELL-52 | program | home-rows.md |  |
| SHELL-53 | program | home-rows.md |  |
| SHELL-54 | program | home-rows.md |  |
| SHELL-55 | program | home-rows.md |  |
| SHELL-56 | program | home-rows.md |  |
| SHELL-57 | program | home-rows.md |  |
| SHELL-58 | program | home-rows.md |  |
| SHELL-59 | program | home-rows.md |  |
| HOMEUI-01 | program | home-rows.md |  |
| HOMEUI-02 | program | home-rows.md |  |
| HOMEUI-03 | program | home-rows.md |  |
| HOMEUI-04 | program | home-rows.md |  |
| HOMEUI-05 | program | home-rows.md |  |
| HOMEUI-06 | program | home-rows.md |  |
| HOMEUI-07 | program | home-rows.md |  |
| HOMEUI-08 | program | home-rows.md |  |
| HOMEUI-09 | program | home-rows.md |  |
| HOMEUI-10 | program | home-rows.md |  |
| HOMEUI-11 | program | home-rows.md |  |
| HOMEUI-12 | program | home-rows.md |  |
| HOMEUI-13 | program | home-rows.md |  |
| HOMEUI-14 | program | home-rows.md |  |
| HOMEUI-15 | program | home-rows.md |  |
| HOMEUI-16 | program | home-rows.md |  |
| HOMEUI-17 | program | home-rows.md |  |
| HOMEUI-18 | program | home-rows.md |  |
| HOMEUI-19 | program | home-rows.md |  |
| HOMEUI-20 | program | home-rows.md |  |
| HOMEUI-21 | program | home-rows.md |  |
| HOMEUI-22 | program | home-rows.md |  |
| HOMEUI-23 | program | home-rows.md |  |
| HOMEUI-24 | program | home-rows.md |  |
| HOMEUI-25 | program | home-rows.md |  |
| HOMEUI-26 | program | home-rows.md |  |
| HOMEUI-27 | program | home-rows.md |  |
| HOMEUI-28 | program | home-rows.md |  |
| HOMEUI-29 | program | home-rows.md |  |
| HOMEUI-30 | program | home-rows.md |  |
| HOMEUI-31 | program | home-rows.md |  |
| HOMEUI-32 | program | home-rows.md |  |
| HOMEUI-33 | program | home-rows.md |  |
| HOMEUI-34 | program | home-rows.md |  |
| HOMEUI-35 | program | home-rows.md |  |
| HOMEUI-36 | program | home-rows.md |  |
| HOMEUI-37 | program | home-rows.md |  |
| HOMEUI-38 | program | home-rows.md |  |
| HOMEUI-39 | program | home-rows.md |  |
| HOMEUI-40 | program | home-rows.md |  |
| HOMEUI-41 | program | home-rows.md |  |
| HOMEUI-42 | program | home-rows.md |  |
| HOMEUI-43 | program | home-rows.md |  |
| HOMEUI-44 | program | home-rows.md |  |
| HOMEUI-45 | program | home-rows.md |  |
| HOMEUI-46 | program | home-rows.md |  |
| HOMEUI-47 | program | home-rows.md |  |
| HOMEUI-48 | program | home-rows.md |  |
| HOMEUI-49 | program | home-rows.md |  |
| HOMEUI-50 | program | home-rows.md |  |
| HOMEUI-51 | program | home-rows.md |  |
| HOMEUI-52 | program | home-rows.md |  |
| HOMEUI-53 | program | home-rows.md |  |
| HOMEUI-54 | program | home-rows.md |  |
| HOMEUI-55 | program | home-rows.md |  |
| ACT-01 | its part | actions-page.md |  |
| ACT-02 | its part | actions-page.md |  |
| ACT-03 | its part | actions-page.md |  |
| ACT-04 | program | actions-join.md: actions.py |  |
| ACT-05 | program | herdr-last-rows.md, actions-join.md |  |
| ACT-06 | its part | actions-page.md |  |
| ACT-07 | its part | actions-page.md |  |
| ACT-08 | its part | actions-page.md |  |
| ACT-09 | program | actions-join.md: actions.py |  |
| ACT-10 | its part | actions-page.md |  |
| ACT-11 | its part | actions-page.md |  |
| ACT-12 | its part | actions-page.md |  |
| ACT-13 | its part | actions-page.md |  |
| ACT-14 | its part | actions-page.md |  |
| ACT-15 | its part | actions-page.md |  |
| ACT-16 | program | whole-check.md, home-rows.md |  |
| ACT-17 | program | actions-join.md: actions.py. The field's first text: day.py |  |
| ACT-18 | its part | actions-page.md |  |
| ACT-19 | program | actions-join.md: actions.py. A blank branch: by tests |  |
| ACT-20 | program | actions-join.md: actions.py |  |
| ACT-21 | program | actions-join.md: actions.py |  |
| ACT-22 | program | actions-join.md: actions.py |  |
| ACT-23 | program | actions-join.md: actions.py |  |
| ACT-24 | program | actions-join.md: actions.py. An answer without a terminal: by tests |  |
| ACT-25 | program | actions-join.md: actions.py. Below: only as a request |  |
| ACT-26 | program | actions-join.md: actions.py |  |
| ACT-27 | program | actions-join.md: actions.py |  |
| ACT-28 | its part | actions-page.md |  |
| ACT-29 | program | actions-join.md: actions.py |  |
| ACT-30 | its part | actions-page.md |  |
| ACT-31 | its part | actions-page.md |  |
| LOOK-01 | program | home-rows.md |  |
| LOOK-02 | program | home-rows.md |  |
| LOOK-03 | program | home-rows.md |  |
| LOOK-04 | program | home-rows.md |  |
| LOOK-05 | program | home-rows.md |  |
| LOOK-06 | program | home-rows.md |  |
| LOOK-07 | program | home-rows.md |  |
| LOOK-08 | program | home-rows.md |  |
| LOOK-09 | program | home-rows.md |  |
| LOOK-10 | program | home-rows.md |  |
| LOOK-11 | program | home-rows.md |  |
| LOOK-12 | program | home-rows.md |  |
| LOOK-13 | program | home-rows.md |  |
| LOOK-14 | program | home-rows.md |  |
| LOOK-15 | program | home-rows.md |  |
| LOOK-16 | program | home-rows.md |  |
| LOOK-17 | program | home-rows.md |  |
| LOOK-18 | program | home-rows.md |  |
| LOOK-19 | program | home-rows.md |  |
| LOOK-20 | program | home-rows.md |  |
| LOOK-21 | program | home-rows.md |  |
| LOOK-22 | program | home-rows.md |  |
| LOOK-23 | program | home-rows.md |  |
| LOOK-24 | program | home-rows.md |  |
| LOOK-25 | program | home-rows.md |  |
| LOOK-26 | program | home-rows.md |  |
| LOOK-27 | program | home-rows.md |  |
| LOOK-28 | program | home-rows.md |  |
| LOOK-29 | program | whole-check.md, home-rows.md |  |
| LOOK-30 | its part | one-terminal. Set in `view.js`; looked at, not compared dot by dot |  |
| LOOK-31 | its part | themes.md |  |
| LOOK-32 | program | home-rows.md |  |
| LOOK-33 | program | home-rows.md |  |
| LOOK-34 | program | home-rows.md |  |
| LOOK-35 | difference | one-terminal. Rows of the terminal, not xterm's |  |
| LOOK-36 | program | home-rows.md |  |
| LOOK-37 | program | home-rows.md |  |
| LOOK-38 | program | home-rows.md |  |
| LOOK-39 | program | home-rows.md |  |
| LOOK-40 | program | home-rows.md |  |
| LOOK-41 | program | home.md. Emulated it matches. Phone (the human, Android with Chrome, 2026-12-26): large system text looks right |  |
| LOOK-42 | partly | home.md. Phone: buttons and fields under a finger. Emulated the sizes match | only the human |
| LOOK-43 | program | home-rows.md |  |
| LOOK-44 | program | home-rows.md |  |
| LOOK-45 | program | home-rows.md |  |
| LOOK-46 | program | home-rows.md |  |
| LOOK-47 | program | home-rows.md |  |
| LOOK-48 | program | home-rows.md |  |
| LOOK-49 | program | home-rows.md |  |
| LOOK-50 | partly | home.md. Phone: address bar scrolled away, keyboard open | only the human |
| LOOK-51 | partly | home.md. Phone: scrolling past the end of a panel | only the human |
| LOOK-52 | program | home-rows.md |  |
| LOOK-53 | program | home-rows.md |  |
| LOOK-54 | program | whole-check.md, home-rows.md |  |

### Terminal page, Reader and ticket pages ([terminal.md](terminal.md))

| Row | State | Proof | Left to |
|---|---|---|---|
| FULL-01 | difference | one-terminal. D6 and the human: bloodterm |  |
| FULL-02 | its part | one-terminal. Set in `view.js`; looked at, not compared dot by dot |  |
| FULL-03 | difference | one-terminal. Alt+click doesn't move the cursor. The rest looked at |  |
| FULL-04 | difference | 50,000 lines, for an agent's long conversation on a phone. The rest: one-terminal, with both Herdrs. The columns: FULL-18 |  |
| FULL-05 | its part | one-terminal. bloodterm waits for the fonts, since 0.3.3 at most 300 ms; `app/check/terminal.py` with a late font |  |
| FULL-06 | its part | one-terminal |  |
| FULL-07 | its part | one-terminal |  |
| FULL-08 | its part | one-terminal. Set in `view.js`; looked at, not compared dot by dot |  |
| FULL-09 | its part | one-terminal. Set in `view.js`; looked at, not compared dot by dot |  |
| FULL-10 | its part | one-terminal. Set in `view.js`; looked at, not compared dot by dot |  |
| FULL-11 | its part | bloodterm-view.md, side by side by eye |  |
| FULL-12 | difference | one-terminal. bloodterm's own widths, D6 |  |
| FULL-13 | its part | `app/check/terminal.py`, also after a program resets the terminal. Not compared dot by dot |  |
| FULL-14 | program | one-terminal, with a cut connection |  |
| FULL-15 | its part | bloodterm-03: a page busy with output, in Chromium |  |
| FULL-16 | program | one-terminal |  |
| FULL-17 | program | one-terminal, 39 questions beside today's, with both Herdrs. More answers: difference 9 |  |
| FULL-18 | difference | one-terminal. The cells are a little narrower: more columns |  |
| FULL-19 | program | one-terminal |  |
| FULL-20 | program | one-terminal |  |
| FULL-21 | its part | one-terminal. The safe area only in the styles |  |
| FULL-22 | program | one-terminal |  |
| FULL-23 | program | one-terminal, message.py. Phone (the human, Android with Chrome, 2026-12-26): the last rows stay in view with the message box open |  |
| FULL-24 | program | one-terminal, keyboard.py. Phone (the human, Android with Chrome, 2026-12-26): the key bar sits above the open keyboard |  |
| FULL-25 | its part | one-terminal. A word and Copy in the whole program; the rest read in bloodterm's source |  |
| FULL-26 | its part | one-terminal. A word and Copy in the whole program; the rest read in bloodterm's source |  |
| FULL-27 | its part | one-terminal. A word and Copy in the whole program; the rest read in bloodterm's source |  |
| FULL-28 | its part | one-terminal. A word and Copy in the whole program; the rest read in bloodterm's source |  |
| FULL-29 | program | one-terminal |  |
| FULL-30 | program | one-terminal |  |
| FULL-31 | program | one-terminal |  |
| FULL-32 | difference | one-terminal. Needs no control and sends nothing, as today, but moves by dots |  |
| FULL-33 | difference | one-terminal. Difference 3 |  |
| FULL-34 | difference | one-terminal. Difference 4 |  |
| FULL-35 | program | one-terminal |  |
| FULL-36 | difference | one-terminal. The browser moves it, sideways and up; the order of area and history is its own |  |
| FULL-37 | program | one-terminal |  |
| FULL-38 | program | one-terminal |  |
| FULL-39 | program | one-terminal |  |
| FULL-40 | difference | one-terminal. Difference 2. Other schemes are no links, as today |  |
| FULL-41 | difference | one-terminal. Difference 1. On a computer as today |  |
| FULL-42 | program | one-terminal, on a computer |  |
| FULL-43 | program | one-terminal |  |
| FULL-44 | program | one-terminal |  |
| FULL-45 | program | one-terminal |  |
| FULL-46 | its part | one-terminal. A word and Copy in the whole program; the rest read in bloodterm's source |  |
| FULL-47 | program | one-terminal |  |
| FULL-48 | partly | one-terminal in Chromium. Phone: Japanese input, and Gboard again. With the new terminal nothing was tried on one | only the human |
| FULL-49 | program | one-terminal in Chromium and Firefox. Phone (the human, Android with Chrome, 2026-12-26): swipe typing, an emoji, a suggested word and dictation |  |
| FULL-50 | program | one-terminal |  |
| FULL-51 | its part | reader.md |  |
| FULL-52 | difference | one-terminal. The setting is gone: difference 5 |  |
| FULL-53 | difference | one-terminal. Difference 5 |  |
| FULL-54 | partly | one-terminal, difference 5. Screen reader: Orca or NVDA while `ls` runs | only the human |
| FULL-55 | its part | home-review-1.md |  |
| FULL-56 | its part | home-review-1.md |  |
| FULL-57 | program | side by side, Chromium and Firefox |  |
| FULL-58 | program | side by side, Chromium and Firefox. And shared-page-2.md for the dot and the notice |  |
| FULL-59 | program | side by side, Chromium and Firefox |  |
| FULL-60 | its part | shared-page.md, shared-page-2.md |  |
| FULL-61 | its part | home-review-1.md |  |
| FULL-62 | its part | home-review-1.md |  |
| FULL-63 | program | one-terminal |  |
| FULL-64 | program | one-terminal |  |
| FULL-65 | its part | home-review-1.md |  |
| FULL-66 | program | side by side, Chromium and Firefox |  |
| FULL-67 | its part | home-review-1.md |  |
| FULL-68 | its part | home-review-1.md |  |
| FULL-69 | difference | home-review-1.md. ODD-56: the browser refuses close code 1002, so the connection stays open, as today in fact. Output as bytes has the same rules: difference 15 |  |
| FULL-70 | its part | home-review-1.md |  |
| FULL-71 | its part | home-review-1.md |  |
| READ-01 | program | side by side, Chromium and Firefox |  |
| READ-02 | its part | reader.md |  |
| READ-03 | its part | reader.md |  |
| READ-04 | its part | reader.md |  |
| READ-05 | program | side by side, Chromium and Firefox |  |
| READ-06 | its part | reader.md |  |
| READ-07 | its part | reader.md |  |
| READ-08 | program | side by side, Chromium and Firefox. The selection by tests |  |
| READ-09 | program | side by side, Chromium and Firefox |  |
| READ-10 | program | side by side, Chromium and Firefox |  |
| READ-11 | program | side by side, Chromium and Firefox |  |
| READ-12 | program | side by side, Chromium and Firefox |  |
| READ-13 | program | side by side, Chromium and Firefox |  |
| READ-14 | program | side by side, Chromium and Firefox |  |
| READ-15 | program | side by side, Chromium and Firefox |  |
| READ-16 | program | side by side, Chromium and Firefox |  |
| READ-17 | program | side by side, Chromium and Firefox |  |
| READ-18 | program | side by side, Chromium and Firefox |  |
| READ-19 | program | side by side, Chromium and Firefox |  |
| READ-20 | program | side by side, Chromium and Firefox |  |
| READ-21 | program | side by side, Chromium and Firefox |  |
| READ-22 | program | side by side, Chromium and Firefox. The other person was the test's |  |
| READ-23 | program | side by side, Chromium and Firefox |  |
| READ-24 | program | side by side, Chromium and Firefox |  |
| READ-25 | its part | shared-page.md, shared-page-2.md. Ask for a file is missing |  |
| KEYS-01 | difference | message-box.md, paperclip.md. Decided by the human: Message in both views, and Attach files beside it in the terminal. Shorter names: difference 14 |  |
| KEYS-02 | difference | keys. Tab is one of the defaults: difference 14. The rest is the same |  |
| KEYS-03 | program | side by side, Chromium and Firefox |  |
| KEYS-04 | program | side by side, Chromium and Firefox |  |
| KEYS-05 | program | side by side, Chromium and Firefox |  |
| KEYS-06 | program | side by side, Chromium and Firefox |  |
| KEYS-07 | difference | side by side, Chromium and Firefox. Called Keys: difference 14. The rest is the same |  |
| KEYS-08 | program | side by side, Chromium and Firefox |  |
| KEYS-09 | program | side by side, Chromium and Firefox |  |
| KEYS-10 | program | side by side, Chromium and Firefox |  |
| KEYS-11 | its part | keys |  |
| KEYS-12 | program | side by side, Chromium and Firefox |  |
| KEYS-13 | program | side by side, Chromium and Firefox |  |
| KEYS-14 | program | side by side, Chromium and Firefox |  |
| KEYS-15 | program | side by side, Chromium and Firefox |  |
| KEYS-16 | program | side by side, Chromium and Firefox |  |
| KEYS-17 | program | side by side, Chromium and Firefox |  |
| KEYS-18 | program | side by side, Chromium and Firefox |  |
| FILES-01 | program | side by side, Chromium and Firefox |  |
| FILES-02 | program | side by side, Chromium and Firefox |  |
| FILES-03 | program | side by side, Chromium and Firefox |  |
| FILES-04 | program | side by side, Chromium and Firefox |  |
| FILES-05 | difference | message-box.md. Decided by the human: Message in both views |  |
| FILES-06 | program | side by side, Chromium and Firefox |  |
| FILES-07 | program | side by side, Chromium and Firefox |  |
| FILES-08 | its part | attaching files |  |
| FILES-09 | program | side by side, Chromium and Firefox |  |
| FILES-10 | program | side by side, Chromium and Firefox |  |
| FILES-11 | its part | attaching files |  |
| FILES-12 | its part | attaching files |  |
| SHUI-01 | its part | shared-page.md, shared-page-2.md |  |
| SHUI-02 | its part | shared-page.md, shared-page-2.md |  |
| SHUI-03 | program | last-rows.md. shares.py: pictures over 4 MiB, one with a small version, one without, one broken | |
| SHUI-04 | program | last-rows.md. shares.py: more than ten files were in the browser's cache, none after "Delete all" | |
| SHUI-05 | its part | shared-page.md, shared-page-2.md |  |
| SHUI-06 | its part | shared-page.md, shared-page-2.md |  |
| SHUI-07 | program | last-rows.md. shares.py: each Herdr is named while Home shows the other one | |
| SHUI-08 | program | last-rows.md. shares.py, computer size: the page's clock put forward, the times moved on at 30 s and not before | |
| SHUI-09 | its part | shared-page.md, shared-page-2.md |  |
| SHUI-10 | its part | shared-page.md, shared-page-2.md |  |
| SHUI-11 | its part | shared-page.md, shared-page-2.md |  |
| SHUI-12 | program | last-rows.md. shares.py: the accessibility tree of the views, the same in both | |
| SHUI-13 | its part | shared-page.md, shared-page-2.md |  |
| SHUI-14 | program | shares-rows.md: shares.py |  |
| SHUI-15 | program | last-rows.md. shares.py, computer size: the whole way with the keyboard only | |
| SHUI-16 | its part | shared-page.md, shared-page-2.md |  |
| SHUI-17 | its part | shared-page.md, shared-page-2.md |  |
| SHUI-18 | program | last-rows.md. shares.py: a ticket linked the file while the request was held back; the server's own 409 | |
| SHUI-19 | program | whole-check.md: day.py. Closing when the file is deleted: shares.py |  |
| SHUI-20 | program | last-rows.md. shares.py: video and sound decode and play to their end, muted. Whether it can be heard: the human | |
| SHUI-21 | its part | shared-page.md, shared-page-2.md. The row says HTML shows as text; today's server offers it only for download, and so does Blood |  |
| SHUI-22 | program | last-rows.md. shares.py: the cut at 1 MB, inside a character | |
| SHUI-23 | program | whole-check.md: day.py |  |
| SHUI-24 | its part | shared-page.md, shared-page-2.md |  |
| SHUI-25 | its part | shared-page.md, shared-page-2.md |  |
| SHUI-26 | its part | shared-page.md, shared-page-2.md |  |
| TKUI-01 | its part | ticket-pages.md |  |
| TKUI-02 | its part | ticket-pages.md |  |
| TKUI-03 | its part | ticket-pages.md |  |
| TKUI-04 | its part | ticket-pages.md |  |
| TKUI-05 | its part | new-ticket.md |  |
| TKUI-06 | its part | new-ticket.md |  |
| TKUI-07 | its part | ticket-pages.md |  |
| TKUI-08 | its part | ticket-pages.md |  |
| TKUI-09 | its part | ticket-pages.md |  |
| TKUI-10 | its part | ticket-pages.md |  |
| TKUI-11 | its part | ticket-pages.md |  |
| TKUI-12 | its part | ticket-pages.md |  |
| TKUI-13 | program | tickets-rows.md |  |
| TKUI-14 | its part | ticket-pages.md |  |
| TKUI-15 | program | ticket-rows.md |  |
| TKUI-16 | its part | ticket-pages.md |  |
| TKUI-17 | its part | ticket-pages.md |  |
| TKUI-18 | program | ticket-rows.md |  |
| TKUI-19 | its part | ticket-pages.md |  |
| TKUI-20 | program | ticket-rows.md |  |
| TKUI-21 | program | ticket-rows.md |  |
| TKUI-22 | program | ticket-rows.md |  |
| TKUI-23 | program | ticket-rows.md |  |
| TKUI-24 | its part | ticket-pages.md |  |
| TKUI-25 | its part | ticket-pages.md |  |
| TKUI-26 | program | tickets-rows.md |  |
| TKUI-27 | program | ticket-rows.md |  |
| TKUI-28 | its part | ticket-pages.md |  |
| TKUI-29 | program | tickets-rows.md |  |
| TKUI-30 | program | tickets-rows.md |  |
| TKUI-31 | program | ticket-rows.md |  |
| TKUI-32 | its part | ticket-pages.md |  |
| TKUI-33 | program | ticket-rows.md |  |
| TKUI-34 | its part | ticket-pages.md |  |
| TKUI-35 | program | ticket-rows.md. One of the ten reasons, for an unknown status, by tests only |  |
| TKUI-36 | program | ticket-rows.md |  |
| TKUI-37 | program | ticket-rows.md |  |
| TKUI-38 | program | tickets-rows.md. The sentence for a Core older than 0.1.20 by tests |  |
| TKUI-39 | program | ticket-rows.md |  |
| TKUI-40 | program | ticket-rows.md |  |
| TKUI-41 | its part | new-ticket.md |  |
| TKUI-42 | program | ticket-rows.md |  |
| TKUI-43 | program | tickets-rows.md |  |
| TKUI-44 | its part | ticket-pages.md |  |
| TKUI-45 | its part | ticket-pages.md |  |
| TKUI-46 | its part | ticket-pages.md |  |
| TKUI-47 | its part | ticket-pages.md |  |
| TKUI-48 | its part | ticket-pages.md |  |
| TKUI-49 | its part | ticket-pages.md |  |
| TKUI-50 | its part | ticket-pages.md |  |
| TKUI-51 | its part | ticket-pages.md |  |
| TKUI-52 | its part | ticket-pages.md |  |
| TKUI-53 | its part | ticket-pages.md |  |
| TKUI-54 | its part | ticket-pages.md |  |
| TKUI-55 | its part | ticket-pages.md |  |
| TKUI-56 | program | ticket-rows.md |  |
| PJUI-01 | its part | projects.md |  |
| PJUI-02 | program | ticket-rows.md |  |
| PJUI-03 | its part | ticket-pages.md |  |
| PJUI-04 | its part | projects.md |  |
| PJUI-05 | program | ticket-rows.md |  |
| PJUI-06 | program | ticket-rows.md |  |
| PJUI-07 | program | tickets-rows.md |  |
| PJUI-08 | program | tickets-rows.md |  |
| PJUI-09 | program | tickets-rows.md |  |
| PJUI-10 | program | tickets-rows.md |  |
| PJUI-11 | its part | projects.md |  |
| PJUI-12 | program | tickets-rows.md |  |
| PJUI-13 | its part | projects.md |  |
| PJUI-14 | its part | projects.md |  |
