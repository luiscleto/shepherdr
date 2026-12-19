package server

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/luiscleto/shepherdr/internal/shares"
	"github.com/luiscleto/shepherdr/internal/tickets"
)

// A note or comment is at most 8 KiB, which JSON can write as up to six times
// as many bytes.
const (
	maxTicketBody     = 64 << 10
	terminalCheckTime = 5 * time.Second
)

// AgentTerminals checks a terminal the person picked from the live list, as
// shares.Herdrs.AgentTerminal does.
type AgentTerminals func(ctx context.Context, herdr, paneID string) (*shares.Source, error)

// SetTickets serves the questions agents asked, kept in store. Only these
// routes reach store.Person.
func (s *Server) SetTickets(store *tickets.Store, terminals AgentTerminals) {
	s.tickets = store
	s.agentTerminals = terminals
}

// ticketRoutes are the person's changes to a ticket, each a POST under
// ticketsPath.
var ticketRoutes = map[string]func(*Server, ticketRequest) (tickets.Ticket, error){
	"answer": func(s *Server, r ticketRequest) (tickets.Ticket, error) {
		return s.tickets.Person().Answer(r.Number, r.Revision, tickets.Answer{Kind: r.Answer, Option: r.Option, Note: r.Text})
	},
	"assign": (*Server).ticketAssign,
	"watchers/add": func(s *Server, r ticketRequest) (tickets.Ticket, error) {
		return s.tickets.Person().AddWatcher(r.Number, *r.terminal)
	},
	"watchers/remove": func(s *Server, r ticketRequest) (tickets.Ticket, error) {
		return s.tickets.Person().RemoveWatcher(r.Number, r.Watcher)
	},
	"comment": func(s *Server, r ticketRequest) (tickets.Ticket, error) {
		return s.tickets.Person().Comment(r.Number, r.Text)
	},
	"finish": func(s *Server, r ticketRequest) (tickets.Ticket, error) {
		return s.tickets.Person().Finish(r.Number)
	},
	"drop": func(s *Server, r ticketRequest) (tickets.Ticket, error) {
		return s.tickets.Person().Drop(r.Number)
	},
	"delete": func(s *Server, r ticketRequest) (tickets.Ticket, error) {
		return tickets.Ticket{}, s.tickets.Person().Delete(r.Number)
	},
}

const ticketsPath = "/api/tickets/"

// ticketNumber reads a ticket's address, written exactly one way.
func ticketNumber(path string) (int, bool) {
	text, found := strings.CutPrefix(path, ticketsPath)
	number, err := strconv.Atoi(text)
	return number, found && err == nil && number > 0 && strconv.Itoa(number) == text
}

// ticketRequest is one change. Each route uses only its own fields.
type ticketRequest struct {
	Number int `json:"number"`
	// Revision is the question as the person saw it when they answered.
	Revision int                `json:"revision"`
	Answer   tickets.AnswerKind `json:"answer"`
	Option   string             `json:"option"`
	// Text is the note with an answer, or a comment.
	Text string `json:"text"`
	// To is who to assign: person, nobody or terminal.
	To string `json:"to"`
	// Terminal is the picked terminal, as Home lists it.
	Terminal *pickedTerminal `json:"terminal"`
	// Watcher is the handle of the watcher to remove.
	Watcher string `json:"watcher"`

	terminal *shares.Source
}

type pickedTerminal struct {
	Herdr      string `json:"herdr"`
	PaneID     string `json:"pane_id"`
	TerminalID string `json:"terminal_id"`
}

func (s *Server) ticketAssign(r ticketRequest) (tickets.Ticket, error) {
	person := s.tickets.Person()
	switch {
	case r.terminal != nil:
		return person.Assign(r.Number, *r.terminal)
	case r.To == "person":
		return person.AssignToMe(r.Number)
	case r.To == "nobody":
		return person.AssignNobody(r.Number)
	}
	return tickets.Ticket{}, &tickets.Refusal{Reason: tickets.Invalid, Text: "pick who to assign"}
}

// ticketWho is who did something. Names are untrusted text.
type ticketWho struct {
	Kind tickets.WhoKind `json:"kind"`
	From *sharedFrom     `json:"from,omitempty"`
}

type ticketAssignee struct {
	Who ticketWho `json:"who"`
	By  ticketWho `json:"by"`
	At  int64     `json:"at"`
}

type ticketWatcher struct {
	From  sharedFrom  `json:"from"`
	Why   tickets.Why `json:"why"`
	Since int64       `json:"since"`
}

type ticketFile struct {
	ID   string      `json:"id"`
	Name string      `json:"name"`
	Size int64       `json:"size"`
	Kind shares.Kind `json:"kind"`
	Tag  string      `json:"tag"`
}

type ticketAnswer struct {
	Kind   tickets.AnswerKind `json:"kind"`
	Option string             `json:"option,omitempty"`
	Note   string             `json:"note,omitempty"`
	At     int64              `json:"at"`
}

