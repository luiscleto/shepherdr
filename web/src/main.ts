import "./style.css";
import { loadTerminal } from "./terminal/bloodterm-adapter";
import { AccessController, hasInvitationFragment, invitationToken, type AccessProbe } from "./access";
import { HomeView } from "./home-view";
import {
  HomeConnectionOwner,
  HomeResumeTracker,
  homeConnectionAllowed,
  homeReachability as deriveHomeReachability,
  maintainHomeConnection,
  nextHomeCheckDelay,
  refreshHomeConnectionView,
  resumeHomeConnection,
  type HomeAccessMode,
  type HomeConnectionReplacement,
  type HomeReachability,
} from "./home-connection";
import {
  allTerminals,
  automaticAllTerminalsPlace,
  chooseHerdr,
  emptyHomeState,
  findTerminal,
  spaceWord,
  herdrPresent,
  herdrSwitchShown,
  homeRowFor,
  inView,
  readRememberedHerdr,
  rememberHerdr,
  suggestedFolders,
  viewCount,
  type Herdr,
  type HomeMode,
  type TemporaryView,
  type HomePlace,
  type HomeSides,
  type HomeState,
  type TerminalEntry,
} from "./home-model";
import { parseCompleteHomeState } from "./home-parser";
import { closeTerminalWhileCached, TerminalPage } from "./terminal-page";
import type { ReaderDraft } from "./terminal/reader-view";
import { parseTerminalRoute, returningToHome, terminalHash, terminalRouteOutcome, type TerminalRoute } from "./terminal-route";
import { WorkspaceActionsClient } from "./workspace-actions";
import { TerminalActionsClient, type TerminalActionTarget } from "./terminal-actions";
import { NotificationsController } from "./notifications";
import { settingsAction } from "./settings-action";
import { coverPage, focusWithClick } from "./dom";
import {
  clearBrowserCopies,
  filterSource,
  parseSharedMessage,
  parseSharedRoute,
  readSharedSort,
  rememberSharedSort,
  sharedHash,
  terminalFrom,
  unseenCount,
  withLiveNames,
  type SharedFile,
  type SharedFrom,
  type SharedRoute,
  type SharedTerminal,
} from "./shared-model";
import { SharedPage, type RemoveResult } from "./shared-view";
import {
  liveHerdrs,
  liveTerminals,
  parseTicketRoute,
  parseTicketsMessage,
  readTicketList,
  rememberTicketList,
  ticketHash,
  ticketRequest,
  ticketsForYou,
  ticketsLinking,
  terminalKey,
  type LatestProjects,
  type TicketFilter,
  type TicketGroups,
  type TicketSummary,
} from "./tickets-model";
import { assignedItem, withSource } from "./assigned-filter";
import { noGroups, openSpace, sameFilter, spaceTicketsItems, type PlaceWord } from "./projects-model";
import { ProjectSheets } from "./projects-view";
import { TicketsPage } from "./tickets-view";
import { NewTicketSheet } from "./new-ticket";
import { CreatedNotice } from "./created-notice";
import { askForFileMessage } from "./agent-note";
import { cameFrom, goBack, leftAt, openPage, replacePage, startVisits } from "./visits";

interface HomeHeartbeat {
  epoch: string;
  type: "home.heartbeat";
}

const serverEpochPattern = /^[0-9a-f]{32}$/;

function isHomeHeartbeat(message: unknown): message is HomeHeartbeat {
  return typeof message === "object" && message !== null &&
    "type" in message && message.type === "home.heartbeat" &&
    "epoch" in message && typeof message.epoch === "string" && serverEpochPattern.test(message.epoch);
}

const appNode = document.querySelector<HTMLElement>("#app");
if (!appNode) throw new Error("Application root is missing");
const app: HTMLElement = appNode;
const notificationsNode = document.querySelector<HTMLElement>("#notifications");
if (!notificationsNode) throw new Error("Notifications root is missing");
const notifications = new NotificationsController(notificationsNode);
notifications.setWakingHandler((on) => ticketRequest("waking", { on }));
notifications.setAssigningHandler((on) => ticketRequest("assigning", { on }));
const accessNode = document.querySelector<HTMLElement>("#access");
if (!accessNode) throw new Error("Access root is missing");
const workspaceActions = new WorkspaceActionsClient();
const terminalActions = new TerminalActionsClient();

// Each Home message carries both Herdrs. Home shows one of them; the other is
// kept for the switch, notification settings and terminal links.
let sides: HomeSides = { core: emptyHomeState(), tui: emptyHomeState() };
// The files agents shared, as the Home connection last listed them;
// undefined until the first list arrives.
let sharedFiles: SharedFile[] | undefined;
let sharedSort = readSharedSort(() => window.localStorage);
let sharedPage: SharedPage | undefined;
// The tickets as the Home connection last listed them; undefined until the
// first list arrives, and for good while tickets are off in Shepherdr.
let tickets: TicketSummary[] | undefined;
let ticketGroups: TicketGroups = noGroups;
let latestProjects: LatestProjects = new Map();
// waking is Wake watching agents as Shepherdr last said.
let waking = false;
// assigning is Let agents assign tickets to each other as Shepherdr last said.
let assigning = false;
// oldCore says Herdr Core is too old for Shepherdr to type into its terminals.
let oldCore = false;
// goneTerminals are the terminals that closed for good and still hold tickets.
let goneTerminals: ReadonlySet<string> = new Set();
// The list this browser last chose.
let ticketList = readTicketList(() => window.localStorage);
let ticketsPage: TicketsPage | undefined;
// The list in view that this browser last told the server about, so it can
// mark those files seen; "" when none is.
let sentSharedView = "";
// askingTerminal gets Ask for a file's message in its composer when it opens.
let askingTerminal: SharedTerminal | undefined;
// drafts keeps Reader's unsent message and pending files for each terminal
// whose page gave way to Shared files, until that terminal opens again or
// Home shows.
const drafts = new Map<string, ReaderDraft>();

