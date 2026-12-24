package tickets

import "github.com/luiscleto/shepherdr/internal/herdr"

// names writes who did something in the text agents read: this terminal for the
// one that ran the command, and another terminal by its name in quotes. It holds
// the names that more than one other terminal in the same output has; those
// also get their agent.
type names map[string]bool

func namesOf(everyone []WhoView) names {
	shared, first := names{}, map[string]string{}
	for _, who := range everyone {
		if who.Kind != Terminal || who.Me {
			continue
		}
		short := who.short()
		if id, seen := first[short]; seen && id != who.ID {
			shared[short] = true
		} else {
			first[short] = who.ID
		}
	}
	return shared
}

func (n names) of(who WhoView) string {
	switch {
	case who.Me:
		return "this terminal"
	case who.Kind != Terminal:
		return who.Name
	}
	short := who.short()
	if !n[short] || who.Agent == "" {
		return short
	}
	return short + " (" + agentName(who.Agent) + ")"
}

// agentName is an agent's name. A terminal can report any agent, so only one
// Shepherdr knows has no quotes.
func agentName(agent string) string {
	if herdr.KnownAgent(agent) {
		return agent
	}
	return escaped(agent)
}

// again is who in a sentence that already names other.
func (n names) again(who, other WhoView) string {
	if who.ID == "" || who.ID != other.ID {
		return n.of(who)
	}
	return "itself"
}

// short is the terminal's name, always in quotes: an agent can choose its space,
// folder and tab names, and Shepherdr's own words, such as the person, are never
// in quotes.
func (w WhoView) short() string { return escaped(w.place()) }

// place is the terminal's place and tab, without quotes.
func (w WhoView) place() string {
	if w.Tab == "" {
		return w.Place
	}
	return w.Place + " / " + w.Tab
}

// everyone is who the ticket's text names.
func (t TicketView) everyone() []WhoView {
	list := []WhoView{t.AskedBy}
	if t.Assignee != nil {
		list = append(list, t.Assignee.WhoView, t.Assignee.By)
	}
	for _, watcher := range t.Watchers {
		list = append(list, watcher.WhoView)
	}
	for _, file := range t.Files {
		list = append(list, file.By)
		if file.SharedBy != nil {
			list = append(list, *file.SharedBy)
		}
	}
	for _, entry := range t.Trail {
		list = append(list, entry.Who)
		if entry.Whom != nil {
			list = append(list, *entry.Whom)
		}
		if entry.Was != nil {
			list = append(list, *entry.Was)
		}
	}
	return list
}
