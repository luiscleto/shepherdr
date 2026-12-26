package server

// The bench runs a history: a list of steps, each with everything that Herdr and
// the machine show at that moment, through the parts of today's Shepherdr that
// tickets go through. blood/tickets/check runs the same steps and compares.

import (
	"bytes"
	"cmp"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/luiscleto/shepherdr/internal/herdr"
	"github.com/luiscleto/shepherdr/internal/shares"
	"github.com/luiscleto/shepherdr/internal/tickets"
	"github.com/luiscleto/shepherdr/internal/uploads"
)

// benchStep is one step. Only the fields of its Do are set.
type benchStep struct {
	Do string `json:"do"`
	// At is the time, in nanoseconds since 1970.
	At int64 `json:"at"`
	// Who runs a command, nil for Outside Herdr, and the space it is in.
	Who   *shares.Source `json:"who,omitempty"`
	Space *benchSpace    `json:"space,omitempty"`
	// Name is a page's route, or the way a text was typed.
	Name string `json:"name,omitempty"`
	// Raw is a request, in the file as text when it is UTF-8. A long run in it is
	// written once, with how often it comes.
	Raw    []byte       `json:"-"`
	Text   string       `json:"text,omitempty"`
	Bytes  []byte       `json:"bytes,omitempty"`
	Run    string       `json:"run,omitempty"`
	Times  int          `json:"times,omitempty"`
	Rest   string       `json:"rest,omitempty"`
	Number int          `json:"number,omitempty"`
	IDs    []string     `json:"ids,omitempty"`
	File   *benchShared `json:"file,omitempty"`
	World  *benchWorld  `json:"-"`
	Facts  changedWorld `json:"world,omitempty"`
	Files  []benchFile  `json:"files,omitempty"`
}

type benchShared struct {
	ID   string         `json:"id"`
	Name string         `json:"name"`
	Size int64          `json:"size"`
	From *shares.Source `json:"from,omitempty"`
}

// benchFile is what somebody else puts in the folder while Shepherdr is stopped.
type benchFile struct {
	Name string `json:"name"`
	// Kind is file, link, twin (a second name for the file), folder or gone.
	Kind string `json:"kind"`
	Data []byte `json:"data,omitempty"`
	Mode uint32 `json:"mode,omitempty"`
}

type benchPane struct {
	Space  string `json:"space"`
	Pane   string `json:"pane_id"`
	ID     string `json:"terminal_id"`
	Agent  string `json:"agent,omitempty"`
	Status string `json:"status,omitempty"`
}

type benchHerdr struct {
	Live  bool        `json:"live"`
	ID    string      `json:"id,omitempty"`
	Old   bool        `json:"old,omitempty"`
	Panes []benchPane `json:"panes"`
}

type benchSpace struct {
	Herdr      string      `json:"herdr"`
	ID         string      `json:"id"`
	Name       string      `json:"name"`
	Connection *uint64     `json:"connection,omitempty"`
	Terminals  []string    `json:"terminals,omitempty"`
	Parent     *benchSpace `json:"parent,omitempty"`
}

type benchLive struct {
	// Gone is no_terminal, empty or unread when no agent is there.
	Gone     string         `json:"gone,omitempty"`
	Terminal *shares.Source `json:"terminal,omitempty"`
	Space    *benchSpace    `json:"space,omitempty"`
	Status   string         `json:"status,omitempty"`
	Name     string         `json:"name,omitempty"`
}

type benchFresh struct {
	Herdr string    `json:"herdr"`
	ID    string    `json:"id"`
	Live  benchLive `json:"live"`
}

// benchFound says which Herdr's fresh read an ID alone comes to, or why to none.
type benchFound struct {
	ID    string `json:"id"`
	Herdr string `json:"herdr,omitempty"`
	Gone  string `json:"gone,omitempty"`
}

