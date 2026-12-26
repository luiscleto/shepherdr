package server

// Runs today's Shepherdr and the Blood one beside each other on one isolated
// Herdr TUI, or on a socket that plays one, and compares what each tells the
// page and what each sends to Herdr. side.sh lays these files over
// internal/server. The scenes are in scenes_side_test.go.

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

// The test binary is also the `herdr` that a play is about.
func init() {
	if filepath.Base(os.Args[0]) == "herdr" {
		standIn()
		os.Exit(0)
	}
}

func must(err error) {
	if err != nil {
		panic(err)
	}
}

func encoded(value any) string {
	data, err := json.Marshal(value)
	must(err)
	return string(data)
}

// standIn does what the play for its terminal says, one command a line, and
// writes down what it gets.
func standIn() {
	folder := os.Getenv("SIDE_PLAYS")
	target := ""
	if len(os.Args) > 4 && os.Args[1] == "terminal" {
		target = os.Args[4]
	} else if len(os.Args) > 3 {
		target = os.Args[3]
	}
	who := strings.TrimSuffix(filepath.Base(os.Getenv("HERDR_SOCKET_PATH")), ".sock")
	log, err := os.OpenFile(folder+"/"+who+".log", os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	must(err)
	var mu sync.Mutex
	write := func(text string) {
		mu.Lock()
		defer mu.Unlock()
		fmt.Fprintln(log, text)
	}
	write("args " + strings.Join(os.Args[1:], " "))
	if real := os.Getenv("SIDE_PASS"); real != "" {
		pass(real, write)
	}
	play, err := os.ReadFile(folder + "/" + strings.ReplaceAll(target, ":", "-") + ".play")
	must(err)
	lines, ended := make(chan struct{}, 100000), make(chan struct{})
	reading := !strings.Contains(string(play), "deaf\n")
	if reading {
		go func() {
			reader := bufio.NewReaderSize(os.Stdin, 1<<16)
			for {
				line, err := reader.ReadString('\n')
				if line != "" {
					if len(line) > 300 {
						line = fmt.Sprintf("%.100s... of %d bytes\n", line, len(line))
					}
					write("in " + strconv.Quote(line))
					lines <- struct{}{}
				}
				if err != nil {
					write("end of input")
					close(ended)
					return
				}
			}
		}()
	}
	out := bufio.NewWriterSize(os.Stdout, 1<<16)
	for command := range strings.Lines(string(play)) {
		name, rest, _ := strings.Cut(strings.TrimSuffix(command, "\n"), " ")
		number, _ := strconv.Atoi(rest)
		switch name {
		case "out":
			out.WriteString(rest + "\n")
			out.Flush()
		case "raw":
			text, err := strconv.Unquote(rest)
			must(err)
			out.WriteString(text)
			out.Flush()
		case "many":
			for range number {
				out.WriteByte('x')
			}
			out.Flush()
		case "err":
			text, err := strconv.Unquote(rest)
			must(err)
			os.Stderr.WriteString(text)
		case "wait":
			time.Sleep(time.Duration(number) * time.Millisecond)
		case "read":
			for range number {
				<-lines
			}
		case "shut":
			os.Stdout.Close()
		case "exit":
			write("exit " + rest)
			os.Exit(number)
		case "die":
			_ = syscall.Kill(os.Getpid(), syscall.SIGKILL)
			time.Sleep(time.Second)
		case "stay":
			// Not even the end of its input ends it.
			<-ended
			for range 40 {
				write("still there")
				time.Sleep(250 * time.Millisecond)
			}
		}
	}
	if !reading {
		time.Sleep(20 * time.Second)
	}
	<-ended
	write("exit by itself")
}

// pass runs the real herdr and writes down every line that goes in or out.
func pass(real string, write func(string)) {
	command := exec.Command(real, os.Args[1:]...)
	command.Stderr = os.Stderr
	input, err := command.StdinPipe()
	must(err)
	output, err := command.StdoutPipe()
	must(err)
	must(command.Start())
	go func() {
		reader := bufio.NewReader(os.Stdin)
		for {
			line, err := reader.ReadString('\n')
			if err != nil {
				input.Close()
				return
			}
			write("in " + strconv.Quote(line))
			_, _ = io.WriteString(input, line)
		}
	}()
	if os.Args[1] != "terminal" {
		_, _ = io.Copy(os.Stdout, output)
	}
	for reader := bufio.NewReaderSize(output, 1<<20); ; {
		line, err := reader.ReadString('\n')
		if err != nil {
			break
		}
		write("out " + strings.TrimSpace(line))
		if _, err := os.Stdout.WriteString(line); err != nil {
			break
		}
	}
	_ = command.Wait()
	os.Exit(command.ProcessState.ExitCode())
}

// between passes a program's connections on to Herdr, or answers in its place,
// and writes down what the program asks.
type between struct {
	path, real string
	mu         sync.Mutex
	listeners  []net.Listener
	open       map[net.Conn]bool
	events     map[net.Conn]string
	requests   []string
	// answer gives the reply to a request, or "" to pass it on. "silent" says
	// nothing, "hang up" ends the connection.
	answer func(method, id string) string
}

func (b *between) start() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.open, b.events, b.listeners = map[net.Conn]bool{}, map[net.Conn]string{}, nil
	for index, path := range []string{b.path, strings.TrimSuffix(b.path, ".sock") + "-client.sock"} {
		_ = os.Remove(path)
		listener, err := net.Listen("unix", path)
		must(err)
		b.listeners = append(b.listeners, listener)
		go func() {
			for {
				conn, err := listener.Accept()
				if err != nil {
					return
				}
				b.mu.Lock()
				b.open[conn] = true
				b.mu.Unlock()
				go b.serve(conn, index == 1)
			}
		}()
	}
}

