# The source

The whole program, the page included, for Blood 0.0.23. [Architecture](../docs/bloodhound/architecture.md) shows how the parts work together. It takes nothing from the Go version beside it: what both need, such as the icons, is here again.

| Folder | What is in it |
|---|---|
| [`app`](app/README.md) | The program: start and stop, commands, flags, and which address does what |
| [`serve`](serve/README.md) | HTTP and WebSockets |
| [`access`](access/README.md) | Trusted devices and signing in with passkeys |
| [`push`](push/README.md) | Notifications |
| `herdr` | Following and asking Herdr: [`core`](herdr/core/README.md), `tui`, and [`actions`](herdr/actions/README.md) for what you do on Home |
| `terminal` | Terminals for a page: [`core`](terminal/core/README.md) and [`tui`](terminal/tui/README.md) |
| [`uploads`](uploads/README.md) | Files you send to a terminal |
| [`shares`](shares/README.md) | Files agents share with you |
| [`tickets`](tickets/README.md) | Tickets and projects, and typing into terminals in [`wake`](tickets/wake/README.md) |
| `core` | What the server and the page share: messages, JSON and text. No files and no network, except in `dial`, which connects to a local socket, and `folder`, `mac`, `open_files` and `owner`, which ask the system about files and users. |
| `page` | The page's logic: `shell` holds it together, `home`, `reader`, `tickets`, `projects`, `shared`, `sheets` and `settings` are its screens, [`bloodterm`](page/bloodterm/README.md) is the terminal, [`markdown`](page/markdown/README.md) shows Markdown, and [`dom`](page/dom/README.md) is what the browser can be told |
| `js`, `assets` | The JavaScript between the browser and `page`, and the styles, fonts and icons. Every colour is named in the first block of `assets/page.css`. |
| `tools` | Puts the page's files into the program |
| [`oracle`](oracle/README.md) | What the released Shepherdr did, recorded, for the tests |

Each README says how to use its package. Those of `access` and `serve` list everything that other packages use; for the others, and for packages without one, the comments in the source have the rest.

Everything in this table goes into the program, except `tools`, `oracle`, `core/tables`, which writes `core/text/tables.blood`, and every folder named `check`. Those compare a package with the released Shepherdr. `workspace.blood` lists the packages in the same groups.

## Build and test

From this folder, with `blood` on `PATH`:

```sh
blood pkg fetch                       # once, and after package.lock changes
blood check                           # types and ownership of everything
blood test access push                # some packages; without names, all of them
blood test access --asan              # with the address checker; --tsan is the thread checker
sh app/build.sh NEW_FOLDER            # the program with the page in it: NEW_FOLDER/shepherdr
```

Some tests need `TMPDIR`, a folder on disk with a short path. `BLOOD_JOBS=2` keeps a build small. How to run a `check` folder is in its package's README or in the first lines of the script.

- A handler never changes anything for a person outside `App.guard`, so that nothing goes on after a sign-out. Its answer goes through that by itself.
- What comes from outside is read with checks that return an error. A fault ends the server.
- No unsafe code. Three functions of the system are declared by us, because Blood has none for them: `setrlimit` in `core/open_files`, and `getsockopt` and `sysctl`, only for a Mac, in `core/mac`. `app`, `core/folder`, `core/owner` and `terminal/tui/child` ask for `std.os.Libc`, the right to call the system directly, and so do the tests of `tickets` and `tickets/wake`.
