# Shepherdr interface direction

Status: approved

This is a voice and interface guide, not a component library.

## Voice

Write for a person checking Herdr workspaces, terminals, and agents from a phone, possibly while tired or interrupted.

- Headings state what is happening.
- Body text is short and useful.
- Buttons say what they do.
- Errors say what happened, what is known, and what to try next.
- Security language is quiet and direct.
- Internal names stay off the screen unless the person needs an exact value to act.

Use familiar words: **workspace**, **terminal**, **agent**, **worktree**, **group**, **device**, **notification**, and **project** (a name and a list of spaces that filters tickets, `docs/projects-proposal.md`). When Home shows **Herdr Core**, the runtime behind the Herdr app, say **space** and **tab** instead of workspace, matching the app. Keep internal words such as source, pane, route, and session off the screen. **Linked workspace** may appear only when someone needs to understand the additional work an action affects.

Use Herdr's status words unchanged: **working**, **blocked**, **idle**, **done**, and **unknown**, plus **error** from the Herdr app. Treat **error** like **blocked** for attention: when nonzero, **N error** follows **N blocked** and opens a temporary **Error** view. Supporting text may say a blocked agent “needs you,” but that is not another status. Ticket states are **Open**, **Started**, **For you**, **Finished** and **Dropped** (decided by the human 2026-12-19, `docs/tracker-proposal.md`). They never use Herdr's status words or style. Ticket numbers such as #14 may appear on screen. Show paths and raw errors only when they help someone act. Do not show internal IDs.

## Screens and settings

The product has two main screens:

- **Home** shows every current workspace and terminal, with agent status and attention when an agent is present.
- **Terminal** reads one exact current terminal and sends text, shortcuts, and, for a recognized agent, local file paths.

Workspace actions use small sheets from Home. Home and Terminal both open **Settings**, which contains **Notifications** and, in protected mode, **Devices**. Home and Terminal also open **Shared files**, the files agents shared with `shepherdr share` (`docs/shared-files-proposal.md`); its icon shows a count only of files nobody has listed yet. Home also opens **Tickets**, the questions agents asked the person and their answers (decided by the human 2026-12-19). The menus and Terminal entries for projects and new tickets are in `docs/projects-proposal.md` section 5 (2026-12-19). **Settings** gains **Wake watching agents**, which applies to every device, and **Notifications** gains the ticket choices. Every setting sits in a folding section, closed at first like **Notifications**: **Wake watching agents** and its warning in **Tickets**, and the touch-only screen-reader switch in **Terminal** (decided by the human 2026-12-20). Do not add another main screen or placeholder controls.

## Access and devices

When sign-in is off, Home opens directly and quietly keeps **Sign-in is off** visible. There is no mode picker or warning page.

Protected visits start at **Sign in** with **Sign in with a passkey**. They ask for no name, email address, or account. A valid setup or invitation link opens **Trust this device**, asks for a short device name, and creates a passkey. A new browser cannot trust itself.

Every unusable invitation says: **This invitation can't be used. Create a new invitation on the machine running Shepherdr or from a trusted device.** A person who already has a passkey but has lost browser state sees **Sign in again.** Keep these recovery paths distinct.

**Devices** exists only in protected mode. It lists trusted sign-ins without claiming that each row is one physical device. Explain that a passkey may sync and that its copies share one entry and are revoked together. Backup state is **last reported by this passkey** and includes its observation time; it is not live provider or physical-device state.

A trusted browser can choose **Trust another device**, copy or scan a ten-minute invitation, **Revoke** a trusted sign-in while another remains, or **Sign out**. Do not show a disabled final **Revoke**. Clearing all access requires stopping Shepherdr and resetting it on the machine.

## Visual character

Think of a well-used drafting table made comfortable for a small screen:

- warm off-white paper surfaces with a slightly raised workspace surface;
- charcoal text and fine, confident dividing rules;
- shallow shadow only between major surfaces, with flat internal rows and little rounding;
- one restrained accent for focus and the main action;
- sparse status colors that never replace text;
- typography, spacing, and alignment doing most of the work; and
- no gradients, glass panels, glowing controls, hacker decoration, or stacks of generic rounded cards.

Use a strong sans-serif face for the product, workspace, and terminal names. Use monospace only for exact technical values, statuses, and compact counts. The normal masthead says **Shepherdr**, with the Herdr it shows and its version, such as **Herdr TUI 0.9.5**; a temporary view such as **Blocked** has its own visible heading.

## Home and attention