type benchSeen struct {
	Herdr      string       `json:"herdr"`
	Connection uint64       `json:"connection"`
	Every      bool         `json:"every"`
	Spaces     []benchSpace `json:"spaces"`
}

type benchProcess struct {
	PID   int    `json:"pid"`
	Start uint64 `json:"start"`
}

// changedWorld is a world as the file has it: only what isn't as in the last one.
type changedWorld map[string]json.RawMessage

func (b *bench) changed(world *benchWorld) changedWorld {
	data, err := json.Marshal(world)
	if err != nil {
		b.t.Fatal(err)
	}
	fields := changedWorld{}
	if err := json.Unmarshal(data, &fields); err != nil {
		b.t.Fatal(err)
	}
	out := changedWorld{}
	for name, value := range fields {
		if name == "seen" || !bytes.Equal(b.lastWorld[name], value) {
			out[name] = value
		}
	}
	b.lastWorld = fields
	return out
}

// benchWorld is everything outside tickets. What Home and a fresh read say can
// differ, as Home is a little behind.
type benchWorld struct {
	Core    benchHerdr `json:"core"`
	TUI     benchHerdr `json:"tui"`
	CanType bool       `json:"can_type"`
	// Fresh is each terminal by a fresh read of its Herdr, and Found by an ID alone.
	// Any other ID isn't there.
	Fresh     []benchFresh   `json:"fresh"`
	Found     []benchFound   `json:"found"`
	Reached   bool           `json:"reached"`
	Agents    []benchLive    `json:"agents"`
	Processes []benchProcess `json:"processes"`
	// Seen are the Homes that were just published.
	Seen []benchSeen `json:"seen,omitempty"`
}

func spaceFact(space *shares.Space) *benchSpace {
	if space == nil {
		return nil
	}
	return &benchSpace{Herdr: space.Herdr, ID: space.ID, Name: space.Name, Connection: space.Connection, Terminals: space.Terminals, Parent: spaceFact(space.Parent)}
}

func (fact *benchSpace) space() *shares.Space {
	if fact == nil {
		return nil
	}
	return &shares.Space{Herdr: fact.Herdr, ID: fact.ID, Name: fact.Name, Connection: fact.Connection, Terminals: fact.Terminals, Parent: fact.Parent.space()}
}

func liveFact(live shares.LiveAgent, err error) benchLive {
	switch {
	case errors.Is(err, shares.ErrNoTerminal):
		return benchLive{Gone: "no_terminal"}
	case errors.Is(err, shares.ErrNoAgent):
		return benchLive{Gone: "empty"}
	case err != nil:
		return benchLive{Gone: "unread"}
	}
	source := live.Source
	return benchLive{Terminal: &source, Space: spaceFact(live.Space), Status: live.Status, Name: live.Name}
}

// stepRandom is the random bytes of one step: SHA-256 of the seed, the step, the
// draw and the block. Every step starts anew, so what other parts draw doesn't
// matter.
type stepRandom struct {
	mu         sync.Mutex
	seed       string
	step, draw uint64
}

func (r *stepRandom) Read(out []byte) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for at, block := 0, uint64(0); at < len(out); block++ {
		sum := sha256.Sum256(fmt.Appendf(nil, "%s/%d/%d/%d", r.seed, r.step, r.draw, block))
		at += copy(out[at:], sum[:])
	}
	r.draw++
	return len(out), nil
}

// heldText is one text in Herdr Core's hands until the history says how it went.
type heldText struct {
	ctx    context.Context
	answer chan typedResult
}

type typedResult struct {
	status herdr.Status
	err    error
}

type bench struct {
	t      *testing.T
	random *stepRandom
	folder string
	opened int
	step   int

	// What Shepherdr has now.
	store         *tickets.Store
	server        *Server
	service       tickets.Service
	handler       http.Handler
	tui, core     *herdr.Projector
	shared        *shares.Store
	world         *benchWorld
	tuiNow        herdr.State
	coreNow       herdr.State
	mu            sync.Mutex
	held          []*heldText
	busy          map[string]bool
	notes         []string
	waits         map[int]string
	waiting       int
	stopWaits     context.CancelFunc
	waitContext   context.Context
	isOverlooking bool
	lastWorld     changedWorld
	saved         delivery
}

