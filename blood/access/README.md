# access

Trusted devices and signing in with passkeys, with the rules, messages and files of today's Shepherdr. It knows nothing of HTTP: a request goes in as text, and its answer comes out as a status, cookies and a body.

| | |
|---|---|
| `access.Manager` | Who is trusted and signed in, and every change to that |
| `access.open_commands`, `access.run_command`, `access.end_commands` | `shepherdr access …`: open the state, run the words, close it |
| `m.trust_ids()` | The IDs of the devices that are trusted now, for what belongs to them elsewhere, such as notifications |
| `access.passkey`, `access.cbor`, `access.key` | What a browser and a device send, and the public keys in it. They only read what they are given. |
| `access.qr` | The QR image of an invitation |

A package that uses it grants it the clock, the environment, files and random bytes, and has to have these itself:

```blood
Dep { name: "access", caps: [.Clock, .Env, .Fs, .Random] }
```

Whatever opens or writes `access.json` also asks whose the files are, by `core.owner.Owner`. The program hands that out, as `core/owner/owner.blood` says.

Everything that isn't in this file is private, and `check/misuse.py` proves it. So inviting, revoking and resetting go through `m.answer` and `access.run_command` only, which check who asks.

## Starting

```blood
let doors = access.Doors.new<Door>()        // see "An open page"
defer doors.close()
let (m, link) = access.Manager.open(access.Settings { path: access.default_path()?, public_origin, lifetime })?
```

- What can't be done fails with `access.Broken`, whose `text` is for the person.
- `public_origin` is empty and `lifetime` is `.None` if the person gave none.
- `link` is an invitation, while nobody is trusted yet. `access.invitation_text(link)` is what to print.
- `m` holds the lock on the folder. A second Shepherdr and the commands are refused until `m.close()`. That goes for today's program too.
- `m.origin().text()` is the address, also on later starts, where nobody gives one.
- One thread runs `m.keep_expiring()`, which ends sign-ins whose time is over.
- To stop: `let stopped = m.stop()` ends that thread and every open page and stream. Join the threads that borrow `m`, then `m.close(move stopped)`. `stopped` is an `access.Stopped`, which only `stop` makes.
- A start that fails after `open`, because the port is taken for example, does the same: `stop`, then `close`. `stop` needs the pages' layer, so `doors` is made before `m`.
- **Without sign-in** there is no manager. `access.hold_lock(path)` keeps the lock.

Notifications are another piece. It provides `access.Notices`, which hears of trusted and revoked devices. `access.NoNotices()` stands in for it. No lock is held when it is called. A device's notifications are changed inside `m.guard`, as anything that a person does.

## Answering requests

The addresses come in two lists, `access.open_addresses()` and `access.addresses()`, for `routes.open` and `routes.signed_in`. Each has a type of its own, `access.OpenAct` and `access.Act`, so an address behind sign-in can't be registered as an open one:

```blood
for (path, act) in access.open_addresses() { routes.open(.Post { sends: serve.JSON }, path, .Access(act)) }
for (path, act) in access.addresses() {
    routes.signed_in(if act == .Devices { .Get } else { .Post { sends: serve.JSON } }, path, .Access(act))
}
```

Register them only when sign-in is on.

- **Who asks.** `m.enter(cookies) { a => send(mut x, a) }` checks the session and gives an `access.Caller`. Otherwise it has the answer sent, a 401 that leaves the cookie alone, and gives `.None`. It is what `routes.enter` asks. Only `enter` can make a `Caller`. A handler that does something for a person takes one.
- **The answers.** `m.answer_open(act, cookies, body)` and `m.answer(act, caller, cookies, body)` give an `access.Answer`: `status`, `headers()` and `body`.
- `cookies` are the values of **all** `Cookie` headers: `x.header_count` and `x.header_at`, not `x.header`.
- `body` is `.None` if it couldn't be read or has more than `access.MOST_BODY` bytes. `GET /api/devices` has none to read, and takes `.None` too.
- An answer is sent with all of `a.headers()`, by `x.add` and not `x.set`: often two of them are `Set-Cookie`.

Host, Origin and Content-Type are checked before any of this, by `serve.Boundary`.

## Nothing goes out after a sign-out

Once a sign-out, a revoked device or a reset is answered, nothing of that sign-in goes on. The same goes for a sign-in that another replaced, and for all of them after `m.stop()`.

**How it works.** Each sign-in has a gate, which counts the steps under way and can be shut. What is sent goes through it: `guard(step)`. Whatever ends a sign-in does this, in this order:

1. It writes `access.json` and shuts the gate. Locks are held only until here. If the file can't be written, nothing has changed.
2. It ends the connections of the pages and of the answers that are going out, which also breaks off a send that is stuck.
3. It waits for the steps under way, and then until every page and stream has left.
4. It answers.

So a browser that takes nothing holds up nobody, not even the end of its own sign-in. Step 3 also waits for what another end of the same sign-in or device has left to do. A sign-in whose time is over goes the same way, but nobody waits in step 3, and one page that doesn't leave keeps no other from ending. `m.stop()` waits for all of them, also for those that were ending already.

### What goes inside `guard`, and what doesn't

