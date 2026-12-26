# Agent shortcuts proposal

Status: **approved by the human 2026-12-19**, with all section 7 recommendations, and with a soft background tint in place of the agent's name (decision 8). Base: `d8fc346`.

The idea (human): a second row under the shortcut bar, shown when a recognized agent runs in the terminal, with that agent's useful keys and slash commands, its own pins, and a light theme.

This changes approved direction. Section 8 has the exact amendments, as proposals.

## 1. What the person sees

A second row sits directly under the shortcut bar, which this document calls the **common row**. The agent row:

- has a soft background tint of the agent's own color (22% of the accent mixed into paper, dividers tinted to match; raised from 13% by the human on 2026-12-19 so the cooler colors are told apart); a full-color line along the top was tried the same day and dropped by the human as too distracting, with no name button and no logos; its accessible name says which agent it is for, such as “Claude Code shortcuts”;
- shows keys, each with one or two grey words saying what it does (**Shift + Tab** / mode);
- then shows slash commands in monospace (**/compact**); and
- scrolls sideways and is one 44-pixel target high.

**Keys** are sent at once, exactly as the common row sends them: only while controlling, one at a time, with the same confirmation, failure notice and recovery.

**Slash commands** are never sent by the tap:

- In Reader, the tap opens **Message** with the command filled in. The person adds to it, sends it or closes it.
- In the full terminal, on a phone or a desktop, the tap types the command at the cursor without Enter, as **Insert files** does. It needs control.
- If Message already has text or files, they stay as they are and nothing is added. A notice says “Send or clear your message first.” Adding a command after a draft would send the wrong thing.

**Send keys → Edit shortcuts** edits the agent's row; there is no button on the row itself for it. The grey words on the tinted row use `#57504b`, which keeps at least 5.0:1 on every proposed tint (Grok and the neutral tint lowest), above the 4.5:1 minimum.

### When the row shows

The row follows the open terminal, not its space. A space can hold several agents.

| Situation | Row |
| --- | --- |
| Recognized agent with a default set | Shown |
| Agent exits, or a plain shell | Hidden; the terminal gets the space back |
| Another agent starts in the same terminal | Changes to that agent's row |
| Recognized agent without a default set, such as Pi | Hidden until the person pins something to it |
| A name Shepherdr doesn't know | Hidden; the common row works as today |
| The person removed everything from the row | Hidden; Edit shortcuts still offers it and **Restore defaults** |
| Observing, occupied or reconnecting | Shown. Keys are disabled, as in the common row. Commands follow Message's own availability |

Showing or hiding the row changes the terminal's height by 45 pixels, so the program redraws once. With a 336-pixel keyboard on a 390×844 phone, the full terminal measured **19 lines with the row and 21 without**.

### Pinning and editing

- **Send keys** gains **Pin to**: **Common row** or the current agent's row. It appears only when the terminal has a recognized agent, and starts on Common row.
- **Edit shortcuts** gains the same choice. Each row has its own edit, remove, reorder and **Restore defaults**.
- The agent row also has **Add command**: one line starting with `/`.

## 2. Which agent is running

| | Herdr TUI 0.9.5 | Herdr app 0.1.21 with Herdr Core 0.1.23 |
| --- | --- | --- |
| Source | Herdr detects the program and names it from a fixed list of 24 | The program names itself in its status report (OSC 7501). Core keeps no list |
| Names for our set | `claude`, `codex`, `gemini`, `agy`, `grok`, `omp`, `opencode` | `claude-code`, `codex` and `omp` confirmed; see the gap below |

