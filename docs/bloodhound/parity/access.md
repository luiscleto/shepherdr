# Parity: commands, web server, sign-in, notifications, releases

## CLI Command line, start-up and shutdown

Paths are relative to the repository root. `<config>` = Linux `$XDG_CONFIG_HOME` (a relative value is an error) else `~/.config`; macOS `~/Library/Application Support`.

### Commands and flags
| ID | What must stay the same | Source | Proof |
|---|---|---|---|
| CLI-01 | `share` and `ticket` are commands only as the first argument, before any flag or path work; the process exits with the code they return. After a flag (`shepherdr -log-level debug share`) the answer is `unknown command "share"` | `main.go:41-56,110-125` | diff: run both binaries with these lines and compare output and exit code |
| CLI-02 | Any start-up or run error prints one stderr line `2026/12/25 17:00:00 ERROR Shepherdr stopped error="..."` (local time, value quoted when needed) and exits 1 | `main.go:51-56` | diff: run both with `-listen 0.0.0.0:1`; compare after removing the time |
| CLI-03 | Go flag syntax: `-x v`, `-x=v`, `--x v`, `--x=v`; booleans take a value only with `=`; parsing stops at the first non-flag or `--`; the last repeat wins; `-h`/`-help`/`--help` print usage on stderr, exit 0; unknown flag or bad boolean prints the error plus usage on stderr, exit 2 | `main.go:62-90` | diff: run both with each form and compare stdout, stderr, exit code |
| CLI-04 | 21 flags, sorted by name in the usage text, with help texts and `(default …)` parts word for word: listen, herdr-socket, herdr-core-socket, no-sign-in, no-sign-in-origin, public-origin, session-lifetime, vapid-contact, reset-notifications, version, upload-parent, upload-limit, upload-min-rate, request-body-time, herdr-reply-limit, log-level, share-dir, share-limit, share-total, share-socket, skill | `main.go:62-89` | diff: `-h` on both |
| CLI-05 | Defaults: listen `127.0.0.1:8787`; upload-parent = system temp dir (`$TMPDIR` else `/tmp`); upload-limit `1GiB`; upload-min-rate `8KiB`; request-body-time `30s`; herdr-reply-limit `64MiB`; log-level `info`; share-limit `1GiB`; share-total `10GiB` | `main.go:62-89` | diff: `-h`, and compare the "Shepherdr is ready" line |
| CLI-06 | herdr-socket default `$XDG_CONFIG_HOME/herdr/herdr.sock`, else `~/.config/herdr/herdr.sock`, also on macOS. `HERDR_SOCKET_PATH` and `HERDR_SESSION` are ignored. Nothing is created and Herdr need not run | `main.go:608-620` | `TestDefaultHerdrSocket` |
| CLI-07 | That default is worked out before flags are read: with neither XDG_CONFIG_HOME nor HOME set, every form (also `--version`) fails with `find user home directory for Herdr socket: …`, exit 1 | `main.go:58-61` | diff: run both with both variables unset |
| CLI-08 | herdr-core-socket default `$XDG_RUNTIME_DIR/herdr-core/default.sock`; without that variable Herdr Core is not followed; a given value must be absolute, else `-herdr-core-socket must be an absolute path` | `main.go:646-657` | `TestHerdrCoreSocketPath` |
| CLI-09 | `--version` prints `shepherdr <version>` on stdout, exit 0, ahead of every other check except CLI-07 and flag syntax | `main.go:91-94` | diff: `--version` with other bad flags beside it |
| CLI-10 | Version text: the release stamp; else `devel` when there is no build information or the build came from a checkout; else the module version, with empty or `(devel)` shown as `devel` | `main.go:516-540` | `TestBuildVersionSelection` |
| CLI-11 | `--skill` prints the agent note plus one newline on stdout, exit 0; the text is the same as the one Settings shows | `main.go:95-98`, `internal/shares/cli.go:22` | `TestSettingsShowTheSkillNote`; diff: `--skill` |
| CLI-12 | log-level is checked next: exactly `debug`, `info`, `warn`, `error` in lower case, else `-log-level must be debug, info, warn, or error` | `main.go:99,542-555` | `TestParseLogLevel` |
| CLI-13 | A positional word other than `access` gives `unknown command "x"`; `access` with any flag set gives `access commands cannot be combined with server configuration flags` | `main.go:110-125` | diff: run both with each |
| CLI-14 | Sign-in flag conflicts, word for word: `-no-sign-in cannot be combined with -public-origin or -session-lifetime`; `-no-sign-in-origin cannot be combined with -public-origin or -session-lifetime`; `-no-sign-in-origin needs -no-sign-in`; `-no-sign-in-origin must be exactly https://lowercase-ascii-dns-name[:nondefault-port] without a path` | `main.go:126-145` | diff: run both with each pair |

### Values
| ID | What must stay the same | Source | Proof |
|---|---|---|---|
| CLI-20 | Byte counts: base-10 whole number, at least 1 (a leading `+` is accepted), optional exact-case `KiB`, `MiB`, `GiB`, no space; too large for 64 bits is refused; `none` where allowed | `internal/uploads/limit.go:34-49` | `TestBodyAndReplyLimitFlags`; diff: `8KB`, `8 KiB`, `+8KiB`, `9999999999GiB` |
| CLI-21 | Refusals: `-upload-limit: upload limit must be a positive byte count using optional KiB, MiB, or GiB, or none`; `-share-limit must be a positive byte count using optional KiB, MiB, or GiB, or none`; the same for `-share-total` | `main.go:146-185` | diff: value `x` for each |
| CLI-22 | `-upload-min-rate must be a positive byte count a second using optional KiB, MiB, or GiB, or none`; `none` turns the rate check off, `0` is refused | `main.go:558-567` | `TestBodyAndReplyLimitFlags` |
| CLI-23 | `-request-body-time must be a duration of at least 1s, such as 30s or 2m`; Go duration syntax (`1m30s`, `1.5h`, `2000ms`); a bare `30` is refused | `main.go:569-575` | `TestBodyAndReplyLimitFlags` |
| CLI-24 | `-herdr-reply-limit must be a byte count of at least 1MiB using optional KiB, MiB, or GiB`; `none` is refused | `main.go:577-585` | `TestBodyAndReplyLimitFlags` |
| CLI-25 | `-share-dir must be an absolute path`, `-share-socket must be an absolute path`, `-herdr-socket must be an absolute path` | `main.go:146-185,218-220` | diff: relative value for each |
| CLI-26 | share-dir default: absolute `$XDG_DATA_HOME/shepherdr/shared`; else macOS `<config>/shepherdr/shared`; else `~/.local/share/shepherdr/shared`. Tickets live in its `tickets` folder | `internal/shares/store.go:113-129`, `main.go:345-351` | diff: compare share_dir and ticket_dir in the ready line |
| CLI-27 | share-socket default: absolute `$XDG_RUNTIME_DIR/shepherdr/share.sock`, else `<config>/shepherdr/share.sock` | `internal/shares/service.go:289-298` | diff: start both with and without the variable |
| CLI-28 | listen accepts only `localhost` or a loopback IP with a port: else `Shepherdr must listen on localhost (127.0.0.1, [::1], or localhost)`; no port gives `invalid listen address: …`. Port 0 works, and with sign-in off the real port is used in Host and Origin checks | `internal/server/server.go:346-359`, `main.go:361-374` | `TestValidateListenAddressAllowsOnlyLocalhost`; diff: `-listen 127.0.0.1:0` |

