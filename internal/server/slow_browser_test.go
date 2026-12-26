package server

import (
	"bufio"
	"encoding/binary"
	"encoding/json"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/luiscleto/shepherdr/internal/access"
	"github.com/luiscleto/shepherdr/internal/herdr"
)

const (
	slowCorePage = "/api/terminal?herdr=core&pane=pane-1&terminal=term-1&cols=80&rows=24&mode="
	slowTUIPage  = "/api/terminal?herdr=tui&pane=pane-1&terminal=term-1&cols=80&rows=24&mode="
)

// What goes to a browser is written without the lock that all sign-ins share,
// so one that takes nothing holds up nobody else, and its sign-in still ends at
// once. Nothing is sent to it afterwards.
func TestABrowserThatTakesNothingHoldsUpNobody(t *testing.T) {
	for name, path := range map[string]string{
		"Home":          "/api/home",
		"Core terminal": slowCorePage + "observe",
		"TUI terminal":  slowTUIPage + "observe",
		"Reader":        "/api/terminal/read?herdr=tui&pane=pane-1&terminal=term-1&lines=20&source=recent-unwrapped",
		"ticket":        ticketsPath + "1",
		"ticket change": wakingPath,
		"shared file":   "/api/shared/",
	} {
		for _, end := range []string{"sign-out", "revoke", "reset", "expiry"} {
			t.Run(name+" "+end, func(t *testing.T) {
				t.Parallel()
				server := newSlowServer(t)
				address := path
				if name == "shared file" {
					address += server.shared
				}
				page := server.open(t, address)
				page.stuck(t)

				inTime(t, "another sign-in's change", func() {
					other, _ := server.manager.AuthenticateToken(server.tokens[1])
					if err := server.manager.WithSessionCommit(other, func(string) error { return nil }); err != nil {
						t.Error(err)
					}
				})
				inTime(t, "another sign-in's page", func() {
					if code := serveProtected(server.application.Handler(), http.MethodGet, "/api/devices", "", server.tokens[1], false).Code; code != http.StatusOK {
						t.Errorf("devices = %d", code)
					}
				})
				select {
				case <-page.closed:
					t.Fatal("the page ended by itself")
				default:
				}

				inTime(t, end, func() { server.end(t, end, page) })
				// The answer to the end is there, so all of this is too late.
				_ = page.SetReadDeadline(time.Now().Add(time.Second))
				if sent, err := io.ReadAll(page); len(sent) != 0 || err != nil {
					t.Fatalf("sent after the %s: %q, %v", end, sent, err)
				}
			})
		}
	}
}

// A page types without a pause while its sign-in ends. Nothing it sends after
// the answer to that reaches the terminal.
func TestNoInputArrivesOnceASignInHasEnded(t *testing.T) {
	for _, end := range []string{"sign-out", "revoke", "reset", "expiry"} {
		t.Run(end, func(t *testing.T) {
			t.Parallel()
			server := newSlowServer(t)
			page := server.open(t, slowCorePage+"control")
			go func() { _, _ = io.Copy(io.Discard, page) }()
			var sent atomic.Int64
			stopped := make(chan struct{})
			go func() {
				defer close(stopped)
				for {
					number := sent.Add(1)
					if page.socket.WriteJSON(map[string]any{"type": "terminal.input-batch", "chunks": []string{strconv.FormatInt(number, 10) + " "}, "request_id": number}) != nil {
						return
					}
				}
			}()
			for start := time.Now(); server.core.typed.Load() < 5; time.Sleep(time.Millisecond) {
				if time.Since(start) > 3*time.Second {
					t.Fatal("no input arrived")
				}
			}
			inTime(t, end, func() { server.end(t, end, page) })
			last := sent.Load()
			<-stopped
			<-server.core.ended
			if typed := server.core.typed.Load(); typed > last {
				t.Fatalf("input %d arrived, but the sign-in had ended by %d", typed, last)
			}
		})
	}
}

func inTime(t *testing.T, what string, run func()) {
	t.Helper()
	done := make(chan struct{})
	go func() {
		defer close(done)
		run()
	}()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatalf("%s waits for the browser", what)
	}
}

