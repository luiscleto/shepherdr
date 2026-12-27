# terminal.tui: the Herdr TUI's terminals for a page

One page at one terminal, Reader's older output, and files that are typed into a terminal. Every open terminal is a `herdr` process, as in today's Shepherdr. Like `terminal.core`, it knows nothing about HTTP or WebSockets.

## A page

```blood
let program = terminal.tui.Program.find(socket)                     // .None: herdr is not on PATH
let bridge = terminal.tui.Bridge.new(program, socket, limit)        // one for the program

let target = terminal.tui.find(board, pane, terminal_id)            // .None: 404 Terminal unavailable
provide { sign_in } {                                               // and `Children`, see below
    terminal.tui.run(bridge, board, target, mode, size, as_bytes, who, from_page, wrote, to_page, wake, hang_up)
}
```

The channels, `wake`, `hang_up` and `SignIn` are the ones in [terminal/core/README.md](../core/README.md), and the server has the same to do for them. `as_bytes` gives the page the output of Herdr's lines as [bytes](../core/README.md#output-as-bytes). Three things are different:

- `who` is the sign-in of the page. Only a request with the same `who` can send files through this page.
- `mode` can also be `.Takeover`.
- `run` returns only when the `herdr` process has ended. After a sign-out it is killed at once. Otherwise it is told to let go of the terminal, and has a second to end.

`herdr` is started by the service `terminal.tui.child.Children`, because the child processes of `std.sys` can't be waited for together with other things. In Blood only `main` and tests may hand out the right to call the system that this needs, so `main` connects the two, and its package says `ffi: .Some { value: Ffi { symbols: [] } }`:

```blood
provide { std.sys.Host, std.os.Libc, std.sys.ProcSys } { provide { terminal.tui.child.System } { ... } }
```

Without `herdr` on `PATH`, give `Board.new` a `false`, and log `Herdr TUI terminals can't open: herdr is not on PATH` as a warning. Home still works.

## Files

| | |
|---|---|
| `send_through(bridge, board, handle, pane, terminal, who, chunks, check)` | Types through the page with that handle, in its turn with the page's own input. |
| `send(bridge, board, pane, terminal, takeover, chunks, check, has_left)` | Opens the terminal for a moment, for a page that doesn't control it. |

`check` is asked once, right before the first byte. What it answers is why nothing may be typed. `has_left` says whether whoever sent it is gone, which ends the wait. Both say whether everything was typed, nothing, or an unknown part. Nothing is tried twice. Every piece goes out inside `guard`.

## Reader

`terminal.tui.read(bridge, board, target, reading)` runs `herdr pane read`. The answers are the same as `terminal.core.read`'s, and so are the five seconds that it may take.

## What it costs

An open terminal takes one thread here and the page's own, one `herdr` process, five open files besides the three of the page's connection, and one more while a key is pressed. So the `serve` options of a terminal say `threads: 2, files: 9`. It takes about 0.12 MB here.

## How it is built

- `session.blood` decides everything, without a process or a clock.
- `run.blood` waits for the page, `herdr` and the time, and moves the bytes.
- `desk.blood` holds the process, so that a page and a file can take turns at its input, and knows which pages control a terminal.
- `child/` is a package of its own, the only one here with the right to call the system. It starts a program and gives back its pipes.
- `child.blood` starts `herdr` with it, reads its lines and ends it. `frames.blood` checks the lines.
- `press.blood` presses keys over the Herdr TUI's socket. `batch.blood` and `reading.blood` are for files and Reader.

Locks are taken in this order: the sign-in's `guard`, the desk, the board.

## Different from today

- `herdr` has five seconds to print a terminal's output, and to give a file control of the terminal. Nothing was typed by then, so sending the file again is safe. Today it may take as long as it likes, until the browser leaves. Once it has some of a file, this waits as today's does, until the browser leaves, which it notices within a second.
- A sign-out leaves nothing but "Sign in again" for the page. Today a last status can still come after it.
- Variables in Shepherdr's own environment that aren't UTF-8 don't reach `herdr`. Blood passes a child's environment on as text.

## Tests

`blood test terminal/tui` runs everything, with a small Herdr TUI and shell scripts as `herdr`. It ends the sign-in at random moments, and after each single thing that it allowed. `SIGN_OUTS` and `SEED` change how many random ones there are.

`check/` compares with today's Shepherdr. Run it isolated, as [oracle/README.md](../../oracle/README.md) says for recording:

```sh
blood build terminal.tui.check.main --release -o $OUT/side
blood build terminal.tui.check.fuzz.main --release --asan -o $OUT/fuzz
check/side.sh $SHEPHERDR $OUT/side $HERDR $HERDR_CORE $PORT Input   # a scene in scenes_side_test.go
check/project.sh $OUT/fuzz 50000 1                                  # how many made-up snapshots, and a seed
$OUT/fuzz break 1 60 $SNAPSHOTS                                     # a seed, seconds, and a file with one snapshot result a line
```

The scenes whose names start with `Real` use the real Herdr TUI and Herdr Core, the others a `herdr` that does what the scene says.