// ticketSummary is a ticket in the list: everything but its body and trail.
type ticketSummary struct {
	Number  int           `json:"number"`
	Kind    tickets.Kind  `json:"kind"`
	State   tickets.State `json:"state"`
	Title   string        `json:"title"`
	Project string        `json:"project,omitempty"`
	AskedBy ticketWho     `json:"asked_by"`
	// AskedAt is when it last became For you.
	AskedAt int64 `json:"asked_at"`
	// ChangedAt is when someone last did anything to it. Shepherdr ending the
	// watch of a terminal that closed doesn't count.
	ChangedAt int64           `json:"changed_at"`
	Assignee  *ticketAssignee `json:"assignee,omitempty"`
	Watchers  []ticketWatcher `json:"watchers"`
	Options   []string        `json:"options,omitempty"`
	Answer    *ticketAnswer   `json:"answer,omitempty"`
	Files     []ticketFile    `json:"files"`
	Revision  int             `json:"revision"`
	// Changes is how long the trail is, so a page showing an older one knows
	// to load it again.
	Changes int `json:"changes"`
}

type ticketEntry struct {
	At     int64         `json:"at"`
	Who    ticketWho     `json:"who"`
	What   tickets.What  `json:"what"`
	Whom   *ticketWho    `json:"whom,omitempty"`
	Text   string        `json:"text,omitempty"`
	Answer *ticketAnswer `json:"answer,omitempty"`
}

type ticketDetail struct {
	ticketSummary
	Body  string        `json:"body,omitempty"`
	Trail []ticketEntry `json:"trail"`
	// Full says agents may have no room left to ask on this ticket again.
	Full bool `json:"full,omitempty"`
}

// ticketsMessage is the complete list, sent on the Home connection when it
// opens and whenever a ticket, or whether one of its terminals is current,
// changes.
type ticketsMessage struct {
	Type    string          `json:"type"`
	Epoch   string          `json:"epoch"`
	Tickets []ticketSummary `json:"tickets"`
}

// ticketViews builds what the browser sees, checking each terminal once.
type ticketViews struct {
	server  *Server
	current map[string]*sharedTarget
}

func (v ticketViews) from(source shares.Source) sharedFrom {
	key := source.Key()
	target, checked := v.current[key]
	if !checked {
		if found, ok := v.server.sharedCurrentTarget(source); ok {
			target = &found
		}
		v.current[key] = target
	}
	from := recordedFrom(source)
	from.Current = target
	return from
}

// recordedFrom is a terminal by its names from that moment.
func recordedFrom(source shares.Source) sharedFrom {
	return sharedFrom{Herdr: source.Herdr, Handle: source.Handle(), Place: source.Place, Tab: source.Tab, Agent: source.Agent}
}

func (v ticketViews) who(who tickets.Who) ticketWho {
	view := ticketWho{Kind: who.Kind}
	if who.Terminal != nil {
		from := v.from(*who.Terminal)
		view.From = &from
	}
	return view
}

func recordedWho(who tickets.Who) ticketWho {
	view := ticketWho{Kind: who.Kind}
	if who.Terminal != nil {
		from := recordedFrom(*who.Terminal)
		view.From = &from
	}
	return view
}

func answerView(answer *tickets.Answer) *ticketAnswer {
	if answer == nil {
		return nil
	}
	return &ticketAnswer{Kind: answer.Kind, Option: answer.Option, Note: answer.Note, At: answer.At.UnixMilli()}
}

func (v ticketViews) summary(ticket tickets.Ticket) ticketSummary {
	view := ticketSummary{
		Number: ticket.Number, Kind: ticket.Kind, State: ticket.State, Title: ticket.Title, Project: ticket.Project,
		AskedBy: v.who(ticket.AskedBy), Options: ticket.Options, Answer: answerView(ticket.Answer),
		Revision: ticket.Revision, Changes: len(ticket.Trail),
		Watchers: make([]ticketWatcher, 0, len(ticket.Watchers)), Files: make([]ticketFile, 0, len(ticket.Files)),
	}
	for _, entry := range slices.Backward(ticket.Trail) {
		if entry.To == tickets.ForYou {
			view.AskedAt = entry.At.UnixMilli()
			break
		}
	}
	for _, entry := range slices.Backward(ticket.Trail) {
		if entry.Who.Kind != tickets.Shepherdr {
			view.ChangedAt = entry.At.UnixMilli()
			break
		}
	}
	if assignee := ticket.Assignee; assignee != nil {
		view.Assignee = &ticketAssignee{Who: v.who(assignee.Who), By: recordedWho(assignee.By), At: assignee.At.UnixMilli()}
	}
	for _, watcher := range ticket.Watchers {
		view.Watchers = append(view.Watchers, ticketWatcher{From: v.from(watcher.Terminal), Why: watcher.Why, Since: watcher.Since.UnixMilli()})
	}
	for _, file := range ticket.Files {
		view.Files = append(view.Files, ticketFile{ID: file.ShareID, Name: file.Name, Size: file.Size, Kind: file.Kind, Tag: shares.Tag(file.Name)})
	}
	return view
}

func (s *Server) ticketList() ticketsMessage {
	views := ticketViews{server: s, current: map[string]*sharedTarget{}}
	message := ticketsMessage{Type: "tickets", Epoch: s.epoch, Tickets: []ticketSummary{}}
	for _, ticket := range s.tickets.List() {
		message.Tickets = append(message.Tickets, views.summary(ticket))
	}
	return message
}