// slowServer is Shepherdr with two sign-ins, reached through connections
// without any buffer: what the browser doesn't read isn't written.
type slowServer struct {
	protectedTestServer
	clock *controlledAccessClock
	core  *slowCore
	dial  chan net.Conn
	// shared is a shared file's ID.
	shared string
}

func newSlowServer(t *testing.T) *slowServer {
	t.Helper()
	server := &slowServer{clock: &controlledAccessClock{now: time.Date(2026, 8, 22, 10, 0, 0, 0, time.UTC)}, dial: make(chan net.Conn)}
	source := newFakeTerminalStateSource(liveTerminalState("pane-1", "term-1", 1))
	bridge := testTerminalBridge(source)
	t.Cleanup(bridge.Close)
	server.protectedTestServer = newProtectedTestServerWithOptions(t, bridge, protectedTestServerOptions{credentialCount: 2, lifetime: "1d", clock: server.clock})
	t.Cleanup(func() { server.manager.Close(); server.store.Close() })
	server.application.projector = herdr.NewProjector(nil)
	server.core = newSlowCore(t)
	server.application.SetCoreTerminal(NewCoreTerminalBridge(herdr.NewCoreClient(server.core.path, nil), slog.New(slog.DiscardHandler), source))
	server.application.SetTickets(openTickets(t), nil)
	files, ids := sharedTestStore(t, map[string]string{"notes.txt": strings.Repeat("shared ", 10_000)})
	server.application.SetShares(files)
	server.shared = ids["notes.txt"]
	web := httptest.NewUnstartedServer(server.application.Handler())
	web.Listener.Close()
	web.Listener = &slowListener{dial: server.dial, closed: make(chan struct{})}
	web.Start()
	t.Cleanup(web.Close)
	return server
}

// end ends the page's sign-in, and returns once that is answered. Nobody asks
// for an expiry, so that one is over once the page is closed.
func (s *slowServer) end(t *testing.T, how string, page *slowPage) {
	switch how {
	case "sign-out":
		if code := serveProtected(s.application.Handler(), http.MethodPost, "/api/auth/sign-out", "https://shepherdr.private", s.tokens[0], true).Code; code != http.StatusOK {
			t.Errorf("sign-out = %d", code)
		}
	case "revoke":
		result, err := s.manager.RevokeLocal(s.trustIDs[0])
		if err != nil {
			t.Error(err)
		}
		access.WaitRuntimes(result.Runtimes)
	case "reset":
		runtimes, err := s.manager.Reset()
		if err != nil {
			t.Error(err)
		}
		access.WaitRuntimes(runtimes)
	case "expiry":
		s.clock.Advance(24 * time.Hour)
		<-page.closed
	}
}

// slowPage is the browser's end of one connection. Nothing reads from it
// unless the test does.
type slowPage struct {
	net.Conn
	socket *websocket.Conn
	*slowConnection
}

func (p *slowPage) Read(data []byte) (int, error) { return p.Conn.Read(data) }
func (p *slowPage) Close() error                  { return p.Conn.Close() }

// stuck waits until Shepherdr is in the middle of a write to the page.
func (p *slowPage) stuck(t *testing.T) {
	t.Helper()
	answered := int32(0)
	if p.socket != nil {
		answered = 1
	}
	for start := time.Now(); p.writes.Load() <= answered; time.Sleep(time.Millisecond) {
		if time.Since(start) > 3*time.Second {
			t.Fatal("nothing was written to the page")
		}
	}
}

func (s *slowServer) open(t *testing.T, path string) *slowPage {
	t.Helper()
	browser, inner := net.Pipe()
	connection := &slowConnection{pipe: inner, closed: make(chan struct{})}
	page := &slowPage{Conn: browser, slowConnection: connection}
	t.Cleanup(func() { browser.Close() })
	s.dial <- slowNetConn{inner, connection}
	header := http.Header{"Origin": {"https://shepherdr.private"}, "Cookie": {sessionCookieName + "=" + s.tokens[0]}}
	if path != "/api/home" && !strings.HasPrefix(path, "/api/terminal?") {
		request, _ := http.NewRequest(http.MethodGet, "https://shepherdr.private"+path, nil)
		if path == wakingPath {
			request, _ = http.NewRequest(http.MethodPost, "https://shepherdr.private"+path, strings.NewReader(`{"on":true}`))
			header.Set("Content-Type", "application/json")
		}
		request.Header = header
		if err := request.Write(browser); err != nil {
			t.Fatal(err)
		}
		return page
	}
	dialer := websocket.Dialer{NetDial: func(string, string) (net.Conn, error) { return browser, nil }}
	socket, _, err := dialer.Dial("ws://shepherdr.private"+path, header)
	if err != nil {
		t.Fatal(err)
	}
	page.socket = socket
	return page
}

