package main

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/gorilla/websocket"

	"github.com/luiscleto/shepherdr/internal/oracle/browser"
)

// world is the isolated Herdr Core and Shepherdr of this recording.
type world struct {
	folder string // everything is in here
	core   string // herdr-core, called as hc
	server string // shepherdr
	port   string
	app    string // herdr-app, or empty for none
	env    []string
	signIn string // the public origin, or empty for no sign-in
	cookie string // sent by the pages that open from now on

	browser  *browser.Browser
	between  *between
	process  *exec.Cmd
	scene    *scene
	hosts    string
	stopping bool
}

var running *world

func newWorld(folder, core, server, app, port string) *world {
	w := &world{folder: folder, core: core, server: server, app: app, port: port}
	for _, name := range []string{"home", "run", "config", "data", "state", "cache", "tmp", "bin"} {
		check(os.MkdirAll(filepath.Join(folder, name), 0o700))
	}
	w.env = []string{
		"HOME=" + folder + "/home", "XDG_RUNTIME_DIR=" + folder + "/run", "XDG_CONFIG_HOME=" + folder + "/config", "XDG_DATA_HOME=" + folder + "/data",
		"XDG_STATE_HOME=" + folder + "/state", "XDG_CACHE_HOME=" + folder + "/cache", "TMPDIR=" + folder + "/tmp", "PATH=" + folder + "/bin",
		"HC_SESSION=record", "HERDR_RELEASES_URL=http://127.0.0.1:9", "LANG=C.UTF-8", "TERM=xterm-256color", "SHELL=/bin/sh", "TZ=UTC",
	}
	running = w
	return w
}

func (w *world) hc(arguments ...string) string {
	command := exec.Command(w.core, arguments...)
	command.Args[0] = "hc"
	command.Env, command.Dir = w.env, w.folder+"/home"
	output, err := command.CombinedOutput()
	if err != nil {
		fail(fmt.Errorf("hc %s: %w: %s", strings.Join(arguments, " "), err, output))
	}
	return string(output)
}

func (w *world) startCore() { w.hc("server", "start") }
func (w *world) stopCore()  { w.hc("server", "stop") }

// call is one plain request on Herdr Core's own socket, past the recording.
func (w *world) call(method string, params any) json.RawMessage {
	conn, err := net.Dial("unix", w.folder+"/run/herdr-core/record.sock")
	check(err)
	defer conn.Close()
	reader := bufio.NewReader(conn)
	var result json.RawMessage
	for index, each := range []map[string]any{{"method": "hello", "params": map[string]any{"generation": 1}}, {"method": method, "params": params}} {
		each["jsonrpc"], each["id"] = "2.0", index
		_, err := conn.Write(append(encode(each), '\n'))
		check(err)
		line, err := reader.ReadBytes('\n')
		check(err)
		var reply struct {
			Result json.RawMessage
			Error  json.RawMessage
		}
		check(json.Unmarshal(line, &reply))
		if reply.Error != nil {
			fail(fmt.Errorf("%s: %s", method, reply.Error))
		}
		result = reply.Result
	}
	return result
}

// layout writes the Herdr app's layout document, as the app would.
func (w *world) layout(spaces any) {
	var value any
	if spaces != nil {
		value = map[string]any{"version": 5, "spaces": spaces}
	}
	w.document(value)
}

func (w *world) document(value any) {
	var saved struct{ Version uint64 }
	check(json.Unmarshal(w.call("doc.get", map[string]any{"name": "herdr-app"}), &saved))
	w.call("doc.set", map[string]any{"name": "herdr-app", "value": value, "version": saved.Version})
}

// run starts a program in a new terminal and returns its address.
func (w *world) run(folder string, labels map[string]string, more map[string]any, argv ...string) string {
	params := map[string]any{"cwd": folder, "argv": argv, "keep": true, "no_notify": true, "no_parent": true}
	if labels != nil {
		params["labels"] = labels
	}
	for key, value := range more {
		params[key] = value
		if key == "parent" {
			delete(params, "no_parent")
		}
	}
	var result struct{ Address string }
	check(json.Unmarshal(w.call("terminal.run", params), &result))
	return result.Address
}

// tell types one line into a stand-in program. What isn't a letter goes as
// \0 and octal digits, which the program's printf reads.
func (w *world) tell(terminal, line string) {
	keys := []string{}
	for index := range len(line) {
		switch b := line[index]; {
		case b == ' ':
			keys = append(keys, "space")
		case b >= 'a' && b <= 'z':
			keys = append(keys, string(b))
		default:
			keys = append(keys, strings.Split(fmt.Sprintf("\\0%03o", b), "")...)
		}
	}
	w.call("terminal.keys", map[string]any{"terminal": terminal, "keys": append(keys, "enter")})
}

func (w *world) label(terminal string, labels map[string]string) {
	w.call("terminal.label", map[string]any{"terminal": terminal, "labels": labels})
}

