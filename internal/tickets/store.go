package tickets

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/luiscleto/shepherdr/internal/shares"
	"github.com/luiscleto/shepherdr/internal/uploads"
)

const (
	version     = 1
	lastName    = "last.json" // the highest number given out
	temporary   = ".ticket-"  // starts the name of a file being written
	closedCheck = 3 * time.Second
)

// Store keeps tickets in an owner-only folder, one file each, and holds an
// exclusive lock on it while open.
type Store struct {
	dir    string
	root   *os.Root
	lock   *os.File
	logger *slog.Logger

	mu      sync.Mutex
	tickets map[int]Ticket
	// unreadable are tickets whose files are left as they are.
	unreadable map[int]bool
	last       int
	closed     bool
	// gone reports a terminal that closed for good, which SetGone says.
	gone     func(shares.Source) bool
	projects []Project
	spaces   []*Space
	// projectsData is what the projects' file holds.
	projectsData       []byte
	projectsUnreadable bool
	// connections are the last connection SeeSpaces had from each Herdr.
	connections map[string]uint64
	// changed is closed and replaced after each change.
	changed chan struct{}
	observe func(Change)
	// waking ends when the person turns Wake watching agents off, and is nil
	// while it is off. woken is when each terminal was last woken, by its place.
	waking     context.Context
	stopWaking context.CancelFunc
	woken      map[string]time.Time
	// assigning is Let agents assign tickets to each other.
	assigning bool
	// wakers are the tries now, by the place of their terminal.
	wakers map[string]*Waker
	// sends are the texts on their way to a terminal.
	sends map[*Sending]bool
}

// Change is one change to one ticket, just saved, with the entries it added
// to the trail. A deleted ticket isn't one.
type Change struct {
	Ticket Ticket
	Added  []Entry
}

// Observe is told about every change, in order. Set it before anything uses
// the store. It must return quickly and not call the store.
func (s *Store) Observe(observe func(Change)) { s.observe = observe }

// DefaultDirectory is the tickets folder in the shared files folder, beside
// the files. Each shared files folder has its own, whatever it is called.
func DefaultDirectory(shareDirectory string) string {
	return filepath.Join(shareDirectory, "tickets")
}

// OpenStore opens or creates the store in dir. A ticket that can't be read is
// logged and left alone; the rest still open.
func OpenStore(dir string, logger *slog.Logger) (*Store, error) {
	root, lock, err := shares.OpenFolder(dir, "the tickets folder")
	if errors.Is(err, shares.ErrInUse) {
		return nil, fmt.Errorf("another Shepherdr is using the tickets folder %s; give one of them a different -share-dir", dir)
	}
	if err != nil {
		return nil, err
	}
	store := &Store{dir: dir, root: root, lock: lock, logger: logger, gone: shares.Closed,
		tickets: map[int]Ticket{}, unreadable: map[int]bool{}, connections: map[string]uint64{}, changed: make(chan struct{}), woken: map[string]time.Time{}, wakers: map[string]*Waker{}, sends: map[*Sending]bool{}}
	if err := store.load(); err != nil {
		store.Close()
		return nil, err
	}
	return store, nil
}

// Close releases the folder.
func (s *Store) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.closed = true
	if s.waking != nil {
		s.stopWaking()
	}
	return errors.Join(s.root.Close(), s.lock.Close())
}

type lastNumber struct {
	Version int `json:"version"`
	Last    int `json:"last"`
}

func fileName(number int) string { return itoa(number) + ".json" }

func (s *Store) load() error {
	var last lastNumber
	switch err := s.read(lastName, &last); {
	case errors.Is(err, os.ErrNotExist):
	case err != nil:
		return fmt.Errorf("read which ticket numbers were used: %w", err)
	case last.Version != version || last.Last < 0:
		return errors.New("read which ticket numbers were used: the file isn't one this Shepherdr can read")
	}
	s.last = last.Last
	entries, err := fs.ReadDir(s.root.FS(), ".")
	if err != nil {
		return err
	}
	for _, entry := range entries {
		name := entry.Name()
		// A write that stopped before its rename left its temporary file.
		if strings.HasPrefix(name, temporary) {
			if err := s.root.Remove(name); err != nil {
				return err
			}
			continue
		}
		number, err := strconv.Atoi(strings.TrimSuffix(name, ".json"))
		if err != nil || number < 1 || name != fileName(number) {
			continue
		}
		s.last = max(s.last, number)
		var ticket Ticket
		if err := s.read(name, &ticket); err == nil {
			err = ticket.check(number)
			if err == nil {
				// Before projects, this was any text an agent typed.
				if !validID(ticket.Project) {
					ticket.Project = ""
				}
				s.tickets[number] = ticket
				continue
			}
			s.logger.Error("A ticket can't be read, so it isn't shown", "ticket", number, "error", err)
		} else {
			s.logger.Error("A ticket can't be read, so it isn't shown", "ticket", number, "error", err)
		}
		s.unreadable[number] = true
	}
	s.loadProjects()
	s.endSends()
	s.endWakes()
	s.loadWaking()
	s.loadAssigning()
	return nil
}