### Start-up
| ID | What must stay the same | Source | Proof |
|---|---|---|---|
| CLI-30 | Check order, which decides the message when several values are wrong: log level, command, sign-in conflicts, sizes and shares, reset-notifications, vapid contact, listen address, Herdr socket, Core socket, then sign-in state | `main.go:91-260` | diff: run both with pairs of bad values |
| CLI-31 | `-reset-notifications` needs the lock of a stopped Shepherdr (else an error with `Stop Shepherdr first`), prints `Notification state reset. Configure -vapid-contact and enable each browser again.` and exits 0 | `main.go:187-203` | `TestResetRemovesOnlyStateAndRecognizedTemporaryResidue`; diff: run both on a copy of a state folder |
| CLI-32 | Server log: Go slog text lines on stderr, `time=<RFC3339 ms with offset> level=INFO msg="…" key=value`, values quoted only when needed, filtered by log-level | `main.go:227` | diff: compare the lines of one start after removing the time |
| CLI-33 | Sign-in off: WARN `Sign-in is off; every browser that can reach Shepherdr has operator authority`. It always takes access.lock, and makes the state folder (0700) and the lock file (0600) if they are missing, but no access.json. So protected and open starts exclude each other, also before the first protected start: `hold access service lock: …` | `main.go:231-240`, `internal/access/store.go:174-186` | `TestServiceLockExcludesStartupAndStoppedCommandsWithoutChangingAccessState` |
| CLI-34 | A first protected start prints on stdout: `Trust this device`, `Open this link on that computer, or scan the QR code on a phone.`, the link, then a half-block QR (error level L, quiet zone 4, characters space, `▄`, `▀`, `█`) | `main.go:257-259,754-759` | `TestInvitationPrintUsesOrdinaryFirstStartAndLocalInviteInstructions`; phone: scan the printed code |
| CLI-35 | Stops the start: `open terminal file uploads: …` (state `<config>/shepherdr/uploads.json`), `open Herdr Core terminal file uploads: …` (`uploads-core.json`), `open shared files: …`, `listen: …` | `main.go:261-264,298-301,335-344,361-364` | `TestEachHerdrKeepsItsOwnFileRecords`; diff: occupied port, unreadable state file |
| CLI-36 | Does not stop the start: ERROR `Notifications are unavailable; Home and Terminal will continue`; ERROR `Protected notifications are unavailable; access remains protected`; ERROR `Agents can't share files with this Shepherdr`; ERROR `Agents can't use tickets with this Shepherdr`; a share socket that can't listen | `main.go:265-285,335-352,414-420` | `TestCorruptStoreStaysUnavailableUntilReset`; diff: corrupt notifications.json; two servers on one share folder |
| CLI-37 | INFO `Herdr Core is not followed: set -herdr-core-socket`; WARN `Herdr TUI terminals can't open: herdr is not on PATH`; the 3 messages about the Herdr app being off word for word; a custom herdr-core-socket turns Herdr app actions off | `main.go:302-318,625-641` | diff: start both without herdr on PATH, without herdr-app, and with a custom Core socket |
| CLI-38 | INFO `Shepherdr is ready` with keys in this order: address, local_address, herdr_socket, herdr_core_socket, sign_in_off, upload_parent, upload_limit, upload_min_rate, request_body_time, herdr_reply_limit, share_dir, ticket_dir, share_limit, share_total, share_command. address = protected origin, named origin, or `http://<listen address>` | `main.go:376-441` | diff: compare the line in protected, open and named-origin starts |
| CLI-39 | share_command is a line that works as printed: `<this program> share FILE`, with `-socket PATH` for a custom socket, or `shepherdr share FILE` | `main.go:376-411` | real Herdr: paste the printed command in a pane |
| CLI-40 | Starts and serves with Herdr and Herdr Core both stopped; they are followed when they appear | `main.go:286-330` | real Herdr: start Shepherdr first, Herdr second |

### Shutdown
| ID | What must stay the same | Source | Proof |
|---|---|---|---|
| CLI-45 | SIGINT or SIGTERM: Herdr TUI terminal children are ended and collected, then requests get up to 5 s; clean stop exits 0 | `main.go:375,443-467` | release smoke step (REL-10); real Herdr: stop with a terminal open, no leftover `herdr` child |
| CLI-46 | Requests still open after 5 s are cut and the exit code is 1. A second signal ends the program at once. Open WebSockets are not waited for | `main.go:443-467` | diff: stop both during a slow file send |

### Access commands (Shepherdr stopped)
| ID | What must stay the same | Source | Proof |
|---|---|---|---|
| CLI-50 | `shepherdr access` alone: `usage: shepherdr access invite\|devices\|revoke <trust-id>\|reset`; other word: `unknown access command "x"`; extra arguments give that command's own usage line. The state is opened first, so its errors come before these for a named command | `main.go:659-744` | diff: each form, with and without state |
| CLI-51 | They need an existing folder, lock and state, create none of them, and refuse while a server runs (`Stop Shepherdr first`) | `internal/access/store.go:131-169` | `TestServiceLockExcludesStartupAndStoppedCommandsWithoutChangingAccessState` |
| CLI-52 | `invite` prints the invitation as in CLI-34, then `Expires: <RFC3339>` | `main.go:659-744` | diff: on a copied state; compare all but link and time |
| CLI-53 | `devices`: `No trusted sign-ins.`, or per sign-in the quoted label, `  trust ID …`, `  created …; last used …`, `  backup eligible: %t; backup state last reported by this passkey at …: %t`. Control characters in a label are escaped by the quoting. A blank label shows `Trusted sign-in` | `main.go:659-752` | `TestTrustedSignInLabelKeepsLegacyFallbackHonest`; diff: `devices` on a copied state |
| CLI-54 | `revoke <trust-id>`: `Trusted sign-in removed: "<label>"`, and the removal push is sent before the program ends. Unknown: `trusted sign-in not found`. Last one: `the final trusted sign-in cannot be revoked; stop Shepherdr and use access reset` | `main.go:659-744`, `internal/access/manager.go:19-25` | `TestConcurrentRevocationPreservesFinalPasskeyAndResetIsScoped`; diff: output |
| CLI-55 | `reset`: `Protected access reset. All trusted sign-ins were removed. The next protected start will print a new invitation.` | `main.go:659-744` | same test; diff: output |
| CLI-56 | When push cleanup fails after either, the change stays and the error starts `access was revoked, but notification cleanup must be retried: ` / `access was reset, but notification cleanup must be retried: ` | `main.go:659-744` | diff: corrupt notifications.json, then revoke |

## WEB HTTP server and boundary

### Server limits and order
| ID | What must stay the same | Source | Proof |
|---|---|---|---|
| WEB-01 | HTTP/1.x without TLS on the loopback address; request headers must arrive within 5 s; idle connections close after 60 s; no overall read or write limit; headers over about 1 MiB get 431 | `main.go:428-432` | diff: raw socket with slow headers, idle, and 2 MiB of headers |
| WEB-02 | A request with a body must send it within `-request-body-time` (30 s), then the read fails and the handler answers its bad-body status; a request without a body is not limited. File sends use the rate rule instead | `internal/server/server.go:562-584` | `TestSlowRequestBodyIsCutOff`, `TestBodylessRequestKeepsItsContextPastTheBodyTime`, `TestSlowFileSendBodyIsCutOff` |
| WEB-03 | Order: body time, security headers, access boundary, routes. Refusals carry the security headers too | `internal/server/server.go:169-172` | diff: bad Host on both; compare all headers |

### Routes
| ID | What must stay the same | Source | Proof |
|---|---|---|---|
| WEB-10 | Open to anyone when protected: GET/HEAD `/healthz`; GET/HEAD of any path outside `/api`; POST `/api/auth/sign-in/begin`, `/api/auth/sign-in/finish`, `/api/auth/trust/begin`, `/api/auth/trust/finish`. Nothing else | `internal/server/access_boundary.go:157-203` | `TestProtectedRouteInventoryIsDenyByDefault` |
| WEB-11 | WebSocket with session, GET only: `/api/home`, `/api/terminal` | `internal/server/server.go:120-168` | same test |
| WEB-12 | Session, GET/HEAD: `/api/terminal/read`, `/api/devices`, `/api/shared/{id}`, `/api/shared/{id}/thumb`, `/api/tickets/{number}` | `internal/server/server.go:120-168`, `auth.go:24-35` | same test |
| WEB-13 | Session, POST: `/api/auth/reauthenticate/begin`, `/api/auth/reauthenticate/finish`, `/api/auth/sign-out`, `/api/devices/invitations`, `/api/devices/revoke` | `internal/server/auth.go:24-35` | same test |
| WEB-14 | Session, POST: `/api/workspace-actions/prepare`, `/api/workspace-actions`, `/api/terminal-actions/prepare`, `/api/terminal-actions`, `/api/terminal/files`, `/api/shared/delete` | `internal/server/server.go:120-168` | same test |
| WEB-15 | Session: POST `/api/notifications/config`, `/api/notifications/settings/read`, `/api/notifications/settings`; DELETE `/api/notifications/settings` | `internal/server/server.go:120-168` | same test |
| WEB-16 | Session, POST `/api/tickets/` + new, answer, assign, watchers/add, watchers/remove, comment, finish, drop, delete, move, waits-on/add, waits-on/remove, projects/save, projects/delete, edit, move-tickets, waking, assigning | `internal/server/server.go:120-168`, `tickets.go` | same test |
| WEB-17 | Routes exist only with their feature: `/api/auth/*` and `/api/devices*` with sign-in on; actions with a TUI or Core action client; terminal with a bridge; files with uploads; shared and tickets with their stores. Missing ones answer the asset handler's 404 on GET and 405 on POST | `internal/server/server.go:120-168` | diff: sign-in off, GET and POST `/api/devices` |
| WEB-18 | Wrong method on a known path: 405 `Method Not Allowed` with `Allow` listing the methods sorted (`GET, HEAD`) | `internal/server/server.go:120-168` | diff: PUT to every route on both |
| WEB-19 | `/healthz` = 200 `ok` + newline, `text/plain; charset=utf-8`; still needs an accepted Host | `internal/server/server.go:121-125` | diff: curl on both |
| WEB-20 | `herdr` query on `/api/terminal` and `/api/terminal/read` is `tui` or `core`, else 400 `herdr must be tui or core`; a Herdr without a bridge: 404 `Terminal unavailable` (plain text) | `internal/server/server.go:207-262` | diff: missing, `x`, and unavailable values |
| WEB-21 | Action requests carry a `herdr` field in the JSON; missing or other values get 400 refused `invalid_request` | `internal/server/server.go:174-205` | diff: POST without the field |

