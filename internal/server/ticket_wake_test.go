package server

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/luiscleto/shepherdr/internal/herdr"
	"github.com/luiscleto/shepherdr/internal/shares"
	"github.com/luiscleto/shepherdr/internal/tickets"
)

func TestWakingAWatcher(t *testing.T) {
	watcher := shares.Source{Herdr: "core", PaneID: "t5", TerminalID: "core:t5", PID: 1 << 22, Start: 7, Place: "lantern", Tab: "art", Agent: "claude-code"}
	home := func(status herdr.Status) herdr.State {
		state := herdr.State{Connection: herdr.ConnectionLive, HerdrVersion: "0.1.20"}
		if status != "" {
			state.Snapshot.Agents = []herdr.AgentInfo{{PaneID: "t5", TerminalID: "core:t5", AgentStatus: status}}
		}
		return state
	}
	notLive := home("idle")
	notLive.LastKnown = true
	old, oldWorking, oldNotLive := home("idle"), home("working"), notLive
	old.HerdrVersion, oldWorking.HerdrVersion, oldNotLive.HerdrVersion = "0.1.19", "0.1.15", "0.1.19"
	ended, changed := herdr.Status(""), herdr.StatusWorking
	waits := tickets.What("")
	for _, test := range []struct {
		name  string
		home  herdr.State
		live  func(*shares.LiveAgent) // by the fresh read, which says idle
		gone  error
		err   error
		at    *herdr.Status
		typed string // the condition, or "none" when nothing may be typed
		what  tickets.What
		why   tickets.Unsent
	}{
		{name: "idle", home: home("idle"), typed: "idle", what: tickets.Woke},
		{name: "done", home: home("done"), live: func(l *shares.LiveAgent) { l.Status = "done" }, typed: "", what: tickets.Woke},
		{name: "done, then ended", home: home("done"), live: func(l *shares.LiveAgent) { l.Status = "done" }, at: &ended, typed: "", what: tickets.WakeUnconfirmed, why: tickets.UnsentNoAgent},
		{name: "idle, then working", home: home("idle"), at: &changed, typed: "idle", what: tickets.Woke},
		{name: "working", home: home("working"), typed: "none", what: waits},
		{name: "blocked", home: home("blocked"), typed: "none", what: waits},
		{name: "error", home: home("error"), typed: "none", what: waits},
		{name: "unknown", home: home("unknown"), typed: "none", what: waits},
		{name: "working by the fresh read", home: home("idle"), live: func(l *shares.LiveAgent) { l.Status = "working" }, typed: "none", what: waits},
		{name: "blocked by the fresh read", home: home("idle"), live: func(l *shares.LiveAgent) { l.Status = "blocked" }, typed: "none", what: waits},
		{name: "without a status", home: home("idle"), live: func(l *shares.LiveAgent) { l.Status = "" }, typed: "none", what: waits},
		{name: "Home isn't live", home: notLive, typed: "none", what: waits},
		{name: "an old core", home: old, typed: "none", what: tickets.NotWoken, why: tickets.UnsentOldCore},
		{name: "an old core, working", home: oldWorking, typed: "none", what: tickets.NotWoken, why: tickets.UnsentOldCore},
		{name: "an old core that may be updating", home: oldNotLive, typed: "none", what: waits},
		{name: "replaced by an old core", home: home("idle"), err: &herdr.MutationError{Err: herdr.ErrSendTooOld}, typed: "idle", what: tickets.NotWoken, why: tickets.UnsentOldCore},
		{name: "unreadable", home: home("idle"), gone: errors.New("no core"), typed: "none", what: waits},
		{name: "closed", home: home(""), gone: shares.ErrNoTerminal, typed: "none", what: tickets.NotWoken, why: tickets.UnsentClosed},
		{name: "a shell", home: home(""), gone: shares.ErrNoAgent, typed: "none", what: tickets.NotWoken, why: tickets.UnsentNoAgent},
		{name: "another process", home: home("idle"), live: func(l *shares.LiveAgent) { l.Source.Start++ }, typed: "none", what: tickets.NotWoken, why: tickets.UnsentClosed},
		{name: "another agent", home: home("idle"), live: func(l *shares.LiveAgent) { l.Source.Agent = "codex" }, typed: "none", what: tickets.NotWoken, why: tickets.UnsentOtherAgent},
		{name: "core says it changed", home: home("idle"), err: &herdr.APIError{Code: "status_mismatch"}, typed: "idle", what: tickets.NotWoken, why: tickets.UnsentChanged},
		{name: "core says blocked", home: home("idle"), err: &herdr.APIError{Code: "blocked"}, typed: "idle", what: tickets.NotWoken, why: tickets.UnsentBlocked},
		{name: "no reply", home: home("idle"), err: &herdr.MutationError{Err: context.DeadlineExceeded, Submitted: true}, typed: "idle", what: tickets.WakeUnconfirmed},
	} {
		t.Run(test.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				store := openTickets(t)
				application := New(nil, herdr.NewProjector(nil), herdr.NewNotFollowedProjector(), nil)
				application.SetTickets(store, func(context.Context, string, string) (shares.LiveAgent, error) {
					live := shares.LiveAgent{Source: watcher, Status: "idle"}
					if test.live != nil {
						test.live(&live)
					}
					return live, test.gone
				})
				typer := &testTyper{err: test.err, at: test.at}
				application.SetTicketTyper(typer)
				title := "$(touch X)"
				if _, err := store.Agent(&watcher).Ask(tickets.Question{Title: &title, Review: true}); err != nil {
					t.Fatal(err)
				}
				if err := store.Person().SetWaking(true); err != nil {
					t.Fatal(err)
				}
				if _, err := store.Person().Comment(1, "`touch Y`", ""); err != nil {
					t.Fatal(err)
				}
				time.Sleep(10 * time.Second)
				// Looking often doesn't try again.
				for range 3 {
					for _, to := range store.DueWakes() {
						application.wake(t.Context(), test.home, to)
					}
				}
				want := ""
				if test.typed != "none" {
					want = "t5 if " + test.typed + ": " + tickets.WakeLine([]int{1})
				}
				if got := strings.Join(typer.take(), "\n---\n"); got != want {
					t.Errorf("typed %q, want %q", got, want)
				}
				ticket, _ := store.Get(1)
				last := ticket.Trail[len(ticket.Trail)-1]
				if test.what == waits {
					if last.What != tickets.Commented || !ticket.Waking(watcher) {
						t.Errorf("it doesn't wait: %s %s", last.What, last.Text)
					}
				} else if last.What != test.what || last.Text != string(test.why) || ticket.Waking(watcher) {
					t.Errorf("trail = %s %s", last.What, last.Text)
				}
			})
		})
	}
}

