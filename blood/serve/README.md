# serve

HTTP/1.1 and WebSockets on the loopback address, with the rules of today's server. It knows nothing about Herdr, tickets or sign-in. `app/` decides what each address answers.

**This page is the interface.** Other pieces use only what is listed here. Everything else is closed, except the few types under "Open, but not for you".

A package that uses `serve` needs the same rights as `serve` itself, in its `package.blood`: `caps: [.Clock, .Net, .Scheduler]`, and `Dep { name: "serve", caps: [.Clock, .Net, .Scheduler] }`. A function that answers or sends `needs { serve.Wire }`.

## Answering requests

The program provides one service. `serve.run(listener, room)` calls `answer` once for every request, on the connection's own thread. It returns after `room.stop()`, or fails with `std.sys.IoError`.

```blood
let room = std.sync.Shared.new(serve.Room.new(serve.Allowance { threads, own_threads: 16, files, own_files: 64 }))
defer serve.release_room(move room)
provide { Site(move app) } { serve.run(listener, room)? }      // the listener is non-blocking
```

```blood
pub shareable service serve.Site {
    fn answer(mut x: serve.Exchange);
    fn trouble(error: std.sys.IoError, wait: u64);      // a connection could not be accepted
}
```

`serve.Exchange` is one connection and the request it is answering.

| Read the request | |
|---|---|
| `x.method() -> [u8]` | `GET`, `POST`, … |
| `x.path() -> [u8]` | Decoded path. Not always UTF-8. |
| `x.query(name) -> Option<Vec<u8>>` | First value of a query field |
| `x.query_text() -> [u8]` | The whole query, as it was sent |
| `x.param(n) -> [u8]` | What `{…}` number `n` of the address stands for, from 0. Empty when there is none, and in `sign_in`, which is asked before the address is taken apart. Use `x.path()` there. |
| `x.header(name) -> Option<[u8]>` | The first header with this name |
| `x.header_count(name) -> u64` | How many headers have this name |
| `x.header_at(name, i) -> Option<[u8]>` | Number `i` of them, from 0, in the order they came |
| `x.read(mut into, most) -> u64 fails { serve.BodyFault }` | Next part of the body; 0 at its end. Nothing is kept in memory. |
| `x.read_all(mut into, limit) fails { serve.BodyFault }` | Whole body, or `.TooLarge` |
| `x.body_within(ns)` | New time limit for the rest of the body, from now. Without one it is five seconds. |
| `x.body_until(at)` | The same with a moment of `std.sys.Clock.now` |
| `x.body_waits(ns) -> bool` | Waits this long at most until `read` has something to say, so that the handler can look at something else meanwhile |
| `x.has_left() -> bool` | Whether the client has closed the connection, for a handler that keeps it waiting after its whole request is here |

These return views of `x`. Copy what you still need after changing `x`: `serve.copy(x.param(0))`.

| Answer it | |
|---|---|
| `x.set(name, value)` | Sets a header, in place of all earlier ones with this name |
| `x.add(name, value)` | One more header with this name, such as a second `Set-Cookie` |
| `x.insist(name, value)` | A header that the answer has whatever is set later, also when it is an error of `Routes` |
| `x.insist_for_bytes(name, value)` | The same, but only with 200 or 206. It goes before what `insist` says. |
| `x.reply(status, body)` | Status and body in one step |
| `x.wants(tag) -> bool` | For GET and HEAD: sets the ETag, quotes included, and looks at `If-Match` and `If-None-Match`. On `false` it has answered 412 or 304 |
| `x.takes(codings) -> Option<u64>` | Which of these codings, such as `["br", "gzip"]`, `Accept-Encoding` likes best, by its place in the list. `.None`: send the plain form. Only for files that are the same for everyone: how well a secret compresses beside chosen text can give it away |
| `x.started() -> bool` | Whether an answer has begun |
| `x.start(status)`, `x.write(bytes) -> bool` | A long answer in parts. `false` means the browser is gone. |
| `x.flush() -> bool` | Sends what was written so far |
| `x.hold_back()`, `x.seal()`, `x.send_sealed()`, `x.take_back() -> bool` | For whoever has to send a handler's answer in a step of their own. It stays here until that step, or until `flush`. |
| `x.post() -> Option<serve.Post>` | A handle with which another task can `hang_up` on this request: on an answer that the browser doesn't take, and on a body that doesn't come. The next request on the connection has another one. |
| `x.error(status, text)` | Plain text, as Go's `http.Error` |
| `x.refuse(status, message)` | `{"error":"…"}`, as today's access errors |
| `x.reply_json(status, body)` | JSON that nobody may keep |