Home first answers who is working, who is blocked, what needs attention, and which workspaces and terminals exist. Every real terminal appears exactly once. An agent identity and exact Herdr status are optional information; an ordinary terminal has no status badge.

The filter is labeled **Filter workspaces and terminals**. It uses only the names already shown on Home. It does not change global counts, renumber titles, or overwrite expansion choices. When nothing matches, show **No matches** and “Try another filter.”

Keep ordinary Home compact. A terminal row has a strong human title, optional agent identity and status, and a small aligned terminal glyph. The whole current row is **Open**; the glyph is not another button.

When Herdr confirms a worktree relationship, show one group with only nonzero agent totals in the order **working**, **blocked**, **idle**, **done**, **unknown**. Counts are information, not controls. A single top-level terminal remains its own openable parent row with a separate leading disclosure. Other shapes use a neutral group heading and show every terminal when expanded. Never substitute a representative terminal.

Groups with working or blocked agents start expanded. Later choices win for the visit. Show **Expand all** or **Collapse all** only when useful. The attention area shows the working count and no zero-blocked text. **N blocked** opens **Blocked**; **Show all terminals** restores the prior Home expansion, scroll, and focus.

Keep one row per workspace on Home. One terminal opens directly. When a workspace has several terminals, the same terminal control carries a small count badge and opens a terminal picker: a bottom sheet on a phone and a compact dialog on a larger screen. List every terminal there with its status, open action, and three-dot menu. Do not add another inline expand/collapse level for terminals. The one exception is a Herdr Core space with several tabs, described below.

### With the Herdr app

Shepherdr follows the Herdr TUI and Herdr Core together. When both are available, a switch at the top of Home, **Herdr TUI** | **Herdr Core**, picks which one Home shows, and each browser remembers its choice. With only one, Home shows it without a switch. Counts, **Blocked**, **Error** and the filter cover the Herdr that Home shows; the masthead names it with its version. Notifications come from both, and opening one goes to that Herdr's terminal.

Home lists the app's spaces and tabs in the app's order and with the app's names. An unnamed tab shows the same automatic name the Herdr app's tab bar gives it (its running program or agent, as in app 0.1.16 and later) instead of its number, so Home and the app read the same (decided by the human 2026-12-06); a tab someone named keeps that name. A space with several tabs is a header with its name, nonzero agent counts and menu. The header opens and closes a row for each tab; like worktree groups, it starts open with working or blocked agents and follows **Expand all** and **Collapse all**. A tab with one terminal opens it from its row and has that terminal's menu, and a split tab's row carries the count badge and opens the picker for that tab's terminals. In **Blocked** and **Error**, such a space shows as a plain heading with its matching tabs. Terminals that no space contains appear once in a last group, **Other terminals**. As in the app, an agent that finished a turn shows **done** until someone looks at it, in any Herdr client or on a Shepherdr Terminal page in view, and **idle** after that, even if it reported idle or done itself; notifications still follow Herdr Core's own status. Pins are shared with the app too: a pinned agent's row has a small pin, its menu offers **Pin** or **Unpin**, and while any agent is pinned the attention area adds **N pinned**, which opens a temporary **Pinned** view like **Blocked**: spaces as plain headings with only their pinned agents, each row opening its terminal. Home's order stays the app's. The app has no worktree groups, so none appear. A space can be closed and a terminal closed at any time. **Rename space** appears only while the Herdr app window is open, because the app does it. **Rename tab** (requested by the human 2026-11-10) is in the menu of each tab's row, a split tab's row included, with Rename space's sheet in tab words, and likewise appears only while the window is open; Home never shows the tab name of a space with one tab, so that space has no Rename tab. While the window is closed, **New space** and **New terminal** still start in Herdr Core, with a warning, and the app adds them when it next opens; until then Home shows them where the app will put them. New space then has no label, and New terminal adds the terminal at the end of its tab. Their sheets and confirmations use the workspace copy with **space** in place of workspace. **New tab** (requested by the human 2026-11-10) is in every space's top-level menu: the space header's menu when the space shows its tabs as rows, and the row's menu when the space has a single tab. It adds a tab at the end of that space, with a shell and the app's default name, then opens its terminal, as **New terminal** does. While the app window is open, the app chooses the folder, as for its own new tab. Like New terminal, it works while the app window is closed, in the space's folder, with New terminal's warning plus a note that the tab's place among the space's tabs may change when the app opens (decided by the human 2026-11-10: the app places it after the space's selected tab, which Shepherdr can't see); until then Home shows it at the end. There is no **New worktree**, **Delete checkout** or **Rename terminal**. Terminal offers **Control** and **Release** but no **Take over**: the phone and the app window can both type. While a Shepherdr page is in view and controls the terminal, the terminal keeps that screen's size, and the app window shows it too: when the app window takes the size, Shepherdr takes it back once for each time the person types, presses a key, switches views or comes back to the page, and a second take before then stays with the app window. **Release** and leaving the terminal give the size to the app window. Out of view, the app window can take the size when it's next used, and coming back into view takes it again. Between Shepherdr screens controlling one terminal, a new size follows the one used last, and when the app window takes the size, the screen in view that was used last takes it back; a screen out of view never does. **Release** has a tooltip with this and no visible note. **Send keys** shows only keys Herdr can send.

