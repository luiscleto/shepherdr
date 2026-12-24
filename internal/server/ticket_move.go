package server

import (
	"context"
	"errors"
	"net/http"
	"regexp"
	"slices"

	"github.com/luiscleto/shepherdr/internal/herdr"
	"github.com/luiscleto/shepherdr/internal/shares"
	"github.com/luiscleto/shepherdr/internal/tickets"
)

// The person moves the unfinished tickets of a terminal that closed for good to
// a live one they pick (docs/move-tickets-proposal.md). This is the only way to
// do it: nothing on the share socket names a closed terminal or a target.

// ticketMovePath isn't "move", which puts a ticket in a project.
const ticketMovePath = ticketsPath + "move-tickets"

// maxMoved is how many tickets one move takes.
const maxMoved = 1000

// ticketMoveRequest is what the sheet showed when the person tapped Move.
type ticketMoveRequest struct {
	// Gone is the handle of the terminal that closed.
	Gone string `json:"gone"`
	// To is the agent they picked, as Home listed it, with its kind.
	To *movedTo `json:"to"`
	// Numbers are the tickets that were ticked.
	Numbers []int  `json:"numbers"`
	Key     string `json:"key"`
}

type movedTo struct {
	pickedTerminal
	Agent string `json:"agent"`
}

var handlePattern = regexp.MustCompile(`^[0-9a-f]{24}$`)

func (r ticketMoveRequest) valid() bool {
	if !handlePattern.MatchString(r.Gone) || r.To == nil || r.To.Agent == "" || r.To.PaneID == "" || r.To.TerminalID == "" ||
		r.To.Herdr != string(herdr.BackendCore) && r.To.Herdr != string(herdr.BackendTUI) ||
		len(r.Numbers) == 0 || len(r.Numbers) > maxMoved || !ticketKey.MatchString(r.Key) {
		return false
	}
	seen := map[int]bool{}
	for _, number := range r.Numbers {
		if number < 1 || seen[number] {
			return false
		}
		seen[number] = true
	}
	return true
}

// Why nothing moved. The page says each in its own words, with the names it
// showed.
const (
	moveUnreachable = "unreachable"
	moveNotGone     = "not_gone"
	moveTargetGone  = "target_gone"
	moveOtherAgent  = "other_agent"
	moveAlready     = "already_moved"
)

// ticketMoveResponse says which tickets moved and which didn't, or why none did.
type ticketMoveResponse struct {
	Moved   []int           `json:"moved"`
	Skipped []ticketSkipped `json:"skipped"`
	Reason  string          `json:"reason,omitempty"`
	Text    string          `json:"text,omitempty"`
}

type ticketSkipped struct {
	Number int          `json:"number"`
	Why    tickets.Skip `json:"why"`
}

// ticketMove moves the tickets. Whether the closed terminal is gone, and the
// picked one is there with the agent shown, is read fresh before the store is
// locked, as assigning does.
func (s *Server) ticketMove() http.HandlerFunc {
	return personChange(s, ticketMoveRequest.valid, func(writer http.ResponseWriter, request *http.Request, body ticketMoveRequest) error {
		response := ticketMoveResponse{Moved: []int{}, Skipped: []ticketSkipped{}}
		var to shares.Source
		gone, holds := s.tickets.Person().Holder(body.Gone, body.Numbers)
		// When it holds none of them, nothing moves; the store says why.
		if holds {
			ctx, cancel := context.WithTimeout(request.Context(), terminalCheckTime)
			defer cancel()
			response.Reason, response.Text = s.confirmGone(ctx, gone)
			if response.Reason == "" {
				to, response.Reason, response.Text = s.moveTarget(ctx, *body.To)
			}
		}
		return withCommitAuthority(request, func() error {
			status := http.StatusOK
			if response.Reason == "" {
				result, err := s.tickets.Person().MoveTerminal(tickets.TerminalMove{Gone: body.Gone, To: to, Numbers: body.Numbers, Key: body.Key})
				response.Moved = append(response.Moved, result.Moved...)
				for _, skipped := range result.Skipped {
					response.Skipped = append(response.Skipped, ticketSkipped{Number: skipped.Number, Why: skipped.Why})
				}
				switch {
				case err != nil:
					// The store logged why; the tickets that moved before it stay moved.
					status, response.Text = http.StatusInternalServerError, err.Error()
				case result.Already:
					response.Reason, response.Text = moveAlready, "these tickets were already moved"
				}
			}
			if response.Reason != "" {
				status = http.StatusConflict
			}
			writer.Header().Set("Cache-Control", "no-store")
			writeActionJSON(writer, status, response)
			return nil
		})
	})
}

// confirmGone checks again that the terminal closed for good: a Herdr Core
// terminal by a fresh read that doesn't have it and a live Home of its own Core
// without it, and a Herdr TUI one by its process.
func (s *Server) confirmGone(ctx context.Context, gone shares.Source) (reason, text string) {
	if gone.Herdr != string(herdr.BackendCore) {
		if shares.Closed(gone) {
			return "", ""
		}
		return moveNotGone, "that terminal is still running, so nothing moved"
	}
	_, err := s.agentTerminals(ctx, gone.Herdr, gone.PaneID)
	switch {
	case errors.Is(err, shares.ErrNoTerminal) && s.removedFromCore(gone):
		return "", ""
	case err == nil, errors.Is(err, shares.ErrNoAgent):
		return moveNotGone, "that terminal is still in Herdr Core, so nothing moved"
	case !errors.Is(err, shares.ErrNoTerminal), !live(s.coreProjector.Current()):
		// Core didn't answer, as while it hangs, or Home isn't live.
		return moveUnreachable, "Shepherdr can't reach Herdr Core now, so nothing moved. Try again once it's running"
	}
	// Another Core, or a Core whose state was wiped, says nothing about it.
	return moveNotGone, "Shepherdr can't tell that this terminal closed, so nothing moved"
}

// moveTarget is the picked terminal, read fresh, if the agent shown is in it.
func (s *Server) moveTarget(ctx context.Context, picked movedTo) (to shares.Source, reason, text string) {
	live, err := s.agentTerminals(ctx, picked.Herdr, picked.PaneID)
	switch {
	case err == nil && live.Source.TerminalID == picked.TerminalID && live.Source.Agent == picked.Agent:
		return live.Source, "", ""
	case err == nil && live.Source.TerminalID == picked.TerminalID:
		return shares.Source{}, moveOtherAgent, "a different agent is in that terminal now, so nothing moved"
	case err == nil, errors.Is(err, shares.ErrNoTerminal), errors.Is(err, shares.ErrNoAgent):
		return shares.Source{}, moveTargetGone, "that agent isn't there now, so nothing moved. Pick another agent"
	}
	return shares.Source{}, moveUnreachable, "Shepherdr couldn't read that terminal from Herdr, so nothing moved. Try again"
}

// terminalClosed reports a terminal that closed for good, for moving its
// tickets: a Herdr Core terminal, with or without an agent, once a live Home of
// its own Core doesn't have it, and any other once its process ended.
func (s *Server) terminalClosed(source shares.Source) bool {
	if source.Herdr == string(herdr.BackendCore) {
		return s.removedFromCore(source)
	}
	return shares.Closed(source)
}

// goneHolders are the handles of the terminals that closed for good and still
// hold a role in an unfinished ticket.
func (s *Server) goneHolders() []string {
	gone := []string{}
	for _, source := range s.tickets.Holders() {
		if handle := tickets.Handle(source); s.terminalClosed(source) && !slices.Contains(gone, handle) {
			gone = append(gone, handle)
		}
	}
	slices.Sort(gone)
	return gone
}