Capitals in header names never matter, in requests and in answers. Answers write names as Go does (`content-type` goes out as `Content-Type`), sorted, and headers with one name in the order they were added.

`serve.BodyFault` is `.TooLate`, `.CutShort`, `.Malformed` or `.TooLarge`. After a body that couldn't be read, the connection ends with the answer. It also does when the request says `close` in any Connection header.

Give every answer a `Content-Type`. One without it goes out as plain text.

HEAD, `Content-Length`, chunks, `Date`, keep-alive and `100 Continue` are done here.

## Addresses and who may ask them

Each address is registered once, with who may ask it. There is no way to register one without saying so. The program has two enums of its own: one for addresses that are open to everyone, one for those behind sign-in.

```blood
let list = serve.RouteList.new<Public, Private>()
list.open(.Get, "/healthz", .Health)
list.open(.Post { sends: serve.JSON }, "/api/auth/sign-in/begin", .SignInBegin)
list.signed_in(.Get, "/api/shared/{id}", .SharedFile)
list.signed_in(.Post { sends: serve.JSON }, "/api/devices/revoke", .Revoke)
list.signed_in(.Post { sends: "application/octet-stream" }, "/api/terminal/files", .SendFile)
list.socket("/api/home", .Home)                        // a WebSocket, always behind sign-in
let routes = list.done()?                              // serve.Routes<Public, Private>
```

- `serve.Ask` is `.Get`, `.Post` or `.Delete`. `.Get` also answers `HEAD`. `.Post` and `.Delete` say which Content-Type the page must send. It is checked when sign-in is on, as today. `sends: ""` asks for an empty Content-Type, so give every address behind sign-in a real one: `serve.JSON` or `"application/octet-stream"`.
- `{id}` stands for one part of the path: `x.param(0)`.
- `/` takes every path that nothing else takes; no other pattern may end in a slash. The most exact pattern wins.
- `list.done()` refuses two addresses that take the same request, by Go's rule, with `serve.Clash { method, first, second }`. Call it before the program says that it is ready.
- `routes.behind_sign_in()` lists every address behind sign-in, with its method and the Content-Type it takes, for tests that have to cover all of them.

`routes.enter` is the only way from a request to an address. It checks Host and Origin, asks sign-in, and finds the address, in today's order, and answers with a `serve.Entry`:

```blood
match app.routes.enter(mut x, app.boundary, { mut x, to => app.sign_in(mut x, to) }) {
    .Answered => {}                                          // refused, not found, or a redirect: done
    .Open { to } => app.open(mut x, to)                      // a `match` over every `Public`
    .SignedIn { to, who } => app.private(mut x, to, move who)
    .Socket { to, who, permit } => app.socket(mut x, to, move who, move permit)
}
```

- **Sign-in** is the function `|mut x, to| -> Option<Who>`. `Who` is its own type, such as a session. It is asked for every address behind sign-in, after Host, Origin and Content-Type were found right. For `.None` it answers itself, or leaves that to `enter`, which then sends `401 {"error":"Sign in again."}`.
- Without sign-in the same function returns the `Who` that stands for everybody.
- `to` is there for addresses that don't exist for some values: today `/api/shared/{id}` with an impossible id is `404 {"error":"Not found."}` even for somebody who isn't signed in.
- A handler for a `Private` address takes `who` as a parameter. There is no other place to get one from.
- `permit` is a `serve.Permit`, only for an address registered with `socket`. Only `enter` can make one, and it is good for one connection: it can't be copied, and code that forgets it doesn't compile. Give it to `serve.socket.open`, or call `permit.release()` when you refuse the request.

`serve.Boundary` holds the Host and Origin rules:

- `serve.Boundary.no_sign_in(port, named)` accepts this machine's own names and, if `named` is `.Some(origin)`, one HTTPS address.
- `serve.Boundary.protected(origin)` accepts exactly one address. Under `/api`, a path or method that isn't registered is then `404 {"error":"Not found."}`.
- `serve.Boundary.shut()` refuses everything.
- An `origin` is a `core.Origin`. `core.Origin.read(text)` is the only way to make one: it reads an address such as `https://name.example:8443` with the rules of `-public-origin`.

## WebSockets

A handler for an address registered with `socket` gets a permit, and gives it to `serve.socket.open`. After that the same `x` is the WebSocket. One thread reads and writes it. `next` answers with a `serve.socket.Event`:

```blood
if !serve.socket.open(mut x, move permit, serve.socket.Options { most_bytes: 1024 }) { return }   // already answered
while true {
    match serve.socket.next(mut x, .Some(deadline)) {
        .Text(bytes) => { … }
        .Binary(bytes) => {}
        .Woken => { … }         // someone called post.wake()
        .TimedOut => { … }      // the deadline passed
        .Closed => { return }
    }
}
```

