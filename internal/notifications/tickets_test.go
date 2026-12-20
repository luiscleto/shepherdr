package notifications

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/luiscleto/shepherdr/internal/herdr"
	"github.com/luiscleto/shepherdr/internal/shares"
	"github.com/luiscleto/shepherdr/internal/tickets"
)

func TestTicketSettingsFromBeforeTicketsReadAsTheDefaults(t *testing.T) {
	var saved EventSettings
	if err := json.Unmarshal([]byte(`{"working":false,"blocked":false,"done":false,"file_shared":true}`), &saved); err != nil {
		t.Fatal(err)
	}
	if !saved.TicketForYou || !saved.TicketAssigned || !saved.TicketStopped || saved.TicketCommented || saved.TicketCreated ||
		saved.TicketOpen || saved.TicketStarted || saved.TicketPaused || saved.TicketFinished || saved.TicketDropped {
		t.Fatalf("older settings = %+v", saved)
	}
	if err := json.Unmarshal([]byte(`{"ticket_for_you":false,"ticket_assigned":false,"ticket_dropped":true,"ticket_stopped":false,"ticket_paused":true}`), &saved); err != nil {
		t.Fatal(err)
	}
	if saved.TicketForYou || saved.TicketAssigned || saved.TicketStopped || !saved.TicketDropped || !saved.TicketPaused || DefaultEventSettings().TicketPaused {
		t.Fatalf("new settings = %+v", saved)
	}
}

