import { agentNote } from "./agent-note";
import { coverPage, doubleTap, escapeCloses, sheetClosing } from "./dom";
import { terminalReaderForDevice } from "./terminal/device";
import { readTerminalScreenReader, saveTerminalScreenReader } from "./terminal/screen-reader";

export interface NotificationEvents {
  blocked: boolean;
  done: boolean;
  error: boolean;
  file_shared: boolean;
  idle: boolean;
  ticket_assigned: boolean;
  ticket_commented: boolean;
  ticket_created: boolean;
  ticket_dropped: boolean;
  ticket_finished: boolean;
  ticket_for_you: boolean;
  ticket_open: boolean;
  ticket_paused: boolean;
  ticket_started: boolean;
  ticket_stopped: boolean;
  trusted_sign_in_added: boolean;
  trusted_sign_in_removed: boolean;
  unknown: boolean;
  working: boolean;
  workspace_closed: boolean;
  workspace_opened: boolean;
}

export interface PushSubscriptionData {
  endpoint: string;
  expirationTime: number | null;
  keys: { auth: string; p256dh: string };
}

export interface NotificationConfig {
  contact?: string;
  public_key?: string;
  setup: boolean;
  unavailable?: boolean;
}

export interface NotificationSettings {
  enabled: boolean;
  events: NotificationEvents;
}

export interface BrowserPushSubscription {
  data(): PushSubscriptionData;
  unsubscribe(): Promise<boolean>;
}

export interface NotificationPlatform {
  dismissed(): boolean;
  dismiss(): void;
  existingSubscription(): Promise<BrowserPushSubscription | undefined>;
  iosBrowserTab(): boolean;
  permission(): NotificationPermission;
  requestPermission(): Promise<NotificationPermission>;
  refreshWorker(): Promise<void>;
  subscribe(publicKey: string): Promise<BrowserPushSubscription>;
  supported(): boolean;
}

export interface NotificationAPI {
  config(): Promise<NotificationConfig>;
  read(endpoint: string): Promise<NotificationSettings>;
  remove(endpoint: string): Promise<void>;
  save(subscription: PushSubscriptionData, events: NotificationEvents): Promise<void>;
}

const dismissedKey = "shepherdr.notifications.not-now";

export const defaultNotificationEvents: NotificationEvents = {
  blocked: true,
  done: true,
  error: true,
  file_shared: false,
  idle: false,
  ticket_assigned: true,
  ticket_commented: false,
  ticket_created: false,
  ticket_dropped: false,
  ticket_finished: false,
  ticket_for_you: true,
  ticket_open: false,
  ticket_paused: false,
  ticket_started: false,
  ticket_stopped: true,
  trusted_sign_in_added: true,
  trusted_sign_in_removed: true,
  unknown: false,
  working: false,
  workspace_closed: false,
  workspace_opened: false,
};

export function invitationEligible(
  config: NotificationConfig,
  supported: boolean,
  permission: NotificationPermission,
  dismissed: boolean,
): boolean {
  return config.setup && !config.unavailable && supported && permission === "default" && !dismissed;
}

class BrowserNotificationAPI implements NotificationAPI {
  async config(): Promise<NotificationConfig> {
    const response = await notificationRequest("/api/notifications/config", "POST", {});
    const value = asObject(response);
    return {
      setup: value.setup === true,
      ...(typeof value.contact === "string" ? { contact: value.contact } : {}),
      ...(typeof value.public_key === "string" ? { public_key: value.public_key } : {}),
      ...(value.unavailable === true ? { unavailable: true } : {}),
    };
  }

  async read(endpoint: string): Promise<NotificationSettings> {
    const value = asObject(await notificationRequest("/api/notifications/settings/read", "POST", { endpoint }));
    return { enabled: value.enabled === true, events: parseEvents(value.events) };
  }

  async save(subscription: PushSubscriptionData, events: NotificationEvents): Promise<void> {
    await notificationRequest("/api/notifications/settings", "POST", { events, subscription });
  }

  async remove(endpoint: string): Promise<void> {
    await notificationRequest("/api/notifications/settings", "DELETE", { endpoint });
  }
}

class BrowserNotificationPlatform implements NotificationPlatform {
  dismissed(): boolean {
    try {
      return window.localStorage.getItem(dismissedKey) === "1";
    } catch {
      return false;
    }
  }

