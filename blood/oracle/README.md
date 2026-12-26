# Recorded samples

What today's Shepherdr (Go v0.10.3, `9fbe1c9`) really does, recorded so that the Blood version can be compared with it. Nothing here is typed by hand: each file comes from running the Go code, a real Herdr Core or a real browser. The rows named below are in `docs/bloodhound/parity/`.

## File format

`.tsv` files hold one sample a line, with the names of the columns on the first line. Fields are separated by a tab. Inside a field, `\\` is a backslash and `\xNN` is one byte, always two lower-case hex digits. Everything else is printable ASCII and stands for itself. So a reader needs no JSON and no Unicode.

An empty error or refusal means it was accepted.

`go/` is something else: copies of samples that the Go version's own tests read, and of its lists of programs and shortcuts. They are taken from `internal/herdr`, `internal/server`, `internal/tickets` and `web/src/terminal`, as of `0a423fc`. Here they don't change when that version does.

## Recording again

```
TMPDIR=<a folder on disk> blood/oracle/record.sh rules [output folder]
```

```
TMPDIR=<a folder on disk> [HERDR_APP=<path of herdr-app>] blood/oracle/record.sh messages [output folder]
```

`rules` and `tickets` need only Go. `messages` also needs `herdr-core` (0.1.23 here) on PATH; without `HERDR_APP` the scene `home-app-closed` is left out. It starts its own Herdr Core and Shepherdr for each scene and stops them. One scene runs at a time; `ORACLE_JOBS=6` runs all at once.

```
TMPDIR=<a folder on disk> [CHROMIUM=<path>] blood/oracle/record.sh passkeys [output folder]
```

```
TMPDIR=<a folder on disk> [CHROMIUM=<path>] blood/oracle/record.sh xterm [output folder]
```

```
TMPDIR=<a folder on disk> blood/oracle/record.sh tickets [output folder]
```

`passkeys` needs Chromium (159 here), `xterm` needs Chromium and `herdr-core`.

- **Ports:** `ORACLE_PORT` is the first port, 13140 without it. `messages` uses six from there, `passkeys` three and `xterm` two. Give each its own when running two at once.
- **Folder:** the path of `TMPDIR` can have 51 characters at most, because Herdr Core puts sockets below it and Linux allows 107 for a whole path. Each run leaves a folder `o-…` there for you to delete.

Run all of it in an environment without your own Herdr's variables. The recorders are in `_record/`, which Go ignores. The script lays them over the module for one command (`go test -overlay`), so they can call unexported functions while the source stays untouched. To check that nothing changed, record into another folder and compare: `diff -r <folder>/rules blood/oracle/rules`. The files under `rules/` are the same every time. Those under `messages/` differ in IDs, times and in how the output of a program is cut into pieces. Those under `xterm/` are the same each time with the same Chromium and fonts.

## rules/: what `core/` must do

| File | What it holds | Proves |
|---|---|---|
| `json-write.tsv` | Go's JSON for strings, names, numbers, empty and missing values, raw values and indentation. `string-plain-line` is the form of `--json`. | Hazards on JSON writing |
| `json-read.tsv` | What Go reads from good and bad documents, by a sample type with every kind of field (in `_record/go/internal/shares/go_json_record_test.go`). `value` leaves out fields that kept their first value. It is given after an error too, because some callers use it. | Hazards on JSON reading |
| `json-depth.tsv` | The nesting limit | same |
| `ticket-size.tsv`, `ticket-size.json` | The 512 KiB rule. Put `filler` after the `@` in the JSON file that many times, written the way Go writes it, to get the file with that length and hash. | TICK-36 |
| `ticket-full.tsv` | When a ticket counts as full | same |
| `quote.tsv` | `%q`, the value in a log line, and a query value | Hazards on `%q`, log quoting and destinations |
| `strings.tsv`, `equal-fold.tsv` | Case, trimming, words, repair of bad UTF-8, counting, padding | Hazards on Unicode |
| `normalise.tsv` | NFKC and NFKD, with the joiner that `x/text` puts after 30 marks | Hazard on NFKC and NFKD |
| `unicode.tsv` | Go's own Unicode 17 tables, to generate `core/text` from | Hazard on Unicode 17 |
| `ticket-text.tsv`, `same-label.tsv`, `lookalikes.tsv` | The text rules of tickets and project names | TICK-28 to TICK-34, PROJ-03, PROJ-04 |
| `handles.tsv` | Terminal keys and their hashed handles | SHARE-34, TICK-56 |
| `notification-text.tsv` | Cleaning and shortening of names | PUSH-50 |
| `sizes.tsv`, `parse-size.tsv` | Sizes shown and read | UP-04 (limit), size texts in SHARE |
| `file-types.tsv`, `upload-names.tsv` | Types and tags by name; safe names | SHARE-67, UP-14, UP-17 |
| `times.tsv` | Times read, written and shown in six time zones; durations | Hazards on times |

