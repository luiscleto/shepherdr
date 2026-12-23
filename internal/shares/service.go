package shares

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"sync"
	"syscall"
	"time"

	"github.com/luiscleto/shepherdr/internal/uploads"
)

// The share protocol is JSON lines over the owner-only socket. The command
// opens with {"claim":…}, then for each file sends {"name","size"}, waits for
// {"ready":true} or an error, streams exactly size bytes and reads the result.
//
// shepherdr share --ticket first sends {"size":-1,"link":N} and waits for
// {"tickets":true} or an error; each file after it is linked to that ticket.
// shepherdr ticket sends one {"size":-1,"ticket":{…}} and reads its answer.
// The size makes a Shepherdr from before tickets refuse the line instead of
// storing an empty file.
const (
	maxLineBytes = 64 << 10
	headerTime   = 10 * time.Second
	replyTime    = 10 * time.Second
	// A share's bytes have this long to start, then must keep arriving at
	// the minimum rate on average, as a file send from the browser must.
	paceGrace = 30 * time.Second
)

// Claim is where the command says it runs, from its environment: the Herdr
// TUI pane or the Herdr Core terminal, each with its Herdr's socket.
type Claim struct {
	TUI  *TUIClaim  `json:"tui,omitempty"`
	Core *CoreClaim `json:"core,omitempty"`
}

type TUIClaim struct {
	Socket string `json:"socket"`
	Pane   string `json:"pane"`
}

type CoreClaim struct {
	Socket   string `json:"socket"`
	Terminal string `json:"terminal"`
}

type opening struct {
	Claim Claim `json:"claim"`
}

type fileHeader struct {
	Name   string          `json:"name"`
	Size   int64           `json:"size"`
	Link   int             `json:"link,omitempty"`
	Ticket json.RawMessage `json:"ticket,omitempty"`
}

// Tickets is the ticket half of the socket.
type Tickets interface {
	// Answer handles one shepherdr ticket request from source, nil for
	// Outside Herdr, in space, nil for a terminal outside every space. Its
	// result is sent as one JSON line, unless it is nil. ctx ends when the
	// command goes away.
	Answer(ctx context.Context, source *Source, space *Space, request json.RawMessage) any
	// CanLink reports why a file can't be linked to a ticket.
	CanLink(number int) error
	// Link adds a file source just shared to a ticket.
	Link(number int, source *Source, record Record) error
}

// ticketsOff answers a ticket request when the tickets folder isn't open.
const ticketsOff = "tickets are off in this Shepherdr; its log says why"

// Reply is the server's answer to one file: ready, or the stored result,
// or an error with a message for the agent.
type Reply struct {
	// Tickets marks an answer from a Shepherdr that has tickets.
	Tickets bool `json:"tickets,omitempty"`
	// Unlinked is why a stored file wasn't linked to its ticket.
	Unlinked string `json:"unlinked,omitempty"`
	Ready    bool   `json:"ready,omitempty"`
	ID       string `json:"id,omitempty"`
	Name     string `json:"name,omitempty"`
	Size     int64  `json:"size,omitempty"`
	Address  string `json:"address,omitempty"`
	Error    string `json:"error,omitempty"`
}

// Terminal is a Herdr terminal as one fresh read shows it: its process and
// the labels the Shared files page shows.
type Terminal struct {
	PID        int
	PaneID     string
	TerminalID string
	Place      string
	Tab        string
	Agent      string
	// Status is the agent's status in Herdr Core's own word, which is what Core
	// checks before it types. Home can show another one: done until somebody has
	// looked, and idle after that.
	Status string
	// Space is the space it is in, nil for none.
	Space *Space
}

// Lookup reads one terminal, named as the claim names it, from its Herdr.
type Lookup func(ctx context.Context, claimed string) (Terminal, bool, error)

// Herdrs are the Herdrs Shepherdr follows, for checking claims.
type Herdrs struct {
	TUISocket  string
	TUI        Lookup
	CoreSocket string
	Core       Lookup
}