### Host, origin and session checks
| ID | What must stay the same | Source | Proof |
|---|---|---|---|
| WEB-30 | Protected: Host is exactly the origin's host (with port if it has one), else 421 `{"error":"This address cannot use Shepherdr."}`, also for `/healthz` and assets. Loopback names are refused too | `internal/server/access_boundary.go:70-80` | `TestProtectedBoundaryEnforcesExactHostOriginJSONAndSession` |
| WEB-31 | Protected, after Host: an unlisted `/api` path or method gives 404 `{"error":"Not found."}` before any session check | `internal/server/access_boundary.go:81-86` | `TestProtectedRouteInventoryIsDenyByDefault` |
| WEB-32 | Protected POST/PUT/PATCH/DELETE on `/api`, public ones included: exactly one Origin header equal to the origin, else 403 `{"error":"This request cannot use Shepherdr."}` | `internal/server/access_boundary.go:87-95,205-210` | `TestProtectedBoundaryEnforcesExactHostOriginJSONAndSession` |
| WEB-33 | The same requests need exactly one Content-Type, exactly `application/json` (a charset is refused), or exactly `application/octet-stream` for `/api/terminal/files`; else the same 403 | `internal/server/access_boundary.go:212-226` | same test |
| WEB-34 | Protected WebSocket upgrade: exact single Origin, else 403, checked before the session | `internal/server/access_boundary.go:87-100,228-241` | same test |
| WEB-35 | No session cookie: 401 `{"error":"Sign in again."}` and no Set-Cookie. A cookie that is invalid or expired: the same (ODD-53, fixed in both versions) | `internal/server/access_boundary.go:100-125` | `TestALateRequestLeavesTheBrowsersNewerSignIn` |
| WEB-36 | Sign-in off: Host is `127.0.0.1`, `[::1]` or `localhost` with the listening port (without it on port 80), or the named origin's host; else 421 | `internal/server/access_boundary.go:34-50,130-146` | `TestSignInOffBoundaryAcceptsOnlyLoopbackAndTheNamedOrigin` |
| WEB-37 | Sign-in off: every mutation and upgrade needs exactly one Origin that belongs to the Host used (`http://` + loopback host, or the named `https://` origin); crossing from one accepted host to another is 403 | `internal/server/access_boundary.go:130-146` | same test |
| WEB-38 | Sign-in off: the boundary does not force a Content-Type; notification routes still do (WEB-33 values) | `internal/server/access_boundary.go:130-146`, `notifications.go:136-155` | `TestNotificationRoutesRequireStrictSameOriginJSONAndExposeNoSecrets`; diff |
| WEB-39 | A server with neither mode configured refuses everything | `internal/server/access_boundary.go:70-75` | keep as a unit check |
| WEB-40 | Boundary errors: JSON object plus newline, `application/json`, `Cache-Control: no-store` | `internal/server/access_boundary.go:243-248` | diff: compare 401, 403, 404, 421 bytes and headers |
| WEB-41 | A session that ends while a request runs: `/api/terminal/read` is held back and answered 401 instead of its content, and its child process is ended | `internal/server/server.go:264-344` | `TestProtectedTerminalReadInvalidationCancelsAndCollectsChildBeforeSuccess` |

### Headers and page files
| ID | What must stay the same | Source | Proof |
|---|---|---|---|
| WEB-50 | CSP on every response: `default-src 'self'; connect-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data: blob:; media-src 'self'; object-src 'none'; base-uri 'none'; frame-ancestors 'none'; form-action 'none'` (shared-file addresses replace it, other area) | `internal/server/server.go:586-602` | `TestSecurityHeadersConfineBrowserContent`; diff |
| WEB-51 | Also on every response: `Cross-Origin-Opener-Policy: same-origin`; `Referrer-Policy: no-referrer`; `X-Content-Type-Options: nosniff`; `X-Frame-Options: DENY`; `Permissions-Policy: accelerometer=(), browsing-topics=(), display-capture=(), geolocation=(), gyroscope=(), hid=(), magnetometer=(), midi=(), payment=(), serial=(), usb=()` (no mention of passkeys, clipboard, camera or microphone) | `internal/server/server.go:553-602` | same test; diff |
| WEB-52 | No HSTS, no CORS headers, no Server header | `internal/server/server.go:586-602` | diff: compare complete header lists |
| WEB-53 | A GET that names no file gets index.html with 200; an `/api/` path gets 404 `404 page not found` | `internal/server/server.go:524-551` | diff: `/x/y`, `/api/x`, `/..%2fmain.go` with sign-in off |
| WEB-54 | Page files: `Cache-Control: no-cache`; no ETag, Last-Modified, Range or compression | `internal/server/server.go:524-551` | `TestApplicationAssetsAlwaysRevalidate`; diff |
| WEB-55 | Types: html `text/html; charset=utf-8`, js `text/javascript; charset=utf-8`, css `text/css; charset=utf-8`, png `image/png`, webmanifest `application/manifest+json`, woff2 `font/woff2` where the machine's type table has it | `internal/server/server.go:538-550` | `TestWebManifestUsesItsStandardsMediaType`; diff: every file in web/dist |
| WEB-56 | A build without page files: 503 `Browser assets are not built. Run the production build first.` | `internal/server/server.go:524-551` | keep as a unit check |
| WEB-57 | The page files are inside the program: app.js, app.css, `IBMPlexMono-Regular-AMZMBCLJ.woff2`, `IBMPlexMono-Bold-IO5BHG3O.woff2`, 8 copied files, `manifest.sha256` (`<sha256>  <name>` sorted) | `web/scripts/build.mjs:1-32` | browser: open with network limited to Shepherdr; compare hashes |
| WEB-58 | index.html: `lang="en"`; viewport `width=device-width, initial-scale=1, viewport-fit=cover, interactive-widget=resizes-content`; theme-color `#f7f3f1`; title `Shepherdr`; elements `main#app`, `#access`, `#notifications` | `web/src/index.html` | phone: open the keyboard, the layout shrinks; compare the file |
| WEB-59 | Manifest: name and short_name `Shepherdr`; description `Check on Herdr workspaces and terminals.`; start_url and scope `/`; `standalone`; both colours `#f7f3f1`; icons 192 and 512, `any maskable` | `web/src/manifest.webmanifest` | phone: installed app keeps its identity and opens standalone |

### WebSockets
| ID | What must stay the same | Source | Proof |
|---|---|---|---|
| WEB-65 | Upgrade refusals: no `Connection: upgrade` 400; no `Upgrade: websocket` 426 with `Upgrade: websocket`; version other than 13 or bad key 400; foreign Origin 403. Plain status text plus `Sec-Websocket-Version: 13` | `internal/server/server.go:361-375` | diff: raw requests to both |
| WEB-66 | No compression and no subprotocol is agreed, whatever the browser offers; handshake write limit 5 s; ping is answered with pong | `internal/server/server.go:361-375` | diff: handshake response headers |
| WEB-67 | Home: client messages over 1024 bytes close with 1009; bad or unknown messages are ignored; each write has 10 s | `internal/server/server.go:361-502`, `shared.go:137-186` | diff: send 2 KiB, send `{}` |
| WEB-68 | First Home message is the full state `{"epoch","tui":{…,"can_open_terminals"},"core":{…,"can_open_terminals"}}`; every change sends the full state again | `internal/server/server.go:361-515` | `TestHomeMessageCarriesBothHerdrs`, `TestHomeMessageSaysWhichTerminalsCanOpen`, `TestWhatThePageReads` |
| WEB-69 | Then the shared list, then the ticket list, each sent only when its bytes changed; tickets only for a page that connects with `?tickets=5` | `internal/server/server.go:361-502` | diff: connect with and without the query |
| WEB-70 | `{"epoch":…,"type":"home.heartbeat"}` every 2 s. epoch = 16 random bytes in hex, new per process | `internal/server/server.go:28,112-118,361-502` | `TestServerEpochIsPresentAndProcessLocal`; browser: restart the server, the page notices |
| WEB-71 | Sign-out, revoke, reset, expiry or replacement of a session closes its Home and terminal sockets at once and collects terminal children | `internal/server/server.go:239-305,517-522` | `TestProtectedInvalidationClosesHomeAndTerminalSocketsAndCollectsChildren`, `TestProtectedTerminalSocketsCloseAndCollectChildrenForEveryInvalidation` |

