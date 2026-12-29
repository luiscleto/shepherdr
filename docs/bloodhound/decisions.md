# Decisions for the human

Only what is yours to decide: security, how Shepherdr looks and behaves, and the places where today's behaviour can't be matched exactly.

**Where the work stands:** the Blood version is built, and what is left is in [parity/ledger.md](parity/ledger.md). The texts below were written before that; notes marked **Now** say what has changed.

**Decided by the human, 2026-12-25:** the unaudited cryptography and the differences from today's version are fine, because this is an experiment. So D1 (trial use only), D2, D3, D6 and D9 follow their recommendations. D4 is also approved: the Blood version's page may run WebAssembly (`'wasm-unsafe-eval'`). Under D10, ODD-01 and ODD-19 are to be fixed in the Go version if they are confirmed; the port keeps the other oddities.

**Decided by the human, 2026-12-26:** D5 and D7, more fixes under D10, D11, D12, how a terminal is shown, and D2 for the first releases. Nothing is open.

## D1. Where may the Blood version run while it is this young?

**Why it matters.** Anyone who controls Shepherdr controls every terminal on your machine. Blood's own notes say its safety checks still let some unsafe programs through. Shepherdr reads text from agents, files and the network, so a fault could become a way in. Also, one fault stops the whole program, where the Go version loses only one request.

**Options**

- **A. Trial only.** It runs beside the Go version, on another port, with a copy of your data and an isolated Herdr, on your private network. It isn't merged or released.
- **B. Daily use on your machine** after your review, with the Go version ready to go back to.
- **C. Release it to everyone** as the next version.

**Recommendation: A** until your review, then B if the final checks are clean. Decide on C separately, and not while Blood itself says "do not use in production".

**Decided by the human, 2026-12-26:** both versions are released from this repository, Bloodhound as an experiment: only as pre-releases, and with its warning. The Go version stays the one for daily use.

**Decided by the human, 2026-12-28:** Shepherdr moves over to Bloodhound step by step.

- **New features** go only into Bloodhound.
- **The Go version** gets security fixes, fixes of serious bugs and support for new Herdr versions. It stays the one recommended to others, and Bloodhound's releases stay pre-releases.
- **The Go version is retired** once all of this holds:
  1. the human has used Bloodhound for about a month without going back;
  2. somebody has tried it by hand on a Mac;
  3. sign-in rests on audited cryptography, or the human knowingly accepts that it doesn't;
  4. a couple of Blood updates have gone in without trouble.

This includes a small behaviour we would add: if a fault stops Shepherdr, it starts again by itself. Open pages reconnect. After five faults in a minute it stays stopped and says so in its log.

## D2. May sign-in rely on Blood's unaudited cryptography?

**Why it matters.** Sign-in is the lock on the door. Checking a passkey uses only public data, so there is no secret to leak. The danger is a mistake that accepts a false passkey. Nobody independent has checked Blood's code for that, although its own tests use the well-known sets of bad signatures.

**Options**

- **A. Use Blood's code**, and add our own bad samples that both the Go and Blood versions must refuse.
- **B. Link a checked C library** for this one step. Safer, but no longer all Blood, and harder to build.
- **C. Keep sign-in off** in the Blood version. Then everyone who can reach it is trusted.

**Recommendation: A** for the trial in D1. Before any release, choose again between A and B.

**Decided by the human, 2026-12-26: A**, for a preview that says so clearly. The readme and the changelog do.

**One part would not match.** The Go library also accepts several kinds of device certificate when a new device is trusted, although Shepherdr never asks for one. Supporting them all means a lot of extra security code for something nobody uses. We recommend accepting only passkeys without a certificate or signed by themselves. A device that sends another kind anyway couldn't be trusted from the Blood version. Devices you already trust are not affected.

## D3. May notifications rely on it too?

**Why it matters.** Sending a push uses a private key kept on your machine, and Blood's connection to Google, Mozilla, Apple or Microsoft. A weakness could let someone who can watch that traffic read a notice, or send notices in Shepherdr's name. It wouldn't give access to your terminals. Notices can hold workspace, terminal and device names.

**Options:** **A.** Blood's code. **B.** A checked C library. **C.** No notifications in the Blood version.

**Recommendation: A** for the trial, with separate test keys at first. Your existing keys are used only once you move to daily use. If one of the services refuses Blood's connection, which supports only the newest TLS version, we come back to you.

## D4. May the page run WebAssembly?

**Why it matters.** Shepherdr's page has a strict rule about what may run. Blood reaches a browser only as WebAssembly, so the rule needs one addition: `'wasm-unsafe-eval'`. Despite its name it allows only WebAssembly, not JavaScript made from text. Scripts still come only from Shepherdr itself.