In `json-read.tsv`, `mode` is how the caller reads: `all` takes the whole input as one value (`json.Unmarshal`), `first` takes one value and leaves the rest (`Decoder`), `first-strict` also refuses unknown names. `then` is what a second read finds.

In `unicode.tsv`, sets have ranges (`from`, `to`) and maps have a `value`. `nfkd` is the whole decomposition of one character, without Hangul, which follows from the standard's rule. `compose` gives the character that `from` and `to` join to. `fold` leads from a character to the next one that `strings.EqualFold` takes as the same.

| File | What it holds | Proves |
|---|---|---|
| `terminal-commands.tsv` | What Shepherdr makes of each message a terminal page may send: a view, bytes for Herdr Core (`1:` is the first chunk, in base64), a size, a key name, or a refusal | TERM-16 to TERM-19, TERM-32 |
| `terminal-keys.tsv` | The names of keys for both Herdrs, or why there is none. Each digit of the second column is one held key. | TERM-34, TERM-35 |
| `terminal-queries.tsv` | The queries of the terminal stream and of Reader's older output | TERM-02, TERM-04 |

## messages/: Home and terminals on Herdr Core

Each file is one scene with a real Herdr Core 0.1.23, in the order things happened. `between` is `page` (browser and Shepherdr) or `core` (Shepherdr and Herdr Core), and `connection` counts the connections of each. `from` is the side that sent it.

| `form` | Meaning |
|---|---|
| `step` | What the scene does next; `payload` says it |
| `open`, `message`, `end` | A WebSocket's address, its messages (`kind` is text, binary, ping or pong), and how it ended |
| `refused` | The answer to a WebSocket opening that failed |
| `request`, `reply` | A plain HTTP request and its reply, in bytes |
| `bytes` | What went over a WebSocket's connection, in bytes |
| `line` | One line of Herdr Core's plain connection |
| `frame` | One frame of its framed connection: `channel`, `kind` (data, credit, close or resize) and the payload |

- `kind` is `same as line N` where a long payload was already written on line N of the file. Only the first two heartbeats, pings and pongs of each connection are kept.
- `<epoch>` and `<handle>` stand for values that are random each time. The folder of the recording is replaced by a made-up path of the same length, so that lengths still fit.
- Repeated reads in `terminal.tsv` are Home's own, which run beside the page.

| File | Scene | Proves |
|---|---|---|
| `home.tsv` | Herdr Core starts, terminals run and stop, every status, the layout's spaces, tabs and names, turns and `herdr.seen`, pins, helpers, terminals that wait for a place, unknown layout parts | HOME-01 to HOME-05, HOME-09, HOME-10, HOME-12, HOME-13, WEB-68, WEB-69 |
| `home-lost.tsv` | A layout that can't be read, Herdr Core restarting, stopping and coming back, a broken connection, a second page meanwhile, the limit on what a page may send | HOME-06 to HOME-09, HOME-11 (size), HOME-14, WEB-67 |
| `home-app-closed.tsv` | The Herdr app is installed and its window is closed, which adds actions | HOME-04 (`app_window`, `actions`) |
| `terminal.tsv` | Watching, controlling, input, keys, sizes and who holds them, release, marking as seen, the alternate screen, Reader's older output, and each way a stream ends | TERM-01, TERM-06, TERM-07, TERM-10 to TERM-14, TERM-16 to TERM-22, TERM-25 to TERM-29, TERM-31, TERM-33 |
| `terminal-refusals.tsv` | Refused queries and WebSocket openings with their whole replies, and 15 connections in bytes, one for each way a frame can be wrong | TERM-02 to TERM-04, WEB-37, WEB-65 to WEB-67 |
| `signed-in.tsv` | Sign-in is on: pages without a sign-in, and what closes when one signs out, is revoked, or ends by itself. The devices in it are made up. | TERM-03 (401), TERM-15, HOME-11 (sign-in) |
| `page.tsv` | Today's page in Chromium: Home, a terminal, typing, a smaller window, a paste, Release and Control. It is written by `record.sh xterm`. | What the page itself sends: view, sizes, `keep`, input, release |