const benchPort = "13560"

func newBench(t *testing.T, seed string) *bench {
	b := &bench{t: t, random: &stepRandom{seed: seed}, folder: filepath.Join(t.TempDir(), "0", "tickets"), world: &benchWorld{}, busy: map[string]bool{}, waits: map[int]string{}}
	real := rand.Reader
	rand.Reader = b.random
	t.Cleanup(func() { rand.Reader = real })
	if err := os.MkdirAll(filepath.Dir(b.folder), 0o700); err != nil {
		t.Fatal(err)
	}
	shared, err := shares.Open(filepath.Join(t.TempDir(), "shared"), uploads.Limit{Bytes: 1 << 30}, uploads.Limit{Bytes: 1 << 30}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	b.shared = shared
	t.Cleanup(func() { shared.Close() })
	return b
}

func (b *bench) note(format string, values ...any) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if !b.isOverlooking {
		b.notes = append(b.notes, fmt.Sprintf(format, values...))
	}
}

// namedText are Go's own names for kinds of text, which ours calls string.
var namedText = regexp.MustCompile(`of type tickets\.(WhoKind|State|Kind|What|AnswerKind|Why|Unsent)\b`)

// unfinished are the random names of files that are being written.
var unfinished = regexp.MustCompile(`\.ticket-\d+`)

// Enabled and the rest make the bench today's log.
type benchLog struct{ b *bench }

func (l benchLog) Enabled(context.Context, slog.Level) bool { return true }
func (l benchLog) WithAttrs([]slog.Attr) slog.Handler       { return l }
func (l benchLog) WithGroup(string) slog.Handler            { return l }
func (l benchLog) Handle(_ context.Context, record slog.Record) error {
	line := "log " + record.Level.String() + " " + record.Message
	record.Attrs(func(attribute slog.Attr) bool {
		line += fmt.Sprintf(" %s=%v", attribute.Key, attribute.Value)
		return true
	})
	line = strings.ReplaceAll(namedText.ReplaceAllString(line, "of type string"), l.b.folder, "FOLDER")
	l.b.note("%s", unfinished.ReplaceAllString(line, ".ticket-"))
	return nil
}

// Send makes the bench Herdr Core for what is typed.
func (b *bench) Send(ctx context.Context, address, text string, onlyIf herdr.Status) (herdr.Status, error) {
	b.note("typing into %s if %q: %s", address, string(onlyIf), text)
	held := &heldText{ctx: ctx, answer: make(chan typedResult)}
	b.mu.Lock()
	b.held = append(b.held, held)
	b.mu.Unlock()
	result := <-held.answer
	return result.status, result.err
}

// typedWays are how typing can go, by the word a step has.
var typedWays = map[string]error{
	"cancelled":       &herdr.APIError{Code: herdr.SendCancelled},
	"blocked":         &herdr.APIError{Code: "blocked"},
	"not_found":       &herdr.APIError{Code: "not_found"},
	"status_mismatch": &herdr.APIError{Code: "status_mismatch"},
	"strange":         &herdr.APIError{Code: "strange"},
	"unsupported":     herdr.ErrSendUnsupported,
	"old":             herdr.ErrSendTooOld,
	"unreachable":     errors.New("no core"),
}

// release lets the text at index go, in the way a step says.
func (b *bench) release(index int, way string) {
	b.mu.Lock()
	held := b.held[index]
	b.held = slices.Delete(b.held, index, index+1)
	b.mu.Unlock()
	if status, typed := strings.CutPrefix(way, "typed "); typed {
		held.answer <- typedResult{status: herdr.Status(status)}
	} else {
		held.answer <- typedResult{err: typedWays[way]}
	}
	synctest.Wait()
}