function draftKey(terminal: SharedTerminal): string {
  return `${terminal.herdr} ${terminal.paneID} ${terminal.terminalID}`;
}
// shownHerdr stays undefined until both Herdrs are settled (Loading terminals).
let shownHerdr: Herdr | undefined;
let rememberedHerdr = readRememberedHerdr(() => window.localStorage);
const loadingState = emptyHomeState();
const homeConnections = new HomeConnectionOwner<WebSocket>();
const homeResumeTracker = new HomeResumeTracker();
let homeTimer: number | undefined;
let lastValidHomeFrameAt = performance.now();
let selectedTerminal: TerminalEntry | undefined;
let selectedTerminalHerdr: Herdr | undefined;
let homeScroll = 0;
let homeFocusPane: string | undefined;
let homeFocusWorkspace: string | undefined;
let homeAnchorTop: number | undefined;
let homeHadListFocus = false;
let lastFocusedHomePane: string | undefined;
let lastFocusedHomeWorkspace: string | undefined;
let allTerminalsScroll = 0;
let allTerminalsFocusPane: string | undefined;
let allTerminalsFocusWorkspace: string | undefined;
let homeMode: HomeMode = "all";
let restoreHomePlace = false;
let publishedStateSignature = "";
let renderedTerminalPane: string | undefined;
let renderedTerminalHerdr: TerminalRoute["herdr"] | undefined;
let terminalPage: TerminalPage | undefined;
// pageSince is when the person came to this page.
let pageSince = Date.now();
type AppAccessMode = HomeAccessMode;
let trustRoute = hasInvitationFragment(window.location.hash);
let trustToken = invitationToken(window.location.hash);
let accessMode: AppAccessMode = trustRoute ? "trust" : "checking";
let sessionRotating = false;
let accessProbePending = false;
let accessProbeVersion = 0;
let homeAuthorityReady = false;
if (trustRoute) history.replaceState(null, "", window.location.pathname + window.location.search);
startVisits();
const accessController = new AccessController(accessNode, {
  onSessionRotated: accessSessionRotated,
  onSessionRotating: (active) => { sessionRotating = active; },
  onSignedIn: accessSignedIn,
  onSignedOut: accessSignedOut,
});
notifications.setDeviceSettingsHandler(
  (host, closeSettings) => void accessController.openDevices(host, closeSettings),
  () => accessController.closeDevices(),
);
const homeView = new HomeView(app, {
  isHomeActive: homeInterfaceActive,
  onFocusPane: (paneID) => {
    lastFocusedHomePane = paneID;
    lastFocusedHomeWorkspace = undefined;
  },
  onFocusWorkspace: (workspaceID) => {
    lastFocusedHomePane = undefined;
    lastFocusedHomeWorkspace = workspaceID;
  },
  onOpen: openTerminal,
  onOpenCreated: openCreatedTerminal,
  onNotifications: () => notifications.openSettings(),
  onShared: () => openSharedFiles(),
  onTickets: () => openTickets(),
  onNewTicket: (space, paneID) => {
    const entry = paneID === undefined ? undefined : findTerminal(shownState().home, paneID);
    newTicket.open({ space, ...(entry && shownHerdr ? { agent: terminalKey(shownHerdr, entry.terminal) } : {}) });
  },
  onNewProject: (space) => projectSheets.openNew(space),
  onFilteredTickets: openTickets,
  onShowAll: showAllTerminals,
  onShowBlocked: () => showStatusTerminals("blocked"),
  onShowError: () => showStatusTerminals("error"),
  onShowPinned: () => showStatusTerminals("pinned"),
  onShowHerdr: switchHerdr,
  prepareWorkspaceAction: (request) => workspaceActions.prepare(request),
  runWorkspaceAction: (request) => workspaceActions.run(request),
  prepareTerminalAction: (request) => terminalActions.prepare(request),
  runTerminalAction: (request) => terminalActions.run(request),
});

const projectLayer = document.createElement("div");
document.body.append(projectLayer);
const projectSheets = new ProjectSheets(projectLayer, {
  remove: (body) => ticketRequest("projects/delete", body),
  save: (body) => ticketRequest("projects/save", body),
});

const newTicket = new NewTicketSheet(projectLayer, {
  create: (body) => ticketRequest("new", body),
  created: (ticket) => {
    // The live list can come after the reply.
    if (tickets && !tickets.some(({ number }) => number === ticket.number)) tickets = [...tickets, ticket];
    (terminalPage?.createdNotice ?? createdNotice).show(ticket.number);
    renderTickets();
  },
});
// createdNotice is for every page but Terminal, which has its own.
const createdNotice = new CreatedNotice(document.body, openTicket);

// openTicket opens a ticket over the filter and list in view, if any.
function openTicket(number: number): void {
  const { filter, list } = parseTicketRoute(window.location.hash) ?? {};
  openPage(ticketHash({ number, ...(filter ? { filter } : {}), ...(list ? { list } : {}) }));
}

