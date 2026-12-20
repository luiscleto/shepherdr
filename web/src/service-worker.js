"use strict";

self.addEventListener("install", (event) => {
  event.waitUntil(self.skipWaiting());
});

self.addEventListener("activate", (event) => {
  event.waitUntil(self.clients.claim());
});

self.addEventListener("push", (event) => {
  let payload;
  try {
    payload = event.data?.json();
  } catch {
    payload = undefined;
  }
  const notice = notificationFor(payload);
  event.waitUntil(self.registration.showNotification(notice.title, {
    body: notice.body,
    data: { destination: notice.destination },
    icon: "/icon-192.png",
    badge: "/icon-192.png",
  }));
});

self.addEventListener("notificationclick", (event) => {
  event.notification.close();
  const destination = safeDestination(event.notification.data?.destination);
  const absolute = new URL(destination, self.location.origin).href;
  event.waitUntil(self.clients.openWindow(absolute));
});

function notificationFor(value) {
  if (!value || typeof value !== "object") return fallbackNotice();
  if ((value.kind === "workspace_opened" || value.kind === "workspace_closed") && value.destination !== "/") {
    return fallbackNotice();
  }
  const destination = safeDestination(value.destination);
  const workspaceName = usableWorkspaceName(value.workspace_name);
  // For Herdr Core, Shepherdr says space, as the Herdr app does.
  const herdr = value.herdr === "core" ? "core" : "tui";
  const core = herdr === "core";
  const space = core ? "space" : "workspace";
  const Space = core ? "Space" : "Workspace";
  if (value.kind === "trusted_sign_in_added" || value.kind === "trusted_sign_in_removed") {
    if (value.destination !== "/") return fallbackNotice();
    const label = usableTrustLabel(value.trust_label);
    const added = value.kind === "trusted_sign_in_added";
    return {
      title: added ? "Trusted sign-in added" : "Trusted sign-in removed",
      body: label ? `Label: ${label}` : `A trusted sign-in was ${added ? "added" : "removed"}.`,
      destination: "/",
    };
  }
  if (value.kind === "workspace_opened") {
    return workspaceName
      ? { title: `${Space} opened`, body: workspaceName, destination: "/" }
      : { title: "Shepherdr", body: `A ${space} opened.`, destination: "/" };
  }
  if (value.kind === "workspace_closed") {
    return workspaceName
      ? { title: `${Space} closed`, body: workspaceName, destination: "/" }
      : { title: "Shepherdr", body: `A ${space} closed.`, destination: "/" };
  }
  if (value.kind === "file_shared") return fileSharedNotice(value, destination, workspaceName, core);
  if (value.kind === "ticket") return ticketNotice(value, destination, workspaceName, core);
  if (value.kind !== "status" || !validOpaqueID(value.pane_id) || !validOpaqueID(value.terminal_id)) {
    return fallbackNotice();
  }
  if (!statusDestinationMatches(destination, value.pane_id, value.terminal_id, herdr)) return fallbackNotice();
  // A Herdr app terminal under Other terminals is in no space.
  const place = core && value.other_terminals === true ? "terminal" : space;
  const bodies = {
    blocked: `A ${place} needs attention.`,
    done: `A ${place} finished.`,
    idle: `A ${place} is idle.`,
    unknown: `A ${place} status changed.`,
    working: `A ${place} is working.`,
  };
  if (core) bodies.error = bodies.blocked;
  if (!Object.prototype.hasOwnProperty.call(bodies, value.status)) return fallbackNotice();
  const titles = {
    blocked: "Agent is blocked",
    error: "Agent status is error",
    done: "Agent is done",
    idle: "Agent is idle",
    unknown: "Agent status is unknown",
    working: "Agent is working",
  };
  if (!workspaceName) return { title: "Shepherdr", body: bodies[value.status], destination };
  // A name the person gave the terminal or its tab, when there is one.
  const name = usableGivenName(value.name);
  return { title: name ? `${name} is ${value.status}` : titles[value.status], body: workspaceName, destination };
}

// A File shared notice never names the files. It opens Shared files,
// filtered to the terminal that shared them when it has one.
function fileSharedNotice(value, destination, workspaceName, core) {
  if (!sharedDestination(destination)) return fallbackNotice();
  if (!workspaceName) return { title: "File shared", body: "A file was shared.", destination };
  const name = usableGivenName(value.name);
  const place = core && value.other_terminals === true ? "" : workspaceName;
  return {
    title: name ? `File shared from ${name}` : "File shared",
    body: place || "A file was shared.",
    destination,
  };
}