// stop is a Herdr that goes away.
func (b *between) stop() {
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, listener := range b.listeners {
		listener.Close()
	}
	b.listeners = nil
	for conn := range b.open {
		conn.Close()
	}
}

// cut ends the subscriptions.
func (b *between) cut() {
	b.mu.Lock()
	defer b.mu.Unlock()
	for conn := range b.events {
		conn.Close()
	}
}

// say sends something on the subscriptions.
func (b *between) say(text string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	for conn := range b.events {
		_, _ = io.WriteString(conn, text)
	}
}

var idText = regexp.MustCompile(`"id":"([^"]*)"`)

func (b *between) serve(conn net.Conn, plain bool) {
	defer func() {
		conn.Close()
		b.mu.Lock()
		delete(b.open, conn)
		delete(b.events, conn)
		b.mu.Unlock()
	}()
	first := ""
	reader := bufio.NewReader(conn)
	if !plain {
		line, err := reader.ReadString('\n')
		if err != nil {
			return
		}
		first = line
		var request struct{ ID, Method string }
		must(json.Unmarshal([]byte(line), &request))
		b.mu.Lock()
		b.requests = append(b.requests, idText.ReplaceAllStringFunc(strings.TrimSpace(line), func(id string) string { return id[:strings.LastIndex(id, ":")] + `:N"` }))
		answer := b.answer
		if request.Method == "events.subscribe" {
			b.events[conn] = request.ID
		}
		b.mu.Unlock()
		if answer != nil {
			switch reply := answer(request.Method, request.ID); reply {
			case "":
			case "silent":
				_, _ = io.Copy(io.Discard, reader)
				return
			case "hang up":
				return
			default:
				_, _ = io.WriteString(conn, reply)
				if request.Method == "events.subscribe" {
					_, _ = io.Copy(io.Discard, reader)
				}
				return
			}
		}
	}
	path := b.real
	if plain {
		path = strings.TrimSuffix(b.real, ".sock") + "-client.sock"
	}
	real, err := net.Dial("unix", path)
	if err != nil {
		return
	}
	defer real.Close()
	_, _ = io.WriteString(real, first)
	go func() {
		_, _ = io.Copy(real, reader)
		_ = real.(*net.UnixConn).CloseWrite()
	}()
	_, _ = io.Copy(conn, real)
}

func (b *between) asked() []string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return slices.Clone(b.requests)
}

// world has both programs.
type world struct {
	t          *testing.T
	folder     string
	env        []string
	port       string
	real       string
	goes, runs *between // today's Shepherdr, and the Blood program
	server     *exec.Cmd
	program    *exec.Cmd
	input      io.WriteCloser
	mu         sync.Mutex
	home       [2]string
	changed    [2]time.Time
	seen       map[string][]string
	ended      map[string]bool
	pages      int
	equal, bad int
}