**Options:** **A.** Add it. **B.** Keep the page in TypeScript.

**Recommendation: A.** Without it there is no Blood page. A browser with WebAssembly turned off, which we believe includes iPhones in Lockdown Mode, would show a plain message instead of Shepherdr.

## D5. How should themes work?

1. **Where is the choice?** We recommend a new **Appearance** section in Settings, with today's look first and chosen.
2. **For one browser or all?** We recommend each browser on its own, like the terminal settings. One shared choice would need a new stored file.
3. **Does a theme colour the terminal?** We recommend yes: background, text, cursor and the 16 colours. Programs that ask for the terminal's colours would then get the theme's. If two screens with different themes show one terminal, the one in control decides what programs are told.
4. **What is it called, and does it use Blood's logo?** We recommend **Blood** as the name and no logo or wordmark. We found no rules from the Blood project about using them.
5. **How strong is the mood?** Choose from the designer's two versions. Red already means blocked here, so the theme has to keep that clear.

**Now:** built, for you to look at. The section is called **Theme** and offers **Shepherdr** and **Bloodhound**, without a logo. Each browser keeps its own choice, and the terminal's colours follow it. Programs aren't told of a change.

**Decided by the human, 2026-12-26:** the extra theme is **Bloodhound**, in the Blood terminal's default colours. After trying it, the same day: what waits for the person is a red block with black text instead of amber, after blood-lang.org, and text and edges have more contrast. The human tries this live and may undo it. The theme took the place of the first draft, the theme Blood; a browser that had chosen that one gets Bloodhound.

Once you decide, `docs/ui-direction.md` needs a short section on themes. It is an approved document, so that change needs your word.

## D6. How exact must the terminal be?

**Why it matters.** A different terminal engine can't match xterm.js in every rare case. We expect small differences in how long lines rewrap when the size changes, and in the width of some new or unusual characters. Everything in the checklist is still required: size, keys, pasting, copying, input methods, colours and screen readers.

**Options**

- **A. Accept small differences** after seeing a list of them with pictures.
- **B. Rewrite the engine's behaviour** until it matches everywhere. Much more work, with no clear end.
- **C. Keep xterm.js** for the terminal only. Exact, but not all Blood.

**Recommendation: A**, with C as the way out if the first slice fails on the terminal.

## D7. Which Macs and computers must it support?

**Why it matters.** Today's releases cover Linux and macOS, on Intel and ARM. Blood can build for Intel Macs but doesn't test it, and needs macOS 14.4 or newer. The Go version also runs on some older macOS versions.

**Options**

- **A. Try all four.** Release a target only if it passes the full check on a real machine of that kind.
- **B. Drop Intel Macs now.**
- **C. Offer the Intel Mac build untested.**

**Recommendation: A**, and accept macOS 14.4 as the oldest. If Intel fails, those people stay on the last Go version. We advise against C.

**Decided by the human, 2026-12-26:** the Blood version may need macOS 15 or later. That is what it turned out to need, not 14.4 as written above.

## D8. Installing from source

**Why it matters.** `go install github.com/luiscleto/shepherdr@latest` can't work for a Blood program. Building it yourself would need Blood, in the version that [Bloodhound's README](../../blood/README.md) names, and a recent Clang instead of Go and Node.js.

**Recommendation:** offer the ready-made files and build instructions, and drop `go install`. It keeps giving the last Go version. This matters only if you choose to release.

**Decided by the human, 2026-12-26:** both versions are released from one repository, so `go install` stays as it is, for the Go version. Bloodhound has files to download and build instructions. How: [release-proposal.md](release-proposal.md).

## D9. Small differences we suggest accepting

| What | Why | What stays the same |
|---|---|---|
| Thumbnails differ slightly in their exact pixels | Another image library | Size, shape, rotation and limits |
| A few damaged pictures may show, or not show, where today it is the other way round | Each library has its own idea of damaged | Nothing unsafe is shown; the file can still be opened |
| Rare system errors are worded differently | Today some of Go's own error texts reach the screen | Shepherdr's own texts, and the common errors such as "no such file" and "permission denied" |
| Programs that Shepherdr starts, such as `herdr`, may have more files open | They get the limit that Shepherdr was started with | They get Shepherdr's own, higher limit. Decided 2026-12-26: it harms nobody |

**Recommendation:** accept the first three; the last is decided. Matching them exactly is a lot of work that nobody would notice.

## D10. Things that are already wrong

We found 84 things in today's version that look wrong or odd: [already-wrong.md](parity/already-wrong.md). As you asked, the Blood version keeps them unless you approve a fix by number.

