package server

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/luiscleto/shepherdr/internal/tickets"
)

// script goes through the rules on purpose, those that random steps seldom reach
// most of all: the limits, the old pages, what a stop leaves, and older files.
func script(t *testing.T) {
	h := newHistory(t, "scripted", "scripted")
	codex, claude, lantern, tui := "t1", "t2", "t3", "p1"
	at := func(pane string) *madeTerminal {
		if pane == "" {
			return nil
		}
		return h.made.find(pane)
	}
	say := func(pane string, request tickets.Request) string { return h.request(at(pane), request) }
	ask := func(pane, title string, options ...string) string {
		return say(pane, tickets.Request{Op: "ask", Question: tickets.Question{Title: text(title), Options: options, Review: len(options) == 0}})
	}
	op := func(pane, name string, number int) string {
		return say(pane, tickets.Request{Op: name, Number: number})
	}
	task := func(pane, title, to string, waits ...int) string {
		return say(pane, tickets.Request{Op: "new", To: to, Numbers: waits, Question: tickets.Question{Title: text(title), Body: text("Details of " + title)}})
	}
	terminal := func(pane string) map[string]any {
		found := h.made.find(pane)
		return map[string]any{"herdr": found.Herdr, "pane_id": found.Pane, "terminal_id": found.ID}
	}
	status := func(pane, status string) {
		h.made.find(pane).Status = status
		h.see(false)
	}
	send := func(number int, answer tickets.Answer) map[string]any {
		ticket, _ := h.store.Get(number)
		body := map[string]any{"number": number, "revision": ticket.Revision, "key": h.key(), "answer": answer.Kind, "option": answer.Option, "text": answer.Note}
		line := tickets.AnswerText(number, answer)
		if h.server.shownReply(ticket.AnswersTo()).Form == tickets.Notice {
			line = tickets.AnsweredLine(number)
		}
		body["send"] = map[string]any{"source": tickets.Handle(*ticket.AnswersTo().Terminal), "text": line}
		return body
	}
	save := func(number int, offered any, answer tickets.Answer) map[string]any {
		ticket, _ := h.store.Get(number)
		body := map[string]any{"number": number, "revision": ticket.Revision, "key": h.key(), "answer": answer.Kind, "option": answer.Option, "text": answer.Note}
		if offered != nil {
			body["send_offered"] = offered
		}
		return body
	}
	wakes := func(result string) {
		h.later(11 * time.Second)
		h.do(benchStep{Do: "wakes"})
		h.do(benchStep{Do: "typed", Name: result})
	}
	part := func(name string) { h.table.Row("part", name) }

	part("an empty folder, and a question")
	h.open()
	h.do(benchStep{Do: "look"})
	op(codex, "list", 0)
	say(codex, tickets.Request{Op: "ask", Question: tickets.Question{Title: text("Which colour?"), Body: text("For the harbour lights.\n\n- red\n- green"), Options: []string{"A. Red", "B. Green"}}})
	h.do(benchStep{Do: "look"})
	ask("", "From outside?")
	ask(tui, "From a TUI?", "one", "two")
	op(codex, "wait", 1)
	op("", "wait", 1)
	say(claude, tickets.Request{Op: "wait", Number: 1, Change: true})
	h.later(time.Second)
	op(claude, "watch", 1)
	say(claude, tickets.Request{Op: "comment", Number: 1, Text: "Green is nicer."})
	op(claude, "drop", 1)
	say(codex, tickets.Request{Op: "ask", Number: 1, Question: tickets.Question{Title: text("Which colour, red or green?")}})
	say(codex, tickets.Request{Op: "ask", Number: 1, Question: tickets.Question{Title: text("Which colour, red or green?")}})
	say(codex, tickets.Request{Op: "show", Numbers: []int{1, 2, 1, 3}})
	h.do(benchStep{Do: "show", Number: 1})
	h.do(benchStep{Do: "list"})

	part("answers: old pages, Save only, Send, and the same key again")
	stale := save(1, true, tickets.Answer{Kind: tickets.Choice, Option: "A. Red"})
	stale["revision"] = 1
	h.page("answer", stale)
	h.page("answer", save(1, true, tickets.Answer{Kind: tickets.Approved}))
	first := send(1, tickets.Answer{Kind: tickets.Choice, Option: "B. Green", Note: "As \"agreed\".\nToday."})
	h.page("answer", first)
	h.do(benchStep{Do: "typed", Name: "typed idle"})
	h.page("answer", first)
	h.page("answer", save(1, nil, tickets.Answer{Kind: tickets.Choice, Option: "A. Red"}))
	h.page("answer", save(2, nil, tickets.Answer{Kind: tickets.Changes}))
	h.page("answer", save(2, nil, tickets.Answer{Kind: tickets.Changes, Note: "Say more."}))
	h.page("answer", save(3, true, tickets.Answer{Kind: tickets.Choice, Option: "two"}))
	h.page("answer", save(3, false, tickets.Answer{Kind: tickets.Choice, Option: "two"}))
	ask(codex, "Ready?")
	h.page("answer", save(4, false, tickets.Answer{Kind: tickets.Approved}))
	h.page("answer", save(4, true, tickets.Answer{Kind: tickets.Changes, Note: "Not yet."}))
	say(codex, tickets.Request{Op: "ask", Number: 4, Question: tickets.Question{Body: text("Now it is."), Review: true}})
	status(codex, "done")
	h.page("answer", send(4, tickets.Answer{Kind: tickets.Approved}))
	h.do(benchStep{Do: "typed", Name: "typed done"})
	op(codex, "ask", 4)
	for index, way := range []string{"typed working", "typed ", "typed blocked", "blocked", "not_found", "status_mismatch", "strange", "unsupported", "old", "unreachable"} {
		status(codex, "idle")
		ask(codex, fmt.Sprintf("Way %d?", index), "yes", "no")
		number := 5 + index
		h.page("answer", send(number, tickets.Answer{Kind: tickets.Choice, Option: "yes"}))
		h.do(benchStep{Do: "typed", Name: way})
	}
	ask(codex, "Held back?", "yes", "no")
	h.page("answer", send(15, tickets.Answer{Kind: tickets.Choice, Option: "no"}))
	h.later(16 * time.Second)
	h.do(benchStep{Do: "show", Number: 15})
	ask(codex, "Deleted meanwhile?", "yes", "no")
	h.page("answer", send(16, tickets.Answer{Kind: tickets.Choice, Option: "no"}))
	h.page("delete", map[string]any{"number": 16})
	h.do(benchStep{Do: "show", Number: 16})
	for _, blocked := range []string{"blocked", "error", "unknown"} {
		status(codex, blocked)
		ask(codex, "While "+blocked+"?", "yes", "no")
		number := h.last()
		h.page("answer", send(number, tickets.Answer{Kind: tickets.Choice, Option: "yes"}))
	}
	status(codex, "idle")

	part("tasks, assigning and reviews")
	first20 := h.last() + 1
	task(codex, "Paint", "me")
	task(codex, "Check the paint", claude)
	task(codex, "Look", "you")
	task(codex, "Anyone", "")
	task(codex, "By name", "harbor / art")
	task(codex, "For a shell", "t8")
	task(codex, "For none", "none")
	task("", "Outside", "")
	task("", "Outside for me", "me")
	task("", "Outside for another", claude)
	n := first20
	op(claude, "start", n)
	op(codex, "pause", n)
	op(codex, "finish", n)
	op(codex, "start", n)
	op(codex, "start", n)
	op(claude, "start", n+1)
	op(claude, "pause", n+1)
	op(claude, "pause", n+1)
	op(codex, "drop", n+1)
	say(codex, tickets.Request{Op: "assign", Number: n + 1, To: "me"})
	say(codex, tickets.Request{Op: "assign", Number: n + 1, To: "none"})
	say(codex, tickets.Request{Op: "edit", Number: n + 1, Question: tickets.Question{Title: text("Check the paint twice"), Body: text("")}})
	say(claude, tickets.Request{Op: "edit", Number: n + 1, Question: tickets.Question{Title: text("Mine")}})
	op(claude, "start", n+1)
	say(claude, tickets.Request{Op: "ask", Number: n + 1, Question: tickets.Question{Review: true, Body: text("Look at the bow.")}})
	say(claude, tickets.Request{Op: "ask", Number: n + 1, Question: tickets.Question{Review: true, Body: text("Again.")}})
	op(claude, "wait", n+1)
	op(claude, "start", n+1)
	say(claude, tickets.Request{Op: "ask", Number: n + 1, Question: tickets.Question{Review: true, Body: text("Look at the stern.")}})
	op(claude, "finish", n+1)
	op(claude, "pause", n+1)
	status(claude, "idle")
	h.page("answer", send(n+1, tickets.Answer{Kind: tickets.Changes, Note: "Redo it."}))
	h.do(benchStep{Do: "typed", Name: "typed idle"})
	say(claude, tickets.Request{Op: "ask", Number: n + 1, Question: tickets.Question{Review: true}})
	h.page("answer", save(n+1, nil, tickets.Answer{Kind: tickets.Approved, Note: "Good."}))
	op(claude, "wait", n+1)
	op(claude, "wait", n+3)
	say(lantern, tickets.Request{Op: "assign", Number: n + 3, To: "me"})
	say(lantern, tickets.Request{Op: "assign", Number: n + 3, To: claude})
	say(lantern, tickets.Request{Op: "assign", Number: n + 3, To: "me"})
	say(lantern, tickets.Request{Op: "assign", Number: n + 2, To: "me"})
	say(claude, tickets.Request{Op: "assign", Number: n + 3, To: "you"})
	say(lantern, tickets.Request{Op: "assign", Number: n + 3, To: "nowhere"})
	h.page("assign", map[string]any{"number": n + 3, "to": "terminal", "terminal": terminal(claude)})
	say(claude, tickets.Request{Op: "assign", Number: n + 3, To: lantern})
	h.page("assign", map[string]any{"number": n + 3, "to": "nobody"})
	h.page("assign", map[string]any{"number": n + 3, "to": "nobody"})
	h.page("assign", map[string]any{"number": n + 3, "to": ""})
	h.page("assign", map[string]any{"number": n + 3, "to": "person"})
	for _, name := range []string{"agents", "list", "projects"} {
		op(codex, name, 0)
	}
	for _, filter := range []tickets.Filter{{Ready: true}, {States: []string{"started", "for-you"}}, {States: []string{"for_you"}}, {Assignee: "me"}, {Assignee: "you"}, {Assignee: "none"}, {Assignee: claude}, {Assignee: "a b"}, {Kind: "task"}, {Kind: "odd"}, {All: true}} {
		say(claude, tickets.Request{Op: "list", Filter: filter})
	}
	say("", tickets.Request{Op: "list", Filter: tickets.Filter{Assignee: "me"}})
	say("", tickets.Request{Op: "list", Watching: true})
	say("", tickets.Request{Op: "list", Space: true})
	say(claude, tickets.Request{Op: "list", Watching: true})
	h.later(25 * time.Hour)
	say(claude, tickets.Request{Op: "list", Watching: true})
	say("t5", tickets.Request{Op: "list", Space: true})
	say("t5", tickets.Request{Op: "agents", Space: true})
	say(codex, tickets.Request{Op: "agents", Space: true})
	say("", tickets.Request{Op: "agents", Space: true})

	part("new tasks from the page")
	made := map[string]any{"to": "terminal", "terminal": terminal(codex), "title": "From the person", "text": "With \"details\".", "key": h.key(), "send": map[string]any{"text": tickets.AssignedPreview}}
	h.page("new", made)
	h.do(benchStep{Do: "typed", Name: "typed idle"})
	h.page("new", made)
	delete(made, "send")
	h.page("new", made)
	made["key"] = h.key()
	h.page("new", made)
	made["send"] = map[string]any{"text": tickets.AssignedPreview}
	h.page("new", made)
	made["key"], made["send"] = h.key(), map[string]any{"text": "odd"}
	h.page("new", made)
	made["send"], made["terminal"] = map[string]any{"text": tickets.AssignedPreview}, map[string]any{"herdr": "core", "pane_id": "t99", "terminal_id": "core:t99"}
	h.page("new", made)
	h.page("new", map[string]any{"to": "terminal", "terminal": terminal("t8"), "title": "To a shell", "key": h.key()})
	h.page("new", map[string]any{"to": "nobody", "title": "", "key": h.key()})
	h.page("new", map[string]any{"to": "nobody", "title": "In a space", "space": "0000000000000000"})
	h.page("new", map[string]any{"to": "person", "title": "In a project", "project": "0000000000000000"})
	last := h.last() + 1
	h.page("edit", map[string]any{"number": last, "title": "Edited"})
	h.page("edit", map[string]any{"number": last, "title": "Edited", "text": ""})
	h.page("edit", map[string]any{"number": n, "title": "Not mine"})
	h.page("edit", map[string]any{"number": last})
	for _, body := range []string{``, `null`, `[]`, `{}`, `{"number":1}`, `{"number":1,"odd":1}`, `{"number":0}`, `{"number":1} x`, `{"number":1}{}`, `{"number":1.5}`, `{"number":"1"}`, `{"number":1,"key":"x"}`, `{"NUMBER":1,"key":"0123456789ABCDEF0123456789abcdef"}`,
		`{"number":1,"ticket":2}`, `{"number":1,"send":{}}`, `{"number":1,"send_offered":true}`, `{"number":-1}`, `{"number":1,"terminal":null}`, `{"number":1,"to":"terminal"}`, `{"on":null}`, `{"on":1}`, `{"id":"","name":""}`, "{\"name\":\"\xff\"}", `{"number":1,"text":"` + strings.Repeat("x", 128<<10) + `"}`} {
		for _, name := range []string{"finish", "answer", "projects/save", "waking", "move-tickets", "edit"} {
			h.do(benchStep{Do: "page", Name: name, Raw: []byte(body)})
		}
	}

	part("projects and spaces")
	op("", "new-project", 0)
	say(codex, tickets.Request{Op: "new-project", Project: "Moon"})
	say(codex, tickets.Request{Op: "new-project", Project: "Mооn"})
	say(codex, tickets.Request{Op: "new-project", Project: "no  project"})
	say("t5", tickets.Request{Op: "new-project", Project: "Without a space"})
	say(lantern, tickets.Request{Op: "new-project", Project: "Sun"})
	for index := range 6 {
		say(codex, tickets.Request{Op: "new-project", Project: fmt.Sprintf("More %d", index)})
	}
	op(codex, "projects", 0)
	op("t4", "projects", 0)
	groups := h.store.Groups()
	key := map[string]string{}
	for _, space := range groups.Spaces {
		key[space.ID] = space.Key
	}
	id := func(name string) string {
		for _, project := range h.store.Groups().Projects {
			if project.Name == name {
				return project.ID
			}
		}
		return "none"
	}
	h.page("projects/save", map[string]any{"id": id("Moon"), "revision": 1, "name": "Moon", "spaces": []string{key["s1"], key["w1"], key["s1"]}})
	h.page("projects/save", map[string]any{"id": id("Moon"), "revision": 1, "name": "Moon base", "spaces": []string{}})
	h.page("projects/save", map[string]any{"id": id("Moon"), "revision": 2, "name": "Sun", "spaces": []string{}})
	h.page("projects/save", map[string]any{"id": id("Moon"), "revision": 2, "name": "Moon", "spaces": []string{key["w1"], key["s1"]}})
	h.page("projects/save", map[string]any{"name": "Closed spaces", "spaces": []string{}})
	h.page("projects/save", map[string]any{"name": "Empty", "spaces": []string{"0123456789abcdef"}})
	h.page("projects/save", map[string]any{"name": "Empty", "spaces": []string{}})
	h.page("projects/delete", map[string]any{"id": id("More 1"), "revision": 9})
	h.page("projects/delete", map[string]any{"id": id("More 1"), "revision": 1})
	h.page("projects/delete", map[string]any{"id": "0123456789abcdef", "revision": 1})
	h.page("move", map[string]any{"number": 1, "project": id("Sun")})
	h.page("move", map[string]any{"number": 1, "project": id("Sun")})
	h.page("move", map[string]any{"number": 1, "project": "0123456789abcdef"})
	say(codex, tickets.Request{Op: "ask", Question: tickets.Question{Title: text("In Moon?"), Review: true, Project: text("moon")}})
	say(codex, tickets.Request{Op: "ask", Question: tickets.Question{Title: text("In Sun?"), Review: true, Project: text("Sun")}})
	say("t5", tickets.Request{Op: "ask", Question: tickets.Question{Title: text("In none?"), Review: true, Project: text("Sun")}})
	say("", tickets.Request{Op: "ask", Question: tickets.Question{Title: text("In none?"), Review: true, Project: text("Sun")}})
	say(codex, tickets.Request{Op: "list", Project: "sun"})
	say(codex, tickets.Request{Op: "list", Project: "Venus"})
	h.page("move", map[string]any{"number": 1})
	h.page("projects/delete", map[string]any{"id": id("Sun"), "revision": 1})
	h.do(benchStep{Do: "list"})
	// A closed space of Herdr Core that comes back is the same one, a workspace of
	// the TUI isn't.
	spaces := h.made.spaces
	h.made.spaces = spaces[1:3]
	h.made.spaces[1].Parent = ""
	h.see(false)
	h.do(benchStep{Do: "list"})
	h.made.spaces = append([]madeSpace{{"core", "s1", "harbor again", ""}, {"tui", "w1", "harbor", ""}}, h.made.spaces...)
	h.see(false)
	h.do(benchStep{Do: "list"})
	h.made.gap++
	h.made.spaces[1].Name = "renamed"
	h.see(false)
	h.made.noLayout = true
	h.made.spaces = h.made.spaces[:1]
	h.see(false)
	h.made.noLayout = false
	h.do(benchStep{Do: "list"})

	part("waiting on other tickets")
	base := h.last() + 1
	for index := range 4 {
		task(codex, fmt.Sprintf("Step %d", index), "me")
	}
	link := func(pane string, number int, remove bool, on ...int) {
		say(pane, tickets.Request{Op: "waits-on", Number: number, Numbers: on, Remove: remove})
	}
	link(codex, base+1, false, base)
	link(codex, base+2, false, base+1, base)
	link(codex, base, false, base+2)
	link(codex, base, false, base)
	link(codex, base, false, 9999)
	link(codex, 1, false, base)
	link(claude, base, false, base+3)
	link("", base, false, base+3)
	link(codex, base+2, true, base, 77)
	op(codex, "show", 0)
	say(codex, tickets.Request{Op: "show", Numbers: []int{base, base + 1, base + 2}})
	say(codex, tickets.Request{Op: "list", Filter: tickets.Filter{Ready: true}})
	h.page("waits-on/add", map[string]any{"number": base + 3, "ticket": base + 2})
	h.page("waits-on/remove", map[string]any{"number": base + 3, "ticket": base + 2})
	h.page("waits-on/add", map[string]any{"number": base + 3, "ticket": base})
	op(codex, "start", base)
	op(codex, "finish", base)
	h.page("delete", map[string]any{"number": base + 1})
	say(codex, tickets.Request{Op: "show", Numbers: []int{base + 1}})
	say(codex, tickets.Request{Op: "show", Numbers: []int{base + 2, base + 3}})

	part("shared files")
	notes := h.share("notes.md", 1234, nil)
	source := h.made.source(*at(claude))
	picture := h.share("report \"final\".pdf", 99999, &source)
	for _, pane := range []string{codex, ""} {
		say(pane, tickets.Request{Op: "link", Number: base + 2, Files: []string{notes.ID, "https://example.test/#shared=" + picture.ID, notes.ID}})
	}
	say(claude, tickets.Request{Op: "link", Number: base + 3, Files: []string{picture.ID}})
	say(codex, tickets.Request{Op: "link", Number: base + 3, Files: []string{notes.ID, "nothing"}})
	h.do(benchStep{Do: "link", Number: base + 3, Who: &source, File: &benchShared{ID: notes.ID, Name: "movie.mp4", Size: 12, From: &source}})
	h.do(benchStep{Do: "link", Number: 9999, File: &notes})
	h.do(benchStep{Do: "links", IDs: []string{notes.ID, "nothing", picture.ID}})
	h.do(benchStep{Do: "show", Number: base + 3})
	h.do(benchStep{Do: "unshared", IDs: []string{notes.ID}})
	say(codex, tickets.Request{Op: "show", Numbers: []int{base + 2, base + 3}})

	part("waking")
	watched := h.last() + 1
	task(codex, "Watched", "me")
	op(claude, "watch", watched)
	op("", "watch", watched)
	op(tui, "watch", watched)
	op("t8", "watch", watched)
	h.do(benchStep{Do: "show", Number: watched})
	comment := func(text string) { h.page("comment", map[string]any{"number": watched, "text": text, "key": h.key()}) }
	comment("One.")
	h.do(benchStep{Do: "wakes"})
	wakes("typed idle")
	comment("Two, within the minute.")
	wakes("typed idle")
	h.do(benchStep{Do: "show", Number: watched})
	h.later(time.Minute)
	h.do(benchStep{Do: "wakes"})
	comment("Three, while it is held back.")
	h.do(benchStep{Do: "list"})
	h.do(benchStep{Do: "typed", Name: "blocked"})
	h.do(benchStep{Do: "typed", Name: "typed "})
	h.later(time.Minute)
	op(codex, "start", watched)
	status(codex, "working")
	status(claude, "working")
	comment("Four, for a working assignee.")
	wakes("typed working")
	h.do(benchStep{Do: "list"})
	status(claude, "idle")
	h.do(benchStep{Do: "wakes"})
	op(claude, "unwatch", watched)
	h.do(benchStep{Do: "show", Number: watched})
	op(claude, "watch", watched)
	h.later(time.Minute)
	say(codex, tickets.Request{Op: "comment", Number: watched, Text: "Five."})
	h.later(11 * time.Second)
	h.do(benchStep{Do: "wakes"})
	h.page("watchers/remove", map[string]any{"number": watched, "watcher": tickets.Handle(h.made.source(*at(claude)))})
	op(claude, "watch", watched)
	h.page("watchers/remove", map[string]any{"number": watched, "watcher": "nobody"})
	h.page("watchers/add", map[string]any{"number": watched, "terminal": terminal(claude)})
	h.page("watchers/add", map[string]any{"number": watched, "terminal": terminal(claude)})
	for index := range 13 {
		h.later(time.Minute)
		say(codex, tickets.Request{Op: "comment", Number: watched, Text: fmt.Sprintf("Again %d.", index)})
		wakes("typed idle")
	}
	h.do(benchStep{Do: "show", Number: watched})
	comment("Go on.")
	h.later(time.Minute)
	wakes("typed idle")
	comment("While waking is turned off.")
	h.page("waking", map[string]any{"on": false})
	h.page("waking", map[string]any{"on": false})
	comment("Nobody hears this.")
	wakes("typed idle")
	op(claude, "watch", watched)
	h.page("waking", map[string]any{"on": true})
	h.later(time.Minute)
	comment("On its way when it is turned off.")
	h.later(11 * time.Second)
	h.do(benchStep{Do: "wakes"})
	h.page("waking", map[string]any{"on": false})
	h.page("waking", map[string]any{"on": true})
	h.do(benchStep{Do: "show", Number: watched})
	h.later(2 * time.Minute)
	op(codex, "start", watched)
	comment("The assignee pauses while its line is held back.")
	status(codex, "working")
	h.later(11 * time.Second)
	h.do(benchStep{Do: "wakes"})
	op(codex, "pause", watched)
	h.do(benchStep{Do: "show", Number: watched})
	status(codex, "idle")
	wakes("typed idle")
	h.made.coreVersion = "0.1.19"
	comment("With an old core.")
	h.see(false)
	wakes("typed idle")
	h.do(benchStep{Do: "list"})
	h.made.coreVersion = "0.1.22"
	h.see(false)

	part("assigning is turned off")
	handed := h.last() + 1
	h.later(2 * time.Minute)
	task(codex, "Handed over", lantern)
	task(codex, "Handed over again", claude)
	h.later(11 * time.Second)
	h.do(benchStep{Do: "wakes"})
	h.page("assigning", map[string]any{"on": false})
	h.do(benchStep{Do: "show", Number: handed})
	h.do(benchStep{Do: "show", Number: handed + 1})
	task(codex, "Not now", claude)
	say(codex, tickets.Request{Op: "assign", Number: handed, To: claude})
	h.do(benchStep{Do: "look"})
	h.page("assigning", map[string]any{"on": true})

	part("a stop at odd moments")
	ask(codex, "Sent when it stops?", "yes", "no")
	h.page("answer", send(h.last(), tickets.Answer{Kind: tickets.Choice, Option: "yes"}))
	h.later(2 * time.Minute)
	comment("Waking when it stops.")
	h.later(11 * time.Second)
	h.do(benchStep{Do: "wakes"})
	comment("Waiting when it stops.")
	h.do(benchStep{Do: "close"})
	op(codex, "list", 0)
	h.do(benchStep{Do: "look"})
	h.open()
	h.do(benchStep{Do: "look"})
	h.do(benchStep{Do: "show", Number: h.last()})
	h.do(benchStep{Do: "show", Number: watched})
	wakes("typed idle")

	part("terminals that close, and moving their tickets")
	again := h.made.find(claude)
	again.PID, again.Start = again.PID+100, 5000
	h.see(false)
	op(claude, "list", 0)
	say(claude, tickets.Request{Op: "list", Watching: true})
	h.do(benchStep{Do: "closed"})
	closing := h.made.source(*at(lantern))
	op(lantern, "start", handed)
	h.made.remove(lantern)
	h.made.remove(tui)
	h.see(false)
	h.do(benchStep{Do: "list"})
	h.do(benchStep{Do: "closed"})
	h.do(benchStep{Do: "show", Number: handed})
	say(codex, tickets.Request{Op: "assign", Number: handed, To: claude})
	to := func(pane, agent string) map[string]any {
		out := terminal(pane)
		out["agent"] = agent
		return out
	}
	move := func(gone string, target map[string]any, key string, numbers ...int) {
		h.page("move-tickets", map[string]any{"gone": gone, "to": target, "numbers": numbers, "key": key})
	}
	handle := tickets.Handle(closing)
	target := to(claude, at(claude).Agent)
	move(handle, to(claude, "codex"), h.key(), handed)
	move(handle, map[string]any{"herdr": "core", "pane_id": "t99", "terminal_id": "core:t99", "agent": "codex"}, h.key(), handed)
	move(tickets.Handle(h.made.source(*at(codex))), target, h.key(), handed+1, watched)
	h.made.coreAnswers = false
	h.see(false)
	move(handle, target, h.key(), handed)
	h.made.coreAnswers, h.made.coreLive = true, false
	h.see(false)
	move(handle, target, h.key(), handed)
	h.do(benchStep{Do: "list"})
	h.made.coreLive = true
	h.see(false)
	once := h.key()
	move(handle, target, once, handed, 1, 9999, watched)
	move(handle, target, once, handed)
	move(handle, target, h.key(), handed)
	h.do(benchStep{Do: "show", Number: handed})
	op(claude, "show", 0)
	say(claude, tickets.Request{Op: "show", Numbers: []int{handed}})
	wakes("typed idle")

	part("a text to send, and what happens before it is typed")
	started := func(way string) { h.do(benchStep{Do: "start", Name: way}) }
	saveAnswer := func(number int) {
		ticket, _ := h.store.Get(number)
		answer := tickets.Answer{Kind: tickets.Approved}
		raw := fmt.Sprintf(`{"number":%d,"revision":%d,"answer":"approved","key":"%s","send":{"source":"%s","text":%q}}`, number, ticket.Revision, h.key(), tickets.Handle(*ticket.AnswersTo().Terminal), tickets.AnswerText(number, answer))
		h.do(benchStep{Do: "save", Raw: []byte(raw)})
	}
	saveTask := func(title string) int {
		picked := h.made.source(*at(claude))
		h.do(benchStep{Do: "save", Who: &picked, Raw: fmt.Appendf(nil, `{"title":%q,"key":"%s"}`, title, h.key())})
		return h.last()
	}
	for _, way := range []string{"", "signed out"} {
		ask(codex, "Sent later "+way+"?")
		saveAnswer(h.last())
		op(codex, "watch", h.last())
		started(way)
		started(way)
		saveTask("Told later " + way)
		started(way)
	}
	h.page("drop", map[string]any{"number": saveTask("Dropped before")})
	started("")
	h.page("assign", map[string]any{"number": saveTask("Given away before"), "to": "nobody"})
	started("")
	h.page("delete", map[string]any{"number": saveTask("Deleted before")})
	started("")
	started("signed out")
	for _, name := range []string{"drop", "delete", "assign"} {
		h.page("new", map[string]any{"to": "terminal", "terminal": terminal(claude), "title": "While it is typed: " + name, "key": h.key(), "send": map[string]any{"text": tickets.AssignedPreview}})
		body := map[string]any{"number": h.last()}
		if name == "assign" {
			body["to"] = "person"
		}
		h.page(name, body)
		h.do(benchStep{Do: "list"})
	}

	part("what a fresh read finds is another thing than Home shows")
	h.later(2 * time.Minute)
	told := h.last() + 1
	task(codex, "Told by a fresh read", "me")
	op(claude, "watch", told)
	for index, change := range []func(*madeTerminal){
		func(t *madeTerminal) { t.Agent = "pi" },
		func(t *madeTerminal) { t.Agent, t.Status = "", "" },
		func(t *madeTerminal) { t.PID, t.Start = t.PID+500, 7000 },
		func(t *madeTerminal) { t.ID = "core:other" },
		func(t *madeTerminal) { t.Status = "blocked" },
		func(t *madeTerminal) { t.Status = "working" },
		func(t *madeTerminal) { t.Status = "done" },
		func(t *madeTerminal) { h.made.coreAnswers = false },
	} {
		ask(claude, fmt.Sprintf("Fresh %d?", index))
		number := h.last()
		answer := send(number, tickets.Answer{Kind: tickets.Approved})
		h.page("comment", map[string]any{"number": told, "text": "Changed.", "key": h.key()})
		before := *at(claude)
		change(at(claude))
		h.see(true)
		h.page("answer", answer)
		h.do(benchStep{Do: "typed", Name: "typed idle"})
		h.later(time.Minute)
		h.do(benchStep{Do: "wakes"})
		h.do(benchStep{Do: "typed", Name: "typed idle"})
		say(codex, tickets.Request{Op: "assign", Number: told, To: claude})
		say(codex, tickets.Request{Op: "assign", Number: told, To: "none"})
		*at(claude) = before
		h.made.coreAnswers = true
		h.see(false)
	}
	// Typed, and then another agent is there, or none.
	for _, agent := range []string{"pi", ""} {
		ask(claude, "Gone at once?")
		h.page("answer", send(h.last(), tickets.Answer{Kind: tickets.Approved}))
		before := *at(claude)
		at(claude).Agent = agent
		h.see(true)
		h.do(benchStep{Do: "typed", Name: "typed idle"})
		*at(claude) = before
		h.see(false)
	}
	status(claude, "working")
	ask(claude, "Only the notice?")
	busy := send(h.last(), tickets.Answer{Kind: tickets.Approved})
	status(claude, "done")
	h.page("answer", busy)

	part("who may assign and move")
	mine := h.last() + 1
	task(codex, "For the one that closes", claude)
	h.page("new", map[string]any{"to": "terminal", "terminal": terminal(claude), "title": "By the person", "key": h.key()})
	task(claude, "Its own", "me")
	h.page("assign", map[string]any{"number": mine + 2, "to": "terminal", "terminal": terminal(claude)})
	say(codex, tickets.Request{Op: "assign", Number: mine, To: "none"})
	say(codex, tickets.Request{Op: "assign", Number: mine + 1, To: "none"})
	op(claude, "start", mine)
	say(codex, tickets.Request{Op: "assign", Number: mine, To: "t4"})
	say(codex, tickets.Request{Op: "assign", Number: mine, To: "me"})
	h.page("watchers/remove", map[string]any{"number": mine, "watcher": tickets.Handle(h.made.source(*at(claude)))})
	op(claude, "watch", mine)
	op(claude, "start", mine)
	op(claude, "pause", mine)
	task(codex, "Removed and then assigned", "")
	op(claude, "watch", h.last())
	h.page("watchers/remove", map[string]any{"number": h.last(), "watcher": tickets.Handle(h.made.source(*at(claude)))})
	say(codex, tickets.Request{Op: "assign", Number: h.last(), To: claude})
	op(claude, "start", h.last())
	task(codex, "Reviewed when it closes", claude)
	reviewed := h.last()
	op(claude, "start", reviewed)
	say(claude, tickets.Request{Op: "ask", Number: reviewed, Question: tickets.Question{Review: true, Body: text("Please look.")}})
	closes := tickets.Handle(h.made.source(*at(claude)))
	there := *at(claude)
	h.made.remove(claude)
	h.see(false)
	op(claude, "list", 0)
	say(codex, tickets.Request{Op: "assign", Number: mine, To: "me"})
	say(codex, tickets.Request{Op: "assign", Number: mine + 1, To: "none"})
	say(codex, tickets.Request{Op: "assign", Number: mine, To: "none"})
	say(codex, tickets.Request{Op: "assign", Number: mine, To: "none"})
	h.made.coreID = "other"
	h.see(false)
	move(closes, to(codex, "codex"), h.key(), mine+1, reviewed)
	h.made.coreID = "core"
	h.see(false)
	move(closes, to("p2", at("p2").Agent), h.key(), mine+1)
	h.made.terminals = append(h.made.terminals, there)
	h.see(true)
	move(closes, to(codex, "codex"), h.key(), mine+1, reviewed)
	h.made.remove(claude)
	h.see(false)
	move(closes, to(codex, "codex"), h.key(), mine, mine+1, mine+2, reviewed)
	h.do(benchStep{Do: "show", Number: reviewed})
	h.made.terminals = append(h.made.terminals, there)
	h.see(false)
	op(claude, "start", mine+1)

	part("requests that no page or command makes")
	for _, raw := range []string{`null`, `[]`, `{}`, `{"op":""}`, `{"op":"odd"}`, `{"op":"new"}`, `{"op":"new","question":{"body":"x"}}`, `{"op":"new","question":{"title":"x","review":true}}`, `{"op":"new","question":{"title":"x","options":[]}}`, `{"op":"new","question":{"title":"x","options":["a"]}}`,
		`{"op":"new","question":{"title":"x"},"numbers":[0]}`, `{"op":"new","question":{"title":"x"},"numbers":[1,1]}`, `{"op":"ask"}`, `{"op":"ask","question":{"title":"x"}}`, `{"op":"ask","question":{"title":"x","options":[]}}`, `{"op":"ask","question":{"title":"x","options":["a","b"],"review":true}}`,
		`{"op":"ask","question":{"title":"x","options":["A. Yes","a.  yes"]}}`, `{"op":"ask","question":{"title":"x","options":["A. Yes","A. Yеs"]}}`, `{"op":"ask","question":{"title":"x","options":["same","same"]}}`, `{"op":"ask","question":{"title":"x","options":["a","b","c","d","e","f"]}}`, `{"op":"ask","question":{"title":"x\ny","review":true}}`,
		`{"op":"ask","question":{"title":"a “quoted” ‘title’ „here‟","review":true,"body":"bell \u0007 and \u0085"}}`, `{"op":"ask","number":-1,"question":{"title":"x","review":true}}`, `{"op":"show"}`, `{"op":"show","numbers":[]}`, `{"op":"waits-on","number":1}`, `{"op":"link","number":1}`, `{"op":"link","number":1,"files":["#shared="]}`, `{"op":"comment","number":1}`,
		`{"op":"edit","number":1}`, `{"op":"edit","number":1,"question":{"title":"x","options":["a","b"]}}`, `{"op":"wait"}`, `{"op":"assign","number":1}`, `{"op":"list","filter":{"states":[""]}}`, `{"op":"list","filter":null}`, `{"op":"list","filter":{"ready":true,"states":["open"]}}`, `{"op":"list","watching":true,"project":"x"}`,
		`{"op":"list","unknown":[{"a":1}]}`, `{"op":"list"} x`, `{"op":"list"}{}`, `{"op":"show","numbers":["1"]}`, `{"op":"show","numbers":[1e0]}`, `{"op":"show","numbers":[99999999999999999999]}`, `{"op":7}`, "{\"op\":\"new-project\",\"project\":\"\xff\"}", `{"op":"new-project","project":"“Moon”"}`} {
		h.raw(at("p2"), []byte(raw))
	}

	part("a folder that can't be written")
	h.do(benchStep{Do: "again"})
	h.do(benchStep{Do: "files", Files: []benchFile{{Name: ".", Mode: 0o500}}})
	ask("p2", "Not kept?")
	op("p2", "watch", 1)
	say("p2", tickets.Request{Op: "new-project", Project: "Not kept"})
	for name, body := range map[string]map[string]any{"new": {"title": "Not kept", "to": "nobody"}} {
		h.page(name, body)
	}
	h.page("comment", map[string]any{"number": mine, "text": "Not kept"})
	h.page("waking", map[string]any{"on": false})
	h.page("assigning", map[string]any{"on": false})
	h.page("projects/save", map[string]any{"name": "Not kept", "spaces": []string{}})
	h.page("delete", map[string]any{"number": mine})
	h.page("drop", map[string]any{"number": mine})
	move(closes, to(codex, "codex"), h.key(), mine)
	h.do(benchStep{Do: "wakes"})
	saveTask("Not kept")
	h.made.spaces[0].Name = "another name"
	h.see(false)
	h.do(benchStep{Do: "list"})
	h.do(benchStep{Do: "files", Files: []benchFile{{Name: ".", Mode: 0o700}}})
	h.do(benchStep{Do: "look"})
	h.see(false)
	h.do(benchStep{Do: "look"})

	part("the limits")
	h.brief = true
	for index := range 22 {
		ask("t4", fmt.Sprintf("Unanswered %d", index))
	}
	crowd := h.last() + 1
	for index := range 52 {
		task("t4", fmt.Sprintf("Unfinished %d", index), "")
	}
	var panes []string
	for range 22 {
		panes = append(panes, h.made.add("core", "s1", "", "codex", "idle").Pane)
	}
	h.see(false)
	for _, pane := range panes {
		op(pane, "watch", crowd)
	}
	for number := range 23 {
		say("t4", tickets.Request{Op: "waits-on", Number: crowd, Numbers: []int{crowd + 1 + number}})
		h.share(fmt.Sprintf("file %d.txt", number), number, nil)
		say("t4", tickets.Request{Op: "link", Number: crowd, Files: []string{h.files[len(h.files)-1].ID}})
	}
	many := []int{}
	for number := range 21 {
		many = append(many, crowd+number)
	}
	say("t4", tickets.Request{Op: "show", Numbers: many})
	say("t4", tickets.Request{Op: "show", Numbers: many[1:]})
	h.brief = false
	h.do(benchStep{Do: "link", Number: crowd, File: &notes})
	h.brief = true
	for index := range 52 {
		h.page("projects/save", map[string]any{"name": fmt.Sprintf("Project %d", index), "spaces": []string{}})
	}
	h.brief = false
	op("t4", "watch", crowd)
	op(panes[len(panes)-1], "watch", crowd)
	for _, pane := range panes {
		h.made.remove(pane)
	}
	h.see(false)
	h.brief = true
	long := strings.Repeat("0123456789abcde\n", 512)
	for range 66 {
		say("t4", tickets.Request{Op: "comment", Number: crowd + 1, Text: long[:8191]})
	}
	h.brief = false
	say("t4", tickets.Request{Op: "comment", Number: crowd + 1, Text: long})
	say("t4", tickets.Request{Op: "comment", Number: crowd + 1, Text: long[:8000]})
	h.brief = true
	h.do(benchStep{Do: "show", Number: crowd + 1})
	h.page("comment", map[string]any{"number": crowd + 1, "text": long[:8000], "key": h.key()})
	h.do(benchStep{Do: "list"})
	h.brief = false

	part("what is in the folder")
	h.do(benchStep{Do: "close"})
	h.do(benchStep{Do: "look"})
	ticket := func(number int, fields string) []byte {
		return fmt.Appendf(nil, `{"version":1,"number":%d,"kind":"task","title":"Old %d","state":"open","asked_by":{"kind":"person"},"revision":1,"trail":[{"at":"2026-01-02T03:04:05Z","who":{"kind":"person"},"what":"created","to":"open"}]%s}`, number, number, fields)
	}
	h.do(benchStep{Do: "files", Files: []benchFile{
		{Name: "1.json", Kind: "file", Data: []byte("{"), Mode: 0o600}, {Name: "2.json", Kind: "file", Data: ticket(3, ""), Mode: 0o600}, {Name: "3.json", Kind: "link", Data: []byte("4.json")},
		{Name: "4.json", Kind: "twin"}, {Name: "5.json", Kind: "file", Data: ticket(5, ""), Mode: 0o640}, {Name: "6.json", Kind: "folder"}, {Name: "7.json", Kind: "file", Data: ticket(7, `,"version":2`), Mode: 0o600},
		{Name: "8.json", Kind: "file", Data: ticket(8, `,"project":"typed by an agent","space":"gone","old":[1,{"a":null}]`), Mode: 0o600}, {Name: "9.json", Kind: "file", Data: append(ticket(9, ""), " and more"...), Mode: 0o600},
		{Name: "10.json", Kind: "file", Data: ticket(10, `,"asked_by":{"kind":"terminal"}`), Mode: 0o600}, {Name: "11.json", Kind: "file", Data: ticket(11, `,"trail":[]`), Mode: 0o600}, {Name: "12.json", Kind: "file", Data: ticket(12, `,"state":"odd"`), Mode: 0o600},
		{Name: "13.json", Kind: "file", Data: ticket(13, `,"waits_on":[14,14,9999,8],"watchers":null,"files":null,"options":null`), Mode: 0o400}, {Name: "14.json", Kind: "file", Data: ticket(14, `,"trail":[{"at":"odd"}]`), Mode: 0o600},
		{Name: "15.json", Kind: "file", Data: []byte("\xef\xbb\xbf{}"), Mode: 0o600}, {Name: "0.json", Kind: "file", Data: ticket(0, ""), Mode: 0o600}, {Name: "00016.json", Kind: "file", Data: ticket(16, ""), Mode: 0o600},
		{Name: "5000.json", Kind: "file", Data: ticket(5000, `,"title":"\ud800 \u0000","body":"\u2028","revision":-3`), Mode: 0o600}, {Name: "last.json", Kind: "file", Data: []byte(`{"version":1,"last":3}`), Mode: 0o600},
		{Name: ".ticket-left", Kind: "file", Data: []byte("half"), Mode: 0o600}, {Name: "notes.txt", Kind: "file", Data: []byte("mine"), Mode: 0o600}, {Name: "waking.json", Kind: "file", Data: []byte(" { \"version\" : 1 , \"on\" : false }\n"), Mode: 0o600},
		{Name: "assigning.json", Kind: "file", Data: []byte(`{"version":1,"on":false,"more":1}`), Mode: 0o600},
	}})
	h.open()
	h.do(benchStep{Do: "list"})
	for _, number := range []int{1, 2, 3, 5, 8, 9, 13, 5000} {
		h.do(benchStep{Do: "show", Number: number})
	}
	say(codex, tickets.Request{Op: "show", Numbers: []int{8, 13, 5000}})
	task(codex, "After the old ones", "me")
	h.page("waits-on/add", map[string]any{"number": 13, "ticket": 1})
	h.page("waits-on/add", map[string]any{"number": 13, "ticket": 5000})
	h.page("finish", map[string]any{"number": 5000})
	h.do(benchStep{Do: "look"})
	for _, data := range []string{`{"version":1,"projects":null,"spaces":null}`, `{"version":1}`, `{"version":2,"projects":[],"spaces":[]}`, `{"version":1,"projects":[{"id":"0123456789ABCDEF","name":"` + strings.Repeat("long ", 20) + `","by":{"kind":"person"},"at":"2026-01-02T03:04:05Z","revision":1}],"spaces":[]}`,
		`{"version":1,"projects":[{"id":"short","name":"x","by":{"kind":"person"},"at":"2026-01-02T03:04:05Z","revision":1}],"spaces":[]}`, `{"version":1,"projects":[],"spaces":[{"key":"0123456789abcdef","herdr":"core","id":"s1","name":"kept"},{"key":"0123456789abcdef","herdr":"core","id":"s2","name":"twice"}]}`,
		`{"version":1,"projects":[{"id":"0123456789abcdef","name":"\u0000","spaces":["0000000000000001"],"by":{"kind":"terminal"},"at":"2026-01-02T03:04:05Z","revision":1}],"spaces":[]}`} {
		h.do(benchStep{Do: "close"})
		h.do(benchStep{Do: "files", Files: []benchFile{{Name: "projects.json", Kind: "file", Data: []byte(data), Mode: 0o600}}})
		h.open()
		op(codex, "projects", 0)
		say(codex, tickets.Request{Op: "new-project", Project: "After"})
		task(codex, "With these projects", "")
		h.do(benchStep{Do: "list"})
		h.do(benchStep{Do: "look"})
	}
	for _, data := range []string{`{"version":1,"last":-1}`, `{"version":2,"last":1}`, `{"last":"x"}`, ``, `{"version":1,"last":1e3}`} {
		h.do(benchStep{Do: "close"})
		h.do(benchStep{Do: "files", Files: []benchFile{{Name: "last.json", Kind: "file", Data: []byte(data), Mode: 0o600}}})
		h.do(benchStep{Do: "open"})
	}
	h.do(benchStep{Do: "files", Files: []benchFile{{Name: "last.json", Kind: "file", Data: []byte(`{"version":1,"last":9223372036854775806}`), Mode: 0o600}}})
	h.open()
	task(codex, "The last number", "")
	h.do(benchStep{Do: "close"})
	h.do(benchStep{Do: "look"})
}

// last is the highest number given out.
func (h *history) last() int {
	last := 0
	for _, ticket := range h.store.List() {
		last = max(last, ticket.Number)
	}
	return last
}