// Somebody types in the terminal. The wake gives up after 15 seconds, or at once
// when the person turns waking off, removes the watcher or deletes the ticket.
func TestAWakeThatHerdrHoldsBackIsGivenUp(t *testing.T) {
	for _, test := range []struct {
		name string
		stop func(*tickets.Store, shares.Source)
		what tickets.What
		why  tickets.Unsent
	}{
		{name: "time is up", what: tickets.WakeUnconfirmed},
		{name: "turned off", stop: func(store *tickets.Store, _ shares.Source) { _ = store.Person().SetWaking(false) }, what: tickets.NotWoken, why: tickets.UnsentOff},
		{name: "removed", stop: func(store *tickets.Store, watcher shares.Source) {
			_, _ = store.Person().RemoveWatcher(1, watcher.Handle())
		}, what: tickets.NotWoken, why: tickets.UnsentUnwatched},
		{name: "deleted", stop: func(store *tickets.Store, _ shares.Source) { _ = store.Person().Delete(1) }},
		{name: "stopped watching", stop: func(store *tickets.Store, watcher shares.Source) { _, _ = store.Agent(&watcher).Unwatch(1) }, what: tickets.NotWoken, why: tickets.UnsentUnwatched},
	} {
		synctest.Test(t, func(t *testing.T) {
			store := openTickets(t)
			watcher := shares.Source{Herdr: "core", PaneID: "t5", TerminalID: "core:t5", PID: 1 << 22, Start: 7, Place: "lantern", Agent: "claude-code"}
			application := New(nil, herdr.NewProjector(nil), herdr.NewNotFollowedProjector(), nil)
			application.SetTickets(store, func(context.Context, string, string) (shares.LiveAgent, error) {
				return shares.LiveAgent{Source: watcher, Status: "idle"}, nil
			})
			typer := waitingTyper{make(chan struct{})}
			application.SetTicketTyper(typer)
			title := "Good?"
			_, _ = store.Agent(&watcher).Ask(tickets.Question{Title: &title, Review: true})
			_ = store.Person().SetWaking(true)
			_, _ = store.Person().Comment(1, "Hm", "")
			started, ended := time.Now(), time.Time{}
			go func() {
				application.wake(t.Context(), herdr.State{Connection: herdr.ConnectionLive, HerdrVersion: "0.1.20"}, watcher)
				ended = time.Now()
			}()
			<-typer.started
			want := ticketSendTime
			if test.stop != nil {
				want = 2 * time.Second
				time.Sleep(want)
				test.stop(store, watcher)
			}
			time.Sleep(ticketSendTime)
			synctest.Wait()
			ticket, err := store.Get(1)
			if test.what == "" {
				if took := ended.Sub(started); took != want || err == nil {
					t.Errorf("%s: after %s, %v", test.name, took, err)
				}
				return
			}
			last := ticket.Trail[len(ticket.Trail)-1]
			if took := ended.Sub(started); took != want || last.What != test.what || last.Text != string(test.why) || ticket.Waking(watcher) {
				t.Errorf("%s: after %s, %s %s", test.name, took, last.What, last.Text)
			}
		})
	}
}

