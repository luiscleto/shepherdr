# Problems found in Blood

Bloodhound uses Blood 0.0.30. 3, 11, 18, 23, 36 and 37 are solved, and so is one row of the first table in 15; the rest is still so, as far as we checked. With 0.0.30 we tried 1, 3, 11, 13, 17, 18, 20, 21, 24, 30, 35 and 43 to 46 again, and looked up 22 and 33 in Blood's source. The others we last checked with 0.0.26 or earlier. Each one has the smallest case we have and what we do instead. Nothing has been reported to the Blood project; that is up to the human.

## 1. Constant bytes can be returned only if they are valid text

```blood
namespace a
fn text() -> [u8] { b"abc" }   // accepted
fn bytes() -> [u8] { b"\xff" } // refused: view_escapes, "borrowed view"
pub fn main() {}
```

`blood check` accepts the first function and refuses the second. The same happens through a `const` of type `[u8]`, and to a slice of a `const` of type `[u8; N]`. That one can be returned whole, by value (`-> [u8; N]`), which copies it.

**Instead:** the function appends the bytes to a buffer the caller passes in. The page-file generator does this.

## 2. An error about a long constant prints the whole constant

Case 1 with a 50 KB font as the constant prints every byte of the source line, once for each constant. Four refused fonts and icons gave 587 KB of output.

**Instead:** cut long lines when reading build output (`cut -c1-300`).

## 3. Solved: one unknown name anywhere stopped every build in the workspace

With members `a` and `b`, a name in `b` that nothing declares made `blood build a.main` fail, although `a` doesn't use `b`. A build with 0.0.30 looks only at `a` and what it needs. `blood check` still looks at all of them, and an unknown name in `b` can still stop `blood test a` too.

The page-file generator still has its own workspace in `blood/tools`, from when the server didn't load until its output existed.

## 4. A task can't take a socket directly, and can't be left running

```blood
let fd = std.sys.Net.accept(listener)?
let t = fork { serve(fd); std.sys.Net.close_quiet(move fd) } // refused: worker_violation
```

The compiler names the way round it: send the socket through a channel. `std.os.into_raw(move fd)` before the `fork` and `std.os.from_raw` in it work too, but then nothing checks any more that the socket is closed, and closed only once. Every task must also be joined or cancelled, so a loop that starts one task per connection would collect finished tasks for ever.

**Instead:** workers that stay, fed by a channel, with one more started when all are busy (`blood/serve/room.blood`).

## 5. When every thread is waiting, the whole program stops answering

This is a documented limit, but it fails silently. Each blocked read holds a system thread, up to 254 of them with 4 processors and 510 with 32. After that, new connections are accepted and never answered, with no error.

**Instead:** count open connections and refuse new ones below the limit.

## 6. A program built on a new Linux doesn't start on one that is a little older

Blood looks at the C library of the machine it builds on. With glibc 2.36 or newer it packs a list in the program in a form that older ones can't read, even though the program uses no function newer than glibc 2.34. On a system before 2.36 it then stops at the start with ``version `GLIBC_ABI_DT_RELR' not found``.

**Instead:** build with `BLOOD_NO_RELR=1`, as `scripts/release/package.sh` does.

## 7. The address checker prints linker warnings in release builds

`blood build --asan` prints about 130 lines (28 KB) of `--icf=safe conservatively ignores SHT_LLVM_ADDRSIG` warnings from Clang's own library (Clang 23.1.5). The program works. With `--dev --asan` there are none.

## 8. A fault in a release build names no functions in the list of callers

The first line gives the fault, the function and the source line. The list of callers below it has only addresses, because release builds leave the names out. With `--symbols` or `--dev` it gives the names, as long as the program can read `/proc`.

**Instead:** keep the first line in the log. Build with `--symbols` when the callers matter.

## 9. A folder listing leaves out some names without saying so

`std.sys.Fs.list` skips file names that aren't valid UTF-8, and gives no error.

