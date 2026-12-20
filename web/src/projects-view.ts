import { button, element, escapeCloses, FailedSheets, focusSheet, openSheet } from "./dom";
import { bold, nameNode } from "./ticket-names";
import { fullName } from "./shared-model";
import { filterTickets, findSpace, noGroups, projectsWith, spaceHint, type PlaceWord, type SpaceTicketsItem } from "./projects-model";
import type { TicketGroups, TicketProject, TicketResult, TicketSpace, TicketSummary } from "./tickets-model";

// itemLabel fills a menu item. A project's name comes after Shepherdr's words and
// in its own direction, so it can't pass for another item.
export function itemLabel(document: Document, { own, project }: SpaceTicketsItem): Array<Node | string> {
  return project === undefined ? [own] : [`${own} `, element(document, "bdi", "menu-project", project)];
}

// followLabel is the choice to put a ticket in no project of its own, with the
// projects that gives it.
export function followLabel(document: Document, groups: TicketGroups, space: TicketSpace | undefined, word: PlaceWord): HTMLElement {
  const name = element(document, "span");
  name.append(nameNode(document, { own: true, text: space ? `Follow its ${word}` : "No project" }));
  if (space) {
    const projects = projectsWith(groups, space);
    const small = element(document, "small");
    small.append(bold(document, space.name), projects.length > 0 ? " is in " : " has no project");
    projects.forEach((project, index) => small.append(index > 0 ? ", " : "", bold(document, project.name)));
    name.append(small);
  }
  return name;
}

export interface ProjectSheetsActions {
  remove(body: Record<string, unknown>): Promise<TicketResult>;
  save(body: Record<string, unknown>): Promise<TicketResult>;
}

export interface ProjectSheetsModel {
  groups: TicketGroups;
  tickets: readonly TicketSummary[];
  word: PlaceWord;
}

// names writes spaces for a sentence, such as lantern, engine (closed).
function names(groups: TicketGroups, project: TicketProject, word: PlaceWord): string {
  const list = project.spaces.flatMap((key) => {
    const space = findSpace(groups, key);
    return space ? [space.closed ? `${space.name} (closed)` : space.name] : [];
  });
  return list.length > 0 ? list.join(", ") : `No ${word}s`;
}

// ProjectSheets is Edit projects: the list, and the one form that creates,
// renames, links and unlinks. It opens over Home and Tickets.
export class ProjectSheets {
  readonly #actions: ProjectSheetsActions;
  readonly #document: Document;
  readonly #host: HTMLElement;
  #model: ProjectSheetsModel = { groups: noGroups, tickets: [], word: "space" };
  #returnFocus: HTMLElement | null = null;
  #close: (() => void) | undefined;
  #update: (() => void) | undefined;
  // saving says the open sheet's change is on its way.
  #saving = false;
  // page counts the pages the person has gone to, so a sheet knows when it is no
  // longer over the one it was opened from.
  #page = 0;
  // listed says the open sheet is the list.
  #listed = false;
  // returned says the open sheet came back because its change failed.
  #returned = false;
  // The list has nothing to lose when a failed sheet takes its place.
  readonly #failed: FailedSheets;
  #keydown = (event: KeyboardEvent): void => {
    if (this.#close && escapeCloses(event, this.#document)) this.#dismiss();
  };

  constructor(host: HTMLElement, actions: ProjectSheetsActions) {
    this.#host = host;
    this.#actions = actions;
    this.#document = host.ownerDocument;
    this.#document.addEventListener("keydown", this.#keydown);
    this.#failed = new FailedSheets(this.#document, () => this.#close !== undefined && this.#listed);
  }

  destroy(): void {
    this.close();
    this.#failed.destroy();
    this.#document.removeEventListener("keydown", this.#keydown);
  }

  update(model: ProjectSheetsModel): void {
    this.#model = model;
    this.#update?.();
  }

  // close also forgets a change on its way, and what the person wrote.
  close(): void {
    this.#failed.forget();
    this.#dismiss();
  }

