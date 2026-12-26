import { closeDialog, sheetClosing } from "../dom";
import { isCommand, keyPurpose, readAgentRow, restoreAgentRow, rowKeyLabel, saveAgentRow, validCommand, type KnownAgent, type RowItem } from "./agent-rows";
import { commonKeys, coreCanSend, defaultShortcuts, keyLabel, keyModifiers, modifierLabels, readShortcuts, saveShortcuts, spokenKeyLabel, validateKey, validCharacter, type KeySelection, type KeyResult } from "./keys";

function node<K extends keyof HTMLElementTagNameMap>(tag: K, text?: string, className?: string): HTMLElementTagNameMap[K] {
  const element = document.createElement(tag);
  if (text !== undefined) element.textContent = text;
  if (className) element.className = className;
  return element;
}
function button(label: string, run: () => void): HTMLButtonElement {
  const element = node("button", label);
  element.type = "button";
  element.addEventListener("click", run);
  return element;
}

interface KeysSheetOptions {
  send(key: KeySelection): boolean;
  changed(keys: KeySelection[]): void;
  // The person changed an agent's row.
  agentChanged?(): void;
  dismiss(): void;
  // Herdr Core can't send every key; the sheet offers only the ones it can.
  core?: boolean;
}

export class KeysSheet {
  #dialog = node("dialog", undefined, "keys-sheet");
  #body = node("div", undefined, "keys-sheet-body");
  #footer = node("div", undefined, "keys-sheet-footer");
  #heading = node("h2", "Send keys");
  #editAction: HTMLButtonElement;
  #preview = node("output", undefined, "keys-preview");
  #feedback = node("p", undefined, "keys-feedback");
  #dismiss: HTMLButtonElement;
  #send: HTMLButtonElement;
  #pin: HTMLButtonElement;
  #pinTo = node("div", undefined, "keys-row-choice");
  #saved = readShortcuts();
  // The sheet keeps the agent it opened with until it closes, so a pin never
  // lands in another row because the agent exited meanwhile.
  #agent: KnownAgent | undefined;
  #nextAgent: KnownAgent | undefined;
  // Pin to and Edit shortcuts share one choice of row.
  #agentRow = false;
  #command: { index: number | undefined } | undefined;
  #selection: KeySelection = { base: "esc" };
  #category = "Common";
  #editing = false;
  #editIndex: number | undefined;
  #available = false;
  #composing = false;
  #uncertain = false;
  #reason = "";
  #options: KeysSheetOptions;
  #viewport = (): void => {
    const viewport = window.visualViewport;
    this.#dialog.style.top = `${(viewport?.offsetTop ?? 0) + (viewport?.height ?? window.innerHeight)}px`;
    this.#dialog.style.maxHeight = `${Math.max(0, (viewport?.height ?? window.innerHeight) - 12)}px`;
  };

  constructor(host: HTMLElement, options: KeysSheetOptions) {
    this.#options = options;
    this.#heading.id = "send-keys-heading";
    this.#heading.tabIndex = -1;
    this.#dialog.setAttribute("aria-labelledby", this.#heading.id);
    const header = node("header", undefined, "keys-sheet-header");
    this.#editAction = button("Edit shortcuts", () => { this.#editing = true; this.#render(); });
    const close = button("×", () => closeDialog(this.#dialog));
    close.setAttribute("aria-label", "Close Send keys");
    header.append(this.#heading, this.#editAction, close);
    this.#send = button("Send", () => {
      const key = this.#chosen();
      if (key && this.#available) options.send(key);
    });
    this.#send.className = "keys-send";
    this.#pin = button("Pin shortcut", () => {
      const key = this.#chosen();
      if (!key) return;
      const items = this.#items();
      if (this.#editIndex === undefined) items.push(key);
      else items[this.#editIndex] = key;
      this.#save(items);
      this.#feedback.textContent = this.#editIndex === undefined ? "Shortcut pinned." : "Shortcut saved.";
      if (this.#editIndex !== undefined) { this.#editing = true; this.#editIndex = undefined; this.#render(); }
    });
    this.#dismiss = button("Dismiss", () => {
      this.#uncertain = false;
      this.#feedback.textContent = "";
      options.dismiss();
      this.#sync();
    });
    this.#dismiss.hidden = true;
    this.#feedback.setAttribute("role", "status");
    this.#footer.append(this.#preview, this.#pinTo, this.#pin, this.#send, this.#feedback, this.#dismiss);
    this.#dialog.append(header, this.#body, this.#footer);
    this.#dialog.addEventListener("click", event => { if (event.target === this.#dialog) closeDialog(this.#dialog); });
    // Escape closes it without the calls above.
    this.#dialog.addEventListener("close", () => sheetClosing(document));
    host.append(this.#dialog);
    window.visualViewport?.addEventListener("resize", this.#viewport);
    window.visualViewport?.addEventListener("scroll", this.#viewport);
    window.addEventListener("resize", this.#viewport);
    options.changed(this.#saved);
    this.#render();
  }

  // setAgent names the known agent running in the terminal, if any.
  setAgent(agent: KnownAgent | undefined): void {
    this.#nextAgent = agent;
    if (!this.#dialog.open) this.#takeAgent();
  }

  // Each opening starts on the common row.
  #takeAgent(): void {
    if (this.#agent?.key === this.#nextAgent?.key && !this.#agentRow) return;
    this.#agent = this.#nextAgent;
    if (this.#agentRow) {
      this.#agentRow = false;
      this.#editing = false;
      this.#editIndex = undefined;
      this.#command = undefined;
    }
    this.#render();
  }

  open(): void {
    this.#viewport();
    if (!this.#dialog.open) this.#takeAgent();
    if (!this.#dialog.open) { this.#dialog.showModal(); this.#heading.focus({ preventScroll: true }); }
  }

  available(available: boolean, reason: string): void { this.#available = available; this.#reason = reason; this.#sync(); }

  // more goes behind what is said about a key that did not arrive.
  result(result: KeyResult, more = ""): void {
    this.#uncertain = result === "unknown";
    this.#feedback.textContent = result === "accepted" ? ""
      : (result === "not_sent" ? "Key not sent. Check control and try again."
      : result === "refused" ? "This program can't receive that key combination right now."
      : "Could not confirm the key. Check the terminal before sending again.") + more;
    if (result !== "accepted") {
      if (this.#editing) { this.#editing = false; this.#command = undefined; this.#render(); }
      this.open();
    } else closeDialog(this.#dialog);
    this.#sync();
  }

  destroy(): void {
    window.visualViewport?.removeEventListener("resize", this.#viewport);
    window.visualViewport?.removeEventListener("scroll", this.#viewport);
    window.removeEventListener("resize", this.#viewport);
    this.#dialog.close();
    this.#dialog.remove();
  }

  #chosen(): KeySelection | undefined {
    if (this.#composing || this.#category === "Character" && !validCharacter(this.#selection.base)) return undefined;
    const key = validateKey(this.#selection);
    return key && this.#options.core && !coreCanSend(key) ? undefined : key;
  }

  #unsendable(): boolean {
    return this.#options.core === true && !this.#composing && this.#category === "Character" &&
      validCharacter(this.#selection.base) && this.#chosen() === undefined;
  }

  #items(): RowItem[] { return this.#agent && this.#agentRow ? readAgentRow(this.#agent) : this.#saved; }

  #save(items: RowItem[]): void {
    if (this.#agent && this.#agentRow) {
      saveAgentRow(this.#agent, items);
      this.#options.agentChanged?.();
      return;
    }
    this.#saved = items.filter((item): item is KeySelection => !isCommand(item));
    saveShortcuts(this.#saved);
    this.#options.changed(this.#saved);
  }

  // Fills choice with Common row and the agent's row, only while the terminal
  // has a known agent.
  #renderRowChoice(choice: HTMLElement, label: string, chosen: () => void): void {
    choice.setAttribute("role", "group");
    choice.setAttribute("aria-label", label);
    choice.hidden = this.#agent === undefined;
    choice.replaceChildren();
    if (!this.#agent) return;
    const rows = [["Common row", false], [`${this.#agent.name} row`, true]] as const;
    for (const [name, agentRow] of rows) {
      const row = button(name, () => {
        this.#agentRow = agentRow;
        for (const child of choice.querySelectorAll("button")) child.setAttribute("aria-pressed", String(child === row));
        chosen();
      });
      row.setAttribute("aria-pressed", String(this.#agentRow === agentRow));
      if (agentRow && this.#agent.accent) {
        const swatch = node("i");
        swatch.setAttribute("aria-hidden", "true");
        swatch.style.setProperty("--agent", this.#agent.accent);
        row.prepend(swatch);
      }
      choice.append(row);
    }
  }

  #sync(): void {
    const key = this.#chosen();
    this.#preview.textContent = key ? keyLabel(key) : "Choose one character";
    this.#send.textContent = key ? `Send ${keyLabel(key)}` : "Send";
    this.#send.disabled = !key || !this.#available;
    this.#send.title = this.#available ? "" : this.#reason;
    this.#pin.disabled = !key;
    this.#pin.textContent = this.#editIndex === undefined ? "Pin shortcut" : "Save shortcut";
    this.#dismiss.hidden = !this.#uncertain;
    const coreNote = this.#body.querySelector<HTMLElement>(".keys-core-note");
    if (coreNote) coreNote.hidden = !this.#unsendable();
    const superNote = this.#body.querySelector<HTMLElement>(".keys-super-note");
    if (superNote) superNote.hidden = !this.#selection.super;
    const reason = this.#body.querySelector<HTMLElement>(".keys-availability");
    if (reason) { reason.textContent = this.#reason; reason.hidden = this.#available || !this.#reason; }
  }

  #render(): void {
    this.#body.replaceChildren();
    this.#heading.textContent = this.#command ? (this.#command.index === undefined ? "Add command" : "Edit command") : this.#editing ? "Edit shortcuts" : this.#editIndex === undefined ? "Send keys" : "Edit shortcut";
    this.#footer.hidden = this.#editing;
    this.#editAction.hidden = this.#editing;
    if (this.#command) { this.#renderCommand(this.#command.index); return; }
    if (this.#editing) { this.#renderSaved(); return; }
    this.#renderRowChoice(this.#pinTo, "Pin to", () => undefined);
    this.#pinTo.prepend(node("span", "Pin to"));
    // A shortcut being edited stays in its row.
    if (this.#editIndex !== undefined) this.#pinTo.hidden = true;
    const modifiers = node("div", undefined, "keys-modifiers");
    modifiers.setAttribute("aria-label", "Modifiers");
    for (const modifier of keyModifiers) {
      const toggle = button(modifierLabels[modifier], () => {
        this.#selection[modifier] = !this.#selection[modifier];
        toggle.setAttribute("aria-pressed", String(Boolean(this.#selection[modifier])));
        this.#sync();
      });
      toggle.setAttribute("aria-pressed", String(Boolean(this.#selection[modifier])));
      modifiers.append(toggle);
    }
    const categories = node("div", undefined, "keys-categories");
    for (const category of ["Common", "F keys", "Character"]) {
      const tab = button(category, () => { this.#category = category; this.#render(); });
      tab.setAttribute("aria-pressed", String(this.#category === category));
      categories.append(tab);
    }
    // Herdr Core sends an ordinary shell the key without Super.
    const superNote = node("p", `Super / Command reaches only apps that turn on enhanced keyboard input. An ordinary shell may receive ${this.#options.core ? "just the key" : "nothing"}.`, "keys-help keys-super-note");
    this.#body.append(modifiers, superNote, categories);
    if (this.#category === "Character") {
      const label = node("label", "Character", "keys-character");
      const input = node("input");
      input.type = "text";
      input.autocomplete = "off";
      input.autocapitalize = "off";
      input.spellcheck = false;
      input.setAttribute("autocorrect", "off");
      input.value = validCharacter(this.#selection.base) ? this.#selection.base : "";
      this.#selection.base = input.value;
      input.addEventListener("compositionstart", () => { this.#composing = true; this.#sync(); });
      input.addEventListener("compositionend", () => { this.#composing = false; this.#selection.base = input.value; this.#sync(); });
      input.addEventListener("input", () => { this.#selection.base = input.value; this.#sync(); });
      label.append(input);
      const help = this.#options.core ? "Type one character, including a space." : "Type one character, including a space or +.";
      this.#body.append(label, node("p", help, "keys-help"), node("p", "Herdr can't send this key.", "keys-help keys-core-note"));
    } else {
      const grid = node("div", undefined, "keys-grid");
      const keys: ReadonlyArray<readonly [string, string]> = this.#category === "Common" ? commonKeys : Array.from({ length: 12 }, (_, i) => [`f${i + 1}`, `F${i + 1}`]);
      for (const [base, label] of keys) {
        const key = button(label, () => {
          this.#selection.base = base;
          for (const child of Array.from(grid.children)) child.setAttribute("aria-pressed", String(child === key));
          this.#sync();
        });
        const name = ({ up: "Up arrow", down: "Down arrow", left: "Left arrow", right: "Right arrow" } as Record<string, string>)[base];
        if (name) key.setAttribute("aria-label", name);
        key.setAttribute("aria-pressed", String(this.#selection.base === base));
        grid.append(key);
      }
      this.#body.append(grid);
    }
    this.#body.append(node("p", undefined, "keys-availability"));
    this.#sync();
  }

  #renderSaved(): void {
    const agent = this.#agentRow ? this.#agent : undefined;
    if (this.#agent) {
      const choice = node("div", undefined, "keys-row-choice keys-row-edited");
      this.#renderRowChoice(choice, "Row to edit", () => {
        this.#render();
        this.#body.querySelector<HTMLElement>('.keys-row-edited [aria-pressed="true"]')?.focus();
      });
      this.#body.append(choice);
    }
    this.#body.append(node("p", agent
      ? `Shown while ${agent.name} runs in the terminal. Keys are sent at once. Commands are filled in for you to send.`
      : "Message, files, Enter, Send keys and control stay available.", "keys-help"));
    const items = this.#items();
    items.forEach((item, index) => {
      const row = node("div", undefined, "keys-saved-row");
      const label = isCommand(item) ? item.command : agent ? rowKeyLabel(item) : keyLabel(item);
      const edit = button(label, () => {
        if (isCommand(item)) {
          this.#command = { index };
        } else {
          this.#selection = { ...item }; this.#editIndex = index; this.#editing = false;
          this.#category = commonKeys.some(([base]) => base === item.base) ? "Common" : /^f\d+$/.test(item.base) ? "F keys" : "Character";
        }
        this.#render();
      });
      if (isCommand(item)) edit.classList.add("keys-command");
      const purpose = agent && !isCommand(item) ? keyPurpose(agent.key, item) : undefined;
      if (purpose) edit.append(node("small", purpose));
      const name = agent && !isCommand(item) ? spokenKeyLabel(label) : label;
      edit.setAttribute("aria-label", [`Edit ${name}`, purpose].filter(Boolean).join(", "));
      const up = button("↑", () => this.#move(index, -1));
      up.setAttribute("aria-label", `Move ${name} earlier`); up.disabled = index === 0;
      const down = button("↓", () => this.#move(index, 1));
      down.setAttribute("aria-label", `Move ${name} later`); down.disabled = index === items.length - 1;
      const remove = button("Remove", () => { items.splice(index, 1); this.#save(items); this.#render(); });
      remove.setAttribute("aria-label", `Remove ${name}`);
      row.append(edit, up, down, remove);
      this.#body.append(row);
    });
    const actions = node("div", undefined, "keys-edit-actions");
    actions.append(button(agent ? "Add key" : "Add shortcut", () => { this.#editing = false; this.#editIndex = undefined; this.#render(); }));
    if (agent) actions.append(button("Add command", () => { this.#command = { index: undefined }; this.#render(); }));
    // An agent without shipped shortcuts has none to restore.
    if (!agent || agent.defaults.length > 0) actions.append(button("Restore defaults", () => {
      if (agent) { restoreAgentRow(agent); this.#options.agentChanged?.(); }
      else this.#save(defaultShortcuts());
      this.#render();
    }));
    actions.append(button("Done", () => { this.#editing = false; this.#editIndex = undefined; this.#render(); }));
    this.#body.append(actions);
  }

  #renderCommand(index: number | undefined): void {
    const items = this.#items();
    const current = index === undefined ? undefined : items[index];
    const form = node("form");
    const label = node("label", "Command", "keys-character");
    const input = node("input", undefined, "keys-command");
    input.type = "text";
    input.autocomplete = "off";
    input.autocapitalize = "off";
    input.spellcheck = false;
    input.setAttribute("autocorrect", "off");
    input.placeholder = "/";
    input.value = current && isCommand(current) ? current.command : "";
    label.append(input);
    const help = node("p", "One line starting with /, up to 200 characters.", "keys-help");
    help.id = "keys-command-help";
    input.setAttribute("aria-describedby", help.id);
    const save = button(index === undefined ? "Add command" : "Save command", () => undefined);
    save.type = "submit";
    const close = (): void => {
      this.#command = undefined;
      this.#render();
      this.#heading.focus({ preventScroll: true });
    };
    const sync = (): void => { save.disabled = !validCommand(input.value.trim()); };
    input.addEventListener("input", sync);
    form.addEventListener("submit", event => {
      event.preventDefault();
      const command = input.value.trim();
      if (!validCommand(command)) return;
      if (index === undefined) items.push({ command });
      else items[index] = { command };
      this.#save(items);
      close();
    });
    const actions = node("div", undefined, "keys-edit-actions");
    actions.append(button("Cancel", close), save);
    form.append(label, help, actions);
    this.#body.append(form);
    sync();
    input.focus();
  }

  #move(index: number, delta: number): void {
    const items = this.#items();
    const next = index + delta;
    [items[index], items[next]] = [items[next], items[index]];
    this.#save(items); this.#render();
  }
}