// openTickets shows the list this browser chose. What an agent has to do is
// mostly not for the person, so Terminal's item for it shows All tickets, and the
// address keeps that.
function openTickets(filter?: TicketFilter): void {
  openPage(ticketHash({ ...(filter ? { filter } : {}), ...(filter && "assigned" in filter ? { list: "all" } : {}) }));
}

function element<K extends keyof HTMLElementTagNameMap>(
  tag: K,
  className?: string,
  text?: string,
): HTMLElementTagNameMap[K] {
  const node = document.createElement(tag);
  if (className) node.className = className;
  if (text !== undefined) node.textContent = text;
  return node;
}

function button(text: string, action: () => void): HTMLButtonElement {
  const node = element("button", undefined, text);
  node.type = "button";
  node.addEventListener("click", action);
  return node;
}

function webSocketURL(endpoint: string): URL {
  const url = new URL(endpoint, window.location.href);
  url.protocol = window.location.protocol === "https:" ? "wss:" : "ws:";
  return url;
}

function createHomeSocket(): WebSocket {
  return new WebSocket(webSocketURL("/api/home?tickets=5"));
}

function activateHomeSocket(socket: WebSocket): void {
  socket.addEventListener("open", () => {
    if (!homeConnections.owns(socket)) return;
    // A new connection has no list in view until this browser says so.
    sentSharedView = "";
    syncSharedView();
    scheduleHomeCheck();
  });
  socket.addEventListener("message", (event) => {
    if (!homeConnections.owns(socket)) return;
    try {
      const raw = String(event.data);
      const parsed: unknown = JSON.parse(raw);
      const now = performance.now();
      const wasCurrent = homeEvidenceCurrent();
      if (isHomeHeartbeat(parsed)) {
        homeConnections.recordValidFrame(socket);
        lastValidHomeFrameAt = now;
        if (!wasCurrent) render();
        scheduleHomeCheck();
        return;
      }
      const shared = parseSharedMessage(parsed);
      if (shared) {
        homeConnections.recordValidFrame(socket);
        lastValidHomeFrameAt = now;
        sharedFiles = shared;
        renderShared();
        renderTickets();
        scheduleHomeCheck();
        return;
      }
      const listed = parseTicketsMessage(parsed);
      if (listed) {
        homeConnections.recordValidFrame(socket);
        lastValidHomeFrameAt = now;
        ({ assigning, gone: goneTerminals, groups: ticketGroups, latest: latestProjects, oldCore, tickets, waking } = listed);
        renderTickets();
        renderShared();
        scheduleHomeCheck();
        return;
      }
      const completeState = parseCompleteHomeState(parsed);
      if (!completeState) throw new Error("invalid Home frame");
      homeConnections.recordValidFrame(socket);
      lastValidHomeFrameAt = now;
      const changed = raw !== publishedStateSignature;
      sides = { core: completeState.core, tui: completeState.tui };
      publishedStateSignature = raw;
      notifications.setPresent({ core: herdrPresent(sides.core), tui: herdrPresent(sides.tui) });
      const shownChanged = settleShownHerdr();
      if (changed || shownChanged || !wasCurrent) render();
      scheduleHomeCheck();
      // Home is there, so the terminal's module can come before one opens.
      loadTerminal();
    } catch {
      socket.close();
    }
  });
  socket.addEventListener("close", () => {
    if (!homeConnections.release(socket)) return;
    if (!sessionRotating && accessMode === "active") {
      homeAuthorityReady = false;
      probeAccess();
      return;
    }
    if (accessMode === "sign-in-off") scheduleHomeCheck();
  });
  scheduleHomeCheck();
}

function connectHome(replacement: HomeConnectionReplacement = "when-needed"): void {
  if (accessMode === "checking" || (accessMode === "active" && !homeAuthorityReady)) probeAccess();
  const maintenance = maintainHomeConnection(
    homeReachability(),
    homeConnections,
    homeSocketIsActive,
    createHomeSocket,
    activateHomeSocket,
    performance.now(),
    replacement,
    homeConnectionAllowed(accessMode, homeAuthorityReady),
  );
  if (maintenance === "waiting") scheduleHomeCheck();
}

function probeAccess(): void {
  if (accessProbePending || (accessMode !== "checking" && accessMode !== "active")) return;
  const version = accessProbeVersion;
  accessProbePending = true;
  void accessController.probe().then((mode) => {
    if (version !== accessProbeVersion) return;
    accessProbePending = false;
    applyAccessProbe(mode);
  });
}

function cancelAccessProbe(): void {
  accessProbeVersion++;
  accessProbePending = false;
}

function shownState(): HomeState {
  return shownHerdr === undefined ? loadingState : sides[shownHerdr];
}

function liveActionsAvailable(herdr: Herdr | undefined = shownHerdr): boolean {
  if (herdr === undefined) return false;
  const state = sides[herdr];
  return (accessMode === "active" || accessMode === "sign-in-off") && state.has_home && homeEvidenceCurrent() && state.connection === "live" && !state.last_known;
}

// settleShownHerdr picks the Herdr Home shows once both are settled, and again
// only if the shown one is no longer present. It reports a change.
function settleShownHerdr(): boolean {
  if (shownHerdr !== undefined && herdrPresent(sides[shownHerdr])) return false;
  const next = chooseHerdr(sides, rememberedHerdr);
  if (next === shownHerdr) return false;
  showHerdr(next);
  return true;
}

