// Command messages records what the browser, Shepherdr and a real Herdr Core
// say to each other. It starts its own Herdr Core and Shepherdr in $TMPDIR and
// puts itself between them.
package main

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/luiscleto/shepherdr/internal/oracle"
)

// scene is one file: everything said, in the order it was heard.
type scene struct {
	mu        sync.Mutex
	name      string
	rows      [][]string
	last      time.Time
	beats     map[string]int
	connected int
	pages     int
}

var columns = []string{"step", "between", "connection", "from", "form", "channel", "kind", "payload"}

func (s *scene) add(between, connection, from, form, channel, kind string, payload []byte) {
	s.mu.Lock()
	defer s.mu.Unlock()
	// Heartbeats come for as long as a step takes, so only the first two of each
	// kind on a connection are kept.
	if beat := between + connection + from + kind + form; isBeat(kind, payload) {
		if s.beats[beat]++; s.beats[beat] > 2 {
			return
		}
	} else {
		s.last = time.Now()
	}
	s.rows = append(s.rows, []string{strconv.Itoa(s.steps()), between, connection, from, form, channel, kind, string(hide(payload))})
}

func isBeat(kind string, payload []byte) bool {
	return kind == "ping" || kind == "pong" || bytes.Contains(payload[:min(len(payload), 80)], []byte(`"method":"heartbeat"`)) ||
		bytes.Contains(payload[:min(len(payload), 80)], []byte(`.heartbeat"`))
}

func (s *scene) steps() int {
	count := 0
	for _, row := range s.rows {
		if row[4] == "step" {
			count++
		}
	}
	return count
}

// step names what happens next, does it and waits until nothing more is said.
func (s *scene) step(name string, act func()) {
	s.begin(name, act)
	s.settle(1300 * time.Millisecond)
}

// repeats is a step after which Shepherdr tries again every second without
// end, so it is watched for a fixed time.
func (s *scene) repeats(name string, act func()) {
	s.begin(name, act)
	time.Sleep(2500 * time.Millisecond)
}

func (s *scene) begin(name string, act func()) {
	s.mu.Lock()
	s.rows = append(s.rows, []string{strconv.Itoa(s.steps() + 1), "", "", "", "step", "", "", name})
	s.last = time.Now()
	s.mu.Unlock()
	fmt.Println("  ", name)
	if act != nil {
		act()
	}
}

// settle waits until nothing was said for a while.
func (s *scene) settle(quiet time.Duration) {
	for limit := time.Now().Add(20 * time.Second); time.Now().Before(limit); time.Sleep(50 * time.Millisecond) {
		s.mu.Lock()
		still := time.Since(s.last) > quiet
		s.mu.Unlock()
		if still {
			return
		}
	}
	fail(errors.New("it never became quiet"))
}

func (s *scene) save(folder string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out strings.Builder
	out.WriteString(strings.Join(columns, "\t") + "\n")
	seen := map[string]int{}
	for index, row := range s.rows {
		// The same long reply is written once. Later ones name its line.
		payload := row[7]
		if id := replyID.FindString(payload); len(payload) > 300 && id != "" {
			key := strings.Replace(payload, id, "", 1)
			if line, found := seen[key]; found {
				row[6], row[7] = "same as line "+strconv.Itoa(line), id
			} else {
				seen[key] = index + 2
			}
		}
		for at, field := range row {
			if at > 0 {
				out.WriteByte('\t')
			}
			out.WriteString(oracle.Escape(field))
		}
		out.WriteByte('\n')
	}
	text := out.String()
	for _, private := range privateWords {
		if strings.Contains(strings.ToLower(text), strings.ToLower(private)) {
			fail(fmt.Errorf("%s holds the private word %q", s.name, private))
		}
	}
	check(os.WriteFile(filepath.Join(folder, s.name+".tsv"), []byte(text), 0o644))
	fmt.Println(s.name, len(text), "bytes")
}

var replyID = regexp.MustCompile(`"id":\d+`)

// hidden are the texts of this machine that must not be kept. Each is replaced
// by one of the same length, so that lengths in the messages stay right.
var hidden [][2][]byte
var privateWords []string

func hideText(text, instead string) {
	if text == "" {
		return
	}
	instead += strings.Repeat("-", max(0, len(text)-len(instead)))
	hidden = append(hidden, [2][]byte{[]byte(text), []byte(instead[:len(text)])})
	privateWords = append(privateWords, text)
}

