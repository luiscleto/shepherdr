# herdr.core: Herdr Core's state

Follows a running Herdr Core over its socket and turns what it says into the core half of Home's messages, byte for byte as today's Go. It knows nothing about HTTP. Terminals for a page are in `../../terminal/core`.

## Use

```blood
let board = herdr.core.Board.new(opens_terminals)      // Shared<Mutex<Board>>
let client = herdr.core.Client.new(socket, herdr.core.REPLY_LIMIT)
provide { Log(), Listener() } {
    herdr.core.follow(board, client, person_folder)    // until its scope is cancelled
}
```

- `follow` needs a thread of its own, one for a board.
- `Board.side(board)` is the core half of Home's state message now. The epoch and the TUI's half are the caller's.
- `Listener.changed()` comes after each change of that half. In the server it rings the `serve.Bell` that Home's connections joined, and they read `Board.side` when they wake.
- `Listener.heard` and `Listener.published` give each complete read as a `Snapshot`, for notifications, tickets and files. `first` marks the first one of a connection, whose differences didn't just happen.
- `Snapshot.no_layout` says that the Herdr app has no layout, or one without a space. A space that is missing then may still be open. Nothing here uses it.
- `Listener.ask_window()` asks whether the app's window is open. Answer with `Board.window_is`. Whoever knows the app also has to ask every five seconds itself and tell each change. Without an answer Home offers none of the app's actions.
- `Board.refresh(board)` reads again soon, for after a change that Shepherdr made itself.
- A `Listener` is called on the thread that follows and must not wait.

`Client` also has the single questions: `label`, `kill`, `run`, and `begin` for somebody who waits for other things meanwhile: with that, only `Talk.push` sends anything. Each has its own connection and five seconds. `NotDone.sent` says whether Herdr Core may have done it anyway. `label`, `kill` and `run` take a `send` that has to call `Link.push`: it can look right before that whether the change may still go out, and answers `.Barred` if not.

## Limits

An answer may have 64 MiB, a frame 16 MiB, and Reader's paint 16 MiB. A connection that is silent for 45 seconds is lost. After a loss it tries again each second.

Two bounds are new: the hello of a framed connection and one line in it may have 16 MiB. Go has none there.

## Tests

`blood check && blood test herdr/core` replays the recordings in `../../oracle`. `../../terminal/core/check` compares with today's program on a real Herdr Core and with made-up states.
