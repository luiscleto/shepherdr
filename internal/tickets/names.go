package tickets

import (
	"strings"
	"unicode"
)

// names writes who did something in the text agents read: this terminal for the
// one that ran the command, and another terminal by its plain name. It holds
// the plain names that more than one other terminal in the same output has;
// those also get their agent.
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
	case who.Kind != Terminal || who.passes():
		return who.Name
	}
	short := who.short()
	if n[short] && who.Agent != "" {
		return short + " (" + who.Agent + ")"
	}
	return short
}

// again is who in a sentence that already names other.
func (n names) again(who, other WhoView) string {
	if who.ID == "" || who.ID != other.ID {
		return n.of(who)
	}
	return "itself"
}

func (w WhoView) short() string {
	if w.Tab == "" {
		return w.Place
	}
	return w.Place + " / " + w.Tab
}

// passes reports a terminal whose plain name could pass for something
// Shepherdr says, such as the person approving. An agent can choose its space,
// folder and tab names, so such a name keeps its quotes.
func (w WhoView) passes() bool {
	name := w.short() + " " + w.Agent
	if w.Place == "" || strings.ContainsAny(name, ";[]|") || quoted(name) != `"`+name+`"` {
		return true
	}
	words := func(text string) []string {
		return strings.FieldsFunc(skeleton(text), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsNumber(r) })
	}
	said := " " + strings.Join(words(name), " ") + " "
	for _, own := range []string{"this terminal", "itself", "you", "person", "nobody", "outside"} {
		if strings.Contains(said, " "+skeleton(own)+" ") {
			return true
		}
	}
	// A space called shepherdr is ordinary, as long as a tab follows it.
	place := words(w.Place)
	return len(place) > 0 && place[0] == skeleton("Shepherdr") && (len(place) > 1 || w.Tab == "")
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
	}
	for _, entry := range t.Trail {
		list = append(list, entry.Who)
		if entry.Whom != nil {
			list = append(list, *entry.Whom)
		}
	}
	return list
}
