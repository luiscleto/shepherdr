# Parity: page shell, Home, actions, the look

All sources are under `web/src/` unless a longer path is given. "TUI" = Herdr TUI side, "Core" = Herdr Core side. Test files are named without `web/src/`.

## SHELL Page shell

### The document
| ID | What must stay the same | Source | Proof |
|---|---|---|---|
| SHELL-01 | `index.html`: `lang="en"`, `<title>Shepherdr</title>` that never changes at runtime, `charset UTF-8`, links to `/manifest.webmanifest`, `/icon.svg` (type `image/svg+xml`), `/apple-touch-icon.png`, `/app.css`, and module script `/app.js` | `index.html:1-19` | diff: fetch `/` from both binaries and compare |
| SHELL-02 | Viewport meta is exactly `width=device-width, initial-scale=1, viewport-fit=cover, interactive-widget=resizes-content` | `index.html:5` | phone: open the keyboard on Home's filter; the fixed bottom bar moves up with it |
| SHELL-03 | Body order: `main#app`, `div#access`, `div#notifications`, script, then two nodes added by script: a plain `div` (project and New ticket sheets) and `.created-notice`. CSS sibling rules depend on this order | `index.html:13-18`, `main.ts:235-252`, `style.css:1979,3891,3896` | page.test.ts "creating a ticket stays on the page, says so without taking the focus, and Open goes to it" |
| SHELL-04 | Manifest: name and short_name `Shepherdr`, description `Check on Herdr workspaces and terminals.`, `start_url` `/`, `scope` `/`, `display` `standalone`, `background_color` and `theme_color` `#f7f3f1`, icons 192 and 512 PNG with purpose `any maskable` | `manifest.webmanifest:1-24` | diff: fetch `/manifest.webmanifest`; phone: install to the home screen and open it |
| SHELL-05 | The page works from static files only: `/app.js` (one bundle), `/app.css`, two hashed `.woff2` files, icons, licence text, service worker. CSP is `script-src 'self'`, `style-src 'self' 'unsafe-inline'`: no inline script, inline element styles allowed | `../scripts/build.mjs:8-22`, `../../internal/server/server.go:586-591` | TestSecurityHeadersConfineBrowserContent; browser: no CSP errors in the console |
| SHELL-06 | Class of `#app` names the page: `home`, `access-screen`, `terminal-state-screen`, and others set by the other pages. `body.terminal-active` is on only while a Terminal route is shown and off on Home, Shared files and Tickets | `home-view.ts:589`, `main.ts:558,776,970,1044,1058`, `access.ts:130-148` | browser: read the classes on each page |

### Access state and page start
| ID | What must stay the same | Source | Proof |
|---|---|---|---|
| SHELL-07 | Page start: state is `checking` and shows heading `Connecting` with `Opening Shepherdr.` until `GET /api/devices` answers: 200 = protected and signed in, 401 = signed out, 404 = sign-in off, anything else or a network error = unavailable, which keeps the screen and tries again | `main.ts:186,721-728,808-836,1125-1126`, `access.ts:113-134` | browser: start with the server stopped, then start it |
| SHELL-08 | One probe at a time; an answer for a superseded probe (after sign-in, sign-out, rotation or an invitation) is ignored | `main.ts:379-393` | home-connection.test.ts "sign-out, revocation, reset, expiry, and invitation entry stop old Home ownership" |
| SHELL-09 | A hash with any `trust` key enters the trust screen, at load and on a later hash change. The hash is removed from the address at once with `replaceState` (path and query stay), no probe runs, the Home connection closes, project sheets close | `main.ts:184-191,892-905,1078-1082`, `access.ts:64-75` | browser: open an invitation link; the address shows no token |
| SHELL-10 | The token counts only if `trust` is the only key and the value matches `[A-Za-z0-9_-]{43}`; otherwise the trust screen shows only the unusable-invitation text | `access.ts:64-70,147-154` | browser: open `/#trust=x` |
| SHELL-11 | Entering protected or sign-in-off for the first time also starts Notifications setup; Devices in Settings is available only when protected | `main.ts:808-830` | notifications.test.ts "Devices is reached inside Settings only when sign-in is protected" |
| SHELL-12 | Signing out (or a 401) closes the Home socket, empties both Herdr states, tickets, groups, project and ticket sheets, the created notice and Settings, forgets text written on a ticket, removes `inert` from the page, sets the hash to empty and shows Sign in | `main.ts:863-890` | page.test.ts "signing out forgets what was written on a ticket and not sent", "Settings keeps the focus from the page under it, and signing out gives the page back" |
| SHELL-13 | Signing in goes back to `checking` with a fresh frame clock, then probes. Session rotation closes the socket and probes, without a sign-out screen, and a socket that closes during rotation starts no probe | `main.ts:352-360,838-861` | browser: revoke a device in Settings (asks for the passkey again) and stay on the page |

### Home connection
| ID | What must stay the same | Source | Proof |
|---|---|---|---|
| SHELL-14 | WebSocket at `/api/home?tickets=5` on the page's own host, `wss:` on https, else `ws:`. Opened only when sign-in is off, or protected with a successful probe | `main.ts:285-293`, `home-connection.ts:89-91` | home-connection.test.ts "protected unauthenticated and invitation states never create Home", "authenticated and sign-in-off Home both retry automatically when no viable attempt exists" |
| SHELL-15 | Frames are tried in this order: heartbeat (`type` `home.heartbeat`, `epoch` 32 lowercase hex, other fields tolerated), shared list (`type` `shared`), tickets list, then the Home frame. Anything else, or bad JSON, closes the socket | `main.ts:97-103,303-351` | browser: proxy the socket and inject `{}`; the page reconnects |
| SHELL-16 | Every valid frame of any of the four kinds counts as fresh evidence and resets the clock | `main.ts:310-347` | home-connection.test.ts "a valid frame immediately restores current evidence and keeps its socket" |
| SHELL-17 | Evidence age (monotonic clock): under 20 000 ms current, from 20 000 ms reconnecting, from 45 000 ms offline. Before any frame, the clock starts at page load | `home-connection.ts:1-2,93-98`, `main.ts:162` | home-connection.test.ts "genuine frame silence moves once to Reconnecting and then Offline" |
| SHELL-18 | Retry: with no socket, 1 200 ms (or less when the 20 s or 45 s mark comes first, minimum 1 ms); no back-off growth. An open or connecting socket gets 10 000 ms for its first valid frame before it is replaced | `home-connection.ts:3-4,100-152` | home-connection.test.ts "one check schedules retries and the two frame-age deadlines", "Offline keeps the existing restrained retry cadence", "an Offline attempt gets the full bounded window for a delayed first frame" |
| SHELL-19 | One owned socket at a time: replacing closes the old one, and events from a socket no longer owned do nothing | `home-connection.ts:14-71`, `main.ts:296-304,353` | home-connection.test.ts "an Offline due check connects once when no socket is owned" |
| SHELL-20 | When a socket closes while protected, the page probes access first and reconnects only after 200. With sign-in off it goes straight to the retry timer | `main.ts:352-360` | browser: revoke this browser elsewhere; Sign in appears |
| SHELL-21 | Coming back (`online`, `pageshow`, or `visibilitychange` to visible) redraws Home, then reconnects: a new socket at once if the page was hidden, offline or `pagehide`d before; otherwise the current attempt is kept for its first 10 s | `main.ts:1097-1123`, `home-connection.ts:73-85,158-168` | home-connection.test.ts "the first return event replaces a young pre-return attempt and clustered events preserve it", "visibility recovery preserves an active Terminal route, identity, and draft" |
| SHELL-22 | An unchanged Home frame (same raw text) draws nothing unless evidence was stale or the shown Herdr changes | `main.ts:337-347` | browser-state.test.ts "whole Home replacements retain rows, focus, scroll, and do nothing when unchanged" |
| SHELL-23 | The last complete Home stays on screen through stale, offline and reconnect; only the badge and what can be pressed change | `home-view.ts:603-699`, `main.ts:470-478` | browser-state.test.ts "transport changes keep the last complete Home and its stable badge slot" |
| SHELL-24 | The page tells the server which shared list is in view: `{"type":"shared.view","all":true}`, or `type, herdr, source, pane_id, terminal_id` (empty strings when unknown), or `{"type":"shared.leave"}`. Sent only on change, only when the socket is open, repeated after each reconnect, no `leave` as the first message, and `leave` when the tab is hidden | `main.ts:491-515,1116-1117` | browser: watch socket messages while opening Shared files and hiding the tab |