- `serve.socket.send(mut x, text) -> bool` queues a text message. `next` writes it while it waits. A message that can't be written within 10 seconds closes the connection.
- `serve.socket.send_bytes(mut x, bytes) -> bool` does the same with a binary message.
- `.Woken` and `.TimedOut` come only when everything queued has been written. A slow browser therefore never piles up messages.
- `serve.socket.wait(mut x, until)` is `next` without reading: it writes what is queued and answers `.Woken`, `.TimedOut` or `.Closed`. Use it while there is no place for another message, such as behind a slow Herdr Core. The browser then waits. Whoever makes room calls `post.wake()`. A lost connection is noticed; a browser that has only ended its side is noticed by `next`, after what it sent before. `pong_within` counts on meanwhile, and `next` looks at it, as today.
- `serve.socket.ping(mut x) -> bool` sends a ping; `false` once the connection has ended. `Options.pong_within` closes a connection that stops answering them.
- Pings, fragments, masks, size limits and close codes are handled here.
- `Options` also says what the connection costs, its own part included. Without it the connection counts as a plain one: one thread and three files. More is needed for each task it forks and each file or socket it opens, at the moment when it has most of them:

```blood
serve.socket.Options { most_bytes: 1_048_576, threads: 2, files: 8 }      // a Herdr Core terminal
```

### Reaching a connection from another task

`serve.socket.post(x) -> Option<serve.Post>` gives a handle that any task may hold. It is `.None` only before `open` has worked.

| | |
|---|---|
| `post.wake()` | The connection's `next` returns `.Woken`. Many wakes before it looks count as one. |
| `post.send(move text) -> bool` | Sends one text message, in order. Waits while 32 are queued. `false` once the connection has ended. |
| `post.hang_up()` | Ends the connection at once |
| `post.share() -> serve.Post` | Another handle |
| `post.release()` | Gives a handle back |

Every handle must be released or passed on. Blood refuses to compile code that forgets one.

`wake` and `hang_up` never wait. Don't call any of them while holding a lock.

**Complete Home states.** A state is always complete, so only the newest matters. Keep it where the connection can read it, then ring a bell:

```blood
let bell = serve.Bell.new()          // one for each thing that changes
bell.ring()                          // the state changed: wakes every connection that joined

let .Some(post) = serve.socket.post(x) else { return }      // in the connection
let seat = bell.join(move post)
defer bell.leave(move seat)                                 // a forgotten `serve.Seat` doesn't compile
// on .Woken: read the current state and send it if it is new
```

**Terminal events.** Every event counts and their order matters. The task that reads from Herdr sends each one itself:

```blood
scope {
    let reader = fork { while … { if !post.send(event_json) { break } } }
    while … { match serve.socket.next(mut x, …) { .Text(bytes) => { /* browser command to Herdr */ } … } }
    // End the Herdr side first, so that the reader stops reading. Then:
    serve.socket.end(mut x)     // a waiting `post.send` returns false
    reader.join_ok()
}
```

`serve/check/main.blood` has a small working handler of each kind.

`send` waits when the browser is slow, so the reader stops reading and Herdr holds back.

`bell.close()` ends a bell that nobody uses any more.

## Limits

`serve.Room` counts two things for every open connection:

- **Threads.** Blood allows 254 on a machine with up to 16 processors, and 510 on one with 32. The program keeps 97 for its other parts (`app/server.blood`).
- **Open files.** A connection has up to three (`serve.CONNECTION_FILES`): its socket and two to wait on it. The program keeps 824 for its other parts. Blood's `std.os.nofile_soft_limit()` says how many files the program may have. The usual limit is 1024 or less, so the program raises it first, as Go does (`core/open_files`).

A WebSocket may not take the last 32 threads, nor the last 96 files. They are for ordinary requests.

`room.connections()` and `room.sockets(threads, files)` say how many there is room for, `room.sockets_open()` and `room.files_open()` what is in use, and `room.answering()` how many requests are being answered. `room.stop()` lets no new request in. `room.wait_until_quiet(ns)` then waits until the ones before it are answered, or until somebody calls `room.give_up()`. Connections that wait are woken when room gets short, when a place gets free, and at a stop. Only a body that stands still is looked at once a second.

| Room for | 32 processors | Up to 16 processors | Only 1024 files |
|---|---|---|---|
| Connections | 413 | 157 | 66 |
| Home pages, if nothing else is open | 381 | 125 | 34 |
| Terminals, if nothing else is open | 190 | 62 | 13 |