  dismiss(): void {
    try {
      window.localStorage.setItem(dismissedKey, "1");
    } catch {
      // The invitation remains dismissed for this rendered visit.
    }
  }

  supported(): boolean {
    return "serviceWorker" in navigator && "PushManager" in window && "Notification" in window;
  }

  permission(): NotificationPermission {
    return "Notification" in window ? Notification.permission : "denied";
  }

  requestPermission(): Promise<NotificationPermission> {
    return Notification.requestPermission();
  }

  async refreshWorker(): Promise<void> {
    const registration = await navigator.serviceWorker.register("/service-worker.js", { scope: "/" });
    await registration.update();
  }

  iosBrowserTab(): boolean {
    const ios = /iPad|iPhone|iPod/.test(navigator.userAgent) ||
      (navigator.platform === "MacIntel" && navigator.maxTouchPoints > 1);
    const standalone = (navigator as Navigator & { standalone?: boolean }).standalone === true;
    return ios && !standalone;
  }

  async existingSubscription(): Promise<BrowserPushSubscription | undefined> {
    const registration = await navigator.serviceWorker.getRegistration("/");
    const subscription = await registration?.pushManager.getSubscription();
    return subscription ? wrapSubscription(subscription) : undefined;
  }

  async subscribe(publicKey: string): Promise<BrowserPushSubscription> {
    const registration = await navigator.serviceWorker.register("/service-worker.js", { scope: "/" });
    await navigator.serviceWorker.ready;
    const subscription = await registration.pushManager.subscribe({
      applicationServerKey: decodePublicKey(publicKey),
      userVisibleOnly: true,
    });
    return wrapSubscription(subscription);
  }
}

export interface TerminalSettingsBrowser {
  touch(): boolean;
  storage(): Storage;
}

export class NotificationsController {
  readonly #api: NotificationAPI;
  readonly #document: Document;
  readonly #platform: NotificationPlatform;
  readonly #root: HTMLElement;
  readonly #browser: TerminalSettingsBrowser;

  #config: NotificationConfig | undefined;
  #busy = false;
  #dialogOpen = false;
  #dismissedForVisit = false;
  #events = { ...defaultNotificationEvents };
  #present: PresentHerdrs = { tui: false, core: false };
  #devicesAvailable = false;
  // expanded are the open sections of Settings. All are closed at first.
  readonly #expanded = new Set<SettingsSection>();
  #agentNoteCopied: string | undefined;
  readonly #waking: TicketSetting;
  readonly #assigning: TicketSetting;
  #openDevices: ((host: HTMLElement, closeSettings: () => void) => void) | undefined;
  #closeDevices: (() => void) | undefined;
  #focusSection: SettingsSection | undefined;
  // moved is when a section last opened or closed, which moves the others.
  #moved = -Infinity;
  #returnFocus: HTMLElement | undefined;
  #subscription: BrowserPushSubscription | undefined;