**Instead:** use `std.sys.Fs.list_lossless`, which returns those names separately. `embed` does, and refuses them.

## 10. Files in memory treat a backslash as a folder separator

With `std.sys.MemFs`, writing `/in/a\b.txt` fails with "No such file or directory" when `/in` exists. On a Linux disk, `a\b.txt` is an ordinary file name.

**Instead:** test such names on a real disk.

## 11. Solved: a package that isn't declared as a dependency half worked

Up to 0.0.25, a package could use another one's types and functions without naming it in its `deps`, and only calls like `v.twice()` failed, for a reason that wasn't named. 0.0.26 refuses the first use and says which line `deps` needs: "add `Dep { name: "x" }`".

## 12. Blood's Unicode rules are a version ahead of Go's

`std` follows Unicode 18, and Go 1.27 follows Unicode 17. The two differ in which characters are letters, can be printed or change with case.

**Instead:** use `core.text`, whose tables come from Go, for everything that is stored, compared or shown in quotes.

## 13. A test can't be named like a function

`fn sum() -> u64 { 1 }` and `test "sum" { assert sum() == 1 }` in one namespace fail with `duplicate_definition`.

**Instead:** name a test with a sentence.

## 14. A test can't skip itself, and a passing test hides what it prints

There is no way to say in a test that something it needs is missing. A test that returns early counts as passed, and `blood test` doesn't show its messages.

**Instead:** `core`'s tests print `skipped: there is no recording at …`, which `blood test --show-output` shows. Set `BLOODHOUND_ORACLE` where they must not skip.

## 15. `pkg/vt` isn't xterm.js

None of these is a fault, but each showed as a difference from today's terminal. All on a terminal 5 columns wide unless noted:

| Output | `pkg/vt` | xterm.js 6.0.0 |
|---|---|---|
| `abcde ESC[K f` | `abcdf` | `abcde`, then `f` on the next row |
| `abcde TAB f` | `abcdf` up to Blood 0.0.23, since then like xterm.js | `abcde`, then `f` on the next row |
| `abcdefg ESC[A CR LF X` | the second row still continues the first | it no longer does |
| `y ESC[C ESC[2b` | repeats the last character printed | repeats only a character directly before |
| bytes that aren't UTF-8 | `�` | nothing |
| a narrower window | wraps the row with the cursor, and moves coloured blanks to a new row | cuts the row with the cursor, and drops those blanks |
| an open link when the second screen starts | each screen has its own | carried over |
| history | limited by bytes | limited by rows |

It also answers programs in its own words, and understands many sequences that xterm.js ignores.

It counts columns much more like Herdr Core 0.1.23 than xterm.js does: of 97 texts compared, 91 are the same as in Core, against 61. These kinds still differ from Core:

| Text | `pkg/vt` | Core | xterm.js |
|---|---|---|---|
| Hindi letters joined to a last `र`: `श्र` `क्र` `त्र` | 1 | 2 | 2 |
| joined letters of Bengali, Gujarati, Malayalam and Telugu: `ক্ষ` | 1 | 2 | 2 |
| joined Hindi letters with a vowel sign: `क्षि` | 3 | 2 | 2 |
| half a flag: `🇺` | 1 | 2 | 1 |
| `⚡` or `✅` asked for as text (with U+FE0E) | 2 | 1 | 2 |

The columns are counted inside the package while it prints, so the terminal can't put them right from outside without printing each of these characters itself.

**Instead:** the page's first terminal read the output before `pkg/vt` did, answered programs itself, and did the erasing, line feeds and resizing that differ. The page doesn't use `pkg/vt` any more.

## 16. A new `Bytes` for each character is slow in the page

Joining 64 KB of text through one small `Bytes` per character took about 40% of the module's time under heavy output. With the processor slowed four times, 4 MB of full-screen redraws took 5.5 seconds; copying whole runs instead took 0.4.