### Moving between pages
| ID | What must stay the same | Source | Proof |
|---|---|---|---|
| WEB-75 | Opening a page adds a history entry and notes where it came from and the scroll position; Back returns there; opened directly, Back goes to the page's fallback; repeated presses go back once; a reload forgets the note | `web/src/visits.ts:1-64` | page.test.ts "Back on a ticket or a list returns…"; phone: Back gesture and button from a ticket |

## AUTH Sign-in, trusted devices and sessions

### Origin and lifetime
| ID | What must stay the same | Source | Proof |
|---|---|---|---|
| AUTH-01 | public-origin is exactly `https://` + lower-case ASCII name + optional port. Refused: trailing slash, path, query, user, `:443`, port 0 or with leading zeros, IP or IPv4-like number, any `localhost` label, trailing dot, `_`, label over 63 or name over 253. Message: `-public-origin must be exactly https://lowercase-ascii-dns-name[:nondefault-port] without a path` | `internal/access/config.go:66-148` | `TestCanonicalOriginAndSessionLifetimeBoundaries` |
| AUTH-02 | RP ID = the full host name without port | `internal/access/config.go:104` | same test; browser: an existing passkey signs in |
| AUTH-03 | session-lifetime is `none` or `1d` to `365d` without leading 0 or sign; default `30d`; else `-session-lifetime must be none or a whole number of days from 1d through 365d` | `internal/access/config.go:37-58` | same test |
| AUTH-04 | A given lifetime is saved, stays for later starts and applies to new sessions only | `internal/access/store.go:104-111` | `TestFiniteAndBrowserSessionsPersistAcrossRestartWithoutSliding` |
| AUTH-05 | The origin is fixed at first start; a different one: `-public-origin does not match the initialized protected origin; changing an origin is not supported`. No state and no origin: `protected access is not initialized; start with -public-origin https://your-private-shepherdr-host` | `internal/access/store.go:74-103` | `TestProtectedStoreIsVersionedPrivateLockedAndOriginStable` |

### Store file
| ID | What must stay the same | Source | Proof |
|---|---|---|---|
| AUTH-10 | `<config>/shepherdr/access.json`, mode 0600; folder 0700, created if missing | `internal/access/store.go:37-43,216-287` | same test |
| AUTH-11 | Refused, each on its own and never repaired: folder a symlink, not owned by the user, or open to others; file a symlink, not regular, not 0600, other owner, more than one hard link. The lock file has the same rules | `internal/access/store.go:273-345` | `TestProtectedStoreRejectsMissingCorruptUnsupportedUnknownAndSymlinkedState` |
| AUTH-12 | `access.lock` beside it, exclusive non-blocking `flock`, held for the whole run; the new and old programs exclude each other | `internal/access/store.go:307-331` | `TestFirstProtectedStartAndServiceLockRaceHasOneWinner`; diff: start old and new on one state copy |
| AUTH-13 | Writes: `.access-*` in the same folder, 0600, fsync, rename, fsync folder; a failed write leaves the old state in force | `internal/access/store.go:216-271`, `manager.go:532-544` | diff: read-only folder during a sign-in |
| AUTH-14 | Over 1 MiB, unknown field, trailing data, other version or a broken rule: the start stops with the reason and the file is untouched | `internal/access/store.go:187-214`, `types.go:104-191` | `TestProtectedStoreRejects…` |
| AUTH-15 | JSON, 2-space indent + newline: `version` 1, `public_origin`, `rp_id`, `session_lifetime`, `user_handle` (64 bytes, base64url without padding), `credentials` [], `sessions` [], `invitations` [] | `internal/access/types.go:28-37` | diff: open and rewrite the same state copy, byte compare |
| AUTH-16 | credentials[]: `trust_id` (16 bytes base64url), `label`, `created_at`, `last_used_at`, `backup_observed_at`, `revoked_at`?, `credential`. Times are UTC RFC 3339 with up to 9 decimals, trailing zeros dropped | `internal/access/types.go:39-47` | same diff |
| AUTH-17 | sessions[]: `digest` (SHA-256 of the cookie value, base64url), `trust_id`, `created_at`, `lifetime`, `expires_at`?, `fresh_trust_id`, `fresh_at`. invitations[]: `digest`, `issuer_trust_id`?, `issued_at`, `expires_at`, `reserved_client_digest`?, `reserved_until`?, `consumed_at`?. Tokens themselves are never stored | `internal/access/types.go:49-67` | same diff; browser: a session cookie from the old program works in the new one |
| AUTH-18 | State rules checked on read, 14 messages word for word: among them unique IDs, active trust for each session, `expires_at` = creation + lifetime, `fresh_at` = creation, invitation expiry = issue + 10 min | `internal/access/types.go:104-196` | diff: one broken copy per rule |
| AUTH-19 | `credential` object: `id`, `publicKey` (standard base64 with padding; canonical COSE CBOR), `attestationType`?, `attestationFormat`?, `transport`? [], `flags` {`userPresent`, `userVerified`, `backupEligible`, `backupState`}, `authenticator` {`AAGUID`?, `signCount`?, `cloneWarning`?, `attachment`?} | `internal/access/types.go:46`; go-webauthn v0.18.2 `webauthn/credential.go` | diff: sign in once on a copied state with each program, compare the record |
| AUTH-20 | Also inside `credential`: `attestation` {`clientDataJSON`?, `clientDataHash`?, `authenticatorData`?, `publicKeyAlgorithm`?, `object`?} and `extensions`? {`rk`, `credProtect`, `minPinLength`, `prfEnabled`, `largeBlobSupported`, `hmacSecret`, `credBlobSet`}; empty ones left out. All stay after a sign-in | same | same diff |
| AUTH-21 | Older records with a format name in `attestationType` and no `attestationFormat` are read and moved over. Unknown fields inside `credential` (only there) are accepted and dropped at the next write | go-webauthn `webauthn/credential.go` UnmarshalJSON, `protocol/utils.go:390` | keep as fixtures: one old-shape record, one with an extra field |

### Passkey options and checks
| ID | What must stay the same | Source | Proof |
|---|---|---|---|
| AUTH-30 | Registration options `publicKey`: rp {name `Shepherdr`, id}, user {name and displayName `Shepherdr operator`, id = the 64-byte handle}, challenge 32 random bytes base64url, timeout 300000, attestation `none` | `internal/access/manager.go:109-124`, `ceremony.go:144-235`, `types.go:84-90` | `TestInvitationReservationIsBoundedAndPasskeyPolicyIsExact`; diff: response JSON |
| AUTH-31 | pubKeyCredParams, in order: -7, -35, -36, -257, -258, -259, -37, -38, -39, -8 | go-webauthn `webauthn/registration.go` defaults | diff: response JSON |
| AUTH-32 | authenticatorSelection: residentKey `required`, requireResidentKey true, userVerification `required`; no attachment preference | `internal/access/manager.go:113-117` | same test |
| AUTH-33 | excludeCredentials = all active passkeys with their transports, left out when there are none | `internal/access/ceremony.go:144-235` | browser: trust the same device twice, see "Remove this device’s old Shepherdr passkey, then try again." |
| AUTH-34 | Sign-in and reauthentication options: challenge, timeout 300000, rpId, userVerification `required`, and no allowCredentials | `internal/access/ceremony.go:94-142` | diff: response JSON; phone: the passkey picker appears |
| AUTH-35 | No extensions are requested; outputs a browser sends anyway are dropped before checking and never stop a sign-in | `internal/access/ceremony.go:405-437`, `manager.go:118-120` | `TestPasskeySendingUnrequestedExtensionOutputsIsAccepted` |
| AUTH-36 | Client data: type `webauthn.create` or `webauthn.get`; challenge equal, compared in constant time; origin equal in scheme, host and port; `crossOrigin` true refused; `topOrigin` refused | go-webauthn `protocol/client.go`; `manager.go:110-112` | `TestPasskeyVerificationStaysExact` |
| AUTH-37 | Authenticator data: RP ID hash equal; user present and user verified both set; backed up without backup eligible refused; at least 37 bytes and nothing left over | go-webauthn `protocol/authenticator.go` | `TestPasskeyVerificationStaysExact`; fixtures per flag |
| AUTH-38 | Credential shape: `id` is unpadded base64url and equals `rawId`; type `public-key`; ID at most 1023 bytes; trailing JSON refused | go-webauthn `protocol/credential.go` | fixtures per rule |
| AUTH-39 | Registration: attested ID equals rawId; key algorithm in AUTH-31's list; EC key on its curve with full-length coordinates. Format `none` needs an empty statement; packed, tpm, android-key, android-safetynet, fido-u2f, apple and compound statements are verified if sent; unknown formats refused. No metadata lookup | go-webauthn `protocol/attestation*.go`, `protocol/webauthncose/webauthncose.go:489-562` | fixtures: none, packed self, unknown format |
| AUTH-40 | CBOR: duplicate keys, tags, indefinite lengths and nesting over the library limit refused | go-webauthn `protocol/webauthncbor/` | fixtures per rule |
| AUTH-41 | Sign-in: userHandle present and equal to the stored handle; credential known and not revoked; backup eligibility unchanged since registration; signature over authenticator data + SHA-256(client data), ECDSA in strict DER | `internal/access/manager.go:505-530`, `ceremony.go:380-403` | `TestPasskeyVerificationStaysExact` |
| AUTH-42 | Sign count: a count that does not rise does not refuse the sign-in; `cloneWarning` becomes true and stays, the stored count is kept. 0 and 0 is normal | go-webauthn `webauthn/authenticator.go`; `ceremony.go:439-483` | fixtures: 5 then 4; 0 then 0 |

