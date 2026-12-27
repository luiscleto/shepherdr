# app

The program: start-up, commands, the log, the page's files and the process that restarts the server.

## Two processes

What a person starts is the parent. It checks the command line, then runs the same program again with `:server` as its first argument and `SHEPHERDR_SERVER` in its environment. Without that variable `:server` is an unknown command.

- The parent sends one byte to the server for each SIGINT or SIGTERM it gets. The first byte asks for a stop, the second ends it at once. The server ignores the signals themselves, so one that reaches both counts once.
- When the parent is gone the server's input ends, and it stops too.
- When the server ends with 0, 1 or 2, the parent ends with the same code. When SIGINT or SIGTERM ended it before it could listen for them, the parent ends with 0. Anything else is a fault, and the server starts again. At the fifth fault within a minute the parent says so and ends with 1.
- After a fault, nothing in memory is left. Every part must be able to start again from what it has stored.

## Where new parts go

| | |
|---|---|
| Addresses | `addresses.blood`, and only there: a name in `Public` or `Private`, a line in `add_routes`, and a line in `App.answer`. Two equal addresses stop the program at its start, and a name without an answer doesn't compile. |
| What all connections share | `App` in `server.blood` |
| Shared files, tickets, their socket, and typing for them | `agents.blood` |
| Shared files for the page: addresses, the list on Home, which list a page shows | `shared_files.blood`. `file_answer.blood` sends parts of a file and answers `If-…` as Go's `ServeContent` does. |
| `access` and `-reset-notifications` | `access_commands.blood` |
| Something behind sign-in | A handler gets an `access.Caller` and just answers: `App.answer_signed_in` holds that back and sends it while the sign-in counts; the end of the sign-in breaks it off. Whatever the handler changes, or sends in parts with `flush`, goes through `App.guard` with a `Visit`, so that nothing goes on after a sign-out. A page, and what sends in parts, takes its `Visit` from `App.sit` and gives it back with `App.leave`; then `App.send` sends. All of it is in `sign_in.blood`. |
| Notifications: the page's requests, and what sign-in and `push` know of each other | `notices.blood`. `App.push` hears of what happens: `heard_core`, `heard_tui`, `shared`, `ticket_changed`, `ticket_stopped`. None of these waits. |
| What the Herdr TUI's changes set off | `TuiListener` in `herdr_tui.blood` |
| What Herdr Core's reads set off | `CoreListener` in `herdr_core.blood` |
| What a person does with a Herdr from Home | `actions.blood`. `herdr.actions` does it, and Home, notifications and sent files hear of it from the Herdrs. |
| The Herdr app | `App.core.app`, if its actions are on. `window.blood` keeps asking whether its window is open. |
| Files that people send to agents | `files.blood`: the address, both Herdrs' upload folders, and what they hear of closed spaces |
| What Home's connection sends and hears | `App.home` |
| Work before the server ends | Beside `stop_agents` and `wait_for_agents` in `serve_on`. `std.sys.Process.exit` follows, so nothing after it runs. |
| Threads and files a part needs for itself | `OWN_THREADS` and `OWN_FILES` in `server.blood` |

Log with `std.Log.info("…", [.Str("name", value)])`. `log.blood` gives these calls today's form, so a part doesn't have to know `app`.

## Building

The page is built by `page/shell/build.sh`; today's manifest and icons are added. The terminal's files are downloaded once and checked (`page/bloodterm`); set `BLOODTERM` to the release's file to build without a network. The page's files are put into the program by `blood/tools/embed`. `files/index.blood` is its result for an empty folder, so that everything compiles without a page; the program then answers `503` for the page, as today's does. A build with the page, from `blood/`:

```sh
app/build.sh $NEW_FOLDER                       # the program is $NEW_FOLDER/shepherdr
PAGE=../web/dist app/build.sh $NEW_FOLDER      # with today's page, to compare files
```

