# terminal.core: Herdr Core's terminals for a page

One page at one terminal, and Reader's older output. It knows nothing about HTTP or WebSockets: it takes the page's text messages and gives back the messages for it.

## A page

```blood
let sizes = std.sync.Shared.new_mutex(terminal.core.Sizes.new())    // one for the program
let packing = std.sync.Shared.new_mutex(terminal.core.Packing.new(true))      // false: no output is ever packed

let target = terminal.core.find(board, pane, terminal_id)           // .None: 404 Terminal unavailable
provide { sign_in } {                                               // the page's own, see below
    terminal.core.run(client, board, sizes, controllers, packing, target, who, control, size, as_bytes, from_page, wrote, to_page, wake, hang_up)
}
```

`run` returns when the stream has ended. It needs one thread, and the connection to the page has another, so a terminal's `serve` options say `threads: 2, files: 8`.

| | |
|---|---|
| `from_page` | A channel with room for 16 text messages. The next one is taken only when the answer to the last one is written. |
| `wrote` | A channel with room for 1. The page's connection sends `()` when it has written the last `ToPage`, and closes it when the page is gone. |
| `to_page` | A channel with room for 1. The next message comes only after `wrote`. `run` closes it when nothing more comes. |
| `ToPage.bytes` | If there are any, they go out as a binary message, and there is no text. |
| `ToPage.ping` | A ping goes out before the text. |
| `wake()` | Called after each message, when `to_page` closes, and when a message was taken from `from_page`, so that one that had no room can follow. |
| `hang_up()` | The session is over: the connection ends at once, and what it still has for the page is dropped. |

With `serve`, `wake` is `post.wake()` and `hang_up` is `post.hang_up()`. On `.Woken` the page's thread:

1. sends to `wrote`, if it had a message from `to_page` since the last time. `.Woken` comes only when everything before it is written.
2. takes the next message from `to_page`, pings if asked, sends the text or the bytes, and calls `post.wake()` itself to hear when that is written.

It is a slow page that holds Herdr Core back this way: Herdr Core hears that output was used only once the page has it.

**The page's thread must never wait for room in `from_page`.** It also writes, and the next command may be waiting for just that. Use `try_send`. While the channel is full, call `serve.socket.wait` in place of `serve.socket.next`: it goes on writing and leaves the browser's next message unread.

## Output as bytes

A page that opens its terminal with `output=bytes` gets output as binary messages instead of `terminal.frame`, a quarter shorter because there is no base64. `core/model/output.blood` writes and reads them. Everything else is text as before, and so is output for a page that doesn't ask. A page takes both, because the program may be older than the page.

Some of it is packed too, with DEFLATE, each piece on its own. `burst.blood` decides which:

- **When:** only in a window that opens when a page opens the terminal, connects again, or gives it another size. What comes then is Herdr Core's history, and what the program prints anew.
- **What:** pieces of at least 4,090 bytes, after the first 32 KiB of a burst. 4,095 bytes are what Herdr Core reads at once from a program that prints fast, so a larger limit would pack almost nothing of an agent's conversation.
- **Until when:** the window shuts at the first pause of 20 ms after more than 32 KiB. The history doesn't count, nor what was on its way when the size changed. In any case it shuts after 10 seconds or 8 MiB.
- **How often:** a terminal has 20 windows, and gets one back every 10 seconds, for all pages together. A phone's keyboard that comes and goes takes two each time. Somebody on the line can cut the connection, and what a program prints can change the page's layout and so its size. Neither gets more windows than that.

Outside such a window everything goes out as it is, however long it is: a large file, a build, a log. So does all output of the Herdr TUI, and everything with `-no-output-compression`. Nothing waits for more to pack.

**Why so little:** how short a packed text gets says a little about what is in it. Somebody who sees the size of each encrypted message, and has a say in the text beside a secret, could try guesses until one packs better.

**Random bytes:** each packed message ends with 0 to 255 random bytes from the system, so its length doesn't show the packed length to the byte. A piece that may be packed is packed even where that makes it longer, so that only the random bytes decide how long the message is. Without randomness it goes out unpacked.

**What is left:** the limits and the random bytes make such guessing slower, not impossible, because many messages average the random bytes out. Every packed message is a try:

- **What a program prints in a window,** in pieces of 4,090 bytes or more. Short lines count when several are written at once: of lines of 200 bytes, 21 in one write were packed, 1 or 10 were not.
- **Older output, whatever the length of its lines.** Herdr Core sends the history in pieces of 16 KiB, so a terminal with a long history brings about 20 packed messages each time it is opened.

So pack nothing else on the way to the page, and nothing that the person sends.

## Sign-in