// showHerdr changes the shown Herdr. The two are different lists, so Home
// returns to all terminals and forgets places kept for the other one.
function showHerdr(herdr: Herdr | undefined): void {
  shownHerdr = herdr;
  homeMode = "all";
  allTerminalsScroll = 0;
  allTerminalsFocusPane = undefined;
  allTerminalsFocusWorkspace = undefined;
  lastFocusedHomePane = undefined;
  lastFocusedHomeWorkspace = undefined;
}

function switchHerdr(herdr: Herdr): void {
  if (herdr === shownHerdr) return;
  rememberedHerdr = herdr;
  rememberHerdr(() => window.localStorage, herdr);
  showHerdr(herdr);
  homeScroll = 0;
  homeFocusPane = undefined;
  homeFocusWorkspace = undefined;
  homeAnchorTop = undefined;
  homeHadListFocus = false;
  restoreHomePlace = true;
  renderHome();
}

function homeReachability(): HomeReachability {
  return deriveHomeReachability(lastValidHomeFrameAt, performance.now());
}

function homeEvidenceCurrent(): boolean {
  return homeReachability() === "current";
}

function homeSocketActive(): boolean {
  return homeConnections.active(homeSocketIsActive);
}

function homeSocketIsActive(socket: WebSocket): boolean {
  return socket.readyState === WebSocket.OPEN || socket.readyState === WebSocket.CONNECTING;
}

function scheduleHomeCheck(): void {
  window.clearTimeout(homeTimer);
  homeTimer = undefined;
  const now = performance.now();
  const delay = nextHomeCheckDelay(
    lastValidHomeFrameAt,
    now,
    homeSocketActive(),
    homeConnections.awaitingFirstValidFrame ? homeConnections.attemptStartedAt : undefined,
  );
  homeTimer = window.setTimeout(checkHomeConnection, delay);
}

function checkHomeConnection(): void {
  homeTimer = undefined;
  const now = performance.now();
  const reachability = deriveHomeReachability(lastValidHomeFrameAt, now);
  if (reachability !== "current") {
    refreshHomeConnectionView(homeInterfaceActive(), renderHome);
  }
  connectHome();
}

function terminalPaneFromHash(): string | undefined {
  return parseTerminalRoute(window.location.hash)?.paneID;
}

function homeInterfaceActive(): boolean {
  return (accessMode === "active" || accessMode === "sign-in-off") && !terminalPaneFromHash() &&
    !parseSharedRoute(window.location.hash) && !parseTicketRoute(window.location.hash);
}

// sharedViewMessage is what this browser tells the server about the Shared
// files list: which one is in view, so the server marks its files seen.
function sharedViewMessage(): string {
  const route = parseSharedRoute(window.location.hash);
  const shown = (accessMode === "active" || accessMode === "sign-in-off") && route !== undefined &&
    document.visibilityState === "visible";
  if (!shown) return JSON.stringify({ type: "shared.leave" });
  const filter = route.filter;
  if (!filter) return JSON.stringify({ type: "shared.view", all: true });
  const source = filterSource(sharedFiles ?? [], filter) ?? "";
  return JSON.stringify({
    type: "shared.view",
    herdr: filter.herdr,
    source,
    pane_id: filter.terminal?.paneID ?? "",
    terminal_id: filter.terminal?.terminalID ?? "",
  });
}

function syncSharedView(): void {
  const message = sharedViewMessage();
  if (message === sentSharedView || (sentSharedView === "" && message.includes("shared.leave"))) return;
  const socket = homeConnections.current;
  if (!socket || socket.readyState !== WebSocket.OPEN) return;
  socket.send(message);
  sentSharedView = message;
}

function sharedMarkHerdr(herdr: Herdr): boolean {
  return herdrSwitchShown(sides) && shownHerdr !== undefined && herdr !== shownHerdr;
}

// terminalLabel names a Terminal page's terminal from Home.
function terminalLabel(terminal: SharedTerminal): SharedFrom | undefined {
  const entry = findTerminal(sides[terminal.herdr].home, terminal.paneID);
  if (!entry || entry.terminal.terminal_id !== terminal.terminalID) return undefined;
  return terminalFrom(terminal.herdr, entry);
}

// renderShared shows the shared files list wherever it appears: the Home
// and Terminal counts, the Terminal notice and the Shared files page.
function renderShared(): void {
  homeView.setSharedCount(unseenCount(sharedFiles ?? []));
  if (sharedFiles) terminalPage?.setShared(sharedFiles);
  const route = parseSharedRoute(window.location.hash);
  if (sharedPage && route) {
    const terminal = route.filter?.terminal;
    const label = terminal ? terminalLabel(terminal) : undefined;
    sharedPage.update({
      canAsk: terminal !== undefined && label !== undefined && liveActionsAvailable(terminal.herdr),
      files: sharedFiles && withLiveNames(sharedFiles, (herdr, target) =>
        terminalLabel({ herdr, paneID: target.pane_id, terminalID: target.terminal_id })),
      markHerdr: sharedMarkHerdr,
      route,
      sort: sharedSort,
      ticketsLinking: (files) => ticketsLinking(tickets ?? [], files),
      ...(label ? { terminalLabel: label } : {}),
    });
  }
  syncSharedView();
}