`record.sh messages` ends with a check: Go's projection is run again on the recorded Herdr Core replies, and every live Home message must come out of it. One thing comes from the disk instead: `checkout_path`, which Shepherdr looks up in the background. So a Home can go out without it first.

Not in here: the layout is written by the recorder and not by the Herdr app, the app's window is never open, and there is no Herdr TUI.

## passkeys/: trusting and signing in

| File | What it holds | Proves |
|---|---|---|
| `browser.tsv` | Chromium with its virtual authenticator: today's page trusts a device and signs in, then a script on the page does the same with ES256, RS256 and EdDSA, a backed-up passkey and a security key, and with devices that can't be used. Each request and reply about signing in, and the exact `access.json` after each step. | AUTH-15, AUTH-30 to AUTH-35, the stored form |
| `cases.tsv` | 947 finish requests, one a line, with Go's answer, the check that refuses it, and the credential it stores | AUTH-35 to AUTH-42 |
| `stored.tsv` | `access.json` files with credentials in older or odd shapes: the error, or the credential as Go writes it next | AUTH-21 |
| `states/*.json` | The `access.json` files that the cases start from, byte for byte | same |

A case is self-contained: take `states/<state>.json`, let the ceremony have `challenge`, set the clock to `time`, and send `body`. `kind` is `trust`, `sign-in`, or `reauth`, which confirms a sign-in that is there: the state's first session. For a `trust` case the invitation's token is in `invitation`. The origin is always `https://shepherdr.example`. `answer` is `accepted` or Shepherdr's own error; `check` is what the library said, with its cause. A refused case stores nothing.

- For each of the ten algorithms, `new.json` leads to `<name>-trusted.json` and that to `<name>-signed-in.json`. The new session's digest and the trust ID are random.
- Chromium's authenticator makes only ES256, RS256 and EdDSA. Go made the keys and responses of the other seven, and all of the bad ones. No private key is kept, so a new recording has new keys.
- `devices.json` has a device for each algorithm, one that counts from 0, one that can be backed up and a revoked one. `reauth-done.json` and `reauth-done-by-another.json` come from it by a confirmation. In `older.json`, credentials have the shape of an older library, unknown fields, or both, and `older-signed-in.json` is what a sign-in makes of it.
- `odd-keys.json` (ES256), `odd-es384.json`, `odd-es512.json`, `odd-rsa.json` and `odd-eddsa.json` have bad public keys. Go stores them without a look when the statement is `none`. For each there is a `trust` case, one where the key signs its own statement (`packed by the key itself`), and one that signs in with it.
- **Go accepts some of these at sign-in, and for a few of them anyone can sign.** Their names end with `signed without a private key`: Ed25519 keys of small order, and an RSA modulus that is a prime. Whether the Blood version copies that is not decided here.
- The signatures that no honest device makes (`ES512: r is 0`, `RS256: a byte after the hash`, `EdDSA: S is the group's order` and so on) are made with plain arithmetic in `_record/go/internal/access/passkeys_forged_record_test.go`.
- Certificates of the formats `tpm`, `android-key`, `android-safetynet`, `apple` and `compound` are not in here: they need a maker's real device. `packed` and `fido-u2f` are, with a made-up certificate.

`record.sh passkeys` ends with a check: every case, and every response of the browser, goes through Go once more and must give the same answer and the same stored credential.

## push/: notifications

| File | What it holds | Proves |
|---|---|---|
| `public.tsv` | Which addresses count as public: both ends of every block that doesn't, their neighbours, and 600 made-up ones | The rule that keeps notifications away from private addresses |
| `seal.tsv` | Encrypted messages, with the keys and random numbers they were made from. All of them are made up. | The encryption |
| `events.tsv` | 200 things that happened to Herdrs, files, devices and tickets, and what is logged and sent for each | Which message goes to whom |

`push/README.md` says how to record them again. `seal.tsv` has other keys each time.

## xterm/: the terminal in today's page

Today's page (xterm.js 6.0.0, fit 0.11.0, unicode-graphemes 0.4.0) in headless Chromium 159, with a real Herdr Core terminal behind it. The recorder writes the samples straight into the page's emulator, and keeps Herdr Core's own drawing out meanwhile. What the page sends is read from its WebSocket. The window is 420 by 300, which gives 46 columns and 9 rows, unless a file says otherwise. Columns and rows count from 0.