### Home frame, read strictly
| ID | What must stay the same | Source | Proof |
|---|---|---|---|
| SHELL-25 | Frame keys are exactly `core`, `epoch` (32 hex), `tui`. Each side: `can_open_terminals, connection, gap, has_home, herdr_version, home, last_known`, optional `detail`. `connection` is `reconnecting`, `live`, `not_running` or `incompatible`. An unknown, missing or wrongly typed field anywhere rejects the whole frame | `home-parser.ts:203-238` | home-parser.test.ts (all 9 tests); TestHomeMessageCarriesBothHerdrs |
| SHELL-26 | Home: `blocked_count, error_count, working_count, workspaces`; optional `actions` exactly `["create_space"]`; optional `app_window` exactly `"closed"`. Numbers are non-negative safe integers | `home-parser.ts:40-42,178-201` | home-parser.test.ts "parses the Herdr app window's New space and a space's own name, and nothing else", "parses a closed Herdr app window, and nothing else" |
| SHELL-27 | Workspace: `actions, id, label, number, tabs`; optional `agent_counts, checkout_path, group_agent_counts, manual_name, worktrees`; `checkout_path`, `group_agent_counts` and `worktrees` only on a top-level one. Tab: `current, id, label, number, terminals`, optional `manual_name`. Terminal: `actions, pane_id, terminal_id, title`, optional `agent, agent_key, manual_name`. Agent: `kind, name, status`, optional `pinned` that is only ever `true` | `home-parser.ts:44-176` | home-parser.test.ts "rejects missing, duplicate, unknown, misplaced, or extra additive Home fields", "parses a pinned agent with Pin and Unpin, and nothing else as a pin" |
| SHELL-28 | Workspace actions known: `create_worktree, close_workspace, close_group, delete_checkout, rename_space, rename_tab, new_tab`. Terminal actions known: `split_terminal, rename_terminal, close_terminal, pin_agent, unpin_agent`. An unknown or repeated action rejects the frame | `home-parser.ts:18-27,61-67,127-133` | home-parser.test.ts "strictly parses documented Home actions and top-level checkout paths", "parses Rename tab and a tab's own name" |
| SHELL-29 | Agent statuses, unchanged words: `working, blocked, error, idle, done, unknown` | `home-parser.ts:17`, `home-model.ts:3` | home-parser.test.ts "parses both Herdrs, with Herdr Core's error status and error counts" |

### Addresses, history, Back
| ID | What must stay the same | Source | Proof |
|---|---|---|---|
| SHELL-30 | Every page is a hash on `/`: Home is empty, `#terminal=…`, `#shared…`, `#tickets…`, `#ticket=N…`. Order of matching: Shared, Tickets, Terminal, else Home. An unknown hash shows Home | `main.ts:729-763` | browser: open `/#nonsense` |
| SHELL-31 | Terminal address: `terminal=<pane>[&terminal_id=<id>]&herdr=<tui or core>`, percent-encoded. No `herdr` means TUI; any other value shows Terminal unavailable. From a Home row there is no `terminal_id`; from New terminal, New tab, shared files, tickets and pushes there is | `terminal-route.ts:15-29`, `main.ts:947-967` | home-model.test.ts "terminal links name their Herdr; a link without one is from the Herdr TUI"; notifications.test.ts "exact notification route prefers valid current state over stale selection" |
| SHELL-32 | A Terminal address opens only the exact terminal: with `terminal_id`, wait until that Herdr is live, then match or say unavailable; without it, a pane whose terminal changed since it was picked is unavailable | `terminal-route.ts:33-51`, `main.ts:969-1004` | same test as SHELL-31; browser: close a terminal elsewhere, then open its old link |
| SHELL-33 | Waiting screen: `Connecting`, `Waiting for this terminal.`, a Settings button, `Home`. Unavailable: `Terminal unavailable`, `This terminal is no longer here.`, Settings, `Home`. The second line is left out when Shepherdr can't open that Herdr's terminals at all | `main.ts:977-982,1041-1067` | TestHomeMessageSaysWhichTerminalsCanOpen; browser: open `/#terminal=nope&herdr=core` |
| SHELL-34 | Each history entry holds `history.state` = `{from?: "<hash>", scroll?: <number>}`. A reload clears it to `null`, so a reloaded page counts as opened directly | `visits.ts:4-28` | page.test.ts "Back on a ticket or a list returns to the page the person came from, whatever they did there" |
| SHELL-35 | Going to a page writes the current scroll into the entry being left and `from` into the new one. Asking for the address already shown adds no entry | `visits.ts:31-38` | same test |
| SHELL-36 | The Tickets page's Back uses browser Back when it was opened from a page here, else replaces itself with its fallback. Two quick taps go back once | `visits.ts:15-21,42-54`, `main.ts:611-614` | same test (double tap part) |
| SHELL-37 | Home on Terminal, and Back on Shared files, open a new entry; they do not use browser Back | `main.ts:661-664,1069-1076` | browser: Home → terminal → Home → browser Back shows the terminal again |
| SHELL-38 | Back on Home from a page that isn't a terminal returns to the saved scroll, in the Herdr it was left on. From a terminal, Home shows that terminal's Herdr if it is present, without changing the remembered choice | `main.ts:742-754,1087-1094` | browser-state.test.ts "Home place restoration keeps a surviving row anchor without inventing focus"; browser: with both Herdrs, open a Core link while Home shows TUI, then Home |
| SHELL-39 | Any page change hides the created notice; open project and New ticket sheets may stay over the next page while saving | `main.ts:1083-1086` | page.test.ts "Edit project / New ticket stays over the next page while it is saved, keeps the focus, and says when it failed" |
| SHELL-40 | A page the browser caches for Back closes its terminal on `pagehide` (persisted) and opens it again on `pageshow` (persisted) | `main.ts:1110-1115`, `terminal-page.ts:77-80` | phone (Safari): terminal → other site → back |
| SHELL-41 | An unsent Terminal message and its files are kept in memory when Shared files or Tickets takes the page, per exact Herdr, pane and terminal, given back once, and dropped as soon as Home is drawn | `main.ts:150-154,551-559,768,1016-1017` | browser: type a message, open Shared files, go back to the terminal |

### Stored in the browser
| ID | What must stay the same | Source | Proof |
|---|---|---|---|
| SHELL-42 | `localStorage` `shepherdr.home.herdr`: `tui` or `core`, written only by the switch; other values count as none | `home-model.ts:150-167`, `main.ts:427-430` | home-model.test.ts "the remembered Herdr survives storage that is missing, throws, or holds other values" |
| SHELL-43 | `localStorage` `shepherdr.shared.sort`: `newest` (default), `oldest`, `largest`, `smallest`, `agent` | `shared-model.ts:118-146` | browser: set the key by hand and reload |
| SHELL-44 | `localStorage` `shepherdr.tickets.list`: `all`, anything else means `for_you` | `tickets-model.ts:615-632` | page.test.ts "Terminal's Assigned to this terminal is All tickets in the address, whatever this browser chose" |
| SHELL-45 | Keys owned by other pages but shared with old browsers, unchanged: `shepherdr.notifications.not-now` = `1`; `shepherdr.terminal.view` = `reader` or `terminal`; `shepherdr.terminal.screen-reader` = `on` or absent; `shepherdr.terminal.shortcuts` and `shepherdr.terminal.agent-shortcuts` = JSON | `notifications.ts:72`, `terminal/view-preference.ts:3`, `terminal/screen-reader.ts:5`, `terminal/keys.ts:58`, `terminal/agent-rows.ts:76` | browser: choices made with the old binary survive the switch to the new one |
| SHELL-46 | Storage that is missing, full or throws never breaks the page: the default is used and the choice lasts for the visit. No `sessionStorage`, cookies written by script, or IndexedDB | `home-model.ts:152-167`, `shared-model.ts:131-146` | browser: block site data, then use the switch |

### Settings, layout only
| ID | What must stay the same | Source | Proof |
|---|---|---|---|
| SHELL-47 | Settings is a dialog over the page (`role=dialog`, `aria-modal`, labelled by `h2` `Settings`) with a `Close` button. It opens from Home, Terminal and the two terminal state screens by an icon button named `Settings` | `notifications.ts:469-483`, `settings-action.ts:1-30` | notifications.test.ts "Home keeps its icon-only Settings action below the connection indicator" |
| SHELL-48 | Sections in this order: `Notifications`; `Tickets` (only once tickets exist); `Terminal` (only on a coarse pointer); `Devices` (only when protected); `For your agents`. All closed at each opening; `aria-expanded`, `aria-controls`; content exists only while open; sign `+` / `−` | `notifications.ts:484-571,604-620` | notifications.test.ts "every setting is in a folding section, closed at first and again after Settings closes", "only touch devices offer screen reader support in the full terminal, off by default and kept in this browser" |
| SHELL-49 | Closes by Close, a tap on the backdrop, or Escape (one press closes one thing); focus returns to what opened it; scroll inside is kept across redraws; taps within 600 ms after a section opens or closes press nothing | `notifications.ts:574-602,681-688` | notifications.test.ts "the rest of a double tap on a section of Settings presses nothing that moved under the finger"; page.test.ts "one Escape closes Settings, and then shows the ticket that couldn't be created behind it" |
| SHELL-50 | `For your agents` shows the agent note word for word (57 lines, joined with `\n`), focusable, with `Copy`; then `Copied.` or `Couldn't copy. Select the text and copy it.` as a status. The note equals what `shepherdr --skill` prints | `agent-note.ts:3-63`, `notifications.ts:645-679` | main_test.go (reads `agent-note.ts`, line 323); diff: `--skill` output of both binaries against the page |
| SHELL-51 | `Ask for a file` puts this in the composer, never sends it: ``Please share it with me in Shepherdr: run `shepherdr share <file>` (see `shepherdr share --help`).`` | `agent-note.ts:66`, `main.ts:655-660,1036` | browser: Shared files for one terminal → Ask for a file |

