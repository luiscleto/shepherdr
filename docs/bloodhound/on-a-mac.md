# What has to be tried on a Mac

Everything here was written on Linux. On 2026-12-26 the program for Apple silicon ran on a Mac of GitHub's for the first time; the one for Intel did with the release of 0.1.0, also on GitHub's. No person has tried either. Needs macOS 15 or newer, the Xcode command line tools, Herdr TUI 0.9.5, and the Herdr app with Herdr Core 0.1.23.

The workflow `bloodhound.yml` goes through most of it on a Mac of GitHub's: points 1 to 6, point 7 with a PNG, a shorter point 8, and in Safari Home, two terminals, Settings and Tickets. What it can't do says **By hand**. An Intel Mac gets points 2 to 7 when a release is prepared.

1. **Tests.** `scripts/release/toolchain.sh ~/blood`, then `scripts/release/test.sh ~/blood/blood --asan` and the same with `--tsan`. `core/mac` is the package that only does something on a Mac.
2. **Build and start.** `package.sh`, `unpack.sh`, `herdrs.sh`, `smoke.sh` and `beside_go.sh` in `scripts/release`, as `.github/workflows/bloodhound-target.yml` calls them. The last one also does points 3 to 7.
3. **The parent.** Kill the server's process with `kill -SEGV`: it must start again. Do it once when started as `shepherdr` from `PATH`, once as `./shepherdr`. Ctrl+C ends both with code 0.
4. **Folders.** Without options, state is in `~/Library/Application Support/shepherdr`, also when `XDG_CONFIG_HOME` is set. Shared files are in its `shared` and the share socket is beside it, unless `XDG_DATA_HOME` and `XDG_RUNTIME_DIR` say otherwise. The Herdr TUI's socket is looked for in `~/.config/herdr`. Today's program and this one must find each other's files and tickets. **By hand:** and each other's sign-in.
5. **Who shares.** `shepherdr share` and `shepherdr ticket` from an agent in the Herdr TUI, in Herdr Core, and outside both: the page names the right agent, or Outside Herdr. The `pid` and `start` in the stored records must be the same as today's program writes for the same terminal. Close the terminal: it counts as closed. **By hand:** another user of the Mac must get no answer.
6. **Many open files.** `launchctl limit maxfiles` and `ulimit -n 256`, then 60 terminals in view: none is refused.
7. **Pictures.** While the small picture of a 40-megapixel PNG is made, the second program takes less than 448 MB. **By hand:** small pictures of a JPEG and a GIF.
8. **Terminals.** **By hand:** 20 open terminals in both Herdrs for ten minutes, with typing, a sign-out, and Herdr stopped and started. No `herdr` process is left over.
9. **Browsers.** `blood/app/check/safari.py` opens Safari on the Mac. **By hand:** there and on an iPhone: sign in, Reader, sending a photo, notifications.