A terminal here has 2 threads and 8 files: three of its connection, four more while it is in view, and one for a moment while it notes that something was seen.

- A WebSocket for which there is no room gets `503`. Ordinary requests still work.
- A new connection waits while places get free. When none does for a quarter of a second, those who wait get `503`.
- When there is hardly any room left, kept-alive connections without a request are closed, a request that hasn't arrived within a quarter of a second is dropped, and so is an answer that its client takes slower than 16 KiB a second on average, after its first second.
- A body then has to come at 1 KiB a second on average, after its first five seconds. One that `body_until` gave a rule of its own is dropped when nothing has come for five seconds. A request that is answered without its body, such as one that is refused, gets its answer without waiting for it. Room is looked at once a second for these, so that answer can take a few seconds.
- When there is none left, new connections wait in the system's queue.

To know: this is one thread for each connection, so somebody who reaches the address can still fill the room, with or without sign-in. The rules above only make it dearer: they have to take or send as much as those rules ask, 6 MB a second of answers for 365 places, or come again each time they are dropped, a few hundred times a second. Everybody else then gets `503`, all the time or now and then. Today's program has no such limit.

## Small helpers

`serve.copy(bytes)` makes a `Bytes`, `serve.equal(a, b)` and `serve.starts(text, head)` compare, `serve.find(text, from, byte)` finds a byte, and `serve.clean(path)` is Go's `path.Clean`. For whoever compares ETags without `x.wants`, `serve.first_tag(text)` takes the first one off a list, and `serve.lists_tag(list, tag, strong)` says whether a list names one.

## Open, but not for you

Up to and including Blood 0.0.28, a type whose functions are used in several files couldn't be closed. These are open for that reason only:

- **Readers**, which `check/fuzz.blood` also uses. They read bytes and touch nothing else: `Head` with `Ended`, `Framing`, `HeadStep`, `takes`, `names_tag` and `wants_socket`; `Target` and `BadTarget`; `Frames` with `Arrived`.
  - Functions of `Head`: `new`, `size`, `at_least`, `get`, `nth`, `count`, `lists`, `host`, `step`, `read_trailers`. Of `Frames`: `new`, `step`.
- **Parts of a connection**: `Link`, `Body`, `Reply`, `Talk` and `Mail`. An `Exchange` doesn't hand out its own, so nobody can reach a real connection through them.
  - Their functions: `open`, `close`, `pending`, `take`, `push`, `give_back`, `wait`, `none`, `hung_up`, `woken`, and `Exchange.stand_down`.

`check/misuse.py` proves that the rest is closed, and that nothing is open that this page doesn't name.

## Why not Blood's own readers

`pkg/http` answers other requests than today's server does. It refuses methods it doesn't know, a bare line feed and WebSocket lengths that aren't the shortest. (Its limits of 32 headers and 8 KiB are only what it starts with; they can be raised.) It also can't say why a WebSocket message was wrong. The readers here follow Go's `net/http` and `gorilla/websocket`, which today's Shepherdr uses.

## Checks

`check/` holds a small server that uses all of this, the same server in Go, and the tools that compare and strain them. With `OUT` as a folder outside the repository, and from `blood/`:

```sh
blood test serve && blood test serve --asan
blood build serve.check.main -o $OUT/check
go build -o $OUT/check-go ./serve/check/_go
$OUT/check 13300 & $OUT/check-go 13301 &                # check says how much it has room for
python3 serve/check/compare.py 13301 13300              # the written cases
python3 serve/check/compare.py 13301 13300 idle         # one minute
python3 serve/check/compare.py 13301 13300 stops        # a page that stops reading
python3 serve/check/compare.py 13301 13300 random 12000 7
python3 serve/check/crowd.py 13300 $PID 474 237         # check's process, and as many pages and terminals as it says
python3 serve/check/bursts.py 13300 20                  # connections in bursts, for 20 seconds
python3 serve/check/slow.py 13300                       # a terminal behind a slow Herdr side
python3 serve/check/unread.py 13300                     # large bodies that nobody reads
python3 serve/check/misuse.py $BLOOD . $OUT/misuse      # code that must not compile

prlimit --nofile=200 $OUT/check 13304 &
python3 serve/check/stalls.py 13304                     # bodies that never come

$OUT/check 13302 protected &                            # the address rules with sign-in on, against
$TODAY -public-origin https://a.example -listen 127.0.0.1:13303 &      # today's program
python3 serve/check/protected.py 13303 13302

blood build serve.check.fuzz.main --dev --asan -o $OUT/fuzz
$OUT/fuzz 60 1
```

`compare.py` counts the planned differences apart, by name (ODD-55): when a request says `close` in any Connection header, this server closes, also where Go goes on.