// A ticket notice never carries anything an agent wrote on the ticket: only
// its number, what happened, and who from by the names the person gave.
function ticketNotice(value, destination, workspaceName, core) {
  const number = value.ticket;
  if (!Number.isSafeInteger(number) || number < 1 || destination !== `/#ticket=${number}`) return fallbackNotice();
  const name = usableGivenName(value.name);
  const from = name ? ` from ${name}` : "";
  const by = name ? ` by ${name}` : "";
  const titles = {
    for_you: `Ticket #${number} for you${from}`,
    assigned: `Ticket #${number} assigned to you${by}`,
    commented: `New comment on ticket #${number}${from}`,
    created: `Ticket #${number} created${by}`,
    open: `Ticket #${number} is Open`,
    started: `Ticket #${number} is Started`,
    paused: `Ticket #${number} is Paused`,
    finished: `Ticket #${number} is Finished`,
    dropped: `Ticket #${number} is Dropped`,
    stopped: `Ticket #${number} stopped waking agents`,
  };
  if (!Object.prototype.hasOwnProperty.call(titles, value.ticket_kind)) return fallbackNotice();
  const outside = value.herdr !== "core" && value.herdr !== "tui";
  const place = core && value.other_terminals === true ? "Other terminals" : workspaceName;
  return { title: titles[value.ticket_kind], body: outside ? "Outside Herdr" : place || "A ticket changed.", destination };
}

function sharedDestination(destination) {
  try {
    const parsed = new URL(destination, self.location.origin);
    if (parsed.pathname !== "/") return false;
    if (parsed.hash === "#shared") return true;
    const parameters = new URLSearchParams(parsed.hash.slice(1));
    return parsed.hash.startsWith("#shared&") && parameters.get("shared") === "" &&
      (parameters.get("herdr") === "tui" || parameters.get("herdr") === "core") &&
      /^[0-9a-f]{24}$/.test(parameters.get("source") ?? "");
  } catch {
    return false;
  }
}

function usableWorkspaceName(value) {
  if (typeof value !== "string") return "";
  const name = cleanText(value);
  return name && Array.from(name).length <= 160 ? name : "";
}

// Workspace names and trusted-sign-in labels are untrusted. As Shepherdr
// does, drop control and format characters, bidi controls among them, and
// fold runs of spaces, so a name can't reorder or break the text around it.
function cleanText(value) {
  return value
    .replace(/[\t\n\v\f\r \u0085\u00a0\u1680\u2000-\u200a\u2028\u2029\u202f\u205f\u3000]/gu, " ")
    .replace(/[\p{Cc}\p{Cf}\ufffd]/gu, "")
    .split(" ")
    .filter(Boolean)
    .join(" ");
}

// Shepherdr sends a given name already cleaned and at most 60 characters.
// Anything else is not shown.
function usableGivenName(value) {
  if (typeof value !== "string") return "";
  const name = value.trim();
  return name && Array.from(name).length <= 60 && !/[\u0000-\u001f\u007f-\u009f]/u.test(name) ? name : "";
}

function usableTrustLabel(value) {
  if (typeof value !== "string") return "";
  const label = cleanText(value);
  return label && Array.from(label).length <= 160 ? label : "";
}

function fallbackNotice() {
  return { title: "Shepherdr", body: "A workspace changed.", destination: "/" };
}

function validOpaqueID(value) {
  return typeof value === "string" && value.length > 0 && value.length <= 512;
}

// A link or payload without herdr is from the Herdr TUI.
function statusDestinationMatches(destination, paneID, terminalID, herdr) {
  try {
    const parsed = new URL(destination, self.location.origin);
    const parameters = new URLSearchParams(parsed.hash.slice(1));
    return parsed.pathname === "/" && parameters.get("terminal") === paneID &&
      parameters.get("terminal_id") === terminalID && (parameters.get("herdr") ?? "tui") === herdr;
  } catch {
    return false;
  }
}

function safeDestination(value) {
  if (typeof value !== "string" || value.length > 1200 || !value.startsWith("/")) return "/";
  try {
    const parsed = new URL(value, self.location.origin);
    if (parsed.origin !== self.location.origin || parsed.pathname !== "/") return "/";
    return parsed.pathname + parsed.search + parsed.hash;
  } catch {
    return "/";
  }
}
