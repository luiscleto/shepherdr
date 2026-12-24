package server

import (
	"context"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/luiscleto/shepherdr/internal/herdr"
	"github.com/luiscleto/shepherdr/internal/shares"
	"github.com/luiscleto/shepherdr/internal/tickets"
)

// A Send that typed nothing is followed by the usual notice to the terminal that
// asked, once its agent is idle or done, and only there. After Couldn't confirm
// nothing more is typed there for the answer. The answer is never typed again.
func TestAFailedSendWakesTheAgentThatAsked(t *testing.T) {
	asker := shares.Source{Herdr: "core", PaneID: "t5", TerminalID: "core:t5", PID: 1 << 22, Start: 7, Place: "lantern", Tab: "art", Agent: "claude-code"}
	creator := shares.Source{Herdr: "core", PaneID: "t6", TerminalID: "core:t6", PID: 1 << 21, Start: 7, Place: "lantern", Tab: "engine", Agent: "claude-code"}
	day, approved := tickets.Answer{Kind: tickets.Choice, Option: "A. Day"}, tickets.Answer{Kind: tickets.Approved}
	// Each asks ticket 1 from asker, and says how to answer it.
	kinds := map[string]func(*testing.T, *tickets.Store) (revision int, answer tickets.Answer){
		"a decision": func(t *testing.T, store *tickets.Store) (int, tickets.Answer) {
			title := "Which?"
			if _, err := store.Agent(&asker).Ask(tickets.Question{Title: &title, Options: []string{"A. Day", "B. Night"}}); err != nil {
				t.Fatal(err)
			}
			return 1, day
		},
		"a review": func(t *testing.T, store *tickets.Store) (int, tickets.Answer) {
			title := "Good?"
			if _, err := store.Agent(&asker).Ask(tickets.Question{Title: &title, Review: true}); err != nil {
				t.Fatal(err)
			}
			return 1, tickets.Answer{Kind: tickets.Changes, Note: "Louder"}
		},
		"a task's review": func(t *testing.T, store *tickets.Store) (int, tickets.Answer) {
			title, look := "Draw", "Look at the sail."
			if _, err := store.Agent(&creator).New(tickets.Question{Title: &title}, tickets.ForNobody); err != nil {
				t.Fatal(err)
			}
			for _, step := range []func(int) (tickets.Ticket, error){store.Agent(&asker).Take, store.Agent(&asker).Start} {
				if _, err := step(1); err != nil {
					t.Fatal(err)
				}
			}
			if _, err := store.Agent(&asker).AskAgain(1, tickets.Question{Review: true, Body: &look}); err != nil {
				t.Fatal(err)
			}
			return 2, approved
		},
	}
	for name, ask := range kinds {
		for _, test := range []struct {
			name string
			// status is the asker's when the person taps Send.
			status herdr.Status
			err    error
			off    bool
			what   tickets.What
			woken  bool
		}{
			{name: "not sent", status: herdr.StatusBlocked, what: tickets.NotSent, woken: true},
			{name: "refused by core", status: herdr.StatusIdle, err: &herdr.APIError{Code: "blocked"}, what: tickets.NotSent, woken: true},
			{name: "couldn't confirm", status: herdr.StatusIdle, err: &herdr.MutationError{Err: context.DeadlineExceeded, Submitted: true}, what: tickets.Unconfirmed},
			{name: "not sent with waking off", status: herdr.StatusBlocked, off: true, what: tickets.NotSent},
		} {
			t.Run(name+", "+test.name, func(t *testing.T) {
				synctest.Test(t, func(t *testing.T) {
					store := openTickets(t)
					application := New(nil, herdr.NewProjector(nil), herdr.NewNotFollowedProjector(), nil)
					var mu sync.Mutex
					status := test.status
					application.SetTickets(store, func(_ context.Context, _ string, pane string) (shares.LiveAgent, error) {
						mu.Lock()
						defer mu.Unlock()
						if pane == creator.PaneID {
							return shares.LiveAgent{Source: creator, Status: "working"}, nil
						}
						return shares.LiveAgent{Source: asker, Status: string(status)}, nil
					})
					typer := &testTyper{err: test.err}
					application.SetTicketTyper(typer)
					revision, answer := ask(t, store)
					if test.off {
						if err := store.Person().SetWaking(false); err != nil {
							t.Fatal(err)
						}
					}
					text := tickets.AnswerText(1, answer)
					request := ticketRequest{Number: 1, Revision: revision, Answer: answer.Kind, Option: answer.Option, Text: answer.Note,
						Send: &ticketSend{Source: tickets.Handle(asker), Text: text}}
					request.now = application.nowTyped(t.Context(), 1)
					if _, err := application.answerTicket(request); err != nil {
						t.Fatal(err)
					}
					synctest.Wait()
					ticket, _ := store.Get(1)
					if delivery := ticket.Delivery(); delivery == nil || delivery.Result != test.what {
						t.Fatalf("delivery = %+v", delivery)
					}
					typed := typer.take()
					if test.err == nil && len(typed) != 0 || test.err != nil && (len(typed) != 1 || typed[0] != "t5 if idle: "+text) {
						t.Fatalf("Send typed %q", typed)
					}
					typer.err = nil
					// wakes looks as RunWakes does, often, while the asker is at a status.
					wakes := func(now herdr.Status) []string {
						mu.Lock()
						status = now
						mu.Unlock()
						time.Sleep(time.Minute)
						for range 3 {
							for _, to := range store.DueWakes() {
								application.wake(t.Context(), coreHome("claude-code", now), to)
							}
						}
						var lines []string
						for _, line := range typer.take() {
							if strings.HasPrefix(line, "t5 ") {
								lines = append(lines, line)
							}
						}
						return lines
					}
					for _, now := range []herdr.Status{herdr.StatusBlocked, herdr.StatusWorking, herdr.StatusError, herdr.StatusUnknown} {
						if lines := wakes(now); len(lines) != 0 {
							t.Fatalf("typed while %s: %q", now, lines)
						}
					}
					want := []string{}
					if test.woken {
						want = []string{"t5 if idle: " + tickets.WakeLine([]int{1})}
					}
					if lines := wakes(herdr.StatusIdle); strings.Join(lines, "\n") != strings.Join(want, "\n") {
						t.Fatalf("typed once idle: %q, want %q", lines, want)
					}
					// No second notice, at any status, and never the answer again.
					for _, now := range []herdr.Status{herdr.StatusIdle, herdr.StatusDone, herdr.StatusIdle} {
						if lines := wakes(now); len(lines) != 0 {
							t.Fatalf("typed again while %s: %q", now, lines)
						}
					}
					ticket, _ = store.Get(1)
					woke := 0
					for _, entry := range ticket.Trail {
						if entry.What == tickets.Woke && entry.Whom != nil && *entry.Whom.Terminal == asker {
							woke++
							if !entry.ByPerson {
								t.Errorf("the wake counts as an agent's: %+v", entry)
							}
						}
					}
					if woke != len(want) || ticket.Waking(asker) {
						t.Fatalf("trail woke the asker %d times, and it waits: %v", woke, ticket.Waking(asker))
					}
				})
			})
		}
	}
}