func (s *Server) ticketDetail(ticket tickets.Ticket) ticketDetail {
	views := ticketViews{server: s, current: map[string]*sharedTarget{}}
	view := ticketDetail{ticketSummary: views.summary(ticket), Body: ticket.Body, Full: ticket.Full(),
		Trail: make([]ticketEntry, 0, len(ticket.Trail))}
	for _, entry := range ticket.Trail {
		line := ticketEntry{At: entry.At.UnixMilli(), Who: recordedWho(entry.Who), What: entry.What, Text: entry.Text, Answer: answerView(entry.Answer)}
		if entry.Whom != nil {
			whom := recordedWho(*entry.Whom)
			line.Whom = &whom
		}
		view.Trail = append(view.Trail, line)
	}
	return view
}

// ticketResponse answers a ticket route: the ticket as it is now, or why
// nothing changed.
type ticketResponse struct {
	Ticket *ticketDetail  `json:"ticket,omitempty"`
	Reason tickets.Reason `json:"reason,omitempty"`
	Text   string         `json:"text,omitempty"`
}

// ticketShow serves one ticket with its body and trail.
func (s *Server) ticketShow(writer http.ResponseWriter, request *http.Request) {
	request, lease, ok := s.bindAccessRequest(request)
	if !ok {
		writeAccessError(writer, http.StatusUnauthorized, "Sign in again.")
		return
	}
	if lease != nil {
		defer lease.Close()
		defer cleanupBoundRequest(request)
	}
	number, valid := ticketNumber(request.URL.Path)
	if !valid {
		http.NotFound(writer, request)
		return
	}
	if err := withCommitAuthority(request, func() error {
		s.writeTicket(writer, number, nil)
		return nil
	}); err != nil {
		writeAccessError(writer, http.StatusUnauthorized, "Sign in again.")
	}
}

// writeTicket writes the ticket as it is now, with why a change was refused.
func (s *Server) writeTicket(writer http.ResponseWriter, number int, refused error) {
	var response ticketResponse
	status := http.StatusOK
	ticket, err := s.tickets.Get(number)
	if err == nil {
		detail := s.ticketDetail(ticket)
		response.Ticket = &detail
	} else if refused == nil {
		refused = err
	}
	if refused != nil {
		status, response.Text = http.StatusInternalServerError, refused.Error()
		var refusal *tickets.Refusal
		if errors.As(refused, &refusal) {
			status, response.Reason = http.StatusConflict, refusal.Reason
			if response.Ticket == nil {
				status = http.StatusNotFound
			}
		}
	}
	writer.Header().Set("Cache-Control", "no-store")
	writeActionJSON(writer, status, response)
}

// ticketChange is the handler for one of ticketRoutes.
func (s *Server) ticketChange(name string) http.HandlerFunc {
	change := ticketRoutes[name]
	return func(writer http.ResponseWriter, request *http.Request) {
		request, lease, ok := s.bindAccessRequest(request)
		if !ok {
			writeAccessError(writer, http.StatusUnauthorized, "Sign in again.")
			return
		}
		if lease != nil {
			defer lease.Close()
			defer cleanupBoundRequest(request)
		}
		var body ticketRequest
		decoder := json.NewDecoder(http.MaxBytesReader(writer, request.Body, maxTicketBody))
		decoder.DisallowUnknownFields()
		if !exactJSONContentType(request) || decoder.Decode(&body) != nil || decoder.Decode(new(any)) != io.EOF || body.Number < 1 ||
			(body.Terminal != nil) != (name == "watchers/add" || name == "assign" && body.To == "terminal") {
			writeRefusal(writer, http.StatusBadRequest, "invalid_request", "")
			return
		}
		var changeErr error
		if body.Terminal != nil {
			body.terminal, changeErr = s.pickedTerminal(request.Context(), *body.Terminal)
		}
		if err := withCommitAuthority(request, func() error {
			if changeErr == nil {
				_, changeErr = change(s, body)
			}
			if changeErr == nil && name == "delete" {
				writer.Header().Set("Cache-Control", "no-store")
				writeActionJSON(writer, http.StatusOK, ticketResponse{})
				return nil
			}
			s.writeTicket(writer, body.Number, changeErr)
			return nil
		}); err != nil {
			writeAccessError(writer, http.StatusUnauthorized, "Sign in again.")
		}
	}
}

// pickedTerminal is the exact terminal the person picked, if an agent is in it
// now. Another terminal that took its place isn't it.
func (s *Server) pickedTerminal(ctx context.Context, picked pickedTerminal) (*shares.Source, error) {
	ctx, cancel := context.WithTimeout(ctx, terminalCheckTime)
	defer cancel()
	source, err := s.agentTerminals(ctx, picked.Herdr, picked.PaneID)
	if err != nil || source.TerminalID != picked.TerminalID {
		return nil, &tickets.Refusal{Reason: tickets.NotFound, Text: "that agent isn't there now; pick another one"}
	}
	return source, nil
}