### Ceremonies, invitations and limits
| ID | What must stay the same | Source | Proof |
|---|---|---|---|
| AUTH-50 | A ceremony lasts 5 min from its first begin; a retry gets a new challenge, not more time; 5 attempts at most | `internal/access/ceremony.go:19-32,337-378` | `TestCeremonyRetriesKeepOneClientDeadlineAndAttemptBound`, `TestAssertionRetryChallengeEndsAtOriginalDeadline`, `TestTrustRetryKeepsReservationAndDeadline` |
| AUTH-51 | One check at a time per ceremony; a begin can't replace one being checked; two valid finishes give one session; a canceled or late one commits nothing | `internal/access/ceremony.go:337-378,726-758` | `TestBeginCannotReplaceAnInFlightCeremony`, `TestConcurrentValidFinishesReserveOneAttemptAndIssueOneSession`, `TestExpiredInFlightCeremonyCannotDetachOrCommit` |
| AUTH-52 | Open ceremonies: sign-in 128 (the oldest not being checked is dropped), reauthentication 256, trust 32 (more are refused); outsiders filling one can't block another; one trust ceremony per browser cookie | `internal/access/ceremony.go:19-32,646-708` | `TestFullSignInPoolEvicts…`, `TestOutsidersCannotFill…`, `TestOneTrustCeremonyPerBrowserCookie` |
| AUTH-53 | Invitation: 32 random bytes as 43 characters, link `<origin>/#trust=<token>`, valid 10 min, used once; opening it reserves it for that browser for up to 5 min and not past its expiry | `internal/access/ceremony.go:144-235,579-607`, `config.go:162-164` | `TestInvitationReservationIsBoundedAndPasskeyPolicyIsExact` |
| AUTH-54 | A start-up invitation is made only with no active passkey and no invitation left; used or expired ones are removed at start | `internal/access/store.go:112-128` | `TestExpiredBootstrapIsPrunedAndReplacedOnlyOnALaterProtectedStart` |
| AUTH-55 | Limits: 32 passkeys; 32 invitations, 8 per issuer; label trimmed, 1 to 160 bytes | `internal/access/types.go:15-26`, `ceremony.go:144-150`, `manager.go:282-339` | diff: fill a state copy to each limit |
| AUTH-56 | Successful registration in one write: invitation used, passkey added, revoked records removed, existing session of that browser replaced, new session made. A credential ID already stored is refused | `internal/access/ceremony.go:485-533` | `TestRegistrationConsumesInvitationAndRotatesAnExistingSessionAtomically` |

### Sessions and cookies
| ID | What must stay the same | Source | Proof |
|---|---|---|---|
| AUTH-60 | Sessions end at creation + lifetime and are not extended by use; they survive a restart; `none` ends with the browser's cookie | `internal/access/ceremony.go:535-577`, `manager.go:486-494` | `TestFiniteAndBrowserSessionsPersistAcrossRestartWithoutSliding` |
| AUTH-61 | Expiry is looked at every 1 s and closes live connections | `internal/access/manager.go:591-629` | `TestSessionExpiryRotationCapacityAndCleanup` |
| AUTH-62 | At most 256 sessions, 32 per passkey; the oldest is dropped | `internal/access/ceremony.go:535-630` | `TestSessionCapacityEvictsOnlyTargetWhenBothLimitsAreReached` |
| AUTH-63 | Session cookie `__Host-shepherdr_session=…; Path=/; Expires=…; Max-Age=…; HttpOnly; Secure; SameSite=Strict`, no Domain, times counted from issue; lifetime `none` leaves out Expires and Max-Age | `internal/server/auth.go:16-22,327-336` | `TestAccessCookiesAreHostOnlyStrictAndUseIssuanceLifetime` |
| AUTH-64 | Ceremony cookies `__Host-shepherdr_ceremony_signin`, `_trust`, `_reauth`, same flags, Max-Age = time left, at least 1. Kept after a retryable failure, deleted on success or final failure | `internal/server/auth.go:295-325` | `TestCeremonyFinishCookieSurvivesRetryAndClearsOnTerminalOrSuccess` |
| AUTH-65 | Deletion: empty value, `Expires=Thu, 01 Jan 1970 00:00:01 GMT; Max-Age=0`, same flags | `internal/server/auth.go:314-343` | diff: Set-Cookie after sign-out |
| AUTH-66 | Creating an invitation and revoking need a session made or reauthenticated in the last 5 min, by its own passkey; reauthentication replaces the session and cookie | `internal/access/ceremony.go:266-289,439-483`, `manager.go:282-357` | browser: wait 5 min, press Trust another device |

### HTTP answers
| ID | What must stay the same | Source | Proof |
|---|---|---|---|
| AUTH-70 | Bodies: at most 128 KiB, one JSON object, unknown fields refused; else 400 `{"error":"This request could not be completed."}` | `internal/server/auth.go:258-285` | diff: 129 KiB, extra field, two objects |
| AUTH-71 | Success bodies: `{"signed_in":true}`, `{"trusted":true}`, `{"verified":true}`, `{"signed_out":true}`, `{"revoked":true}`; all with no-store | `internal/server/auth.go:37-256,349-354` | diff: compare bytes |
| AUTH-72 | Refusals: 503 `Sign in is not available. Try again.`; 400 `This invitation can't be used. Create a new invitation on the machine running Shepherdr or from a trusted device.`; 401 `Sign in again.`; 428 `Use a passkey before creating an invitation.` and `Use a passkey before revoking this trusted sign-in.`; 409 `An invitation could not be created.`, the final-sign-in message at 244, `This trusted sign-in could not be revoked.` Which check failed is never told | `internal/server/auth.go:37-256,345-347` | diff: provoke each |
| AUTH-73 | GET `/api/devices`: `{"can_revoke","current_trust_id","devices":[{"trust_id","label","created_at","last_used_at","backup_eligible","backup_state","backup_observed_at"}]}`, oldest first, revoked ones left out; can_revoke only with more than one | `internal/server/auth.go:169-185`, `internal/access/manager.go:243-280` | diff: on a copied state |
| AUTH-74 | POST `/api/devices/invitations`: `{"expires_at","link","qr"}`, qr = `data:image/png;base64,…`, square PNG, error level L, 8 px per module, 4-module border | `internal/server/auth.go:187-224` | `TestInvitationQRCodeIsAnIntrinsicSquarePNG`; phone: scan |
| AUTH-75 | Revoke ends that passkey's sessions and unused invitations, keeps its record with `revoked_at`, drops its push subscriptions, refuses the last one; revoking your own also deletes your cookie | `internal/access/manager.go:341-406`, `internal/server/auth.go:226-256` | `TestConcurrentRevocationPreservesFinalPasskeyAndResetIsScoped` |
| AUTH-76 | Reset clears passkeys, sessions and invitations and makes a new user handle; origin and lifetime stay | `internal/access/manager.go:436-466` | same test |