// slowConnection counts the writes on Shepherdr's end of a connection.
type slowConnection struct {
	pipe   net.Conn
	writes atomic.Int32
	closed chan struct{}
	over   atomic.Bool
}

type slowNetConn struct {
	net.Conn
	counts *slowConnection
}

func (c slowNetConn) Write(data []byte) (int, error) {
	c.counts.writes.Add(1)
	return c.Conn.Write(data)
}

func (c slowNetConn) Close() error {
	if !c.counts.over.Swap(true) {
		close(c.counts.closed)
	}
	return c.Conn.Close()
}

type slowListener struct {
	dial   chan net.Conn
	closed chan struct{}
}

func (l *slowListener) Accept() (net.Conn, error) {
	select {
	case connection := <-l.dial:
		return connection, nil
	case <-l.closed:
		return nil, net.ErrClosed
	}
}
func (l *slowListener) Close() error {
	select {
	case <-l.closed:
	default:
		close(l.closed)
	}
	return nil
}
func (l *slowListener) Addr() net.Addr { return &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 1} }

// slowCore is just enough of Herdr Core for one attach: it answers it, paints
// once, and notes the last number typed.
type slowCore struct {
	path  string
	typed atomic.Int64
	ended chan struct{}
}

func newSlowCore(t *testing.T) *slowCore {
	t.Helper()
	core := &slowCore{path: shortSocketPath(t), ended: make(chan struct{})}
	listener, err := net.Listen("unix", core.path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { listener.Close() })
	go func() {
		connection, err := listener.Accept()
		if err != nil {
			return
		}
		defer close(core.ended)
		defer connection.Close()
		core.serve(connection)
	}()
	return core
}

func (c *slowCore) serve(connection net.Conn) {
	reader := bufio.NewReader(connection)
	if _, err := reader.ReadBytes('\n'); err != nil {
		return
	}
	_ = json.NewEncoder(connection).Encode(map[string]any{"jsonrpc": "2.0", "id": 0, "result": map[string]any{
		"core": map[string]string{"id": "c"}, "generation": 1, "version": "0.1.23", "features": []string{"events", "framed", "attach"},
		"methods": []string{"hello", "events.subscribe", "terminal.list", "doc.get", "terminal.attach", "terminal.keys", "terminal.kill", "terminal.run"},
	}})
	send := func(channel uint32, payload []byte) {
		frame := binary.LittleEndian.AppendUint32(nil, channel)
		frame = binary.LittleEndian.AppendUint32(append(frame, 0), uint32(len(payload)))
		_, _ = connection.Write(append(frame, payload...))
	}
	for {
		var header [9]byte
		if _, err := io.ReadFull(reader, header[:]); err != nil {
			return
		}
		payload := make([]byte, binary.LittleEndian.Uint32(header[5:]))
		if _, err := io.ReadFull(reader, payload); err != nil {
			return
		}
		switch channel := binary.LittleEndian.Uint32(header[:4]); {
		case channel == 2 && header[4] == 0:
			for _, number := range strings.Fields(string(payload)) {
				if value, err := strconv.ParseInt(number, 10, 64); err == nil {
					c.typed.Store(value)
				}
			}
		case channel == 0 && header[4] == 0:
			var call struct {
				ID     uint64 `json:"id"`
				Method string `json:"method"`
			}
			_ = json.Unmarshal(payload, &call)
			result := map[string]any{"channel": 1}
			if call.Method == "terminal.attach" {
				result = map[string]any{"channel": 2, "terminal": map[string]int{"cols": 80, "rows": 24}}
			}
			answer, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": call.ID, "result": result})
			send(0, answer)
			if call.Method == "terminal.attach" {
				send(2, []byte("painted"))
			}
		}
	}
}
