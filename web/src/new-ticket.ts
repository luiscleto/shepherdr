import { button, doubleTap, element, escapeCloses, FailedSheets, focusSheet, ignoreRest, openSheet } from "./dom";
import { findSpace, noGroups, openSpace, type PlaceWord } from "./projects-model";
import { followLabel } from "./projects-view";
import { assignedPreview, canTell, scrolledTo } from "./ticket-send";
import { agentName, bold, nameNode, type Terminals } from "./ticket-names";
import { requestKey, type LatestProjects, type LiveTerminal, type TicketDetail, type TicketGroups, type TicketResult, type TicketSpace } from "./tickets-model";

// NewTicketFrom is where New ticket was opened, which decides its defaults.
export interface NewTicketFrom {
  // agent is the terminalKey of the agent whose row or page it was.
  agent?: string;
  // project is the ID of the project in the Tickets page's filter.
  project?: string;
  // space is the key of the space whose menu it was, or that the agent is in.
  space?: string;
}

export interface NewTicketModel {
  groups: TicketGroups;
  latest: LatestProjects;
  // oldCore says Herdr Core is too old for Shepherdr to type into its terminals.
  oldCore: boolean;
  terminals: Terminals;
  word: PlaceWord;
}

export interface NewTicketActions {
  create(body: Record<string, unknown>): Promise<TicketResult>;
  // created is for a ticket whose sheet was still open. The person stays where
  // they are.
  created(ticket: TicketDetail): void;
}

// Assigned is who the ticket is for: the person, nobody, or a live agent by its
// terminalKey.
type Assigned = "person" | "nobody" | { key: string; live: LiveTerminal };

const ownWords = { nobody: "Nobody yet", person: "You" } as const;

// Choice is one row of a dropdown.
interface Choice {
  label: HTMLElement[];
  now: boolean;
  pick(): void;
}

// Dropdown is a button with the current choice, over the list it opens.
class Dropdown {
  readonly element: HTMLElement;
  readonly #button: HTMLButtonElement;
  readonly #document: Document;
  readonly #list: HTMLElement;