| File | What it holds | Proves |
|---|---|---|
| `screens.tsv` | About 50 samples of output and the screen that each gives | Hazards on widths, contrast, colours and bad UTF-8 |
| `reflow.tsv` | Long lines, wide characters, colours, scrollback and the alternate screen, before and after five changes of the window | Wrapping and reflow |
| `sizes.tsv` | The cell, the area and the columns and rows that fit, by window, device scale and font size | FULL-15 to FULL-24 (desktop), hazard on the fit result |
| `replies.tsv` | What the emulator answers to a program's questions, while controlling and while watching | FULL-17 |
| `replies-core.tsv` | The same questions from a real program: what it is told, and what of that comes from the page | FULL-17, hazard on queries |
| `keys.tsv` | The bytes sent for each key with each modifier, in the modes a program can ask for, on the number pad and other layouts; a held key; scrolling by key | FULL-44 to FULL-46, FULL-50 |
| `paste.tsv` | Pastes | FULL-47 |
| `composing.tsv` | Input methods and dead keys | FULL-48, FULL-49 |
| `selection.tsv` | Each gesture, what it selects, what Copy takes, and pasting by key | FULL-25 to FULL-29 |
| `mouse.tsv` | What is sent for the mouse and the wheel in each mouse mode | FULL-26, FULL-33 to FULL-35 |
| `screen-reader.tsv` | The hidden rows, the announcements and the input box | FULL-43, FULL-53, FULL-54 |
| `phone.tsv` | A touch device: its sizes, screen reader support, key code 229, text without a key press, and typing that is never confirmed | FULL-48, FULL-49, FULL-51, FULL-52 |

In `screens.tsv` and `reflow.tsv` a sample starts with the `bytes` written, one line for each write. `<reset>` is the emulator's own `reset()` and `clear()`, which the page calls before a complete frame. Then comes `screen`, and one line for each row of the scrollback and the screen, down to the last one with something on it.

- `row` has a `+` when the row goes on from the one above.
- `widths` has a digit for each column, 0 for the second half of a wide character. It is empty when all are 1, and later ones that are 1 are left out.
- `looks` is what the emulator keeps, by columns: `fg 1` is a palette colour, `fg #...` a full one.
- `painted` is what Chromium really shows where it differs from plain text, after the contrast rule. The cursor is held in the first half of its blink.

Two things to know when comparing. The clipboard and the last selection belong to Chromium, not to the terminal: middle clicks in `mouse.tsv` paste what the drag before them selected. And the font size on the page is always 14; the other sizes were set on its emulator.

Not in here: Firefox, a Mac, a real phone, and touch gestures.

## tickets/: tickets, projects and the command

| File | What it holds | Proves |
|---|---|---|
| `scripted.tsv` | One history of 1,200 steps that goes through every rule and refusal, stops at odd moments and wrong files in the folder | TICK, PROJ |
| `random-1.tsv` | A random history of about 400 steps, with whole answers left out | The same |
| `commands.tsv` | `shepherdr ticket`: its arguments, the request it sends, Shepherdr's answer, the exit code and what it prints | TICK, "Commands" |

A history runs today's `internal/tickets` and the ticket parts of `internal/server` with a clock that only moves between steps. The random bytes of a step are SHA-256 of the seed, the step, the draw and the block. So the files are the same byte for byte in every run.

- `step` is JSON. `do` says what happened: `ask` is a command's request, `page` a change on the page, `world` what the Herdrs show and what a fresh read of them says, `files` what somebody else did to the folder. `look` lists every file with its permissions, size and digest.
- `answer` is the answer, then a line for each ticket that was saved, each text that was typed and each line of the log, and `changed` when the lists changed. A long answer is a `digest`: the first 8 bytes of its SHA-256.
- Go's own type names in errors, and the random names of unfinished files, are left out.

`blood/tickets/check` runs them. Live comparison takes other seeds: `ORACLE_SEEDS=100-119` records those random histories only, `ORACLE_STEPS` says how long they are, `ORACLE_DAMAGE=25` then opens the folder that often with damaged files, and `ORACLE_FULL=1` keeps whole answers. `ORACLE_SEED=5` gives other commands. `churn_test.go` changes tickets until it is killed, and `churn.blood` does the same, so that both can take turns on one folder.

One in some ten thousand steps differs from run to run: a text on its way ends beside the page's request, so today's Shepherdr answers with the ticket before or after it. Record the seed again to tell.
