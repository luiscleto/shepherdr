package tickets

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/luiscleto/shepherdr/internal/shares"
)

// Request is one shepherdr ticket command on the share socket.
type Request struct {
	Op       string   `json:"op"`
	Number   int      `json:"number,omitempty"`
	Numbers  []int    `json:"numbers,omitempty"`
	Question Question `json:"question,omitzero"`
	Text     string   `json:"text,omitempty"`
	To       string   `json:"to,omitempty"`
	// Project is the name of a project to list, or of a new one.
	Project  string `json:"project,omitempty"`
	Watching bool   `json:"watching,omitempty"`
	// Space lists only the tickets or the agents of the caller's own space.
	Space  bool `json:"space,omitempty"`
	Change bool `json:"change,omitempty"`
	// Filter is which tickets to list.
	Filter Filter `json:"filter,omitzero"`
	// Remove takes away links to Numbers, the tickets a task waits on.
	Remove bool `json:"remove,omitempty"`
	// Files are IDs or addresses of shared files to link.
	Files []string `json:"files,omitempty"`
}

// Response answers a Request. Ticket, Tickets or Error is also what --json
// prints.
type Response struct {
	// Here marks an answer from a Shepherdr that has tickets.
	Here bool `json:"tickets"`
	// Outside says the caller is Outside Herdr.
	Outside bool   `json:"outside,omitempty"`
	Error   string `json:"error,omitempty"`
	// Names is the terminal Error names, so that the text can have its short name.
	Names   *WhoView     `json:"names,omitempty"`
	Ticket  *TicketView  `json:"ticket,omitempty"`
	List    []TicketView `json:"list,omitempty"`
	Changes []EntryView  `json:"changes,omitempty"`
	// Waking says the notice may be typed into the caller's terminal.
	Waking bool `json:"waking,omitempty"`
	// Projects are all of them, or the one just created.
	Projects []ProjectView `json:"projects,omitempty"`
	// Hidden is how many tickets List leaves out because they are over.
	Hidden int         `json:"hidden,omitempty"`
	Agents []AgentView `json:"agents,omitempty"`
}

// ProjectView is a project as agents see it.
type ProjectView struct {
	Name string `json:"name"`
	// Here says it includes the caller's space.
	Here bool    `json:"this_space"`
	By   WhoView `json:"created_by"`
}

// Service answers the ticket half of the share socket.
type Service struct {
	Store *Store
	// File is the shared file with this ID, if it is kept.
	File func(shareID string) (shares.Record, bool)
	// Terminal reads the terminal with this ID fresh, as
	// shares.Herdrs.AgentByID does.
	Terminal func(ctx context.Context, id string) (shares.LiveAgent, error)
	// Terminals are the terminals with an agent now, without their processes. It
	// reports false when no Herdr can be reached.
	Terminals func() ([]shares.LiveAgent, bool)
}

func (svc Service) CanLink(number int) error {
	ticket, err := svc.Store.Get(number)
	if err != nil {
		return err
	}
	return Agent{}.canLink(&ticket)
}

func (svc Service) Link(number int, source *shares.Source, record shares.Record) error {
	_, err := svc.Store.Agent(source).LinkFile(number, record)
	return err
}