**Instead:** collect into one buffer, and copy slices rather than characters.

## 17. An atomic value can't be reached through a local view

```blood
struct Item { flag: std.sync.Atomic<bool>, text: std.sync.Mutex<str> }
struct Items { all: Vec<Item> }

fn set(a: Items, n: u64) {
    let i: view Item = a.all[n]
    i.flag.store(true, .Release)
}
```

This fails with "a value that is kept (stored, returned or moved on) must be owned", which has nothing to do with it. In a larger program `blood check` passed and only `blood build` refused it.

**Instead:** give the type a function, `fn Item.set(i: Item) { i.flag.store(true, .Release) }`, and call `a.all[n].set()`.

## 18. Solved: the functions of a private type were missing in other files

With `priv struct Row { n: u64 }` and `fn Row.thrice(r: Row) -> u64` in one file, another file of the package could hold a `Row` and read `row.n`, but `row.thrice()` failed, with "no method `.thrice` on `s.Row`". It works with 0.0.30, and other packages still can't call it.

Some types are still without `priv` for that reason, such as those that `serve/README.md` lists.

## 19. A step that borrows from a list of linear values can break other calls in the same loop

In a long `loop`, `blood check` was content and `blood build` refused the call of a function that came as a parameter, with "BIR ownership rule UseUninit: reading from an uninitialized or already-moved slot":

```blood
loop {
    if over { hang_up() }                       // refused here
    …
    let sent: Result<u64, std.sys.IoError> = .Ok(0)
    if !SignIn.guard({ || sent = try std.sys.Net.send_from(wires[0].fd, s.stream.out, 0) }) { continue }
```

`hang_up` has nothing to do with it: every such call in the loop was refused, and none once the step was gone. Six small functions of the same shape were accepted, so this has no small case. The shortest that was still refused is `serve` in `terminal/core/run.blood` cut down to 72 lines.

**Instead:** put the step into a function of its own that gets the one value: `wires[0].send(s.stream.out)`.

## 20. A function can't hand on part of a view that another function gave it

```blood
namespace a
pub struct In { names: Vec<str> }
pub struct Out { list: Vec<In> }
fn pick(o: Out, i: u64) -> view In from { o } { o.list[i] }
pub fn directly(o: Out) -> view str from { o } { o.list[0].names[0] }    // accepted
pub fn through(o: Out) -> view str from { o } { pick(o, 0).names[0] }    // refused: unsupported ownership
```

Both give the same view from the same parameter. The message speaks of branches (`if`, `match`, `??`), and there are none.

**Instead:** write the whole path out from the parameter each time, as `page.home.terminal` and `page.home.tab` do.

## 21. A constant worked out from another can't be a pattern

```blood
namespace a
const FIRST: u32 = 100
const NEXT: u32 = FIRST + 1
pub fn is_next(n: u32) -> bool { match n { NEXT => true, _ => false } }    // refused: unsupported_pattern
```

The message is clear, so this is a limit rather than a fault. It means that numbers which must follow another package's can't be tied to them in a `match`.

**Instead:** write the numbers as literals, with a note on what they must not clash with.

## 22. A program can't raise its limit on open files with the library

`std.os.nofile_soft_limit()` reads it, in a package that declares `ffi`. The call that raises it is private in `std`: using `std.os.FdAtSys.setrlimit` is refused with `sealed_field_write`. Go raises the limit by itself at start-up, so today's program never met the usual 1024.

**Instead:** `blood/core/open_files` declares that one system call itself. Beside it the product declares only the two in `blood/core/mac`. Programs that Shepherdr starts get the raised limit too; Go gives them the old one back.

## 23. Solved: nobody could ask whether a task has finished

Every task must be joined, and joining waits. With Blood 0.0.23, a program that starts tasks for as long as it runs couldn't tell which ones are done. Now `task.is_finished()` says so without waiting; we tried it with 0.0.26 and 0.0.28. It stays false for a task that ended in a fault.

