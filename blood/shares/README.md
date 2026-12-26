# shares

Files that agents share with the person: the folder they are kept in, their small pictures, the socket that takes them, and the command `shepherdr share`. This package knows nothing about HTTP.

This page has what other packages need most. The comments in the source have the rest.

## The program provides

```blood
pub shareable service shares.Listener {
    fn changed();                               // the list changed: ring a bell, don't wait
    fn shared(files: [shares.Record]);          // what one command shared, once it ends
}

pub shareable service shares.Herdrs {
    fn socket(herdr: shares.Herdr) -> Option<str>;                                      // the one it follows
    fn terminal(herdr: shares.Herdr, name: str) -> Option<shares.Terminal> fails { core.private.Refused };   // read now, within 5 s
    fn is_current(source: shares.Source) -> bool;
}

pub shareable service shares.Tickets {          // `shares.NoTickets` when they are off
    fn are_on() -> bool;
    fn answer(number: u64, source: Option<shares.Source>, space: Option<shares.Space>, request: [u8]) -> shares.Answer;     // .Now { line }, .Later or .Nothing
    fn look(number: u64) -> Option<std.bytes.Bytes>;
    fn forget(number: u64);
    fn can_link(number: i64) fails { core.private.Refused };
    fn link(number: i64, source: Option<shares.Source>, file: shares.Record) fails { core.private.Refused };
}
```

A command that waits for a person costs no thread. `answer` may read Herdr, and says `.Later` for one that waits: keep it under `number`. `look(number)` is asked at once after that, and again for every waiting command after each `files.tickets_changed()`. When it answers, or when `forget(number)` says that the command is gone, drop it. `look` runs on the thread that takes new commands, so it must not wait for Herdr.

With `tickets`: keep the `Waiting` of `.Later` in a map by number, and call `files.tickets_changed()` in `tickets.Listener.changed`. It only rings a bell, so it may be called while the store is locked.

`uploads.Log`, `core.folder.Folders` and `core.owner.Owner` are needed too. See the README of `uploads`.

## The files

```blood
let files = shares.Store.open(folder, limit, total, decoder)?
defer files.close()
```

- `folder` is `-share-dir`, or `shares.default_folder()`. If another Shepherdr has it, the failure is `.InUse`, and nothing was changed.
- `decoder` is the command that makes small pictures. See below.
- `files.make_pictures()` needs a thread of its own until `files.stop()`, which also ends `serve`.

| | |
|---|---|
| `files.list() -> Vec<Record>` | All of them, newest last |
| `files.get(id)` | One record |
| `files.open_file(id) -> Option<(std.os.Fd, Record)>` | Its bytes, for the preview or download |
| `files.picture(id) -> Option<Picture>` | The small picture, after at most two seconds |
| `files.delete(ids) -> Deleted` | Exactly these. Says which went and which were gone already |
| `files.show(viewer, view)`, `files.hide(viewer)` | A list is in view on some device: what it has counts as seen, also files that arrive meanwhile. `viewer` is a number of the caller's |

`core.text.file_type`, `file_tag` and `size` say how a file is shown. `source.handle()` is what the browser may know of a source. `shares.is_id(text)` checks an id.

## The socket

`shares.listen(path)?` opens it, at `-share-socket` or `shares.default_socket()`. `shares.serve(files, move door, options)` answers until `files.stop()`, on a thread of its own, and then removes the socket.

- At most `MOST_COMMANDS` (12) commands are served at the same time, each with two threads and three open files. More wait. One that has said nothing yet doesn't count, so it keeps nobody waiting; it is given up after 10 seconds.
- At most `MOST_WAITING` (500) more wait for tickets or have said nothing yet, each with one open file. Count them in when you decide how many files the server may use.

`Options` has Shepherdr's address, or nothing, and the slowest that a file may arrive in bytes a second.

Who asks is found from the process at the other end, which Linux names. The terminal that the command says it runs in counts only if the process of that terminal, read from Herdr now, is one of its parents. Otherwise the file is from Outside Herdr.

`shares.agent_terminal(herdr, name)` and `shares.agent_by_id(id)` find a terminal with an agent in the same way for tickets. `shares.is_running(source)` and `shares.is_closed(source)` look at its process.

## The commands

`shares.share_command(arguments) -> u8` is `shepherdr share`, with the words after `share` as `std.os.args_bytes()` gives them. `shares.send_ticket(socket, request)?` sends one request of `shepherdr ticket` and gives the answer's line.

## Small pictures are made by a second program

A picture can be made to stop its decoder or to keep it busy for ever. Go catches both within Shepherdr. Blood can't: a fault there ends the whole program. So the decoder is a program of its own, which is Shepherdr itself started with the argument `shares.DECODER`. `main` calls `shares.decode_picture()` for it and does nothing else.

It gets the picture on its standard input and gives the small one on its standard output. It gets no other files, no paths and no environment. It is ended after 20 seconds, when the file is deleted, and when Shepherdr stops. Before it decodes anything it works out what that takes, and refuses more than 352 MiB. Should it ever hold more than 448 MiB all the same, it is ended.

Three kinds of pictures end differently than today:

- PNGs over 40 MB with an alpha channel and nearly 40 million pixels, and 16-bit PNGs over some 35 million pixels, go without a small one, because Blood's decoder would take more than the limit.
- JPEGs without tables for their codes, which some cameras' films are made of, get a small one.
- Damaged pictures aren't always given up at the same place.

## Not as today

- The path of the socket's folder can have 93 bytes at most, and 89 on a Mac. Today it can have the socket's whole 107 bytes, less the name. Blood makes a socket in a folder of its own first. The error says so.
- At most `MOST_WAITING` commands may wait for tickets. The next one is told `too many commands are waiting for tickets; try again later`. Go has no limit of its own.
- Two or more Shepherdrs, one in Go and one in Blood, can take turns on one folder. They can't use it at the same time, as before.
