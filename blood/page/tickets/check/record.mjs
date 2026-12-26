// Records what today's page makes of messages, addresses and times, for the tests.
//   node page/tickets/check/record.mjs WORK_FOLDER KIND COUNT > FILE     (from blood/)
// KIND is `messages` (the server's own, each with one thing changed), `routes` or `times`.
import { mkdirSync, readFileSync, writeFileSync, readdirSync } from "node:fs";
const [work, kind, count] = process.argv.slice(2), source = new URL("../../../../web/src/", import.meta.url);
for (const folder of ["", "terminal/"]) {
  mkdirSync(`${work}/${folder}`, { recursive: true });
  for (const name of readdirSync(new URL(folder, source))) {
    if (!name.endsWith(".ts") || name.endsWith(".test.ts")) continue;
    writeFileSync(`${work}/${folder}${name}`, readFileSync(new URL(folder + name, source), "utf8").replace(/from "(\..*)"/g, 'from "$1.ts"'));
  }
}
const T = await import(`${work}/tickets-model.ts`), S = await import(`${work}/shared-model.ts`);
let state = 7n;
const below = (n) => { state = (state * 1103515245n + 12345n) % 2147483648n; return Number(state / 65536n) % n; };
const pick = (list) => list[below(list.length)];
const cell = (s) => s.replace(/[\\\t\n\r]/g, (c) => ({ "\\": "\\\\", "\t": "\\t", "\n": "\\n", "\r": "\\r" })[c]);
const row = (...cells) => console.log(cells.map((c) => cell(String(c))).join("\t"));
row("kind", "from", "today");

const numbers = (list) => list.map((t) => t.number).join(" ");
const digest = {
  tickets(m) {
    const p = T.parseTicketsMessage(m);
    if (!p) return "refused";
    return [numbers(T.ticketsForYou(p.tickets)), ...T.ticketsByState(p.tickets).map((g) => `${T.ticketStateLabels[g.state]}: ${numbers(g.tickets)}`),
      ...p.tickets.map((t) => `${T.linksText(p.tickets, t)}, ${t.written_by.from ? S.fullName(t.written_by.from) : ""}`)].join(" / ");
  },
  shared(m) { const p = S.parseSharedMessage(m); return p ? p.map((f) => `${S.formatSize(f.size)} ${S.sharedThumbnailURL(f) !== undefined}`).join(" / ") : "refused"; },
  ticket(m) { const p = T.parseTicketDetail(m.ticket); return p ? `${p.number} ${p.trail.length} ${T.newestFirst(p.files).map((f) => f.id).join(" ")}` : "refused"; },
};
if (kind === "messages") {
  const all = JSON.parse(readFileSync(new URL("../../../../internal/server/testdata/page-messages.json", import.meta.url), "utf8"));
  for (const name of Object.keys(digest)) row(name, JSON.stringify(all[name]), digest[name](all[name]));
  // Short ones make a change to a rare part as likely as to a common one.
  all.tickets.tickets = [all.tickets.tickets[0], all.tickets.tickets[3]];
  const values = [null, "", "x", 0, 1, -1, 1.5, 2 ** 53, 1e300, true, false, [], {}, ["x"], "a\u202eb", "\u0007", " ", "a".repeat(32), "a".repeat(16), "core", "x".repeat(513), "task", "person"];
  // Where today's page takes anything, or null, and the Blood page refuses what the server never sends.
  const flags = new Set(["assigning", "old_core", "projects_unreadable", "waking", "closed", "waiting", "wakes", "waking_stopped", "full"]);
  const optional = new Set(["note", "option", "text", "body", "removed", "options", "waits_on"]);
  const looser = (key, x) => flags.has(key) && typeof x !== "boolean" || optional.has(key) && x === null || key === "why" && typeof x !== "string" || key === "shared_at" && x < 0;
  for (let i = 0; i < count; i++) {
    const name = pick(["tickets", "tickets", "ticket", "ticket", "shared"]), m = structuredClone(all[name]);
    let at = m, key;
    for (;;) {
      const keys = Object.keys(at);
      if (!keys.length) break;
      key = pick(keys);
      if (at[key] === null || typeof at[key] !== "object" || !Object.keys(at[key]).length || below(5) === 0) break;
      at = at[key];
    }
    const how = below(5);
    if (how === 0 && !Array.isArray(at)) delete at[key];
    else if (how === 1 && !Array.isArray(at)) at[pick(["extra", "", "Number", "from"])] = pick(values);
    else if (how === 2 && Array.isArray(at)) at.push(structuredClone(at[key]));
    else at[key] = pick(values);
    if (name === "ticket" && !m.ticket || looser(key, at[key])) continue;
    row(name, JSON.stringify(m), digest[name](m));
  }
}
if (kind === "routes") {
  const pieces = ["#tickets", "#ticket=", "#ticket", "&", "=", "1", "12", "0", "01", "-1", "1.0", "9007199254740993", "tickets", "&file=" + "c".repeat(32), "&file=x", "&project=" + "2".repeat(16), "&space=" + "1".repeat(16),
    "&space=", "&list=all", "&list=for_you", "&list=x", "&assigned=you", "&assigned=nobody", "&assigned=terminal", "&herdr=core", "&herdr=tui", "&terminal=t1", "&terminal=a%20b", "&terminal=%zz+", "&terminal_id=core:t1", "&terminal_id=é", "&source=" + "a".repeat(24), "&source=q", "%26", "é"];
  const good = ["#tickets", "#ticket=7"], assigned = "&assigned=terminal&herdr=core&terminal=t1&terminal_id=core%3At1";
  for (let i = 0; i < count; i++) {
    let hash = pick([...good, ...good, "", "#ticket=", assigned, `${good[i % 2]}${assigned}`]);
    for (let n = below(5); n > 0; n--) hash += pick(pieces);
    const r = T.parseTicketRoute(hash);
    row("route", hash, r ? T.ticketHash(r) : "none");
  }
}
if (kind === "times") {
  // Run with TZ set. The offsets are what the browser would answer.
  const now = Date.UTC(2026, 2, 8, 12), spans = [1e5, 4e6, 9e7, 2e8, 4e10, 4e11];
  for (let i = 0; i < count; i++) {
    const today = now + (below(32768) - 16384) * 60_000 * 20, at = Math.max(0, Math.round(today - (below(32768) / 32768) * pick(spans) + 1000));
    const ahead = (t) => -new Date(Math.floor(t / 900_000) * 900_000).getTimezoneOffset();
    row("time", `${at} ${today} ${ahead(at)} ${ahead(today)}`, `${S.formatShared(at, new Date(today))} / ${T.clockTime(at, new Date(today))}`);
  }
}