var random = regexp.MustCompile(`"(epoch|handle)":"[0-9a-f]{32,64}"`)

func hide(data []byte) []byte {
	for _, pair := range hidden {
		data = bytes.ReplaceAll(data, pair[0], pair[1])
	}
	return random.ReplaceAll(data, []byte(`"$1":"<$1>"`))
}

// between passes on what Shepherdr and Herdr Core say, and writes it down.
type between struct {
	mu       sync.Mutex
	listener net.Listener
	path     string
	core     string
	scene    *scene
	open     map[net.Conn]bool
}

func (b *between) start() {
	listener, err := net.Listen("unix", b.path)
	check(err)
	b.listener, b.open = listener, map[net.Conn]bool{}
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go b.serve(conn)
		}
	}()
}

// stop ends every connection and refuses new ones, as when Herdr Core dies.
func (b *between) stop() {
	b.listener.Close()
	b.mu.Lock()
	defer b.mu.Unlock()
	for conn := range b.open {
		conn.Close()
	}
}

func (b *between) serve(page net.Conn) {
	core, err := net.Dial("unix", b.core)
	if err != nil {
		page.Close()
		return
	}
	b.mu.Lock()
	b.scene.mu.Lock()
	b.scene.connected++
	name := strconv.Itoa(b.scene.connected)
	b.scene.mu.Unlock()
	b.open[page], b.open[core] = true, true
	b.mu.Unlock()
	var framed sync.Map
	pass := func(from string, source, target net.Conn) {
		defer source.Close()
		defer target.Close()
		reader := &heard{source: source}
		for {
			if _, on := framed.Load(from); on {
				header, err := reader.take(9)
				if err != nil {
					break
				}
				payload, err := reader.take(int(binary.LittleEndian.Uint32(header[5:])))
				if err != nil {
					break
				}
				kinds := []string{"data", "credit", "close", "resize"}
				kind := strconv.Itoa(int(header[4]))
				if int(header[4]) < len(kinds) {
					kind = kinds[header[4]]
				}
				b.scene.add("core", name, from, "frame", strconv.Itoa(int(binary.LittleEndian.Uint32(header))), kind, payload)
				if _, err := target.Write(append(header, payload...)); err != nil {
					break
				}
				continue
			}
			line, err := reader.line()
			if err != nil {
				break
			}
			// After a hello that asks for frames both sides send frames.
			if from == "shepherdr" && bytes.Contains(line, []byte(`"framed":true`)) {
				framed.Store("shepherdr", true)
				framed.Store("core-next", true)
			}
			if _, next := framed.LoadAndDelete("core-next"); from == "core" && next {
				framed.Store("core", true)
			} else if next {
				framed.Store("core-next", true)
			}
			b.scene.add("core", name, from, "line", "", "", line)
			if _, err := target.Write(line); err != nil {
				break
			}
		}
		b.scene.add("core", name, from, "end", "", "", nil)
	}
	go pass("shepherdr", page, core)
	pass("core", core, page)
	b.mu.Lock()
	delete(b.open, page)
	delete(b.open, core)
	b.mu.Unlock()
}

// heard reads whole lines and whole frames from one connection.
type heard struct {
	source net.Conn
	buffer []byte
}

func (h *heard) more() error {
	chunk := make([]byte, 64<<10)
	count, err := h.source.Read(chunk)
	h.buffer = append(h.buffer, chunk[:count]...)
	if count > 0 {
		return nil
	}
	if err == nil {
		err = io.ErrNoProgress
	}
	return err
}

func (h *heard) take(count int) ([]byte, error) {
	for len(h.buffer) < count {
		if err := h.more(); err != nil {
			return nil, err
		}
	}
	taken := bytes.Clone(h.buffer[:count])
	h.buffer = h.buffer[count:]
	return taken, nil
}

func (h *heard) line() ([]byte, error) {
	for from := 0; ; {
		if at := bytes.IndexByte(h.buffer[from:], '\n'); at >= 0 {
			return h.take(from + at + 1)
		}
		from = len(h.buffer)
		if err := h.more(); err != nil {
			return nil, err
		}
	}
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "messages:", err)
	stopAll()
	os.Exit(1)
}

func check(err error) {
	if err != nil {
		fail(err)
	}
}

func encode(value any) []byte {
	data, err := json.Marshal(value)
	check(err)
	return data
}
