# tickets: rules, files, commands and views

Everything about tickets that needs no HTTP, no socket and no Herdr: what the person and agents may do, the files, what the page gets, and what `shepherdr ticket` prints. A change in the behaviour needs a change here only.

## The store

```blood
let store = tickets.open("$data/tickets")?     // std.sync.Shared<std.sync.Mutex<tickets.Store>>
store.with_mutex { mut s => s.drop_closed() }  // every 3 seconds
tickets.close(move store)                      // each handle; the last one releases the folder
```

`open` makes the folder if it isn't there and locks it. Today's program and this one can take turns on a folder, but not share it: the second one gets `NotOpened` with the reason. The caller must only have made the folder above it, for its owner alone.

A change is written to disk before the store has it. What `Store` functions return is a copy or a view inside `with_mutex`; never keep the lock while you read Herdr or write to a connection.

## What the store needs

Provide these services around everything here.

| | |
|---|---|
| `Log.write(level, text, facts)` | One line of the program's log |
| `Listener.changed()` | Something in the lists is another now. Send the page's list again, and let every waiting command `look`. |
| `Listener.saved(ticket, from)` | A ticket was saved, with new lines in its trail from the place `from` on. For notifications. |
| `Listener.stopped(id)` | A text on its way must not be typed any more. See "Typing into terminals". |
| `Herdrs` | The terminals of every Herdr, and their processes. See its functions in `services.blood`. |
| `Files.shared(id)` | A shared file, if it is kept |

`core.folder.Folders` and `core.owner.Owner` are needed too, as for `uploads`.

`Listener` is called while the store is locked. It must return at once and must not use the store: set a flag or send a signal.

`Herdrs.home`, `is_running` and `has_ended` are also asked while the store is locked, so they answer from what is known or from `/proc`, never over a connection. `find` and `terminal` read Herdr fresh, and are asked only while it isn't locked. Give them 5 seconds for the page, and stop them when the command is gone.

`Files.shared` is only asked while the store isn't locked. Deleting shared files may therefore lock its own list first and then call `Store.open_links(ids)` inside `with_mutex`, and delete before it lets go. No ticket changes until then.

Whenever Home changes, tell the store what is open, in Home's order:

```blood
store.with_mutex { mut s => s.see_spaces("core", connection, spaces, true) }
```

`connection` is another number after each break. With `false` at the end the list may leave out open spaces, so none is closed.

## The share socket

```blood
match tickets.answer(store, tickets.Caller.new(terminal, space), raw) {
    .Now(response) => send(response.line())
    .Later(waiting) => ...
}
```

`terminal` and `space` are what a fresh check of the caller found, `raw` its JSON value `ticket`. `Later` is a `shepherdr ticket wait`: call `waiting.look(store)` after each `Listener.changed()` until it answers. Drop it when the command is gone.

`shepherdr share --ticket N` asks `Store.can_link(number)` before the file is stored, and then `Store.link_file(terminal, number, file)`.

## The page

| Request | Call |
|---|---|
| The list, on the Home connection | `page_tickets(store, epoch)`, written with `core.json.write(list, .Compact)` |
| `GET /api/tickets/N` | `address_number(text)`, a plain 404 without one, then `page_ticket(store, number)` |
| `POST /api/tickets/NAME` | `is_change(name)`, then the two steps below |

```blood
let change = tickets.read_change(store, name, body) catch { _ => return bad_request() }  // may take seconds
// Only while the person is still signed in:
let outcome = change.make(store)
```

`Outcome` has the status and the body, one line of JSON. Send `Cache-Control: no-store` with it. `NotValid` is a 400 `invalid_request`. The list has to go out again when Home changes too, because it says which terminals are there.

## Typing into terminals

The store decides what is typed and to whom, and keeps how it went. It never types: `tickets.wake` does, and does all of the below.

**What a tap sends** comes as `Outcome.send`, a `Delivering`. The trail already says that it was to be sent. In the background, once:

1. `start_send(number, of)`. `.None`: nothing may be typed any more, and the trail says why.
2. Read the terminal with `fresh_reply(terminal_who(to))`, and type `text` if its form allows it. A `Notice` may go wherever the whole answer may.
3. `end_send(id, what, why)`, with `SENT`, `NOT_SENT` or `UNCONFIRMED`.

If the sign-in ended before step 1, call `send_result(number, of, NOT_SENT, UNSENT_SIGNED_OUT)` instead.

**Who has to be woken**: ask `due_wakes()` every second. For each terminal, unless you are still busy with it:

1. `may_wake_working(to)` says whether it may be woken while its agent works. If its status doesn't allow it now, do nothing: it stays due.
2. Read it with `fresh_reply`, then `start_wake(to, working)`. `.None`: nothing waits any more.
3. Type the line of the `WakeTry`.
4. `end_wake(id, what, why)`.

`drop_wake(to, why)` ends what waits for a terminal that can never be woken.

Between start and end, `Listener.stopped(id)` says that the text must not be typed any more. `is_stopped(id)` answers the same, for a stop that came before you listened. When a text was held back and then given up, the reason is `UNSENT_STOPPED`.

Nothing is lost or typed twice when the program stops: a start is on disk before anything can be typed. `open` closes each send and wake that has no end as not confirmed, and never tries it again. A wake that wasn't started still waits.

## The command

```blood
match tickets.start(args, broken) {            // the words after "shepherdr ticket", and which weren't UTF-8
    .Done(done) => ...                         // help, or a command that can't be read
    .Ask(command) => ...                       // send command.request over command.socket
}
command.finish(line)                           // what to print for the answer
command.fail_with("Shepherdr isn't running, …") // or when there is none; "" when it stopped answering
```

`Done` has the exit code and the texts for both outputs. `Zone.offset` is the time zone that times are printed in.

## Files

`tickets/N.json` is one ticket, `last.json` the highest number that was used, `projects.json` the projects and the spaces in use, and `waking.json` and `assigning.json` are the two settings. All are for their owner alone. A file is written beside its place as `.ticket-…`, put on disk and then renamed, so a stop leaves the old one or the new one. `open` removes what a stop left behind.

A ticket that can't be read is logged and left alone. Its number is never used again. If the projects can't be read, tickets still work and projects can't be changed. A setting that can't be read is off.

## Where it differs from today's program

- **The folder that was opened stays the one in use**, also for writing. If somebody moves it away while the program runs, today's program can't save anything any more, and this one goes on in the moved folder.
- **A ticket file over 256 MiB isn't read.** Today's has no limit.
- **Times after April 2262** are printed with the offset of that April, because Blood's clock service ends there. In Europe, winter times are then an hour later than today's.
- **Lists that a much older Shepherdr leaves out** are `[]` in `--json`, not `null`.
- **When one terminal is on tickets both with and without an agent**, today's program ends its watches or keeps them by chance when it closes. This one goes by the lowest ticket number, which is always one of today's results.