`serve/run.blood` still lets each task put its number in a shared list as its last step, and joins only those.

## 24. A closure parameter can't be called beside a task that is kept

```blood
priv fn quiet() {}
fn each(say: |u64| -> ()) needs { std.tasks.Tasks } {
    scope {
        let all = Vec.new_linear<std.tasks.Task<(), std.tasks.NoError>>()
        let i: u64 = 0
        while i < 2 { i += 1; if i == 1 { let w = fork { quiet() }; all.push_linear(move w) } else { say(i) } }
        all.drain_with { move t => t.join_ok() }
    }
}
```

`blood check` accepts it. `blood build` stops at `say(i)` with "BIR ownership rule UseUninit: reading from an uninitialized or already-moved slot". It works when each task is joined in the same turn of the loop.

**Instead:** make the call an operation of a service.

## 25. Two builds of one workspace at the same time can stop each other

Two `blood build` commands started together in one workspace, with the same cache folder, can end one of them with "source was superseded by a newer owner". Its old output file stays, so a script that goes on uses the program of an earlier build.

**Instead:** build one after the other in a workspace, and remove the old output first.

## 26. A fault ends the program, and nothing can catch it

An index beyond the end, a sum that is too large or a failed `assert` ends the whole program at once. There is nothing like Go's `recover`, and a task or scope doesn't hold it back:

```blood
scope {
    let t = fork { let v: Vec<u8> = []; let _ = v[3] }
    t.join_ok()
}
// never reached
```

A task that only computes, such as decoding a picture, can't be ended from outside either: cancelling works only where it waits. So a library that reads a stranger's data is as strong as its weakest index.

**Instead:** what may fail in any way, or take any time, is a program of its own. `shares/decoder.blood` is Shepherdr itself, started with another argument.

## 27. `pkg/image` takes more memory for some PNGs than Go does

A PNG whose picture is larger than 256 MiB before it is made into pixels is refused, which a 16-bit one with an alpha channel is from 33.5 million pixels. The others take four bytes for each pixel, twice the size of the file, and for 16-bit and interlaced ones the whole unpacked picture as well. A noisy 6300 by 6300 picture of 96 MiB took 376 MiB, where Go needs about 160.

**Instead:** `shares/decoder.blood` works out beforehand what a picture takes in both, and refuses the ones over the limit.

## 28. Only a program can hand out `std.os.Libc`

`std.os.Fd.fstat` with `std.sys.stat_uid` says who owns an open file, but it needs `std.os.Libc`. A function or layer of a library can't provide that itself, even if its package declares `ffi`:

```blood
pub fn is_ours(fd: std.os.Fd) -> bool { provide { std.os.Libc } { … } }      // refused: service_wiring
```

`main` and tests may, if their own package declares `ffi`. `allow_ffi` on the dependency isn't enough.

**Instead:** a service with that one question, `blood/core/owner`. Libraries ask it, and the program provides it. Their tests use a stand-in, so they need no `ffi`.

## 29. A layer can't borrow a local value that holds a lock

```blood
layer Page(m: Manager): SignIn { … }      // Manager has a std.sync.Mutex in it
let m = Manager.new()
provide { Page(m) } { … }                 // refused: layer_captures_borrow
```

**Instead:** hand `m` to a function that does the `provide`. As a parameter it may be borrowed. `blood/access/manager_tests.blood` has an example.

## 30. An `Option` can't lend a value that holds a lock

```blood
struct Box { m: std.sync.Mutex<u64> }
struct All { one: Option<Box> }
match a.one { .Some(b) => b.get(), .None => 0 }      // refused: not_copyable
```

**Instead:** a `Vec` with one value or none, and `a.one[0].get()`. The program holds its sign-in that way (`blood/app/server.blood`).

## 31. A package's own tests lose `std.os.Libc` once another package depends on it

