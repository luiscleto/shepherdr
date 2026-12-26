# Parity: full terminal, Reader, keys, files, shared and ticket pages

This is what today's page does. Where Blood's terminal differs is in [the ledger](ledger.md#the-terminals-differences).

Paths are relative to `web/src/` unless they start with `web/`, `internal/` or `docs/`. "bundle" means xterm.js 6.0.0 as compiled into `web/dist/app.js` (read there, because `web/node_modules` is not in this checkout). Test names are from `web/src/*.test.ts`.

## FULL Full terminal

### Engine and options
| ID | What must stay the same | Source | Proof |
|---|---|---|---|
| FULL-01 | Emulator pieces in use: `@xterm/xterm` 6.0.0, `@xterm/addon-fit` 0.11.0, `@xterm/addon-unicode-graphemes` 0.4.0 and `xterm.css`. Nothing else: no webgl, canvas, web-links, search, clipboard (OSC 52), image or serialize addon. The renderer is DOM rows, so text is real DOM text | `terminal/xterm-adapter.ts:59-102`, `web/package.json` | browser: inspect the page, `.xterm-rows` holds spans and there is no canvas |
| FULL-02 | Options set by the page: `allowProposedApi` true, `cursorBlink` true, `fontSize` 14, `minimumContrastRatio` 4.5, `linkHandler`, `screenReaderMode`, `scrollback`, `theme`, `fontFamily`, and later `disableStdin` | `terminal/xterm-adapter.ts:59-96,305-308` | diff: run both pages on the same recorded frames and compare screenshots |
| FULL-03 | xterm defaults the page depends on without setting them: block cursor, hollow outline cursor while unfocused, line height 1, letter spacing 0, normal/bold weights, bold text in colours 0-7 drawn in the bright colour, tab stop 8, no smooth scrolling, typing scrolls to the bottom, Option is not Meta on a Mac, Alt+click moves the cursor, no window-size replies | bundle, option defaults near `altClickMovesCursor` | browser: check each on a shell in both builds |
| FULL-04 | Scrollback is 10,000 lines, except 0 for a Herdr TUI terminal on a phone. With 0 the 14 px scrollbar gutter is not subtracted either | `terminal-page.ts:197-203` | phone: a TUI terminal has no page scrollback and uses the full width; `terminal-xterm` tests |
| FULL-05 | Before the emulator exists the page waits for both `normal 400 14px "IBM Plex Mono"` and `normal 700 14px "IBM Plex Mono"` to load or fail. One failure does not skip the other wait. A page left meanwhile creates nothing | `terminal/xterm-adapter.ts:48-58` | "xterm waits for both font outcomes and departure prevents delayed resources" |
| FULL-06 | Font family `"IBM Plex Mono", "Cascadia Mono", monospace`; Plex Mono 400 and 700 ship as woff2 with `font-display: swap` | `terminal/xterm-adapter.ts:65`, `terminal-reader.css:1-15` | browser: offline machine without the font shows Plex Mono |
| FULL-07 | Size before the emulator exists is reported as 80 x 24 | `terminal/xterm-adapter.ts:310-312` | "terminal-page" tests |

### Colours and text
| ID | What must stay the same | Source | Proof |
|---|---|---|---|
| FULL-08 | Background `#101715`, foreground `#e5e7df`, cursor `#e89b73`, selection `#47645b`. The first three equal what the server reports to Herdr Core for a controlling attach | `terminal/xterm-adapter.ts:74-80`, `internal/herdr/core_attach.go` | grep both sources; browser: colour picker |
| FULL-09 | Colours 0-7: `#1a211f #df8271 #94b48b #d9b56c #83a6c9 #bd92ba #78b7ad #d9ded8`; 8-15: `#66726d #f29a87 #aed0a4 #efcb82 #9bbfe2 #d7acd1 #92d1c6 #f4f5ef` | `terminal/xterm-adapter.ts:81-96` | browser: print the 16 colours, compare |
| FULL-10 | Text colour is adjusted until it has contrast 4.5 against its cell background (half of that for dim text), including truecolour text | `terminal/xterm-adapter.ts:71`, bundle | browser: dark grey text on `#101715` in both builds |
| FULL-11 | Dim text is drawn at half opacity of its colour, italic, bold, underline styles, strike, inverse, invisible and overline as xterm draws them | bundle, `_injectCss` | diff: SGR test page screenshot in both builds |
| FULL-12 | A grapheme cluster is one character: emoji with VS16, skin tones, flags and ZWJ sequences take 2 cells, as herdr-core 0.1.17 and Herdr TUI 0.9.5 count | `terminal/xterm-adapter.ts:99-102` | "the terminal counts a grapheme cluster as one character, as Herdr does" |
| FULL-13 | The cursor blinks once a second in steps while focused | bundle, `blink_block_` keyframes | browser: look |

### Output and frames
| ID | What must stay the same | Source | Proof |
|---|---|---|---|
| FULL-14 | A full frame replaces everything still queued, then the emulator is reset, its scrollback cleared, and the frame written. Other frames append in order | `terminal/xterm-adapter.ts:331-339,359-373` | real Herdr: reconnect during heavy output, no stale lines remain |
| FULL-15 | Only one write is in progress at a time; the next starts when the emulator says the last was parsed | `terminal/xterm-adapter.ts:359-373` | browser: `yes` for 30 s, page stays responsive |
| FULL-16 | Every frame's width and height are applied to the emulator before its bytes, also while observing | `terminal/xterm-adapter.ts:300-303`, `terminal-page.ts:834-838` | "Release preserves local drafting and ten toggles keep the page's stream and nodes" |
| FULL-17 | Replies the emulator makes for a program (cursor position, device status, DA1 `ESC[?1;2c`, DA2 `ESC[>0;276;0c`, focus reports) go out like typing while input is on, and nothing goes out while it is off. They do not count as a person's input for the size request | `terminal/xterm-adapter.ts:122`, `terminal-page.ts:234-240`, bundle `triggerDataEvent` | real Herdr: `printf '\e[6n'` in a core terminal, controlling then observing |

### Size
| ID | What must stay the same | Source | Proof |
|---|---|---|---|
| FULL-18 | Fit: columns and rows are the whole cells that fit the parent's computed size minus the emulator's own padding and, with scrollback, 14 px. Nothing happens below 2 columns or 1 row, for a zero or non-finite box, and the result is capped at 1000 x 1000 | `terminal/xterm-adapter.ts:288-298`, bundle FitAddon | diff: same window sizes in both builds give the same `cols` and `rows` in the connect URL |
| FULL-19 | A size observer on the terminal's host refits on every change; the size is reported only when it differs from the last measured one | `terminal/xterm-adapter.ts:259-261,293-297` | `terminal-xterm` tests; browser: network frames while resizing |
| FULL-20 | While observing, the page measures but does not resize the emulator, and never sends a size | `terminal/xterm-adapter.ts:294`, `terminal/session.ts` | real Herdr: observe from a small window, the controller's size stays |
| FULL-21 | Padding: 8 px on a desktop; on a phone 8 px top and bottom and `max(2px, safe area)` at the sides. An emulator larger than its area scrolls inside the area, not the page | `style.css:1691-1720` | phone: landscape with a notch |
| FULL-22 | After the terminal shrinks under a still cursor, the hidden input box is moved back inside the last row and column, so the area can't scroll into blank space | `terminal/xterm-adapter.ts:245-258` | "when a core terminal shrinks, xterm's input box follows the cursor back inside it" |
| FULL-23 | On a phone the full terminal's height is Reader's content height, so opening the composer, a second key row or the keyboard shrinks the terminal | `terminal-page.ts:782-787` | phone: open the composer and check the last rows stay visible |
| FULL-24 | On a phone the page takes the visual viewport's height and top offset, on its resize and scroll events | `terminal-page.ts:180-186,759-765` | phone: open the on-screen keyboard, the key bar sits above it |

### Selection and copy
| ID | What must stay the same | Source | Proof |
|---|---|---|---|
| FULL-25 | Mouse selection is the emulator's own (the browser's is off): drag, double click selects a word with separators space `()[]{}',"` and backtick, triple click a line, Shift+click extends, Alt+drag selects a column, dragging past the edge scrolls | bundle `handleMouseDown`, `_selectWordAt` | browser: each gesture in both builds |
| FULL-26 | While a program has mouse reporting on, a plain drag goes to the program; Shift+drag selects (not on a Mac, where nothing does) | bundle `shouldForceSelection` | browser: `vim` with `:set mouse=a` |
| FULL-27 | Copied text joins wrapped lines, drops trailing spaces, turns non-breaking spaces into spaces, and uses `\r\n` between lines on Windows, `\n` elsewhere | bundle `selectionText` | browser: copy a wrapped line and compare bytes |
| FULL-28 | The browser's Copy command or menu copies the selection. Right click puts the selection into the hidden box under the pointer so the menu offers Copy; on a Mac it selects the word first. Nothing is copied by selecting alone | bundle `_initGlobal` | browser: right click, Copy, on Linux and a Mac |
| FULL-29 | Ctrl+C sends `^C` even with a selection. Ctrl+V sends `^V`. Ctrl+Shift+V, Cmd+V and Linux middle click paste through the browser's paste event | bundle key map, `terminal/xterm-adapter.ts:113-121` | browser: `cat -v` and press each |

### Wheel and touch
| ID | What must stay the same | Source | Proof |
|---|---|---|---|
| FULL-30 | Herdr TUI terminal: the wheel becomes `terminal.scroll` with 0-based clamped `column` and `row`, `direction` up or down, `lines` 1 to 1000, `modifiers` 1 Shift + 4 Alt + 8 Meta. Ctrl+wheel and a zero vertical delta are left alone | `terminal/xterm-adapter.ts:141-165` | "desktop wheel and trackpad deltas become bounded terminal history rows" |
| FULL-31 | Wheel arithmetic for TUI: line mode counts lines, page mode counts rows of the screen, pixel mode divides by the row height. Pixel deltas under 50 count 0.3 (times 5 with Alt) toward sending a command, while the full distance is kept as pending lines; at least 1 line per command; remainders carry over; a non-finite value resets the state | `terminal/adapter.ts:14-70` | "likely trackpad pixels damp application events without losing host history rows", "Alt applies xterm's fast-scroll scale before likely-trackpad damping", "the likely-trackpad boundary matches xterm mouse-report and alternate-scroll routing" |
| FULL-32 | Herdr Core terminal: the wheel scrolls the page's own scrollback in whole rows, keeping the part left over, needs no control and sends nothing | `terminal/adapter.ts:72-88`, `terminal/xterm-adapter.ts:176-196` | "a core terminal's wheel scrolls whole local rows and keeps the part of a row left over" |
| FULL-33 | A core program gets the wheel only when this page controls, the alternate screen is on, and mouse mode is vt200, drag or any (not none, not X10). It gets a report in the encoding it asked for, never arrow keys | `terminal/adapter.ts:90-101`, `terminal/xterm-adapter.ts:130-143` | "only a controlled full-screen program with wheel reporting takes a core terminal's wheel", "a core terminal's wheel and swipes reach only a controlled full-screen program that asked for wheel reports" |
| FULL-34 | Old-encoding (non-SGR) mouse reports: only wheel reports go out, and only when every byte is ASCII, so past column or row 95 they are dropped. Old-encoding clicks and drags never go out | `terminal/xterm-adapter.ts:123-129` | real Herdr: core terminal, `printf '\e[?1000h'`, `cat -v`, click and wheel |
| FULL-35 | SGR clicks, drags and motion do go out as typed input, as `ESC[<b;col;rowM` or `m`, 1-based, with Shift 4, Alt 8, Ctrl 16 | bundle `kp.SGR` | real Herdr: click in `htop` on a core terminal |
| FULL-36 | A core terminal bigger than its area moves as one page with its scrollback or program: up scrolls the area to its top first; down scrolls the scrollback to the latest output first, then the area; with a program taking the wheel the area moves to its edge first either way | `terminal/adapter.ts:103-119` | "a core terminal's area and scrollback scroll as one page", "an oversized area pans to its edge before a full-screen program gets wheel reports" |
| FULL-37 | One-finger swipe: the first movement decides between moving an overflowing area along that axis and scrolling the terminal. One row per row the finger moves, at most 1000 per event. Two fingers are left to the browser | `terminal/xterm-adapter.ts:197-244`, `terminal/adapter.ts:121-126` | "a swipe scrolls the terminal area only along an axis the terminal overflows"; phone: swipe |
| FULL-38 | A swipe over a core program that takes the wheel sends one wheel report per row moved | `terminal/xterm-adapter.ts:268-286` | phone: Codex or `less --mouse` in a core terminal |
| FULL-39 | A TUI terminal ignores swipes while the page can't type; a core terminal scrolls without control | `terminal/xterm-adapter.ts:198-203` | phone: observe each kind and swipe |

### Links
| ID | What must stay the same | Source | Proof |
|---|---|---|---|
| FULL-40 | Only OSC 8 hyperlinks are links; a plain address in the output is not. Schemes other than http and https are not links at all | `terminal/xterm-adapter.ts:67-70`, bundle `vh` | "only web links can open"; browser: `printf '\e]8;;https://example.com\e\\x\e]8;;\e\\'` |
| FULL-41 | A click never opens a link directly. It opens the sheet **Open link?** with "Website" and the host the browser will really open, "This address comes from the terminal. Check it before opening." and the full address as the browser normalises it in a fresh box that scrolls inside itself (max 6.5rem) | `terminal/link-sheet.ts` | "the sheet shows first the website the browser will open", "a long address scrolls inside its own bounded box" |
| FULL-42 | In that sheet **Cancel** has the focus; a tap outside or Escape closes; **Open** uses a new tab with `noopener,noreferrer`; the address is cleared on close. Same sheet for tickets and files, with "the ticket" or "the file" as the origin | `terminal/link-sheet.ts` | "a terminal link opens only after confirmation, in a separate tab" |

### Typing, paste and IME
| ID | What must stay the same | Source | Proof |
|---|---|---|---|
| FULL-43 | Typing goes to a hidden textarea at the cursor: `aria-label` "Terminal input", autocorrect and autocapitalize off, spellcheck false, read-only while input is off, so a phone shows its keyboard only after a tap | bundle `xterm-helper-textarea` | phone: tap; browser: inspect |
| FULL-44 | Key bytes: Backspace `7f` (Ctrl `08`), Tab `09`, Shift+Tab `ESC[Z`, Enter `0d` (Alt `ESC 0d`), Esc `1b`, arrows `ESC[A..D` or `ESC O A..D` in application mode, with modifiers `ESC[1;nX` (n = 1 + Shift 1, Alt 2, Ctrl 4, Meta 8), Insert `ESC[2~`, Delete `ESC[3~`, Home/End `ESC[H/F` or `ESC O H/F`, PgUp/PgDn `ESC[5~/6~`, F1-F4 `ESC O P..S`, F5-F12 `ESC[15,17,18,19,20,21,23,24~` | bundle `evaluateKeyboardEvent` | browser: `cat -v`, press each key plain and with modifiers in both builds |
| FULL-45 | Ctrl+A..Z, Ctrl+Space (NUL), Ctrl+3..8, Ctrl+[ \\ ] send control characters; Alt+key sends ESC and the key (not on a Mac). No Kitty keyboard or modifyOtherKeys support for typed keys | bundle `evaluateKeyboardEvent` | browser: `cat -v` as above |
| FULL-46 | Shift+PgUp and Shift+PgDn scroll the page's own scrollback by a screen less one row and send nothing; Cmd+A selects all on a Mac; AltGr, dead keys and third-level characters type their character | bundle `_keyDown` | browser: German and US-international layouts |
| FULL-47 | Paste: always cancelled and handled by the page, `text/plain` only, nothing while input is off. Every ESC is removed, `\r\n`, `\r` and `\n` become `\r`, and it is always wrapped in `ESC[200~` and `ESC[201~`. No Enter is added | `terminal/xterm-adapter.ts:111-121`, `terminal-input.ts:15-18` | "terminal-page" tests; real Herdr: paste 3 lines into a shell, nothing runs |
| FULL-48 | IME: the text being composed shows at the cursor and is sent once at the end. Android keys with code 229 are sent as the difference in the hidden textarea, a deletion as `7f` | bundle `_compositionHelper` | phone: Gboard and Japanese input; browser: fcitx |
| FULL-49 | Text a phone inserts without a key press (emoji, predictive text, dictation) is sent while screen reader support is off, and lost while it is on | bundle `_inputEvent`, `terminal/screen-reader.ts` | phone: tap an emoji and a suggested word with the setting off |
| FULL-50 | A key held since before the terminal had the focus types nothing until pressed again | `terminal-page.ts:264-275` | "a key held since before the terminal had the focus types nothing until it is pressed again" |
| FULL-51 | Phone typing not confirmed within 2,500 ms makes the input uncertain; the send controls and keys stay off until the person dismisses it | `terminal-page.ts:772-780,914-921` | "typed text and Reader messages on a Herdr Core terminal still become uncertain after 2.5 s" |

### Screen reader
| ID | What must stay the same | Source | Proof |
|---|---|---|---|
| FULL-52 | Support is always on on a desktop and off by default on a touch device. The Settings choice is stored as `shepherdr.terminal.screen-reader` = `on` or removed, applies at once to an open terminal, and holds for the visit when storage fails | `terminal/screen-reader.ts`, `terminal/xterm-adapter.ts:107-110` | "the full terminal keeps screen-reader support on desktop and leaves it off by default on touch", "turning the setting on restores screen-reader support on touch, stored in this browser only", "without storage the choice still applies for this visit, and a later stored choice replaces it" |
| FULL-53 | With support on, a hidden tree is the first child of the terminal: `role="list"`, one row element per screen row with its text (a non-breaking space when empty), `aria-posinset` and `aria-setsize` over the whole scrollback, rows focusable so moving past the edge scrolls | bundle `xterm-accessibility-tree` | browser: accessibility inspector; screen reader reads the rows |
| FULL-54 | New output is announced in an `aria-live="assertive"` region, minus the characters just typed; after 20 lines it adds "Too much output to announce, navigate to rows manually to read"; a key press or leaving clears it | bundle, class `Do` | browser: Orca or NVDA with `ls` |

### Page around the terminal
| ID | What must stay the same | Source | Proof |
|---|---|---|---|
| FULL-55 | Phone means the primary pointer is coarse (`(pointer: coarse)`), not the width | `terminal/device.ts` | "the production Reader follows the primary coarse pointer even when another fine pointer exists" |
| FULL-56 | Address `#terminal=<pane>&terminal_id=…&herdr=tui` or `core`; a missing `herdr` is TUI, another value shows Terminal unavailable. States: "Connecting" / "Waiting for this terminal." and "Terminal unavailable" / "This terminal is no longer here." | `terminal-route.ts`, `main.ts:969-1069` | `page` tests; browser: open a stale link |
| FULL-57 | Header order: Home, title (`h1`) and status, then Tickets, Shared files, view button (phone only), Settings. The surface's `aria-label` is the title | `terminal-page.ts:204-233` | browser: inspect |
| FULL-58 | Up to 520 px wide the header buttons are behind **⋮** ("More", `aria-expanded`, `aria-controls`), which shows a dot and "More, N new shared file(s)". Escape, an outside press or a choice closes it and Escape or a choice focuses More | `terminal-page.ts:143-156,362-401` | "More opens the header's other buttons in a strip, and an outside tap, Escape or a choice closes it", "More says when Shared files behind it has new ones" |
| FULL-59 | Tickets button: hidden when the terminal has no space; menu is New ticket, then "Assigned to this agent" or "Assigned to this terminal", then its space and projects | `terminal-page.ts:403-470`, `main.ts:566-585` | "Tickets opens the tickets of the terminal's space, and shows only when it has one" |
| FULL-60 | "Shared from here" notice names new files of this terminal, "and N more", with **Show files** and Dismiss, `role="status"`; files in the first list count as already known | `terminal-page.ts:477-520` | "the Shared from here notice counts files from the first list as already here" |
| FULL-61 | Status line is `agent status · connection · New output` (the last only in Reader, ODD-85), with the words Forwarding input, Sending files, Controlling, Observing, "Controlled elsewhere · observing", Requesting control, Connecting (first time) or Reconnecting | `terminal-page.ts:1006-1015` | "terminal-page" tests |
| FULL-62 | Control button: Control, Release or Take over; hidden while waiting or requesting, off while forwarding or sending. Taking over asks `Take control? The current controller will lose input.` in the browser's own confirm box. On core, Release has the title in `terminal-page.ts:73` | `terminal-page.ts:923-932,1001-1005` | "a Herdr Core terminal opens controlling, releases to observing without Take over, and hides keys core can't send", "a Herdr Core page keeps its size while in view, lets it go out of view, and Release says so" |
| FULL-63 | The page connects once the terminal is measured, asking for control; after the first full frame it sends the latest size once, and a desktop takes the focus unless a sheet closed since the person came or asked | `terminal-page.ts:833-857` | "… acquisition sends the latest measured size once after an older first frame" (mobile and desktop), "a terminal that connects … leaves the focus alone until the person asks for control" |
| FULL-64 | On close: a status containing `already has an attached client` or `taken over` means occupied, then observe. A desktop that lost control observes and does not ask again. Otherwise reconnect after 1,000 ms | `terminal-page.ts:870-911` | "desktop controller failure falls back to observation and explicit Control"; real Herdr: take over from a second browser |
| FULL-65 | Core only: control, coming back into view, switching views and the person's own input ask for this screen's size again; going out of view lets it go | `terminal-page.ts:177-179,727-743` | "a size is sent once unless the page asks for it again, in view or out of view", "only a Herdr Core page says whether it is in view, observing or controlling" |
| FULL-66 | A page the browser keeps for Back closes its terminal on `pagehide` and opens it again on `pageshow` | `terminal-page.ts:75-80` | "a page kept for Back releases control and closes its terminal, and reopens it on return" |
| FULL-67 | Taps within 600 ms on something that moved or just came, after this page opened, or after a sheet, menu or notice closed press nothing. On a desktop such a click still focuses the terminal, and a drag already begun goes on | `terminal-page.ts:277-348`, `dom.ts` | the "double tap" and "a tap just after" tests in `terminal-page.test.ts` |

### Stream
| ID | What must stay the same | Source | Proof |
|---|---|---|---|
| FULL-68 | WebSocket `/api/terminal?pane&mode&cols&rows[&terminal][&herdr]`, mode `observe`, `control` or `takeover`, wss on an https page | `terminal/session.ts:149-158` | diff: network log of both builds |
| FULL-69 | Frames have exactly `bytes, encoding, full, height, seq, type, width`, strict base64, `encoding` `ansi`, sizes 1 to 1000. The first is full, `seq` always rises, and only a full frame may skip numbers. Anything else, or an unknown message or field, closes with 1002 "Invalid terminal protocol" | `terminal/session.ts:63-146` | "terminal frames require a full first frame and a strictly increasing sequence", "only a full frame may recover a missing sequence", "a reconnect has a fresh frame fence while hostile frame shapes are rejected" |
| FULL-70 | No message for 7,000 ms closes with 4000 "Terminal stream timed out". Leaving sends `{"type":"terminal.release"}` unless observing, then closes with 1000 "Client disconnect" | `terminal/session.ts:63,262-305` | browser: pause the server; watch the frames |
| FULL-71 | Messages out: `terminal.input` {text, request_id}, `terminal.input-batch` {chunks}, `terminal.send-key` {key}, `terminal.resize` {cols, rows, keep}, `terminal.view` {visible}, `terminal.scroll` {source "wheel", …}; request IDs rise from 1; an observer sends no input, size or scroll | `terminal/session.ts:206-300` | diff: network log; `terminal-session` tests |

## READ Reader

### Reading output
| ID | What must stay the same | Source | Proof |
|---|---|---|---|
| READ-01 | Phones open in the view last used, stored as `shepherdr.terminal.view` = `reader` or `terminal`, Reader by default. A desktop has no Reader | `terminal/view-preference.ts`, `terminal-page.ts:204` | "mobile view toggle has icon-only named terminal and phone actions beside Settings" |
| READ-02 | Reads `/api/terminal/read?pane&lines&source=recent-unwrapped[&terminal][&herdr]` without the cache; starts at 500 lines and asks 500 more per older read, up to 20,000 | `terminal/reader-view.ts:31-33,387-430` | browser: scroll up repeatedly and watch requests |
| READ-03 | A frame starts a 150 ms timer and frames meanwhile join it, so output is read at most once per 150 ms; one read at a time, with one more after it when asked for | `terminal/reader-view.ts:33,374-455` | `terminal-reader` tests |
| READ-04 | An invalid answer (columns 2-1000, rows 1-1000, same terminal, generation a whole number that stays the same until reconnection) or a failure keeps the output shown | `terminal/reader-view.ts:395-450` | "Reader uses snapshot dimensions only for reading" |
| READ-05 | Within 32 px of the bottom it follows new output. Further up, or while output is selected, it stops and the status says New output | `terminal/reader-view.ts:932-942` | "Reader pauses moving output while someone is reading away from latest" |
| READ-06 | Older lines are asked for 160 px before the top; the text being read stays in place when they arrive | `terminal/reader-view.ts:340-450` | "Reader checks nonoverflow upward touch intent without another intersection or scroll event" |
| READ-07 | A selection is never destroyed by an update; the update waits until it is cleared | `terminal/reader-view.ts:309,395-450` | "Reader preserves a native selection made while history pagination is in flight" |
| READ-08 | Switching views keeps the same stream, elements, place, selection, draft and files, and reads nothing. A selection the person changed in the other view is not put back | `terminal-page.ts:789-797`, `terminal/reader-view.ts:590-615` | "ten view toggles retain Reader nodes, position, draft, selection and files without hidden reads", "Reader does not restore a saved selection after the person changes it in the other view" |
| READ-09 | The hidden view is `visibility: hidden`, inert and takes no taps; the view button says "Full terminal" or "Reader" | `terminal-page.ts:799-809` | browser: Tab and a screen reader never reach the hidden view |
| READ-10 | Output is labelled "Terminal output"; no links in Reader | `terminal/reader-view.ts:146`, `terminal/ansi-dom.ts` | browser: print an address and tap it |

### Drawing
| ID | What must stay the same | Source | Proof |
|---|---|---|---|
| READ-11 | The same 16 colours as FULL-09, the 256-colour cube with steps 0, 95, 135, 175, 215, 255 and greys `8 + 10n`, and truecolour, separated by `;` or `:` | `terminal/ansi-dom.ts:13-50` | diff: 256-colour chart in Reader |
| READ-12 | Styles: bold 700, dim opacity 0.65, italic, underline (4 and 21), strike, inverse with defaults `#101715` on `#e5e7df`, hidden as `visibility: hidden`; 22-25, 27-29, 39, 49 and 0 undo them. No contrast adjustment | `terminal/ansi-dom.ts:52-107` | diff: SGR test text in Reader |
| READ-13 | Every line is its own block that keeps spaces and wraps. A line whose spans share one background and end in spaces gets that background to the edge, without the spaces | `terminal/ansi-dom.ts:109-139`, `web/src/terminal-reader.css` | "Reader shows each row of a Herdr Core paint on its own line" |
| READ-14 | All other CSI sequences, `\r` and control characters except tab and newline are dropped; an unfinished CSI drops the rest; output is only ever added as text | `terminal/ansi-dom.ts:141-172` | browser: output with `<script>` and cursor moves |

### History banner
| ID | What must stay the same | Source | Proof |
|---|---|---|---|
| READ-15 | "More history may be available in Terminal." needs a deliberate upward move (wheel up without Ctrl or a button, a one-finger drag of 16 px that is mostly vertical, or unmodified Up, PageUp, Home) within 160 px of the top and an older read that brought nothing new | `terminal/reader-view.ts:36-40,171-205` | "Reader history banner requires upward intent, reuses a confirmed result, and clears stale evidence", "Reader history banner handles passive touch and keyboard intent but never the depth cap alone" |
| READ-16 | On a full-screen program it says "This program keeps its own history. Scroll it in Terminal.", at once if the first read of the visit finds one | `terminal/reader-view.ts:36-40` | "Reader's history banner says a full-screen program keeps its own history, at once when a visit opens on one" |
| READ-17 | **Open Terminal** uses and saves the view switch; "Dismiss history hint" hides it for the visit; changed output clears it; it never resizes the terminal and is not shown in the full terminal | `terminal/reader-view.ts:155-168`, `terminal-page.ts:580` | "Reader history banner opens the same Terminal view and remembers it without stream commands" |

### Message composer
| ID | What must stay the same | Source | Proof |
|---|---|---|---|
| READ-18 | **Message** opens a textarea of 2 rows, at least 88 px, 1rem type (no iPhone zoom), placeholder "Type text to send" or "Connect to send text", autocapitalize and autocomplete off, spellcheck false. Enter adds a line and never sends | `terminal/reader-view.ts:205-225,336-345` | phone: type two lines with Enter |
| READ-19 | Sending is one batch of two parts: the bracketed paste of FULL-47, then `\r` | `terminal-input.ts:20-22`, `terminal-page.ts:584-593` | "Reader acknowledges exactly one request without acquiring or releasing its retained stream" |
| READ-20 | The text is locked until confirmed, then cleared and the composer closes. "Sending input…", "Sending N inputs…", "Sending files…" | `terminal/reader-view.ts:612-665` | "text forwarding locks the editor until ack; an unknown result retains the draft without replay" |
| READ-21 | No confirmation in 2,500 ms (6,000 ms for a key on core) is unknown. The three messages at `terminal/reader-input.ts:103,135,138` word for word. Nothing is ever sent again by itself | `terminal/reader-input.ts` | "disconnect leaves unconfirmed input unknown with no automatic repeat", "a Herdr Core key is confirmed after core's wait for typing to pause, and a lost one still ends unknown" |
| READ-22 | Failed offers **Try again**; occupied offers **Take over and send** or **Take over and insert files**, after the confirm box; unknown offers **Dismiss**. The draft stays | `terminal/reader-view.ts:640-665` | "occupied Reader sends only its explicitly confirmed action after takeover", "occupied text recovery keeps the editor locked through confirmed takeover and acknowledgement" |
| READ-23 | Losing the connection keeps an open composer, its focus, text and files; only sending is off | `terminal/reader-view.ts:460-500`, `terminal/reader-availability.ts` | "disconnect without a text submission leaves an open local draft editable", "an open Reader composer remains the same local editor across sizing and observer reconnects" |
| READ-24 | Leaving for another page keeps the message and files per terminal in memory until sign-out or reload, not while files are sending. They come back with the composer as it was and no focus | `terminal-page.ts:350-357`, `main.ts:145-150,552-557,768,1016-1036` | "a terminal's earlier draft comes back as it was, without opening a closed composer", "a terminal's earlier draft brings back its picked files" |
| READ-25 | Ask for a file fills the message in `agent-note.ts:66` after any earlier draft, unsent; on a desktop it is pasted at the cursor without Enter once control arrives | `terminal-page.ts:522-534,852-855` | "a ready message goes after the terminal's earlier draft" |

## KEYS Keys, shortcuts and agent rows

### Bar
| ID | What must stay the same | Source | Proof |
|---|---|---|---|
| KEYS-01 | Order: Message (📎 "Attach files" in a phone's full terminal), Send keys, Control/Release/Take over, first saved key, **Enter**, other saved keys. Enter can't be removed and comes first when nothing is saved. `aria-label` "Terminal commands" | `terminal-page.ts:639-677` | "fixed Enter keeps saved shortcut order and survives an empty list and Restore defaults" |
| KEYS-02 | Saved in `shepherdr.terminal.shortcuts` as an array of `{base, ctrl?, alt?, shift?, super?}` with only true modifiers; default Esc, Up, Down, Backspace, Ctrl+C; invalid entries are dropped; nonsense in storage gives the last good list or the defaults; a failed write holds for the visit | `terminal/keys.ts:57-86` | "shortcut edits survive failed writes with … readable storage" (missing and stale) |
| KEYS-03 | A key goes out as `terminal.send-key` only while controlling, with nothing else waiting for confirmation and no files sending. It never touches the draft and never takes over | `terminal-page.ts:714-725` | "logical keys leave the Reader draft alone and require deliberate recovery without reconnecting" |
| KEYS-04 | Valid keys: esc tab enter backspace up down left right, f1-f12, one visible character or space; other names by the 18 aliases at `terminal/keys.ts:14-19`; an unknown field or a non-boolean modifier is refused | `terminal/keys.ts:21-41` | "key preferences validate combinations and editing never sends" |
| KEYS-05 | Herdr Core offers only the named keys, F keys and ``[a-zA-Z0-9`\[],=-.';/ ]``; other saved keys are hidden on core pages, not deleted | `terminal/keys.ts:43-49`, `terminal-page.ts:660` | "Herdr Core offers only keys it can send, and says so for any other character" |
| KEYS-06 | Labels "Ctrl + C" style, arrows as ↑ ↓ ← →, Backspace as ⌫ with its name in words for screen readers | `terminal/keys.ts:51-60`, `terminal-page.ts:661-663` | "labels write letters as keyboards do and never hide a Shift" |

### Send keys sheet
| ID | What must stay the same | Source | Proof |
|---|---|---|---|
| KEYS-07 | A modal dialog named by its heading, "Close Send keys", heading focused on opening; it sits above the on-screen keyboard, at most 12 px less than the visible height | `terminal/keys-sheet.ts:60-125` | phone: open the Character field |
| KEYS-08 | Modifiers Ctrl, Alt / Option, Shift, Super / Command; groups Common, F keys, Character; all toggles use `aria-pressed`; arrows are read "Up arrow" and so on; a preview; **Send <key>** | `terminal/keys-sheet.ts:205-290` | browser: accessibility tree |
| KEYS-09 | Only a confirmed key closes the sheet. Otherwise the messages at `terminal/keys-sheet.ts:139-141`, word for word; unknown needs **Dismiss** before another key | `terminal/keys-sheet.ts:127-156` | "a key combination Herdr Core refuses says the program can't receive it, and other not-sent keys still say Check control" |
| KEYS-10 | While sending is off, the reason is one of the five texts at `terminal-page.ts:993-995` | `terminal-page.ts:991-995` | "terminal-page" tests |
| KEYS-11 | A character still being composed by an IME can't be chosen; help texts differ on core ("Type one character, including a space." and "Herdr can't send this key.") | `terminal/keys-sheet.ts:253-271` | "terminal-keys" tests; phone: Japanese keyboard |
| KEYS-12 | **Pin shortcut** never sends. **Edit shortcuts** has ↑ ↓ Remove per row with names "Move <key> earlier/later", "Remove <key>", plus Add shortcut, Restore defaults, Done | `terminal/keys-sheet.ts:285-345` | "Pin to and Edit shortcuts change only the chosen row, and nothing is sent" |

### Agent row
| ID | What must stay the same | Source | Proof |
|---|---|---|---|
| KEYS-13 | `terminal/agent-shortcuts.json` ships byte for byte: 7 agents with rows (claude, codex, gemini, antigravity, grok, omp, opencode) with accent colours, purposes and sources, and 19 agents with a name only | `terminal/agent-shortcuts.json` | diff the file; "every shipped shortcut is valid, sourced, sendable on Herdr Core and readable on its tint" |
| KEYS-14 | The row shows only for a known `agent_key` with items, named "<agent> shortcuts", tinted with the agent's colour, purposes in small text and in the accessible name ("Up arrow, purpose"). It is rebuilt only when its content changes and scrolls back to its start | `terminal-page.ts:679-712` | "the agent row follows the known agent, and a row that just changed ignores taps" |
| KEYS-15 | Stored in `shepherdr.terminal.agent-shortcuts` as `{agent: [key or {command}]}` for edited agents only; unedited rows follow the shipped defaults; Restore defaults removes the entry and is hidden for agents without defaults | `terminal/agent-rows.ts` | "only edited agents are stored, invalid stored items are dropped, and unedited rows follow the defaults" |
| KEYS-16 | A command starts with `/`, is one line of at most 200 characters without control or line-separator characters | `terminal/agent-rows.ts`, `terminal/keys-sheet.ts:346-393` | "terminal-agent-row" tests |
| KEYS-17 | A command is never sent. Reader puts it in an empty Message, or says "Send or clear your message first."; the full terminal gets it as a bracketed paste without Enter | `terminal-page.ts:704-712`, `terminal/reader-view.ts:515-530` | "an agent command fills an empty Message, leaves a draft alone, and is never sent", "an agent command is typed without Enter in the … terminal" |
| KEYS-18 | The sheet's "Pin to" and "Row to edit" choose Common row or "<agent> row", start on the common row every time, and keep the agent they opened with | `terminal/keys-sheet.ts:187-203,285-300` | "Pin to and Edit shortcuts change only the chosen row, and nothing is sent" |

## FILES Attaching files

### Picking
| ID | What must stay the same | Source | Proof |
|---|---|---|---|
| FILES-01 | **Add files** shows only while Herdr recognizes an agent there and the connection is live and ready. A desktop has no attach control | `terminal-page.ts:985-988` | "recognized-agent file controls keep drafts, removable chips, and scoped thumbnails" |
| FILES-02 | Menu "Add files from": Photos ("Choose photos", `accept="image/*"`) and Files ("Choose files"), both multiple. Escape, leaving by focus or a press outside closes it. The browser's picker opens within the tap itself | `terminal/reader-view.ts:229-335,740-790` | "mobile composer icons and picker choices add the chosen files"; phone: iOS Safari opens the picker |
| FILES-03 | Chosen files show at once in a side-scrolling strip "Pending files": name, size in KiB or MiB, image thumbnail, "Remove <name>". Thumbnail addresses are released on removal | `terminal/reader-view.ts:800-860,975-979` | "mobile attachments use a contained horizontal strip and the Reader action says Message" |
| FILES-04 | Send button name: Send text, Send files, Send text and files, or Insert files | `terminal/reader-view.ts:862` | "terminal-file-uploads" tests |
| FILES-05 | The phone's full terminal opens a files-only panel: Insert files, "Cancel file insertion"; cancelling keeps the files and the draft | `terminal/reader-view.ts:595-605` | "files-only presentation reuses controls and preserves the Reader draft on insert and cancel" |

### Sending
| ID | What must stay the same | Source | Proof |
|---|---|---|---|
| FILES-06 | `POST /api/terminal/files?herdr=…`, `application/octet-stream`: one JSON line `{controller, intent, files:[{name,size}], pane_id, takeover, terminal_id, text, workspace_id}`, a newline, then the raw bytes of each file in order, streamed from disk | `terminal/file-uploads.ts:44-68` | "file-only and combined sends stream raw file bytes after one request line and only deliberate takeover retries" |
| FILES-07 | `intent` `submit` sends the text; `insert` sends an empty text, leaves the draft and presses no Enter | `terminal-page.ts:950-960` | real Herdr: insert an image into an agent's prompt |
| FILES-08 | Every file is read by one byte first; if one can't be: "The selected files could not be read, so nothing was sent." | `terminal/file-uploads.ts:30-43` | "a file that can no longer be read is not sent" |
| FILES-09 | Answer `{message, result}` with `forwarded`, `not_sent`, `occupied` or `unknown`; anything malformed or lost shows the message at `terminal/file-uploads.ts:69,84` | `terminal/file-uploads.ts:66-88` | "file send distinguishes definite server failure from an unconfirmed connection result", "malformed gateway response leaves file delivery unconfirmed" |
| FILES-10 | While files are sending, the view switch, Shared files, Tickets, Show files and the control button are off, and leaving keeps no draft | `terminal-page.ts:997-1005,350-357` | "Shared files and Show files wait while files are sending, as the view switch does, and the page keeps no draft" |
| FILES-11 | Another controller: "Someone else is controlling this terminal, so the files were not sent." and a confirmed take over sends them. An unknown result never retries by itself | `terminal-page.ts:934-979` | "terminal-file-uploads" tests |
| FILES-12 | Removing the last file clears a failed, occupied or unknown file send, but not uncertain typing | `terminal-page.ts:566-575` | "removing the last recovery file restores text, shortcuts, and file selection", "removing the last file cannot hide uncertain keyboard input recovery" |

## SHUI Shared files

### Data and addresses
| ID | What must stay the same | Source | Proof |
|---|---|---|---|
| SHUI-01 | The list `{type:"shared", epoch, files}` is refused whole if one entry is bad: id 32 hex, source 24 hex, epoch 32 hex, name up to 1024, tag up to 8, place, tab and agent up to 2048, kind image, video, audio, text, pdf or other, no unknown field | `shared-model.ts:35-112` | "the shared list parses strictly and rejects a bad entry whole" |
| SHUI-02 | Addresses: `#shared[=id]&herdr&terminal&terminal_id&source[&all=1]`, no `=` when no file is open; anything malformed is ignored part by part | `shared-model.ts:340-381` | "shared routes round-trip and ignore anything malformed", "an address with a file waits for the list, then opens that file" |
| SHUI-03 | File addresses `/api/shared/<id>`, `?download=1`, and `/thumb` only for images tagged PNG, JPG, GIF or WEBP; a missing thumbnail falls back once to the original | `shared-model.ts:383-397`, `shared-view.ts:345-400` | "the list shows small previews, and the original where there is none" |
| SHUI-04 | After a deletion the browser asks for each file's three addresses again with `cache: "reload"`, 10 files at a time, so its kept copy goes; failures are ignored | `shared-model.ts:399-412` | "deleted files are asked for again past the cache, and a failure is ignored" |
| SHUI-05 | Deleting posts `{ids}` or `{ids, linked}` to `/api/shared/delete`; 409 means a linked ticket changed, any other failure means failed | `main.ts:683-698` | "files linked to tickets that aren't finished or dropped: Cancel, Skip and Delete all" |

### List
| ID | What must stay the same | Source | Proof |
|---|---|---|---|
| SHUI-06 | Sorts Newest first (default), Oldest first, Largest first, Smallest first, By agent, kept in `shepherdr.shared.sort` as newest, oldest, largest, smallest, agent; ties by id. By agent groups by terminal, "Outside Herdr" for none | `shared-model.ts:116-215` | "unseen counts, terminal filters and sorting" |
| SHUI-07 | From line `place / tab · agent · Herdr Core` (or Herdr TUI), the Herdr only when both are there and it isn't the one shown; "Outside Herdr" for none. A current terminal gives its live names, a gone one its recorded ones | `shared-model.ts:217-297`, `main.ts:517-520` | "labels, sizes and times read as the page shows them", "a file from a current terminal takes its live name; a gone terminal's file keeps the recorded one", "an agent that exits to the shell keeps its name on its files; a new agent shows its own" |
| SHUI-08 | Sizes are decimal B, KB, MB, GB. Times: "Just now", "N min ago", "N h ago", "Yesterday HH:MM", "Mon D HH:MM", "Mon D, YYYY", in local time with English months; refreshed every 30 s | `shared-model.ts:299-332` | "labels, sizes and times read as the page shows them" |
| SHUI-09 | Subtitle "Nothing shared", "N files · size" or "x of N files · size"; a filtered list has a "From …" bar and "Show all N"; nothing is drawn until the list arrives | `shared-view.ts:202-270` | "the page lists every file with its From line and offers only real actions" |
| SHUI-10 | Page menu: "Ask for a file" (only for a live terminal's list) and "Delete all shown (N)". Row menu: Open, Download, Open terminal (only while it is there), Delete | `shared-view.ts:271-280,413-430` | "a terminal's filtered list, its empty state and Ask for a file" |
| SHUI-11 | Both empty states word for word, with the code `shepherdr share <file>` | `shared-view.ts:280-302` | "the empty page says how to share, and the tray button shows only a nonzero count" |
| SHUI-12 | Row names "Open <file>, from <where>, <when>, <size>", "Download <file>", "Actions for <file>"; video rows show a still at 0.1 s, muted, metadata only, hidden from screen readers; columns Name, From, Shared, Size from 760 px | `shared-view.ts:175-182,345-410`, `style.css` | browser: accessibility tree, two widths |
| SHUI-13 | Badge: new files not listed yet, "99+" above 99, name "Shared files, N new" | `shared-view.ts:34-38`, `count-action.ts` | "the empty page says how to share, and the tray button shows only a nonzero count" |
| SHUI-14 | The page tells the server which list is in view (`shared.view` with `all`, or herdr, source, pane_id, terminal_id) and `shared.leave`, only when that changes; hidden pages leave | `main.ts:480-515,1117-1119` | diff: Home socket messages in both builds; badge clears after opening |
| SHUI-15 | The sort sheet is a radio group; menus and sheets close on Escape or outside tap and give the focus back | `shared-view.ts:429-513` | browser: keyboard only |

### Deleting
| ID | What must stay the same | Source | Proof |
|---|---|---|---|
| SHUI-16 | Delete always asks, Cancel focused, with the copy at `shared-view.ts:516-540`. Delete all removes exactly the files shown when it was opened | `shared-view.ts:515-545` | "delete asks first and Delete all shown removes exactly what is shown" |
| SHUI-17 | Linked tickets are named, at most 5 then "and N more". With unfinished ones the choices are "Skip N linked files" and "Delete both" / "Delete all N"; nothing to skip when all are linked | `shared-view.ts:546-645` | "files linked to tickets that aren't finished or dropped: Cancel, Skip and Delete all", "when every file is linked, there is nothing to skip", "deleting a file that only finished or dropped tickets link to says which tickets and asks nothing more" |
| SHUI-18 | A ticket that changes meanwhile redraws the choices and ignores a tap within 600 ms; a refusal says "A ticket changed, so nothing was deleted. Check the tickets above and choose again.", a failure "The files weren't deleted. Try again." | `shared-view.ts:578-625` | "a ticket that changes while the sheet is open changes the choices, and a tap meant for the old ones does nothing" |

### Viewer
| ID | What must stay the same | Source | Proof |
|---|---|---|---|
| SHUI-19 | A modal dialog named by the file, Back focused ("Back to shared files" or "Back to the ticket"), title with `TAG · size`, then From and time, Open terminal, Download, Delete. It closes when the file is deleted anywhere | `shared-viewer.ts:85-138`, `shared-view.ts:661-694` | "the viewer shows a file's actions and closes when it is deleted" |
| SHUI-20 | Images show the original with the file name as `alt`; video has controls and plays inline; audio uses the browser's player and turns into "This browser couldn't play this file. Download it to open it." when it fails | `shared-viewer.ts:36-50,140-158` | "audio shows its type in the list and plays in the browser's own player" |
| SHUI-21 | HTML is never rendered: there is no iframe in the page, and the viewer shows an HTML file as text. Opened by its own address it is confined by the server's `sandbox; default-src 'none'; …` policy | `shared-viewer.ts:140-185`, `internal/server/shared.go:20,285-310` | browser: share an HTML file with a script, open it in the viewer and by address, no script runs |
| SHUI-22 | Text: asks `Range: bytes=0-1048575`, reads as UTF-8 with bad bytes replaced, and past that adds "Showing the first 1 MB. Download the file to see the rest."; failure says "This file couldn't be shown. Download it to open it." | `shared-viewer.ts:6-24,282-300` | "the text viewer shows a file's start and lets the browser keep it" |
| SHUI-23 | `.md` and `.markdown` (any case) have Rendered and Raw, both from one read. Rendered follows TKUI Markdown; front matter shows as code | `shared-viewer.ts:186-265` | "a Markdown file opens Rendered, keeps HTML, images and other links as text, and shows Raw from the same read" |
| SHUI-24 | More than 30,000 rendered elements opens Raw, and Rendered shows as much of the start as fits, with how much that is | `shared-viewer.ts:7-12,214-247` | "a Markdown file too big to render quickly opens Raw, and Rendered shows its start" |
| SHUI-25 | PDF: "Download the PDF to open it in your phone's or computer's PDF viewer."; others: "Shepherdr doesn't show this kind of file. Download it to open it." | `shared-viewer.ts:170-184` | "a PDF shows a card whose Download downloads the file" |
| SHUI-26 | A link in Markdown goes through Open link?, not within 600 ms after the viewer opened, and the second half of a double tap can't press Open | `shared-viewer.ts:266-281` | "a Markdown file opens Rendered, keeps HTML, images and other links as text, and shows Raw from the same read" |

## TKUI Tickets

### Data, addresses and requests
| ID | What must stay the same | Source | Proof |
|---|---|---|---|
| TKUI-01 | Tickets and one ticket parse strictly: an unknown field, kind, state or trail entry refuses the whole message. Limits: title and option 512, text, note and comment 16,384. Only an unknown reason for not sending is let through, as "couldn't reach its Herdr" | `tickets-model.ts:285-497` | "the ticket list and a ticket parse strictly, with names cleaned for display", "the page reads every field and value the server sends", "the reply and how sending went parse strictly, and a reason this page doesn't know still reads" |
| TKUI-02 | Names are cleaned to one line without hidden or direction-changing characters, but joiners that emoji and spellings need stay | `tickets-model.ts:233-260` | "names keep the joiners that emoji and spellings need, beside something visible", "… can't hide the end of a name on a ticket" |
| TKUI-03 | `#tickets` or `#ticket=N[&file=id]`, then `&project=<16 hex or none>`, `&space=<16 hex or closed>` or `&assigned=…`, then `&list=all` or `for_you`; N is 1 to 9 digits | `tickets-model.ts:805-826` | "ticket links open one ticket, one of its files, or the list" |
| TKUI-04 | Changes go as JSON POSTs to `/api/tickets/<change>` (answer, assign, watchers/add, watchers/remove, comment, finish, drop, delete, move, edit, waits-on/add, waits-on/remove, new) and are given up after 15,000 ms; a later reply is never read | `tickets-model.ts:839-879` | "a request without a reply ends after a while, and a later reply is never read" |
| TKUI-05 | "Shepherdr took too long to answer, so this may not be saved. Try again.", "Shepherdr couldn't be reached. Try again.", "That didn't work. Try again."; a server sentence gets a capital and a full stop | `tickets-model.ts:866-876` | "a refusal from the server reads as one sentence" |
| TKUI-06 | An answer, comment, new ticket and move carry a random 32-hex `key`. The same change sent again after no reply keeps its key, so it is made once | `tickets-model.ts:841-845`, `tickets-view.ts:546-561` | "New ticket needs a title, keeps what was written when it fails, and creates one ticket however often it is sent" |
| TKUI-07 | One change at a time per ticket; others are ignored until the reply, also after leaving and coming back | `tickets-view.ts:512-530` | "while an answer is being saved, nothing else on that ticket is, even after leaving and coming back" |

### List
| ID | What must stay the same | Source | Proof |
|---|---|---|---|
| TKUI-08 | **For you · N**: questions waiting for the person plus their own unfinished tickets, longest waiting first, then lowest number | `tickets-model.ts:590-598` | "For you holds waiting questions and the person's own tickets, the longest waiting first" |
| TKUI-09 | **All tickets**: For you, Open, Started, Paused, Finished, Dropped; empty groups left out; newest change first except in For you; Finished and Dropped start closed with their counts | `tickets-model.ts:600-612`, `tickets-view.ts:750-775` | "All tickets groups by state, the newest change first except in For you", "Finished and Dropped start closed with their counts, and the rest of a double tap opens no ticket" |
| TKUI-10 | The choice is kept in `shepherdr.tickets.list`; a list named in the address wins and stays in it | `tickets-model.ts:614-632`, `main.ts:637-643` | "the switch shows every ticket in its state, live, and beside an open ticket" |
| TKUI-11 | Subtitle "N for you · M not finished"; the four empty texts, "elsewhere" text and missing-ticket texts word for word | `tickets-view.ts:592-600,630-645,728-749` | "tickets" tests |
| TKUI-12 | Rows say who asked, when, and "Waiting on #… · Unblocks #…" with at most 5 numbers; the thumbnail is the picture or file the ticket opens on | `tickets-model.ts:498-590`, `tickets-view.ts:776-830` | "the lists say what a ticket waits on and unblocks, and only an unfinished one holds anything up", "the list shows the picture or file the ticket opens on, and Files lists the newest round first" |
| TKUI-13 | Filter button "Show: …" opens **Show tickets** with all, projects, No project, spaces, closed spaces and assignees (You, terminals in Home's order, closed ones, Nobody); a filter stays in the address and applies to both lists | `tickets-view.ts:1074-1125`, `assigned-filter.ts` | "a filter shows one project's or space's tickets on both lists, stays in the address, and offers Show all", "a filter shows who tickets are assigned to, and names every terminal with unfinished ones", "a later terminal with the same IDs doesn't get the tickets of the one before" |
| TKUI-14 | Terminals with the same name get "Tab 2, terminal 1" or "N of M in Home's order" | `tickets-model.ts:686-744` | "terminals that show the same name each say where they are" |
| TKUI-15 | From 1,100 px the list stays beside the ticket; times refresh every 30 s; the list's scroll place comes back on return | `style.css`, `tickets-view.ts`, `main.ts:592-606` | browser: 3 widths; open a ticket and go Back |

### One ticket
| ID | What must stay the same | Source | Proof |
|---|---|---|---|
| TKUI-16 | Order on the page: state and title, who and when, notices, review text, pictures, details, files, choices, note, what will be sent, buttons, then Assigned to, Waiting on, Unblocks, Project, comment box, Watchers, Trail | `ticket-view.ts:175-330` | browser: compare both builds with the same ticket |
| TKUI-17 | Opens on the first picture of the newest round; a picked picture stays until a newer round. The strip loads originals lazily, and thumbnails only for files over 4 MiB | `ticket-view.ts:566-630`, `tickets-model.ts:498-512` | "a ticket opens at the first picture of its newest round", "a picked picture stays while the person looks, and gives way to a newer round on their next visit" |
| TKUI-18 | Other files are cards, newest round first, "Linked by … , shared by …"; a deleted file keeps its name with "Deleted from Shared files"; audio keeps playing while cards are added around it | `ticket-view.ts:553-562,632-672` | "a round linked while the ticket is open shows once, and keeps the focus, the text and the audio", "Ask for changes needs a note, and a linked file that was deleted keeps its name" |
| TKUI-19 | A text file shows its first 8 lines from its first 2,048 bytes, as plain text, without a character cut in half | `ticket-view.ts:126-127,714-732` | "tickets" tests |
| TKUI-20 | Decision: "Choose one", a radio group. Review: Approve and Ask for changes with `aria-pressed`. Rules: "Choose one first.", "Choose Approve or Ask for changes first.", "Say what should change." (focus goes to the note) | `ticket-view.ts:734-800,1236-1254` | "Ask for changes needs a note, and a linked file that was deleted keeps its name" |
| TKUI-21 | The answer posts `answer`, `revision`, `text`, `option` for a decision, and `send: {source, text}` with the exact shown text, or `send_offered` | `ticket-view.ts:1255-1270` | "saving an answer sends the revision on the page and opens the next ticket", "a choice shows what will be sent, and Send sends exactly that to the terminal that asked" |
| TKUI-22 | A changed question clears the choice, keeps the note, and says so above the choices, beside Save and on top, with the texts at `tickets-view.ts:494-510` and `ticket-view.ts:439,460` | same | "a changed question asks the person to look again and keeps their note", "a changed review clears Approve when the person's own comment brings it" |
| TKUI-23 | After an answer the next For you ticket opens, replacing the history entry, with nothing chosen; "Your answer to #N is saved." with **Show** follows how sending went. After the last one the list shows | `tickets-view.ts:563-590,648-668` | "after an answer the next ticket down the list opens, also when the live list is faster than the reply", "the next ticket opens with nothing chosen, and a double tap saves nothing on it" |
| TKUI-24 | Unsent notes, choices, comments and edits stay per ticket for the visit; leaving during a save keeps a failure for the return, with the texts at `ticket-view.ts:112-119` | `tickets-view.ts:532-545` | "leaving for the list or another ticket while an answer is saved stays there", "an answer or another change that stalled says so once, and a refused one says it wasn't saved" |
| TKUI-25 | What the person is typing in or reading stays where it is on the screen when parts above it change | `ticket-view.ts:674-712` | "new files keep the focused comment box still while it is on the screen, and otherwise what is at the top" |
| TKUI-26 | Watchers (N) and Trail (N) are closed at first on a phone only, with `aria-expanded` and `aria-controls`; Watchers opens once by itself when waking stopped | `ticket-fold.ts`, `ticket-view.ts:410-411` | "Watchers opens once when waking stopped, and stays closed for a wake that waits or while waking is off" |
| TKUI-27 | Trail: newest first, every sentence at `ticket-view.ts:1167-1225` word for word (one per kind of entry) | `ticket-view.ts:1160-1225` | "the trail says …" tests |
| TKUI-28 | "You", "Shepherdr" and "Outside Herdr" look different from any terminal's name, which is bold and isolated in its own direction | `ticket-names.ts` | "You, Shepherdr and Outside Herdr are Shepherdr's own words wherever they say who", "agents' words are only text" |
| TKUI-29 | Menu: its space's and projects' tickets, Edit (only the person's own unfinished task), Drop (unfinished only), Delete; Drop and Delete ask first with the copy at `tickets-view.ts:850-869` | `tickets-view.ts:832-925` | "Drop and Delete ask first", "the person edits only a task they created, and what they wrote outlasts a failure" |
| TKUI-30 | Assign to, Add a watcher, Wait on a ticket and Project pickers save with one tap; copy word for word | `tickets-view.ts:1024-1200` | "assigning and adding a watcher send the exact terminal picked", "a task shows what it waits on and unblocks, opens it, and adds and removes one with a single tap each" |
| TKUI-31 | **Open terminal** is beside every terminal that is there now and opens that exact one | `ticket-view.ts:918-932` | "Open terminal is beside every terminal that is there now, and opens that exact one" |

### Sending and waking
| ID | What must stay the same | Source | Proof |
|---|---|---|---|
| TKUI-32 | The answer text, byte for byte as the server builds it: header line, `Choice:`, `Approved` or `Changes asked`, `Note from the person:`, every person line prefixed by two spaces, a bar and a space, and `Details: shepherdr ticket show N`. Control characters are removed and a note that shows nothing is left out | `ticket-send.ts:10-28` | "the page builds the text the server types" with `internal/tickets/testdata/sent.json` |
| TKUI-33 | A done agent gets only `Shepherdr: ticket N was answered. Read it with: shepherdr ticket show N`; a new ticket's line is `Shepherdr: ticket N is assigned to you. Read it with: shepherdr ticket show N` | `ticket-send.ts:90-96` | "an agent that is done gets the one line, and the page shows that line" |
| TKUI-34 | What will be sent shows each character a person couldn't see as its code (`U+200B`) in a box, also stray marks and joiners; a joined emoji has none. The copied text is still the exact text. The same marks show on options | `ticket-send.ts:30-88` | "every character a person couldn't see is shown by its code", "a joined emoji has no codes, and a joiner or a selector anywhere else does", "What will be sent shows a sentence hidden in a note" |
| TKUI-35 | Buttons: Send and Save only, or only Save with the reason it can't be sent (10 sentences) and whom saving wakes | `ticket-send.ts:186-201`, `ticket-view.ts:825-880` | "an answer that can't be sent says why before the tap, and has only Save", "an answer that can't be sent says whom saving it wakes, the terminal that asked included" |
| TKUI-36 | Buttons that changed by themselves ignore a tap for 600 ms, and each such tap starts that time again | `ticket-view.ts:1238-1244` | "a tap just after the buttons changed by themselves does nothing" |
| TKUI-37 | How sending went: Sending to, Sent to, Not sent to … with one of 20 reasons, Couldn't confirm …; all texts word for word | `ticket-send.ts:103-130,204-224` | "how sending went follows the answer, on the notice, the ticket and its trail" |
| TKUI-38 | Who is woken and when, for answers, comments and watchers, including away agents, Herdr unreachable, waking off, an old core and waking stopped after 10 | `ticket-send.ts:132-180`, `ticket-view.ts:1071-1130` | "with waking on, the page says who an answer and a comment wake" and the eight tests after it |

### New ticket and Move tickets
| ID | What must stay the same | Source | Proof |
|---|---|---|---|
| TKUI-39 | New ticket: Title, Details (optional), Assign to (Nobody yet, You, the running agents) and Project, starting from where it was opened; another agent brings its own project unless one was chosen | `new-ticket.ts:103-275` | "New ticket starts with who and what it was opened from", "another agent brings its own project, unless the person chose one" |
| TKUI-40 | Buttons: Create ticket, or Create only and Create and send with the line shown first. Enter only creates. An empty title says "Give it a title." | `new-ticket.ts:200-300` | "Create and send shows its one line and sends it, and Create only and Enter don't" |
| TKUI-41 | A tap outside closes it only while nothing was written. Closed during a save, it comes back if that fails, once no other sheet is open | `new-ticket.ts:140-180,300-362` | "New ticket closed while it is created comes back if that fails, and never gives the focus back to the page" |
| TKUI-42 | "Ticket #N created" with Open and Dismiss stays 10,000 ms, longer while focused or sending, then says how telling the agent went | `created-notice.ts`, `ticket-send.ts:214-224` | "the notice of a new ticket goes by itself, but not from under the keyboard or a late tap", "the notice then says how telling the agent went, waits for that, and takes no tap meant for what it was" |
| TKUI-43 | Move tickets posts `{gone, numbers, to:{agent, herdr, pane_id, terminal_id}, key}` to `/api/tickets/move-tickets`, 15,000 ms; the button names the count and the agent; ticked tickets only; all texts in `move-sheet.ts:89-330` word for word | `move-sheet.ts` | "a closed terminal's tickets move to the agent the person picks, and only those still ticked", "a refused move says why, the agent that isn't there leaves the list, and a move without a reply is sent again with its key" |

### Markdown
| ID | What must stay the same | Source | Proof |
|---|---|---|---|
| TKUI-44 | Used for details, comments, review notes and `.md` files. Only these elements come out: p, h3-h6, hr, ul, ol, li, blockquote, pre, code, table, thead, tbody, tr, th, td, strong, em, s, and spans for links and task boxes. HTML stays text | `ticket-markdown.ts` | "the subset renders", "HTML and images stay text" |
| TKUI-45 | `#` is h3, `##` h4, `###` h5, more h6. A heading or quote with nothing in it makes nothing. No underlined (setext) headings | `ticket-markdown.ts:78-118` | "a row has at most its heading's cells, and empty headings and quotes make nothing" |
| TKUI-46 | Line breaks in a paragraph stay line breaks. Leading tabs go to 4-column stops; 4 spaces after a blank line is code; fences of 3 or more backticks or tildes close with at least as many | `ticket-markdown.ts:50-77,500-527` | "the subset renders" |
| TKUI-47 | Lists: `-`, `+`, `*`, or 1 to 3 digits with `.` or `)`; an ordered list keeps its start number; it interrupts a paragraph only if not empty and starting at 1 | `ticket-markdown.ts:140-178,544-562` | "the subset renders" |
| TKUI-48 | `[ ]` and `[x]` items draw a box that can't be ticked, read as "not done " or "done " | `ticket-markdown.ts:180-190` | "a task's box is a picture with its state in words, not a control" |
| TKUI-49 | Tables need a heading row and a matching line of dashes; colons align; `\|` is a bar; extra cells are dropped and short rows stay short; wide ones scroll inside themselves | `ticket-markdown.ts:127-133,192-222,568-592` | "a row has at most its heading's cells, and empty headings and quotes make nothing" |
| TKUI-50 | Emphasis with `*` and `_` by the flanking rules, `~~` with exactly two, code spans, backslash before ASCII punctuation; runs over 3 marks stay text | `ticket-markdown.ts:236-330,478-498` | "the subset renders" |
| TKUI-51 | Nesting stops at 6 blocks and 16 open marks; reading time grows with length only, whatever the text | `ticket-markdown.ts:6-8,304,359-430` | "hostile nesting and length stay small and quick", "link-like text is read a few times, whatever its length" |
| TKUI-52 | Links: `[label](address)`, `<address>` and bare addresses, http and https only, at most 2,048 characters, no spaces or control characters; anything else shows as written; an image shows as `label (address)` | `ticket-markdown.ts:256-290,333-345` | "only web addresses can be tapped, and the rest shows as written" |
| TKUI-53 | A bare address leaves out closing `?!.,:;*_~'"]}` and a `)` it did not open | `ticket-markdown.ts:346-356` | "only web addresses can be tapped, and the rest shows as written" |
| TKUI-54 | A link is `span role="link" tabindex="0"` without an address, so a long press or middle click can't skip the question. Click or Enter opens Open link? with its real address | `ticket-markdown.ts:309-330` | "a link opens its own address, whatever its text says", "a link in a ticket opens only after the person has seen its address" |
| TKUI-55 | Every block and link has `dir="auto"` | `ticket-markdown.ts:42-52` | "each block and link takes the direction of its own text" |
| TKUI-56 | Text off the screen is not laid out (`content-visibility: auto`, estimated height by its lines), so a full ticket opens quickly | `style.css:2850-2863`, `ticket-view.ts` | browser: a ticket with hundreds of long comments, time to first draw in both builds |

## PJUI Projects

### Filters and menus
| ID | What must stay the same | Source | Proof |
|---|---|---|---|
| PJUI-01 | The word is "workspace" only while the Herdr TUI is the only Herdr there, "space" otherwise; menus of a TUI item say workspace | `main.ts:560-565`, `projects-model.ts` | browser: TUI only, Core only, both |
| PJUI-02 | Filter names: "All projects and spaces", "Project <name>", "No project", "Space <name>", "Closed space", "Closed spaces", "Assigned to …", "Assigned to an unavailable terminal" | `projects-model.ts:72-90` | "a filter shows one project's or space's tickets on both lists, stays in the address, and offers Show all" |
| PJUI-03 | A workspace's projects also cover its worktrees | `projects-model.ts:30-40` | "spaces with the same name are told apart, and a worktree is in its workspace's projects" |
| PJUI-04 | Spaces with the same name are told apart by "Worktree of X", the Herdr's name, or "N of M in Home's order" | `projects-model.ts:100-122` | "spaces with the same name are told apart, and a worktree is in its workspace's projects" |
| PJUI-05 | Menu items "Tickets for this space" and "Tickets in <project>", with the project's name bold so it can't pass for Shepherdr's words | `projects-model.ts:124-132`, `projects-view.ts:9-20` | "Shepherdr's own choices never look like a project with the same name" |
| PJUI-06 | A ticket says its projects and why: "Put here by", "From its space, …", closed, no project, no space | `ticket-view.ts:885-915` | "a ticket says which projects it is in and why, and moves" |

### Edit projects
| ID | What must stay the same | Source | Proof |
|---|---|---|---|
| PJUI-07 | List of projects with their spaces, who created them when it was an agent, and New project; texts at `projects-view.ts:162-163` | `projects-view.ts:140-200` | "Edit projects creates, renames, links and deletes in one form" |
| PJUI-08 | When projects can't be read: "Shepherdr can't read its projects, so they can't be changed. Its log says why." and nothing offers to change them | `projects-view.ts:162` | "when projects can't be read, tickets keep their space's name and nothing offers to change them" |
| PJUI-09 | The form is a name and a checkbox per space; worktrees of a ticked workspace say "Included with X". "Give it a name." when empty | `projects-view.ts:205-300` | "Edit projects creates, renames, links and deletes in one form" |
| PJUI-10 | Saving posts `{name, spaces}` plus `{id, revision}` for an existing one to `/api/tickets/projects/save`; deleting posts `{id, revision}` to `/api/tickets/projects/delete`, where already gone counts as done | `projects-view.ts:290-375`, `main.ts:237-240` | diff: requests of both builds |
| PJUI-11 | A project changed or deleted elsewhere says so in the open form, keeps what was typed, and a stale save says "Nothing was saved, because this project has changed since you opened it." | `projects-view.ts:236-258,310-316` | "a project that changed on another device says so, keeps what was typed, and Save replaces only what is shown" |
| PJUI-12 | Delete asks, saying how many tickets it shows and that they stay (three texts) | `projects-view.ts:340-385` | "a project sheet that came back keeps its text through Delete project and the next page, and comes back only once" |
| PJUI-13 | A tap outside closes only an untouched form. Leaving the page during a save keeps the sheet until it is saved, and what was typed if it fails | `projects-view.ts:100-135,320-335` | "leaving the page while a project is saved keeps its sheet until the save is made, and what was typed if it fails" |
| PJUI-14 | One Escape closes only the top sheet; sheets make the page behind inert, are `role="dialog"` with `aria-modal`, and give the focus back | `dom.ts` | "one Escape closes only the sheet on top, and a failed one behind it shows with what was written and why", "a sheet over another page keeps the focus, and Cancel only closes it" |

## Hazards: what the Go or TypeScript version gives for free
- Fit result: the add-on reads xterm's private cell size and takes off 14 px for the scrollbar when there is scrollback (`terminal/xterm-adapter.ts:288-298`). Another emulator with a cell a fraction of a pixel different gives other `cols` and `rows`, which resizes the real Herdr terminal.
- Things the page reaches into: `.xterm`, `.xterm-screen` (its box, and the target of synthetic wheel events), `terminal.element`, `terminal.textarea` with inline `top`, `left`, `height`, `buffer.active` {type, viewportY, baseY, cursorX, cursorY}, `modes.mouseTrackingMode`, `onBinary` and `attachCustomWheelEventHandler` (`terminal/xterm-adapter.ts:127-286`).
- Event order: the page's capture listeners for paste, wheel, touch, mousedown and keydown sit on the host and must run before the emulator's own (`terminal/xterm-adapter.ts:121,196,235-238`, `terminal-page.ts:264-348`).
- Mouse encodings X10, VT200, drag, any, SGR and SGR-pixels, and Shift+wheel giving no report, are xterm's (bundle `consumeWheelEvent`, `kp`).
- xterm sends arrow keys for the wheel when there is no scrollback; the page only avoids it by answering false (`terminal/xterm-adapter.ts:130-143`).
- `terminal.write` calls back once parsed; the queue relies on that for back-pressure and for `reset` not landing in the middle of a write (`terminal/xterm-adapter.ts:359-373`).
- xterm answers queries itself (DA1, DA2, DSR, cursor position, DECRQM, colour queries). Leaving one out can hang a program on a core terminal; answering twice breaks one (bundle).
- Phone typing depends on xterm's textarea handling: key code 229, composition, and `insertText` without a key press, which works only with screen reader mode off (`terminal/screen-reader.ts`, bundle `_inputEvent`).
- The contrast rule 4.5 is xterm's algorithm, on every cell, also truecolour (`terminal/xterm-adapter.ts:71`).
- Widths come from the grapheme add-on's Unicode tables and must match Herdr's own counting (`terminal/xterm-adapter.ts:99-102`).
- xterm adds `<style>` elements to the page, and both renderers set element styles, which the policy allows with `style-src 'unsafe-inline'` (`internal/server/server.go`, `securityHeaders`). WebAssembly would need `script-src 'wasm-unsafe-eval'`, which it does not have.
- Unicode property tables in regular expressions: `\p{C}`, `\p{Z}`, `\p{M}`, `\p{L}`, `\p{N}`, `\p{P}`, `\p{S}`, `Default_Ignorable_Code_Point`, `Variation_Selector`, emoji properties, script extensions, and NFC (`ticket-send.ts:14,33-55`, `tickets-model.ts:233-260`, `ticket-markdown.ts:333-338`, `terminal/keys.ts:22`, `terminal/agent-rows.ts:34`). The server must agree on `keptNote`, or Send is refused.
- Regular expression details: sticky `y` flag, lookbehind, and `\s` including U+00A0 and U+FEFF (`ticket-send.ts:41-42`, `ticket-markdown.ts:337-338`).
- String length counts UTF-16 units in message limits, but characters for commands and keys (`shared-model.ts:49`, `terminal/agent-rows.ts:34`, `terminal/keys.ts:22`).
- `TextDecoder` drops a byte order mark and replaces bad bytes, one mark per bad sequence (`shared-viewer.ts:23`, `ticket-view.ts:727`).
- `URL` normalises the host shown in Open link? (punycode, case, user info, odd slashes); it must be the parser of the browser that opens it (`terminal/link-sheet.ts`).
- `URLSearchParams` writes a space as `+` and escapes `:`; hashes, bookmarks and notification links depend on it (`shared-model.ts:363-381`, `terminal-route.ts`, `terminal/session.ts:149`).
- JSON key order is used to compare filters, questions, unsent changes and what is painted (`projects-model.ts:13-21`, `tickets-view.ts:551`, `ticket-view.ts:144-160`).
- Native `<dialog>` gives focus trapping, the top layer, Escape and focus return for Send keys and Open link? (`terminal/keys-sheet.ts:60-125`, `terminal/link-sheet.ts`); `inert` does it for the other sheets (`dom.ts`).
- `window.confirm` blocks everything, frames included, while the take-over question is open (`terminal-page.ts:616,926,942`).
- The file picker opens only inside the tap that asked for it, so nothing may wait before `input.click()` (`terminal/reader-view.ts:740-790`).
- `fetch` with a `Blob` body streams picked files from disk with a known length and never holds them in memory (`terminal/file-uploads.ts:44-68`).
- `IntersectionObserver`, `ResizeObserver` and `visualViewport` drive older history, fitting, tap guards and the on-screen keyboard (`terminal/reader-view.ts`, `terminal-page.ts:301-330,759-765`).
- Text viewing, audio and video rely on the server's HTTP ranges (`Content-Range` total) (`shared-viewer.ts:16-24`).
- `crypto.getRandomValues` works on plain http addresses; `crypto.randomUUID` and `crypto.subtle` do not (`tickets-model.ts:843`).
- `localeCompare` breaks sort ties (`shared-model.ts:187-196`); `Array.sort` is stable.
- Times use the browser's time zone and clock (`shared-model.ts:308-332`, `tickets-model.ts:750`).
- `dir="auto"`, `<bdi>` and `unicode-bidi` keep hostile names in place (`ticket-names.ts`, `ticket-markdown.ts:42-52`).