### Sign-in screens
| ID | What must stay the same | Source | Proof |
|---|---|---|---|
| AUTH-80 | On load the page asks GET `/api/devices`: 200 protected, 401 signed out, 404 sign-in off, anything else unavailable and tried again. A 401 counts only if a second look, once no other tab is finishing a passkey check, says so too (ODD-81) | `web/src/access.ts:94-140` | access.test.ts "access probe distinguishes protected, signed-out, and sign-in-off modes" |
| AUTH-81 | An invitation fragment is exactly one `trust` with 43 of `A-Za-z0-9_-`; it is removed from the address and history entry at once, also when the hash changes later. Any other `trust` fragment shows only the unusable-invitation message | `web/src/access.ts:36-82`, `web/src/main.ts:182-191,891-906` | access.test.ts "invitation fragments accept only one exact bearer shape"; browser: check the address bar |
| AUTH-82 | All sign-in and trust screen texts in access.ts:36-282 word for word, among them `Connecting`, `Sign in`, `Use your passkey to open Shepherdr.`, `Waiting for your passkey…`, `Trust this device`, `Give this device a name`, `Passkey not created. Try again.` | `web/src/access.ts:36-282` | "sign-in, trust labeling, and unusable invitations use the approved small screens" |
| AUTH-83 | The name field is required, max 160, autocomplete off, filled with one of 7 names by platform; an empty name never starts the passkey step | `web/src/access.ts:83-92,150-200` | "Trust requires a human label before beginning the passkey ceremony" |
| AUTH-84 | Canceling the passkey prompt keeps the invitation for another try; a server refusal removes it; an existing passkey gives its own message | `web/src/access.ts:180-282` | "Trust keeps local passkey cancellation retryable but removes a server-rejected invitation" |
| AUTH-85 | Signing out or losing the session clears what the page showed and the hash, then shows sign-in; a failed sign-out says so and stays | `web/src/main.ts:863-889`, `web/src/access.ts:284-410` | "Sign out stays truthful on failure and closes only after confirmation" |
| AUTH-86 | Access screens fill 100dvh with safe-area padding; name field at least 48 px high | `web/src/style.css:107-250` | phone: sign in with a notch and the keyboard open |

### Devices in Settings
| ID | What must stay the same | Source | Proof |
|---|---|---|---|
| AUTH-90 | All texts in the Devices section word for word (sync note, `Last used`, last reported backup line, last sign-in note, `Trust another device`, `Sign out`, confirm and result messages); times in the browser's language and time zone | `web/src/access.ts:284-410,554-561` | "Devices confines hostile labels and omits Revoke for the final trusted sign-in" |
| AUTH-91 | Labels are shown as text, never as markup. Revoke shows only when can_revoke, and asks first | `web/src/access.ts:284-410` | same test; "Devices offers Revoke only when another trusted sign-in remains" |
| AUTH-92 | Invitation view: Copy link, expiry, and a 320×320 image with alt `Invitation QR code` | `web/src/access.ts:370-400` | "browser invitations render a square image QR" |
| AUTH-93 | A 428 asks for the passkey and repeats the action once; the session swap does not show the signed-out screen | `web/src/access.ts:340-436` | browser: revoke with a session older than 5 min |
| AUTH-94 | Sign-in off: Home says `Sign-in is off` and Settings has no Devices section | `web/src/main.ts`, `web/src/notifications.ts` | notifications.test.ts "Devices is reached inside Settings only when sign-in is protected" |

## PUSH Notifications

### Keys and store
| ID | What must stay the same | Source | Proof |
|---|---|---|---|
| PUSH-01 | vapid-contact: `mailto:` with one plain address and no `?` or `#`, or an HTTPS address without user or fragment; at most 2048; 3 refusal messages word for word | `internal/notifications/store.go:125-145` | `TestValidateContactRequiresRealMailtoOrHTTPSURI` |
| PUSH-02 | `<config>/shepherdr/notifications.json`, 0600 in a 0700 folder, same owner, link and symlink rules as AUTH-11, one shared message at 592; written via `.notifications-*`, fsync, rename | `internal/notifications/store.go:42-48,541-642` | `TestStoreRefusesLinksAndUnsafeModesWithoutChangingThem` |
| PUSH-03 | JSON: `version` 3, `vapid_contact`, `vapid_private_key` (32 bytes), `vapid_public_key` (65 bytes), both base64url without padding, `subscriptions` [{`endpoint`, `expiration_time`?, `keys` {`auth`, `p256dh`}, `events`, `trust_id`?}] | `internal/notifications/store.go:26-32`, `types.go:125-136` | diff: open and rewrite the same copy, byte compare |
| PUSH-04 | Versions 1 and 2 are read and rewritten as 3 with both trusted sign-in choices on | `internal/notifications/store.go:50-119,432-461` | `TestExistingSubscriptionsAndOlderSettingsEnableAccessChanges` |
| PUSH-05 | No file and no contact: not set up. No file and a contact: new P-256 keys. A new contact keeps keys and subscriptions | `internal/notifications/store.go:50-119` | `TestStorePersistsContactKeysAndIndependentBrowserSettings` |
| PUSH-06 | Over 1 MiB, unknown field, bad key, keys that don't match, repeated endpoint or over 256 subscriptions: notifications off, file untouched until reset | `internal/notifications/store.go:432-539` | `TestCorruptStoreStaysUnavailableUntilReset`, `TestInvalidPrivateScalarDisablesStoreWithoutPanicking` |
| PUSH-07 | Reset removes the state file and leftover `.notifications-<1 to 10 digits>` files with private modes, nothing else | `internal/notifications/store.go:391-430` | `TestResetRemovesOnlyStateAndRecognizedTemporaryResidue` |
| PUSH-08 | 21 event booleans in the order of types.go:25-52. On for a new browser: blocked, error, done, trusted_sign_in_added, trusted_sign_in_removed, ticket_for_you, ticket_assigned, ticket_stopped. Left out of a request or old file: the ones named in types.go:61-123 read as on, others off; unknown names refused | `internal/notifications/types.go:25-123` | `TestDefaultSelectionsIncludeAccessChanges`, `TestTicketSettingsFromBeforeTicketsReadAsTheDefaults` |

### Endpoint rules and owners
| ID | What must stay the same | Source | Proof |
|---|---|---|---|
| PUSH-15 | Endpoint: at most 2048 bytes, https, no user or fragment, query at most 1024; `auth` 16 bytes, `p256dh` a 65-byte point on P-256; both accepted with or without base64 padding | `internal/notifications/endpoint.go:30-42`, `store.go:508-539` | `TestEndpointValidationRequiresStrictHTTPSShapeAndResolution`, `TestManagerSaveRequiresStrictSubscriptionAndPublicResolution` |
| PUSH-16 | On save the name is resolved within 4 s; if any address is not public the save is refused. Block list as at 83-122: IPv6 only from 2000::/3, NAT64 checked by its inner IPv4 | `internal/notifications/endpoint.go:44-148` | `TestEndpointValidationRejectsAnyNonPublicDNSAnswer`, `TestPublicRoutabilityRejectsSpecialPurposeRegistries` |
| PUSH-17 | Each send resolves and checks again and connects to that very address | `internal/notifications/endpoint.go:150-177` | `TestPinnedDialerRechecksPublicRoutabilityBeforeConnecting` |
| PUSH-18 | Protected: a subscription belongs to the passkey that saved it. Another passkey reads the defaults as off, can't save over it, and removing it changes nothing | `internal/notifications/store.go:185-319` | `TestProtectedMigrationOwnershipAndResetPreserveVAPIDIdentity` |
| PUSH-19 | A protected start drops subscriptions without an active owner | `internal/notifications/store.go:233-256` | same test |
| PUSH-20 | The owner is checked again right before each send; revoke waits for a send already under way and stops later ones | `internal/notifications/manager.go:247-296` | `TestProtectedDeliveryRechecksOwnerAtTheSendCutoff`, `TestProtectedRevocationWaitsForPreCutoffPushAndPreventsANewSend` |