// Done takes the notice too, without a condition, as for any wake.
func TestAFailedSendWakesADoneAsker(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		asker := shares.Source{Herdr: "core", PaneID: "t5", TerminalID: "core:t5", PID: 1 << 22, Start: 7, Place: "lantern", Tab: "art", Agent: "claude-code"}
		store := openTickets(t)
		application := New(nil, herdr.NewProjector(nil), herdr.NewNotFollowedProjector(), nil)
		var mu sync.Mutex
		status := "error"
		application.SetTickets(store, func(context.Context, string, string) (shares.LiveAgent, error) {
			mu.Lock()
			defer mu.Unlock()
			return shares.LiveAgent{Source: asker, Status: status}, nil
		})
		typer := &testTyper{}
		application.SetTicketTyper(typer)
		title := "Which?"
		if _, err := store.Agent(&asker).Ask(tickets.Question{Title: &title, Options: []string{"A. Day", "B. Night"}}); err != nil {
			t.Fatal(err)
		}
		day := tickets.Answer{Kind: tickets.Choice, Option: "A. Day"}
		request := ticketRequest{Number: 1, Revision: 1, Answer: day.Kind, Option: day.Option,
			Send: &ticketSend{Source: tickets.Handle(asker), Text: tickets.AnswerText(1, day)}}
		request.now = application.nowTyped(t.Context(), 1)
		if _, err := application.answerTicket(request); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		if ticket, _ := store.Get(1); ticket.Delivery().Result != tickets.NotSent || ticket.Delivery().Why != tickets.UnsentError {
			t.Fatalf("delivery = %+v", ticket.Delivery())
		}
		mu.Lock()
		status = "done"
		mu.Unlock()
		time.Sleep(time.Minute)
		for _, to := range store.DueWakes() {
			application.wake(t.Context(), coreHome("claude-code", herdr.StatusDone), to)
		}
		if typed := typer.take(); len(typed) != 1 || typed[0] != "t5 if : "+tickets.WakeLine([]int{1}) {
			t.Fatalf("typed %q", typed)
		}
	})
}