`run` and `read` ask for the service `access.session.SignIn` ([access/session](../../access/session/session.blood)), the session of the page that they serve. Without sign-in it is `access.session.Everybody()`.

| | |
|---|---|
| `guard(step) -> bool` | Runs `step` only if the session is valid, and says whether it did. A sign-out that comes meanwhile waits for it. |
| `join(signal) -> u64` | Notes an open stream. The signal comes when the session is over, at once if it is over already. |
| `leave(id)` | That stream has ended. |

A sign-out, and everything else that ends a session, has to:

1. make the session invalid, behind the lock that `guard` holds;
2. signal every stream that joined, before it lets go of that lock;
3. wait until all of them have left, and until the pages' own connections have ended;
4. only then answer.

What this side does for it:

- **Every byte for Herdr Core goes out inside `guard`**: input, keys, sizes, credits, the start of a stream and the mark of an agent that was seen. The only exception is the close of the stream, which says nothing but that it ends. A step writes what the socket takes at once and never waits, so no slow Herdr Core and no slow page is ever behind the lock.
- **What is on its way is dropped.** That is input that Herdr Core's socket had no room for, and output and answers for the page. Of a piece of input that went out in part, Herdr Core gets no more and ignores the part.
- **The signal is always listened to**: while connecting, while attaching, and while the page or Herdr Core is slow.
- **A key or a mark that Herdr Core already has is waited for**, up to the five seconds that it had from the start. Herdr Core may hold a key back for three seconds, and otherwise it could be pressed after the sign-out has answered. Today's program waits for the same.

What the server has to do for the page: end the connection on `hang_up`, and count it as open until its handler has returned. Send the text inside `guard` too. `serve.socket.send` only puts it in a queue, so `hang_up` is what stops the rest.

One message comes when the session isn't valid any more: "Sign in again", the answer to input after a session has run out without anybody ending it. It goes through `to_page` with `ToPage.signed_out` set, and must not be sent inside `guard`.

## What belongs to the server

- `core.model.terminal.read_opening` reads the address. `takeover` is refused with `400 mode must be observe or control`.
- A page message has at most 1 MiB. A ping has to be answered within seven seconds.
- Binary messages from the page are dropped.

An open terminal adds four open files to the three of its page's connection while the page is in view, three otherwise, and one more for the moment in which a mark is written. So its `serve` options say `files: 8`. With its thread and the page's it takes about 0.3 MB.

## Reader

`terminal.core.read(client, board, target, lines)` waits for up to five seconds. It ends at once when the terminal is gone, when the session is over, and when its task is cancelled, which is for a browser that is gone.

| `Unread` | |
|---|---|
| `.Gone` | 404 with its text |
| `.Failed` | 502 with its text |
| `.Stopped` | The session is over or the browser is gone. Nothing more goes to it |

The answer has to go out inside `guard`.

## How it is built

- `session.blood` decides everything, without a socket or a clock, so the recordings can be replayed exactly.
- `run.blood` waits for the page, Herdr Core and the time, and moves the bytes.
- `burst.blood` decides which output is packed.
- `sizes.blood` decides which page has a terminal's size.
- `seen.blood` marks an agent's finished turn as seen, on connections of its own: one follows the terminal while the page is in view, one writes the mark.

Connecting to Herdr Core, which can wait, is done in pieces of 50 ms at most. So whatever a stream waits for, it hears of a sign-out within that time.

## Typing a text through the page that controls the terminal

Files that a person sends reach the agent this way. `Controllers` is one list for the whole program, in a `std.sync.Shared` with a `Mutex`; `run` adds each page that takes control and removes it when that ends.

```blood
terminal.core.send_through(controllers, handle, address, terminal_id, who, pieces, check)
```

- `handle` is what the page got with `terminal.controller`. It counts only for the same terminal and the same `who`, which names the sign-in.
- The text waits for its turn behind what the page has typed. `check` is asked right before the first byte and answers what speaks against it, if anything.
- Every piece goes out inside the page's `guard`, so a sign-out ends it. When some bytes are out and the rest isn't confirmed, the answer is `Unknown`; `NotSent` means that nothing was typed.
- It keeps the calling thread until then.

## Tests

`blood test terminal/core` replays the recordings. `check/` has what compares with today's Shepherdr, and tests sign-outs at random moments with `blood test terminal/core/check`. Run the comparison isolated, as `../../oracle/README.md` says for recording:

```sh
blood build terminal.core.check.main -o $OUT/side
blood build terminal.core.check.fuzz.main --release --asan -o $OUT/fuzz
check/side.sh $OUT/side home          # or another scene of side.go and more.go, or all of them
check/project.sh $OUT/fuzz 100000 1   # how many made-up states, and a seed
$OUT/fuzz break 1 60 ../../oracle/messages/{home,home-lost,terminal}.tsv
```