### Rules shared by sheets, taps and keys
| ID | What must stay the same | Source | Proof |
|---|---|---|---|
| SHELL-52 | While a sheet or Settings outside `#app` is open, `#app` has `inert`; it goes when the last one closes. Home's own sheets are inside `#app` and do not set it | `dom.ts:89-93` | page.test.ts "Settings keeps the focus from the page under it, and signing out gives the page back" |
| SHELL-53 | Double-tap window is 600 ms: after a sheet closes or something appears under the finger, the second half of the tap, and a key still held down, press nothing | `dom.ts:32-79` | page.test.ts "the second half of a double tap on a terminal on Home presses nothing on its page" |
| SHELL-54 | One Escape press closes one thing; a held key closes no more; not while a native `<dialog>` is open; not a sheet that came back within 600 ms | `dom.ts:111-116` | page.test.ts "one Escape closes a project sheet that came back, and not the ticket's sheet under it" |
| SHELL-55 | A sheet closed while its save was on the way comes back if the save fails, waits until no other sheet covers the page, and does not give focus back to the page when closed | `dom.ts:123-182` | page.test.ts "a project that couldn't be saved says so after a New ticket is created meanwhile" |
| SHELL-56 | Shared sheets: `role=dialog`, `aria-modal`, titled, a tap on the backdrop dismisses, focus returns to the opener without scrolling | `dom.ts:186-209` | browser: open Edit projects, tap outside |

### Created notice
| ID | What must stay the same | Source | Proof |
|---|---|---|---|
| SHELL-57 | After a ticket is created: `Ticket #N created`, `Open` (named `Open ticket #N`) and an icon button `Dismiss`. Its text is a `role=status` that exists before it is filled. It never takes focus | `created-notice.ts:26-62`, `ticket-send.ts:216-224` | created-notice.test.ts (both); page.test.ts "creating a ticket stays on the page…" |
| SHELL-58 | Goes after 10 000 ms; stays while focus is inside it or while sending is still going on; when it leaves it is invisible but still takes taps for 600 ms; no tap counts in the 600 ms after it appears or its text changes | `created-notice.ts:8-9,42-50,85-101` | created-notice.test.ts "the notice of a new ticket goes by itself, but not from under the keyboard or a late tap" |
| SHELL-59 | It then says once how telling the agent went and stays another 10 s; a dismissed notice does not come back for that. On Terminal it sits with that page's notices under the header instead | `created-notice.ts:66-76`, `main.ts:247` | created-notice.test.ts "the notice then says how telling the agent went…"; page.test.ts "on Terminal the notice of a new ticket is with the terminal's other notices, under the header and its menus" |

## HOMEUI Home screen

### Masthead, badge, switch
| ID | What must stay the same | Source | Proof |
|---|---|---|---|
| HOMEUI-01 | Masthead: `Shepherdr`; under it `Herdr TUI <version>` or `Herdr Core <version>`, as text, only while live with a version, in a slot that keeps its height when empty | `home-view.ts:363-373,598`, `style.css:274-286` | browser-state.test.ts "Home renders the live Herdr version as text in a geometry-reserving slot" |
| HOMEUI-02 | `Sign-in is off.` under the masthead whenever sign-in is off, else hidden | `home-view.ts:367,592` | browser: run without sign-in |
| HOMEUI-03 | The `h1` is `Home` and hidden in the full list; `Blocked`, `Error`, `Pinned` are visible in those views | `home-view.ts:590-591` | browser-state.test.ts "Blocked returns manually or automatically to the saved all-Home place" |
| HOMEUI-04 | Badge words, first match wins: `Herdr is not running` (not_running), `Cannot use this Herdr` (incompatible), `Offline` (45 s), `Reconnecting` (20 s, or that Herdr is reconnecting), `Live`. The server's `detail` is never shown | `home-view.ts:833-852` | browser-state.test.ts "Home shows one real initial or unavailable state with the transport-owned badge" |
| HOMEUI-05 | The badge is in a `role=status` block of fixed place; the dot is `aria-hidden` and has only three looks: live, reconnecting, offline (the first three words above are offline) | `home-view.ts:374-386,849-852` | same test |
| HOMEUI-06 | Buttons under the badge, in order: Tickets, Shared files, Settings. Tickets exists only once a tickets list has arrived | `home-view.ts:381-389,555-560` | browser-state.test.ts "Home's Tickets button carries the for-you count, and the bottom bar stays for agents" |
| HOMEUI-07 | Count bubble: hidden at 0, `99+` above 99. Accessible names `Tickets` / `Tickets, 3 for you`, `Shared files` / `Shared files, 3 new` (real number, not 99+); tooltips `Tickets`, `Shared files` | `count-action.ts:19-34`, `shared-view.ts:34-38`, `tickets-view.ts:64-68` | same test |
| HOMEUI-08 | Tickets count = tickets in state for_you plus unfinished tickets assigned to the person. Shared count = files nobody has listed | `main.ts:531,589`, `tickets-model.ts:592-596` | same test |
| HOMEUI-09 | Switch `Herdr TUI` \| `Herdr Core`: a group named `Herdr`, two buttons with `aria-pressed`, shown only while both are present. Present = has had a Home, or answers but can't be used | `home-view.ts:391-401,599-603`, `home-model.ts:125-138` | browser-state.test.ts "the Herdr switch shows only when asked, with fixed labels and the shown Herdr pressed" |
| HOMEUI-10 | Which Herdr shows first: wait until both had a first attempt, then the remembered one if present, else Core if present, else TUI. It changes by itself only if the shown one is no longer present | `home-model.ts:143-148`, `main.ts:407-413` | home-model.test.ts "Home waits for both Herdrs, then shows the remembered, the only, or Herdr Core" |
| HOMEUI-11 | Switching goes to the full list at the top, clears the filter, and forgets what was open, menus, picker and rows of the other side | `main.ts:417-439`, `home-view.ts:788-813` | browser-state.test.ts "showing the other Herdr rebuilds rows that share ids and clears the filter" |

### Loading and empty states
| ID | What must stay the same | Source | Proof |
|---|---|---|---|
| HOMEUI-12 | No Home yet: `Loading terminals` while that Herdr is reconnecting and the page isn't offline, else `Home unavailable`. No tools row and no bottom bar then | `home-view.ts:618-625` | browser-state.test.ts "Home shows one real initial or unavailable state…" |
| HOMEUI-13 | Live with no terminals and no workspaces: `No terminals` / `Herdr is running, but nothing is open.`, below the tools row | `home-view.ts:407-411,627-628,658-660` | browser-state.test.ts "zero-terminal workspaces render once without the global empty state" |
| HOMEUI-14 | A workspace with no terminals shows as its title only, with its menu if it has one | `home-view.ts:1241-1257` | same test |

### Tools row and filter
| ID | What must stay the same | Source | Proof |
|---|---|---|---|
| HOMEUI-15 | A section named `Home controls`: filter, `Expand all` / `Collapse all`, `New space`. Only in the full list | `home-view.ts:434-450,651-658` | browser-state.test.ts "worktree sets keep the parent Open separate from the worktree disclosure" |
| HOMEUI-16 | Filter is `type=search`; placeholder and accessible name `Filter workspaces and terminals` (TUI) or `Filter spaces and terminals` (Core) | `home-view.ts:436-444,594-597` | browser-state.test.ts "With the Herdr app, Home says space, offers N error and Error, and has no space actions" |
| HOMEUI-17 | It matches a part of the text, ignoring case and spaces around it, in: a workspace's label (keeps the whole workspace), tab names only where tab headings show, terminal titles, agent names. A worktree match keeps its group | `home-view.ts:2789-2816` | home-actions.test.ts "Home filters by a tab name only when its heading is displayed" |
| HOMEUI-18 | While filtering, all groups are open and Expand all is hidden; what was open before is unchanged afterwards. Counts in the bottom bar don't change. The text stays when leaving and coming back in the same visit | `home-view.ts:607-608,644-665` | browser-state.test.ts "Home filters visible names locally without changing group expansion or global attention" |
| HOMEUI-19 | Nothing matches: `No matches` / `Try another filter.` | `home-view.ts:452-456,665` | same test |
| HOMEUI-20 | `Expand all` while any group is closed, else `Collapse all`; hidden when there are no groups | `home-view.ts:423-431,651,661-664` | browser-state.test.ts "Herdr Core tab lists open and close by choice, Expand all, the filter and Blocked" |
| HOMEUI-21 | A group is open at first when it has a working or blocked agent (not error), decided once when first seen; later choices win for the visit; nothing is stored | `home-view.ts:644-650` | same test |
| HOMEUI-22 | `New space`: in TUI whenever actions are available; in Core only when Home offers `create_space` | `home-view.ts:652-657` | home-actions.test.ts "Herdr Core shows New space only while the app window offers it, with both Herdrs' folders" |