The tests of a package with an `ffi` block may provide it (28), until a package of the workspace lists it as a dependency without `allow_ffi: true`. Then they are refused with "package does not declare capability `.Ffi`", which it does. One package that lists it with `allow_ffi: true` is enough to end that.

**Instead:** libraries list `core.folder` and `core.owner` without it, and the check's package, which provides them, with it.

## 32. `pkg/http`'s client doesn't fit a small library that sends one request

- **Rights:** a package that depends on `http` must itself have every right that `http` lists, `.Process` among them: "dependency 'http' requires capability '.Process', which exceeds package 'push' own caps ceiling".
- **Two clients:** `ClientFetch` connects only to IPv4 addresses and takes headers of up to 1 MiB. The other one, `ClientReactorCore`, does IPv6 and has a limit for headers, but it is made for many connections at once and needs the same rights.

**Instead:** `blood/push/send.blood` uses `tls.io` over `std.sys.Net`, writes the one request itself and reads only the answer's status.

## 33. Looking up a name can't be stopped

`std.sys.Dns.resolve` waits in the system's `getaddrinfo`. Neither `with_timeout` nor cancelling its scope ends it: both wait until it returns, which without a name server can take half a minute.

**Instead:** `blood/push/lookup.blood` asks on threads of its own, and whoever wants the answer waits for it with a time limit. Only the end of the program still waits for a question under way.

## 34. Waiting for a child process isn't quiet

`IoChild.wait` and `wait_within` look every 20 ms whether their task is cancelled, for as long as the child runs. A parent that only waits wakes 50 times a second (measured: 51). Inside, `std` does wait for the end itself (`exit_wait.blood`), but only for one such step, and that part is private. The signals that can be watched don't include the one for a child's end.

**Instead:** nothing for now. It costs next to no processor time. `blood/terminal/tui/child` could do it without looking, with a way to let a child write to Shepherdr's own output.

## 35. `blood check` passes a layer that `blood build` refuses

```blood
layer Printing(): Log needs { std.sys.Stdio } {
    fn write(facts: [(str, str)]) {
        let fields: Vec<Field> = []                                    // Field.Str holds two views
        for (name, value) in facts { fields.push(.Str(name, value)) }  // build: LenderKilled
    }
}
```

In a function of its own, `check` refuses it too. In a layer only `build` does.

**Instead:** a slice of structs with the two texts lends them; a slice of pairs doesn't (`log` in `blood/app/herdr_core.blood`). Build the program before you trust a check.

## 36. Solved: a program for Intel Macs built only with `--lto`

With Blood 0.0.23, `blood build --target x86_64-apple-darwin` stopped for every program, even one that prints a line:

```
error: unsupported relocation with subtraction expression, symbol '_.fn_…' can not be undefined in a subtraction expression
```

With 0.0.25 the whole program builds without `--lto`, also with `BLOOD_CC`. Tried on Linux with Clang 23, up to `/usr/bin/codesign`, which only a Mac has. There is no Blood that runs on an Intel Mac.

**Still so:** `scripts/release/package.sh` builds that target with `--lto full`, on an Apple silicon Mac. A program without it hasn't run on a Mac yet.

## 37. Solved: each new cache folder needed `blood pkg fetch` first

Up to 0.0.25, `blood build` refused a workspace with official packages until `blood pkg fetch` had run with the same cache folder. 0.0.26 gets them by itself.

**Still so:** `scripts/release/toolchain.sh` runs `pkg fetch`, so that a release gets everything in one step, checked against `package.lock`.

## 38. Two `blood check` at a time in one workspace stop each other

The older one ends with "source was superseded by a newer owner", also if it is the first step of a script that then runs tests.

**Instead:** one workspace, one command at a time, or a clone for each.

## 39. A child process can't get an argument or a variable that isn't UTF-8

`std.os.args_bytes()` and `std.sys.Env.vars_bytes()` read any bytes, and `std.path.OsPath` opens any file. But `std.sys.Command` has `args: Vec<str>` and `env: Option<Vec<str>>`, and `std.sys.ProcSys.spawn_attrs` takes `Vec<str>` too. `Env.vars()` leaves such variables out.