func (w *world) kill(terminal string) {
	w.call("terminal.kill", map[string]any{"terminal": terminal})
}

// startServer runs Shepherdr without sign-in and follows Herdr Core through
// the recording, on Shepherdr's default socket.
func (w *world) startServer(arguments ...string) {
	check(os.MkdirAll(w.folder+"/run/herdr-core", 0o700))
	log, err := os.OpenFile(w.folder+"/shepherdr.log", os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	check(err)
	defer log.Close()
	signIn := "-no-sign-in"
	if w.signIn != "" {
		signIn = "-public-origin=" + w.signIn
	}
	command := exec.Command(w.server, append([]string{"-listen", "127.0.0.1:" + w.port, signIn, "-herdr-socket", w.folder + "/run/no-tui.sock", "-log-level", "debug"}, arguments...)...)
	command.Env, command.Dir = w.env, w.folder+"/home"
	command.Stdout, command.Stderr = log, log
	if conn, err := net.Dial("tcp", "127.0.0.1:"+w.port); err == nil {
		conn.Close()
		fail(fmt.Errorf("port %s is taken", w.port))
	}
	check(command.Start())
	w.process = command
	for range 100 {
		if conn, err := net.Dial("tcp", "127.0.0.1:"+w.port); err == nil {
			conn.Close()
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	fail(fmt.Errorf("Shepherdr didn't start, see %s", log.Name()))
}

func (w *world) stopServer() {
	if w.process == nil {
		return
	}
	_ = w.process.Process.Signal(syscall.SIGTERM)
	_ = w.process.Wait()
	w.process = nil
}

func stopAll() {
	if running == nil {
		return
	}
	if running.browser != nil {
		running.browser.Stop()
		running.browser = nil
	}
	running.stopServer()
	if running.stopping {
		return
	}
	running.stopping = true
	running.finish()
}

func (w *world) startBetween(s *scene) {
	w.scene = s
	w.between = &between{path: w.folder + "/run/herdr-core/default.sock", core: w.folder + "/run/herdr-core/record.sock", scene: s}
	w.between.start()
}

func newScene(name string) *scene {
	fmt.Println(name)
	return &scene{name: name, beats: map[string]int{}, last: time.Now()}
}

// page is one WebSocket as the browser opens it.
type page struct {
	scene  *scene
	name   string
	conn   *websocket.Conn
	mu     sync.Mutex
	closed chan struct{}
	seen   []string
}

func (w *world) open(path string) *page {
	s := w.scene
	s.mu.Lock()
	s.pages++
	p := &page{scene: s, name: strconv.Itoa(s.pages), closed: make(chan struct{})}
	s.mu.Unlock()
	s.add("page", p.name, "page", "open", "", "", []byte(path))
	header := http.Header{"Origin": {"http://127.0.0.1:" + w.port}}
	if w.signIn != "" {
		header = http.Header{"Origin": {w.signIn}, "Host": {strings.TrimPrefix(w.signIn, "https://")}}
	}
	if w.cookie != "" {
		header["Cookie"] = []string{w.cookie}
	}
	conn, response, err := websocket.DefaultDialer.Dial("ws://127.0.0.1:"+w.port+path, header)
	if err != nil {
		body := ""
		if response != nil {
			data, _ := io.ReadAll(response.Body)
			body = response.Status + "\n" + string(data)
		}
		s.add("page", p.name, "shepherdr", "refused", "", "", []byte(body))
		close(p.closed)
		return p
	}
	p.conn = conn
	conn.SetPingHandler(func(data string) error {
		s.add("page", p.name, "shepherdr", "message", "", "ping", []byte(data))
		p.mu.Lock()
		defer p.mu.Unlock()
		err := conn.WriteControl(websocket.PongMessage, []byte(data), time.Now().Add(time.Second))
		s.add("page", p.name, "page", "message", "", "pong", []byte(data))
		return err
	})
	go func() {
		defer close(p.closed)
		for {
			kind, data, err := conn.ReadMessage()
			if err != nil {
				text := "without a close message"
				if closed, ok := err.(*websocket.CloseError); ok && closed.Code != websocket.CloseAbnormalClosure {
					text = fmt.Sprintf("close message %d %s", closed.Code, closed.Text)
				}
				s.add("page", p.name, "shepherdr", "end", "", "", []byte(text))
				return
			}
			p.mu.Lock()
			p.seen = append(p.seen, string(data))
			p.mu.Unlock()
			s.add("page", p.name, "shepherdr", "message", "", map[int]string{1: "text", 2: "binary"}[kind], data)
		}
	}()
	return p
}

func (p *page) send(text string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	written := []byte(text)
	if len(written) > 2000 {
		written = []byte(fmt.Sprintf("(%d bytes) %s…", len(text), text[:100]))
	}
	p.scene.add("page", p.name, "page", "message", "", "text", written)
	if p.conn == nil {
		fail(fmt.Errorf("the page wasn't opened, so it can't send"))
	}
	_ = p.conn.WriteMessage(websocket.TextMessage, []byte(text))
}

func (p *page) sendBinary(data []byte) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.scene.add("page", p.name, "page", "message", "", "binary", data)
	_ = p.conn.WriteMessage(websocket.BinaryMessage, data)
}

// glance opens Home, waits for what it gets first and leaves.
func (w *world) glance() {
	p := w.open("/api/home")
	time.Sleep(500 * time.Millisecond)
	p.close()
}

func (p *page) close() {
	if p.conn == nil {
		return
	}
	select {
	case <-p.closed:
		return
	default:
	}
	p.scene.add("page", p.name, "page", "end", "", "", nil)
	p.conn.Close()
	<-p.closed
}

// ask sends one plain request and writes down the whole reply as it came.
func (w *world) ask(what, request string) {
	w.askWhole(what, strings.ReplaceAll(request, "\n", "\r\n")+"\r\n\r\n")
}

func (w *world) askWhole(what, request string) {
	conn, err := net.Dial("tcp", "127.0.0.1:"+w.port)
	check(err)
	defer conn.Close()
	w.scene.mu.Lock()
	w.scene.pages++
	name := strconv.Itoa(w.scene.pages)
	w.scene.mu.Unlock()
	w.scene.add("page", name, "page", "request", "", what, []byte(request))
	_, err = conn.Write([]byte(request))
	check(err)
	// Shepherdr keeps some connections open after its reply, which is whole
	// long before this.
	_ = conn.SetReadDeadline(time.Now().Add(1500 * time.Millisecond))
	reply, _ := io.ReadAll(conn)
	w.scene.add("page", name, "shepherdr", "reply", "", what, reply)
}

// client is one frame as a browser sends it, always with the same mask.
func client(first byte, payload string) []byte {
	mask := [4]byte{1, 2, 3, 4}
	frame := []byte{first}
	if len(payload) < 126 {
		frame = append(frame, 0x80|byte(len(payload)))
	} else {
		frame = append(frame, 0x80|126, byte(len(payload)>>8), byte(len(payload)))
	}
	frame = append(frame, mask[:]...)
	for index := range len(payload) {
		frame = append(frame, payload[index]^mask[index%4])
	}
	return frame
}

// askBytes opens a WebSocket by hand, sends frames once the first messages
// came, and writes down every byte until Shepherdr ends the connection.
func (w *world) askBytes(what, opening string, frames [][]byte) {
	conn, err := net.Dial("tcp", "127.0.0.1:"+w.port)
	check(err)
	defer conn.Close()
	opening = strings.ReplaceAll(opening, "\n", "\r\n") + "\r\n\r\n"
	_, err = conn.Write([]byte(opening))
	check(err)
	_ = conn.SetReadDeadline(time.Now().Add(600 * time.Millisecond))
	first, _ := io.ReadAll(conn)
	sent := bytes.Join(frames, nil)
	_, err = conn.Write(sent)
	check(err)
	_ = conn.SetReadDeadline(time.Now().Add(1200 * time.Millisecond))
	then, err := io.ReadAll(conn)
	end := "ended by Shepherdr"
	if err != nil {
		end = "still open"
	}
	w.scene.mu.Lock()
	w.scene.pages++
	name := strconv.Itoa(w.scene.pages)
	w.scene.mu.Unlock()
	if what == "a ping, then a close with 1000" {
		w.scene.add("page", name, "page", "bytes", "", what, []byte(opening))
		w.scene.add("page", name, "shepherdr", "bytes", "", what, first)
	}
	w.scene.add("page", name, "page", "bytes", "", what, sent)
	w.scene.add("page", name, "shepherdr", "bytes", "", what, then)
	w.scene.add("page", name, "shepherdr", "end", "", what, []byte(end))
}

// attach is another viewer of a terminal, such as the Herdr app, on Herdr
// Core's own socket.
func (w *world) attach(terminal string, cols, rows int) net.Conn {
	conn, err := net.Dial("unix", w.folder+"/run/herdr-core/record.sock")
	check(err)
	_, err = conn.Write(append(encode(map[string]any{"jsonrpc": "2.0", "id": 0, "method": "hello", "params": map[string]any{"generation": 1, "framed": true}}), '\n'))
	check(err)
	go func() { _, _ = io.Copy(io.Discard, conn) }()
	payload := encode(map[string]any{"jsonrpc": "2.0", "id": 1, "method": "terminal.attach", "params": map[string]any{"terminal": terminal, "cols": cols, "rows": rows, "observe": false}})
	frame := binary.LittleEndian.AppendUint32(make([]byte, 5), uint32(len(payload)))
	_, err = conn.Write(append(frame, payload...))
	check(err)
	return conn
}

func (w *world) coreID() string {
	var status struct{ Core struct{ ID string } }
	check(json.Unmarshal(w.call("server.status", map[string]any{}), &status))
	return status.Core.ID
}