// Two browsers with different choices follow one ticket through every event.
func TestTicketNoticesGoOnceToWhoChoseThemWithoutAgentText(t *testing.T) {
	store, err := OpenStore(privateDir(t)+"/notifications.json", "mailto:operator@example.com")
	if err != nil {
		t.Fatal(err)
	}
	quiet := slog.New(slog.NewTextHandler(io.Discard, nil))
	manager := NewManager(store, quiet)
	everything := EventSettings{TicketCommented: true, TicketCreated: true, TicketOpen: true, TicketStarted: true, TicketPaused: true, TicketFinished: true, TicketDropped: true}
	for endpoint, events := range map[string]EventSettings{
		"https://push.example/defaults": DefaultEventSettings(), "https://push.example/everything": everything,
	} {
		if err := store.Upsert(validSubscription(t, endpoint, events)); err != nil {
			t.Fatal(err)
		}
	}
	sender := &ticketSender{}
	manager.sender = sender
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	manager.Start(ctx)

	ticketStore, err := tickets.OpenStore(filepath.Join(t.TempDir(), "tickets"), quiet)
	if err != nil {
		t.Fatal(err)
	}
	defer ticketStore.Close()
	snapshot := herdr.Snapshot{
		Workspaces: []herdr.WorkspaceInfo{{WorkspaceID: "sp", Label: "lantern"}},
		Tabs:       []herdr.TabInfo{{TabID: "tb", WorkspaceID: "sp", Label: "art"}},
		Panes:      []herdr.PaneInfo{{PaneID: "t5", TerminalID: "core:t5", TabID: "tb", WorkspaceID: "sp"}},
	}
	ticketStore.Observe(func(change tickets.Change) {
		manager.TicketChanged(change, func(herdr.Backend) herdr.Snapshot { return snapshot })
	})
	must := func(_ tickets.Ticket, err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	// A pause longer than a minute, as far as the limit can tell.
	later := func() {
		manager.held.mu.Lock()
		defer manager.held.mu.Unlock()
		for key := range manager.held.sent {
			manager.held.sent[key] = time.Now().Add(-ticketHoldTime)
		}
	}
	sent := func(name string, want map[string]string) {
		t.Helper()
		manager.WaitPending()
		if got := sender.take(); !reflect.DeepEqual(got, want) {
			t.Fatalf("%s sent %v, want %v", name, got, want)
		}
	}
	art := ticketStore.Agent(&shares.Source{Herdr: "core", PaneID: "t5", TerminalID: "core:t5", PID: 7, Place: "lantern", Tab: "art", Agent: "claude-code"})
	outside := ticketStore.Agent(nil)
	person := ticketStore.Person()
	title, text := "SECRET title", "SECRET words"
	question := tickets.Question{Title: &title, Options: []string{"SECRET a", "SECRET b"}}
	from := func(kind string) string {
		return `{"destination":"/#ticket=1","herdr":"core","kind":"ticket","name":"art","workspace_name":"lantern","ticket":1,"ticket_kind":"` + kind + `"}`
	}
	fromOutside := func(kind string) string {
		return `{"destination":"/#ticket=1","kind":"ticket","ticket":1,"ticket_kind":"` + kind + `"}`
	}
	const defaults, all = "https://push.example/defaults", "https://push.example/everything"

	must(art.Ask(question))
	sent("a question", map[string]string{defaults: from("for_you"), all: from("created")})
	must(outside.Comment(1, text))
	sent("a comment", map[string]string{all: fromOutside("commented")})
	must(art.Comment(1, text))
	sent("another comment within the minute", map[string]string{})
	must(person.Comment(1, text, ""))
	must(person.Answer(1, 1, tickets.Answer{Kind: tickets.Choice, Option: "SECRET a"}, ""))
	sent("the person's own changes", map[string]string{})

	must(art.Ask(question))
	sender.forget(manager)
	must(art.GiveToPerson(2))
	sent("assigned to you", map[string]string{defaults: strings.ReplaceAll(strings.ReplaceAll(from("assigned"), "#ticket=1", "#ticket=2"), `"ticket":1`, `"ticket":2`)})
	must(person.AssignNobody(2))
	must(art.Take(2))
	must(person.Answer(2, 1, tickets.Answer{Kind: tickets.Choice, Option: "SECRET a"}, ""))
	later()
	must(art.Start(2))
	two := func(kind string) map[string]string {
		return map[string]string{all: strings.ReplaceAll(strings.ReplaceAll(from(kind), "#ticket=1", "#ticket=2"), `"ticket":1`, `"ticket":2`)}
	}
	sent("started", two("started"))
	later()
	must(art.GiveUp(2))
	sent("back to open", two("open"))
	later()
	must(art.Take(2))
	must(art.Finish(2))
	sent("finished", two("finished"))

	// Tasks use Created and Assigned to you. Starting Open isn't a notice.
	task := tickets.Question{Title: &title, Body: &text}
	numbered := func(number, kind string) string {
		return strings.ReplaceAll(strings.ReplaceAll(from(kind), "#ticket=1", "#ticket="+number), `"ticket":1`, `"ticket":`+number)
	}
	must(art.New(task, tickets.ForNobody))
	sent("a task", map[string]string{all: numbered("3", "created")})
	must(art.New(task, tickets.ForThePerson))
	sent("a task for the person", map[string]string{defaults: numbered("4", "assigned"), all: numbered("4", "created")})
	must(person.New(tickets.NewTask{Title: title, Mine: true}))
	sent("the person's own task", map[string]string{})
	// A review of a task is For you, with nothing of its text. Its answer is the
	// person's own change, and taking it back is Started.
	must(art.New(task, tickets.ForItself))
	must(art.Start(6))
	sender.forget(manager)
	later()
	must(art.Pause(6))
	sent("paused", map[string]string{all: numbered("6", "paused")})
	later()
	must(art.Start(6))
	sender.forget(manager)
	must(art.AskAgain(6, tickets.Question{Review: true, Body: &text}))
	sent("a review of a task", map[string]string{defaults: numbered("6", "for_you")})
	must(person.Answer(6, 2, tickets.Answer{Kind: tickets.Changes, Note: text}, ""))
	sent("the person's answer to it", map[string]string{})
	created, _ := ticketStore.Get(3)
	if kinds := ticketKinds(created.Trail); !reflect.DeepEqual(kinds, []TicketKind{TicketCreated}) {
		t.Fatalf("a new task matches %v", kinds)
	}
}

type ticketSender struct{ captureSender }

func (s *ticketSender) Send(_ context.Context, event Event, subscription Subscription, _, _, _ string) sendOutcome {
	payload, err := eventPayload(event)
	if err != nil {
		return sendFailed
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sends = append(s.sends, capturedSend{event: Event{Destination: string(payload)}, trustID: subscription.Endpoint})
	return sendAccepted
}

// take is each browser's one payload since the last take; a second one for
// the same browser shows as both.
func (s *ticketSender) take() map[string]string {
	result := map[string]string{}
	for _, sent := range s.captureSender.take() {
		result[sent.trustID] += sent.event.Destination
	}
	return result
}

func (s *ticketSender) forget(manager *Manager) {
	manager.WaitPending()
	s.take()
}

// The notice names the space of the agent that changed the ticket last, also when
// Commented on is chosen and the minute for it isn't over.
func TestATicketThatStopsWakingAgentsIsOneNotice(t *testing.T) {
	who := func(tab string) tickets.Who {
		return tickets.Who{Kind: tickets.Terminal, Terminal: &shares.Source{Herdr: "core", PaneID: tab, TerminalID: "core:" + tab, Place: "lantern", Tab: tab}}
	}
	music := who("music")
	entry := func(by tickets.Who, what tickets.What, text string) tickets.Entry {
		return tickets.Entry{Who: by, What: what, Whom: &music, Text: text}
	}
	trail := []tickets.Entry{
		entry(who("art"), tickets.Asked, ""), entry(who("art"), tickets.Commented, "SECRET"), entry(tickets.Who{Kind: tickets.ThePerson}, tickets.Watched, ""),
		entry(tickets.Who{Kind: tickets.Shepherdr}, tickets.NotWoken, string(tickets.UnsentTooMany)),
	}
	change := func(length int) tickets.Change {
		return tickets.Change{Ticket: tickets.Ticket{Number: 14, Trail: trail[:length]}, Added: trail[length-1 : length]}
	}
	none := func(herdr.Backend) herdr.Snapshot { return herdr.Snapshot{} }
	event, notify := ticketEvent(change(4), none)
	payload, err := eventPayload(event)
	if want := `{"destination":"/#ticket=14","herdr":"core","kind":"ticket","workspace_name":"lantern","ticket":14,"ticket_kind":"stopped"}`; !notify || err != nil || string(payload) != want {
		t.Fatalf("notice = %v %s, want %s", notify, payload, want)
	}
	if !event.selected(DefaultEventSettings()) || event.selected(EventSettings{TicketCommented: true, TicketDropped: true}) {
		t.Fatal("the wrong browsers get it")
	}
	held := ticketHold{}
	for range 2 {
		if _, allowed := held.take(event, "x", time.Now()); !allowed {
			t.Fatal("it is held back")
		}
	}
	// Another watcher that isn't woken either is no news.
	trail = append(trail, trail[3])
	if _, notify := ticketEvent(change(5), none); notify {
		t.Fatal("it is said twice")
	}
}