// putTerminalAway makes room for a page that isn't a terminal, and keeps the
// terminal's unsent message.
function putTerminalAway(): void {
  const draft = terminalPage?.draft();
  if (terminalPage && draft) drafts.set(draftKey(terminalPage), draft);
  terminalPage?.destroy();
  terminalPage = undefined;
  document.body.classList.remove("terminal-active");
}

// placeWord is workspace when the Herdr TUI is the only Herdr there.
function placeWord(): PlaceWord {
  return herdrPresent(sides.tui) && !herdrPresent(sides.core) ? "workspace" : "space";
}

// renderTerminalTickets gives the open Terminal page its own and its space's
// tickets.
function renderTerminalTickets(): void {
  if (!terminalPage) return;
  const { herdr, paneID } = terminalPage;
  const entry = findTerminal(sides[herdr].home, paneID);
  const space = entry && openSpace(ticketGroups, herdr, entry.workspace.id);
  terminalPage.setTickets(space && [assignedItem(terminalPage, entry.terminal.agent?.name), ...spaceTicketsItems(ticketGroups, space, spaceWord(herdr))]);
}

// newTicketFromTerminal is New ticket on the open Terminal page: for its agent,
// or without one for its space.
function newTicketFromTerminal(): void {
  if (!terminalPage) return;
  const { herdr, paneID } = terminalPage;
  const entry = findTerminal(sides[herdr].home, paneID);
  const space = entry && openSpace(ticketGroups, herdr, entry.workspace.id);
  if (space) newTicket.open({ agent: terminalKey(herdr, entry.terminal), space: space.key });
}

// renderTickets shows the tickets wherever they appear: Home's count and menus,
// Terminal's button, Edit projects and the Tickets page.
function renderTickets(): void {
  homeView.setTicketsForYou(tickets && ticketsForYou(tickets).length);
  homeView.setTicketGroups(ticketGroups);
  notifications.setTicketSettings(tickets && { assigning, waking });
  renderTerminalTickets();
  const terminals = liveTerminals(sides);
  projectSheets.update({ groups: ticketGroups, tickets: tickets ?? [], word: placeWord() });
  newTicket.update({ groups: ticketGroups, latest: latestProjects, oldCore, terminals, word: placeWord() });
  (terminalPage?.createdNotice ?? createdNotice).update(tickets ?? [], terminals);
  const route = parseTicketRoute(window.location.hash);
  if (ticketsPage && route) {
    const filter = withSource(tickets ?? [], route.filter);
    if (filter && !sameFilter(filter, route.filter)) {
      route.filter = filter;
      history.replaceState(history.state, "", ticketHash(route));
    }
    ticketsPage.update({ back: Boolean(cameFrom()), files: sharedFiles, gone: goneTerminals, groups: ticketGroups, herdrs: liveHerdrs(sides), list: route.list ?? ticketList, oldCore, route, scroll: leftAt() ?? 0, terminals, tickets, waking, word: placeWord() });
  }
}

function renderTicketsPage(): void {
  putTerminalAway();
  ticketsPage ??= new TicketsPage(app, {
    back: () => {
      const { filter, list, number } = parseTicketRoute(window.location.hash) ?? {};
      goBack(number === undefined ? "" : ticketHash({ ...(filter ? { filter } : {}), ...(list ? { list } : {}) }));
    },
    change: (change, body) => ticketRequest(change, body),
    editProjects: () => projectSheets.openList(),
    home: () => openPage(""),
    load: (number) => ticketRequest(String(number)),
    openTerminal: ({ herdr, paneID, terminalID }) => openPage(terminalHash(herdr, paneID, terminalID)),
    navigate: (route, replace) => {
      const list = parseTicketRoute(window.location.hash)?.list;
      const hash = ticketHash({ ...route, ...(list ? { list } : {}) });
      if (replace) replacePage(hash);
      else openPage(hash);
    },
    newTicket: () => {
      const filter = parseTicketRoute(window.location.hash)?.filter;
      newTicket.open(filter && "project" in filter ? { project: filter.project } : {});
    },
    showList: (list) => {
      ticketList = list;
      rememberTicketList(() => window.localStorage, list);
      const route = parseTicketRoute(window.location.hash);
      if (route?.list) history.replaceState(history.state, "", ticketHash({ ...route, list }));
      renderTickets();
    },
  });
  ticketsPage.show();
  renderTickets();
  syncSharedView();
}

// closeTicketsPage takes the page away. Signing out also forgets what was written
// on it.
function closeTicketsPage(forget = false): void {
  ticketsPage?.hide();
  if (forget) ticketsPage = undefined;
}

function renderSharedPage(): void {
  putTerminalAway();
  if (!sharedPage) {
    window.scrollTo(0, 0);
    sharedPage = new SharedPage(app, {
      askForFile: () => {
        const terminal = parseSharedRoute(window.location.hash)?.filter?.terminal;
        if (!terminal) return;
        askingTerminal = terminal;
        openPage(terminalHash(terminal.herdr, terminal.paneID, terminal.terminalID));
      },
      back: () => {
        const back = parseSharedRoute(window.location.hash)?.back;
        openPage(back ? terminalHash(back.herdr, back.paneID, back.terminalID) : "");
      },
      navigate: (route: SharedRoute) => openPage(sharedHash(route)),
      openTerminal: (herdr, target) => openPage(terminalHash(herdr, target.pane_id, target.terminal_id)),
      remove: removeSharedFiles,
      sort: (sort) => {
        sharedSort = sort;
        rememberSharedSort(() => window.localStorage, sort);
        renderShared();
      },
    });
  }
  renderShared();
}

