# Mobile terminal file uploads architecture

Status: implemented and accepted technical direction

Approved: 2026-08-23

Date: 2026-08-23

Current amendment, 2026-11-03: at the human's request for larger sends, such as a decent-sized video, file sends stream instead of using base64 JSON, the default limit is 1 GiB, and the body times and Herdr reply bound are flags. The sections below state the current rules.

Earlier amendments, 2026-09-13 and 2026-09-17: the [accepted mobile Terminal direction](mobile-terminal-shared-trial-proposal.md#accepted-behavior) supersedes this document's release-after-phone-batch rules and Reader-only interface scope. Mobile uploads now forward through the retained controller: Reader Send submits, while the full-terminal files-only panel inserts paths without Enter. Storage, cleanup, limits, recognized-agent gating, and access rules below remain applicable. Earlier version references record the original evidence; the current minimum is Herdr 0.9.0 and validated versions are 0.9.0–0.9.5, with best-effort warnings for newer or unknown versions.

This direction records the implemented file-send behavior within the current Terminal and access architecture. `docs/mobile-terminal-attachments-discovery.md` remains historical pre-implementation evidence. Shepherdr sends local paths through Terminal and does not claim delivery to a model or that an agent read a file. It does not add another agent runtime.

## Decision status and scope

The human has approved these inputs:

- Upload/send and workspace cleanup are the only coordinated operations. Association, synchronization, storage, and cleanup are workspace-scoped by exact Herdr workspace ID.
- File sends stream their bytes (amended 2026-11-03; originally base64 JSON). One configurable total file-bytes limit applies per send: 1 GiB by default (originally 50 MiB), with an explicit no-limit setting.
- Cleanup is best effort. Files remain until the exact workspace is observed deleted; agent exit, replacement, status change, reconnect, or a topology gap does not clean them.
- One owner-only directory belongs to each associated workspace. Shepherdr and the Herdr agents are assumed to use the same operating-system account.
- The mobile composer permits file-only sends and shows compact pending attachment cards in a horizontal strip. Selected images may have scoped browser-local thumbnails.
- Files are staged on the machine running Shepherdr. Shepherdr sends their absolute local paths as terminal text and makes no provider-native attachment or agent-read claim.

This document does not reopen those decisions. The implemented operator settings are `-upload-parent`, `-upload-limit` and `-upload-min-rate`; the exact route, state, and interface behavior below describe the current product.

## Architecture

One small upload manager runs in the existing Shepherdr process. Its lookup atomically returns one stable gate object for each exact Herdr workspace ID; that object remains in the manager for the process lifetime. A nullable association beneath the gate links the workspace to its directory. Cleanup may clear that association but never replaces or removes the gate. The durable side is a small owner-only association file mapping the ID to one exact absolute directory and its random ownership value. There is no agent record, agent epoch, topology generation, per-agent directory, global queue, quota service, cleanup worker, or durable browser draft.

The design relies narrowly on the current product's one configured Herdr session and that session's opaque workspace IDs. Across supported Herdr 0.8.0 through 0.8.2 releases, workspace IDs are the best confirmed handle in this scope, but no durable Herdr server/session generation identity is confirmed. The implementation assumes an ID restored or returned by that one configured session continues to identify the same workspace for association purposes. It does not generalize the record across Herdr sessions or invent generation machinery. If that assumption later proves false, durable reuse needs a new human-approved design.

## The two coordinated operations

### Upload and send

Sends share their workspace's gate, and cleanup holds it alone, so a workspace's folder is never removed while a send uses it. Sends, to one workspace or several, stage and forward concurrently without a global admission scheduler, and one long send never holds up another. Each file is written to its staged path as its bytes arrive, so no send holds a whole file in memory and memory stays flat with any number of sends.

1. Resolve the exact current workspace, tab, pane, terminal, and recognized-agent observation from a complete truthful Herdr state. Atomically look up the stable workspace gate, then find or lazily create its association while holding it.
2. After obtaining the gate, read/check current complete Herdr state again. The exact workspace and target terminal must still exist and that terminal must currently show a coherent Herdr-recognized agent. Otherwise fail before creating a directory or file.
3. Verify or create the owned workspace directory, reserve safe final names, and stage all request files while holding the gate, writing each one as its bytes arrive. Any normal validation or write failure attempts to remove everything newly created by that request and sends no terminal input.
4. Immediately before forwarding, revalidate the same exact workspace, pane, terminal, and recognized-agent presence. If any no longer matches, send nothing and best-effort roll back the request files.
5. Build the server-derived file-list prefix and pass one batch to the shared Terminal send primitive described below. Hold the workspace gate through its definite or unknown result.

The gate controls Shepherdr's upload and cleanup work only. It cannot prevent Herdr or another operator from deleting the workspace, changing the terminal, or ending the agent. If external deletion occurs while an upload holds the gate, cleanup begins after a complete Herdr state reports the absence, stops the upload if it has not yet forwarded, waits for it to end, and deletes afterward. The accepted final validation-to-terminal-write race remains; no agent lifecycle model is added to disguise it.

### Workspace cleanup

Workspace closure, whether initiated through Shepherdr or observed from outside, has the same result. One present-to-absent transition in a complete truthful state triggers one cleanup call after the projector/snapshot callback has returned and the complete state is available to Home and notifications. Cleanup therefore cannot wait on an upload inside that callback. The call stops any upload/send that has not yet forwarded, obtains the stable workspace gate once each has ended, verifies the durable record and marker, best-effort deletes the exact owned directory, and clears only the association after successful deletion. Absence of an already deleted directory counts as successful cleanup; the gate remains available for the process lifetime.

A cleanup error is logged and the association remains, so a later startup can try that exact record again. The failure does not disable uploads for other workspaces and does not create a global unsafe state. This is one bounded call handed off outside projection, not a scheduler or durable worker. There are no cleanup timers, retry loops, quarantine, background sweepers, or promises of immediate external deletion detection.

At startup, Shepherdr loads the small association file and obtains the first current complete workspace set from its configured Herdr session. A record whose exact workspace is absent gets the same best-effort cleanup operation. A present workspace may reuse its directory only after record and marker verification. If Herdr is unavailable, no cleanup conclusion is drawn from absence of data; reconciliation waits for a complete state, and file sending is unavailable because no current recognized agent can be established.

With the Herdr app, a missing or empty layout never counts as closing a space, because it can't be told from a lost one. So after the last space closes, its files stay until a new space opens (accepted by the human 2026-12-25).

The state is written with the existing owner-only local-state discipline and atomic replacement. Catastrophic crashes can still leave an unrecorded directory or a partially completed rollback. Those orphans are accepted; Shepherdr does not scan the platform temporary directory to find them, and the platform may clear them on reboot. This is intentionally not crash-perfect cleanup.

## Directory, linkage, and filenames

The configured upload root is a parent directory and defaults to the platform temporary directory, normally `/tmp` on Linux. A short common path is:

    <upload-root>/shepherdr-<safe-workspace-label>-<random>/
      .shepherdr-upload
      <safe recognizable filename>

The directory is `0700`; its marker and uploaded files are `0600`. The marker and durable record both contain the random ownership value and exact workspace ID, and the record contains the exact absolute directory. All must match before reuse or deletion. A label or pathname is never ownership.

Create a candidate directory exclusively. If it already exists, is unowned, has a missing or mismatched marker, or is not the expected owner-only directory, never take it over or delete it; choose another random suffix and persist the new exact association. A missing recorded directory may be replaced with a newly owned candidate. A workspace rename does not move its established directory. Label collisions are harmless because the suffix and exact association differ.

Derive each basename from the browser-supplied final name, never by joining a supplied path. Remove path components, line breaks, controls, path traversal, and reserved marker names, and the characters a shell could act on: `$`, backtick, `;`, `|`, `&`, `<`, `>`, parentheses, quotes and `!`. Retain ordinary readable characters, Unicode, spaces, dots, dashes, and underscores. The pasted text format stays the same, and a pasted path runs nothing even if a shell reads it instead of the agent. An empty result becomes `file`. Resolve conflicts exclusively as `name.ext`, `name (1).ext`, `name (2).ext`, and so on; only these conflict suffixes add parentheses. The bytes remain opaque: Shepherdr does not sniff, parse, execute, or rewrite content based on name, MIME, or extension.

File creation and deletion stay beneath the verified directory and do not follow symbolic links or use non-regular entries as upload files. Normal request rollback is best effort; failure is logged without claiming the bytes were removed. Owner-only access assumes Shepherdr and the agent run as the same trusted OS account. A different-account deployment requires separate approved architecture rather than broader modes.

## File send route, limit, and access boundary

One exact `application/octet-stream` mutation carries one request line, then the file bytes. The request line is a JSON object with the exact Terminal target, optional person text, and each file's untrusted name and byte size, ended by a newline. Each listed file's bytes follow in order, with nothing after the last. Unknown fields, a missing newline, a negative size, an empty file list, a body that ends early, and bytes past the listed files are refused, and the request's files are removed. The browser builds the body from the chosen files themselves, so it streams them without reading them into memory. The one configurable limit is the sum of file bytes in that send:

- default: 1 GiB;
- explicit no-limit setting: no Shepherdr file-byte ceiling for that request.

There is no separate per-file limit, file-count limit, active-storage quota, hard ceiling, or admission scheduler. The limit is checked against the listed sizes before any file byte is written, and each file is written only up to its listed size. Finite mode allows the request line 1 MiB for target fields, person text, filenames and structure; a longer one is refused as too large. Staged files live under `-upload-parent`, which defaults to the system temp directory and may be RAM-backed, so a large limit also needs room there.

A file send's body has 30 seconds to start and must then keep arriving at the minimum rate on average, 8 KiB per second by default (`-upload-min-rate`); a slower body is cut off, nothing is sent, and its partial files are removed. `none` turns this pace off, and the body may then take any time. Every other request body has 30 seconds (`-request-body-time`). Tests may configure a tiny limit; they need not send 1 GiB.

With no limit, neither the file bytes nor the request line are bounded. The operator explicitly accepts that a request may use large temporary storage, transfer time, or all available disk. Ordinary filesystem, proxy, or operating-system failures remain possible and are reported as failures; this setting does not create a storage manager.

The route is listed exactly in the deny-by-default route inventory. It requires exactly `Content-Type: application/octet-stream`, applicable body handling, and the existing mode-specific access rules. Like JSON, that type is one a page on another site can't send without asking first, so the route keeps the protection the JSON type gave it:

- In protected mode, exact canonical Host and Origin, a valid session, and current route rules apply. Reuse the existing `SessionLease` and runtime cancellation semantics without another auth lifecycle. Body handling, staging, Terminal work, and rollback use the lease's runtime context. Revocation removes authority and cancels that context immediately, then waits for the handler to notice cancellation, stop or classify any possible forwarding, best-effort roll back when appropriate, and release the lease. The handler performs the existing pre-forward authority/cancellation check; a possible post-forward cancellation remains unknown rather than becoming success.
- In `-no-sign-in` mode there is no authenticated session, credential owner, or protected-session lease. Every browser that can reach Shepherdr retains the approved operator authority, while the route continues to use that mode's existing Host/Origin boundary, exact classification, exact content type, target checks, and configured body handling. Do not import protected canonical-origin/session claims into this mode.

This is an application of the approved access architecture, not a new access product decision. Multipart is not part of the current direction: a page on another site can send it without asking first.

## Shared Terminal batch-send operation

The temporary-control description below is historical for mobile callers and remains relevant only to legacy HTTP requests without retained-connection fields. Current mobile forwarding and insert-versus-submit behavior follow the accepted direction linked above. In particular, mobile sends do not release control, and file insertion does not append Enter.

The current Terminal bridge and file-send route use one shared server-side batch-send operation. It receives the exact target, completed text batch, ordinary or explicitly confirmed takeover intent, request/session cancellation context, and the existing control ownership. It preserves the accepted Terminal behavior in one place:

- exact pane and terminal targeting with no fallback;
- one bracketed-paste batch followed by Enter and acknowledgement;
- ordinary control conflict and the existing confirmed **Take over and send** path;
- release after the phone batch;
- definite-pre-forward failure versus post-forward unknown outcome;
- cancellation and protected-session invalidation behavior; and
- no automatic input retry.

The upload handler does not create a second Terminal control state machine. If ordinary send meets a controller conflict, that is a definite pre-forward failure: best-effort remove this request's staged files and let the existing UI offer confirmed takeover. A confirmed retry is a new complete upload/send request. If forwarding may already have happened but acknowledgement is lost, the result is unknown and the staged files remain until workspace cleanup because the terminal may contain their paths.

For files plus text, the server constructs:

    User uploaded files:
    - <absolute path>
    - <absolute path>

    <person text>

A file-only send emits the file list without requiring person text. Before calling the primitive, validate the complete generated prefix and every final path as valid UTF-8 with no embedded line breaks, terminal controls, or bracketed-paste start/end delimiter sequence. Ordinary configured paths containing spaces and safe Unicode remain valid. Browser-supplied paths are never accepted, and the person's text continues through the current Terminal text validation and normalization.

Herdr's acknowledgement proves only that terminal input was forwarded. The recognized agent can exit between the final check and write while the terminal remains. Shepherdr does not claim atomic agent delivery, native attachment delivery, or that an agent/provider/model read a file.

## Mobile interface and honest failures

This subsection describes Reader's composer. The accepted full-terminal files-only panel is specified in the amendment above; it keeps the Reader text draft separate.

The phone command is **Message**. Its composer shows the compact **Add files** icon only while the exact current terminal displays a Herdr-recognized agent; it does not show a disabled placeholder on an ordinary terminal. **Add files** offers **Photos** and **Files**, and the composer may send text, files, or both.

Selected files are not read when chosen; the send streams them. Just before sending, the browser reads one byte of each file, and a file it can no longer read is reported as not sent. Selected files appear as compact cards in a contained horizontal scrolling strip, with recognizable filename, size, an accessible compact remove icon, and a small local thumbnail for browser-decodable images. The narrow content-security policy permits `blob:` only for image sources. Every object URL is revoked on removal, replacement, successful send, draft discard, or component teardown. No preview URL or file draft is persisted.

The interface uses ordinary file input behavior for arbitrary files. Camera, gallery, and Files choices, ordering, multi-select, returned metadata, and focus restoration remain browser/platform-dependent; the interface does not force capture or claim that every phone offers every source.

Picker cancel leaves the existing text draft intact. A temporary disconnect preserves the existing local draft and pending files, but send is unavailable until the exact current agent is observed again. A target or agent lost before forwarding produces a clear not-sent result and keeps the local draft for correction. A confirmed send clears it through existing composer behavior. An unknown result preserves the draft and offers only deliberate retry; there is no automatic retry, and a retry can create `(1)` filenames or duplicate terminal text if the first send actually reached the terminal.

Interface language may say files are pending or that terminal input was sent. It must not say attached to the provider, delivered to the model, or read by the agent.

## Focused acceptance

Keep evidence proportional to this small design.

Focused Go tests use small files and configurable tiny limits to cover marker-plus-record creation/reuse/refusal, safe names and `(1)` conflicts, finite file-byte and request-line limits and no-limit configuration, rollback, fresh target/agent revalidation, sends sharing a workspace gate, cleanup waiting, startup reconciliation from a complete workspace set, shared batch-send outcomes, and protected versus sign-in-off route behavior. Use real small filesystem fixtures and narrow fakes, not a large mock runtime.

Memory-capped browser tests cover recognized-agent-only **Add files**, text-plus-files and file-only sends, attachment chips/removal, scoped image thumbnails and URL revocation, picker cancel, disconnect, definite failure, unknown result, and deliberate retry. Assertions compare primitive results rather than retaining live DOM objects.

The accepted production workflow on a real phone and real Herdr remains the check for affected changes: select an actually offered image source and an arbitrary small file, inspect/remove/reselect, perform file-only and text-plus-file sends, verify exact local bytes and generated paths, exercise duplicate names, ordinary conflict and confirmed takeover, lose the recognized agent before a send, delete the workspace externally, restart for stale-record cleanup, and repeat the route once in protected and once in `-no-sign-in` mode. Record only sources and behavior the phone actually offered.

Do not add a large-file or memory stress suite, crash-perfect cleanup tests, a disk-full matrix, an elaborate filesystem-corruption matrix, or big Herdr mocks. Hostile filenames, control/delimiter rejection, opaque small content, and unrelated temp-directory preservation remain focused checks.

## Ongoing acceptance guidance

Keep the focused Go and memory-capped browser coverage above. Changes to mobile behavior also require production Shepherdr with real Herdr and a real phone. Preserve exact targeting, workspace-scoped synchronization, marker-and-record ownership, safe local paths, same-account access, normal rollback, best-effort workspace cleanup, protected and sign-in-off boundaries, finite and `none` limit behavior, file-only sends, browser-local thumbnails, and truthful acknowledgement language.

Acceptance records only picker sources and behavior the phone actually offered. It does not turn local paths into provider-native attachments or prove that an agent read a file.