// settle gives up the texts that were stopped or held for too long, oldest first.
func (b *bench) settle() {
	synctest.Wait()
	for {
		index := slices.IndexFunc(b.held, func(held *heldText) bool { return held.ctx.Err() != nil })
		if index < 0 {
			return
		}
		b.release(index, "cancelled")
	}
}

// open starts another Shepherdr on the folder, as main does.
func (b *bench) open() string {
	logger := slog.New(benchLog{b})
	store, err := tickets.OpenStore(b.folder, logger)
	if err != nil {
		b.store = nil
		return "not opened: " + strings.ReplaceAll(err.Error(), b.folder, "FOLDER")
	}
	b.store = store
	b.tui, b.core = herdr.NewProjector(nil), herdr.NewNotFollowedProjector()
	b.server = New(nil, b.tui, b.core, nil)
	b.server.epoch = "epoch"
	b.server.SetShares(b.shared)
	store.Observe(func(change tickets.Change) {
		b.note("saved #%d from %d", change.Ticket.Number, len(change.Ticket.Trail)-len(change.Added))
	})
	herdrs := shares.Herdrs{TUI: b.lookup("tui"), Core: b.lookup("core")}
	b.server.SetTickets(store, herdrs.AgentTerminal)
	b.service = tickets.Service{Store: store, File: b.shared.Get, Terminal: herdrs.AgentByID, Terminals: b.server.AgentTerminals}
	b.server.ConfigureSignInOff(benchPort, nil)
	b.handler = b.server.Handler()
	b.waitContext, b.stopWaits = context.WithCancel(context.Background())
	b.busy = map[string]bool{}
	b.show()
	return "opened"
}

// lookup answers from the world, as a fresh read of that Herdr would.
func (b *bench) lookup(name string) shares.Lookup {
	return func(_ context.Context, claimed string) (shares.Terminal, bool, error) {
		for _, fresh := range b.world.Fresh {
			if fresh.Herdr != name || fresh.ID != claimed {
				continue
			}
			switch fresh.Live.Gone {
			case "no_terminal":
				return shares.Terminal{}, false, nil
			case "empty":
				return shares.Terminal{PaneID: claimed, PID: 0}, true, nil
			case "unread":
				return shares.Terminal{}, false, errors.New("no answer")
			}
			source := fresh.Live.Terminal
			return shares.Terminal{PID: source.PID, PaneID: source.PaneID, TerminalID: source.TerminalID, Place: source.Place, Tab: source.Tab, Agent: source.Agent,
				Status: fresh.Live.Status, Space: fresh.Live.Space.space()}, true, nil
		}
		return shares.Terminal{}, false, nil
	}
}

// show gives Shepherdr the Homes and processes there are now.
func (b *bench) show() {
	running := map[int]uint64{}
	for _, process := range b.world.Processes {
		running[process.PID] = process.Start
	}
	shares.SetProcesses(running)
	if b.store == nil {
		return
	}
	b.tui.SetState(b.tuiNow)
	b.core.SetState(b.coreNow)
	b.server.ticketTyper = nil
	if b.world.CanType {
		b.server.ticketTyper = b
	}
}

// close stops Shepherdr. Texts on their way and waiting commands end with it, as
// when it is killed: the next one gets the folder as it is now.
func (b *bench) close() {
	if b.store == nil {
		return
	}
	next := filepath.Join(filepath.Dir(filepath.Dir(b.folder)), fmt.Sprint(b.opened+1), "tickets")
	b.opened++
	if err := os.MkdirAll(filepath.Dir(next), 0o700); err != nil {
		b.t.Fatal(err)
	}
	copyFolder(b.t, b.folder, next)
	b.mu.Lock()
	b.isOverlooking = true
	b.mu.Unlock()
	b.stopWaits()
	synctest.Wait()
	for len(b.held) > 0 {
		b.release(0, "cancelled")
	}
	b.store.Close()
	b.store, b.folder = nil, next
	b.mu.Lock()
	b.isOverlooking, b.waits = false, map[int]string{}
	b.mu.Unlock()
}

