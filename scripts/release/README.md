# Releases of Bloodhound

The Go version has its own workflow, `release.yml`, and [its own rules](../../docs/release-strategy.md). Nothing here touches it.

| Workflow | |
|---|---|
| `bloodhound.yml` | On every change of Bloodhound on `master` or in a pull request: Linux and an Apple silicon Mac |
| `bloodhound-release.yml` | Started by hand with a tag and its commit: all four targets, then a draft |
| `bloodhound-page.yml`, `bloodhound-target.yml` | What both have in common: the page, and one target |

Everything they do to the program is in these scripts, so each can be run on its own machine:

| Script | |
|---|---|
| `verify.sh` | stops unless tag, commit and `origin/master` are the same and the changelog has the version |
| `runner.sh` | installs what a fresh machine of GitHub's lacks, then `toolchain.sh` |
| `toolchain.sh` | gets Blood 0.0.30 by its checksum, and the packages in `blood/package.lock` |
| `vulnerabilities.py` | asks osv.dev and GitHub about everything that ends up in the program |
| `test.sh` | all tests, or a part of them, with the address or the thread checker |
| `package.sh` | builds one target from a clean commit and packs it |
| `unpack.sh` | checks an archive on its own kind of machine |
| `herdrs.sh` | gets the two Herdrs by their checksums |
| `smoke.sh` | starts the packed program beside them |
| `beside_go.sh` | compares it with the released Go version |
| `leftovers.sh` | on GitHub, ends what the steps before left running |
| `logs.sh` | collects what they left behind |
| `notes.sh` | prints the text of the release |

Linux also needs Clang 16 or newer, 18 on ARM64, and `lld`; the page needs `wasm-ld`, which `lld` has, and the `brotli` command. Only the page's job builds the page, so the other machines don't need `brotli`.

The Linux program needs glibc 2.34 or newer, wherever it is built. `unpack.sh` sees to that, and to the protections that a normal program has.

The program holds one line that says where it comes from, which `grep -a shepherdr-build shepherdr` finds, and which the log shows with `-log-level debug`.

## Which machine does what

| Target | Machines |
|---|---|
| Linux | one to build, four for the tests, one to try the packed program, and on Intel one for the browser |
| `darwin_arm64` | one Mac for all of it |
| `darwin_amd64` | one Apple silicon Mac to build and test, because there is no Blood for Intel Macs, then one Intel Mac for the rest |

A Mac can take half an hour to come and then has work for a few minutes, so a release asks for three and a push for one. Every job has the same list of steps in `bloodhound-target.yml` and does those that its `DOES` names. The steps on one Mac keep apart as machines would: each has its own folders, `leftovers.sh` ends what the one before left running, and the packed program comes from the uploaded archive, not from the build.

After a failed step, the ones that don't need it still run, so one run shows every fault. A target with any fault is left out, also when only the browser's check failed.

## Making one

1. In `blood/CHANGELOG.md`, rename **Unreleased** to `## [1.2.3] - DATE`, and get that commit on `master`. To announce the release in other words, write `blood/release/1.2.3.md`, with its pictures beside it and a link to the changelog: the release then shows that text. `scripts/release/notes.sh bloodhound-v1.2.3 luiscleto/shepherdr` prints it.
2. Tag it: `git tag bloodhound-v1.2.3 && git push origin bloodhound-v1.2.3`. The tag has to begin like this. Then `go install …@latest` and Go's list of versions don't see it.
3. `gh workflow run bloodhound-release.yml --ref master -f tag=bloodhound-v1.2.3 -f commit_sha=SHA`
4. The summary says which targets are in, and the draft's number. If GitHub had no Mac free, or for another failure that wasn't the program's: `gh run rerun RUN --failed`. Jobs that had passed aren't repeated, but a failed one starts from its beginning: for Apple silicon that is all of it. The same draft gets the rest.
5. Read the draft, then publish it. It must never be the latest release, because that is what the Go version's readme links to:

   ```sh
   gh api --method PATCH repos/luiscleto/shepherdr/releases/NUMBER \
     -f tag_name=bloodhound-v1.2.3 -F draft=false -F prerelease=true -f make_latest=false
   ```

When a job fails, its artifact `logs-try-TARGET` has every log, and on a Mac the crash reports. `browser-TARGET` has a picture of each screen, also when all is well.
