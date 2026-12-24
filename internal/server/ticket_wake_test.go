package server

import (
	"context"
	"encoding/json"
	"errors"
	"os"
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
		if status == "" {
			return coreHome("", "")
		}
		return coreHome("claude-code", status)
	}
	notLive := home("idle")
	notLive.LastKnown = true
	old, oldWorking, oldNotLive := home("idle"), home("working"), notLive
	old.HerdrVersion, oldWorking.HerdrVersion, oldNotLive.HerdrVersion = "0.1.19", "0.1.15", "0.1.19"
	ended, changed := herdr.Status(""), herdr.StatusWorking
	waits := tickets.What("")
	for _, test := range []struct {
		name string
		// open and started say the ticket is Open or Started, and assigned to the
		// watcher. Otherwise it is For you.
		open    bool
		started bool
		home    herdr.State
		live    func(*shares.LiveAgent) // by the fresh read, which says idle
		gone    error
		err     error
		at      *herdr.Status
		typed   string // the condition, or "none" when nothing may be typed
		what    tickets.What
		why     tickets.Unsent
	}{
		{name: "idle", home: home("idle"), typed: "idle", what: tickets.Woke},
		{name: "done", home: home("done"), live: func(l *shares.LiveAgent) { l.Status = "done" }, typed: "", what: tickets.Woke},
		{name: "done, then ended", home: home("done"), live: func(l *shares.LiveAgent) { l.Status = "done" }, at: &ended, typed: "", what: tickets.WakeUnconfirmed, why: tickets.UnsentNoAgent},
		{name: "idle, then working", home: home("idle"), at: &changed, typed: "idle", what: tickets.Woke},
		{name: "working", home: home("working"), typed: "none", what: waits},
		{name: "working on it", started: true, home: home("working"), live: func(l *shares.LiveAgent) { l.Status = "working" }, typed: "working", what: tickets.Woke},
		{name: "working on it by the fresh read", started: true, home: home("idle"), live: func(l *shares.LiveAgent) { l.Status = "working" }, typed: "working", what: tickets.Woke},
		{name: "working with it Open", open: true, home: home("working"), live: func(l *shares.LiveAgent) { l.Status = "working" }, typed: "working", what: tickets.Woke},
		{name: "blocked with it Open", open: true, home: home("blocked"), typed: "none", what: waits},
		{name: "in error with it Open", open: true, home: home("error"), typed: "none", what: waits},
		{name: "unknown with it Open", open: true, home: home("unknown"), typed: "none", what: waits},
		{name: "done with it", started: true, home: home("done"), live: func(l *shares.LiveAgent) { l.Status = "done" }, typed: "", what: tickets.Woke},
		{name: "blocked on it", started: true, home: home("blocked"), typed: "none", what: waits},
		{name: "blocked on it by the fresh read", started: true, home: home("working"), live: func(l *shares.LiveAgent) { l.Status = "blocked" }, typed: "none", what: waits},
		{name: "in error on it", started: true, home: home("error"), typed: "none", what: waits},
		{name: "unknown on it", started: true, home: home("unknown"), typed: "none", what: waits},
		{name: "working on it in an old core", started: true, home: oldWorking, typed: "none", what: tickets.NotWoken, why: tickets.UnsentOldCore},
		// Until Herdr removes the terminal, its wake waits for the same kind of agent.
		{name: "working on it, then ended", started: true, home: home("working"), gone: shares.ErrNoAgent, typed: "none", what: waits},
		{name: "working on it as another agent", started: true, home: home("working"), live: func(l *shares.LiveAgent) { l.Source.Agent = "codex"; l.Status = "working" }, typed: "none", what: waits},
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
		{name: "not in Home", home: herdr.State{Connection: herdr.ConnectionLive, HasHome: true, HerdrVersion: "0.1.20", Snapshot: herdr.Snapshot{CoreID: "core"}}, gone: shares.ErrNoTerminal, typed: "none", what: waits},
		{name: "not there by the fresh read", home: home("idle"), gone: shares.ErrNoTerminal, typed: "none", what: waits},
		{name: "a shell", home: home(""), gone: shares.ErrNoAgent, typed: "none", what: waits},
		{name: "a shell by the fresh read", home: home("idle"), gone: shares.ErrNoAgent, typed: "none", what: waits},
		{name: "another agent in Home", home: coreHome("codex", "idle"), live: func(l *shares.LiveAgent) { l.Source.Agent, l.Source.Start = "codex", 8 }, typed: "none", what: waits},
		{name: "another agent", home: home("idle"), live: func(l *shares.LiveAgent) { l.Source.Agent = "codex" }, typed: "none", what: waits},
		{name: "another agent after a restart", home: home("idle"), live: func(l *shares.LiveAgent) { l.Source.Agent, l.Source.PID = "codex", 9 }, typed: "none", what: waits},
		// Herdr Core keeps a terminal's ID through restarts, so the same kind of
		// agent there is the same terminal, in its new process.
		{name: "the same agent after a restart", home: home("idle"), live: func(l *shares.LiveAgent) { l.Source.PID, l.Source.Start = 9, 8 }, typed: "idle", what: tickets.Woke},
		{name: "another core with the same address", home: home("idle"), live: func(l *shares.LiveAgent) { l.Source.TerminalID, l.Source.PID = "other:t5", 9 }, typed: "none", what: waits},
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
				if test.open || test.started {
					_, _ = store.Person().Answer(1, 1, tickets.Answer{Kind: tickets.Changes, Note: "Hm"}, "")
					if _, err := store.Agent(&watcher).Take(1); err != nil {
						t.Fatal(err)
					}
				}
				if test.started {
					if _, err := store.Agent(&watcher).Start(1); err != nil {
						t.Fatal(err)
					}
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

// The page says that a wake waits, unless it is about to be typed into the
// ticket's working assignee.
func TestTheRowOfAWatcherThatIsAboutToBeWoken(t *testing.T) {
	// Its process must be running, so it is this one.
	herdrs := shares.Herdrs{Core: func(context.Context, string) (shares.Terminal, bool, error) {
		return shares.Terminal{PID: os.Getpid(), PaneID: "t5", TerminalID: "core:t5", Place: "lantern", Agent: "claude-code"}, true, nil
	}}
	agent, err := herdrs.AgentTerminal(t.Context(), "core", "t5")
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		status                    string
		started, watching, recent bool
		waits                     bool
	}{
		{status: "working", started: true},
		{status: "working", started: true, recent: true, waits: true},
		{status: "working"},
		{status: "working", recent: true, waits: true},
		{status: "working", watching: true, waits: true},
		{status: "blocked", waits: true},
		{status: "blocked", started: true, waits: true},
	} {
		store := openTickets(t)
		application := New(nil, herdr.NewProjector(nil), liveCore(t, "0.1.20", test.status), nil)
		application.SetTickets(store, nil)
		application.SetTicketTyper(&testTyper{})
		task := tickets.NewTask{Title: "Fix", Terminal: &agent.Source}
		if test.watching {
			task.Terminal = nil
		}
		if _, err := store.Person().New(task); err != nil {
			t.Fatal(err)
		}
		if test.watching {
			if _, err := store.Agent(&agent.Source).Watch(1); err != nil {
				t.Fatal(err)
			}
		}
		if test.started {
			if _, err := store.Agent(&agent.Source).Start(1); err != nil {
				t.Fatal(err)
			}
		}
		for range map[bool]int{false: 1, true: 2}[test.recent] {
			if waker := store.StartWake(agent.Source, true); waker != nil {
				store.EndWake(waker, tickets.Sent, "")
			}
			if _, err := store.Person().Comment(1, "Hm", ""); err != nil {
				t.Fatal(err)
			}
		}
		if watchers := application.ticketList().Tickets[0].Watchers; len(watchers) != 1 || watchers[0].Waiting != test.waits || !watchers[0].Wakes {
			t.Errorf("%+v: watchers %+v", test, watchers)
		}
	}
}

// Somebody types in the terminal. The wake gives up after 15 seconds, or at once
// when the person turns waking off, removes the watcher, assigns its ticket to
// someone else or deletes it.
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
			_, _ = store.Person().RemoveWatcher(1, tickets.Handle(watcher))
		}, what: tickets.NotWoken, why: tickets.UnsentUnwatched},
		{name: "deleted", stop: func(store *tickets.Store, _ shares.Source) { _ = store.Person().Delete(1) }},
		{name: "assigned to someone else", stop: func(store *tickets.Store, watcher shares.Source) {
			_, _ = store.Agent(&watcher).Take(1)
			_, _ = store.Person().AssignToMe(1)
		}, what: tickets.NotWoken, why: tickets.UnsentReassigned},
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
				application.wake(t.Context(), coreHome("claude-code", "idle"), watcher)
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
	service := tickets.Service{Store: store}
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

// coreHome is a live Home of Herdr Core 0.1.20, whose ID is core, with its terminal
// t5 and, unless agent is empty, that kind of agent there at status.
func coreHome(agent string, status herdr.Status) herdr.State {
	state := herdr.State{Connection: herdr.ConnectionLive, HasHome: true, HerdrVersion: "0.1.20"}
	state.Snapshot.CoreID = "core"
	state.Snapshot.Panes = []herdr.PaneInfo{{PaneID: "t5", TerminalID: "core:t5", WorkspaceID: "lantern"}}
	terminal := herdr.Terminal{PaneID: "t5", TerminalID: "core:t5"}
	if agent != "" {
		terminal.Agent = &herdr.Agent{Kind: agent, Name: agent, Status: status}
		state.Snapshot.Agents = []herdr.AgentInfo{{PaneID: "t5", TerminalID: "core:t5", AgentStatus: status}}
	}
	state.Home.Workspaces = []herdr.Workspace{{ID: "lantern", Label: "lantern", Tabs: []herdr.Tab{{Terminals: []herdr.Terminal{terminal}}}}}
	return state
}
