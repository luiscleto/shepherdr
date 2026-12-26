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
	"time"

	"github.com/luiscleto/shepherdr/internal/access"
	"github.com/luiscleto/shepherdr/internal/herdr"
	"github.com/luiscleto/shepherdr/internal/shares"
	"github.com/luiscleto/shepherdr/internal/tickets"
)

// A note or comment is at most 8 KiB, which JSON can write as up to six times
// as many bytes. An answer to send has the note again in its text, where each
// line also has a mark.
const (
	maxTicketBody     = 128 << 10
	terminalCheckTime = 5 * time.Second
)

// AgentTerminals checks a terminal the person picked from the live list, as
// shares.Herdrs.AgentTerminal does.
type AgentTerminals func(ctx context.Context, herdr, paneID string) (shares.LiveAgent, error)

// SetTickets serves the questions agents asked, kept in store. Only these
// routes reach store.Person.
func (s *Server) SetTickets(store *tickets.Store, terminals AgentTerminals) {
	s.tickets = store
	s.agentTerminals = terminals
	store.SetGone(s.ticketTerminalGone)
}

// ticketRoutes are the person's changes to a ticket, each a POST under
// ticketsPath.
var ticketRoutes = map[string]func(*Server, ticketRequest) (tickets.Ticket, error){
	"answer":  (*Server).answerTicket,
	newTicket: (*Server).createTicket,
	"assign":  (*Server).ticketAssign,
	"watchers/add": func(s *Server, r ticketRequest) (tickets.Ticket, error) {
		return s.tickets.Person().AddWatcher(r.Number, *r.terminal)
	},
	"watchers/remove": func(s *Server, r ticketRequest) (tickets.Ticket, error) {
		return s.tickets.Person().RemoveWatcher(r.Number, r.Watcher)
	},
	"move": func(s *Server, r ticketRequest) (tickets.Ticket, error) {
		return s.tickets.Person().Move(r.Number, r.Project)
	},
	"waits-on/add": func(s *Server, r ticketRequest) (tickets.Ticket, error) {
		return s.tickets.Person().WaitOn(r.Number, r.Ticket)
	},
	"waits-on/remove": func(s *Server, r ticketRequest) (tickets.Ticket, error) {
		return s.tickets.Person().StopWaiting(r.Number, r.Ticket)
	},
	"comment": func(s *Server, r ticketRequest) (tickets.Ticket, error) {
		return s.tickets.Person().Comment(r.Number, r.Text, r.Key)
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
	// Key is the page's own for a new ticket, an answer or a comment. Sent again
	// with it, because no reply came, the change is still made only once.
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
	// Ticket is the other ticket, that this one waits on.
	Ticket int `json:"ticket"`
	// Send is set when the person tapped to send too.
	Send *ticketSend `json:"send"`
	// SendOffered says whether the page offered Send when the person saved an
	// answer without it. A page from an older Shepherdr leaves it out.
	SendOffered *bool `json:"send_offered"`

	terminal *shares.Source
	in       *shares.Space
	// unsent is why the picked terminal of a new ticket to send is gone.
	unsent tickets.Unsent
	// now is what may be typed into the terminal that asked, by a fresh read.
	now     tickets.Form
	session *access.SessionIdentity
}

func (r ticketRequest) valid(name string) bool {
	picks := name == "watchers/add" || r.To == "terminal" && (name == "assign" || name == newTicket)
	sends := name == "answer" || name == newTicket && r.To == "terminal"
	links := strings.HasPrefix(name, "waits-on/")
	return (r.Ticket >= 1) == links && r.Ticket >= 0 && (r.Number >= 1) == (name != newTicket) && (r.Send == nil || sends) && (r.SendOffered == nil || name == "answer" && r.Send == nil) && r.Number >= 0 && (r.Terminal != nil) == picks &&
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
	// Wakes says a change that wakes watchers would wake this one now, and Waiting
	// that a wake is on its way to it.
	Wakes   bool `json:"wakes,omitempty"`
	Waiting bool `json:"waiting,omitempty"`
}

type ticketFile struct {
	ID   string      `json:"id"`
	Name string      `json:"name"`
	Size int64       `json:"size"`
	Kind shares.Kind `json:"kind"`
	Tag  string      `json:"tag"`
	// By is who linked it. Who shared it is in the list of shared files.
	By ticketWho `json:"by"`
	// Round counts the person's answers and comments before it was linked, so
	// the list and the ticket show the newest files first alike.
	Round int `json:"round,omitempty"`
}

type ticketAnswer struct {
	Kind   tickets.AnswerKind `json:"kind"`
	Option string             `json:"option,omitempty"`
	Note   string             `json:"note,omitempty"`
	At     int64              `json:"at"`
}

// ticketReview is who asked for the review of a task, and what to look at.
type ticketReview struct {
	By ticketWho `json:"by"`
	// WrittenBy is who wrote the latest request for this review. After the
	// person moved the ticket, By is another terminal.
	WrittenBy ticketWho `json:"written_by"`
	At        int64     `json:"at"`
	Text      string    `json:"text,omitempty"`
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
	// WrittenBy is who wrote its title and details: who made its first trail
	// line. After the person moved the ticket, AskedBy is another terminal.
	WrittenBy ticketWho `json:"written_by"`
	// AskedAt is when it last became For you, or a task was created.
	AskedAt int64 `json:"asked_at"`
	// ChangedAt is when someone last did anything to it. Shepherdr ending the
	// watch of a terminal that closed doesn't count.
	ChangedAt int64           `json:"changed_at"`
	Assignee  *ticketAssignee `json:"assignee,omitempty"`
	Watchers  []ticketWatcher `json:"watchers"`
	// Removed are the terminals the person removed from its watchers. Moving the
	// ticket to one of them lets it watch again.
	Removed []sharedFrom `json:"removed,omitempty"`
	// WakingStopped says it woke agents too often, so it wakes nobody until the
	// person answers or comments.
	WakingStopped bool     `json:"waking_stopped,omitempty"`
	Options       []string `json:"options,omitempty"`
	// Review is the review of a task its assignee asked for last.
	Review *ticketReview `json:"review,omitempty"`
	Answer *ticketAnswer `json:"answer,omitempty"`
	Files  []ticketFile  `json:"files"`
	// WaitsOn are the numbers of the tickets a task waits on that still exist.
	WaitsOn  []int `json:"waits_on"`
	Revision int   `json:"revision"`
	// Reply is what may be typed into the terminal that asked, while the question
	// or the review of a task waits for the person.
	Reply *ticketReply `json:"reply,omitempty"`
	// Delivery is how sending the answer, or the new task, is going.
	Delivery *ticketDelivery `json:"delivery,omitempty"`
	// Changes is how long the trail is, so a page showing an older one knows
	// to load it again.
	Changes int `json:"changes"`
}

type ticketEntry struct {
	At   int64        `json:"at"`
	Who  ticketWho    `json:"who"`
	What tickets.What `json:"what"`
	Whom *ticketWho   `json:"whom,omitempty"`
	// Was is the terminal that closed, whose roles the person moved to Whom.
	Was    *ticketWho    `json:"was,omitempty"`
	Text   string        `json:"text,omitempty"`
	Answer *ticketAnswer `json:"answer,omitempty"`
	// Ticket is the other ticket the entry is about.
	Ticket int `json:"ticket,omitempty"`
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
	// Gone are the handles of the terminals that hold a role in an unfinished
	// ticket and that Shepherdr knows closed for good, by its own read.
	Gone []string `json:"gone"`
	// ProjectsUnreadable says projects can't be shown or changed.
	ProjectsUnreadable bool `json:"projects_unreadable,omitempty"`
	// Waking is Wake watching agents, and Assigning is Let agents assign tickets to
	// each other.
	Waking    bool `json:"waking"`
	Assigning bool `json:"assigning"`
	// OldCore says Herdr Core is too old for Shepherdr to type into its terminals.
	OldCore bool `json:"old_core,omitempty"`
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
	links   tickets.Links
	waking  bool
	current map[string]*sharedTarget
}

func (v ticketViews) from(source shares.Source) sharedFrom {
	key := source.Key()
	target, checked := v.current[key]
	if !checked {
		if found, ok := v.server.ticketTarget(source); ok {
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
	return sharedFrom{Herdr: source.Herdr, Handle: tickets.Handle(source), Place: source.Place, Tab: source.Tab, Agent: source.Agent}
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
		AskedBy: v.who(ticket.AskedBy), WrittenBy: v.who(ticket.Trail[0].Who), Options: ticket.Options, Answer: answerView(ticket.Answer),
		Revision: ticket.Revision, Changes: len(ticket.Trail), WakingStopped: ticket.WakingStopped(),
		Watchers: make([]ticketWatcher, 0, len(ticket.Watchers)), Files: make([]ticketFile, 0, len(ticket.Files)),
		WaitsOn: v.links.WaitsOn(ticket),
	}
	if review := ticket.Review; review != nil {
		writer := review.By
		for _, entry := range slices.Backward(ticket.Trail) {
			if entry.What == tickets.ReviewAsked {
				writer = entry.Who
				break
			}
		}
		view.Review = &ticketReview{By: v.who(review.By), WrittenBy: v.who(writer), At: review.At.UnixMilli(), Text: review.Text}
	}
	if ticket.State == tickets.ForYou {
		view.Reply = v.server.shownReply(ticket.AnswersTo())
	}
	view.Delivery = v.delivery(ticket)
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
		view.Watchers = append(view.Watchers, ticketWatcher{From: v.from(watcher.Terminal), Why: watcher.Why, Since: watcher.Since.UnixMilli(),
			Wakes: v.waking && v.server.canWake(watcher.Terminal), Waiting: v.server.waitsToWake(ticket, watcher.Terminal)})
	}
	for _, source := range ticket.Removed {
		view.Removed = append(view.Removed, v.from(source))
	}
	rounds := ticket.Rounds()
	for index, file := range ticket.Files {
		linked := ticketFile{ID: file.ShareID, Name: file.Name, Size: file.Size, Kind: file.Kind, Tag: shares.Tag(file.Name), By: v.who(file.By), Round: rounds[index]}
		// Shared files names the process that shared a file, and tickets the
		// terminal. When the terminal that linked it shared it too, it has the
		// shared file's source, so the page can say so, from v0.10.1 on.
		if from := linked.By.From; from != nil && v.server.shares != nil {
			if record, kept := v.server.shares.Get(file.ShareID); kept && record.Source != nil && tickets.Handle(*record.Source) == from.Handle {
				from.Handle = record.Source.Handle()
			}
		}
		view.Files = append(view.Files, linked)
	}
	return view
}

func (s *Server) ticketViews() ticketViews {
	return ticketViews{server: s, groups: s.tickets.Groups(), links: s.tickets.Links(), waking: s.tickets.Waking(), current: map[string]*sharedTarget{}}
}

func (s *Server) ticketList() ticketsMessage {
	views := s.ticketViews()
	message := ticketsMessage{Type: "tickets", Epoch: s.epoch, Tickets: []ticketSummary{}, Projects: []ticketProject{}, Spaces: []ticketSpace{}, Latest: []ticketLatest{}, Gone: s.goneHolders(),
		ProjectsUnreadable: views.groups.Unreadable, Waking: views.waking, Assigning: s.tickets.Assigning(), OldCore: s.ticketTyper != nil && coreTooOld(s.coreProjector.Current())}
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
	// Records of earlier agents of a terminal that is there now give way to the
	// latest one.
	latestAt := map[ticketLatest]time.Time{}
	for _, latest := range views.groups.LatestProjects(list) {
		from := views.from(latest.Terminal)
		if from.Current == nil {
			continue
		}
		place := ticketLatest{Herdr: from.Herdr, PaneID: from.Current.PaneID, TerminalID: from.Current.TerminalID}
		if at, seen := latestAt[place]; seen && at.After(latest.At) {
			continue
		}
		latestAt[place] = latest.At
		message.Latest = slices.DeleteFunc(message.Latest, func(other ticketLatest) bool {
			return other.Herdr == place.Herdr && other.PaneID == place.PaneID && other.TerminalID == place.TerminalID
		})
		place.Project = latest.Project
		message.Latest = append(message.Latest, place)
	}
	return message
}

func (s *Server) ticketDetail(ticket tickets.Ticket) ticketDetail {
	views := s.ticketViews()
	view := ticketDetail{ticketSummary: views.summary(ticket), Body: ticket.Body, Full: ticket.Full(),
		Trail: make([]ticketEntry, 0, len(ticket.Trail))}
	for _, entry := range ticket.Trail {
		line := ticketEntry{At: entry.At.UnixMilli(), Who: recordedWho(entry.Who), What: entry.What, Text: entry.Text, Answer: answerView(entry.Answer), Ticket: entry.Ticket}
		if entry.Whom != nil {
			whom := recordedWho(*entry.Whom)
			line.Whom = &whom
		}
		if entry.Was != nil {
			was := recordedWho(*entry.Was)
			line.Was = &was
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
	answer := newBufferedResponse()
	s.writeTicket(answer, number, nil)
	if !requestAuthorityValid(request) {
		writeAccessError(writer, http.StatusUnauthorized, "Sign in again.")
		return
	}
	answer.Send(writer, lease)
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
		var ticket tickets.Ticket
		body.session = sessionOf(request)
		// One created already stays created when its agent has closed since.
		made := false
		if name == newTicket {
			ticket, made = s.tickets.Person().Created(body.Key)
			if made && body.Send != nil && !ticket.ToldToSend() {
				err = &tickets.Refusal{Reason: tickets.WrongState, Text: "this was already created as #" + strconv.Itoa(ticket.Number) + " without sending it, and nothing was sent now; find it in Tickets"}
			}
		}
		if !made && body.Terminal != nil {
			body.terminal, body.in, body.unsent, err = s.pickedTerminal(request.Context(), *body.Terminal)
			if body.Send == nil {
				body.unsent = ""
			} else if body.unsent != "" {
				// The task is created all the same, for nobody yet.
				err = nil
			}
		}
		// Save only types nothing and wakes nobody, so it needs no read of Herdr,
		// which can be slow.
		if name == "answer" && (body.Send != nil || body.SendOffered != nil && !*body.SendOffered) {
			body.now = s.nowTyped(request.Context(), body.Number)
		}
		return withCommitAuthority(request, func() error {
			if !made && err == nil {
				ticket, err = change(s, body)
			}
			if err == nil && name == "delete" || err != nil && name == newTicket {
				writeOutcome(writer, err)
				return nil
			}
			number := body.Number
			if name == newTicket {
				number = ticket.Number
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
// applies it. The answer is sent once apply has let go of the sign-ins' lock.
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
			defer endBodyWithSignIn(writer, request, lease)()
		}
		var body Body
		decoder := json.NewDecoder(http.MaxBytesReader(writer, request.Body, maxTicketBody))
		decoder.DisallowUnknownFields()
		if !exactJSONContentType(request) || decoder.Decode(&body) != nil || decoder.Decode(new(any)) != io.EOF || !valid(body) {
			writeRefusal(writer, http.StatusBadRequest, "invalid_request", "")
			return
		}
		answer := newBufferedResponse()
		if err := apply(answer, request, body); err != nil {
			writeAccessError(writer, http.StatusUnauthorized, "Sign in again.")
			return
		}
		answer.Send(writer, lease)
	}
}

// nowTyped is what may be typed into the terminal that asked, by a fresh read.
func (s *Server) nowTyped(ctx context.Context, number int) tickets.Form {
	ticket, err := s.tickets.Get(number)
	if err != nil {
		return tickets.Nothing
	}
	ctx, cancel := context.WithTimeout(ctx, terminalCheckTime)
	defer cancel()
	reply, _ := s.freshReply(ctx, ticket.AnswersTo())
	return reply.Form
}

// pickedTerminal is the exact terminal the person picked, if an agent is in it
// now, and the space it is in. Another terminal that took its place isn't it. gone
// says why it can't be picked.
func (s *Server) pickedTerminal(ctx context.Context, picked pickedTerminal) (source *shares.Source, space *shares.Space, gone tickets.Unsent, err error) {
	ctx, cancel := context.WithTimeout(ctx, terminalCheckTime)
	defer cancel()
	live, err := s.agentTerminals(ctx, picked.Herdr, picked.PaneID)
	if err == nil && live.Source.TerminalID == picked.TerminalID {
		return &live.Source, live.Space, "", nil
	}
	gone = tickets.UnsentClosed
	if err != nil {
		gone = goneReason(err)
	}
	return nil, nil, gone, &tickets.Refusal{Reason: tickets.NotFound, Text: "that agent isn't there now; pick another one"}
}

// ticketTarget is where a ticket's terminal is in Home now, while it is there.
// One that reconnects (tickets.Reconnects) is there while its Herdr Core has
// it, also while its agent is down or another kind is there; any other only
// while its process is the one recorded, as on Shared files.
func (s *Server) ticketTarget(source shares.Source) (sharedTarget, bool) {
	if !tickets.Reconnects(source) {
		return s.sharedCurrentTarget(source)
	}
	return s.paneTarget(source)
}

// ticketTerminalGone reports a terminal that closed for good, which ends its
// watches. One that reconnects is gone once a live Home of its own Herdr Core
// doesn't have it: Core never brings back a terminal that ended or was removed,
// and lists the others again as soon as it answers after a restart. A Core that
// can't be reached, or another Core, says nothing about it. Any other is gone
// once its process ended, as before.
func (s *Server) ticketTerminalGone(source shares.Source) bool {
	if !tickets.Reconnects(source) {
		return shares.Closed(source)
	}
	return s.removedFromCore(source)
}

// removedFromCore reports a Herdr Core terminal that a live Home of its own Core
// doesn't have.
func (s *Server) removedFromCore(source shares.Source) bool {
	if s.coreProjector == nil {
		return false
	}
	state := s.coreProjector.Current()
	coreID := state.Snapshot.CoreID
	if !live(state) || coreID == "" || !strings.HasPrefix(source.TerminalID, coreID+":") {
		return false
	}
	return !slices.ContainsFunc(state.Snapshot.Panes, func(pane herdr.PaneInfo) bool { return pane.TerminalID == source.TerminalID })
}