### Rows and groups
| ID | What must stay the same | Source | Proof |
|---|---|---|---|
| HOMEUI-23 | One row per workspace, in Herdr's order; every terminal is reachable exactly once. One terminal: the row is that terminal and opens it. Several: a row with the workspace name, agent counts and a count bubble that opens the picker | `home-view.ts:1228-1290` | home-model.test.ts "models every canonical terminal independently of agent decoration"; home-actions.test.ts "multi-terminal Home keeps one row and opens the complete terminal picker" |
| HOMEUI-24 | Terminal row: title; second line = workspace label, then agent name, joined with ` · `, each left out when empty or the same as what is already shown; then the status word. No agent = no status | `home-view.ts:1981-2010` | browser-state.test.ts "an agent with an empty name adds no empty part to its row or accessible name" |
| HOMEUI-25 | Row name for screen readers: `Open <title>, <workspace or space> <label>[, tab <tab>][, <agent>][, <status>][, pinned]`. IDs never appear | `home-model.ts:270-281` | home-model.test.ts "accessible output keeps the displayed title, place, agent, and exact status but no ids" |
| HOMEUI-26 | Picker row name: `Choose a terminal in <label>, N terminals[, <counts>]`; for a split tab `Choose a terminal in <tab>, space <label>, N terminals[, …]` | `home-view.ts:1313-1320,1137-1144` | browser-state.test.ts "Herdr Core lists a space's several tabs under the space; one tab keeps its row" |
| HOMEUI-27 | Counts show nonzero only, as `N status`, in this order: working, blocked, error, idle, done, unknown | `home-view.ts:60,1185-1212` | browser-state.test.ts "worktree sets keep the parent Open separate…" |
| HOMEUI-28 | A workspace with worktrees is a group: a separate arrow button (`Expand` / `Collapse <label> worktrees`, `aria-expanded`, `aria-controls`, marks `›` and `⌄`), the parent beside it, worktrees inside. A parent with one terminal opens from its own row, whose name ends `, workspace totals: <counts>` | `home-view.ts:879-941,1151-1179` | same test; home-actions.test.ts "collapsed groups with zero or multiple parent terminals keep their group actions available" |
| HOMEUI-29 | Core only: a space with two or more tabs that hold terminals is a header, `Expand` / `Collapse <label> tabs[, <counts>]`, over one row per tab in the app's order; empty tabs are left out. TUI keeps one row with a picker | `home-model.ts:223-240`, `home-view.ts:954-992` | browser-state.test.ts "Herdr Core lists a space's several tabs…", "Herdr Core follows renamed and reordered tabs while a space is open", "The Herdr TUI keeps one row with a picker for a workspace with several tabs" |
| HOMEUI-30 | Tab row: the tab's name; second line = terminal title and agent name when different; status. Name `Open <tab>, space <label>[, <title>][, <agent>][, <status>][, pinned]`. A split tab opens the picker for that tab only | `home-view.ts:1076-1149,1965-1980`, `home-model.ts:284-296` | same tests |
| HOMEUI-31 | A pinned agent's row ends with a small pin (`role=img`, name and tooltip `Pinned`); Core only | `home-view.ts:2012-2037` | browser-state.test.ts "Herdr Core marks pinned agents, counts them, and Pinned lists only them under plain space headings" |
| HOMEUI-32 | Whenever that Herdr isn't live and current, rows are plain text (not buttons), greyed, without the terminal glyph, menus or New space; they come back on the next live frame | `main.ts:399-403`, `home-view.ts:614,1310-1312,1932-1964` | browser-state.test.ts "transport changes keep the last complete Home…" |
| HOMEUI-33 | All names, titles, versions and paths are inserted as text, never as HTML | `home-view.ts:246-260` | home-actions.test.ts "delete confirmation and dirty refusal keep hostile path and detail inert"; browser-state.test.ts (`<img src=x>` cases) |

### Bottom bar and the Blocked, Error and Pinned views
| ID | What must stay the same | Source | Proof |
|---|---|---|---|
| HOMEUI-34 | A bar fixed at the bottom named `Current attention`: always `N working`; then `N blocked` when nonzero, `N error` (Core, nonzero), `N pinned` (Core, nonzero). With two or more buttons it may wrap | `home-view.ts:413-421,731-754` | browser-state.test.ts "The Herdr TUI keeps workspace words and never shows an error count"; phone at 320 px with all three |
| HOMEUI-35 | Each button opens its view scrolled to the top, without moving focus to a row; there the bar has `N working` and `Show all terminals` | `main.ts:915-928` | browser-state.test.ts "Blocked returns manually or automatically to the saved all-Home place" |
| HOMEUI-36 | Show all terminals restores the scroll and what was open (not focus, see the odd list). The same happens by itself when the view's count drops to 0 | `main.ts:766-775,930-945`, `home-model.ts:181-194` | same test; home-model.test.ts "losing the last blocked agent returns the saved all-Home place" |
| HOMEUI-37 | Blocked and Error: only workspaces with a match, worktrees as separate entries, no menus, no tools. A workspace with several terminals keeps its picker row, and the picker lists all its terminals. A Core space with several tabs is a plain heading with its matching tabs | `home-view.ts:635-642,977-981` | browser-state.test.ts "Blocked keeps a matching multi-terminal workspace row and its complete picker" |
| HOMEUI-38 | Pinned: each space as a plain heading with one row per pinned agent, in Home's order; every row opens its terminal; no menus | `home-view.ts:996-1026` | browser-state.test.ts "Herdr Core marks pinned agents…" |

### Menus
| ID | What must stay the same | Source | Proof |
|---|---|---|---|
| HOMEUI-39 | A `⋮` button right after the row in tab order, named `Actions for <name>`, `aria-haspopup="menu"`, `aria-expanded`; absent when there is nothing to offer, when not live, and while an action runs. One menu open at a time | `home-view.ts:1649-1734` | home-actions.test.ts "workspace menu is immediately after Open and keyboard reaches fresh close confirmation" |
| HOMEUI-40 | Opening focuses the first item. Arrow Up and Down wrap, Home and End jump, Escape closes and returns focus to `⋮`. A tap elsewhere closes it without moving focus | `home-view.ts:546-550,1784-1820,1899-1918` | same test |
| HOMEUI-41 | Item order for a terminal: Pin or Unpin, New terminal, Rename terminal, Close terminal, Rename tab (tab rows), then New ticket (only with an agent) and `Assigned to this agent` / `Assigned to this terminal` | `home-view.ts:1735-1774`, `assigned-filter.ts:93-97` | home-actions.test.ts "terminal menu uses exact action order and split opens only the returned terminal", "each terminal's menu offers the tickets assigned to that exact terminal, as Terminal does" |
| HOMEUI-42 | Item order for a workspace or space: New tab, Rename space, New worktree, New ticket, New project, [Assigned to this …], `Tickets for this <word>`, `Tickets in <project>` for each, then Close workspace / Close space, Close workspace (group), Delete checkout. On a one-terminal row the terminal's items come first in the same menu | `home-view.ts:1604-1621,1770`, `projects-model.ts:126-132` | home-actions.test.ts "one-terminal rows keep terminal and workspace actions in one compact menu", "a space's menu offers New project and its tickets before Close space", "a Herdr TUI workspace's items say workspace, also on a row that stands for it" |
| HOMEUI-43 | Ticket items appear only for spaces the tickets list knows, never for Other terminals; New project and the ticket filters are left out while projects can't be read. A project's name is isolated text (`bdi`) after Shepherdr's own words | `home-view.ts:1571-1629`, `projects-view.ts:9-11` | home-actions.test.ts "an agent's menu offers New ticket for that agent, and other terminals' don't" |
| HOMEUI-44 | `Assigned to …` opens Tickets on All tickets for that exact Herdr, pane, terminal and agent kind | `assigned-filter.ts:93-97`, `main.ts:263-265` | page.test.ts "Terminal's Assigned to this terminal is All tickets in the address…" |
| HOMEUI-45 | A split tab's row has a menu with only `Rename tab`; it does not reopen by itself when the item comes back | `home-view.ts:1094-1118` | home-actions.test.ts "Herdr Core doesn't reopen a split tab's menu by itself when Rename tab comes back" |