  // #dismiss closes the sheet. A change on its way still says if it fails.
  #dismiss(): void {
    const close = this.#close;
    this.#close = undefined;
    this.#update = undefined;
    this.#saving = false;
    close?.();
  }

  // leavePage closes the sheet when the person goes to another page. With a
  // change on its way it stays, with the focus in it, until that is saved,
  // because if it fails the sheet has what they wrote, and says why. One that
  // came back with that stays until the person closes it or it is saved.
  leavePage(): void {
    this.#page += 1;
    if (this.#saving || this.#returned) focusSheet(this.#host);
    else this.#dismiss();
  }

  // #later is what brings back the sheet that show opens, for #failed, after its
  // change failed while it was closed.
  #later(show: () => void): () => void {
    return () => {
      this.#returnFocus = null;
      show();
      this.#returned = true;
    };
  }

  // openList shows every project, and New project.
  openList(): void {
    this.#returnFocus = this.#document.activeElement as HTMLElement | null;
    this.#showList();
  }

  // openNew is New project with one space ticked.
  openNew(space: string): void {
    this.#returnFocus = this.#document.activeElement as HTMLElement | null;
    this.#showEditor(undefined, [space], () => this.#dismiss());
  }

  #open(title: string, content: readonly HTMLElement[], update: (() => void) | undefined, dismiss: () => void): void {
    this.#saving = false;
    this.#listed = false;
    this.#returned = false;
    this.#close = openSheet(this.#host, title, content, dismiss, this.#returnFocus);
    this.#update = update;
    update?.();
  }

  #showList(): void {
    const document = this.#document;
    const copy = element(document, "p", "home-action-copy");
    const list = element(document, "div", "t-pick");
    const done = button(document, "Close", () => this.#dismiss());
    const create = button(document, "New project", () => this.#showEditor(undefined, [], () => this.#showList()), "home-action-primary");
    const buttons = element(document, "div", "home-action-buttons");
    buttons.append(done, create);
    let shown = "";
    this.#open("Edit projects", [copy, list, buttons], () => {
      const { groups, word } = this.#model;
      const key = JSON.stringify([groups, word]);
      if (key === shown) return;
      shown = key;
      copy.textContent = groups.unreadable ? "Shepherdr can't read its projects, so they can't be changed. Its log says why."
        : `A project is a name and a list of ${word}s. It shows their tickets together.`;
      list.hidden = groups.projects.length === 0;
      create.hidden = groups.unreadable;
      const focused = (document.activeElement as HTMLElement | null)?.dataset.project;
      list.replaceChildren(...groups.projects.map((project) => {
        const row = button(document, "", () => this.#showEditor(project, project.spaces, () => this.#showList()));
        row.dataset.project = project.id;
        const name = element(document, "span");
        name.append(bold(document, project.name), element(document, "small", undefined, names(groups, project, word)));
        if (project.by.from) {
          const by = element(document, "small", undefined, "Created by ");
          by.append(nameNode(document, { own: false, text: fullName(project.by.from) }));
          name.append(by);
        }
        row.append(name);
        return row;
      }));
      if (focused) Array.from(list.querySelectorAll<HTMLElement>("button")).find((row) => row.dataset.project === focused)?.focus({ preventScroll: true });
    }, () => this.#dismiss());
    this.#listed = true;
    (create.hidden ? done : create).focus({ preventScroll: true });
  }

  // #backOrClose goes back to an earlier sheet, unless the person has gone to
  // another page since: then it only closes.
  #backOrClose(back: () => void): () => void {
    const page = this.#page;
    return () => page === this.#page ? back() : this.#dismiss();
  }

  // #showEditor edits project, or a new one. What the person typed and ticked
  // stays while the page updates, also when another device changes the project:
  // then it says how the project is now, and Save replaces only that.
  #showEditor(project: TicketProject | undefined, linked: readonly string[], back: () => void): void {
    const document = this.#document;
    const leave = this.#backOrClose(back);
    const ticked = new Set(linked);
    let seen = project;
    let saving = false;
    let touched = false;

    const form = element(document, "form", "home-action-form");
    const field = element(document, "label", "home-action-field");
    const input = element(document, "input");
    input.type = "text";
    input.autocomplete = "off";
    input.value = project?.name ?? "";
    input.addEventListener("input", () => { touched = true; });
    field.append(element(document, "span", undefined, "Name"), input);
    const spaces = element(document, "fieldset", "t-ticks");
    const changed = element(document, "p", "home-action-warning");
    changed.setAttribute("role", "status");
    changed.hidden = true;
    const feedback = element(document, "p", "home-action-help");
    feedback.setAttribute("role", "status");
    feedback.hidden = true;
    const say = (text: string | undefined) => {
      feedback.hidden = text === undefined;
      feedback.textContent = text ?? "";
    };
    const save = button(document, "Save", () => undefined, "home-action-primary");
    save.type = "submit";
    const cancel = button(document, "Cancel", leave);
    const buttons = element(document, "div", "home-action-buttons");
    if (project) buttons.append(button(document, "Delete project", () => {
      const returned = this.#returned;
      this.#confirmDelete(seen!, returned, () => {
        open();
        if (returned) this.#returned = true;
      }, () => this.#failed.drop(later));
    }, "t-delete"));
    buttons.append(cancel, save);
    form.append(changed, field, spaces, feedback, buttons);

    let shown = "";
    const render = () => {
      const { groups, word } = this.#model;
      const now = project && groups.projects.find(({ id }) => id === project.id);
      if (project && !now) {
        changed.hidden = false;
        changed.textContent = "This project was deleted in another window or on another device.";
        save.hidden = true;
      } else if (now && seen && now.revision > seen.revision && !saving) {
        seen = now;
        changed.hidden = false;
        changed.replaceChildren("This project was changed in another window or on another device. It is now ", bold(document, now.name),
          ", with ", bold(document, names(groups, now, word)), ". Your changes are still here. Save replaces what it is now; Cancel keeps it.");
      }
      const key = JSON.stringify([groups.spaces, word, [...ticked]]);
      if (key === shown) return;
      shown = key;
      const gone = [...ticked].filter((tick) => !findSpace(groups, tick));
      for (const tick of gone) ticked.delete(tick);
      if (gone.length > 0) say(`A ${word} you ticked has closed, so it isn't listed any more.`);
      const focused = (document.activeElement as HTMLInputElement | null)?.dataset?.space;
      const heading = element(document, "legend", undefined, word === "space" ? "Spaces" : "Workspaces");
      const list = element(document, "div", "t-pick");
      const row = (space: TicketSpace) => {
        const label = element(document, "label");
        const tick = element(document, "input");
        tick.type = "checkbox";
        tick.checked = ticked.has(space.key);
        tick.dataset.space = space.key;
        tick.addEventListener("change", () => {
          touched = true;
          if (tick.checked) ticked.add(space.key);
          else ticked.delete(space.key);
          render();
        });
        const name = element(document, "span");
        name.append(bold(document, space.name));
        const parent = findSpace(groups, space.parent);
        const hint = parent && ticked.has(parent.key) ? `Included with ${parent.name}` : spaceHint(groups, space);
        if (hint) name.append(element(document, "small", undefined, hint));
        if (space.closed) name.append(element(document, "small", undefined, "Closed"));
        label.append(tick, name);
        return label;
      };
      list.append(...groups.spaces.map(row));
      const scroll = spaces.querySelector(".t-pick")?.scrollTop ?? 0;
      spaces.replaceChildren(heading, groups.spaces.length > 0 ? list : element(document, "p", "home-action-help", `No ${word}s are open.`));
      list.scrollTop = scroll;
      if (focused) Array.from(list.querySelectorAll("input")).find((node) => node.dataset.space === focused)?.focus({ preventScroll: true });
    };

    form.addEventListener("submit", (event) => {
      event.preventDefault();
      if (saving) return;
      if (input.value.trim() === "") {
        say("Give it a name.");
        input.focus();
        return;
      }
      saving = true;
      this.#saving = true;
      say(undefined);
      save.disabled = true;
      focusSheet(this.#host);
      const { forgotten } = this.#failed;
      void this.#actions.save({ name: input.value, spaces: [...ticked], ...(seen ? { id: seen.id, revision: seen.revision } : {}) }).then((result) => {
        saving = false;
        save.disabled = false;
        const closed = !form.isConnected;
        if (!closed) this.#saving = false;
        if (result.ok) {
          if (!closed) leave();
          return;
        }
        if (forgotten !== this.#failed.forgotten) return;
        // Another device's change is told above the form, with how it is now.
        if (result.reason !== "stale") say(result.text ?? "That didn't work. Try again.");
        else say("Nothing was saved, because this project has changed since you opened it.");
        if (closed) {
          this.#failed.add(later);
          return;
        }
        this.#update?.();
        focusSheet(this.#host, save);
      });
    });
    // A tap beside the sheet doesn't throw away what the person changed.
    const show = () => {
      this.#open(project ? "Edit project" : "New project", [form], render, () => { if (!touched) leave(); });
      // Open again before it came back by itself, it has what that would have had.
      this.#returned = this.#failed.drop(later);
      focusSheet(this.#host);
    };
    const later = this.#later(show);
    const open = () => {
      show();
      input.focus({ preventScroll: true });
    };
    open();
  }

  // #confirmDelete asks before deleting project. back goes back to its editor, and
  // deleted says there is nothing to go back to. With returned, that editor came
  // back with what the person wrote, so this stays over the next page as it does.
  #confirmDelete(project: TicketProject, returned: boolean, back: () => void, deleted: () => void): void {
    const document = this.#document;
    const page = this.#page;
    const leave = returned ? back : this.#backOrClose(back);
    const done = this.#backOrClose(() => this.#showList());
    const count = filterTickets(this.#model.tickets, this.#model.groups, { project: project.id }).length;
    const copy = element(document, "p", "home-action-copy");
    copy.append("Delete ", bold(document, project.name), "? ", count === 0 ? "It shows no tickets." : count === 1
      ? `It shows 1 ticket, which stays. It follows its ${this.#model.word} again, or has no project.`
      : `It shows ${count} tickets, and they all stay. They follow their ${this.#model.word}s again, or have no project.`);
    const feedback = element(document, "p", "home-action-help");
    feedback.setAttribute("role", "status");
    feedback.hidden = true;
    const cancel = button(document, "Cancel", leave);
    const remove = button(document, "Delete project", () => {
      remove.disabled = true;
      focusSheet(this.#host);
      this.#saving = true;
      const { forgotten } = this.#failed;
      void this.#actions.remove({ id: project.id, revision: project.revision }).then((result) => {
        remove.disabled = false;
        const closed = !copy.isConnected;
        if (!closed) this.#saving = false;
        if (result.ok || result.reason === "not_found") {
          deleted();
          if (!closed) done();
          return;
        }
        if (forgotten !== this.#failed.forgotten) return;
        feedback.hidden = false;
        feedback.textContent = result.reason !== "stale" ? result.text ?? "That didn't work. Try again."
          : `This project has changed since you opened it, so it wasn't deleted.${page === this.#page ? " Cancel to look at it again." : ""}`;
        if (closed) this.#failed.add(later);
        else focusSheet(this.#host, remove);
      });
    }, "home-action-primary");
    const buttons = element(document, "div", "home-action-buttons");
    buttons.append(cancel, remove);
    const show = () => {
      this.#open("Delete project", [copy, feedback, buttons], undefined, leave);
      this.#returned = returned;
      focusSheet(this.#host);
    };
    const later = this.#later(show);
    show();
    cancel.focus({ preventScroll: true });
  }
}