func newWorld(t *testing.T, herdr string) *world {
	folder, err := os.MkdirTemp(os.Getenv("TMPDIR"), "s-")
	must(err)
	w := &world{t: t, folder: folder, port: os.Getenv("SIDE_PORT"), seen: map[string][]string{}, ended: map[string]bool{}}
	for _, name := range []string{"home", "run/herdr-core", "config/herdr", "data", "state", "cache", "bin", "plays", "other"} {
		must(os.MkdirAll(folder+"/"+name, 0o700))
	}
	w.env = []string{
		"HOME=" + folder + "/home", "XDG_RUNTIME_DIR=" + folder + "/run", "XDG_CONFIG_HOME=" + folder + "/config", "XDG_DATA_HOME=" + folder + "/data",
		"XDG_STATE_HOME=" + folder + "/state", "XDG_CACHE_HOME=" + folder + "/cache", "TMPDIR=" + os.Getenv("TMPDIR"), "PATH=" + folder + "/bin:" + os.Getenv("SIDE_TOOLS"),
		"HERDR_RELEASES_URL=http://127.0.0.1:9", "HC_SESSION=side", "LANG=C.UTF-8", "TERM=xterm-256color", "SHELL=" + os.Getenv("SIDE_TOOLS") + "/sh", "TZ=UTC",
		"SIDE_PLAYS=" + folder + "/plays", "PS1=$ ",
	}
	must(os.Symlink(herdr, folder+"/bin/herdr"))
	w.real = folder + "/config/herdr/herdr.sock"
	w.goes = &between{path: folder + "/other/go.sock", real: w.real}
	w.runs = &between{path: folder + "/other/blood.sock", real: w.real}
	w.goes.start()
	w.runs.start()
	t.Cleanup(w.stop)
	return w
}