// Attribute checks a claim: the claimed terminal's process, from one fresh
// read of the Herdr whose socket the claim names, must be an ancestor of the
// connecting process. A claim that fails, or none, is Outside Herdr (nil).
// The label is display text only; it never grants anything. The space is the
// one the terminal is in, nil for none.
func (h Herdrs) Attribute(ctx context.Context, peer int, claim Claim) (*Source, *Space) {
	type candidate struct {
		herdr, socket, followed, id string
		lookup                      Lookup
	}
	var candidates []candidate
	if claim.TUI != nil {
		candidates = append(candidates, candidate{"tui", claim.TUI.Socket, h.TUISocket, claim.TUI.Pane, h.TUI})
	}
	if claim.Core != nil {
		candidates = append(candidates, candidate{"core", claim.Core.Socket, h.CoreSocket, claim.Core.Terminal, h.Core})
	}
	for _, c := range candidates {
		if c.lookup == nil || c.followed == "" || c.id == "" || !filepath.IsAbs(c.socket) || filepath.Clean(c.socket) != filepath.Clean(c.followed) {
			continue
		}
		lookupCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
		terminal, found, err := c.lookup(lookupCtx, c.id)
		cancel()
		if err != nil || !found || terminal.PID <= 1 {
			continue
		}
		_, start, err := processFacts(terminal.PID)
		if err != nil || !descendant(peer, terminal.PID) {
			continue
		}
		// The terminal's process must still be the one that was checked.
		if _, again, err := processFacts(terminal.PID); err != nil || again != start {
			continue
		}
		return &Source{
			Herdr: c.herdr, PaneID: terminal.PaneID, TerminalID: terminal.TerminalID,
			PID: terminal.PID, Start: start, Place: terminal.Place, Tab: terminal.Tab, Agent: terminal.Agent,
		}, terminal.Space
	}
	return nil, nil
}

// descendant reports whether ancestor is pid or one of its parents.
func descendant(pid, ancestor int) bool {
	for step := 0; step < 256 && pid > 1; step++ {
		if pid == ancestor {
			return true
		}
		parent, _, err := processFacts(pid)
		if err != nil || parent == pid {
			return false
		}
		pid = parent
	}
	return false
}

// Running reports whether source's terminal process is still the one that
// shared: the same process ID with the same start time.
func Running(source Source) bool {
	_, start, err := processFacts(source.PID)
	return err == nil && start == source.Start
}

// Closed reports that source's terminal process is gone for good. Unlike
// !Running, a failure to look doesn't count as closed.
func Closed(source Source) bool {
	if _, start, err := processFacts(source.PID); err == nil {
		return start != source.Start
	}
	return errors.Is(syscall.Kill(source.PID, 0), syscall.ESRCH)
}

// LiveAgent is a terminal with an agent in it, read fresh from its Herdr.
type LiveAgent struct {
	Source Source
	// Space is the one it is in, nil for none.
	Space *Space
	// Status is as in Terminal.
	Status string
	// Name is the terminal's own name in its Herdr, if it has one. Only a list of
	// terminals has it.
	Name string
}

var (
	ErrNoTerminal = errors.New("that terminal isn't there now")
	ErrNoAgent    = errors.New("that terminal has no agent now")
)