### Terminal picker
| ID | What must stay the same | Source | Proof |
|---|---|---|---|
| HOMEUI-46 | A dialog titled with the workspace label, `N terminals` under it, a `×` button named `Close terminal picker`, focused on opening. It lists every terminal, with tab headings (and `current`) when there are several tabs; each row has its open action and `⋮` | `home-view.ts:458-489,1371-1444,1547-1569` | home-actions.test.ts "multi-terminal Home keeps one row and opens the complete terminal picker" |
| HOMEUI-47 | Closes by `×`, a tap on the backdrop or Escape, but not while an action runs. Page scroll and focus return to the row; if that row changed, to the row that now stands for the space or tab, else the filter | `home-view.ts:1446-1505` | browser-state.test.ts "Herdr Core returns a picker's focus to the space's row after the space gains or loses tabs" |
| HOMEUI-48 | Tab and Shift+Tab stay inside. It updates live and closes by itself when one terminal is left | `home-view.ts:1398-1412,1480-1527` | home-actions.test.ts "successful terminal closes keep picker focus contained and restore the remaining row" |
| HOMEUI-49 | It stays open when a terminal is opened from it: back on Home it is there with focus on `×`, and Escape closes it | `home-view.ts:725-728` | home-actions.test.ts "Escape closes a picker that is still open when the person comes back to Home" |
| HOMEUI-50 | On `(max-width: 520px), (max-height: 520px) and (pointer: coarse)` a `⋮` inside the picker opens a second bottom sheet `Actions for <title>` (`aria-haspopup="dialog"`, `×` named `Close terminal actions`), keeps the picker's scroll, and ignores the rest of a double tap | `home-view.ts:192,491-536,1822-1889` | home-actions.test.ts "phone picker terminal actions use a contained sheet and preserve picker place", "the rest of a double tap on a terminal's menu button in the phone's picker presses nothing in the sheet it opens" |

### Keeping place
| ID | What must stay the same | Source | Proof |
|---|---|---|---|
| HOMEUI-51 | A new Home never moves the scroll, loses focus, or rebuilds rows that are still there | `home-view.ts:274-280,587-588,706-729` | browser-state.test.ts "whole Home replacements retain rows, focus, scroll, and do nothing when unchanged" |
| HOMEUI-52 | Back from a terminal, its row is at the same height on screen as when it was tapped, even if the list changed above it; focus returns to it only if it had focus | `main.ts:947-957`, `home-view.ts:710-721` | browser-state.test.ts "Home place restoration keeps a surviving row anchor without inventing focus" |
| HOMEUI-53 | Core: when a space's row changes form (tabs or panes added or gone), focus goes to the row that now stands for the same terminal, tab or space | `home-view.ts:577-580,756-784,1460-1478` | browser-state.test.ts "Herdr Core keeps focus on a tab's row when the tab gains or loses a pane", "Herdr Core keeps focus with a space whose row changes form as it gains or loses tabs" |
| HOMEUI-54 | Workspace and tab IDs are opaque: any characters, repeated across workspaces or Herdrs, never mix up rows | `home-model.ts:242-245` | browser-state.test.ts "opaque workspace and tab ids cannot collide during reconciliation" |
| HOMEUI-55 | Every focus move uses `preventScroll` | `home-view.ts:718-727,1457,1793` | browser: close the picker far down the list; the page doesn't jump |

## ACT Workspace, tab and terminal actions

### The sheet
| ID | What must stay the same | Source | Proof |
|---|---|---|---|
| ACT-01 | One sheet for all actions: `role=dialog`, `aria-modal`, labelled by its title. On a phone at the bottom, full width. A tap on the backdrop does not close it | `home-view.ts:538-545,2734-2748`, `style.css:1008-1032,1848-1868` | home-actions.test.ts "workspace menu is immediately after Open…"; phone: tap beside the sheet |
| ACT-02 | Escape and `Cancel` close it; Tab stays inside; first focus is the first field, or the main button on a confirmation, or `Done` on a result. Focus then returns to the `⋮` that opened it, or the picker's `×` | `home-view.ts:2750-2783` | home-actions.test.ts "successful terminal closes keep picker focus contained and restore the remaining row" |
| ACT-03 | While Herdr works: the action's own heading and `Wait for Herdr to finish.` as a status, no buttons, Escape does nothing, every menu and New space is gone, no second action can start | `home-view.ts:614,2718-2722,2750-2751` | home-actions.test.ts "close terminal prepares fresh exact facts and names interruption and tab impact" |
| ACT-04 | Results are a title, a sentence, an optional raw `detail` in a scrolling `pre` as text, and `Done` | `home-view.ts:2724-2732` | home-actions.test.ts "server refusal detail is displayed as inert text" |
| ACT-05 | An action that finishes after the person left Home doesn't draw over the page they are on; its result is there when they come back | `home-view.ts:2785-2787` | home-actions.test.ts "a pending Home action cannot repaint the shared root after Terminal navigation" |

### Requests and answers
| ID | What must stay the same | Source | Proof |
|---|---|---|---|
| ACT-06 | `POST /api/workspace-actions/prepare` and `/api/workspace-actions`; `POST /api/terminal-actions/prepare` and `/api/terminal-actions`. JSON, same-origin mode and credentials, `cache: no-store`, always with `herdr` | `workspace-actions.ts:295-325`, `terminal-actions.ts:236-259` | workspace-actions.test.ts "uses exact same-origin JSON requests and returns prepared facts unchanged"; terminal-actions.test.ts "posts exact same-origin terminal requests once and preserves returned identity" |
| ACT-07 | Answers are accepted only with an `application/json` content type, exactly the documented keys, and the matching status: prepared and succeeded 200; unknown 502 or 504; refused `invalid_request` 400, `not_found` 404, `not_applicable` / `busy` / `stale` 409, `checkout_has_changes` / `herdr_refused` / `folder_missing` 422, `herdr_unavailable` / `app_closed` 503 | `workspace-actions.ts:230-279,326-336`, `terminal-actions.ts:175-220,260-270` | workspace-actions.test.ts "rejects mismatched identities and status/outcome combinations"; terminal-actions.test.ts "rejects mismatched HTTP outcomes without retrying" |
| ACT-08 | A run that gets no usable answer is `unknown`, never a failure or a success, and is never sent again by itself. A failed check changes nothing and says so (ACT-13) | `workspace-actions.ts:304-315`, `home-view.ts:2434-2436,2625-2628` | workspace-actions.test.ts "omits blank optional creation fields and never retries an unconfirmed run" |
| ACT-09 | Confirming sends back the facts exactly as the check returned them, so Herdr can refuse as `stale`. The check's answer must be for the same action and workspace | `workspace-actions.ts:295-302`, `home-view.ts:2405-2408,2565-2573` | workspace-actions.test.ts "posts complete prepared facts as stale-state checks without adding authority fields" |
| ACT-10 | Prepared facts are checked: `scope_workspace_ids` not empty, unique, sorted; interruption counts (`working, blocked, error, unknown`) not above `agent_total`; `checkout_path` only and always for Delete checkout; a terminal close can't both close its tab and its workspace; `closes_workers` is at least 1 | `workspace-actions.ts:189-228`, `terminal-actions.ts:114-173` | workspace-actions.test.ts "parses only exact documented action outcomes and prepared facts"; terminal-actions.test.ts "parses exact terminal action outcomes and rejects ambiguous facts" |

### Words for outcomes
| ID | What must stay the same | Source | Proof |
|---|---|---|---|
| ACT-11 | Refusals: title `Action not completed` and the 9 messages of `home-view.ts:2704-2714` word for word, with `workspace` / `space` by Herdr. `checkout_has_changes` has its own title `Checkout not deleted` and text | `home-view.ts:2690-2716` | home-actions.test.ts "Herdr Core refusals and checks say space" |
| ACT-12 | Special `not found`: `This terminal is no longer here.` (Core terminal actions), `This tab is no longer here.` (Rename tab), `This agent is no longer here.` (Pin). In TUI a gone terminal says `This workspace is no longer here.` | `home-view.ts:2261,2374,2439-2448,2633` | home-actions.test.ts "a confirmed Close terminal whose target is gone names what the person confirmed", "opening Close terminal on a terminal that is gone names the terminal on Herdr Core only" |
| ACT-13 | Failed check: `Could not check this terminal` / `workspace` / `space`, with `Home has not changed. Check the connection, then open the action again.` | `home-view.ts:2369-2372,2520-2526` | same tests |
| ACT-14 | App window closed: `The Herdr app window is closed. Open it on the computer, then try again.`; for New space, New terminal and New tab instead `The Herdr app window is closed. Open the action again to start it in Herdr Core.` | `home-view.ts:61-63,2694,2712` | home-actions.test.ts "Herdr Core says when the app window is closed, a folder is missing, and a split's terminal is gone" |
| ACT-15 | Working headings (8 for workspaces, 5 for terminals), success texts (7 plus New space in Core plus 4 for terminals) and unknown texts (5 plus 4 for terminals, 1 for New tab, 2 for Pin), word for word | `home-view.ts:2263,2422-2483,2636-2688` | diff: compare the string tables; home-actions.test.ts (closing, renaming, creating tests) |
| ACT-16 | Success never claims more than Herdr confirmed: created and closed workspaces say `Home will update when …`; nothing is added to or taken from Home before the next frame | `home-view.ts:2666-2677` | real Herdr: create a worktree and watch Home |