### Notification requests
| ID | What must stay the same | Source | Proof |
|---|---|---|---|
| PUSH-25 | config answers `{"contact"?,"public_key"?,"setup"}`, or 503 `{"setup":false,"unavailable":true}`; never keys or subscriptions | `internal/server/notifications.go:24-42` | `TestNotificationRoutesRequireStrictSameOriginJSONAndExposeNoSecrets` |
| PUSH-26 | read `{endpoint}` gives `{"enabled","events"}`; save `{events, subscription{endpoint, expirationTime, keys}}` gives `{"enabled":true,"events"}`; DELETE `{endpoint}` gives `{"enabled":false}` | `internal/server/notifications.go:44-134` | `TestNotificationSettingsReadDefaultsAndRemoveOnlyExactBrowser` |
| PUSH-27 | Bodies at most 16 KiB, strict JSON; every failure 400 `{"error":"The notification request could not be completed."}`, 401 without a session; no-store | `internal/server/notifications.go:136-168` | diff: provoke each |

### Sending
| ID | What must stay the same | Source | Proof |
|---|---|---|---|
| PUSH-30 | Encryption `aes128gcm` (RFC 8291/8188): new P-256 key and 16-byte salt per message, record size 4096, padded to the full record | `internal/notifications/sender.go:71-104`; webpush-go v1.4.0 | browser: a real push arrives on Chrome, Firefox and iPhone; fixture: decrypt with a known key |
| PUSH-31 | POST with `Content-Encoding: aes128gcm`, `Content-Type: application/octet-stream`, `TTL: 300`; no Topic, no Urgency | `internal/notifications/sender.go:17-24,71-104` | `TestWebPushSendIsSingleBoundedAttemptWithFiveMinuteTTL` |
| PUSH-32 | `Authorization: vapid t=<JWT>, k=<public key>`; JWT ES256 with aud = scheme and host of the endpoint, exp = now + 12 h, sub = contact with one `mailto:` | `internal/notifications/sender.go:71-104,155-157` | same test; fixture: read the JWT |
| PUSH-33 | One attempt, 8 s in all; connect, TLS and answer headers 5 s each; no proxy, no redirects, HTTP/1.1, connection not reused | `internal/notifications/sender.go:41-104` | `TestOutboundTransportCannotMultiplexOrReusePushRequests` |
| PUSH-34 | Payload at most 2 KiB, request at most 8 KiB, answer headers at most 16 KiB, 4 KiB of the answer body read | `internal/notifications/sender.go:17-24,106-115` | `TestWebPushSendIsSingleBoundedAttemptWithFiveMinuteTTL` |
| PUSH-35 | Any 2xx is accepted; 404 and 410 remove the subscription; anything else is logged and the subscription stays | `internal/notifications/sender.go:71-104`, `manager.go:247-296` | `TestManagerRemovesSubscriptionOnlyAfterDefinitiveGone` |
| PUSH-36 | 32 notices wait at most, 2 are sent at a time; past that the notice is dropped with an INFO line. Log texts and fields word for word, never endpoint, keys or push body | `internal/notifications/manager.go:15-19,217-322` | `TestDeliveryDiagnosticsReportStatusFieldsWithoutPrivateData`, `TestNotificationLifecycleDiagnosticsRespectLogLevel` |
| PUSH-37 | Payload fields in order: destination, herdr?, kind, name?, trust_label?, workspace_name?, other_terminals?, pane_id?, status?, terminal_id?, ticket?, ticket_kind? | `internal/notifications/sender.go:117-153` | `TestPayloadsCarryOnlyWorkspaceDisplayNameAndExactDestinationFields` |

### When a notice is sent
| ID | What must stay the same | Source | Proof |
|---|---|---|---|
| PUSH-45 | The first read of a Herdr, and the first after a break, send nothing | `internal/notifications/types.go:208-240` | `TestSnapshotEvaluatorUsesOnlyContiguousCompleteDifferences` |
| PUSH-46 | A status notice needs the same pane and terminal ID with an agent in both reads and a changed status; a new agent sends nothing | `internal/notifications/types.go:213-290` | `TestSnapshotEvaluatorDoesNotTreatNewAgentAsTransition` |
| PUSH-47 | Workspaces opened between two reads make one notice, closed ones another; the name shows only when it was exactly one | `internal/notifications/types.go:213-329` | `TestSnapshotEvaluatorEmitsOneNamedWorkspaceLifecyclePairAcrossSilentBaselines` |
| PUSH-48 | Herdr TUI and Herdr Core are compared separately; Core notices carry `herdr":"core"`, and other_terminals for a terminal in no space | `internal/notifications/manager.go:59-78`, `types.go:213-322` | `TestEachHerdrIsComparedOnlyWithItself`, `TestStatusNoticesMarkHerdrAppTerminalsInNoSpace` |
| PUSH-49 | Status destination `/#terminal=<pane>&terminal_id=<id>&herdr=<tui\|core>`, form-escaped (space as `+`) | `internal/notifications/types.go:213-290` | `TestPayloadsCarry…`; fixture: pane ID with a space and `&` |
| PUSH-50 | Names: a workspace name over 160 characters is left out; a name the person gave (pane, else tab; Core tab only) is used unless all digits, cut to 59 + `…` past 60. Control, format and direction characters removed, spaces folded | `internal/notifications/types.go:324-388` | `TestNotificationWorkspaceNameUsesOnlyShortNonBlankDisplayText`, `TestNotificationWorkspaceNameAndTrustLabelDropControlAndBidiCharacters`, `TestStatusNoticesAddOnlyANameThePersonGave` |
| PUSH-51 | Trusted sign-in added or removed: label only; the removed passkey's own browsers get none | `internal/notifications/manager.go:167-208,324-337` | `TestAccessChangeNotificationsUseLabelsAndExcludeRemovedTrust` |
| PUSH-52 | File shared: one notice per share command, off at first, never the file names; opens `/#shared` or `/#shared&herdr=…&source=…` | `internal/notifications/types.go:286-322` | `TestFileSharedStartsOffAndNamesThePlaceNotTheFiles` |
| PUSH-53 | Tickets: not for the person's own changes; one notice per browser, for the first kind it chose in the order for_you, assigned, commented, created, open, started, paused, finished, dropped; stopped alone; no agent text; opens `/#ticket=N` | `internal/notifications/tickets.go:15-139` | `TestTicketNoticesGoOnceToWhoChoseThemWithoutAgentText`, `TestATicketThatStopsWakingAgentsIsOneNotice` |
| PUSH-54 | At most one ticket notice a minute per browser and ticket, except for_you, assigned, created and stopped; a failed send doesn't count | `internal/notifications/tickets.go:141-181` | `TestTicketNoticesGoOnceToWhoChoseThemWithoutAgentText` |