## Connection and Home updates

Reserve a stable top-right badge with exactly **Live**, **Reconnecting**, **Offline**, **Herdr is not running**, or **Cannot use this Herdr**. Reading Home never changes or animates a healthy badge. Keep the last complete Home until its complete replacement is ready, with no refresh banner or temporary row.

If no complete Home exists, use one short loading or unavailable state in the list's place. When Herdr is live with nothing open, show **No terminals** and “Herdr is running, but nothing is open.”

## Home actions

The tools row includes **New space**. A workspace row keeps its terminal action first and places a vertical three-dot menu immediately after it when current actions exist. Do not add empty menus, disabled future controls, or placeholders.

**New space** starts its directory field with `~`, suggests the repository folders open in Herdr TUI or Herdr Core, each once, and accepts the exact entered value. The Herdr TUI's are its open top-level repository workspaces; Herdr Core's are the top-level repository folders of the spaces Home shows. A Herdr that isn't running adds none. The label is optional.

**New worktree** is available for a known repository workspace or an ordinary workspace whose current directory can be resolved. Its sheet says “This adds a workspace in a new folder.” Branch help says “Branch is optional. Leave it blank to let Herdr choose.” Do not fabricate a preview or infer success.

Every close action says **Close workspace**. The confirmation names that workspace and any nonzero additional linked-workspace or agent effects. **Delete checkout** appears only for a linked worktree, never forces deletion, never deletes its branch, and shows the freshly checked path as inert text. If a checkout has changes, say it was not deleted and that the changes must be resolved.

Creation, close, and deletion change Home only after Herdr confirms them. If Shepherdr cannot confirm what happened, it says the result is unknown and does not retry automatically.

## Terminal

Terminal uses the human terminal title and a short connection or input state. These states describe the terminal, not the agent. The surrounding controls use the Home palette; the terminal surface keeps its own high-contrast colors.

On a phone, Terminal opens in the last Reader or Terminal view chosen in this browser, defaulting to Reader: a stable reading surface with browser selection, older available output, continued live output, **Message**, and horizontally scrollable shortcuts. After a deliberate upward history attempt near the top and a successful history read with no additional output, Reader may show “More history may be available in Terminal.” in a dismissible paper-colored banner below the header, with **Open Terminal** and an accessible close button. An attempt also checks older output when Reader has no native overflow or scroll event; an earlier successful unchanged history read can supply the evidence. Initial output, live updates, downward movement, errors, and the read-depth limit alone never show it. When the terminal is running a full-screen program (it has switched to the alternate screen, as Codex, vim or less do), that banner says instead “This program keeps its own history. Scroll it in Terminal.”, with the same **Open Terminal** and close button (decided by the human 2026-11-17). That banner doesn't wait for an upward attempt: it shows as soon as Reader's first read on a terminal visit finds the full-screen program, so nobody has to scroll through the older shell output to find it (decided by the human 2026-11-17); later in the visit it follows the rules above, and dismissal still lasts for the visit. Reader never sends input to scroll the program. The banner overlays the reading area without changing terminal dimensions or covering the composer. Dismissal lasts for the current terminal visit, and the banner stays hidden in full Terminal. **Open Terminal** uses the existing view toggle and remembers that choice. Beside Settings, an icon-only terminal button opens the full terminal and an icon-only phone button returns to Reader. Keep accessible names **Full terminal** and **Reader** and 44-by-44 targets. On a phone (up to 520 px wide), Terminal's header keeps only Home, the title with its state, and one **⋮** button, so the title has room; it opens the other header buttons in a vertical strip below it, shows a dot while one of them has something new, and closes on an outside tap, Escape or a choice. Wider screens keep the buttons side by side (decided by the human 2026-12-20). Use narrow side gutters while respecting safe areas. Full Terminal uses native keyboard input through its real input area, focused only by an explicit tap. On a touch device the full terminal's screen-reader support is off by default, so text a phone keyboard inserts without a key press (emoji picks, predictive-text taps, dictation) reaches the program; **Settings** offers **Screen reader support in the full terminal**, off by default, for this browser only and only on touch devices, which turns it back on (decided by the human 2026-11-24). Desktop keeps it on. Reader is unaffected.