function closeSharedPage(): void {
  sharedPage?.destroy();
  sharedPage = undefined;
}

async function removeSharedFiles(ids: string[], linked: boolean): Promise<RemoveResult> {
  try {
    const response = await fetch("/api/shared/delete", {
      method: "POST",
      credentials: "same-origin",
      cache: "no-store",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(linked ? { ids, linked } : { ids }),
    });
    if (response.ok) void clearBrowserCopies(ids);
    return response.ok ? "deleted" : response.status === 409 ? "linked" : "failed";
  } catch {
    return "failed";
  }
}

function openSharedFiles(terminal?: SharedTerminal): void {
  openPage(sharedHash(terminal ? { back: terminal, filter: { herdr: terminal.herdr, terminal } } : {}));
}

function render(): void {
  if (accessMode === "trust") {
    terminalPage?.destroy();
    terminalPage = undefined;
    closeSharedPage();
    closeTicketsPage(true);
    accessController.renderTrust(app, trustToken ?? "");
    return;
  }
  if (accessMode === "signed-out") {
    terminalPage?.destroy();
    terminalPage = undefined;
    closeSharedPage();
    closeTicketsPage(true);
    accessController.renderSignIn(app);
    return;
  }
  if (accessMode === "checking") {
    terminalPage?.destroy();
    terminalPage = undefined;
    closeSharedPage();
    closeTicketsPage();
    accessController.renderChecking(app);
    return;
  }
  if (parseSharedRoute(window.location.hash)) {
    closeTicketsPage();
    renderSharedPage();
    return;
  }
  closeSharedPage();
  if (parseTicketRoute(window.location.hash)) {
    renderTicketsPage();
    return;
  }
  closeTicketsPage();
  const route = parseTerminalRoute(window.location.hash);
  const paneID = route?.paneID;
  if (returningToHome(renderedTerminalPane, paneID)) {
    restoreHomePlace = true;
    // Home from a terminal shows that terminal's Herdr for this visit.
    const from = renderedTerminalHerdr;
    if (from !== undefined && from !== "unknown" && from !== shownHerdr && shownHerdr !== undefined && herdrPresent(sides[from])) {
      showHerdr(from);
      homeScroll = 0;
      homeFocusPane = renderedTerminalPane;
      homeFocusWorkspace = undefined;
      homeAnchorTop = undefined;
      homeHadListFocus = true;
    }
  }
  renderedTerminalPane = paneID;
  renderedTerminalHerdr = route?.herdr;
  if (route) {
    renderTerminal(route);
    renderTerminalTickets();
  } else {
    renderHome();
  }
}

function renderHome(): void {
  terminalPage?.destroy();
  terminalPage = undefined;
  drafts.clear();
  const state = shownState();
  const automaticPlace = automaticAllTerminalsPlace(homeMode, viewCount(homeMode, state.home), {
    focusPane: allTerminalsFocusPane,
    focusWorkspace: allTerminalsFocusWorkspace,
    scroll: allTerminalsScroll,
  });
  if (automaticPlace) restoreAllTerminalsPlace(automaticPlace);
  document.body.classList.remove("terminal-active");
  homeView.render({
    actionsAvailable: liveActionsAvailable(),
    herdr: shownHerdr ?? "tui",
    herdrSwitch: shownHerdr !== undefined && herdrSwitchShown(sides),
    mode: homeMode,
    reachability: homeReachability(),
    signInOff: accessMode === "sign-in-off",
    restore: restoreHomePlace
      ? {
          anchorTop: homeAnchorTop,
          focusPane: homeHadListFocus ? homeFocusPane : undefined,
          focusWorkspace: homeHadListFocus ? homeFocusWorkspace : undefined,
          pane: homeFocusPane,
          scroll: homeScroll,
          workspace: homeFocusWorkspace,
        }
      : undefined,
    state,
    suggestedFolders: suggestedFolders(sides),
  });
  homeView.setSharedCount(unseenCount(sharedFiles ?? []));
  homeView.setTicketsForYou(tickets && ticketsForYou(tickets).length);
  homeView.setTicketGroups(ticketGroups);
  syncSharedView();
  homeFocusPane = undefined;
  homeFocusWorkspace = undefined;
  homeAnchorTop = undefined;
  homeHadListFocus = false;
  restoreHomePlace = false;
}

function applyAccessProbe(mode: AccessProbe): void {
  if (mode === "protected") {
    const changed = accessMode !== "active";
    accessMode = "active";
    homeAuthorityReady = true;
    trustRoute = false;
    trustToken = undefined;
    notifications.setDeviceSettingsAvailable(true);
    if (changed) void notifications.init();
    render();
    connectHome();
    return;
  }
  if (mode === "sign-in-off") {
    const changed = accessMode !== "sign-in-off";
    accessMode = "sign-in-off";
    homeAuthorityReady = false;
    notifications.setDeviceSettingsAvailable(false);
    if (changed) void notifications.init();
    render();
    connectHome();
    return;
  }
  if (mode === "signed-out") {
    accessSignedOut();
    return;
  }
  scheduleHomeCheck();
}

