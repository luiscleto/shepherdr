package server

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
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
type AgentTerminals func(ctx context.Context, herdr, paneID string) (*shares.Source, *shares.Space, error)

// madeOnce remembers the person's last changes by the key the page gave each. A
// page that got no reply in time sends a change again with the same key, and it
// is still made only once.
type madeOnce struct {
	mu      sync.Mutex
	tickets map[string]int
	keys    []string
}

const maxMadeKeys = 1000

// run makes a change, unless one with this key was made already, and returns
// the number of its ticket. A change without a key is always made.
func (m *madeOnce) run(key string, change func() (int, error)) (int, error) {
	if key == "" {
		return change()
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if number, made := m.tickets[key]; made {
		return number, nil
	}
	number, err := change()
	if err != nil {
		return number, err
	}
	if m.tickets == nil {
		m.tickets = map[string]int{}
	}
	m.tickets[key] = number
	if m.keys = append(m.keys, key); len(m.keys) > maxMadeKeys {
		delete(m.tickets, m.keys[0])
		m.keys = m.keys[1:]
	}
	return number, nil
}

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
	newTicket: func(s *Server, r ticketRequest) (tickets.Ticket, error) {
		return s.tickets.Person().New(tickets.NewTask{Title: r.Title, Body: r.Text, Terminal: r.terminal, In: r.in, Mine: r.To == "person", Space: r.Space, Project: r.Project})
	},
	"assign": (*Server).ticketAssign,
	"watchers/add": func(s *Server, r ticketRequest) (tickets.Ticket, error) {
		return s.tickets.Person().AddWatcher(r.Number, *r.terminal)
	},
	"watchers/remove": func(s *Server, r ticketRequest) (tickets.Ticket, error) {
		return s.tickets.Person().RemoveWatcher(r.Number, r.Watcher)
	},
	"move": func(s *Server, r ticketRequest) (tickets.Ticket, error) {
		return s.tickets.Person().Move(r.Number, r.Project)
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

// newTicket is the one of ticketRoutes that creates a ticket.
const newTicket = "new"

// ticketNumber reads a ticket's address, written exactly one way.
func ticketNumber(path string) (int, bool) {
	text, found := strings.CutPrefix(path, ticketsPath)
	number, err := strconv.Atoi(text)
	return number, found && err == nil && number > 0 && strconv.Itoa(number) == text
}

// ticketRequest is one change. Each route uses only its own fields.
type ticketRequest struct {
	// Key is the page's own for a change that mustn't be made twice.
	Key    string `json:"key"`
	Number int    `json:"number"`
	// Revision is the question as the person saw it when they answered.
	Revision int                `json:"revision"`
	Answer   tickets.AnswerKind `json:"answer"`
	Option   string             `json:"option"`
	// Text is the note with an answer, a comment, or a new ticket's details.
	Text  string `json:"text"`
	Title string `json:"title"`
	// Space is the key of the space whose menu a new ticket was opened from.
	Space string `json:"space"`
	// To is who to assign: person, nobody or terminal.
	To string `json:"to"`
	// Terminal is the picked terminal, as Home lists it.
	Terminal *pickedTerminal `json:"terminal"`
	// Watcher is the handle of the watcher to remove.
	Watcher string `json:"watcher"`
	// Project is the ID of the one to put it in, or empty to follow its space.
	Project string `json:"project"`

	terminal *shares.Source
	in       *shares.Space
}

func (r ticketRequest) valid(name string) bool {
	picks := name == "watchers/add" || r.To == "terminal" && (name == "assign" || name == newTicket)
	return (r.Number >= 1) == (name != newTicket) && r.Number >= 0 && (r.Terminal != nil) == picks &&
		(r.Key == "" || ticketKey.MatchString(r.Key)) &&
		(name != newTicket || slices.Contains([]string{"person", "nobody", "terminal"}, r.To))
}

var ticketKey = regexp.MustCompile(`^[0-9a-f]{32}$`)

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
	Number int           `json:"number"`
	Kind   tickets.Kind  `json:"kind"`
	State  tickets.State `json:"state"`
	Title  string        `json:"title"`
	// Space is the key of its space.
	Space string `json:"space,omitempty"`
	// Projects are the IDs of the projects it is in.
	Projects []string `json:"projects"`
	// PutBy is who put it in its project, or nil when it follows its space.
	PutBy   *ticketWho `json:"put_by,omitempty"`
	AskedBy ticketWho  `json:"asked_by"`
	// AskedAt is when it last became For you, or a task was created.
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

type ticketProject struct {
	ID     string    `json:"id"`
	Name   string    `json:"name"`
	Spaces []string  `json:"spaces"`
	By     ticketWho `json:"by"`
	// Revision is what an edit is made to.
	Revision int `json:"revision"`
}

// ticketSpace is an open space, or a closed one that a ticket or project uses.
type ticketSpace struct {
	Key   string `json:"key"`
	Herdr string `json:"herdr"`
	// ID is the space Home lists. A closed one has none, because a Herdr TUI can
	// give its ID to another.
	ID     string `json:"id,omitempty"`
	Name   string `json:"name"`
	Closed bool   `json:"closed,omitempty"`
	// Parent is the key of the workspace this worktree is grouped under.
	Parent string `json:"parent,omitempty"`
}

// ticketsMessage is the complete list, sent on the Home connection when it
// opens and whenever a ticket, a project, a space, or whether one of the
// tickets' terminals is current, changes.
type ticketsMessage struct {
	Type     string          `json:"type"`
	Epoch    string          `json:"epoch"`
	Tickets  []ticketSummary `json:"tickets"`
	Projects []ticketProject `json:"projects"`
	Spaces   []ticketSpace   `json:"spaces"`
	// Latest are the latest active projects of the current terminals.
	Latest []ticketLatest `json:"latest"`
	// ProjectsUnreadable says projects can't be shown or changed.
	ProjectsUnreadable bool `json:"projects_unreadable,omitempty"`
}

// ticketLatest is the default project of a new ticket for this exact terminal.
type ticketLatest struct {
	Herdr      string `json:"herdr"`
	PaneID     string `json:"pane_id"`
	TerminalID string `json:"terminal_id"`
	Project    string `json:"project"`
}

// ticketViews builds what the browser sees, checking each terminal once.
type ticketViews struct {
	server  *Server
	groups  tickets.Groups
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
		Number: ticket.Number, Kind: ticket.Kind, State: ticket.State, Title: ticket.Title, Space: ticket.Space, Projects: []string{},
		AskedBy: v.who(ticket.AskedBy), Options: ticket.Options, Answer: answerView(ticket.Answer),
		Revision: ticket.Revision, Changes: len(ticket.Trail),
		Watchers: make([]ticketWatcher, 0, len(ticket.Watchers)), Files: make([]ticketFile, 0, len(ticket.Files)),
	}
	for _, project := range v.groups.Of(ticket) {
		view.Projects = append(view.Projects, project.ID)
	}
	if _, put := v.groups.Put(ticket); put {
		by := recordedWho(ticket.PutBy())
		view.PutBy = &by
	}
	for _, entry := range slices.Backward(ticket.Trail) {
		if entry.To == tickets.ForYou || entry.What == tickets.Created {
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

func (s *Server) ticketViews() ticketViews {
	return ticketViews{server: s, groups: s.tickets.Groups(), current: map[string]*sharedTarget{}}
}

func (s *Server) ticketList() ticketsMessage {
	views := s.ticketViews()
	message := ticketsMessage{Type: "tickets", Epoch: s.epoch, Tickets: []ticketSummary{}, Projects: []ticketProject{}, Spaces: []ticketSpace{}, Latest: []ticketLatest{},
		ProjectsUnreadable: views.groups.Unreadable}
	for _, project := range views.groups.Projects {
		message.Projects = append(message.Projects, ticketProject{ID: project.ID, Name: project.Name, Spaces: append([]string{}, project.Spaces...),
			By: recordedWho(project.By), Revision: project.Revision})
	}
	for _, space := range views.groups.Spaces {
		view := ticketSpace{Key: space.Key, Herdr: space.Herdr, ID: space.ID, Name: space.ShownName(), Closed: space.Closed(), Parent: space.Parent}
		if view.Closed {
			view.ID = ""
		}
		message.Spaces = append(message.Spaces, view)
	}
	list := s.tickets.List()
	for _, ticket := range list {
		message.Tickets = append(message.Tickets, views.summary(ticket))
	}
	for _, latest := range views.groups.LatestProjects(list) {
		if from := views.from(latest.Terminal); from.Current != nil {
			message.Latest = append(message.Latest, ticketLatest{Herdr: from.Herdr, PaneID: from.Current.PaneID, TerminalID: from.Current.TerminalID, Project: latest.Project})
		}
	}
	return message
}

func (s *Server) ticketDetail(ticket tickets.Ticket) ticketDetail {
	views := s.ticketViews()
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
		if status = response.refuse(refused); status == http.StatusConflict && response.Ticket == nil {
			status = http.StatusNotFound
		}
	}
	writer.Header().Set("Cache-Control", "no-store")
	writeActionJSON(writer, status, response)
}

// refuse puts why nothing changed in the response and returns its status.
func (r *ticketResponse) refuse(err error) int {
	r.Text = err.Error()
	var refusal *tickets.Refusal
	if errors.As(err, &refusal) {
		r.Reason = refusal.Reason
		return http.StatusConflict
	}
	return http.StatusInternalServerError
}

// writeOutcome answers a change that has no ticket to show: that it was made,
// or why it wasn't.
func writeOutcome(writer http.ResponseWriter, err error) {
	status, response := http.StatusOK, ticketResponse{}
	if err != nil {
		status = response.refuse(err)
	}
	writer.Header().Set("Cache-Control", "no-store")
	writeActionJSON(writer, status, response)
}

// ticketChange is the handler for one of ticketRoutes.
func (s *Server) ticketChange(name string) http.HandlerFunc {
	change := ticketRoutes[name]
	return personChange(s, func(body ticketRequest) bool { return body.valid(name) }, func(writer http.ResponseWriter, request *http.Request, body ticketRequest) error {
		var err error
		if body.Terminal != nil {
			body.terminal, body.in, err = s.pickedTerminal(request.Context(), *body.Terminal)
		}
		return withCommitAuthority(request, func() error {
			number := body.Number
			if err == nil {
				number, err = s.ticketsMade.run(body.Key, func() (int, error) {
					ticket, err := change(s, body)
					return ticket.Number, err
				})
			}
			if err == nil && name == "delete" || err != nil && name == newTicket {
				writeOutcome(writer, err)
				return nil
			}
			if err != nil {
				number = body.Number
			}
			s.writeTicket(writer, number, err)
			return nil
		})
	})
}

// projectRequest saves or deletes a project. Without an ID it is a new one.
type projectRequest struct {
	ID string `json:"id"`
	// Revision is the project as the person saw it when they opened it.
	Revision int    `json:"revision"`
	Name     string `json:"name"`
	// Spaces are the keys of every space linked to it.
	Spaces []string `json:"spaces"`
}

// projectRoutes are the person's changes to projects, each a POST under
// ticketsPath.
var projectRoutes = map[string]func(tickets.Person, projectRequest) error{
	"projects/save": func(person tickets.Person, r projectRequest) error {
		_, err := person.SaveProject(r.ID, r.Revision, r.Name, r.Spaces)
		return err
	},
	"projects/delete": func(person tickets.Person, r projectRequest) error {
		return person.DeleteProject(r.ID, r.Revision)
	},
}

// projectChange is the handler for one of projectRoutes. The projects as they
// are now arrive on the Home connection.
func (s *Server) projectChange(name string) http.HandlerFunc {
	change := projectRoutes[name]
	return personChange(s, func(body projectRequest) bool { return body.ID != "" || body.Name != "" }, func(writer http.ResponseWriter, request *http.Request, body projectRequest) error {
		return withCommitAuthority(request, func() error {
			writeOutcome(writer, change(s.tickets.Person(), body))
			return nil
		})
	})
}

// personChange reads a change the person made, if they are signed in, and
// applies it.
func personChange[Body any](s *Server, valid func(Body) bool, apply func(http.ResponseWriter, *http.Request, Body) error) http.HandlerFunc {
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
		var body Body
		decoder := json.NewDecoder(http.MaxBytesReader(writer, request.Body, maxTicketBody))
		decoder.DisallowUnknownFields()
		if !exactJSONContentType(request) || decoder.Decode(&body) != nil || decoder.Decode(new(any)) != io.EOF || !valid(body) {
			writeRefusal(writer, http.StatusBadRequest, "invalid_request", "")
			return
		}
		if err := apply(writer, request, body); err != nil {
			writeAccessError(writer, http.StatusUnauthorized, "Sign in again.")
		}
	}
}

// pickedTerminal is the exact terminal the person picked, if an agent is in it
// now, and the space it is in. Another terminal that took its place isn't it.
func (s *Server) pickedTerminal(ctx context.Context, picked pickedTerminal) (*shares.Source, *shares.Space, error) {
	ctx, cancel := context.WithTimeout(ctx, terminalCheckTime)
	defer cancel()
	source, space, err := s.agentTerminals(ctx, picked.Herdr, picked.PaneID)
	if err != nil || source.TerminalID != picked.TerminalID {
		return nil, nil, &tickets.Refusal{Reason: tickets.NotFound, Text: "that agent isn't there now; pick another one"}
	}
	return source, space, nil
}