### Workspaces, spaces and tabs
| ID | What must stay the same | Source | Proof |
|---|---|---|---|
| ACT-17 | New space: `Working directory` starts with `~`, required, no autocomplete or spellcheck; `Label (optional)`, left out of the request when blank, otherwise sent exactly as typed; button `Create space` | `home-view.ts:2039-2107` | home-actions.test.ts "New space filters deduplicated top-level paths and submits exact free-form input" |
| ACT-18 | Folder suggestions under the field: repository folders of the TUI, then Core, each once, only from a live Herdr; narrowed by what is typed (part of the path, ignoring case; `~` shows all); a tap fills the field and returns to it | `home-view.ts:2062-2081`, `home-model.ts:103-109` | same test; home-model.test.ts "New space suggests each live Herdr's repository folders once, the Herdr TUI's first" |
| ACT-19 | New worktree: title `New worktree for <label>`, `This adds a workspace in a new folder.`, `Branch (optional)` with `Branch is optional. Leave it blank to let Herdr choose.`; a blank branch is left out, any other is sent exactly | `home-view.ts:2109-2140` | home-actions.test.ts "New worktree omits a blank branch and preserves an entered branch exactly" |
| ACT-20 | Close: title `Close <label>?`, text built from scope and nonzero agents (`home-view.ts:2578-2593` word for word), singular and plural for workspaces and agents; button `Close workspace` or `Close space` | `home-view.ts:2534-2548,2578-2602` | home-actions.test.ts "close confirmation describes only current nonzero scope and agent facts", "Herdr Core closes a space in space words and sends the request to core" |
| ACT-21 | Warning `Agents may be interrupted: 1 working, 2 blocked.` with nonzero working, blocked, error, unknown, in that order; none when all are zero | `home-view.ts:2604-2616` | same tests |
| ACT-22 | Delete checkout: title `Delete checkout for <label>?`, the freshly checked path after `Checkout: ` as text, the warning, `The Git branch remains.`; never forced; a changed folder is refused | `home-view.ts:2549-2561,2595-2598` | home-actions.test.ts "delete confirmation states the agent total only when nonzero", "delete confirmation and dirty refusal keep hostile path and detail inert" |
| ACT-23 | Rename space and Rename tab: title `Rename <label>` cut to two lines; the field starts with the name a person gave, else empty; `Leave the name blank to use the automatic name.`; the text is sent exactly, blank included | `home-view.ts:2142-2184` | home-actions.test.ts "Herdr Core renames a space from its menu, starting from its own name", "Herdr Core renames a tab from its row's menu, starting from the name it was given" |
| ACT-24 | New tab (Core): `This adds a tab at the end of <label> and opens it.`; on success its terminal opens at once, without a success message; an answer without a terminal is `Result unknown` | `home-view.ts:2188-2206,2635-2642` | home-actions.test.ts "Herdr Core offers New tab in each space's top-level menu and opens the new tab's terminal" |

### Terminals
| ID | What must stay the same | Source | Proof |
|---|---|---|---|
| ACT-25 | New terminal: title `Split terminal`, `This splits <title> and opens the new terminal.`, `Beside` (sends `right`), `Below` (sends `down`), `Cancel`; then opens exactly the returned terminal | `home-view.ts:2276-2305,2463-2471` | home-actions.test.ts "terminal menu uses exact action order and split opens only the returned terminal", "Herdr Core splits only a terminal with a pane and opens the new terminal on core" |
| ACT-26 | Rename terminal: field starts with the manual name or empty, sent exactly, blank clears it. TUI only, as Home offers it | `home-view.ts:2332-2354` | home-actions.test.ts "rename sends the manual pane name exactly and blank remains available to clear it" |
| ACT-27 | Close terminal: a fresh check first, then `Close <title>?` with `Closing this terminal stops what is running there.`, the agent and its status, whether the tab closes, and how many terminals it started close too | `home-view.ts:2356-2416` | home-actions.test.ts "close terminal prepares fresh exact facts and names interruption and tab impact", "Herdr Core Close terminal counts the terminals it started and Other terminals has no group menu" |
| ACT-28 | Closing the last terminal becomes the Close workspace / Close space confirmation, words, scope and warnings included | `home-view.ts:2382-2392,2401-2415` | home-actions.test.ts "Herdr Core Close terminal on a space's last terminal confirms Close space"; TestCloseIntentAcrossHomeAndFinalTerminal |
| ACT-29 | Pin and Unpin run at once with no sheet and no success message; the pin and the other menu item appear with the next Home. One at a time; a failure shows a result | `home-view.ts:2230-2265` | browser-state.test.ts "Pin and Unpin run at once from an agent's menu, and the Herdr TUI shows no pins" |
| ACT-30 | While the Herdr app window is closed (Core): New space, New terminal and New tab send `best_effort: true`, show their warning (`home-view.ts:2045-2050,2193-2198,2314-2319`, 3 texts word for word); New space has no label field; New terminal has one button and no direction | `home-view.ts:2042,2096-2097,2191-2205,2307-2330` | home-actions.test.ts "Herdr Core starts New space in Herdr Core while the app window is closed, with a warning and no label", "…New terminal…", "…New tab…" |
| ACT-31 | Home shows only the actions Herdr's frame lists; with an old Herdr that lists none there are no menus from actions and rows still open | `home-view.ts:1583-1591` | home-actions.test.ts "literal Herdr 0.8.1 remains openable while Home infers no management actions", "Herdr Core offers no Rename tab while the app window is closed" |

## LOOK The visual contract

Counts are occurrences in `style.css` + `terminal-reader.css` + `terminal-keys.css`. "Variable" = already a CSS custom property on `:root` (its one definition is not counted). 46 distinct literal spellings, 36 distinct base colours: 12 variables and 24 bare literals.

### Colours that are already variables
| ID | What must stay the same | Source | Proof |
|---|---|---|---|
| LOOK-01 | `--paper` `#f7f3f1`, 11 uses: page background, Terminal screen, viewer, field backgrounds (access, action sheet, key character), base of the agent row's 4 mixes, minor trail dot | `style.css:6,19,181,1117,1372,1758-1778,2287,3665`, `terminal-keys.css:58` | browser: computed colours of both binaries, page by page |
| LOOK-02 | `--paper-raised` `#fcfaf8`, 64 uses: 50 backgrounds (cards, sheets, headers, bars, menus), 12 as text on dark buttons, the settings icon's circle fill, the More dot's border | `style.css:7` | same |
| LOOK-03 | `--paper-recessed` `#eee9e5`, 42 uses, all backgrounds: filter, switch track, quiet buttons, hover and selected rows, code | `style.css:8` | same |
| LOOK-04 | `--ink` `#211f1d`, 81 uses: 39 text, 14 dark fills (main buttons, pressed switch, tags), 13 border colours, 5 left rules, 5 selection shadows, 4 ticks and underlines, 1 `accent-color` | `style.css:9` | same |
| LOOK-05 | `--ink-muted` `#6f6863`, 57 uses: secondary text (56), minor trail dot border (1) | `style.css:10` | same |
| LOOK-06 | `--line` `#d8d0cb`, 58 uses: light borders and dividers, suggestion grid gaps, key swatch outline | `style.css:11` | same |
| LOOK-07 | `--line-strong` `#9b918a`, 61 uses: strong borders of sheets, headers, fields, quiet buttons | `style.css:12` | same |
| LOOK-08 | `--accent` `#6e5b44`, 18 uses: icon and close-button text, links, row hover, filter and field focus (border plus a 24% mix with transparent as outline), checkboxes, Reader notices | `style.css:13,133,392,462-463,960,1123-1124,1199,1596,1612,1660,1798,1815,1821,3016`, `terminal-reader.css:239,269,286` | same |
| LOOK-09 | `--working` `#0b9f78`, 3 uses: working status and count, live dot | `style.css:14,407,678,1296` | same |
| LOOK-10 | `--blocked` `#b94a35`, 6 uses: blocked and error status and count, offline dot, warning rule, PDF glyph text, refused move | `style.css:15,415,683,1148,1292,2346,4064` | same |
| LOOK-11 | `--idle` `#e59100` (2) and `--done` `#168666` (2): status and count text | `style.css:16-17,687,691,1300,1304` | same |
| LOOK-12 | `--agent` is a second kind of variable: default `#4b4743` on the agent row, replaced inline by the agent's accent; mixed into `--paper` at 22% (background), 32%, 40% and 50% (rules); also the key swatch | `style.css:1756-1779`, `terminal-keys.css:70`, `terminal-page.ts:691-692` | terminal-agent-row.test.ts; browser: compare the row for Claude Code and Codex |