func (t *Ticket) check(number int) error {
	whos := []Who{t.AskedBy}
	if t.Assignee != nil {
		whos = append(whos, t.Assignee.Who, t.Assignee.By)
	}
	if t.Review != nil {
		whos = append(whos, t.Review.By)
	}
	for _, file := range t.Files {
		whos = append(whos, file.By)
	}
	for _, entry := range t.Trail {
		whos = append(whos, entry.Who)
		if entry.Whom != nil {
			whos = append(whos, *entry.Whom)
		}
		if entry.Was != nil {
			whos = append(whos, *entry.Was)
		}
	}
	if t.Version != version || t.Number != number || t.State.Label() == "" || len(t.Trail) == 0 ||
		slices.ContainsFunc(whos, func(who Who) bool { return (who.Kind == Terminal) != (who.Terminal != nil) }) {
		return errors.New("the file isn't a ticket this Shepherdr can read")
	}
	return nil
}

func (s *Store) readData(name string) ([]byte, error) {
	file, err := uploads.OpenPrivateRegularAt(s.root, name, "ticket file")
	if err != nil {
		return nil, err
	}
	defer file.Close()
	return io.ReadAll(file)
}

func (s *Store) read(name string, value any) error {
	data, err := s.readData(name)
	if err != nil {
		return err
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	return decoder.Decode(value)
}

func (s *Store) write(name string, value any) error {
	data, err := encode(value)
	if err != nil {
		return err
	}
	return s.writeData(name, data)
}

func encode(value any) ([]byte, error) {
	data, err := json.MarshalIndent(value, "", "  ")
	return append(data, '\n'), err
}

// writeData replaces one file. Once the store is closed another Shepherdr may
// have the folder, so nothing is written.
func (s *Store) writeData(name string, data []byte) error {
	if s.closed {
		return os.ErrClosed
	}
	return shares.ReplaceFile(s.root, s.dir, name, temporary, data)
}

// couldntSave hides a disk error's detail from the caller; the log has it.
func (s *Store) couldntSave(number int, err error) error {
	s.logger.Error("A ticket couldn't be saved", "ticket", number, "error", err)
	return errors.New("Shepherdr couldn't save the ticket, so nothing changed")
}

func (s *Store) announce() {
	close(s.changed)
	s.changed = make(chan struct{})
}

// keep holds a ticket that was just saved and tells everyone about it.
func (s *Store) keep(ticket Ticket, before int) {
	s.tickets[ticket.Number] = ticket
	s.announce()
	if s.observe != nil {
		s.observe(Change{Ticket: ticket, Added: ticket.Trail[before:]})
	}
}

// create gives ticket the next number and keeps it. The number is spent
// before the ticket is written, so a stop in between skips it and no number
// is ever used twice, even after its ticket is deleted. The record of its
// space, nil for none, is kept first too, so no ticket refers to one that isn't.
// Without the projects' file a key would lead nowhere, so it has none.
func (s *Store) create(ticket Ticket, space *Space) (Ticket, error) {
	number := s.last + 1
	if space != nil && !s.projectsUnreadable {
		if err := s.saveProjects(space); err != nil {
			return Ticket{}, s.couldntSave(number, err)
		}
		ticket.Space = space.Key
	}
	if err := s.write(lastName, lastNumber{Version: version, Last: number}); err != nil {
		return Ticket{}, s.couldntSave(number, err)
	}
	s.last = number
	ticket.Version, ticket.Number = version, number
	if err := s.write(fileName(number), ticket); err != nil {
		return Ticket{}, s.couldntSave(number, err)
	}
	s.keep(ticket, 0)
	return ticket, nil
}

func (s *Store) get(number int) (Ticket, error) {
	ticket, found := s.tickets[number]
	if !found && s.unreadable[number] {
		return Ticket{}, refuse(NotFound, "Shepherdr can't read #%d; its log says why", number)
	}
	if !found {
		return Ticket{}, refuse(NotFound, "there's no ticket #%d", number)
	}
	return ticket, nil
}

// change applies one change to a ticket and keeps it, or on an error changes
// nothing. A change that adds nothing to the trail isn't one.
func (s *Store) change(number int, apply func(*Ticket) error) (Ticket, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.changeLocked(number, 0, apply)
}

// changeLocked refuses a change that leaves the ticket larger than limit
// bytes, unless limit is 0.
func (s *Store) changeLocked(number, limit int, apply func(*Ticket) error) (Ticket, error) {
	current, err := s.get(number)
	if err != nil {
		return Ticket{}, err
	}
	next := current.clone()
	if err := apply(&next); err != nil {
		return Ticket{}, err
	}
	if len(next.Trail) == len(current.Trail) {
		return current, nil
	}
	if s.waking != nil {
		next.queueWakes(next.Trail[len(current.Trail):])
	}
	data, err := encode(next)
	if err != nil {
		return Ticket{}, s.couldntSave(number, err)
	}
	if limit > 0 && len(data) > limit {
		return Ticket{}, refuse(Full, "#%d has no room for this: agents can fill a ticket and its trail up to %d KiB; if you still need the person, open a new ticket", number, limit>>10)
	}
	if err := s.writeData(fileName(number), data); err != nil {
		return Ticket{}, s.couldntSave(number, err)
	}
	s.stopWakes(current, next.Trail[len(current.Trail):])
	s.stopSends(&next, next.Trail[len(current.Trail):])
	s.keep(next, len(current.Trail))
	if next.State.Over() && !current.State.Over() {
		s.unblock(next, next.Trail[len(current.Trail):])
	}
	return next, nil
}

// Get is one ticket.
func (s *Store) Get(number int) (Ticket, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.get(number)
}

// List is every ticket, lowest number first.
func (s *Store) List() []Ticket {
	s.mu.Lock()
	defer s.mu.Unlock()
	list := make([]Ticket, 0, len(s.tickets))
	for _, number := range slices.Sorted(maps.Keys(s.tickets)) {
		list = append(list, s.tickets[number])
	}
	return list
}

// Changed is closed at the next change to any ticket, project or space. Take it
// before reading, so no change falls in between.
func (s *Store) Changed() <-chan struct{} {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.changed
}

// Wait returns the ticket once its question is no longer waiting for the
// person or, with anyChange, at the next change of any kind, which waking a
// watcher isn't; seen is how much of the trail there was when the wait began.
func (s *Store) Wait(ctx context.Context, number int, anyChange bool) (ticket Ticket, seen int, err error) {
	for first := true; ; first = false {
		changed := s.Changed()
		ticket, err := s.Get(number)
		if err != nil {
			var refusal *Refusal
			if !first && errors.As(err, &refusal) {
				err = refuse(NotFound, "#%d was deleted", number)
			}
			return Ticket{}, 0, err
		}
		if first {
			seen = len(ticket.Trail)
		}
		if anyChange && slices.ContainsFunc(ticket.Trail[seen:], func(entry Entry) bool { return !entry.aboutWaking() }) || !anyChange && ticket.State != ForYou {
			return ticket, seen, nil
		}
		select {
		case <-changed:
		case <-ctx.Done():
			return Ticket{}, 0, ctx.Err()
		}
	}
}

// SetGone says how to tell a terminal that closed for good, which ends its
// watches and lets the agent that created a task assigned to it free it. Until
// then, and for a record that doesn't reconnect, it is a terminal whose process
// ended. Call it before Run.
func (s *Store) SetGone(gone func(shares.Source) bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.gone = gone
}

// Run ends the watch of each terminal that closed, until ctx ends.
func (s *Store) Run(ctx context.Context) {
	ticker := time.NewTicker(closedCheck)
	defer ticker.Stop()
	for {
		s.dropClosed(s.gone)
		select {
		case <-ticker.C:
		case <-ctx.Done():
			return
		}
	}
}

func (s *Store) dropClosed(closed func(shares.Source) bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	known := map[string]bool{}
	for number, ticket := range s.tickets {
		var gone []shares.Source
		for _, watcher := range ticket.Watchers {
			key := watcher.Terminal.Key()
			if _, checked := known[key]; !checked {
				known[key] = closed(watcher.Terminal)
			}
			if known[key] {
				gone = append(gone, watcher.Terminal)
			}
		}
		if len(gone) == 0 {
			continue
		}
		// A failed save is logged and tried again at the next check.
		_, _ = s.changeLocked(number, 0, func(t *Ticket) error {
			for _, source := range gone {
				t.unwatch(source, Who{Kind: Shepherdr}, WatcherClosed)
			}
			return nil
		})
	}
}
