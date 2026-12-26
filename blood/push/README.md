# Notifications

Which browsers want notifications, what about, and sending them. It is `internal/notifications` of
today's Shepherdr, with the same file, the same rules and the same words.

It knows nothing about HTTP or sign-in. What it asks of the program: `push.Devices` below, and the
services of `run`.

## At the start

```blood
provide { std.os.Libc, core.folder.System, core.owner.System } {
    let contact = push.Contact.read(flag)?                  // only if -vapid-contact is given
    let store = push.Store.open(push.default_path()?, .Some(contact))
    if store.problem() is .Some(text) { ... }               // log it; Shepherdr runs on without
    store.keep_devices(trusted)?                            // only with sign-in: the trust IDs now
    let m = push.Manager.new(move store)
    // On a task of its own, until `m.stop()`. It makes push.THREADS (5) more.
    provide { OnlyTrusted(signed_in) } { m.run() }
    m.close()                                               // once `run` has ended
}
```

`Store.open` always gives a store. If the file can't be used, each call fails with the same
`Broken`, and the file stays as it is until `push.reset(path)`, which is `-reset-notifications`.
Hold `access.lock` before either: the store has no lock of its own against a second program.

Only programs can hand out `std.os.Libc`, so the program declares `ffi` and names `core.folder` and
`core.owner` with `allow_ffi: true`.

## With sign-in

Two layers join the two packages. `m` is the `push.Manager`, `signed_in` the `access.Manager`.

```blood
/// What sign-in tells notifications.
layer Told(m: push.Manager): access.Notices needs { … } {
    fn trusted(label: str) { m.trusted(label) }
    fn revoked(trust_id: str, label: str) -> Option<str> { m.revoked(trust_id, label) }
    fn reset() -> Option<str> { m.reset() }
}

/// Asked right before each message. The device can't be revoked until the message is out.
layer OnlyTrusted(signed_in: access.Manager): push.Devices needs { std.sys.Clock } {
    fn guard(trust_id: str, step: || -> ()) -> bool { signed_in.guard_device(trust_id, step) }
}
```

Without sign-in it is `push.Everybody()`. Never use that with sign-in.

**To stop:** `m.stop()` first, then `access.Manager.stop`, which waits for a message on its way.
`m.stop()` breaks that off.

**`shepherdr access revoke` and `reset`** need no server: run `m.run()` on a task, revoke, call
`m.finish()`, and join the task. It then ends once everything is sent.

## Requests of the page

`owner` is the trust ID of the device that asks, or `.None` without sign-in.

| Page | Read with `read_request` | Call | Answer |
|---|---|---|---|
| setup | `Nothing` | `m.setup()` | `setup_answer`; if it fails, 503 with `unavailable` |
| read | `AskAbout` | `m.look(endpoint, owner)` | `look_answer` |
| save | `AskSave` | `m.check(subscription, events)`, then `m.save(checked, owner)` | `saved_answer(events)` |
| turn off | `AskAbout` | `m.remove(endpoint, owner)` | `removed_answer` |

- With sign-in, `look`, `save` and `remove` go inside `signed_in.guard(who, …)`, so that a revoked
  device changes nothing any more. `check` stays outside: it asks the name service, for up to 4 s.
- Every failure is 400 with `refused_answer()`. Without a sign-in the request never gets here, and when it ends
  meanwhile, `app` answers 401 in place of this.
- The server checks that `Content-Type` is `application/json`, and sends `Cache-Control: no-store`.
- A subscription of another device looks as if it weren't there, and can't be saved over.

## What happens

Each of these returns at once, also while a lock is held.

| Call | From |
|---|---|
| `m.heard_core(s, first)`, `m.heard_tui(s, first)` | `heard` of the two `Listener`s. Every read, in order: names come from the last one |
| `m.shared(from, handle)` | once for each `shepherdr share`, `.None` for one outside Herdr. `handle` is `shares.Source.handle` |
| `m.ticket_changed(number, added)` | each saved ticket, with only its new lines |
| `m.ticket_stopped(number, trail)` | instead of that, if the change stopped waking agents: all its lines |

`Step` has the words of a ticket's file, and `Terminal` those of a checked terminal.

## Sending

- **Where to:** a name is looked up for each message, and one address that isn't public refuses it.
  The connection goes to the addresses that were checked, never to the name. `lookup.blood` has the rules.
- **How:** one request over TLS 1.3, with no redirect, no proxy and no second try. 8 seconds in all, 5 for
  each part. Only the status of the answer counts: 2xx is accepted, 404 and 410 forget the browser.
- **Threads:** 2 send, and 3 ask the name service, because the system's `getaddrinfo` can't be told to
  stop. Ending `run` can take as long as one that is under way.
- At most 32 events wait. More are dropped, with a line in the log.

## Checks

`blood test push push/check` runs the tests. `push/check` compares with today's program:

```
blood build push.check.main -o OUT/push-check
python3 push/check/overlay.py OUT/overlay
go test -overlay OUT/overlay/overlay.json -c -o OUT/side.test ./internal/notifications   # from the root
SIDE_OURS=OUT/push-check OUT/side.test -test.run TestSide -test.v
SIDE_SAMPLES=$PWD/blood/oracle OUT/side.test -test.run TestSample   # records blood/oracle/push again
```

- `TestSideSend` is a push service with certificates of its own, on ports 13470 and 13471 of this machine. Both
  programs send to it, and it opens and checks what comes. Nothing leaves the machine.
- Run `TestSideFolders` as root of a user namespace too (`unshare --map-root-user --map-auto`): only
  there it can make files of somebody else.
- `PUSH_FUZZ=120 blood test 'push.answers, whole and in pieces' --asan '--timeout=push.answers, whole and in pieces=200'` reads broken answers for two minutes. It prints a `PUSH_SEED`, which gives the same answers again.
