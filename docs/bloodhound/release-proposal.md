# Releasing Bloodhound beside the Go version

Decided by the human on 2026-12-26: both versions are shipped from this repository for now, and Bloodhound may replace the Go version later. Nothing here has run on GitHub yet.

## How it stands beside the other

- **The Go version stays as it is on `master`:** its sources, page, readme, changelog and release workflow. The only change to one of its files is the short section **Bloodhound** in `README.md`.
- **Bloodhound is in** `blood/` (with its own readme and changelog), `docs/bloodhound/`, `scripts/release/` and four workflows named `bloodhound…`. It has its own copies of the icons, fonts and test samples it shares with the Go version, so neither can break the other.
- **`go install …@latest` doesn't change.** Go ignores tags that aren't like `v1.2.3`, and `blood/go.mod` keeps `blood/` out of what it downloads.
- **They share their state.** One of them runs at a time, and what one saves the other can read.

## What a release is

- **Tag:** `bloodhound-v0.1.0`, counted on its own.
- **Files:** `bloodhound_0.1.0_<system>.tar.gz` for Linux and macOS, each on Intel/AMD and ARM, and a file of checksums. The program inside is called `shepherdr`, because agents call it so. Asked for its version, it says `shepherdr bloodhound-v0.1.0`.
- **On GitHub:** always a pre-release and never the latest one, so the Go version's links stay right. The workflow stops at a draft; a person publishes it.

## What is checked

| When | What |
|---|---|
| Bloodhound changes on `master` or in a pull request | Linux and an Apple silicon Mac: all tests with two memory checkers, the page, the packed program beside both Herdrs and beside the released Go version, and a browser (Chrome, Safari) |
| A release is started | The same on all four systems. One that fails is left out and named; the others go on |
| Both times | Known vulnerabilities of everything in the program |

If GitHub has no Mac free, `gh run rerun RUN --failed` repeats only that job and fills the same draft.

**Vulnerabilities:** nothing like `govulncheck` exists for Blood. The program contains Blood and six of its packages, bloodterm, and on Linux musl; `scripts/release/vulnerabilities.py` asks osv.dev and GitHub about those. An unknown answer, or none, stops the release. Four faults of musl are known and accepted, each with its reason: the parts aren't in the program, or can't be reached. It finds only what somebody has reported.

## What stays open

- **No Mac has run it.** The first run of the workflow will be the first time. What a person has to try is in [on-a-mac.md](on-a-mac.md).
- **Not signed by Apple.** macOS asks before it opens a downloaded program, as with the Go version.
- **D11** in [decisions.md](decisions.md): the Linux program runs everywhere, at the price of one protection.
- **When it replaces the Go version** is a decision of its own. It would then take over the plain tags `v…`, and `go install` would end at the last Go version.