Sources: [TUI list](https://github.com/herdrdev/herdr/blob/v0.9.5/src/detect/mod.rs), [Core status](https://github.com/herdrdev/herdr-core/blob/v0.1.23/crates/herdr-core/src/status.rs), [app program table](https://github.com/herdrdev/herdr-app/blob/v0.1.21/defaults/programs.json).

**Gap on Herdr Core.** Gemini CLI 0.74.1 and Grok Build 1.0.45 have no status report in their source, and OpenCode's is an experiment setting. Core therefore has no agent for Gemini or Grok, and Home shows them without a status. If the row needs a status, it will not appear for them in the Herdr app.

Recommendation: on Core, use the reported name first. Without one, use the program Shepherdr already works out to name an unnamed tab (`coreProgram` in `internal/herdr/core_tab_names.go`). This picks the row only. Status, **Add files** and notifications still need a real report.

The server turns either source into one short key, such as `claude`, and sends it with the terminal. The TUI side must use Herdr's `agent` field. Today's `kind` prefers `display_agent`, which is free text.

## 3. Default content

Every key below was sent through an isolated herdr-core 0.1.23 in ordinary and enhanced keyboard modes and produced the expected bytes. The same keys are in the [Send keys plan](send-keys-plan.md)'s inventory for the Herdr TUI. **No agent was run**, so what each agent does with a key comes from its docs or source.

Esc, Enter, Up, Down, Backspace and Ctrl+C are in the common row and are not repeated.

A key for a new line is first in each agent's row (decided by the human 2026-12-26).

| Agent (version checked) | Keys | Commands | Sources |
| --- | --- | --- | --- |
| **Claude Code** 2.1.353 | Ctrl+J new line · Shift+Tab mode · Ctrl+Enter send now (added by the human 2026-12-21) · ← tab · → tab · Tab accept · Ctrl+O transcript · Ctrl+B background · Alt+P model | /compact /context /usage /rewind /resume /clear | [keys](https://code.claude.com/docs/en/interactive-mode), [commands](https://code.claude.com/docs/en/commands) |
| **Codex** 0.179.0 | Ctrl+J new line · Shift+← question · Shift+→ back · Ctrl+] skip · Tab queue · Shift+Tab plan · Ctrl+T transcript | /compact /model /plan /review /diff /status | [keys](https://github.com/openai/codex/blob/rust-v0.179.0/codex-rs/tui/src/keymap.rs), [commands](https://github.com/openai/codex/blob/rust-v0.179.0/codex-rs/tui/src/slash_command.rs) |
| **Gemini** 0.74.1 | Ctrl+J new line · Shift+Tab mode · Tab queue · Ctrl+O expand · Ctrl+T todos · Alt+M markdown · Ctrl+B shell | /compress /model /stats /rewind /resume | [keys](https://github.com/google-gemini/gemini-cli/blob/v0.74.1/docs/reference/keyboard-shortcuts.md), [commands](https://github.com/google-gemini/gemini-cli/blob/v0.74.1/docs/reference/commands.md) |
| **Antigravity** 1.6.1 | Ctrl+J new line · Shift+Tab mode · Alt+M queue / now · Ctrl+O details · Ctrl+R review · Alt+J waiting | /compact /model /context /usage /rewind /diff | [reference](https://antigravity.google/docs/cli/reference), [Alt+M, in 1.4.0](https://github.com/google-antigravity/antigravity-cli/blob/1.6.1/CHANGELOG.md) |
| **Grok** 1.0.45 | Ctrl+J new line · Shift+Tab mode · ← question · → question · Tab focus · Ctrl+T todos · Ctrl+B background · Ctrl+P palette | /compact /context /model /rewind /resume /usage | [keys](https://docs.grok.com/build/keyboard-shortcuts), [new line](https://github.com/xai-org/grok-build/blob/2bdd1d6/crates/codegen/xai-grok-pager/src/views/prompt_widget/tests.rs), [question card](https://github.com/xai-org/grok-build/blob/2bdd1d6/crates/codegen/xai-grok-pager/docs/user-guide/03-keyboard-shortcuts.md), [commands](https://docs.grok.com/build/modes-and-commands) |
| **oh-my-pi** 19.8.2 | Alt+Enter new line · Shift+Tab thinking · Alt+M models · Alt+P model once · Ctrl+O tools · Alt+↑ unqueue · Alt+A agents · Alt+R retry | /compact /plan /context /usage /tree /resume | [keys](https://github.com/can1357/oh-my-pi/blob/v19.8.2/docs/keybindings.md), [new line](https://github.com/can1357/oh-my-pi/blob/v19.8.2/packages/coding-agent/src/ui/composer/composer.tsx), [Alt+Enter](https://github.com/can1357/oh-my-pi/blob/v19.8.2/packages/tui/src/term/widgets/editor.ts), [commands](https://github.com/can1357/oh-my-pi/tree/v19.8.2/packages/coding-agent/src/slash-commands) |
| **OpenCode** 2.6.4 | Ctrl+J new line · Shift+Tab agent · Ctrl+P palette · Ctrl+T variant · F2 model · Ctrl+B background · Ctrl+O sessions | /compact /models /sessions /undo /new | [keys](https://github.com/anomalyco/opencode/blob/v2.6.4/packages/tui/src/config/keybind.ts), [commands](https://github.com/anomalyco/opencode/blob/v2.6.4/packages/tui/src/app.tsx), [/compact and /undo](https://github.com/anomalyco/opencode/blob/v2.6.4/packages/tui/src/routes/session/index.tsx) |

### The two keys the human remembered

- **Shift+Left is Codex.** With a question waiting, it opens the question or moves to the next one. With none, it edits the last queued message.
- **Alt+M** has several owners: **Gemini** turns Markdown rendering on or off; **Antigravity** sends a message the opposite way to its queue setting; **oh-my-pi** opens the model picker. In **Claude Code** it cycles modes only on some Windows setups; elsewhere that is Shift+Tab. Grok's docs and source don't use it. The human needs to say which one they meant.

### Left out on purpose

- **One-tap approval:** Gemini Ctrl+Y and Grok Ctrl+O (approve everything), Antigravity Ctrl+K and oh-my-pi Ctrl+Q (approve the pending action). A person can still pin them.
- **Single letters and digits** that answer prompts. With no prompt open they type into the message.
- **Two-step keys**, such as OpenCode's Ctrl+X then a letter, or Esc twice. A pin is one key.
- **oh-my-pi Alt+Shift+P** (plan). In ordinary keyboard mode it arrives as Alt+P. `/plan` does the same job.
- **Shift+Enter** for a new line. In the Herdr TUI's ordinary keyboard mode it arrives as Enter and would send the message.
- **Grok Ctrl+M.** In ordinary keyboard mode it is the same as Enter.

### Agents without defaults

Herdr also names Pi, Copilot, Cursor, Amp, Droid, Kimi, Kiro, Qwen, Qoder, Kilo, Cline, Devin, Hermes, Letta, Maki, Mastra Code and Muse (TUI), plus Crush, goose and a few more (app). They are left out to keep the first set small enough to check by hand; their keys were not researched. Cursor's CLI documentation pages now redirect to Grok Build's, so its current keys are unclear.

### Uncertain

- Antigravity reports a status, but its reported name isn't public. The app's table accepts `antigravity` and `agy`, so Shepherdr should accept both.
- OpenCode 1.x uses Tab, not Shift+Tab, for the next agent. The defaults fit 2.x.
- Shift+Tab reaches different modes by plan, settings and version. Grok's docs and source list different modes.
- A person can remap keys in most of these agents. Shepherdr can't see that, so the grey words would then be wrong.
- Message sends text as a paste followed by Enter. Acceptance must confirm that each agent runs a command sent that way.

## 4. Keeping defaults current

Defaults ship as one data file in Shepherdr, with the version and source of each set. Nothing is fetched while it runs. They are rechecked before a Shepherdr release, and a changed key is a changelog line.

- A person who never edited an agent's row gets the new defaults with the update.
- A person who edited it keeps their list exactly. **Restore defaults** applies the new one.
- Shepherdr doesn't merge the two lists or announce the difference.

## 5. Storage

Pins stay in this browser, like today's. The common row's saved list is untouched. A second entry holds only the agents the person edited, each as one ordered list of keys and commands.

Loading drops anything invalid: unsupported keys, unknown agents, and commands that aren't a single line of printable text starting with `/`, up to 200 characters. If storage fails, changes last for the visit. On Herdr Core, keys it can't send are hidden, as today.

## 6. Security

- **Same authority.** Keys use the existing key command and every server check it has. The server gets no new input command, and the agent's name grants nothing.
- **Terminal output never supplies what is sent.** Keys and commands come only from shipped defaults or the person's own pins.
- **Terminal output can influence which row shows.** On Herdr Core, any program can print a status report with any name, even from a file shown with `cat`. The worst case is the wrong known row. Each button still sends exactly what its label says.
- **A row must not change under a finger.** Each button is bound to its own key, and a row that just appeared or changed ignores taps for half a second.
- **The row's accessible name is Shepherdr's own text** for a known key, never the reported string.
- **Mode keys matter.** One tap on Shift+Tab can move an agent toward approving more by itself; Grok's cycle includes always-approve. The same key can be pinned today, but a default puts it one tap away for everyone.

## 7. Decisions for the human

| # | Decision | Recommendation and trade-off |
| --- | --- | --- |
| 1 | Add the agent row at all? | **Yes.** It costs two terminal lines while the keyboard is open. The alternative is to pin these keys in the common row, which shows every agent's keys all the time. |
| 2 | Do slash commands send at once? | **No, fill in Message.** It costs a second tap. One-tap sending is faster for /context or /usage, but /clear, /compact and /undo change the conversation, and a mis-tap can't always be undone. |
| 3 | What if Message already has text? | **Leave it and say so.** Replacing loses the draft; adding after it sends the wrong thing. |
| 4 | Is Shift+Tab a default? (security) | **Yes.** It is the most useful key on every agent here, and the mode shows on screen. Leaving it out avoids an accidental mode change. |
| 5 | Leave one-tap approval keys out of defaults? (security) | **Yes.** They can still be pinned. |
| 6 | On Herdr Core, use the running program when there is no status? | **Yes, for the row only.** Otherwise Gemini and Grok get no row in the Herdr app. |
| 7 | Grey words under keys? | **Yes.** Shift+Tab means something different on each agent. They can go stale; without them the row is plainer. |
| 8 | Accent colors as in the mocks? | **Decided: a soft background tint of each muted accent, no name button, no logos** (human, 2026-12-19). |
| 9 | Which agents first? | **The seven above.** Fewer means less to recheck. |
| 10 | Which agent was Alt+M for? | Only the human knows. All three non-Windows uses are in the defaults. |

## 8. Proposed amendments

**`docs/ui-direction.md`, line 117**, the sentence about macros:

```diff
-Do not add macros, profiles, global sticky modifiers, or provider-specific behavior.
+Do not add macros, profiles, or global sticky modifiers. Agent-specific shortcuts exist only in the agent row described below.
```

**`docs/ui-direction.md`**, a new section after **Send keys**:

```diff
+### Agent row
+
+While Herdr recognizes a known agent in the open terminal, a second row under the shortcut bar shows that agent's shortcuts. Its background has a soft tint of the agent's own color, with no name button and no logos; its accessible name says which agent it is for. Keys are sent at once under the Send keys rules. A slash command is never sent by its button: in Reader it fills an empty **Message**; in the full terminal it is typed at the cursor without Enter. An existing draft is never changed. The row is hidden for a plain shell, an unknown agent, or when it has nothing in it. Shepherdr ships defaults for a few agents. A person can pin, edit, remove, and reorder each agent's row in this browser, and **Restore defaults** applies to that row only. Defaults never include a key whose purpose is to approve an agent's action. Terminal output can affect which known row shows, never what a button sends.
```

**`docs/north-star.md`, line 97:**

```diff
-Project planning, architecture management, public hosting, team accounts, roles, organizations, remote recovery, provider-specific prompt handling, and a second agent runtime are outside the product.
+Project planning, architecture management, public hosting, team accounts, roles, organizations, remote recovery, provider-specific prompt handling, and a second agent runtime are outside the product. Shortcuts for a recognized agent, which send ordinary keys or fill in text for the person to send, are not prompt handling: Shepherdr does not read or answer an agent's prompts.
```

**`AGENTS.md`, line 89** has the same rule, so it needs the same exception:

```diff
-- Do not add team accounts, roles, organizations, lost-device recovery, provider-specific prompt handling, or public hosting without new human-approved direction.
+- Do not add team accounts, roles, organizations, lost-device recovery, provider-specific prompt handling, or public hosting without new human-approved direction. The approved agent row in `docs/ui-direction.md` is the only agent-specific interface.
```

`docs/send-keys-plan.md` line 13 also says to keep “profiles” and “provider logic” out. It is a finished brief, so a one-line note pointing here is enough.

## 9. Risks

- **Stale defaults.** Agents release weekly or faster. A wrong key is confusing and could do something else. Small sets, checked versions and Restore defaults limit this.
- **Flicker.** An agent whose status comes and goes would resize the terminal each time. Acceptance must watch start, exit and restart.
- **Two rows to learn.** The name, color and grey words tell them apart.
- **Growth.** Each new agent adds checking work. Add one only when somebody uses it.

## 10. Acceptance checks

With the production build, real Herdr TUI, real Herdr Core with the app, real agents and a real phone:

1. For each default agent on each Herdr where it can appear, every key does what its grey words say, and every command runs when sent from Message.
2. Codex: answer a waiting question using Shift+← and the common row only.
3. Start, exit and restart an agent, then start a different one, with the page open. The right row shows each time, the terminal redraws once per change, and a tap during the change sends nothing.
4. A plain shell and an unknown agent show no row. Printing a forged status report changes at most which known row shows.
5. Commands: an empty Message is filled and nothing is sent; an existing draft and files are unchanged; the full terminal types without Enter.
6. Observing, occupied, disconnected and unknown results behave as in the common row.
7. Pin, edit, remove, reorder and Restore defaults affect only the chosen row and survive a reload. Existing common pins are unchanged after the update.
8. Phone with the keyboard open, rotation, safe areas, 44-pixel targets, and a screen reader that reads the key and its purpose.

## 11. Work split

One worker, one independent reviewer, one integrator, from the approved commit:

1. Server: one agent key per terminal, for the TUI and Core, with tests for names, aliases and unknown values.
2. Browser: the defaults file, storage, the row, command filling, and the Send keys and Edit shortcuts changes.
3. Docs: the approved amendments, the README shortcut bullet and a changelog entry.

The parts share one small field and touch the same page, so splitting them between workers would cost more than it saves.
