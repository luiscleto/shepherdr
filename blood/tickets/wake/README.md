# tickets.wake: typing into terminals

Sends what the person tapped to send, wakes agents whose tickets changed, and looks up the terminals of both Herdrs. `tickets` decides what is typed and to whom. This types it, at most once.

## What to make

```blood
let h = std.sync.Shared.new(tickets.wake.Herdrs { core, core_board, tui, tui_board, person_folder })
let stops = tickets.wake.Stops.new()
provide { tickets.wake.ForShares(h) } { provide { tickets.wake.ForTickets(h) } { ... } }   // shares.Herdrs and tickets.Herdrs
```

The clients and boards are those that `follow` uses. Leave the path of `core` empty when no Herdr Core is followed.

| Call this | When |
|---|---|
| `tell_spaces(store, h, .Core)` or `.Tui` | In `published` of that Herdr's `Listener`: it names spaces, and ends the watches of terminals that closed. |
| `Stops.stop(stops, id)` | In `tickets.Listener.stopped`. The store is locked then, and this doesn't use it. |
| `send(store, h, stops, delivering)` | Once for each `Outcome.send`, after the page has its answer |
| `run(store, h, stops)` | Once, for as long as the program runs |
| `Stops.stop_all(stops)` | When the program stops. Then wait for `run` and every `send`; that takes about a second. |

`send` needs a thread of its own, for up to 25 seconds. Around it, provide the `access.session.SignIn` of the person who tapped: only the program knows who that is. `run` needs a thread and up to 16 more. It has no sign-in, as the person's setting allows it.

`blood/app/agents.blood` does all of this in the program.

## What makes it safe

- Just before typing, the terminal is read afresh: the same terminal, the same agent, at a status that allows it. After a restart the same kind of agent counts as the same.
- Herdr Core gets that status as a condition. It has none for an agent that is done, so then only the fixed line is typed, which does nothing in a shell.
- Herdr Core is asked once. It is never told to force a text, so it types nothing while an agent is blocked.
- While somebody has unsent text in the terminal, Herdr Core waits. After 15 seconds, or when the text isn't wanted any more, it is asked to give up, long before it would submit both.
- Each byte of a text goes out inside `SignIn.guard`. Asking to give up doesn't, or a sign-out couldn't stop a text.
- If no clear answer comes, the trail says that it couldn't be confirmed, and nothing tries again.
- The Herdr TUI can't type safely. Its terminals get nothing.

## Checking it

`blood/app/check/tickets.py` has today's Shepherdr and the whole program type into terminals of the same Herdrs, with a stand-in for each agent. It compares every typed byte, every answer and what each ticket and the page's list say, in half a minute. `signed_in.py` beside it signs out while a text is held back.

## Where it differs from today's program

At most 16 terminals are woken at the same time. The others wait for the next second.