func copyFolder(t *testing.T, from, to string) {
	fail := func(err error) {
		if err != nil {
			t.Fatal(err)
		}
	}
	info, err := os.Lstat(from)
	if errors.Is(err, os.ErrNotExist) {
		return
	}
	fail(err)
	fail(os.Mkdir(to, 0o700))
	entries, err := os.ReadDir(from)
	fail(err)
	for _, entry := range entries {
		old, new := filepath.Join(from, entry.Name()), filepath.Join(to, entry.Name())
		switch {
		case entry.Type()&os.ModeSymlink != 0:
			target, err := os.Readlink(old)
			fail(err)
			fail(os.Symlink(target, new))
		case entry.IsDir():
			fail(os.Mkdir(new, 0o700))
		default:
			about, err := entry.Info()
			fail(err)
			fail(os.Chmod(old, about.Mode()|0o400))
			data, err := os.ReadFile(old)
			fail(err)
			fail(os.WriteFile(new, data, 0o600))
			fail(os.Chmod(new, about.Mode().Perm()))
			if strings.HasPrefix(entry.Name(), "twin-") {
				continue
			}
			if _, err := os.Lstat(filepath.Join(from, "twin-"+entry.Name())); err == nil {
				fail(os.Link(new, filepath.Join(to, "twin-"+entry.Name())))
			}
		}
	}
	fail(os.Chmod(to, info.Mode().Perm()))
}

// change does what somebody else did to the folder.
func (b *bench) change(files []benchFile) {
	fail := func(err error) {
		if err != nil {
			b.t.Fatal(err)
		}
	}
	fail(os.MkdirAll(b.folder, 0o700))
	fail(os.Chmod(b.folder, 0o700))
	for _, file := range files {
		path := filepath.Join(b.folder, file.Name)
		if file.Name == "." {
			fail(os.Chmod(b.folder, os.FileMode(file.Mode)))
			continue
		}
		if file.Kind != "twin" {
			fail(os.RemoveAll(path))
			fail(os.RemoveAll(filepath.Join(b.folder, "twin-"+file.Name)))
		}
		switch file.Kind {
		case "file":
			fail(os.WriteFile(path, file.Data, 0o600))
			fail(os.Chmod(path, os.FileMode(file.Mode)))
		case "link":
			fail(os.Symlink(string(file.Data), path))
		case "twin":
			fail(os.RemoveAll(filepath.Join(b.folder, "twin-"+file.Name)))
			fail(os.Link(path, filepath.Join(b.folder, "twin-"+file.Name)))
		case "folder":
			fail(os.Mkdir(path, 0o700))
		}
	}
}

// look is every file in the folder: its name, kind, mode and a digest.
func (b *bench) look() string {
	entries, err := os.ReadDir(b.folder)
	if err != nil {
		return "no folder"
	}
	var out strings.Builder
	for _, entry := range entries {
		info, err := entry.Info()
		if err != nil {
			b.t.Fatal(err)
		}
		size, digest := "-", "-"
		if info.Mode().IsRegular() {
			size = strconv.FormatInt(info.Size(), 10)
			if data, err := os.ReadFile(filepath.Join(b.folder, entry.Name())); err == nil {
				digest = short(data)
			}
		}
		fmt.Fprintf(&out, "%s %o %s %s\n", entry.Name(), info.Mode().Perm(), size, digest)
	}
	return strings.TrimSuffix(out.String(), "\n")
}

func short(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:8])
}

func (b *bench) request(method, path string, body []byte) string {
	request := httptest.NewRequest(method, "http://127.0.0.1:"+benchPort+path, bytes.NewReader(body))
	request.Header.Set("Origin", "http://127.0.0.1:"+benchPort)
	if method == http.MethodPost {
		request.Header.Set("Content-Type", "application/json")
	}
	recorder := httptest.NewRecorder()
	b.handler.ServeHTTP(recorder, request)
	return fmt.Sprintf("%d %s", recorder.Code, recorder.Body.String())
}