// Answer runs one request as the agent it came from. Nothing here can answer
// a question or act for another terminal.
func (svc Service) Answer(ctx context.Context, source *shares.Source, space *shares.Space, raw json.RawMessage) any {
	response := Response{Here: true, Outside: source == nil}
	var request Request
	if err := json.Unmarshal(raw, &request); err != nil {
		response.Error = "Shepherdr couldn't read the request"
		return response
	}
	agent := svc.Store.Agent(source).In(space)
	one := func(ticket Ticket, err error) (Ticket, bool) {
		if err != nil {
			response.Error = err.Error()
			if refusal, ok := errors.AsType[*Refusal](err); ok && refusal.names != nil {
				named := refusal.names.view(agent.who)
				response.Names = &named
			}
			return Ticket{}, false
		}
		links := svc.Store.Links()
		view := svc.view(ticket, agent.who, svc.Store.Groups(), links)
		view.Body, view.Trail = ticket.Body, trailView(ticket, agent.who)
		view.WaitsOn, view.Unblocks = links.views(ticket, true)
		response.Ticket = &view
		return ticket, true
	}
	list := func(tickets []Ticket, full bool) {
		response.List = make([]TicketView, 0, len(tickets))
		groups, links := svc.Store.Groups(), svc.Store.Links()
		for _, ticket := range tickets {
			view := svc.view(ticket, agent.who, groups, links)
			if full {
				view.Body, view.Trail = ticket.Body, trailView(ticket, agent.who)
				view.WaitsOn, view.Unblocks = links.views(ticket, true)
			}
			response.List = append(response.List, view)
		}
	}
	switch request.Op {
	case "ask":
		if request.Number == 0 {
			one(agent.Ask(request.Question))
		} else {
			one(agent.AskAgain(request.Number, request.Question))
		}
	case "new":
		one(svc.newTask(ctx, agent, request))
	case "drop":
		one(agent.Drop(request.Number))
	case "comment":
		one(agent.Comment(request.Number, request.Text))
	case "watch":
		if _, ok := one(agent.Watch(request.Number)); ok {
			response.Waking = source.Herdr == "core" && source.Agent != "" && svc.Store.Waking()
		}
	case "unwatch":
		one(agent.Unwatch(request.Number))
	case "assign":
		switch request.To {
		case "me":
			one(agent.Take(request.Number))
		case "you":
			one(agent.GiveToPerson(request.Number))
		case "none":
			one(agent.GiveUp(request.Number))
		default:
			one(svc.assign(ctx, agent, request.Number, request.To))
		}
	case "agents":
		agents, err := svc.agents(agent, request.Space)
		if err != nil {
			response.Error = err.Error()
			return response
		}
		response.Agents = agents
	case "waits-on":
		if request.Remove {
			one(agent.StopWaiting(request.Number, request.Numbers))
		} else {
			one(agent.WaitOn(request.Number, request.Numbers))
		}
	case "link":
		one(svc.linkFiles(agent, request.Number, request.Files))
	case "start":
		one(agent.Start(request.Number))
	case "finish":
		one(agent.Finish(request.Number))
	case "pause":
		one(agent.Pause(request.Number))
	case "edit":
		one(agent.Edit(request.Number, request.Question))
	case "show":
		numbers, err := distinct(request.Numbers)
		if err != nil {
			response.Error = err.Error()
			return response
		}
		var tickets []Ticket
		for _, number := range numbers {
			ticket, err := svc.Store.Get(number)
			if err != nil {
				response.Error = err.Error()
				return response
			}
			tickets = append(tickets, ticket)
		}
		list(tickets, true)
	case "list":
		tickets, hidden, err := agent.List(request)
		if err != nil {
			response.Error = err.Error()
			return response
		}
		list(tickets, false)
		response.Hidden = hidden
	case "projects":
		projects, here, err := agent.Projects()
		if err != nil {
			response.Error = err.Error()
			return response
		}
		for _, project := range projects {
			response.Projects = append(response.Projects, ProjectView{Name: project.Name, Here: here[project.ID], By: project.By.view(agent.who)})
		}
	case "new-project":
		project, err := agent.NewProject(request.Project)
		if err != nil {
			response.Error = err.Error()
			return response
		}
		response.Projects = []ProjectView{{Name: project.Name, Here: true, By: project.By.view(agent.who)}}
	case "wait":
		if ticket, err := svc.Store.Get(request.Number); err == nil && ticket.Kind == Task && ticket.Review == nil && !request.Change {
			response.Error = "#" + itoa(request.Number) + " is a task and nobody waits for a review of it, so it has no answer to wait for; use shepherdr ticket wait " + itoa(request.Number) + " --change"
			return response
		}
		ticket, seen, err := svc.Store.Wait(ctx, request.Number, request.Change)
		if errors.Is(err, context.Canceled) {
			return nil
		}
		if _, ok := one(ticket, err); ok && request.Change {
			response.Changes = response.Ticket.Trail[seen:]
		}
	default:
		response.Error = "this Shepherdr doesn't have that ticket command"
	}
	return response
}

// WhoView is who did something, as agents see it.
type WhoView struct {
	Kind WhoKind `json:"kind"`
	Name string  `json:"name"`
	// ID tells terminals apart when their names are the same.
	ID    string `json:"id,omitempty"`
	Place string `json:"place,omitempty"`
	Tab   string `json:"tab,omitempty"`
	Agent string `json:"agent,omitempty"`
	// Me is the terminal that ran the command.
	Me bool `json:"me,omitempty"`
}

type AssigneeView struct {
	WhoView
	By WhoView   `json:"by"`
	At time.Time `json:"at"`
}

type WatcherView struct {
	WhoView
	Why   Why       `json:"why"`
	Since time.Time `json:"since"`
}

// AskingView is the review of a task, as agents see it.
type AskingView struct {
	By   WhoView   `json:"by"`
	At   time.Time `json:"at"`
	Text string    `json:"text,omitempty"`
}

type FileView struct {
	Name string      `json:"name"`
	Size int64       `json:"size"`
	Kind shares.Kind `json:"kind"`
	// By is who linked it.
	By WhoView `json:"by"`
	// SharedBy is who first shared it. It isn't known once the file is deleted.
	SharedBy *WhoView `json:"shared_by,omitempty"`
	// ID is what link takes, to link the file to another ticket.
	ID string `json:"id"`
	// Deleted says the person deleted it from Shared files.
	Deleted bool `json:"deleted,omitempty"`
}