Browsers keep the files whose names start with `kept-`: scripts, WebAssembly, styles, fonts and everything of the terminal's. `app/keep` puts one hash of all of them into their names and into index.html. The program has `kept-HASH-page.js` at `/kept/HASH/page.js`, for a year and `immutable`.

- **A new address for a new content:** when one of these files changes, all of them get another address. So after an update that changes the page a browser loads all of them again, about 1.1 MB.
- **What browsers ask for each time,** as before: index.html, the service worker, the manifest and the icons. Only index.html names the hash, so an ordinary reload after an update shows the new version.
- **A hash that isn't this program's** comes from a page that was open during an update. It gets this program's file with `no-store`. Under `/kept/`, a name that isn't a kept file is a 404 with `no-store`, never index.html.
- **Each kept file is also at its plain address,** such as `/bloodterm/view.js`, and is asked for each time there. Pages of 0.1.0 use these addresses, and so does the second try for the terminal (`openTerminal` in `js/page.js`).
- **Between kept files, use addresses beside their own** (`./page.wasm`, not `/page.wasm`). Otherwise the browser loads a file twice.

A page without `kept-` files, such as today's, is asked for file by file.

**Shorter forms.** The build puts a Brotli and a gzip form beside each file that gets at least a twentieth smaller, so a page can't have files named `*.br` or `*.gz` itself.

- **Brotli** comes from the `brotli` command, in `page.sh`. Without the command the page has gzip only, and `page.sh` says so; a release refuses such a page. `index.html` has no Brotli form, because `app/keep` still changes it.
- **gzip** comes from `app/gzip`, which also unpacks each Brotli form and compares it with its file.
- **Browsers** take Brotli only over HTTPS and from `localhost`. Over plain `http` to another machine they get gzip.

A browser gets the form it likes best, Brotli if it likes both the same, and the plain one if it takes neither. Each form has its own ETag, made from its content, so a browser that has the file and asks for it gets a 304. This differs from today's program on purpose, and only the page's own files do it. `Range` is ignored, as today.

`build.sh` works on a copy of the sources in the new folder, so the page's files never land beside them. Options for `blood build` can follow, such as `--target aarch64-unknown-linux-gnu`. `page.sh` makes only the page's files. `release.blood` stays empty here; `scripts/release/package.sh` has it filled in for a release.

## Checks

`program_tests.blood` runs the whole program inside a test. It holds the content policy with the other headers of every answer, and that nothing is sent or typed after a sign-out, a revoke or the end of a sign-in's time. The checks here compare with today's program.