// run does one step and returns everything it did that anybody can see.
func (b *bench) run(step benchStep) string {
	if wait := time.Until(time.Unix(0, step.At)); wait > 0 {
		time.Sleep(wait)
	}
	b.step++
	b.random.mu.Lock()
	b.random.step, b.random.draw = uint64(b.step), 0
	b.random.mu.Unlock()
	b.notes = nil
	var changed <-chan struct{}
	if b.store != nil {
		changed = b.store.Changed()
	}
	b.settle()
	answer := b.do(step)
	b.settle()
	if b.store != nil && step.Do != "open" {
		select {
		case <-changed:
			b.note("changed")
		default:
		}
	}
	out := append([]string{answer}, b.notes...)
	for _, id := range slices.Sorted(func(yield func(int) bool) {
		for id := range b.waits {
			if !yield(id) {
				return
			}
		}
	}) {
		if b.waits[id] != "" {
			out = append(out, fmt.Sprintf("wait %d: %s", id, b.waits[id]))
			delete(b.waits, id)
		}
	}
	return strings.Join(out, "\n")
}

func (b *bench) do(step benchStep) string {
	switch step.Do {
	case "open":
		return b.open()
	case "close":
		b.close()
		return ""
	case "files":
		b.change(step.Files)
		return ""
	case "look":
		return b.look()
	case "shared":
		return ""
	case "unshared":
		if _, _, err := b.shared.Delete(step.IDs); err != nil {
			b.t.Fatal(err)
		}
		return ""
	case "world":
		b.world = step.World
		b.show()
		if b.store != nil {
			for _, seen := range step.World.Seen {
				see := b.store.SeeSomeSpaces
				if seen.Every {
					see = b.store.SeeSpaces
				}
				spaces := []shares.Space{}
				for _, space := range seen.Spaces {
					spaces = append(spaces, *space.space())
				}
				see(seen.Herdr, seen.Connection, spaces)
			}
		}
		return ""
	}
	if b.store == nil {
		return "stopped"
	}
	switch step.Do {
	case "ask":
		return b.ask(step)
	case "page":
		return b.request(http.MethodPost, ticketsPath+step.Name, step.Raw)
	case "show":
		return b.request(http.MethodGet, ticketsPath+strconv.Itoa(step.Number), nil)
	case "list":
		data, err := json.Marshal(b.server.ticketList())
		if err != nil {
			b.t.Fatal(err)
		}
		return string(data)
	case "link":
		err := b.service.CanLink(step.Number)
		if err == nil {
			err = b.service.Link(step.Number, step.Who, shares.Record{ID: step.File.ID, Name: step.File.Name, Size: step.File.Size, Source: step.File.From})
		}
		if err != nil {
			return err.Error()
		}
		return "linked"
	case "links":
		var linked []string
		b.store.WithOpenLinks(step.IDs, func(found []string) { linked = found })
		return strings.Join(linked, " ")
	case "closed":
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		b.store.Run(ctx)
		// Today's order is that of a map: another one each time.
		slices.SortStableFunc(b.notes, func(x, y string) int {
			var first, second int
			fmt.Sscanf(x, "saved #%d", &first)
			fmt.Sscanf(y, "saved #%d", &second)
			return cmp.Compare(first, second)
		})
		return ""
	case "wakes":
		b.wakes()
		return ""
	case "save":
		return b.save(step)
	case "start":
		// What was saved to send, a while later than a tap has it.
		what, why := tickets.NotSent, tickets.UnsentSignedOut
		if step.Name == "" {
			send := b.store.StartSend(context.Background(), b.saved.number, b.saved.of)
			if send == nil {
				return "nothing to type"
			}
			b.store.EndSend(send, tickets.Sent, "")
			return "typed"
		}
		if err := b.store.SendResult(b.saved.number, b.saved.of, what, why); err != nil {
			return err.Error()
		}
		return "signed out"
	case "again":
		// A second Shepherdr on the same folder
		other, err := tickets.OpenStore(b.folder, slog.New(slog.DiscardHandler))
		if err == nil {
			other.Close()
			return "opened"
		}
		return strings.ReplaceAll(err.Error(), b.folder, "FOLDER")
	case "typed":
		if len(b.held) > 0 {
			b.release(0, step.Name)
		}
		return ""
	}
	b.t.Fatalf("no step %q", step.Do)
	return ""
}