// AgentTerminal is a terminal the person picked from the live list, or that
// asked a question, read fresh from its Herdr, with an agent in it now; claimed
// names it as a claim would. Its Source is the same kind as Attribute's, so both
// match.
func (h Herdrs) AgentTerminal(ctx context.Context, herdr, claimed string) (LiveAgent, error) {
	lookup := map[string]Lookup{"tui": h.TUI, "core": h.Core}[herdr]
	if lookup == nil {
		return LiveAgent{}, errors.New("that Herdr isn't followed")
	}
	terminal, found, err := lookup(ctx, claimed)
	if err != nil {
		return LiveAgent{}, err
	}
	if !found {
		return LiveAgent{}, ErrNoTerminal
	}
	// No process runs in it while Herdr Core starts it again.
	if terminal.Agent == "" || terminal.PID <= 1 {
		return LiveAgent{}, ErrNoAgent
	}
	_, start, err := processFacts(terminal.PID)
	if err != nil {
		return LiveAgent{}, err
	}
	return LiveAgent{
		Source: Source{
			Herdr: herdr, PaneID: terminal.PaneID, TerminalID: terminal.TerminalID,
			PID: terminal.PID, Start: start, Place: terminal.Place, Tab: terminal.Tab, Agent: terminal.Agent,
		},
		Space: terminal.Space, Status: terminal.Status,
	}, nil
}

// AgentByID is AgentTerminal for an ID an agent gave, which doesn't say whose it
// is: shepherdr ticket agents lists those of every Herdr Shepherdr follows. One
// that two Herdrs have names no terminal.
func (h Herdrs) AgentByID(ctx context.Context, id string) (LiveAgent, error) {
	var found []LiveAgent
	var gone, unread error
	for _, herdr := range []string{"core", "tui"} {
		if herdr == "core" && h.Core == nil || herdr == "tui" && h.TUI == nil {
			continue
		}
		live, err := h.AgentTerminal(ctx, herdr, id)
		switch {
		case err == nil:
			found = append(found, live)
		case errors.Is(err, ErrNoAgent):
			gone = err
		case errors.Is(err, ErrNoTerminal):
			if gone == nil {
				gone = err
			}
		default:
			unread = err
		}
	}
	switch {
	case len(found) == 1:
		return found[0], nil
	case len(found) > 1:
		return LiveAgent{}, ErrNoTerminal
	case gone != nil:
		return LiveAgent{}, gone
	case unread != nil:
		return LiveAgent{}, unread
	}
	return LiveAgent{}, ErrNoTerminal
}

// DefaultSocketPath is $XDG_RUNTIME_DIR/shepherdr/share.sock, or beside the
// access state in the user config folder when XDG_RUNTIME_DIR is unset.
func DefaultSocketPath(getenv func(string) string) (string, error) {
	if runtime := getenv("XDG_RUNTIME_DIR"); runtime != "" && filepath.IsAbs(runtime) {
		return filepath.Join(runtime, "shepherdr", "share.sock"), nil
	}
	config, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("find the folder for the share socket: %w", err)
	}
	return filepath.Join(config, "shepherdr", "share.sock"), nil
}