  constructor(document: Document, label: string, toggle: () => void) {
    this.#document = document;
    this.element = element(document, "div", "home-action-field");
    const name = element(document, "span", undefined, label);
    name.id = `new-ticket-${label.toLowerCase().replace(" ", "-")}`;
    this.#button = button(document, "", toggle, "t-filter t-choice");
    this.#button.id = `${name.id}-choice`;
    this.#button.setAttribute("aria-labelledby", `${name.id} ${this.#button.id}`);
    this.#list = element(document, "div", "t-pick");
    this.#list.id = `${name.id}-list`;
    this.#list.setAttribute("role", "group");
    this.#list.setAttribute("aria-labelledby", name.id);
    this.#button.setAttribute("aria-controls", this.#list.id);
    this.element.append(name, this.#button, this.#list);
    this.open = false;
  }

  get open(): boolean { return !this.#list.hidden; }

  set open(open: boolean) {
    this.#list.hidden = !open;
    this.#button.setAttribute("aria-expanded", String(open));
  }

  // show fills the button with the current choice and the list with all of them.
  show(now: HTMLElement[], choices: readonly Choice[]): void {
    this.#button.replaceChildren(...now);
    const rows = Array.from(this.#list.children);
    const focused = rows.indexOf(this.#document.activeElement as Element);
    const scroll = this.#list.scrollTop;
    this.#list.replaceChildren(...choices.map(({ label, now, pick }) => {
      const row = button(this.#document, "", pick);
      if (now) row.setAttribute("aria-current", "true");
      row.append(...label);
      return row;
    }));
    this.#list.scrollTop = scroll;
    if (focused >= 0) (this.#list.children[Math.min(focused, choices.length - 1)] as HTMLElement | undefined)?.focus({ preventScroll: true });
  }

  focus(): void {
    const target = this.open ? this.#list.querySelector<HTMLElement>("[aria-current]") ?? this.#list.querySelector("button") : this.#button;
    target?.focus({ preventScroll: true });
    if (this.open) this.#list.scrollIntoView({ block: "nearest" });
  }
}

// NewTicketSheet is the form that creates a task. It opens over Home, Terminal
// and Tickets.
export class NewTicketSheet {
  readonly #actions: NewTicketActions;
  readonly #document: Document;
  readonly #host: HTMLElement;
  #model: NewTicketModel = { groups: noGroups, latest: new Map(), oldCore: false, terminals: new Map(), word: "space" };
  #close: (() => void) | undefined;
  #update: (() => void) | undefined;
  // #escape closes an open list and says whether there was one.
  #escape: (() => boolean) | undefined;
  readonly #failed: FailedSheets;
  #keydown = (event: KeyboardEvent): void => {
    if (this.#close && escapeCloses(event, this.#document) && !this.#escape?.()) this.#dismiss();
  };

  constructor(host: HTMLElement, actions: NewTicketActions) {
    this.#host = host;
    this.#actions = actions;
    this.#document = host.ownerDocument;
    this.#document.addEventListener("keydown", this.#keydown);
    this.#failed = new FailedSheets(this.#document);
  }

  destroy(): void {
    this.close();
    this.#failed.destroy();
    this.#document.removeEventListener("keydown", this.#keydown);
  }

  update(model: NewTicketModel): void {
    this.#model = model;
    this.#update?.();
  }

  // close also forgets a ticket on its way, and what the person wrote.
  close(): void {
    this.#failed.forget();
    this.#dismiss();
  }

  // #dismiss closes the sheet. A ticket on its way still says if it fails.
  #dismiss(): void {
    const close = this.#close;
    this.#close = undefined;
    this.#update = undefined;
    this.#escape = undefined;
    close?.();
  }

  // leavePage keeps the sheet, with the focus in it, when the person goes to
  // another page. What they wrote is only here.
  leavePage(): void {
    if (this.#close) focusSheet(this.#host);
  }

  open(from: NewTicketFrom): void {
    const document = this.#document;
    const agent = from.agent === undefined ? undefined : this.#model.terminals.get(from.agent);
    let to: Assigned = agent?.status !== undefined ? { key: from.agent!, live: agent } : "nobody";
    // project is the ID of the one to put it in, or empty to follow its space,
    // which it also does when that project is deleted.
    let project = "";
    // chosen says the person chose the project, so no default replaces it.
    let chosen = false;
    let saving = false;
    // picked is when a list last closed on a choice. The rest of a double tap
    // lands on what moved up into its place.
    let picked = -Infinity;
    // unsure is what was sent without a reply, and its key.
    let unsure: { asks: string; key: string; project: string } | undefined;

    const form = element(document, "form", "home-action-form");
    const title = element(document, "input");
    title.type = "text";
    title.autocomplete = "off";
    const details = element(document, "textarea", "t-note");
    const field = (text: string, control: HTMLElement) => {
      const label = element(document, "label", "home-action-field");
      label.append(element(document, "span", undefined, text), control);
      return label;
    };
    const toggle = (one: Dropdown, other: Dropdown) => {
      other.open = false;
      one.open = !one.open;
      one.focus();
    };
    const assign: Dropdown = new Dropdown(document, "Assign to", () => toggle(assign, projects));
    const hint = element(document, "p", "home-action-help");
    assign.element.append(hint);
    const projects: Dropdown = new Dropdown(document, "Project", () => toggle(projects, assign));
    const feedback = element(document, "p", "home-action-help");
    feedback.setAttribute("role", "status");
    const say = (text: string | undefined) => {
      feedback.hidden = text === undefined;
      feedback.textContent = text ?? "";
    };
    say(undefined);
    const justPicked = () => Date.now() - picked < doubleTap;
    // Enter in the title only creates it: sending always takes a tap on its button.
    const create = button(document, "Create ticket", () => undefined, "home-action-primary");
    create.type = "submit";
    const send = button(document, "Create and send", () => submit(true), "home-action-primary");
    // telling is whether the agent can be told now, and turned when that last
    // changed by itself, or a tap on send only scrolled.
    let telling: boolean | undefined;
    let turned = -Infinity;
    // looked is the agent for which such a tap brought its line into view. The next
    // one sends, as the line and the button may not fit on the screen together.
    let looked: string | undefined;
    const sending = element(document, "div", "t-sending");
    const line = element(document, "pre", undefined, assignedPreview);
    line.dir = "ltr";
    sending.append(line);
    const what = element(document, "div", "home-action-field");
    what.append(element(document, "span", undefined, "What will be sent"), sending,
      element(document, "p", "home-action-help", "N is the number the ticket gets. With Create only, nothing is typed, and this agent sees the ticket when it checks."));
    const buttons = element(document, "div", "home-action-buttons");
    buttons.append(button(document, "Cancel", () => { if (!justPicked()) this.#dismiss(); }), create, send);
    form.append(field("Title", title), field("Details (optional)", details), assign.element, projects.element, what, feedback, buttons);

    // space is where the ticket will belong: its agent's space first.
    const space = (): TicketSpace | undefined => {
      const { groups } = this.#model;
      return (typeof to === "object" ? openSpace(groups, to.live.herdr, to.live.workspaceID) : undefined) ?? findSpace(groups, from.space);
    };
    // there is a project's ID, or empty once it is deleted.
    const there = (id: string) => this.#model.groups.projects.some((one) => one.id === id) ? id : "";
    const toKey = () => typeof to === "object" ? to.key : to;
    // filled is what the person entered, besides the project.
    const filled = () => JSON.stringify([title.value, details.value, toKey()]);
    const setDefault = () => {
      if (!chosen) project = (typeof to === "object" ? this.#model.latest.get(to.key) : from.project) ?? "";
    };
    setDefault();

    let shown = "";
    const render = () => {
      const { groups, oldCore, terminals, word } = this.#model;
      // The agent keeps its place here if it closes; creating then says so.
      if (typeof to === "object") to = { key: to.key, live: terminals.get(to.key) ?? to.live };
      const agents = Array.from(terminals).filter(([, live]) => live.status !== undefined);
      const place = space();
      const tell = typeof to === "object" && terminals.has(to.key) && canTell(to.live, oldCore);
      if (tell !== telling) {
        if (telling !== undefined) turned = Date.now();
        telling = tell;
        what.hidden = !tell;
        send.hidden = !tell;
        create.textContent = tell ? "Create only" : "Create ticket";
        create.className = tell ? "" : "home-action-primary";
      }
      const key = JSON.stringify([groups, word, agents, to, project, tell, oldCore]);
      if (key === shown) return;
      shown = key;
      const pick = (list: Dropdown, choose: () => void) => () => {
        choose();
        list.open = false;
        picked = Date.now();
        say(undefined);
        render();
        list.focus();
      };
      const own = (text: string) => nameNode(document, { own: true, text });
      const assignTo = (next: Assigned) => pick(assign, () => {
        to = next;
        setDefault();
      });
      assign.show(typeof to === "object" ? agentName(document, to.live) : [own(ownWords[to])], [
        ...(["nobody", "person"] as const).map((who) => ({ label: [own(ownWords[who])], now: to === who, pick: assignTo(who) })),
        ...agents.map(([key, live]) => ({ label: agentName(document, live), now: key === toKey(), pick: assignTo({ key, live }) })),
      ]);
      hint.hidden = tell;
      hint.textContent = typeof to === "object" ? `${to.live.status === "blocked" ? "This agent is blocked. It" : "This agent"} sees it when it checks its tickets. Nothing is typed into its terminal${oldCore && to.live.herdr === "core" ? ": that needs Herdr Core 0.1.20 or newer" : ""}.`
        : to === "person" ? "It shows under For you." : "An agent can take it.";
      const putIn = (id: string) => pick(projects, () => {
        project = id;
        chosen = true;
      });
      const name = (text: string) => {
        const node = element(document, "span");
        node.append(bold(document, text));
        return node;
      };
      const now = groups.projects.find(({ id }) => id === project);
      projects.element.hidden = groups.unreadable;
      projects.show([now ? name(now.name) : followLabel(document, groups, place, word)], [
        { label: [followLabel(document, groups, place, word)], now: !now, pick: putIn("") },
        ...groups.projects.map((one) => ({ label: [name(one.name)], now: one === now, pick: putIn(one.id) })),
      ]);
    };

    const submit = (tell: boolean) => {
      // The buttons just changed, so the tap was meant for what was there before.
      if (saving || justPicked()) return;
      if (Date.now() - turned < doubleTap) {
        turned = Date.now();
        return;
      }
      if (title.value.trim() === "") {
        say("Give it a title.");
        title.focus();
        return;
      }
      if (tell && looked !== toKey() && scrolledTo(what)) {
        looked = toKey();
        turned = Date.now();
        return;
      }
      const menu = findSpace(this.#model.groups, from.space)?.key;
      const body = {
        project: there(project), text: details.value, title: title.value, ...(menu ? { space: menu } : {}),
        ...(typeof to === "object"
          ? { terminal: { herdr: to.live.herdr, pane_id: to.live.paneID, terminal_id: to.live.terminalID }, to: "terminal" }
          : { to }),
        ...(tell ? { send: { text: assignedPreview } } : {}),
      };
      // Sent again because no reply came, the same ticket keeps its key, so it is
      // created only once. It is the same one if only its project was deleted.
      const asks = filled();
      const put = project;
      const key = unsure?.asks === asks && there(unsure.project) === there(put) ? unsure.key : requestKey();
      saving = true;
      say(undefined);
      create.disabled = send.disabled = true;
      focusSheet(this.#host);
      const { forgotten } = this.#failed;
      void this.#actions.create({ ...body, key }).then((result) => {
        saving = false;
        create.disabled = send.disabled = false;
        unsure = result.unsure ? { asks, key, project: put } : undefined;
        const closed = !form.isConnected;
        if (result.ok && result.ticket) {
          if (closed) return;
          this.#dismiss();
          ignoreRest(document);
          this.#actions.created(result.ticket);
          return;
        }
        if (forgotten !== this.#failed.forgotten) return;
        say(result.text ?? "That didn't work. Try again.");
        if (closed) this.#failed.add(() => show(null));
        else focusSheet(this.#host, tell && !send.hidden ? send : create);
      });
    };
    form.addEventListener("submit", (event) => {
      event.preventDefault();
      submit(false);
    });
    const escape = () => {
      const list = [assign, projects].find(({ open }) => open);
      if (!list) return false;
      list.open = false;
      list.focus();
      return true;
    };
    render();
    // A tap beside the sheet doesn't throw away what the person changed.
    const first = filled() + project;
    const show = (returnFocus: HTMLElement | null) => {
      this.#close = openSheet(this.#host, "New ticket", [form], () => { if (filled() + project === first) this.#dismiss(); }, returnFocus);
      this.#escape = escape;
      this.#update = render;
      render();
      focusSheet(this.#host);
    };
    show(document.activeElement as HTMLElement | null);
    title.focus({ preventScroll: true });
  }
}