### Colours written as literals
| ID | What must stay the same | Source | Proof |
|---|---|---|---|
| LOOK-13 | `#35352f` ×1: border of every plain button (the default) | `style.css:50` | browser: computed style of `Cancel` in an action sheet |
| LOOK-14 | `#b85c32` ×3: keyboard focus ring, 3 px (buttons, links; inset on the file remove button) | `style.css:66,3026`, `terminal-reader.css:244` | browser: Tab through Home |
| LOOK-15 | `#817871` ×3: filter icon (ring, handle) and placeholder | `style.css:471,481,499` | browser: computed style |
| LOOK-16 | `#e7e1dd` ×2: inner row dividers, top of an open group; `#e0d9d4` ×1: a group's guide line | `style.css:635,699,786` | same |
| LOOK-17 | `#716b67` ×2: `unknown` status and count | `style.css:695,1308` | same |
| LOOK-18 | `#625a55` ×2: terminal glyph border and text | `style.css:1247,1249` | same |
| LOOK-19 | `#514b47` ×1 badge word; `#5d5651` ×1 group arrow; `#656158` ×1 row that isn't live; `#57504b` ×1 small word under an agent key | `style.css:372,574,1263,1782` | same |
| LOOK-20 | `#d0a32f` ×1: reconnecting dot; `rgba(41, 41, 37, 0.35)` ×1: border of the three dots | `style.css:402,411` | same |
| LOOK-21 | Light fills ×1 each: `#ebe6e3` Expand all, `#f0ece9` count chips, `#f7f2ef` group arrow hover, `#f5e7e3` warning box | `style.css:528,566,663,1150` | same |
| LOOK-22 | `rgba(252, 250, 248, 0.97)` ×1: bottom bar (is `--paper-raised` at 97%) | `style.css:1334` | same |
| LOOK-23 | Dimming: `rgba(33, 31, 29, 0.38)` ×3 (picker, action sheet, viewer), `rgba(33, 31, 29, 0.32)` ×1 (Settings), `#0008` ×2 (keys and link sheets) | `style.css:905,1015,1507,2278`, `terminal-keys.css:21,90` | same |
| LOOK-24 | Shadows on ink `33,31,29`: 0.24 ×3 `0 12px 30px` (picker, action sheet, wide viewer), 0.2 ×1 `0 8px 26px` (Settings), 0.16 ×2 (`0 5px 18px` invitation, `0 6px 18px` viewed picture) | `style.css:920,1026,1455,1523,2321,2611` | same |
| LOOK-25 | Shadows on `36,31,28`: 0.08 ×1 `0 4px 14px` (access panel), 0.18 ×3 `0 8px 22px` (menus, notice, header strip), and the same colour as `#241f1c2e` ×3 (`0 4px 10px` banners ×2, `0 8px 22px` file menu) | `style.css:150,852,3830,3937,4179`, `terminal-reader.css:79,161` | same |
| LOOK-26 | Shadows: `rgba(50, 40, 34, 0.055)` ×2 `0 2px 5px` (workspace cards, groups); `#0003` ×2 `0 -6px 24px` (keys and link sheets) | `style.css:508,550`, `terminal-keys.css:18,87` | same |
| LOOK-27 | Terminal surface `#101715` ×2 and Reader text `#e5e7df` ×2 | `style.css:1688`, `terminal-reader.css:24-25,41` | same |
| LOOK-28 | Media: `#fff` ×4 (QR background, play triangle, pictures, document glyph), `#000` ×1 (video), literal `#211f1d` ×1 (video thumbnail), `#0008` ×1 (play triangle's shadow) | `style.css:248,2144,2152-2153,2320,2325,2345` | same |
| LOOK-29 | Not colours of their own: `currentColor` ×14 (icons, dots, ticks) and `transparent` ×21 (2 of them in the accent mixes) | `style.css`, `terminal-reader.css:238`, `terminal-keys.css:42,53,54` | diff: count in the built CSS |

### Colours outside the three CSS files
| ID | What must stay the same | Source | Proof |
|---|---|---|---|
| LOOK-30 | Full terminal theme: background `#101715`, foreground `#e5e7df`, cursor `#e89b73`, selection `#47645b`, and 16 ANSI colours `#1a211f #df8271 #94b48b #d9b56c #83a6c9 #bd92ba #78b7ad #d9ded8 #66726d #f29a87 #aed0a4 #efcb82 #9bbfe2 #d7acd1 #92d1c6 #f4f5ef` | `terminal/xterm-adapter.ts:75-94` | browser: print the 16 colours in both views |
| LOOK-31 | Reader uses the same 16 (its own copy), the same two for inverse text, the 6×6×6 cube and 24 greys as `rgb(r g b)`, 24-bit colours as given; dim text is opacity 0.65 | `terminal/ansi-dom.ts:13-41,84-93` | terminal-reader.test.ts with `internal/herdr/testdata/core-reader-*.ansi` |
| LOOK-32 | Agent accents: claude `#a04f2c`, codex `#35598a`, gemini `#6650a3`, antigravity `#17707f`, grok `#4b4743`, omp `#8a3d69`, opencode `#5c661c`; all others none | `terminal/agent-shortcuts.json` | terminal-agent-row.test.ts |
| LOOK-33 | `theme-color` meta `#f7f3f1`, one value, no dark variant, never changed by script; manifest colours the same | `index.html:6`, `manifest.webmanifest:8-9` | phone: colour of the browser bar and of the installed app's start screen |
| LOOK-34 | Icon: background `#f7f3f1`, letter `#211f1d`, line `#6e5b44`; PNGs 192, 512 and 180 (Apple), byte for byte | `icon.svg:2-4`, `icon-192.png`, `icon-512.png`, `apple-touch-icon.png` | diff: compare hashes with `web/dist/manifest.sha256` |
| LOOK-35 | xterm's own CSS adds `#000`, `#fff` and transparent (viewport, composition box, scroll shadows) and two opacity transitions (0.1 s, 0.8 s) for its scroll bar | `style.css:1` (import), `../dist/app.css` | browser: full terminal while typing with an input method |

### Type, sizes, shape
| ID | What must stay the same | Source | Proof |
|---|---|---|---|
| LOOK-36 | Text: `"Hanken Grotesk", Inter, ui-sans-serif, system-ui, -apple-system, BlinkMacSystemFont, "Segoe UI", sans-serif`. Hanken Grotesk is not shipped: it shows only where installed. `font-synthesis: none`, `text-rendering: optimizeLegibility` | `style.css:20-22` | browser: a machine without either font looks the same with both binaries |
| LOOK-37 | Statuses, counts and exact values: `ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace` | `style.css:290,373,529,653,888,1275,1335` and 19 more | browser: computed style |
| LOOK-38 | Terminal text: IBM Plex Mono 400 and 700, shipped as two WOFF2 files, `font-display: swap`, fallback `"Cascadia Mono", monospace`; files and OFL licence unchanged and served | `terminal-reader.css:1-15,44,257`, `fonts/README.md` | diff: SHA-256 `ba204497…b350` and `ea576f38…eb1d` |
| LOOK-39 | Page title in the Terminal-style header is Georgia, `"Times New Roman"`, serif, 1rem, 600 | `style.css:1403-1413` | browser |
| LOOK-40 | Masthead and `h1`: `clamp(1.95rem, 10vw, 2.65rem)`, weight 850, spacing −0.055em, line height 0.88, upper case by CSS only (the text itself is `Shepherdr`) | `style.css:264-272,301-308` | browser at 320, 375 and 1280 px |
| LOOK-41 | Nearly all sizes are in rem or em, so the browser's text size scales the page; Reader on a phone is fixed at 14 px | `style.css:1706-1708` | phone: large text setting |
| LOOK-42 | Touch targets: every button at least 44 px high; icon buttons 44 × 44; fields 46 to 48 px; rows 58 px (66 px in groups). Exception: buttons in Reader's send notice are 36 px | `style.css:48-58,107-118,176-185,594-596,789-797,821-833,1187-1190,1831-1833`, `terminal-reader.css:277` | home-actions.test.ts "Home action controls retain phone-sized touch targets in the Home-owned stylesheet" |
| LOOK-43 | Corners 0 to 6 px, round only for dots, radios and bubbles (999 px); bottom sheets round only the top (5 or 6 px); the document glyph is `3px 16px 3px 3px` | `border-radius` in the three CSS files (73 rules) | browser: side-by-side screenshots |
| LOOK-44 | Column width: Home, lists 50rem; access and action sheet 34rem; picker and Settings 36rem; tickets 72rem; keys and link sheets 32rem; `body` at least 280 px | `style.css:39-41,75-79,137-143,911,1020,1512,1983-1984,4208`, `terminal-keys.css:8,79` | browser at 280 px and 1600 px |
| LOOK-45 | Layers, low to high: sticky headers 10, bottom bar and ticket footer 20, created notice 22, header with open menu 25, menus 30, viewer 31, invitation and picker 40, terminal actions sheet 45, action sheet 50, Settings 100 | `style.css:843,897,985,1010,1327,1443,1495,1991,2008,2276,2283,3817` | browser: open Settings over a sheet |

### Screens, safe areas, motion
| ID | What must stay the same | Source | Proof |
|---|---|---|---|
| LOOK-46 | Breakpoints: 520 px and below is phone (521 px the other side), 700, 760 and 1100 px and above; plus `(max-height: 520px) and (pointer: coarse)` for the picker on a phone on its side. No dark mode, print or high-contrast rules | `style.css:1667,1835,1848,1870,2528,3605,3627,3900,3911,4072,4162,4200,4253` | browser: resize across each edge by 1 px |
| LOOK-47 | At 520 px: filter on its own line, action sheet and picker become bottom sheets without side borders, invitation and its buttons stack, more room under Home when the bar wraps | `style.css:1667-1681,1848-1896,3900-3909` | phone; home-actions.test.ts (stylesheet test) |
| LOOK-48 | At 700 px and above Home has 2rem side space and the bottom bar is 50rem wide, centred, with side borders | `style.css:1835-1846` | browser at 699 and 700 px |
| LOOK-49 | Safe areas on all four sides (43 rules): Home's top and bottom, bars, sheets, headers, banners. Content is never under a notch or the home indicator | `style.css:75-79,143,906,1336,1370,1508,1857-1895` | phone with a notch, upright and on its side, installed |
| LOOK-50 | Full-height screens use `100dvh`, so the browser's bars never cover the bottom row; Terminal on a phone also follows the visual viewport's height and offset | `style.css:43-46,140,1369,1500`, `terminal-page.ts:181-184` | phone: scroll the address bar away, open the keyboard |
| LOOK-51 | Panels that scroll inside (picker, Settings, bars, Reader) keep the scroll from reaching the page (`overscroll-behavior: contain`) | `style.css:904,972,993,1520,1728` | phone: scroll past the end of the picker |
| LOOK-52 | Shepherdr's own CSS has no animation or transition. The one smooth scroll (Reader's page buttons) and `prefers-reduced-motion: reduce` forcing `scroll-behavior: auto` | `style.css:1898-1904`, `terminal/reader-view.ts:714` | browser: emulate reduced motion |
| LOOK-53 | Icons are line drawings in `currentColor` (24 grid, 20 or 22 px, 1.8 stroke; 2 in the created notice), `aria-hidden`; the terminal glyph `>_`, sort arrows, ticks and the filter's glass are drawn by CSS | `style.css:120-128,466-484,1241-1260,1920-1929`, `dom.ts:18-29` | browser: screenshots |
| LOOK-54 | Newer CSS the look needs: `:has()`, `color-mix(in srgb)`, `dvh`, `field-sizing: content`, `content-visibility: auto`, `line-clamp`. No fallbacks today | `style.css:463,743,1040-1046,1758,2860-2861,3345,3896,3902` | phone: oldest supported Safari and Chrome look as today |