type EntryView struct {
	At   time.Time `json:"at"`
	Who  WhoView   `json:"who"`
	What What      `json:"what"`
	From State     `json:"from,omitempty"`
	To   State     `json:"to,omitempty"`
	Whom *WhoView  `json:"whom,omitempty"`
	// Was is the terminal that closed, whose roles the person moved to Whom.
	Was    *WhoView `json:"was,omitempty"`
	Text   string   `json:"text,omitempty"`
	Answer *Answer  `json:"answer,omitempty"`
	// Ticket is the other ticket the entry is about.
	Ticket int `json:"ticket,omitempty"`
}

// TicketView is a ticket as agents see it. The IDs of its shared files let them
// link a file to another ticket, not read it.
type TicketView struct {
	Number int `json:"number"`
	// Projects are the names of the projects it is in.
	Projects []string `json:"projects"`
	// Space is its space's name, or empty for none.
	Space    string        `json:"space,omitempty"`
	Kind     Kind          `json:"kind"`
	Title    string        `json:"title"`
	Body     string        `json:"body,omitempty"`
	State    State         `json:"state"`
	AskedBy  WhoView       `json:"asked_by"`
	AskedAt  time.Time     `json:"asked_at"`
	Assignee *AssigneeView `json:"assignee,omitempty"`
	Watchers []WatcherView `json:"watchers"`
	Options  []string      `json:"options,omitempty"`
	// Review is the review of a task its assignee asked for last.
	Review *AskingView `json:"review,omitempty"`
	Answer *Answer     `json:"answer,omitempty"`
	Files  []FileView  `json:"files"`
	// WaitsOn are the tickets a task waits on, and Unblocks the tasks that wait on
	// this one.
	WaitsOn  []LinkView `json:"waits_on"`
	Unblocks []LinkView `json:"unblocks"`
	// Ready is Open and waiting on nothing unfinished.
	Ready    bool        `json:"ready"`
	Revision int         `json:"revision"`
	Changed  time.Time   `json:"changed_at"`
	Trail    []EntryView `json:"trail,omitempty"`
}

func (w Who) view(caller Who) WhoView {
	view := WhoView{Kind: w.Kind, Name: w.Name()}
	if w.Terminal != nil {
		view.ID, view.Me = Handle(*w.Terminal), w.is(caller)
		view.Place, view.Tab, view.Agent = plainLine(w.Terminal.Place), plainLine(w.Terminal.Tab), plainLine(w.Terminal.Agent)
	}
	return view
}

// view is t without its body and trail, as a list has it.
func (svc Service) view(t Ticket, caller Who, groups Groups, links Links) TicketView {
	who := func(w Who) WhoView { return w.view(caller) }
	view := TicketView{
		Number: t.Number, Projects: []string{}, Space: groups.SpaceName(t), Kind: t.Kind, Title: t.Title, State: t.State,
		AskedBy: who(t.AskedBy), AskedAt: t.Trail[0].At, Options: t.Options, Answer: t.Answer,
		Revision: t.Revision, Changed: t.changed(),
		Watchers: []WatcherView{}, Files: []FileView{}, Ready: links.Ready(t),
	}
	if t.Review != nil {
		view.Review = &AskingView{By: who(t.Review.By), At: t.Review.At, Text: t.Review.Text}
	}
	view.WaitsOn, view.Unblocks = links.views(t, false)
	for _, project := range groups.Of(t) {
		view.Projects = append(view.Projects, project.Name)
	}
	if t.Assignee != nil {
		view.Assignee = &AssigneeView{WhoView: who(t.Assignee.Who), By: who(t.Assignee.By), At: t.Assignee.At}
	}
	for _, watcher := range t.Watchers {
		view.Watchers = append(view.Watchers, WatcherView{WhoView: who(terminalWho(watcher.Terminal)), Why: watcher.Why, Since: watcher.Since})
	}
	for _, file := range t.Files {
		record, kept := svc.File(file.ShareID)
		linked := FileView{ID: file.ShareID, Name: plainLine(file.Name), Size: file.Size, Kind: file.Kind, By: who(file.By), Deleted: !kept}
		if kept {
			shared := sourceWho(record.Source).view(caller)
			linked.SharedBy = &shared
		}
		view.Files = append(view.Files, linked)
	}
	return view
}

func trailView(t Ticket, caller Who) []EntryView {
	trail := make([]EntryView, 0, len(t.Trail))
	for _, entry := range t.Trail {
		line := EntryView{At: entry.At, Who: entry.Who.view(caller), What: entry.What, From: entry.From, To: entry.To, Text: entry.Text, Answer: entry.Answer, Ticket: entry.Ticket}
		if entry.What == FileLinked {
			line.Text = plainLine(entry.Text)
		}
		if entry.Whom != nil {
			whom := entry.Whom.view(caller)
			line.Whom = &whom
		}
		if entry.Was != nil {
			was := entry.Was.view(caller)
			line.Was = &was
		}
		trail = append(trail, line)
	}
	return trail
}