Links in the full terminal never open directly. Tapping or clicking one opens a small paper sheet, **Open link?**, that shows the full address as plain text with **Cancel** and **Open**. Only `http:` and `https:` addresses are links; **Open** uses a new tab with no access back to Shepherdr. Other addresses do nothing. A link never changes the Shepherdr tab or starts a Shepherdr action. Reader shows no links.

Both views share retained control of the same terminal. Switching preserves Reader's place, selection, draft, and pending files; history navigation remains independent in each view. Fit the terminal to the actual available content area, including keyboard and composer changes. Never resize another controller's terminal while observing.

**Message** opens Reader's text composer. Keep the applicable **Control**, **Take over**, or **Release** action compact within terminal actions, without a persistent ownership button row. Opening attempts ordinary control without focus; an occupied terminal stays under its existing controller until confirmed takeover. Release leaves observation until explicit Control. Switching views and sending retain control. During a temporary disconnect, an open composer keeps its draft, selection, pending files, and focus, but send and remote shortcuts are unavailable.

### Send keys

Human-approved default bar order: **Message**, **Send keys**, **Release**, **Esc**, **Enter**, **Up**, **Down**, **Backspace**, **Ctrl+C**. In Bloodhound the order is **Msg**, **Attach files** (a paperclip, in Terminal while an agent runs), **Use touch as a mouse** (in Terminal), **Keys**, **Release**, **Esc**, **Enter**, **Tab**, **Up**, **Down**, **Backspace**, **Ctrl+C** (decided by the human 2026-12-27). There **Msg** is this document's **Message** button, with the accessible name "Msg, write a message", and **Keys** is **Send keys**, also as the sheet's name. **Send keys** is text-only, with no icon, immediately after Message, or in Bloodhound after the two buttons named above where they show. Preserve the existing lifecycle-dependent **Control**, confirmed **Take over**, and **Release** behavior. **Message** (or the existing **Attach files** action in full Terminal), **Enter**, **Send keys**, and actions that cannot sensibly be represented by a key picker remain fixed and non-removable, with their existing availability rules. Fixed Enter follows the first optional shortcut, or the control action when none are saved.

**Send keys** opens a paper bottom sheet with **Ctrl**, **Alt / Option**, and **Shift** toggles and **Common**, **F keys**, and **Character** choices. Select one base key plus modifiers, show a readable preview, and send only through an explicit send action. **Tab** and **Backspace** have explicit picker keys; neither depends on the mobile keyboard. Preserve access to all existing shortcuts, including Esc, all four arrows, and Ctrl C/D/Z. Alt / Option means terminal Alt; it does not promise universal macOS Option behavior or arbitrary operating-system keys.

Keys act on the open terminal's current state, independently of any unsent Reader message or pending files. Sending a key never submits or clears that draft. Close the Send keys sheet only after Herdr confirms acceptance, with no routine success message. Failed or unknown results keep it open with their notice and deliberate recovery. Selecting, pinning, or editing does not close it as a successful send; a saved bar shortcut does not open the sheet on success. Keep the existing controller; while observing, use **Control** or confirmed **Take over** first, then deliberately send the key. The key action itself never takes over. Let the terminal determine the effect of a combination, including ordinary aliases.

Include every confirmed public Herdr key capability, beyond the examples in the study: supported named keys, function-key range, printable characters and modifiers, including Super/Command where its encoding is confirmed. Use the existing categories and minimal layout adjustments. Parser acceptance alone is not support; do not show keys that have no actual key encoding. Natural aliases remain usable, and the terminal application determines their effect.