func TestOnlyThePageChangesWaking(t *testing.T) {
	store := openTickets(t)
	application := New(nil, herdr.NewProjector(nil), herdr.NewNotFollowedProjector(), nil)
	application.SetTickets(store, nil)
	post := postTicket(t, signInOffServer(t, application))
	if !application.ticketList().Waking {
		t.Fatal("the page doesn't say that it is on at first")
	}
	for _, bad := range []string{`{}`, `{"on":null}`, `{"on":"no"}`, `{"on":false,"number":1}`, `{"on":false}{}`, `[]`} {
		if code, _, _ := post("waking", bad); code != 400 || !store.Waking() {
			t.Errorf("%s = %d, on %v", bad, code, store.Waking())
		}
	}
	for _, on := range []bool{true, false, false, true} {
		body, _ := json.Marshal(map[string]bool{"on": on})
		if code, _, _ := post("waking", string(body)); code != 200 || store.Waking() != on || application.ticketList().Waking != on {
			t.Fatalf("%s = %d, on %v", body, code, store.Waking())
		}
	}
	// Nothing an agent can ask for changes it.
	service := tickets.Service{Store: store, Kept: func(string) bool { return true }}
	source := shares.Source{Herdr: "core", PaneID: "t5", TerminalID: "core:t5", PID: 1 << 22, Agent: "claude-code"}
	for _, on := range []bool{true, false} {
		if err := store.Person().SetWaking(on); err != nil {
			t.Fatal(err)
		}
		for _, request := range []string{`{"op":"waking","on":%v}`, `{"op":"wake","number":1}`, `{"op":"settings"}`, `{"op":"watch","number":1,"on":%v}`} {
			request = strings.ReplaceAll(request, "%v", strconv.FormatBool(!on))
			service.Answer(t.Context(), &source, nil, json.RawMessage(request))
			if store.Waking() != on {
				t.Fatalf("%s changed it from %v", request, on)
			}
		}
	}
}
