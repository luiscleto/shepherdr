package tickets

import (
	"crypto/sha256"
	"encoding/hex"
	"strconv"

	"github.com/luiscleto/shepherdr/internal/shares"
)

// Which terminal a ticket's watcher, asker, creator or assignee is
// (docs/tickets-v2-proposal.md, section 22). Every comparison of two terminal
// records in tickets goes through SameTerminal, and every key or handle that
// stands for one goes through terminalKey. Wakes are the exception: a wake is
// for one kind of agent (sameAgent), and lines are typed into a terminal one at
// a time (place).
//
// A record is the terminal checked when it was made: shares.Source, whose key
// has the terminal's process. While that process runs, the same key is the same
// terminal, whatever runs in it, as before. Herdr Core keeps a terminal's ID
// through its own restarts and the machine's, and never gives it to another
// terminal, also after the terminal is removed; another Herdr Core has another
// ID before the address. So a Herdr app terminal that had an agent is also the
// same terminal once its process changed, if the same kind of agent runs in it
// now. A record without an agent, or from the Herdr TUI, which reuses its IDs,
// never follows its terminal to another process.

// SameTerminal reports whether two records are the same terminal.
func SameTerminal(a, b shares.Source) bool {
	if a.Key() == b.Key() {
		return true
	}
	return Reconnects(a) && Reconnects(b) && a.PaneID == b.PaneID && a.TerminalID == b.TerminalID && a.Agent == b.Agent
}

// Reconnects reports a record that stays its terminal's after the terminal's
// process changed: a Herdr app terminal with an agent. Such a terminal is gone
// only once Herdr Core removed it.
func Reconnects(s shares.Source) bool {
	return s.Herdr == "core" && s.Agent != "" && s.PaneID != "" && s.TerminalID != ""
}

// terminalKey is the same for records that are the same terminal, except two of
// one process with different agents, which are rare enough to be told apart.
func terminalKey(s shares.Source) string {
	if !Reconnects(s) {
		return s.Key()
	}
	// The agent's name is the program's own, so each part is quoted.
	return "agent|" + strconv.Quote(s.PaneID) + "|" + strconv.Quote(s.TerminalID) + "|" + strconv.Quote(s.Agent)
}

// sameAgent reports records that are the same terminal with the same kind of
// agent. Two agents of one process are the same terminal, but a wake for one is
// never typed into the other, so neither one's wake waits for the other's.
func sameAgent(a, b shares.Source) bool { return terminalKey(a) == terminalKey(b) }

// place is the terminal itself, whatever runs in it: at most one line is typed
// into it at once, and one a minute.
func place(s shares.Source) string {
	return strconv.Quote(s.Herdr) + "|" + strconv.Quote(s.PaneID) + "|" + strconv.Quote(s.TerminalID)
}

// Handle is the opaque form of a terminal record that ticket pages and
// --json compare. Unlike shares.Source.Handle it is the same for records that
// are the same terminal. For a record that doesn't reconnect it is that handle.
func Handle(s shares.Source) string {
	if !Reconnects(s) {
		return s.Handle()
	}
	sum := sha256.Sum256([]byte(terminalKey(s)))
	return hex.EncodeToString(sum[:12])
}