A person can pin a shortcut without sending it, then edit, remove, or reorder optional saved shortcuts in this browser, or **Restore defaults**. Following human phone feedback, start with **Esc**, **Up**, **Down**, **Backspace**, and **Ctrl+C**, in that order. Bloodhound starts with **Esc**, **Tab**, **Up**, **Down**, **Backspace**, and **Ctrl+C**. Preserve existing saved choices; Restore defaults applies this list. **Tab** and other existing keys remain reachable through the picker and can be pinned. There is no arbitrary shortcut-count cap. Selecting a key, changing modifiers, pinning, and editing never send input. Modifiers belong to the selected combination, not to ordinary typing or other actions. Keep Message, files, native keyboard input, and the rest of Terminal intact. Do not add macros, profiles, or global sticky modifiers. Agent-specific shortcuts exist only in the agent row described below (decided by the human 2026-12-19). The [approved Send keys brief](send-keys-plan.md) records the Herdr encoding route, server safeguards, capability evidence and human-accepted limitations.

### Agent row

While Herdr recognizes a known agent in the open terminal, a second row under the shortcut bar shows that agent's shortcuts (decided by the human 2026-12-19; [agent shortcuts proposal](agent-shortcuts-proposal.md)). Its background has a soft tint of the agent's own color, with no name button and no logos; its accessible name says which agent it is for. Keys are sent at once under the Send keys rules. A slash command is never sent by its button: in Reader it fills an empty **Message**; in the full terminal it is typed at the cursor without Enter. An existing draft is never changed. The row is hidden for a plain shell, an unknown agent, or when it has nothing in it. Shepherdr ships defaults for a few agents. A person can pin, edit, remove, and reorder each agent's row in this browser through Send keys and Edit shortcuts, and **Restore defaults** applies to that row only. Defaults never include a key whose purpose is to approve an agent's action. Terminal output can affect which known row shows, never what a button sends.

### Message and files

The composer shows **Add files** only while the exact terminal has a Herdr-recognized agent. Its compact paperclip action opens **Photos** and **Files** choices. The platform decides the actual picker sources, multi-selection, and focus return; Shepherdr does not force camera capture or promise that every source exists.

Selected files appear as pending attachments at once and are read only while they are sent. Pending attachments are compact cards in a contained horizontal scrolling strip. Each card has a recognizable filename and size, an optional browser-local image thumbnail, and a compact remove icon with an accessible **Remove _filename_** label. The add, send, close, and remove controls may be icon-only, but they keep clear accessible names and 44-by-44 targets.

Full Terminal replaces **Message** with an accessible **Attach files** paperclip. Its compact files-only panel contains selection, a horizontal file strip, cancel, and explicit **Insert files**. It has no message textarea. Insertion adds file references at the application's current cursor without Enter; the person submits them separately. Cancel inserts nothing and preserves pending files and the separate Reader draft. Reader's **Send** still submits text, files, or both.

Picker cancel, temporary disconnect, definite not-sent results, and unknown results preserve text and pending files. A confirmed Reader send clears the submitted draft; full-terminal file insertion leaves that draft alone. An unknown result tells the person to check the terminal before deliberately sending again. There is no automatic retry.

If another controller is present, takeover requires confirmation that the current controller will lose input. Reader's **Take over and send** submits only the action explicitly confirmed. Losing control leaves observation without fighting back or replaying input. Explicit paste inserts text once without appending Enter. Desktop Terminal uses the full renderer and keeps interactive control until **Release**.

File language stays local and truthful: Shepherdr sends local filesystem paths through Terminal. Do not say the files were delivered to a model or read by an agent.

## Notifications

**Notifications** settings apply only to this browser or installed app. Opening settings does not request permission. A quiet invitation offers **Turn on notifications** and **Not now**; only the enable action asks the browser.

Settings can turn notifications on or off and select agent-status, workspace, trusted-sign-in, and **File shared** events. A status notification opens only its exact current terminal or **Terminal unavailable**. Workspace notices open Home. **File shared** starts off, never names the files, and opens **Shared files** filtered to that terminal. Do not add history, unread state, replay, banners, or delivery claims.

## Mobile behavior and honesty

- Design for a narrow phone first and keep main actions within thumb reach without covering content.
- Make interactive targets at least 44 by 44 CSS pixels.
- Respect safe areas, browser controls, rotation, reduced motion, keyboard use, and screen readers.
- Preserve Home reading, scroll, focus, and expansion state when filtering or leaving and returning.
- Use wider screens to reveal useful context, not merely stretch the phone layout.
- Show only actions and state that exist.
- Never claim success until Herdr or the responsible service confirms it.
- Make reconnecting, unavailable information, and interrupted actions visible.
- Treat all displayed Herdr and user content as untrusted text; it cannot grant authority.
- Do not rely on color, motion, or tiny dots to communicate status.
- Confirm actions that terminate work or remove a folder.