function accessSignedIn(): void {
  accessController.close();
  cancelAccessProbe();
  accessMode = "checking";
  homeAuthorityReady = false;
  trustRoute = false;
  trustToken = undefined;
  homeConnections.clear();
  window.clearTimeout(homeTimer);
  homeTimer = undefined;
  lastValidHomeFrameAt = performance.now();
  render();
  probeAccess();
}

function accessSessionRotated(): void {
  cancelAccessProbe();
  homeConnections.clear();
  window.clearTimeout(homeTimer);
  homeTimer = undefined;
  homeAuthorityReady = false;
  lastValidHomeFrameAt = performance.now();
  probeAccess();
}

function accessSignedOut(): void {
  accessController.close();
  cancelAccessProbe();
  terminalPage?.destroy();
  terminalPage = undefined;
  homeConnections.clear();
  window.clearTimeout(homeTimer);
  homeTimer = undefined;
  homeAuthorityReady = false;
  sides = { core: emptyHomeState(), tui: emptyHomeState() };
  tickets = undefined;
  ticketGroups = noGroups;
  latestProjects = new Map();
  notifications.setTicketSettings(undefined);
  projectSheets.close();
  newTicket.close();
  createdNotice.hide();
  showHerdr(undefined);
  publishedStateSignature = "";
  selectedTerminal = undefined;
  selectedTerminalHerdr = undefined;
  notifications.setDeviceSettingsAvailable(false);
  notificationsNode!.replaceChildren();
  coverPage(document);
  accessMode = "signed-out";
  window.location.hash = "";
  render();
}

function enterInvitationFromHash(): boolean {
  if (!hasInvitationFragment(window.location.hash)) return false;
  cancelAccessProbe();
  trustRoute = true;
  trustToken = invitationToken(window.location.hash);
  accessMode = "trust";
  history.replaceState(null, "", window.location.pathname + window.location.search);
  homeConnections.clear();
  window.clearTimeout(homeTimer);
  homeTimer = undefined;
  homeAuthorityReady = false;
  render();
  return true;
}

function currentFocusedPane(): string | undefined {
  return document.activeElement instanceof HTMLElement ? document.activeElement.dataset.paneId : undefined;
}

function currentFocusedWorkspace(): string | undefined {
  return document.activeElement instanceof HTMLElement ? document.activeElement.dataset.workspaceKey : undefined;
}

function showStatusTerminals(view: TemporaryView): void {
  allTerminalsScroll = window.scrollY;
  allTerminalsFocusPane = currentFocusedPane() ?? lastFocusedHomePane;
  allTerminalsFocusWorkspace = currentFocusedWorkspace() ?? lastFocusedHomeWorkspace;
  const first = allTerminals(shownState().home).find(({ terminal }) => inView(terminal, view));
  homeMode = view;
  homeScroll = 0;
  // Pinned lists each agent as its own row.
  const firstRow = first && view === "pinned" ? { pane: first.terminal.pane_id } : first ? homeRowFor(first, shownHerdr ?? "tui") : undefined;
  homeFocusPane = firstRow && "pane" in firstRow ? firstRow.pane : undefined;
  homeFocusWorkspace = firstRow && "workspace" in firstRow ? firstRow.workspace : undefined;
  restoreHomePlace = true;
  renderHome();
}

function showAllTerminals(): void {
  restoreAllTerminalsPlace({
    focusPane: allTerminalsFocusPane,
    focusWorkspace: allTerminalsFocusWorkspace,
    scroll: allTerminalsScroll,
  });
  renderHome();
}

function restoreAllTerminalsPlace(place: HomePlace): void {
  homeMode = "all";
  homeScroll = place.scroll;
  homeFocusPane = place.focusPane;
  homeFocusWorkspace = place.focusWorkspace;
  restoreHomePlace = true;
}

function openTerminal(entry: TerminalEntry): void {
  if (shownHerdr === undefined || !liveActionsAvailable()) return;
  homeScroll = window.scrollY;
  homeFocusPane = entry.terminal.pane_id;
  homeFocusWorkspace = undefined;
  homeAnchorTop = homeView.row(entry.terminal.pane_id)?.getBoundingClientRect().top;
  homeHadListFocus = currentFocusedPane() === entry.terminal.pane_id;
  selectedTerminal = entry;
  selectedTerminalHerdr = shownHerdr;
  openPage(terminalHash(shownHerdr, entry.terminal.pane_id));
}

function openCreatedTerminal(target: TerminalActionTarget, herdr: Herdr): void {
  homeScroll = window.scrollY;
  homeFocusPane = target.pane_id;
  homeFocusWorkspace = undefined;
  homeAnchorTop = homeView.row(target.pane_id)?.getBoundingClientRect().top;
  homeHadListFocus = false;
  selectedTerminal = undefined;
  openPage(terminalHash(herdr, target.pane_id, target.terminal_id));
}

