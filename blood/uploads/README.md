# uploads

Files that a person sends to a terminal. Each space gets a private folder, and the agent is told the paths. This package knows nothing about HTTP or Herdr.

This page has what other packages need most. The comments in the source have the rest.

## The program provides

```blood
pub shareable service uploads.Log {
    fn write(level: uploads.Level, text: str, facts: [(str, str)]);     // name and value
}
```

`core.folder.Folders` and `core.owner.Owner` are needed too. Only `main` can provide them, because only it may hand out the right to call the system:

```blood
provide { std.os.Libc } { provide { core.folder.System, core.owner.System } { … } }
```

## Starting and stopping

There is one manager for each Herdr, each with a file of its own.

```blood
let uploads = uploads.Manager.open(parent, path)?       // -upload-parent, and uploads.json or uploads-core.json
defer uploads.close()
scope {
    let cleaning = fork { uploads.run() }               // removes folders of spaces that closed
    …                                                   // sends and `observe`, from any thread
    uploads.stop()                                      // ends every send, and `run`
    cleaning.join_ok()
}
```

`uploads.default_path()` is where `uploads.json` is today. Failures are `core.private.Refused { text }`; the text is for the log.

## Telling it which spaces there are

`uploads.observe(spaces, no_layout, baseline)`, after each complete reading of Herdr has been shown.

- `spaces` are the ids, with `uploads.OTHER` for Other terminals if Home has that group.
- `no_layout` is `herdr.core.Snapshot.no_layout`. No space's folder goes then.
- `baseline` is true for the first reading of a connection.

## Sending

```blood
let sent = uploads.send(space, label, files, mut body,
    || …,                               // is the agent still there? Result<(), core.private.Refused>
    |mut body, mut into, most| …,       // the next bytes of the files, at most `most`. Result<u64, core.private.Refused>
    |mut body, batch| …)                // type it. uploads.Sent
```

- `files` are `uploads.File { name, size }`, in the order of their bytes in `body`. Check their sum with `limit.allows(total)` first.
- `body` is any value of the caller, such as `serve.Exchange`.
- The second function runs in a scope that is cancelled when the space closes or Shepherdr stops, so a wait for the browser ends. This takes one more thread while files arrive.
- The third function makes the text with `uploads.submission(batch.paths, message)?` or `uploads.insertion(batch.paths, message)?`, asks `batch.check()?` last of all, and types it.
- The files are removed again when the outcome is `.NotSent` or `.Occupied`. For `.Forwarded` and `.Unknown` they stay.

`sent.outcome.word()` is the word for the page. `sent.problem` has a text for the log, and `unread`, which the caller sets when the end of the body can't be read. Files whose bytes stop coming are an ordinary `NotSent`, as today.

`uploads.Limit.read("2GiB")` reads `-upload-limit`; `uploads.DEFAULT_LIMIT` is 1 GiB. `uploads.NAMES_LIMIT` is for the line with the names.

## Private folders

`core.private` has the rules for folders and files that only their owner can use, and `core.private.Refused`, the failure that says why one isn't used. `core.folder.replace` writes a file in one step.

The tests that need real folders are in `shares/check` for the same reason.
