# herdr.actions

Does what a person asks for on Home: new, named, split, pinned and closed, in the Herdr TUI (`tui`) and in Herdr Core with the Herdr app (`core`). It knows nothing of HTTP. The messages are today's; `core.model.actions` has them for the page and the server.

```
let a = Actions { tui: Tui.new(tui_client, home), core: [Core.new(core_client, app, home)] }
a.prepare(body, for_terminal)                 -> Option<Answer>
a.run(tui_board, core_board, body, for_terminal) -> Option<Answer>
```

| Address (all `POST`) | Call |
|---|---|
| `/api/workspace-actions/prepare` | `prepare(body, false)` |
| `/api/workspace-actions` | `run(tui, core, body, false)` |
| `/api/terminal-actions/prepare` | `prepare(body, true)` |
| `/api/terminal-actions` | `run(tui, core, body, true)` |

`.None` means that the session is over: 401 `Sign in again.` Otherwise send `answer.status()` and `answer.write()`.

**The caller** checks the sign-in, the origin and `Content-Type: application/json` as today, reads at most `MOST_REQUEST` bytes (more is 400 `invalid_request`), and keeps its thread in `run` if the browser leaves: a change that has started goes on.

**`main`** provides `access.session.SignIn` for the person who asks, `herdr.core.Log`, and `terminal.tui.child.System`. `core` is `[]` if Shepherdr follows no Herdr Core. `home` is the person's folder, or empty if nobody knows it. `App.find` and then `App.check` say whether there is an app that can be used; `app` is `.None` without one, and for a custom Herdr Core socket, as today.

Home's five-second question to the window isn't here: whoever writes `herdr.core.Listener` asks `App.window_open` in a task of its own, since it can take three seconds, and passes the answer to `Board.window_is`.

## Requests

Every request has `herdr` and `action`. It has exactly the fields listed: one more, one less, `null` or another type is `invalid_request`. **t** stands for `workspace_id`, `tab_id`, `pane_id` and `terminal_id`, none empty.

| Action | Fields | TUI | Core | Answer |
|---|---|---|---|---|
| `create_space` | `working_directory`, maybe `label` | yes | window | done |
| `create_space` | `working_directory`, `best_effort: true` | | shell | done |
| `create_worktree` | `workspace_id`, maybe `branch` | yes | | done |
| `rename_space` | `workspace_id`, `name` | | window | done |
| `rename_tab` | `workspace_id`, `tab_id`, `name` | | window | done |
| `new_tab` | `workspace_id` | | window | terminal |
| `new_tab` | `workspace_id`, `best_effort: true` | | shell | terminal |
| `close_workspace` | `workspace_id`, `expected` | yes | Core | done |
| `close_group`, `delete_checkout` | `workspace_id`, `expected` | yes | | done |
| `split_terminal` | **t**, `direction`: `right` or `down` | yes | window | terminal |
| `split_terminal` | **t**, `best_effort: true` | | shell | terminal |
| `rename_terminal` | **t**, `name` | yes | | done |
| `close_terminal` | `expected` | yes | Core | done |
| `pin_agent`, `unpin_agent` | **t** | | Core | done |

*window*: the Herdr app's open window does it. *shell*: the window is closed, so Herdr Core starts a shell with the app's labels, and the app adds it when its window next opens. *Core*: Herdr Core does it itself, with or without the window.

`~` and `~/…` start in the person's folder. A name of only spaces is none.

`prepare` takes the closing actions without `expected` (`close_terminal` then has **t**) and answers with the facts to confirm. `run` compares `expected` with a new complete read: if anything differs, nothing is closed (`stale`).

## Answers

200 with the outcome `prepared` and the facts in `expected`, or `succeeded`, with the four ids of a new `terminal` where the table says so. Otherwise the outcome is `refused` with a `reason`, sometimes with `detail`, which has untrusted text from Herdr. In the last row it is `unknown`:

| Status | `reason` | When |
|---|---|---|
| 400 | `invalid_request` | not a request; no Core or no app here; a Core folder that isn't absolute; `~` without a home folder |
| 401 | | signed out; the caller answers this |
| 404 | `not_found` | the target isn't there any more, or is elsewhere |
| 409 | `not_applicable` | it is there, but doesn't have this action |
| 409 | `busy` | that Herdr is still making another change |
| 409 | `stale` | not what the person confirmed |
| 422 | `herdr_refused` | Herdr said no; `detail` has its words |
| 422 | `checkout_has_changes` | `delete_checkout` would lose work |
| 422 | `folder_missing` | Core: the folder isn't there, or isn't one |
| 503 | `herdr_unavailable` | nothing was sent |
| 503 | `app_closed` | the app's window is closed; nothing was sent |
| 502, 504 | | it went out, but nobody knows whether it worked. 504: it took too long |

## Rules

- **The target is looked up at the last moment.** The page's ids count only if a complete read, right before, has them together in one place and Home offers the action there.
- **Nothing twice.** One change at a time in each Herdr; a second one is `busy`. What may have arrived is never sent again.
- **Nothing after a sign-out.** Each request to a Herdr, and each start of `herdr-app do`, happens inside `SignIn.guard`, so a sign-out waits for it and the next one doesn't go out. Closing a space ends its terminals one by one, so a sign-out stops in between.
- **Names are data.** They go to Herdr as JSON strings, and to `herdr-app` as one argument without a shell.
- **`herdr-app`** is only run with `--version`, `commands`, `status` or `do`. Anything else could open its window.

## Tests

`blood test herdr/actions` runs the package's own tests and those in `check` with shell scripts as `herdr-app`. `check/_go/side.go` compares with today's Shepherdr. Each program goes alone through the same steps on a real, isolated Herdr TUI and Herdr Core, with a small stand-in for the Herdr app; then the two `record-*.txt` in `TMPDIR` have to be equal. Run it isolated, as [oracle/README.md](../../oracle/README.md) says for recording, with `SIDE_AGENT` set to `oracle/_record/programs/agent.sh` and `SIDE_TOOLS` to a folder with `git`, `sh` and `sleep`:

```sh
blood build herdr/actions/check -o $OUT/side
go build -o $OUT/compare herdr/actions/check/_go/side.go
$OUT/compare $SHEPHERDR $OUT/side $HERDR $HERDR_CORE $PORT
SIDE_REQUESTS=120 $OUT/compare …                    # seconds of damaged requests to both
SIDE_SIGN_OUT=1 SIDE_BLOOD_ONLY=1 $OUT/compare …    # sign-outs while a space closes
```
