package server

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"testing"

	"github.com/luiscleto/shepherdr/internal/herdr"
	"github.com/luiscleto/shepherdr/internal/shares"
	"github.com/luiscleto/shepherdr/internal/tickets"
)

func TestThePersonSaysWhatATaskWaitsOn(t *testing.T) {
	store := openTickets(t)
	application := New(nil, herdr.NewProjector(nil), herdr.NewNotFollowedProjector(), nil)
	application.SetTickets(store, nil)
	post := postTicket(t, signInOffServer(t, application))
	for _, title := range []string{"One", "Two"} {
		if _, err := store.Person().New(tickets.NewTask{Title: title}); err != nil {
			t.Fatal(err)
		}
	}
	for _, bad := range []string{`{"number":1}`, `{"number":1,"ticket":0}`, `{"number":1,"ticket":-2}`, `{"ticket":2}`, `{"number":1,"ticket":"2"}`} {
		for _, route := range []string{"waits-on/add", "waits-on/remove"} {
			if code, _, _ := post(route, bad); code != 400 {
				t.Errorf("%s %s = %d", route, bad, code)
			}
		}
	}
	if code, _, _ := post("comment", `{"number":1,"text":"x","ticket":2}`); code != 400 {
		t.Errorf("a comment took another ticket: %d", code)
	}
	waits := func() string {
		data, _ := json.Marshal(application.ticketList())
		var list struct {
			Tickets []struct {
				WaitsOn json.RawMessage `json:"waits_on"`
			} `json:"tickets"`
		}
		_ = json.Unmarshal(data, &list)
		text := ""
		for _, ticket := range list.Tickets {
			text += string(ticket.WaitsOn)
		}
		return text
	}
	// The list always has the field, so a page can count on it.
	if got := waits(); got != "[][]" {
		t.Fatalf("at first = %s", got)
	}
	if code, _, changes := post("waits-on/add", `{"number":1,"ticket":2}`); code != 200 || changes != 2 || waits() != "[2][]" {
		t.Fatalf("add = %d, %d changes, %s", code, changes, waits())
	}
	if code, _, _ := post("waits-on/add", `{"number":2,"ticket":1}`); code != 409 {
		t.Fatalf("a circle = %d", code)
	}
	ticket, _ := store.Get(1)
	if entry := application.ticketDetail(ticket).Trail[1]; entry.What != tickets.WaitsOn || entry.Ticket != 2 || entry.Who.Kind != tickets.ThePerson {
		t.Fatalf("trail = %+v", entry)
	}
	if code, _, _ := post("waits-on/remove", `{"number":1,"ticket":2}`); code != 200 || waits() != "[][]" {
		t.Fatalf("remove = %d, %s", code, waits())
	}
	post("waits-on/add", `{"number":1,"ticket":2}`)
	if code, _, _ := post("delete", `{"number":2}`); code != 200 || waits() != "[]" {
		t.Fatalf("after deleting = %d, %s", code, waits())
	}
}

func TestOnlyThePageChangesAssigning(t *testing.T) {
	store := openTickets(t)
	application := New(nil, herdr.NewProjector(nil), herdr.NewNotFollowedProjector(), nil)
	application.SetTickets(store, nil)
	post := postTicket(t, signInOffServer(t, application))
	if !application.ticketList().Assigning {
		t.Fatal("the page doesn't say that it is on at first")
	}
	for _, bad := range []string{`{}`, `{"on":null}`, `{"on":"no"}`, `{"on":false,"number":1}`, `{"on":false}{}`} {
		if code, _, _ := post("assigning", bad); code != 400 || !store.Assigning() {
			t.Errorf("%s = %d, on %v", bad, code, store.Assigning())
		}
	}
	for _, on := range []bool{true, false, false, true, false} {
		if code, _, _ := post("assigning", fmt.Sprintf(`{"on":%v}`, on)); code != 200 || store.Assigning() != on || application.ticketList().Assigning != on || !store.Waking() {
			t.Fatalf("%v = %d, on %v, waking %v", on, code, store.Assigning(), store.Waking())
		}
	}
	// Nothing an agent can ask for turns it on again.
	service := tickets.Service{Store: store, File: func(string) (shares.Record, bool) { return shares.Record{}, false },
		Terminals: func() ([]shares.LiveAgent, bool) { return nil, true }}
	source := shares.Source{Herdr: "core", PaneID: "t5", TerminalID: "core:t5", PID: 1 << 22, Agent: "claude-code"}
	for _, request := range []string{`{"op":"assigning","on":true}`, `{"op":"set-assigning","on":true}`, `{"op":"settings","assigning":true}`, `{"op":"assign","number":1,"to":"t6","on":true}`, `{"op":"agents","assigning":true}`, `{"op":"link","number":1,"on":true}`, `{"op":"waits-on","number":1,"on":true}`} {
		service.Answer(t.Context(), &source, nil, json.RawMessage(request))
		if store.Assigning() {
			t.Fatalf("%s turned it on", request)
		}
	}
}

// What ticket agents lists is what Home shows now, without a process.
func TestAgentTerminalsAreThoseHomeShows(t *testing.T) {
	application := New(nil, herdr.NewProjector(nil), herdr.NewNotFollowedProjector(), nil)
	if list, reached := application.AgentTerminals(); reached || list != nil {
		t.Fatalf("without a Herdr = %+v %v", list, reached)
	}
	application = New(nil, herdr.NewProjector(nil), liveCore(t, "0.1.23", "blocked"), nil)
	list, reached := application.AgentTerminals()
	if !reached || len(list) != 1 {
		t.Fatalf("list = %+v %v", list, reached)
	}
	source := list[0].Source
	if source.Herdr != "core" || source.PaneID != "t5" || source.Agent != "claude-code" || source.PID != 0 || list[0].Status != "blocked" || strings.TrimSpace(source.Place) == "" ||
		list[0].Name != "lead" || list[0].Space != nil {
		t.Fatalf("terminal = %s", strconv.Quote(fmt.Sprintf("%+v", list[0])))
	}
}