```sh
python3 app/check/commands.py $TODAY $NEW_FOLDER/shepherdr $EMPTY_FOLDER 13310     # command lines
python3 app/check/stops.py $TODAY $NEW_FOLDER/shepherdr $EMPTY_FOLDER 13313        # stops, faults, restarts
python3 app/check/pages.py PORT $NEW_FOLDER/page          # every form of every page file, from a running program, and what browsers may keep
python3 app/check/joined.py $TODAY $NEW_FOLDER/shepherdr $HERDR_CORE $SHORT_NEW_FOLDER 13310   # beside today's on one Herdr Core
python3 app/check/signed_in.py $TODAY $NEW_FOLDER/shepherdr $HERDR_CORE $SHORT_NEW_FOLDER 13310 $CHROMIUM $HERDR   # passkeys, sign-out, revoke, expiry
python3 app/check/stuck_ends.py $TODAY $NEW_FOLDER/shepherdr $HERDR_CORE $SHORT_NEW_FOLDER 13310   # ends sign-ins whose browsers take nothing of an answer, or stop halfway through sending
python3 app/check/other_tab.py $NEW_FOLDER/shepherdr - $HERDR_CORE $SHORT_NEW_FOLDER 13310 $CHROMIUM   # several tabs while one checks the passkey, signs out or is revoked; no Herdr runs
python3 app/check/tickets.py $TODAY $NEW_FOLDER/shepherdr $HERDR_CORE $HERDR_TUI 13310 $TOOLS SCENE…   # tickets, typing and shepherdr ticket beside today's
python3 app/check/ticket_rows.py $TODAY $NEW_FOLDER/shepherdr $HERDR_CORE $SHORT_NEW_FOLDER 13310 $HERDR   # the rows of parity/tickets.md, many at a time, and each in the other's folder
python3 app/check/shares.py $TODAY $NEW_FOLDER/shepherdr $HERDR_CORE $SHORT_NEW_FOLDER 13310 $HERDR $CHROMIUM   # shared files, shepherdr share, deleting and the page (both sizes) beside today's; see its parts
python3 app/check/lost_list.py $TODAY $NEW_FOLDER/shepherdr $HERDR_CORE $SHORT_NEW_FOLDER 13310   # shared files whose list was lost, emptied or put back beside today's; a few seconds, no Herdr runs
python3 app/check/ticket_page.py $TODAY $NEW_FOLDER/shepherdr $HERDR_CORE $SHORT_NEW_FOLDER 13310 $CHROMIUM $HERDR   # tickets on the page, both sizes, beside today's; see its parts
python3 app/check/ticket_page_rows.py $TODAY $NEW_FOLDER/shepherdr $HERDR_CORE $SHORT_NEW_FOLDER 13310 $CHROMIUM   # what agents and people do to each other's tickets on the page, both sizes, beside today's
python3 app/check/joined_tui.py $TODAY $NEW_FOLDER/shepherdr $HERDR_CORE $SHORT_NEW_FOLDER 13310 $HERDR   # beside today's on one Herdr TUI
python3 app/check/rows.py $TODAY $NEW_FOLDER/shepherdr $HERDR_CORE $SHORT_NEW_FOLDER 13310 $HERDR PART…   # starts, addresses, kills, endings and lists; see its parts
python3 app/check/open_files.py $TODAY $NEW_FOLDER/shepherdr $HERDR_CORE $SHORT_NEW_FOLDER 13310 $HERDR   # 60 terminals with `ulimit -n 256`, and what limit herdr gets
python3 app/check/slow_readers.py $NEW_FOLDER/shepherdr $SHORT_NEW_FOLDER 13310   # 1,500 clients who take the page as slowly as they like, and how others are answered; `/page.wasm 8` after it for eight processors
python3 app/check/slow_bodies.py $NEW_FOLDER/shepherdr $SHORT_NEW_FOLDER 13310   # the same with clients who send a body a byte at a time, and people on slow phones beside them; `8` after it for eight processors
python3 app/check/first_start.py $TODAY $NEW_FOLDER/shepherdr $HERDR_CORE $SHORT_NEW_FOLDER 13300   # every order in which Herdr Core can start, beside today's; uses twenty ports
python3 app/check/files.py $TODAY $NEW_FOLDER/shepherdr $HERDR_CORE $SHORT_NEW_FOLDER 13310 $HERDR   # sending files, to both Herdrs
python3 app/check/upload_starts.py $TODAY $NEW_FOLDER/shepherdr $HERDR_CORE $SHORT_NEW_FOLDER 13310 $HERDR   # what sending files leaves for the next start, broken state files, slow bodies
python3 app/check/kept.py $TODAY $NEW_FOLDER/shepherdr $HERDR_CORE $SHORT_NEW_FOLDER 13310 $CHROMIUM   # an unsent message with files, on a phone
python3 app/check/keyboard.py $TODAY $NEW_FOLDER/shepherdr $HERDR_CORE $SHORT_NEW_FOLDER 13310 $CHROMIUM   # one tap is enough while a phone's keyboard is open; today's needs two
python3 app/check/message.py $TODAY $NEW_FOLDER/shepherdr $HERDR_CORE $SHORT_NEW_FOLDER 13310 $HERDR $CHROMIUM   # the message box over the terminal and in Reader, on a phone, with both Herdrs; a folder after it for pictures
python3 app/check/typing.py $TODAY $NEW_FOLDER/shepherdr $HERDR_CORE $SHORT_NEW_FOLDER 13310 $HERDR $CHROMIUM   # letters change nothing around the terminal on a phone, what is tapped meanwhile goes after them, and what is typed after a key behind it, with both Herdrs
python3 app/check/terminal.py $TODAY $NEW_FOLDER/shepherdr $HERDR_CORE $SHORT_NEW_FOLDER 13310 $CHROMIUM   # links, pastes, held keys and watching in the terminal itself, on a phone and a computer
python3 app/check/opening.py $TODAY $NEW_FOLDER/shepherdr $HERDR_CORE $SHORT_NEW_FOLDER 13310 $CHROMIUM 200 4 5   # measures how long a terminal takes to show its text, on a slow line and processor
python3 app/check/sizes.py - $NEW_FOLDER/shepherdr $HERDR_CORE $SHORT_NEW_FOLDER 13310 $CHROMIUM $HERDR   # opening a terminal on a phone gives it one size, however it is opened, with both Herdrs
python3 app/check/update.py - $NEW_FOLDER/shepherdr $HERDR_CORE $SHORT_NEW_FOLDER 13310 $DRIVER $OTHER_VERSION   # another version takes over while a browser has the page, there and back; DRIVER is chromedriver or geckodriver
python3 app/check/search.py $TODAY $NEW_FOLDER/shepherdr $HERDR_CORE $SHORT_NEW_FOLDER 13310 $HERDR $CHROMIUM   # Search in a terminal, with a finger and a mouse, with both Herdrs, and how far back it finds something; a folder after it for pictures
python3 app/check/upload_folders.py $TODAY $NEW_FOLDER/shepherdr $HERDR_CORE $SHORT_NEW_FOLDER 13310 $HERDR   # their folders and records, also damaged ones and each other's
python3 app/check/flood.py $TODAY $NEW_FOLDER/shepherdr $HERDR_CORE $SHORT_NEW_FOLDER 13310      # speed under a flood; needs a quiet machine
python3 app/check/window.py $TODAY $NEW_FOLDER/shepherdr $HERDR_CORE $SHORT_NEW_FOLDER 13310   # the Herdr app's window, with a stand-in for herdr-app
go build -C herdr/actions/check/_go -o $NEW_FOLDER/side side.go && python3 app/check/actions.py $TODAY $NEW_FOLDER/shepherdr $HERDR_CORE $SHORT_NEW_FOLDER 13310 $CHROMIUM $HERDR $NEW_FOLDER/side core   # Home's actions in a browser; also tui, edges and sign_out
unshare --map-root-user --net --mount python3 app/check/notices.py $TODAY $NEW_FOLDER/shepherdr $HERDR_CORE $SHORT_NEW_FOLDER 13310 $CHROMIUM $HERDR   # notifications, with a push server of its own
python3 app/check/day.py $TODAY $NEW_FOLDER/shepherdr $HERDR_CORE $HERDR_TUI $HERDR_APP $CHROMIUM $SHORT_NEW_FOLDER 13310   # a person's day beside today's: every page, both Herdrs, both sizes, with pictures in report.html
unshare --map-root-user --net python3 app/check/state.py $TODAY $NEW_FOLDER/shepherdr $HERDR_CORE $SHORT_NEW_FOLDER 13310 $CHROMIUM   # a state folder from today's program to this one and back
python3 app/check/long.py $TODAY $NEW_FOLDER/shepherdr $HERDR_CORE $SHORT_NEW_FOLDER 13310 $HERDR_TUI 120 $CHROMIUM   # both in use for 120 minutes: memory, threads, open files, CPU. With `signed-in` at the end everybody signs in, out and in again
python3 serve/check/compare.py $TODAY_PORT $PORT program 9000               # both running with -no-sign-in
```