**Instead:** Shepherdr doesn't start with such an argument, or with such a value in a variable that names a folder, and says so. Any other such variable doesn't reach its server, `herdr` and `herdr-app`.

## 40. With an old cache, `blood test` can refuse code that is gone

`blood test page.reader page.shell` ended with `refused=17`: "prior incomplete reach" for functions and tests that had been deleted some hours before. All 144 tests of the two packages had run and passed, but the last line had no `ok`. In the same cache folder `blood test page` refused nothing. `BLOOD_NO_VERDICT_CACHE=1` changed nothing; a new cache folder did. We have no small case for it.

**Instead:** if a refused name isn't in the source any more, run it again with a new cache folder.

## 41. Tests that run side by side share one `TMPDIR`

The documentation of `std.test.TempDir` promises each test a `TMPDIR` of its own. Tests of one package that run at the same time get the same one, so two that choose the same name for a folder meet in it.

**Instead:** `core.samples.new_folder` makes a folder with a random name and has the system refuse one that is taken.

## 42. `std.sys.Unix.listen` shows its socket before anybody can connect

The file is there a moment before it listens. Whoever waits for the file and then connects can be refused.

**Instead:** `listen_with_mode` shows the file only once it listens. Its path needs 12 bytes more.

## 43. A text cut from itself is refused later, in another line

```blood
let name = given.clone()
if name.starts_with("a-") { name = name[2..name.len()] }
out.push(name)
```

`blood check` refuses `out.push(name)`: "a value that is kept must be owned". The line above it is the cause, and the message doesn't name it. Asked for `.to_owned()` there, the compiler says that `s[a..b]` already is a `str` and needs no copy.

**Instead:** `name = name[2..name.len()].clone()`.

## 44. A part of a loop's element can't be kept without a copy

```blood
priv struct File { id: str }
fn ask(ids: Vec<str>) {}
fn each(all: Vec<File>) { for f in all.clone() { ask([f.id]) } }      // refused: view_escapes
```

New in 0.0.25; 0.0.23 accepted it. The same goes for a part of a value that a `match` or an `if … is` took apart. The message names the right line and says that the value must be owned.

**Instead:** `f.id.clone()`.

## 45. A generic function can't change its own value without `std.Storable`

```blood
trait Fills { fn empty() -> Self
    fn fill(mut x: Self) }
fn made<T: Fills>() -> T { let x = T.empty(); T.fill(mut x); x }      // refused: cannot_mutate_immutable_borrow
```

New in 0.0.26, for any `T` that could be a view. The message says what to add, but only one function deep: each caller is refused in turn, and `blood rewrite` doesn't add it. A trait can't have the bound itself (`trait Fills: std.Storable`), and with two bounds `T.empty()` must be written `Fills.empty<T>()`.

**Instead:** `T: Fills + std.Storable` on every function between. `blood check --all-errors` lists more of them at once.

## 46. A program's package can't be another one's dependency

If any package of the workspace lists `x` in its `deps`, `x.main` may no longer provide `std.sys.Host`: "only a program root grants it". New in 0.0.26; 0.0.25 accepted it.

**Instead:** what a check shares with others is a package of its own, `blood/terminal/core/check/shared`.

## 47. `blood test` can need a `blood check` first

With member `b` holding a helper in a `_tests.blood` file, and `a` using it in its own tests, `blood test a` and `blood test a/a_tests.blood` can be refused with "`b.help` is not bound". It depends on what the cache already holds. In our workspace it happened to `blood test herdr/core` after `blood build app.keep.main` in an empty cache, and to `blood test access/crowd_tests.blood` after `blood test access --list`. New in 0.0.30. It only refuses, so no test passes wrongly.

**Instead:** `blood check` first, as `scripts/release/test.sh` does.