The ones most worth a look:

- **ODD-01:** a one-word address such as `https://myhost` is saved at the first start and then refused. Shepherdr doesn't start again until a file is removed by hand.
- **ODD-11:** leaving a Herdr TUI terminal more than a second after typing doesn't send the release message. Herdr only notices the closed connection.
- **ODD-05:** saving notification choices with sign-in off makes the next start with sign-in delete that browser's notifications.
- **ODD-19 (suspected):** if the Herdr app's layout is missing at the first read after a start, uploaded files of all its spaces may be deleted. We suggest trying this one on the Go version soon, because it could lose files.

**Now:** ODD-01 and ODD-19 are fixed in both versions. In the Go version the fixes are on `master` and not released yet.

**Decided by the human, 2026-12-26, for both versions:** ODD-53, ODD-62, ODD-63, ODD-75 to 78 and ODD-80 to 84 are fixed. In the Go version the fixes are on `master` and not released yet.

**Decided by the human, 2026-12-25, for the Blood version only:**

- **ODD-55:** a request that says both "keep-alive" and "close" closes its connection.
- **Typing on a phone:** try to make the terminal follow what the on-screen keyboard replaces, such as a tapped suggestion. Today's terminal sends the wrong text.

**Recommendation:** fix none of them in the port. Take ODD-01 and ODD-19 as separate fixes to the Go version, if you want them.

## D11. Portable Linux program or one more protection?

**Why it matters.** Today's Linux download runs on any distribution. Blood can do that only with a program that always loads at the same place in memory. Normal programs load at a random place, which makes a memory fault harder to misuse.

**Options:** **A.** Keep the portable program. **B.** Build for the common C library, with random placement; it then needs a recent enough Linux. **C.** Wait until Blood can do both.

**Recommendation:** A for the trial. Decide again with the results of the final memory checks.

**Decided by the human, 2026-12-26: B.** Old distributions need no support. The program needs glibc 2.34, which came out in 2021: Ubuntu 22.04, Debian 12, Fedora 35, RHEL 9, or newer. It doesn't start on Alpine, which has another C library.

## D12. How is a terminal shown?

**Decided by the human, 2026-12-26:**

- The Blood terminal replaces the full terminal and is called **Terminal**. Reader stays. Where it differs from today's is in [the list of differences](parity/ledger.md#the-terminals-differences).
- Pictures in the terminal stay on.
- A button beside **Message** switches between keyboard and mouse, on a touch screen.
- **Message** in the terminal opens the same box as in Reader, with the same layout and one draft for both. There it also has **Insert**, which puts text and files at the cursor without Enter. **Attach files** stays beside it, for files alone, with its own list: files chosen there never go out with a message. Today's version keeps its paperclip, and refuses an insert that has text.
- Each agent's row starts with a key for a **new line**: Ctrl+J, and Alt+Enter for oh-my-pi. Shift+Enter isn't used, because it can arrive as plain Enter and send the message. A row that somebody edited stays as it is. Today's version doesn't have the key, so comparisons of these rows differ on purpose.

**Decided by the human, 2026-12-27,** about compressing terminal output. Their words:

- First, before the size of what is left was known: "we can make the compression configurable but on by default, the risk sounds very unlikely".
- After hearing what is left, including the worker's calculated figure of 7 to 15 minutes for a letter of a secret in a case built for it, and what somebody needs for that: "this seems like a nearly impossible attack vector to succeed at. i don't remember even getting secrets over a terminal from agents, so this does sound a bit paranoid".
- About the texts: "we can still document it, the rationale (you don't typically get secrets from agents in the shell which is our main usage) and how to turn it off for extra security".

So compression is on by default, and the start option `-no-output-compression` turns it off for all devices.

**Technical choices,** made by the orchestrator and the worker, not by the human:

- **When:** only the long output that follows when a page opens a terminal of Herdr Core, connects again or gives it another size. For at most 10 seconds and 8 MiB, ending at the first pause after 32 KiB, and only pieces of 4,090 bytes or more. Output of the Herdr TUI isn't compressed.
- **How often:** 20 times for a terminal, then once every 10 seconds, for all its pages together. That many, so that a phone's keyboard can come and go without losing the fast opening.
- **Random bytes:** each compressed message ends with 0 to 255 random bytes, so its length doesn't show the compressed length to the byte.
- **What is left:** the limits and the random bytes make guessing from sizes slower, not impossible. The figure above is calculated from a measurement of how fast the random bytes average out; no letter was found in that measurement. `blood/terminal/core/README.md` says what counts as a try.
