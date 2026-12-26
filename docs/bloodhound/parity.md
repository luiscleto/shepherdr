# Parity checklist

Everything today's Shepherdr (v0.10.3, commit `9fbe1c9`) does that a person, an agent, a browser or Herdr can see. The Blood version is done when every row holds, apart from the exceptions the human approves in [decisions.md](decisions.md).

There are 995 rows. How each stands is in [ledger.md](parity/ledger.md). They are split by area so that each worker loads only its own:

| File | Sections | Rows |
|---|---|---|
| [access.md](parity/access.md) | CLI, WEB, AUTH, PUSH, REL | 212 |
| [herdr.md](parity/herdr.md) | TUI, CORE, HOME, TERM, WORK, UP | 184 |
| [tickets.md](parity/tickets.md) | SHARE, TICK, PROJ (server and commands) | 178 |
| [home.md](parity/home.md) | SHELL, HOMEUI, ACT, LOOK | 199 |
| [terminal.md](parity/terminal.md) | FULL, READ, KEYS, FILES, SHUI, TKUI, PJUI | 222 |
| [already-wrong.md](parity/already-wrong.md) | what looks wrong or odd today, from `ODD-01` on | |

Each row has an ID, what must stay the same, where it is in the Go or TypeScript source, and how to prove it. Each file ends with **Hazards**: behaviour that Go, a library or the browser gives for free and that is easy to lose in a port. Read them before writing code.

## Rules

- The source wins over the row, and the row wins over other documents. If they disagree, report it.
- "Word for word" rows cite the lines that hold the texts. Copy the texts from there.
- The items in `already-wrong.md` are ported as they are. Only the human can approve a fix, by number: see D10.
- A worker reports the IDs it proved and the evidence. A row without evidence is open.
- A row that can't be met goes to the human as a decision. It is never dropped quietly.

## How a row is proved

| Proof | What it means |
|---|---|
| A Go or web test name | The behaviour that test pins down. The test is ported to Blood with the same inputs and expected results. |
| diff | Run the Go and Blood programs on copies of the same data and compare output, files, HTTP answers or messages byte for byte. IDs, times and random values are replaced by placeholders first. |
| fixture | Recorded data read by both. Reuse `internal/server/testdata/page-messages.json`, `internal/herdr/testdata/` and `internal/*/testdata/`. |
| browser, phone | Do the same thing in both versions and compare what is seen, the computed styles and screenshots. |
| real Herdr | The same steps against an isolated real Herdr TUI and Herdr Core, on both versions. |

Some existing Go tests already talk to a running server or a real Herdr through an address or socket (`SHEPHERDR_REAL_URL`, `SHEPHERDR_REAL_HERDR_SOCKET`, `SHEPHERDR_REAL_HERDR_CORE_SOCKET`). `TestRealProductionHome` can be pointed at the Blood program unchanged.

## Corrections from the recordings

`blood/oracle/` holds what today's program really does, recorded and independently checked. Where it differs from a row, the recording wins:

- **Program queries (FULL-17 and the Hazard "xterm answers queries itself").** Herdr Core 0.1.23 answers nearly all of them itself. Of 26 questions the page answered two: `ESC[?6n` and the focus report. Core's colour answers differ from the colours the page draws.
- **TERM-12, TERM-33.** A page that is only watching and sends input with a request ID gets no more answers (ODD-50). Today's page never does that.
- **AUTH-39.** A bad key is stored when a device is trusted with format `none`, and refused only at sign-in.
- **AUTH-41.** The signature check accepts the other valid form of s, and any salt length. The origin check accepts `:443`, a path or query, user info and upper case.
- **FULL-27.** Only cells never written are dropped when copying. Spaces the program wrote are kept.
- **FULL-29.** Shift+Insert pastes too.
- **FULL-44.** Meta with an arrow, and Insert with Ctrl, send nothing. PgUp, PgDn and Insert with Alt send the plain form.
- **Reflow.** The wrapped line that holds the cursor isn't reflowed; Core's redraw hides this.
- **Emulator reset** keeps a hidden cursor and changed colours. **Bad UTF-8** in output is dropped without a mark.
- **JSON, "the last duplicate wins".** Repeated objects are merged, and list elements keep old fields. `-0` is refused for unsigned numbers, and `ſ` and the Kelvin sign match field names.

## Gaps in today's proof

- Herdr TUI's messages and those of shared files have no recordings. Both programs were run beside each other instead. Tickets are recorded, in `blood/oracle/tickets/`.
- The terminal was recorded in desktop Chromium with simulated input. No Firefox, Mac, real phone or touch gestures. Firefox 162 was compared later, side by side.
- Five attestation formats aren't recorded (D2 leaves them out).

## Stored files

These must open unchanged in both directions, so that the human can go back to the Go version at any time:

| File or folder | Rows |
|---|---|
| `access.json`, `access.lock` | AUTH-10 to AUTH-21 |
| `notifications.json` | PUSH-02 to PUSH-08 |
| Tickets and projects | TICK, PROJ |
| Shared files and their index | SHARE |
| Uploads and `uploads.json` | UP |
| What the browser keeps (settings, shortcuts, last view) | SHELL, KEYS, READ |

The Go version refuses files with fields it doesn't know. So the Blood version can't add a field to any of these files, not even a theme setting, or going back would fail.

## How this list was made

By reading all non-test source files at `9fbe1c9`. No program or test was run. The cited Go tests and source lines were checked to exist, and a sample of rows was compared with the source. What real runs corrected is under [Corrections from the recordings](#corrections-from-the-recordings).