// save saves an answer or a new task to send, without starting to send it.
func (b *bench) save(step benchStep) string {
	var r ticketRequest
	if err := json.Unmarshal(step.Raw, &r); err != nil {
		b.t.Fatal(err)
	}
	var err error
	var ticket tickets.Ticket
	of := 0
	if step.Who != nil {
		ticket, of, err = b.store.Person().NewAndSend(tickets.NewTask{Title: r.Title, Terminal: step.Who, Key: r.Key}, "")
	} else {
		ticket, of, err = b.store.Person().AnswerAndSend(r.Number, r.Revision, tickets.Answer{Kind: r.Answer, Option: r.Option, Note: r.Text}, r.Key, tickets.Reply{Source: r.Send.Source, Text: r.Send.Text, Now: tickets.Whole})
	}
	if err != nil {
		return err.Error()
	}
	b.saved = delivery{number: ticket.Number, of: of}
	return fmt.Sprintf("saved #%d to send %d", ticket.Number, of)
}

func (b *bench) ask(step benchStep) string {
	b.waiting++
	id, done := b.waiting, make(chan any, 1)
	service, ctx := b.service, b.waitContext
	b.waits[id] = ""
	go func() {
		response := service.Answer(ctx, step.Who, step.Space.space(), step.Raw)
		if response == nil {
			return
		}
		data, err := json.Marshal(response)
		if err != nil {
			data = nil
		} else {
			data = append(data, '\n')
		}
		select {
		case done <- nil:
		default:
		}
		b.mu.Lock()
		defer b.mu.Unlock()
		if _, there := b.waits[id]; there {
			b.waits[id] = string(data)
		}
	}()
	synctest.Wait()
	if len(done) == 0 {
		return fmt.Sprintf("waits as %d", id)
	}
	answer := b.waits[id]
	delete(b.waits, id)
	return answer
}

// wakes is one second of RunWakes, one terminal after another.
func (b *bench) wakes() {
	if b.server.ticketTyper == nil {
		return
	}
	for _, to := range b.store.DueWakes() {
		handle := tickets.Handle(to)
		b.mu.Lock()
		busy := b.busy[handle]
		b.busy[handle] = true
		b.mu.Unlock()
		if busy {
			continue
		}
		server, set := b.server, b.busy
		go func() {
			defer func() {
				b.mu.Lock()
				defer b.mu.Unlock()
				delete(set, handle)
			}()
			server.wake(context.Background(), server.coreProjector.Current(), to)
		}()
		synctest.Wait()
	}
}

// share adds a shared file and returns what the store has for it.
func (b *bench) share(name string, size int, from *shares.Source) benchShared {
	incoming, err := b.shared.Begin(name, int64(size))
	if err != nil {
		b.t.Fatal(err)
	}
	if err := incoming.Copy(context.Background(), bytes.NewReader(make([]byte, size))); err != nil {
		b.t.Fatal(err)
	}
	record, err := incoming.Commit(from)
	if err != nil {
		b.t.Fatal(err)
	}
	return benchShared{ID: record.ID, Name: record.Name, Size: record.Size, From: record.Source}
}

func benchSeed(seed uint64) [32]byte {
	var out [32]byte
	binary.LittleEndian.PutUint64(out[:], cmp.Or(seed, 1))
	return out
}