func (w *world) command(name string, arguments ...string) *exec.Cmd {
	command := exec.Command(name, arguments...)
	command.Env, command.Dir = w.env, w.folder+"/home"
	log, err := os.OpenFile(w.folder+"/"+filepath.Base(name)+".log", os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	must(err)
	command.Stderr = log
	return command
}

func (w *world) start() {
	w.server = w.command(os.Getenv("SIDE_GO"), "-listen", "127.0.0.1:"+w.port, "-no-sign-in", "-herdr-socket", w.goes.path, "-herdr-core-socket", w.folder+"/run/herdr-core/side.sock", "-log-level", "debug")
	// Another program's server on this port must never be taken for ours.
	free, err := net.Listen("tcp", "127.0.0.1:"+w.port)
	if err != nil {
		w.server = nil
		w.t.Fatalf("port %s is taken: %v", w.port, err)
	}
	free.Close()
	must(w.server.Start())
	log := w.folder + "/" + filepath.Base(os.Getenv("SIDE_GO")) + ".log"
	for up := false; !up; time.Sleep(20 * time.Millisecond) {
		data, _ := os.ReadFile(log)
		if bytes.Contains(data, []byte("Shepherdr stopped")) {
			w.t.Fatalf("Shepherdr didn't start, see %s", log)
		}
		if conn, err := net.Dial("tcp", "127.0.0.1:"+w.port); err == nil {
			conn.Close()
			time.Sleep(100 * time.Millisecond)
			data, _ = os.ReadFile(log)
			up = !bytes.Contains(data, []byte("Shepherdr stopped"))
		}
	}
	go w.followHome()
	w.program = w.command(os.Getenv("SIDE_BLOOD"), w.runs.path, w.folder+"/run/herdr-core/side.sock", w.folder+"/home")
	w.input, err = w.program.StdinPipe()
	must(err)
	output, err := w.program.StdoutPipe()
	must(err)
	must(w.program.Start())
	go func() {
		reader := bufio.NewReaderSize(output, 1<<20)
		for {
			line, err := reader.ReadString('\n')
			if err != nil {
				return
			}
			who, text, _ := strings.Cut(strings.TrimSuffix(line, "\n"), " ")
			w.mu.Lock()
			switch {
			case who == "home":
				w.home[1], w.changed[1] = text, time.Now()
			case text == "end":
				w.ended[who] = true
			default:
				w.seen[who] = append(w.seen[who], text)
			}
			w.mu.Unlock()
		}
	}()
}

func (w *world) stop() {
	if w.server != nil && w.server.Process != nil {
		_ = w.server.Process.Signal(syscall.SIGTERM)
		_ = w.server.Wait()
	}
	if w.program != nil && w.program.Process != nil {
		w.input.Close()
		done := make(chan error, 1)
		go func() { done <- w.program.Wait() }()
		select {
		case err := <-done:
			if err != nil {
				w.t.Errorf("the Blood program: %v", err)
			}
		case <-time.After(20 * time.Second):
			_ = w.program.Process.Kill()
			w.t.Error("the Blood program doesn't end")
		}
	}
	w.goes.stop()
	w.runs.stop()
	w.t.Logf("%d equal, %d different", w.equal, w.bad)
	if w.equal == 0 {
		w.t.Error("nothing was compared")
	}
}

var epochText = regexp.MustCompile(`"epoch":"[0-9a-f]*"`)

func (w *world) followHome() {
	conn, _, err := websocket.DefaultDialer.Dial("ws://127.0.0.1:"+w.port+"/api/home", http.Header{"Origin": {"http://127.0.0.1:" + w.port}})
	must(err)
	for {
		_, data, err := conn.ReadMessage()
		if err != nil {
			return
		}
		// The same connection also carries shared files, tickets and heartbeats.
		var home struct{ TUI json.RawMessage }
		if json.Unmarshal(data, &home) != nil || home.TUI == nil {
			continue
		}
		w.mu.Lock()
		w.home[0], w.changed[0] = strings.TrimSpace(epochText.ReplaceAllString(string(data), `"epoch":""`)), time.Now()
		w.mu.Unlock()
	}
}

// homes compares both Homes once neither has changed for a while.
func (w *world) homes(what string) {
	w.t.Helper()
	until := time.Now().Add(8 * time.Second)
	for {
		time.Sleep(50 * time.Millisecond)
		w.mu.Lock()
		home, changed := w.home, w.changed
		w.mu.Unlock()
		if home[0] == "" || home[1] == "" || time.Since(changed[0]) < 700*time.Millisecond || time.Since(changed[1]) < 700*time.Millisecond {
			if time.Now().Before(until) {
				continue
			}
		}
		// Each tries again once a second, in its own time.
		if home[0] == home[1] || time.Now().After(until) || time.Since(changed[0]) > 2500*time.Millisecond && time.Since(changed[1]) > 2500*time.Millisecond {
			w.same(what, home[0], home[1])
			return
		}
	}
}

func (w *world) same(what, one, other string) {
	w.t.Helper()
	if one == other {
		w.equal++
		if os.Getenv("SIDE_SHOW") != "" {
			w.t.Logf("%s: both\n        %.600s", what, one)
		}
		return
	}
	w.bad++
	at := 0
	for at < min(len(one), len(other)) && one[at] == other[at] {
		at++
	}
	at = max(0, at-100)
	w.t.Errorf("%s: differs from byte %d of %d and %d\n  Go    %.700s\n  Blood %.700s", what, at, len(one), len(other), one[at:], other[at:])
}

func (w *world) order(text string) {
	_, err := io.WriteString(w.input, text+"\n")
	must(err)
}

// twin is one page of each.
type twin struct {
	w      *world
	what   string
	number string
	conn   *websocket.Conn
	mu     sync.Mutex
	seen   []string
	closed bool
	// The panes and terminals of the two, if they aren't the same.
	names [2][2]string
}

func query(name [2]string, rest string) string {
	return "pane=" + name[0] + "&terminal=" + name[1] + "&" + rest
}

func (w *world) open(what string, names [2][2]string, rest string) *twin {
	w.pages++
	t := &twin{w: w, what: what, number: strconv.Itoa(w.pages), names: names}
	conn, response, err := websocket.DefaultDialer.Dial("ws://127.0.0.1:"+w.port+"/api/terminal?herdr=tui&"+query(names[0], rest), http.Header{"Origin": {"http://127.0.0.1:" + w.port}})
	w.order("open " + t.number + " " + query(names[1], rest))
	if err != nil {
		if response == nil {
			w.t.Fatalf("%s: Shepherdr can't be reached: %v", what, err)
		}
		body, _ := io.ReadAll(response.Body)
		t.seen, t.closed = []string{fmt.Sprintf("refused %d %s", response.StatusCode, strings.TrimSpace(string(body)))}, true
		return t
	}
	t.conn = conn
	conn.SetPingHandler(func(data string) error {
		t.mu.Lock()
		defer t.mu.Unlock()
		t.seen = append(t.seen, "ping")
		return conn.WriteControl(websocket.PongMessage, []byte(data), time.Now().Add(time.Second))
	})
	go func() {
		for {
			_, data, err := conn.ReadMessage()
			t.mu.Lock()
			if err != nil {
				t.closed = true
				t.mu.Unlock()
				return
			}
			// A line break is a part of the message.
			t.seen = append(t.seen, strings.ReplaceAll(string(data), "\n", "<LF>"))
			t.mu.Unlock()
		}
	}()
	return t
}

func (t *twin) send(text string) {
	if t.conn != nil {
		t.mu.Lock()
		_ = t.conn.WriteMessage(websocket.TextMessage, []byte(text))
		t.mu.Unlock()
	}
	t.w.order("say " + t.number + " " + text)
}

func (t *twin) leave() {
	if t.conn != nil {
		t.conn.Close()
	}
	t.w.order("leave " + t.number)
}

func (t *twin) got() (one, other []string, ends [2]bool) {
	t.mu.Lock()
	one, ends[0] = slices.Clone(t.seen), t.closed
	t.mu.Unlock()
	t.w.mu.Lock()
	other, ends[1] = slices.Clone(t.w.seen[t.number]), t.w.ended[t.number]
	t.w.mu.Unlock()
	return one, other, ends
}

// until waits until both pages have a message with this text, or are ended if
// it is empty.
func (t *twin) until(text string) {
	t.w.t.Helper()
	for range 600 {
		one, other, ends := t.got()
		has := func(messages []string) bool {
			return slices.ContainsFunc(messages, func(message string) bool { return strings.Contains(message, text) })
		}
		if text == "" && ends[0] && ends[1] || text != "" && has(one) && has(other) {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.w.t.Logf("%s: waited too long for %q", t.what, text)
}

var handleText = regexp.MustCompile(`"handle":"[0-9a-f]{64}"`)

// plain takes out what may differ: heartbeats, whose number is compared by
// itself, the secret handle, and which of three texts says that the terminal
// is gone. Today's program notices that in three places at about the same
// time, and any of them can be first.
func plain(messages []string) (out []string, beats int) {
	for _, message := range messages {
		switch {
		case message == "ping":
		case message == `{"type":"terminal.heartbeat"}<LF>`:
			beats++
		default:
			message = handleText.ReplaceAllString(message, `"handle":"secret"`)
			out = append(out, message)
		}
	}
	return out, beats
}

func gone(messages []string) []string {
	for index, message := range messages {
		for _, text := range []string{"This terminal was replaced", "Herdr terminal stream exited"} {
			messages[index] = strings.Replace(message, text, "This terminal is no longer current", 1)
			message = messages[index]
		}
	}
	return messages
}

// compare holds all that the two pages got against each other.
func (t *twin) compare(terminalGone bool) {
	t.w.t.Helper()
	one, other, ends := t.got()
	a, beatsA := plain(one)
	b, beatsB := plain(other)
	if terminalGone {
		a, b = gone(a), gone(b)
	}
	for index := range b {
		b[index] = strings.NewReplacer(t.names[1][0], t.names[0][0], t.names[1][1], t.names[0][1]).Replace(b[index])
	}
	t.w.same(t.what, strings.Join(a, "\n        "), strings.Join(b, "\n        "))
	t.w.same(t.what+": ended", fmt.Sprint(ends[0]), fmt.Sprint(ends[1]))
	if beatsA-beatsB > 1 || beatsB-beatsA > 1 {
		t.w.same(t.what+": heartbeats", fmt.Sprint(beatsA), fmt.Sprint(beatsB))
	}
}

var attachText = regexp.MustCompile(`terminal attach ended: terminal [a-z0-9_]+ not found`)

// passed checks against what the real herdr wrote and got: each page has every
// frame of its own herdr, and both programs sent theirs the same. Herdr splits
// what a terminal prints into frames as its own clock has it, so the frames of
// two terminals can differ though they show the same. Then only the rest of
// the messages is compared.
func (t *twin) passed(terminalGone bool) {
	t.w.t.Helper()
	one, other, _ := t.got()
	sent := [2]string{}
	apart := func(messages []string) (frames, rest []string) {
		for _, message := range messages {
			if strings.Contains(message, `"type":"terminal.frame"`) {
				frames = append(frames, message)
			} else {
				rest = append(rest, message)
			}
		}
		return frames, rest
	}
	for index, who := range []string{"go", "blood"} {
		path := t.w.folder + "/plays/" + who + ".log"
		data, err := os.ReadFile(path)
		must(err)
		must(os.Truncate(path, 0))
		out, in := []string{}, []string{}
		for line := range strings.Lines(string(data)) {
			line = strings.TrimSpace(line)
			if text, ok := strings.CutPrefix(line, "out "); ok && strings.Contains(text, `"type":"terminal.frame"`) {
				out = append(out, text)
			} else if !ok {
				in = append(in, line)
			}
		}
		frames, _ := apart([][]string{one, other}[index])
		t.w.same(t.what+": every frame of its herdr, "+who, strings.Join(out, "\n"), strings.Join(frames, "\n"))
		if terminalGone && len(in) > 1 {
			// herdr may be gone before it reads the last line.
			in = slices.DeleteFunc(in, func(line string) bool { return strings.Contains(line, "terminal.release") })
		}
		sent[index] = strings.ReplaceAll(strings.Join(in, "\n"), t.names[1][1], t.names[0][1])
	}
	t.w.same(t.what+": what herdr got", sent[0], sent[1])
	framesA, a := apart(one)
	framesB, b := apart(other)
	if strings.Join(framesA, "\n") != strings.Join(framesB, "\n") {
		t.w.t.Logf("%s: Herdr split it into %d and %d frames", t.what, len(framesA), len(framesB))
	}
	a, beatsA := plain(a)
	b, beatsB := plain(b)
	if terminalGone {
		a, b = gone(a), gone(b)
		for _, messages := range [][]string{a, b} {
			for index := range messages {
				messages[index] = attachText.ReplaceAllString(messages[index], "This terminal is no longer current")
			}
		}
	}
	for index := range b {
		b[index] = strings.ReplaceAll(b[index], t.names[1][1], t.names[0][1])
	}
	t.w.same(t.what, strings.Join(a, "\n"), strings.Join(b, "\n"))
	if beatsA-beatsB > 1 || beatsB-beatsA > 1 {
		t.w.same(t.what+": heartbeats", fmt.Sprint(beatsA), fmt.Sprint(beatsB))
	}
}

// read compares what Reader gets.
func (w *world) read(what string, names [2][2]string, rest string) {
	w.t.Helper()
	request, err := http.NewRequest(http.MethodGet, "http://127.0.0.1:"+w.port+"/api/terminal/read?herdr=tui&"+query(names[0], rest), nil)
	must(err)
	w.pages++
	number := strconv.Itoa(w.pages)
	w.order("read " + number + " " + query(names[1], rest))
	response, err := http.DefaultClient.Do(request)
	must(err)
	body, err := io.ReadAll(response.Body)
	must(err)
	response.Body.Close()
	want := strings.TrimSpace(string(body))
	if response.StatusCode != http.StatusOK {
		want = fmt.Sprintf("refused %d %s", response.StatusCode, want)
	}
	w.same(what, want, strings.ReplaceAll(w.answer(number), names[1][1], names[0][1]))
}

func (w *world) answer(number string) string {
	for range 1000 {
		w.mu.Lock()
		seen := slices.Clone(w.seen[number])
		w.mu.Unlock()
		if len(seen) > 0 {
			return seen[0]
		}
		time.Sleep(10 * time.Millisecond)
	}
	return "no answer"
}

// logs compares what the stand-in was started with and got from each, and
// starts new ones.
func (w *world) logs(what string) {
	w.t.Helper()
	logs := [2]string{}
	for index, who := range []string{"go", "blood"} {
		data, err := os.ReadFile(w.folder + "/plays/" + who + ".log")
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			must(err)
		}
		logs[index] = string(data)
		_ = os.Truncate(w.folder+"/plays/"+who+".log", 0)
	}
	// How long it is left alone after the end of its input, within a quarter
	// of a second.
	still := func(log string) int { return strings.Count(log, "still there\n") }
	if a, b := still(logs[0]), still(logs[1]); a-b > 1 || b-a > 1 {
		w.same(what+": how long it is left alone", fmt.Sprint(a), fmt.Sprint(b))
	}
	for index := range logs {
		logs[index] = strings.ReplaceAll(logs[index], "still there\n", "")
	}
	w.same(what+": what herdr got", logs[0], logs[1])
}