- **Inside:** every message to a page, every byte for Herdr Core, the whole answer of every address behind sign-in, a change to a device's notifications, and sending one (`m.guard_device`).
- **Never inside:** anything that waits, except for what ends when somebody hangs up on it; and anything that ends a sign-in, which would wait for itself.
- **Outside:** the one message `ToPage.signed_out`, "Sign in again", which comes when `guard` already says `false`; and the answers to a sign-out, a revoke and a new use of the passkey, which may end the sign-in that asks.
- If `guard` says `false`, nothing was sent: a page ends its connection, and a request's answer is `401 {"error":"Sign in again."}`.

### An open page

Every WebSocket does this, Home's and a terminal's, and so does an answer while it goes out. The program has one `access.Doors`, for as long as the manager:

```blood
struct Door { post: serve.Post }
impl access.Page for Door {
    fn hang_up(p: Door) { p.post.hang_up() }
    fn release(move p: Door) {
        let Door { post } = move p
        post.release()
    }
}
layer OpenPages(doors: access.Doors<Door>): access.Pages {
    fn hang_up(pages: Vec<u64>) -> access.HungUp { doors.hang_up(pages) }
}
```

Provide `OpenPages` around all that can end a sign-in: the answers, `keep_expiring` and `stop`. Only `Doors` can make a `HungUp`, so a layer that ends nothing doesn't compile.

Then, in this order:

1. Open the connection, and `doors.enter(m, who, Door { post })`. `caller.identity()` gives `who`, or `.None` without sign-in, where there are no doors to enter. If `enter` gives `.None`, the sign-in is over: end the connection.
2. Send only with `seat.send({ => serve.socket.send(mut x, text) })`, or from another task `seat.send({ => post.send(text) })`. On `false` the page ends. `seat.guard` and `seat.send` take no lock, so they can stand in every turn of a loop.
3. End what else runs for the page, then the connection.
4. `doors.leave(m, move seat)`. A page that forgets it doesn't compile.

### The terminal bridge

It asks for this as `access.session.SignIn`, for the side to a Herdr. That is a small package of its own, so that whoever asks needs nothing else of `access`. The program connects the two, and lends the manager and the page's seat to the function that does it:

```blood
layer PageSignIn(m: access.Manager, who: access.Identity, seat: access.Seat): access.session.SignIn needs { std.sys.Clock } {
    fn guard(step: || -> ()) -> bool { seat.guard(step) }
    fn join(move signal: std.sync.InboxSignal) -> u64 { m.join(who, move signal) }
    fn leave(id: u64) { m.leave(id) }
}
```

Reader has no page. Its layer is the same without `seat`, and with `m.guard(who, step)`, which looks the sign-in up first.

`m.join` notes a stream that hears of the end by a signal, at once if the sign-in is over already.

### Without sign-in

There is no manager, and so no guard: the program uses `access.session.Everybody()`, and `access.anyone()` as the caller. Nothing else may call that.

## Where it differs from today

- **Attestation.** Only `none` and `packed` signed by the passkey itself are taken. Shepherdr asks for none, so browsers send these.
- **Keys for ES256K, and RSA keys that name SHA-1,** can't be used, even if somebody writes one into `access.json`. Shepherdr never offered them.
- **A list that is `null` or missing** in an `access.json` that somebody changed is written back as `[]`, not as `null`.
- **A pipe in place of `access.json`** is refused at once. Today's program waits for it.

## Checks

From `blood/`, with `OUT` as a folder outside the repository:

```sh
blood test access && blood test access --asan && blood test access --tsan
blood check && CROWD_SECONDS=40 CROWD_SEED=2 blood test access/crowd_tests.blood --tsan --timeout=100      # many people at once
```

```sh
python3 access/check/misuse.py $(command -v blood) $OUT/misuse      # what another package can't do
```

`samples/` has what the tests need besides `oracle/passkeys`: signatures and keys judged by Go's cryptography (`_go/keys` makes them), QR images, and the recorded cases that today's stricter check of keys refuses.

`check/` compares with today's program. Both get the same requests, time, random bytes and files, and take turns on the same `access.json`:

```sh
blood build access.check.main --release -o $OUT/check
python3 access/check/overlay.py $OUT/overlay
(cd .. && go test -vet=off -overlay $OUT/overlay/overlay.json -c -o $OUT/side.test .)
export SIDE_OURS=$OUT/check SIDE_STATES=$PWD/oracle/passkeys/states SIDE_SECONDS=45 SIDE_SEED=1
$OUT/side.test -test.v -test.run '^TestSide$'           # everything a browser and the commands can do
$OUT/side.test -test.v -test.run '^TestSideFiles$'      # damaged files
$OUT/side.test -test.v -test.run '^TestSideFolders$'    # folders and files with other modes, links and other kinds
$OUT/side.test -test.v -test.run '^TestSideKeys$'       # odd and forgeable keys, and signatures
$OUT/side.test -test.v -test.run '^TestSideSlowest$'    # how long the largest key takes

blood build access.check.main --release --asan -o $OUT/fuzz
$OUT/fuzz fuzz 60 1 oracle                              # broken data for every reader
```

`check/` is a package of its own, so a few more things are public, and only for it: `m.authenticate` and `m.expire`, `access.cookie` with `access.SESSION_COOKIE`, and the readers `access.State.read` and `access.Lifetime.read`. A program has no use for them.