### Proposed roles for theming
Every value below is today's, so this set as the default theme changes nothing on screen. 36 base colours are the exact minimum for the three CSS files; merging any two would change a pixel. Values with alpha are given whole, not computed with `color-mix`, because mixing may round differently.

| Role | Value | Replaces |
|---|---|---|
| paper, paper-raised, paper-recessed | `#f7f3f1`, `#fcfaf8`, `#eee9e5` | LOOK-01 to 03 |
| paper-control, paper-chip, paper-hover, paper-warning | `#ebe6e3`, `#f0ece9`, `#f7f2ef`, `#f5e7e3` | LOOK-21 |
| paper-bar | `rgba(252, 250, 248, 0.97)` (from paper-raised) | LOOK-22 |
| ink, ink-muted | `#211f1d`, `#6f6863` | LOOK-04, 05 |
| ink-badge, ink-marker, ink-stale, ink-key-note, ink-glyph, ink-placeholder | `#514b47`, `#5d5651`, `#656158`, `#57504b`, `#625a55`, `#817871` | LOOK-15, 18, 19 |
| line, line-strong, line-row, line-guide, line-button | `#d8d0cb`, `#9b918a`, `#e7e1dd`, `#e0d9d4`, `#35352f` | LOOK-06, 07, 13, 16 |
| accent, focus | `#6e5b44`, `#b85c32` | LOOK-08, 14 |
| working, blocked (also error, offline, warning), idle, done, unknown, reconnecting | `#0b9f78`, `#b94a35`, `#e59100`, `#168666`, `#716b67`, `#d0a32f` | LOOK-09 to 11, 17, 20 |
| dot-edge | `rgba(41, 41, 37, 0.35)` | LOOK-20 |
| agent-neutral (and the 7 accents) | `#4b4743` | LOOK-12, 32 |
| scrim, scrim-settings, scrim-terminal | `rgba(33, 31, 29, 0.38)`, `rgba(33, 31, 29, 0.32)`, `#0008` | LOOK-23 |
| shadow-card, shadow-panel, shadow-menu, shadow-notice, shadow-settings, shadow-sheet, shadow-keys | `rgba(50, 40, 34, 0.055)`, `rgba(36, 31, 28, 0.08)`, `rgba(36, 31, 28, 0.18)`, `rgba(33, 31, 29, 0.16)`, `rgba(33, 31, 29, 0.2)`, `rgba(33, 31, 29, 0.24)`, `#0003` | LOOK-24 to 26 |
| terminal-paper, terminal-ink, terminal-cursor, terminal-selection, terminal-0 to 15 | LOOK-27, 30 | CSS, xterm and Reader from one list |
| media-paper, media-dark, video, video-mark-shadow | `#fff`, `#211f1d`, `#000`, `#0008` | LOOK-28; the same in every theme |

Things a theme must know:
- The first two scrims, three shadows (notice, settings, sheet) and the video thumbnail have `ink`'s colour today but must not follow it: with a light ink they would turn light.
- `ink` with `paper-raised` on it is also the main button, so the pair must stay readable both ways.
- `blocked` is used for five meanings and `accent` for text, borders and checkboxes. That is enough for today's look; splitting them is a choice, not needed for parity.
- The terminal colours live in three places (CSS, `xterm-adapter.ts`, `ansi-dom.ts`) and the page colour in three more (`index.html`, the manifest, `icon.svg`). The manifest and icons are the same for every browser, so they can't follow one browser's theme.
- The theme must be on the page before first paint, and the CSP allows no inline script for that.

## Hazards: what the Go or TypeScript version gives for free
- `home-view.ts:2065-2067,2790,2798`: `toLocaleLowerCase` uses the browser's language (Turkish i, final sigma) and full Unicode; a plain ASCII or fixed lower-casing filters differently.
- `workspace-actions.ts:211-213`, `terminal-actions.ts:123-125`: sorted IDs are compared by UTF-16 units; the server sorts by bytes. They agree except for characters above U+FFFF against U+E000 to U+FFFF.
- `home-parser.ts:41`: `Number.isSafeInteger` accepts `1.0` and `1e3` and rejects above 2^53−1. JSON with a repeated key keeps the last one; `Object.hasOwn` guards against `__proto__`.
- `terminal-route.ts:17`, `shared-model.ts:342,364-380`, `tickets-model.ts:790,807`: `URLSearchParams` reads `+` as a space, writes spaces as `+`, repairs bad percent escapes, takes the first of repeated keys; Terminal links are written with `encodeURIComponent` (spaces as `%20`). Old links and pushes must keep opening.
- `visits.ts:33-37,45`: setting `location.hash` adds an entry and fires `hashchange` later, not at once; setting it to the same value does neither; an empty hash leaves a trailing `#`; `popstate` comes before `hashchange`. SHELL-34 to 38 depend on this order.
- `main.ts:1109`: `pageshow` also fires on the first load, before the first probe has answered.
- `main.ts:308`, `home-connection.ts:93-98`: `performance.now()` is monotonic; on some phones it stops during sleep, so the page can look current for a moment after waking. The forced new socket (SHELL-21) covers that. Tap windows use `Date.now()`.
- `main.ts:341`: "unchanged" is a comparison of the raw frame text, so the server must write the same bytes for the same state (map order, escaping of `<`, `>`, `&`).
- `home-view.ts:564`: groups are compared as `JSON.stringify` text, so key order matters.
- `home-view.ts:274-280,1932-1964`: focus, text selection, open native menus and scroll survive because nodes are kept and moved, not rebuilt. A renderer that replaces nodes loses them silently.
- `home-view.ts:2095`: the empty-folder message is the browser's own (`reportValidity`), in its language.
- `home-view.ts:436-444`: `type=search` gives a clear button and Escape-to-clear in some browsers; both arrive as `input` events.
- `count-action.ts:32`, `home-view.ts:259`: `textContent` keeps text inert; names may hold bidi marks and only project names in menus are isolated.
- `../scripts/build.mjs:8`: esbuild minifies the CSS, so what ships has `#211f1d61`, `#fcfaf8f7`, `#3228220e` and so on for the `rgba()` values (8-bit alpha; only `rgba(41,41,37,.35)` stays). Compare computed colours with the shipped `web/dist/app.css`, not the source. It also inlines xterm's CSS and renames the fonts with a hash.
- `style.css:1`: xterm's stylesheet must come before Shepherdr's rules.