function renderTerminal(route: TerminalRoute): void {
  document.body.classList.add("terminal-active");
  window.scrollTo(0, 0);
  if (route.herdr === "unknown") {
    renderTerminalUnavailable();
    return;
  }
  const herdr = route.herdr;
  // Shepherdr says in every Home message whether it can open this Herdr's
  // terminals; until the first one arrives, the page waits as usual.
  if (publishedStateSignature !== "" && !sides[herdr].can_open_terminals) {
    renderTerminalUnavailable(false);
    return;
  }
  const { paneID, terminalID: expectedTerminalID } = route;
  const current = findTerminal(sides[herdr].home, paneID);
  const selected = selectedTerminal?.terminal.pane_id === paneID && selectedTerminalHerdr === herdr ? selectedTerminal : undefined;
  const outcome = terminalRouteOutcome({
    currentStateAvailable: liveActionsAvailable(herdr),
    currentTerminalID: current?.terminal.terminal_id,
    expectedTerminalID,
    selectedTerminalID: selected?.terminal.terminal_id,
  });
  if (outcome === "unavailable") {
    renderTerminalUnavailable();
    return;
  }
  if (outcome === "waiting") {
    renderTerminalWaiting();
    return;
  }
  const entry = outcome === "current" ? current : selected;
  if (!entry) {
    renderTerminalWaiting();
    return;
  }
  selectedTerminal = entry;
  selectedTerminalHerdr = herdr;
  if (terminalPage?.herdr === herdr && terminalPage.paneID === paneID && terminalPage.terminalID === entry.terminal.terminal_id) {
    terminalPage.updateTarget(entry.terminal.title, entry.terminal.agent?.status, entry.terminal.agent_key);
    return;
  }
  terminalPage?.destroy();
  const exact: SharedTerminal = { herdr, paneID, terminalID: entry.terminal.terminal_id };
  const asking = askingTerminal !== undefined && askingTerminal.herdr === herdr && askingTerminal.paneID === paneID &&
    askingTerminal.terminalID === exact.terminalID;
  askingTerminal = undefined;
  const draft = drafts.get(draftKey(exact));
  drafts.delete(draftKey(exact));
  terminalPage = new TerminalPage(app, {
    agentKey: entry.terminal.agent_key,
    agentStatus: entry.terminal.agent?.status,
    herdr,
    paneID,
    terminalID: entry.terminal.terminal_id,
    title: entry.terminal.title,
    workspaceID: entry.workspace.id,
  }, {
    onHome: leaveTerminal,
    onNotifications: () => notifications.openSettings(),
    onShared: () => openSharedFiles(exact),
    onFilteredTickets: openTickets,
    onNewTicket: newTicketFromTerminal,
    onOpenTicket: openTicket,
    since: pageSince,
    ...(sharedFiles ? { shared: sharedFiles } : {}),
    ...(draft ? { draft } : {}),
    ...(asking ? { message: askForFileMessage } : {}),
  });
  syncSharedView();
}

function renderTerminalWaiting(): void {
  terminalPage?.destroy();
  terminalPage = undefined;
  app.className = "terminal-state-screen";
  const panel = element("section", "state-panel terminal-unavailable");
  panel.append(
    element("strong", undefined, "Connecting"),
    element("p", undefined, "Waiting for this terminal."),
    settingsAction(document, () => notifications.openSettings(), "terminal-notifications"),
    button("Home", leaveTerminal),
  );
  app.replaceChildren(panel);
}

function renderTerminalUnavailable(gone = true): void {
  terminalPage?.destroy();
  terminalPage = undefined;
  app.className = "terminal-state-screen";
  const panel = element("section", "state-panel terminal-unavailable");
  panel.append(
    element("strong", undefined, "Terminal unavailable"),
    ...(gone ? [element("p", undefined, "This terminal is no longer here.")] : []),
    settingsAction(document, () => notifications.openSettings(), "terminal-notifications"),
    button("Home", leaveTerminal),
  );
  app.replaceChildren(panel);
}

function leaveTerminal(): void {
  terminalPage?.destroy();
  terminalPage = undefined;
  selectedTerminal = undefined;
  selectedTerminalHerdr = undefined;
  restoreHomePlace = true;
  openPage("");
}

window.addEventListener("hashchange", ({ oldURL }) => {
  if (enterInvitationFromHash()) {
    projectSheets.close();
    return;
  }
  pageSince = Date.now();
  projectSheets.leavePage();
  newTicket.leavePage();
  createdNotice.hide();
  // Back on Home from a page that isn't a terminal, the person is where they left
  // it, in the Herdr they left it on. Home from a terminal has its own place.
  const scroll = leftAt();
  if (scroll !== undefined && homeInterfaceActive() && !parseTerminalRoute(new URL(oldURL).hash)) {
    homeScroll = scroll;
    restoreHomePlace = true;
    renderedTerminalPane = undefined;
  }
  render();
});
const resumeHome = () => {
  const replacement = homeResumeTracker.resumeReplacement();
  resumeHomeConnection(
    true,
    homeInterfaceActive(),
    renderHome,
    () => connectHome(replacement),
  );
};
window.addEventListener("offline", () => homeResumeTracker.markNonForeground());
window.addEventListener("online", resumeHome);
window.addEventListener("pagehide", () => homeResumeTracker.markNonForeground());
window.addEventListener("pageshow", resumeHome);
closeTerminalWhileCached(window, () => {
  terminalPage?.destroy();
  terminalPage = undefined;
}, () => {
  if (terminalPaneFromHash()) render();
});
document.addEventListener("visibilitychange", () => {
  syncSharedView();
  if (document.visibilityState !== "visible") {
    homeResumeTracker.markNonForeground();
    return;
  }
  resumeHome();
});

try {
  // Settings had a choice for screen readers in the full terminal until 0.10.3.
  window.localStorage.removeItem("shepherdr.terminal.screen-reader");
} catch { /* A browser that keeps nothing has nothing to remove. */ }
focusWithClick(document);
render();
if (!trustRoute) probeAccess();