// Listen opens the share socket. Its folder must be an owner-only 0700
// folder, not a link; Listen creates it if missing and refuses any other. A
// socket left by a stopped Shepherdr is removed only after connecting to it
// fails, so a second Shepherdr never takes over a running one's.
func Listen(path string) (*net.UnixListener, error) {
	if !filepath.IsAbs(path) {
		return nil, errors.New("the share socket must be an absolute path")
	}
	directory := filepath.Dir(path)
	if err := os.MkdirAll(directory, 0o700); err != nil {
		return nil, fmt.Errorf("create the share socket's folder: %w", err)
	}
	info, err := os.Lstat(directory)
	if err != nil {
		return nil, err
	}
	if !uploads.OwnerOnlyDirectory(info) {
		return nil, fmt.Errorf("the share socket's folder %s must be an owner-only 0700 folder", directory)
	}
	if existing, err := os.Lstat(path); err == nil {
		if existing.Mode()&os.ModeSocket == 0 || !uploads.OwnedByCurrentUser(existing) {
			return nil, fmt.Errorf("%s is in the way of the share socket", path)
		}
		if connection, err := net.DialTimeout("unix", path, time.Second); err == nil {
			connection.Close()
			return nil, fmt.Errorf("another Shepherdr is already sharing on %s; give this one -share-socket", path)
		}
		if err := os.Remove(path); err != nil {
			return nil, err
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	listener, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		return nil, err
	}
	if err := os.Chmod(path, 0o600); err != nil {
		listener.Close()
		return nil, err
	}
	return listener, nil
}

// Service receives shares on the socket into the store.
type Service struct {
	Store *Store
	// Attribute checks a connection's claim; nil makes every share Outside
	// Herdr.
	Attribute func(ctx context.Context, peer int, claim Claim) (*Source, *Space)
	// Origin, when set, is Shepherdr's address, printed with each file.
	Origin string
	// MinRate is the slowest average a share may arrive at, in bytes a
	// second, after its first 30 s; 0 turns the pace off.
	MinRate int64
	// Tickets answers shepherdr ticket; nil when tickets are off.
	Tickets Tickets
	// Shared is told about the files one command stored, once it ends.
	Shared func([]Record)
	Logger *slog.Logger
}

// Serve accepts shares until ctx ends, then closes listener.
func (svc *Service) Serve(ctx context.Context, listener *net.UnixListener) {
	var connections sync.WaitGroup
	stop := context.AfterFunc(ctx, func() { listener.Close() })
	defer stop()
	for {
		connection, err := listener.AcceptUnix()
		if err != nil {
			if ctx.Err() == nil && !errors.Is(err, net.ErrClosed) {
				svc.Logger.Error("The share socket stopped", "error", err)
			}
			break
		}
		connections.Add(1)
		go func() {
			defer connections.Done()
			svc.handle(ctx, connection)
		}()
	}
	connections.Wait()
}

func (svc *Service) handle(ctx context.Context, connection *net.UnixConn) {
	defer connection.Close()
	stop := context.AfterFunc(ctx, func() { _ = connection.SetDeadline(time.Now()) })
	defer stop()
	peer, uid, err := peerCredentials(connection)
	if err != nil || uid != os.Geteuid() {
		return
	}
	paced := &pacedConnection{connection: connection, rate: svc.MinRate, start: time.Now()}
	reader := bufio.NewReaderSize(paced, copyBufferSize)
	writer := json.NewEncoder(connection)
	reply := func(value any) error {
		_ = connection.SetWriteDeadline(time.Now().Add(replyTime))
		return writer.Encode(value)
	}
	paced.headerDeadline()
	var open opening
	if err := readLine(reader, &open); err != nil {
		return
	}
	var source *Source
	var space *Space
	if svc.Attribute != nil {
		source, space = svc.Attribute(ctx, peer, open.Claim)
	}
	var stored []Record
	defer func() {
		if len(stored) > 0 && svc.Shared != nil {
			svc.Shared(stored)
		}
	}()
	link := 0
	for {
		paced.headerDeadline()
		var header fileHeader
		if err := readLine(reader, &header); err != nil {
			return
		}
		if header.Ticket != nil {
			svc.ticket(ctx, connection, reader, paced, source, space, header.Ticket, reply)
			return
		}
		if header.Link != 0 {
			if svc.Tickets == nil {
				_ = reply(Reply{Tickets: true, Error: ticketsOff})
				return
			}
			if err := svc.Tickets.CanLink(header.Link); err != nil {
				_ = reply(Reply{Tickets: true, Error: err.Error()})
				return
			}
			link = header.Link
			if reply(Reply{Tickets: true}) != nil {
				return
			}
			continue
		}
		if link != 0 {
			if err := svc.Tickets.CanLink(link); err != nil {
				if reply(Reply{Error: err.Error()}) != nil {
					return
				}
				continue
			}
		}
		incoming, err := svc.Store.Begin(header.Name, header.Size)
		if err != nil {
			if reply(Reply{Error: shareRefusal(err, svc.Store)}) != nil {
				return
			}
			continue
		}
		if reply(Reply{Ready: true}) != nil {
			incoming.Abort()
			return
		}
		paced.pace()
		if err := incoming.Copy(ctx, reader); err != nil {
			incoming.Abort()
			return
		}
		record, err := incoming.Commit(source)
		if err != nil {
			svc.Logger.Error("A shared file couldn't be kept", "error", err)
			_ = reply(Reply{Error: "Shepherdr couldn't keep the file. Try again."})
			return
		}
		stored = append(stored, record)
		address := ""
		if svc.Origin != "" {
			address = svc.Origin + "/#shared=" + record.ID
		}
		unlinked := ""
		if link != 0 {
			if err := svc.Tickets.Link(link, source, record); err != nil {
				unlinked = err.Error()
			}
		}
		if reply(Reply{ID: record.ID, Name: record.Name, Size: record.Size, Address: address, Unlinked: unlinked}) != nil {
			return
		}
	}
}

// ticket answers one ticket request, the last on its connection. A wait can
// take as long as the person does, so it ends when the command goes away.
func (svc *Service) ticket(ctx context.Context, connection *net.UnixConn, reader *bufio.Reader, paced *pacedConnection,
	source *Source, space *Space, request json.RawMessage, reply func(any) error) {
	if svc.Tickets == nil {
		_ = reply(Reply{Tickets: true, Error: ticketsOff})
		return
	}
	asking, gone := context.WithCancel(ctx)
	defer gone()
	paced.pacing = false
	_ = connection.SetReadDeadline(time.Time{})
	go func() {
		// The command sends nothing more, so this ends with the connection,
		// which the caller closes.
		_, _ = reader.Peek(1)
		gone()
	}()
	if answer := svc.Tickets.Answer(asking, source, space, request); answer != nil {
		_ = reply(answer)
	}
}

func shareRefusal(err error, store *Store) string {
	var full *FullError
	switch {
	case errors.Is(err, ErrTooLarge):
		return fmt.Sprintf("it's larger than %s, the most Shepherdr keeps for one file", formatLimit(store.limit.Bytes))
	case errors.As(err, &full):
		return fmt.Sprintf("shared files are full: %s of %s kept. Ask the person to delete some in Shepherdr, then share again",
			formatLimit(full.Kept), formatLimit(full.Total))
	default:
		return "Shepherdr couldn't store it"
	}
}

// formatLimit is a size in the binary units the limits are given in, such
// as 1 GiB, so a limit reads as it was set.
func formatLimit(size int64) string {
	value, unit := float64(size), "B"
	for _, next := range []string{"KiB", "MiB", "GiB", "TiB"} {
		if value < 1024 {
			break
		}
		value, unit = value/1024, next
	}
	if unit == "B" {
		return fmt.Sprintf("%d B", size)
	}
	return trimSize(value) + " " + unit
}

func readLine(reader *bufio.Reader, value any) error {
	line, err := reader.ReadSlice('\n')
	if err != nil {
		return err
	}
	if len(line) > maxLineBytes {
		return errors.New("line too long")
	}
	return json.Unmarshal(line, value)
}

// pacedConnection gives the opening and each file header a short deadline,
// and a file's bytes the upload pace: paceGrace to start, then the minimum
// average rate.
type pacedConnection struct {
	connection *net.UnixConn
	rate       int64
	start      time.Time
	read       int64
	pacing     bool
}

func (p *pacedConnection) headerDeadline() {
	p.pacing = false
	_ = p.connection.SetReadDeadline(time.Now().Add(headerTime))
}

func (p *pacedConnection) pace() {
	p.pacing = true
	p.start = time.Now()
	p.read = 0
	if p.rate == 0 {
		_ = p.connection.SetReadDeadline(time.Time{})
	}
}

func (p *pacedConnection) Read(buffer []byte) (int, error) {
	if p.pacing && p.rate > 0 {
		_ = p.connection.SetReadDeadline(p.start.Add(paceGrace + time.Duration(p.read/p.rate)*time.Second))
	}
	count, err := p.connection.Read(buffer)
	p.read += int64(count)
	if errors.Is(err, syscall.ECONNRESET) {
		err = io.ErrUnexpectedEOF
	}
	return count, err
}