### Service worker
| ID | What must stay the same | Source | Proof |
|---|---|---|---|
| PUSH-60 | Served at `/service-worker.js`, scope `/`; a new version takes over at once; each page load asks for an update. Existing subscriptions keep working after the change | `web/src/service-worker.js:1-9`, `web/src/notifications.ts` | phone: enable on the old program, swap, receive a push without touching Settings |
| PUSH-61 | Every push shows a notice (title, body, icon and badge `/icon-192.png`, no tag, so notices don't replace each other). Unreadable or unknown ones show `Shepherdr` / `A workspace changed.` and open `/` | `web/src/service-worker.js:11-25,183-185` | notifications.test.ts "push worker shows plain workspace names and safely handles payload fallback" |
| PUSH-62 | Status titles and bodies word for word: `Agent is blocked`, `Agent status is error`, `Agent is done`, `Agent is idle`, `Agent status is unknown`, `Agent is working`, or `<name> is <status>`; body = workspace name, or the generic sentence under title `Shepherdr` | `web/src/service-worker.js:70-96` | "named status pushes use exact Herdr status titles and workspace bodies", "status pushes lead with a name the person gave, for every status and both Herdrs" |
| PUSH-63 | Workspace, trusted sign-in, file and ticket texts at 34-135 word for word; Core says space, TUI workspace, and a Core terminal in no space says terminal | `web/src/service-worker.js:34-135` | "with the Herdr app, pushes say space and error uses the blocked wording", "a ticket notice says what happened by number and opens that ticket" |
| PUSH-64 | A destination is used only when same-origin, path `/`, at most 1200 characters, and matching the pane, terminal and Herdr in the payload; IDs at most 512, names at most 60; `error` only for Core | `web/src/service-worker.js:137-212` | "invalid lifecycle destinations keep generic copy and do not expose workspace names", "a status push opens only a link to the same Herdr" |
| PUSH-65 | A tap closes the notice and opens a new window at the exact address, never reusing an open Home | `web/src/service-worker.js:27-32` | "status click opens the exact terminal URL instead of reusing same-origin Home" |

### Settings and invitation
| ID | What must stay the same | Source | Proof |
|---|---|---|---|
| PUSH-70 | The invitation (`Stay close to the work`, aria-label `Notifications invitation`) shows only when set up, supported, permission not asked yet, not dismissed, and not in an iPhone browser tab. Not now is kept in localStorage `shepherdr.notifications.not-now` = `1` | `web/src/notifications.ts:72,98-190` | "missing local setup hides the invitation…", "first eligible invitation remembers Not now locally" |
| PUSH-71 | Permission is asked only by an explicit tap, never on opening Settings; denied shows browser guidance | `web/src/notifications.ts:196-500` | "explicit enable tap requests permission and saves blocked and done defaults", "denied permission shows browser guidance without subscribing" |
| PUSH-72 | Turning on reuses a subscription the server knows, else unsubscribes the stale one, subscribes with `userVisibleOnly` and the server's public key, and saves; if saving fails it unsubscribes | `web/src/notifications.ts:196-500,859-897` | browser: reset keys, turn on again |
| PUSH-73 | Settings is a `dialog` with aria-modal, labelled by `settings-title`; focus goes in and returns to the button; Escape, Close and a tap outside close it; the page beneath is inert | `web/src/notifications.ts:500-625`, `web/src/settings-action.ts:1-30` | browser: keyboard only; phone: screen reader |
| PUSH-74 | Sections in order: Notifications, Tickets (with tickets), Terminal (touch only), Devices (sign-in on), For your agents; folding buttons with aria-expanded and aria-controls, all closed each time it opens | `web/src/notifications.ts:500-740` | "every setting is in a folding section, closed at first and again after Settings closes" |
| PUSH-75 | A second tap within 600 ms of folding a section presses nothing; scroll position is kept; a box being saved keeps focus and doesn't change twice | `web/src/notifications.ts:570-745` | "the rest of a double tap on a section of Settings presses nothing that moved under the finger", "the box of Wake watching agents keeps the focus while it is saved…" |
| PUSH-76 | Choice labels at 748-776 word for word under `Notify me when` and `Notify me when a ticket is`; Core only says space, both name both; `error` shows only with Core, and a hidden choice keeps its value on save | `web/src/notifications.ts:748-857` | "with only Herdr Core, settings say space…", "with only the Herdr TUI, or neither…", "ticket choices have their own group…" |
| PUSH-77 | Save results are announced in a `role="status"` region; all texts in notifications.ts word for word | `web/src/notifications.ts:196-745` | phone: screen reader reads the result |
| PUSH-78 | Settings button 44×44 with aria-label `Settings`; rows 44 px, toggles 48 px; safe areas and 100dvh; stacked under 520 px; no motion with reduced motion | `web/src/style.css:107-250,1441-1685,1898`, `web/src/settings-action.ts` | "Home keeps its icon-only Settings action below the connection indicator"; phone: portrait and landscape |

## REL Release files

### Artefacts
| ID | What must stay the same | Source | Proof |
|---|---|---|---|
| REL-01 | Targets: linux/amd64, linux/arm64, darwin/amd64, darwin/arm64, each built and tried on its own kind of machine | `.github/workflows/release.yml:61-100` | release run: four archives |
| REL-02 | `shepherdr_<version without v>_<os>_<arch>.tar.gz` holds one folder of the same name with exactly shepherdr (executable), README.md, CHANGELOG.md, LICENSE; no links | `.github/workflows/release.yml:197-214` | release run: list each archive |
| REL-03 | `shepherdr_<version>_checksums.txt`: `<sha256>  <file name>` per archive, sorted by name. The README install command reads this file and expects `<archive without .tar.gz>/shepherdr` | `.github/workflows/release.yml:527-538`, `README.md` | run the README command against a draft's files |
| REL-04 | `--version` in the archive prints `shepherdr <tag>`, with the `v` | `.github/workflows/release.yml:174-181` | release run |
| REL-05 | One file that needs nothing else installed: no shared C library, page files inside | `.github/workflows/release.yml:165-181` | run on a bare container of another distribution |

### Checks and publishing
| ID | What must stay the same | Source | Proof |
|---|---|---|---|
| REL-08 | Started by hand with a tag and full commit; stops unless tag = commit = origin/master and the tree is clean | `.github/workflows/release.yml:1-56` | release run with a wrong commit |
| REL-09 | The program itself records compiler version, target, commit and an unmodified tree, and the run checks them. A new language needs an equal record | `.github/workflows/release.yml:183-195` | release run |
| REL-10 | Real start on each target with Herdr 0.9.5 and herdr-core 0.1.23, once with sign-in off and once protected; TERM ends it with exit 0 within 15 s | `.github/workflows/release.yml:216-477` | release run |
| REL-11 | Before building: known-vulnerability check, web tests, type check, and `web/dist` equal to a fresh build | `.github/workflows/release.yml:143-163` | release run |
| REL-12 | Build provenance is attested for every file | `.github/workflows/release.yml:564-567` | `gh attestation verify` on a draft file |
| REL-13 | Only a draft is made, named `Shepherdr <tag>`, text = that version's CHANGELOG section; a published release is never touched; a target that failed is left out and named | `.github/workflows/release.yml:529-560,569-689` | release run |

## Hazards: what the Go or TypeScript version gives for free
- Strict JSON (`internal/server/auth.go:258-275`, `internal/server/notifications.go:136-155`, both `readState`): Go matches field names without regard to case, lets the last duplicate win, accepts `null` as an empty object, replaces invalid UTF-8.
- JSON output (`internal/server/auth.go:349-354`, `access_boundary.go:243-248`, stores): Go writes `<`, `>`, `&`, U+2028 and U+2029 as `\u…`, and the encoder adds a newline.
- Times (`internal/access/types.go:28-67`): RFC3339Nano drops trailing zeros; the state rules compare exact nanoseconds.
- `credential` JSON (`internal/access/types.go:46`): go-webauthn has its own reader, so the strict unknown-field rule stops there, and old records are moved over in silence.
- Public keys (`internal/access/ceremony.go:405-418`): stored after being re-encoded as canonical CBOR, not as sent.
- Passkey checks (`internal/access/ceremony.go:380-418`): all of AUTH-31 and AUTH-36 to AUTH-42 lives in go-webauthn, including attestation formats nobody asked for.
- RP ID (`internal/access/manager.go:110`): the library adds its own name rules at start-up.
- Routing (`internal/server/server.go:120-168`): Go's ServeMux gives HEAD for GET, 405 with Allow, and 307 for unclean paths (`//`, `/../`); the boundary sees the decoded path before that.
- Host and Origin (`internal/server/access_boundary.go:70-146`): net/http refuses a missing or repeated Host with 400, moves Host out of the headers, and keeps repeated Origin headers apart.
- Cookies (`internal/server/auth.go:287-343`): the first cookie of a name wins; SetCookie fixes the attribute order and date form.
- Body limits (`internal/server/auth.go:258-285`): MaxBytesReader also closes the connection after an oversized body.
- `http.Error` (`internal/server/server.go:207-262,524-551`): sets `text/plain; charset=utf-8` and nosniff and adds a newline; Date and Content-Length come from the server.
- File types (`internal/server/server.go:538-550`): Go reads the machine's type table (shared-mime-info or `/etc/mime.types`) at run time; without it `.woff2` falls back to sniffing.
- WebSocket (`internal/server/server.go:361-502`): gorilla checks masking, control frame size, UTF-8 in close frames and answers pings and closes on its own.
- Header time (`main.go:428-432`): slow-header protection, chunked bodies, `Expect: 100-continue` and keep-alive are all net/http.
- Flags (`main.go:62-90`): syntax, sorted usage, quoted defaults and exit codes 0 and 2 come from package flag.
- Log quoting (`main.go:227`): slog's rule for when a value is quoted; the crash line uses another format (CLI-02).
- Temp names (`internal/notifications/store.go:414-430`): reset recognises only the digit suffix os.CreateTemp makes.
- Push sending (`internal/notifications/sender.go:41-104`): encryption, padding, JWT and header form are webpush-go; TLS checks, name resolution and no-proxy are net/http.
- Text cleaning (`internal/notifications/types.go:365-388`): Go's Unicode tables; the service worker repeats it with JS classes, and lengths differ (Go characters, JS UTF-16 units).
- Destinations (`internal/notifications/types.go:213-322`): url.QueryEscape writes a space as `+`; the page reads it with URLSearchParams.
- Secret comparison (`internal/access/`): constant-time compares and crypto/rand; a failing random source stops the program.
- QR images (`internal/server/auth.go:217-224`, `main.go:754-759`): rsc.io/qr and qrterminal choose version, mask and border.
- Page (`web/src/access.ts:439-561`): browsers give ArrayBuffers that the page itself turns into base64url JSON; `toLocaleString` gives the time format.