  constructor(
    root: HTMLElement,
    api: NotificationAPI = new BrowserNotificationAPI(),
    platform: NotificationPlatform = new BrowserNotificationPlatform(),
    browser: TerminalSettingsBrowser = { touch: () => terminalReaderForDevice(), storage: () => window.localStorage },
  ) {
    this.#root = root;
    this.#browser = browser;
    this.#document = root.ownerDocument;
    this.#api = api;
    this.#platform = platform;
    this.#waking = new TicketSetting(this.#document, "waking", "Wake watching agents",
      "When a ticket changes, Shepherdr tells the agents watching it once they're idle or done, or right away for the agent assigned to it. It types without a tap, so it can also submit text left unfinished in their terminal. Applies to every device.");
    this.#assigning = new TicketSetting(this.#document, "assigning", "Let agents assign tickets to each other",
      "An agent can give a ticket to another agent. While Wake watching agents is on, Shepherdr then types its one-line notice in that agent's terminal, even if that agent never watched the ticket. Applies to every device.");
  }

  // setWakingHandler saves Wake watching agents for every device.
  setWakingHandler(save: (on: boolean) => Promise<{ ok: boolean; text?: string }>): void {
    this.#waking.save = save;
  }

  // setAssigningHandler saves Let agents assign tickets to each other for every
  // device.
  setAssigningHandler(save: (on: boolean) => Promise<{ ok: boolean; text?: string }>): void {
    this.#assigning.save = save;
  }

  // setTicketSettings shows the settings as Shepherdr has them, or with undefined,
  // while there are no tickets, leaves them out.
  setTicketSettings(on: { assigning: boolean; waking: boolean } | undefined): void {
    const { shown } = this.#waking;
    this.#waking.set(on?.waking);
    this.#assigning.set(on?.assigning);
    if (this.#dialogOpen && shown !== this.#waking.shown) this.#renderSettings();
  }

  // setPresent words the settings for the Herdrs this browser can see. One set
  // of settings covers both, so the words name each Herdr that is present.
  setPresent(present: PresentHerdrs): void {
    if (this.#present.tui === present.tui && this.#present.core === present.core) return;
    this.#present = { ...present };
    if (!this.#busy) this.#render();
  }

  async init(): Promise<void> {
    const workerRefresh = this.#platform.supported()
      ? this.#platform.refreshWorker().catch(() => undefined)
      : Promise.resolve();
    try {
      this.#config = await this.#api.config();
    } catch {
      this.#config = { setup: false, unavailable: true };
    }
    this.#render();
    await workerRefresh;
  }

  setDeviceSettingsHandler(
    open: (host: HTMLElement, closeSettings: () => void) => void,
    close: () => void,
  ): void {
    this.#openDevices = open;
    this.#closeDevices = close;
  }

  setDeviceSettingsAvailable(available: boolean): void {
    if (!available && this.#expanded.delete("devices")) this.#closeDevices?.();
    this.#devicesAvailable = available;
    if (this.#dialogOpen) this.#renderSettings();
  }

  openSettings(): void {
    const HTMLElementConstructor = this.#document.defaultView?.HTMLElement;
    this.#returnFocus = HTMLElementConstructor && this.#document.activeElement instanceof HTMLElementConstructor
      ? this.#document.activeElement
      : undefined;
    this.#expanded.clear();
    this.#agentNoteCopied = undefined;
    this.#dialogOpen = true;
    this.#renderSettings();
    void this.#loadSettings();
  }

  #closeSettings(): void {
    this.#dialogOpen = false;
    sheetClosing(this.#document);
    if (this.#expanded.has("devices")) this.#closeDevices?.();
    this.#expanded.clear();
    this.#render();
    this.#returnFocus?.focus({ preventScroll: true });
    this.#returnFocus = undefined;
  }

  async #loadSettings(): Promise<void> {
    if (!this.#config) await this.init();
    if (!this.#dialogOpen || !this.#config?.setup || this.#config.unavailable ||
      !this.#platform.supported() || this.#platform.iosBrowserTab()) {
      this.#renderSettings();
      return;
    }
    if (this.#platform.permission() !== "granted") {
      this.#renderSettings();
      return;
    }
    try {
      this.#subscription = await this.#platform.existingSubscription();
      if (this.#subscription) {
        const settings = await this.#api.read(this.#subscription.data().endpoint);
        if (settings.enabled) this.#events = settings.events;
        else this.#subscription = undefined;
      }
      this.#renderSettings();
    } catch {
      this.#subscription = undefined;
      this.#renderSettings("Could not load notification settings. Try again.");
    }
  }

  async #turnOn(): Promise<void> {
    if (this.#busy) return;
    this.#busy = true;
    this.#expanded.add("notifications");
    let permission: NotificationPermission;
    try {
      permission = await this.#platform.requestPermission();
    } catch {
      this.#busy = false;
      this.#dialogOpen = true;
      this.#renderSettings("Notifications could not be turned on. Try again.");
      return;
    }
    if (permission !== "granted") {
      this.#busy = false;
      this.#dialogOpen = true;
      this.#renderSettings();
      return;
    }
    if (!this.#config?.public_key) {
      this.#busy = false;
      this.#dialogOpen = true;
      this.#renderSettings("Notifications are not ready. Try again after Shepherdr restarts.");
      return;
    }
    this.#dialogOpen = true;
    this.#renderSettings("Turning on notifications…");
    let subscription: BrowserPushSubscription | undefined;
    try {
      const existing = await this.#platform.existingSubscription();
      if (existing) {
        const prior = await this.#api.read(existing.data().endpoint);
        if (prior.enabled) {
          subscription = existing;
          this.#events = prior.events;
        } else {
          await existing.unsubscribe();
        }
      }
      subscription ??= await this.#platform.subscribe(this.#config.public_key);
      await this.#api.save(subscription.data(), this.#events);
      this.#subscription = subscription;
      this.#busy = false;
      this.#renderSettings();
    } catch {
      if (subscription && subscription !== this.#subscription) await subscription.unsubscribe().catch(() => false);
      this.#busy = false;
      this.#renderSettings("Notifications could not be turned on. Try again.");
    }
  }

  async #save(form: HTMLFormElement): Promise<void> {
    if (!this.#subscription || this.#busy) return;
    const next = eventsFromForm(form, this.#events, this.#present);
    this.#busy = true;
    this.#renderSettings("Saving notification settings…");
    try {
      await this.#api.save(this.#subscription.data(), next);
      this.#events = next;
      this.#busy = false;
      this.#renderSettings("Notification settings saved.");
    } catch {
      this.#busy = false;
      this.#renderSettings("Settings were not saved. Your previous choices are still active.");
    }
  }

  async #turnOff(): Promise<void> {
    if (!this.#subscription || this.#busy) return;
    const subscription = this.#subscription;
    this.#busy = true;
    this.#renderSettings("Turning off notifications…");
    try {
      await this.#api.remove(subscription.data().endpoint);
    } catch {
      this.#busy = false;
      this.#renderSettings("Notifications were not turned off. Try again.");
      return;
    }
    this.#subscription = undefined;
    this.#busy = false;
    try {
      await subscription.unsubscribe();
      this.#renderSettings("Notifications are off for this browser.");
    } catch {
      this.#renderSettings("Notifications are off in Shepherdr, but this browser could not finish unsubscribing.");
    }
  }

  #render(): void {
    if (this.#dialogOpen) {
      this.#renderSettings();
      return;
    }
    const config = this.#config;
    const eligible = config && invitationEligible(
      config,
      this.#platform.supported() && !this.#platform.iosBrowserTab(),
      this.#platform.permission(),
      this.#dismissedForVisit || this.#platform.dismissed(),
    );
    if (!eligible) {
      this.#root.replaceChildren();
      coverPage(this.#document);
      return;
    }
    const invitation = element(this.#document, "aside", "notification-invitation");
    invitation.setAttribute("aria-label", "Notifications invitation");
    const copy = element(this.#document, "div");
    copy.append(
      element(this.#document, "strong", undefined, "Stay close to the work"),
      element(this.#document, "p", undefined, `Get an alert when a ${placeWord(this.#present)} needs attention or finishes.`),
    );
    const actions = element(this.#document, "div", "notification-invitation-actions");
    actions.append(
      action(this.#document, "Turn on notifications", () => void this.#turnOn()),
      action(this.#document, "Not now", () => {
        this.#dismissedForVisit = true;
        this.#platform.dismiss();
        this.#render();
      }),
    );
    invitation.append(copy, actions);
    this.#root.replaceChildren(invitation);
    coverPage(this.#document);
  }

  #renderSettings(message?: string): void {
    if (!this.#dialogOpen) return;
    const scrollTop = this.#root.querySelector<HTMLElement>(".notification-panel")?.scrollTop ?? 0;
    const layer = element(this.#document, "div", "notification-layer");
    const panel = element(this.#document, "section", "notification-panel");
    panel.setAttribute("role", "dialog");
    panel.setAttribute("aria-modal", "true");
    panel.setAttribute("aria-labelledby", "settings-title");
    panel.tabIndex = -1;
    const heading = element(this.#document, "h2", undefined, "Settings");
    heading.id = "settings-title";
    const close = action(this.#document, "Close", () => this.#closeSettings(), "notification-close");
    const header = element(this.#document, "header", "notification-panel-header");
    header.append(heading, close);
    panel.append(header);
    const { section: notificationSection, content: notificationContent } = this.#section("notifications", "Notifications");
    if (notificationContent) {
      notificationContent.append(element(
        this.#document,
        "p",
        "notification-scope",
        "These settings apply only to this browser or installed app.",
      ));

      const config = this.#config;
      if (!config) {
        notificationContent.append(element(this.#document, "p", undefined, message ?? "Loading notification settings…"));
      } else if (config.unavailable) {
        notificationContent.append(element(this.#document, "p", undefined, "Notifications unavailable. Check Shepherdr on the machine where it is running."));
      } else if (!config.setup) {
        const setup = element(this.#document, "p");
        setup.append(
          "Notifications aren't set up. On the machine running Shepherdr, start it with ",
          element(this.#document, "code", undefined, "-vapid-contact"),
          " and a contact email or website.",
        );
        notificationContent.append(setup);
      } else if (this.#platform.iosBrowserTab()) {
        notificationContent.append(element(this.#document, "p", undefined, "Add Shepherdr to your Home Screen, then open it there."));
      } else if (!this.#platform.supported()) {
        notificationContent.append(element(
          this.#document,
          "p",
          undefined,
          "Notifications aren't available in this browser.",
        ));
      } else if (this.#platform.permission() === "denied") {
        notificationContent.append(element(
          this.#document,
          "p",
          undefined,
          "Notifications are blocked in this browser. Allow them in browser settings.",
        ));
      } else if (!this.#subscription) {
        const turnOn = action(this.#document, "Turn on notifications", () => void this.#turnOn(), "notification-primary");
        turnOn.disabled = this.#busy;
        notificationContent.append(
          element(this.#document, "p", undefined, message ?? "Choose which events matter after notifications are on."),
          turnOn,
        );
      } else {
        const form = element(this.#document, "form", "notification-form");
        const fields = element(this.#document, "fieldset");
        fields.append(element(this.#document, "legend", undefined, "Notify me when"));
        for (const [name, label] of shownEventChoices(this.#present)) {
          fields.append(eventCheckbox(this.#document, name, label, this.#events[name]));
        }
        const buttons = element(this.#document, "div", "notification-form-actions");
        const save = action(this.#document, "Save", () => undefined, "notification-primary");
        save.type = "submit";
        buttons.append(save, action(this.#document, "Turn off notifications", () => void this.#turnOff()));
        const ticketFields = element(this.#document, "fieldset", "ticket-events");
        ticketFields.append(element(this.#document, "legend", undefined, "Notify me when a ticket is"));
        for (const [name, label] of ticketChoices) {
          ticketFields.append(eventCheckbox(this.#document, name, label, this.#events[name]));
        }
        form.append(fields, ticketFields, buttons);
        for (const control of Array.from(form.querySelectorAll<HTMLInputElement | HTMLButtonElement>("input, button"))) {
          control.disabled = this.#busy;
        }
        form.addEventListener("submit", (event) => {
          event.preventDefault();
          void this.#save(form);
        });
        notificationContent.append(form);
        if (message) notificationContent.append(element(this.#document, "p", "notification-feedback", message));
      }
    }

    panel.append(notificationSection);
    if (this.#waking.shown) {
      const { section, content } = this.#section("tickets", "Tickets");
      content?.append(this.#waking.element, this.#assigning.element);
      panel.append(section);
    }
    if (this.#browser.touch()) panel.append(this.#terminalSection());
    let devicesHost: HTMLElement | undefined;
    if (this.#devicesAvailable && this.#openDevices) {
      const { section, content } = this.#section("devices", "Devices");
      devicesHost = content;
      panel.append(section);
    }
    panel.append(this.#agentsSection());

    layer.append(panel);
    // A tap right after a section opened or closed was meant for what was there
    // before, or is the rest of a double tap. It presses nothing and gives nothing
    // the focus.
    for (const type of ["mousedown", "click"] as const) {
      layer.addEventListener(type, (event) => {
        if (Date.now() - this.#moved >= doubleTap) return;
        this.#moved = Date.now();
        event.stopImmediatePropagation();
        event.preventDefault();
      }, true);
    }
    layer.addEventListener("click", (event) => {
      if (event.target === layer) this.#closeSettings();
    });
    layer.addEventListener("keydown", (event) => {
      if (escapeCloses(event, this.#document)) this.#closeSettings();
    });
    this.#root.replaceChildren(layer);
    coverPage(this.#document);
    panel.scrollTop = scrollTop;
    if (devicesHost) this.#openDevices?.(devicesHost, () => this.#closeSettings());
    const sectionToFocus = this.#focusSection;
    this.#focusSection = undefined;
    if (sectionToFocus) {
      panel.querySelector<HTMLButtonElement>(`[data-settings-section="${sectionToFocus}"]`)?.focus({ preventScroll: true });
    } else {
      panel.focus({ preventScroll: true });
    }
  }

  // section is one folding section of Settings. It has content only while open.
  #section(name: SettingsSection, label: string): { section: HTMLElement; content: HTMLElement | undefined } {
    const section = element(this.#document, "section", `settings-section settings-${name}`);
    const heading = element(this.#document, "h3");
    const toggle = action(this.#document, label, () => this.#toggleSection(name), "settings-section-toggle");
    const open = this.#expanded.has(name);
    toggle.setAttribute("aria-expanded", String(open));
    toggle.setAttribute("aria-controls", `settings-${name}-content`);
    toggle.dataset.settingsSection = name;
    heading.append(toggle);
    section.append(heading);
    if (!open) return { section, content: undefined };
    const content = element(this.#document, "div", "settings-section-content");
    content.id = `settings-${name}-content`;
    section.append(content);
    return { section, content };
  }

  // terminalSection is shown only on touch devices, where the full terminal
  // leaves screen-reader support off unless this browser turns it on.
  #terminalSection(): HTMLElement {
    const { section, content } = this.#section("terminal", "Terminal");
    if (!content) return section;
    const field = element(this.#document, "label", "settings-choice");
    const input = element(this.#document, "input");
    input.type = "checkbox";
    input.checked = readTerminalScreenReader(this.#browser.storage);
    input.setAttribute("aria-describedby", "settings-terminal-hint");
    input.addEventListener("change", () => saveTerminalScreenReader(input.checked, this.#browser.storage));
    field.append(input, element(this.#document, "span", undefined, "Screen reader support in the full terminal"));
    const hint = element(
      this.#document,
      "p",
      "notification-scope settings-choice-hint",
      "Helps screen readers. While it's on, emoji, suggestions or dictation from some phone keyboards may not reach the terminal. Applies only to this browser.",
    );
    hint.id = "settings-terminal-hint";
    content.append(field, hint);
    return section;
  }

  // agentsSection shows the note agents need to find `shepherdr share`, to
  // paste into their global instructions. Shepherdr never edits those files.
  #agentsSection(): HTMLElement {
    const { section, content } = this.#section("agents", "For your agents");
    if (!content) return section;
    const help = element(this.#document, "p");
    help.append(
      "So agents can share files with you and ask you things with tickets, paste this into their global instructions, such as ",
      element(this.#document, "code", undefined, "~/.claude/CLAUDE.md"),
      " or ",
      element(this.#document, "code", undefined, "~/.codex/AGENTS.md"),
      ". Shepherdr doesn't edit those files.",
    );
    const note = element(this.#document, "pre", "agent-note", agentNote);
    note.tabIndex = 0;
    const copy = action(this.#document, "Copy", () => {
      void (async () => {
        try {
          await navigator.clipboard.writeText(agentNote);
          this.#agentNoteCopied = "Copied.";
        } catch {
          this.#agentNoteCopied = "Couldn't copy. Select the text and copy it.";
        }
        this.#focusSection = "agents";
        this.#renderSettings();
      })();
    }, "notification-primary agent-note-copy");
    content.append(help, note, copy);
    if (this.#agentNoteCopied) {
      const feedback = element(this.#document, "p", "notification-feedback", this.#agentNoteCopied);
      feedback.setAttribute("role", "status");
      content.append(feedback);
    }
    return section;
  }

  #toggleSection(section: SettingsSection): void {
    if (!this.#expanded.delete(section)) this.#expanded.add(section);
    else if (section === "devices") this.#closeDevices?.();
    if (section === "agents") this.#agentNoteCopied = undefined;
    this.#focusSection = section;
    this.#renderSettings();
    this.#moved = Date.now();
  }
}

type SettingsSection = "agents" | "devices" | "notifications" | "terminal" | "tickets";

// TicketSetting is a switch about tickets that every device shares. It is one node
// for as long as the page is open, so what arrives while Settings is open changes
// only its box.
class TicketSetting {
  readonly element: HTMLElement;
  save: ((on: boolean) => Promise<{ ok: boolean; text?: string }>) | undefined;
  readonly #input: HTMLInputElement;
  readonly #feedback: HTMLElement;
  #on: boolean | undefined;
  #saving = false;

  constructor(document: Document, name: string, label: string, help: string) {
    this.element = element(document, "div", `settings-${name}`);
    const field = element(document, "label", "settings-choice");
    this.#input = element(document, "input");
    this.#input.type = "checkbox";
    this.#input.setAttribute("aria-describedby", `settings-${name}-hint`);
    // While it is saved the box only looks disabled: a disabled one would lose the
    // focus, and Escape would no longer close Settings.
    this.#input.addEventListener("click", (event) => { if (this.#saving) event.preventDefault(); });
    this.#input.addEventListener("change", () => void this.#change());
    field.append(this.#input, element(document, "span", undefined, label));
    const hint = element(document, "p", "notification-scope settings-choice-hint", help);
    hint.id = `settings-${name}-hint`;
    this.#feedback = element(document, "p", "notification-feedback");
    this.#feedback.setAttribute("role", "status");
    this.#feedback.hidden = true;
    this.element.append(field, hint, this.#feedback);
  }

  get shown(): boolean {
    return this.#on !== undefined;
  }

  set(on: boolean | undefined): void {
    this.#on = on;
    if (!this.#saving) this.#input.checked = on === true;
  }

  // #change shows the choice once Shepherdr confirms it.
  async #change(): Promise<void> {
    const on = this.#input.checked;
    this.#saving = true;
    this.#input.setAttribute("aria-disabled", "true");
    this.#feedback.hidden = true;
    const result = await this.save?.(on);
    this.#saving = false;
    this.#input.removeAttribute("aria-disabled");
    if (result?.ok) this.#on = on;
    this.#input.checked = this.#on === true;
    this.#feedback.hidden = result?.ok === true;
    this.#feedback.textContent = result?.ok ? "" : result?.text ?? "That didn't work. Try again.";
  }
}

const eventChoices: ReadonlyArray<[keyof NotificationEvents, string]> = [
  ["working", "working"],
  ["blocked", "blocked"],
  ["error", "error"],
  ["idle", "idle"],
  ["done", "done"],
  ["unknown", "unknown"],
  ["workspace_opened", "Workspace opened"],
  ["workspace_closed", "Workspace closed"],
  ["trusted_sign_in_added", "Trusted sign-in added"],
  ["trusted_sign_in_removed", "Trusted sign-in removed"],
  ["file_shared", "File shared"],
];

// Herdr's status words, which the page shows in the status font.
const statusEvents: ReadonlySet<keyof NotificationEvents> = new Set(["working", "blocked", "error", "idle", "done", "unknown"]);

const ticketChoices: ReadonlyArray<[keyof NotificationEvents, string]> = [
  ["ticket_for_you", "For you"],
  ["ticket_assigned", "Assigned to you"],
  ["ticket_commented", "Commented on"],
  ["ticket_created", "Created"],
  ["ticket_open", "Open"],
  ["ticket_started", "Started"],
  ["ticket_paused", "Paused"],
  ["ticket_finished", "Finished"],
  ["ticket_dropped", "Dropped"],
  ["ticket_stopped", "Waking agents too often"],
];

export interface PresentHerdrs {
  core: boolean;
  tui: boolean;
}

// The Herdr TUI says workspace and Herdr Core says space, as the Herdr app does.
function placeWord(present: PresentHerdrs): string {
  if (!present.core) return "workspace";
  return present.tui ? "workspace or space" : "space";
}

// The Herdr TUI never reports error, so its choice shows only when Herdr Core
// is present.
function shownEventChoices(present: PresentHerdrs): ReadonlyArray<[keyof NotificationEvents, string]> {
  if (!present.core) return eventChoices.filter(([name]) => name !== "error");
  const Place = present.tui ? "Workspace or space" : "Space";
  return eventChoices.map(([name, label]): [keyof NotificationEvents, string] => {
    if (name === "workspace_opened") return [name, `${Place} opened`];
    if (name === "workspace_closed") return [name, `${Place} closed`];
    return [name, label];
  });
}

function eventCheckbox(
  document: Document,
  name: keyof NotificationEvents,
  label: string,
  checked: boolean,
): HTMLLabelElement {
  const field = element(document, "label", "notification-choice");
  const input = element(document, "input");
  input.type = "checkbox";
  input.name = name;
  input.checked = checked;
  field.append(input, element(document, "span", statusEvents.has(name) ? "notification-status" : undefined, label));
  return field;
}

function eventsFromForm(form: HTMLFormElement, previous: NotificationEvents, present: PresentHerdrs): NotificationEvents {
  const data = new FormData(form);
  return {
    blocked: data.has("blocked"),
    done: data.has("done"),
    error: present.core ? data.has("error") : previous.error,
    file_shared: data.has("file_shared"),
    idle: data.has("idle"),
    ticket_assigned: data.has("ticket_assigned"),
    ticket_commented: data.has("ticket_commented"),
    ticket_created: data.has("ticket_created"),
    ticket_dropped: data.has("ticket_dropped"),
    ticket_finished: data.has("ticket_finished"),
    ticket_for_you: data.has("ticket_for_you"),
    ticket_open: data.has("ticket_open"),
    ticket_paused: data.has("ticket_paused"),
    ticket_started: data.has("ticket_started"),
    ticket_stopped: data.has("ticket_stopped"),
    trusted_sign_in_added: data.has("trusted_sign_in_added"),
    trusted_sign_in_removed: data.has("trusted_sign_in_removed"),
    unknown: data.has("unknown"),
    working: data.has("working"),
    workspace_closed: data.has("workspace_closed"),
    workspace_opened: data.has("workspace_opened"),
  };
}

function parseEvents(value: unknown): NotificationEvents {
  const object = asObject(value);
  const result = { ...defaultNotificationEvents };
  for (const [name] of eventChoices) {
    if (typeof object[name] !== "boolean") throw new Error("invalid notification settings");
    result[name] = object[name];
  }
  // A Shepherdr from before tickets says nothing about them.
  for (const [name] of ticketChoices) {
    const choice = object[name] ?? result[name];
    if (typeof choice !== "boolean") throw new Error("invalid notification settings");
    result[name] = choice;
  }
  return result;
}

function wrapSubscription(subscription: PushSubscription): BrowserPushSubscription {
  return {
    data: () => {
      const value = subscription.toJSON();
      const endpoint = value.endpoint;
      const auth = value.keys?.auth;
      const p256dh = value.keys?.p256dh;
      if (typeof endpoint !== "string" || typeof auth !== "string" || typeof p256dh !== "string") {
        throw new Error("invalid browser push subscription");
      }
      return {
        endpoint,
        expirationTime: typeof value.expirationTime === "number" ? value.expirationTime : null,
        keys: { auth, p256dh },
      };
    },
    unsubscribe: () => subscription.unsubscribe(),
  };
}

function decodePublicKey(value: string): Uint8Array<ArrayBuffer> {
  const padding = "=".repeat((4 - value.length % 4) % 4);
  const decoded = window.atob((value + padding).replace(/-/g, "+").replace(/_/g, "/"));
  const bytes = new Uint8Array(decoded.length);
  for (let index = 0; index < decoded.length; index++) bytes[index] = decoded.charCodeAt(index);
  return bytes;
}

async function notificationRequest(path: string, method: "POST" | "DELETE", body: unknown): Promise<unknown> {
  const response = await fetch(path, {
    body: JSON.stringify(body),
    credentials: "same-origin",
    headers: { "Content-Type": "application/json" },
    method,
  });
  const value: unknown = await response.json();
  if (!response.ok) throw new Error("notification request failed");
  return value;
}

function asObject(value: unknown): Record<string, unknown> {
  if (typeof value !== "object" || value === null || Array.isArray(value)) throw new Error("invalid notification response");
  return value as Record<string, unknown>;
}

function element<K extends keyof HTMLElementTagNameMap>(
  document: Document,
  tag: K,
  className?: string,
  text?: string,
): HTMLElementTagNameMap[K] {
  const node = document.createElement(tag);
  if (className) node.className = className;
  if (text !== undefined) node.textContent = text;
  return node;
}

function action(document: Document, text: string, run: () => void, className?: string): HTMLButtonElement {
  const button = element(document, "button", className, text);
  button.type = "button";
  button.addEventListener("click", run);
  return button;
}
