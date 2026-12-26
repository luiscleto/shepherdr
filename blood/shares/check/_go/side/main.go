// Command side takes the orders of blood/shares/check with today's code. side.py builds it with
// `go build -overlay`, and compares the two.
package main

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"io"
	"log/slog"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/luiscleto/shepherdr/internal/herdr"
	"github.com/luiscleto/shepherdr/internal/server"
	"github.com/luiscleto/shepherdr/internal/shares"
	"github.com/luiscleto/shepherdr/internal/uploads"
)

type order struct {
	Do    string   `json:"do"`
	Words []string `json:"words"`
	N     int64    `json:"n"`
	M     int64    `json:"m"`
}

type answer struct {
	Error string          `json:"error"`
	Words []string        `json:"words"`
	Files []shares.Record `json:"files"`
}

var quiet = slog.New(slog.NewTextHandler(io.Discard, nil))

func say(a answer) {
	if a.Words == nil {
		a.Words = []string{}
	}
	if a.Files == nil {
		a.Files = []shares.Record{}
	}
	line, _ := json.Marshal(a)
	os.Stdout.Write(append(line, '\n'))
}

func words(values []string) string { return "[" + strings.Join(values, ", ") + "]" }

func limit(n int64) uploads.Limit {
	if n < 0 {
		return uploads.Limit{Unlimited: true}
	}
	return uploads.Limit{Bytes: n}
}

type tickets struct{}

func (tickets) Answer(ctx context.Context, source *shares.Source, space *shares.Space, request json.RawMessage) any {
	if string(request) == `"wait"` {
		<-ctx.Done()
		return nil
	}
	from := ""
	if source != nil {
		from = source.PaneID
	}
	return struct {
		Tickets bool            `json:"tickets"`
		From    string          `json:"from"`
		Echo    json.RawMessage `json:"echo"`
	}{true, from, request}
}

func (tickets) CanLink(number int) error {
	if number > 20 {
		return fmt.Errorf("there's no ticket #%d", number)
	}
	return nil
}

func (tickets) Link(number int, source *shares.Source, record shares.Record) error {
	if number == 13 {
		return errors.New("ticket #13 is closed.")
	}
	return nil
}

func main() {
	switch os.Args[1] {
	case "share":
		os.Exit(shares.RunShare(os.Args[2:], os.Stdout, os.Stderr, os.Getenv))
	case "ticket":
		request, _ := io.ReadAll(os.Stdin)
		line, err := shares.SendTicket(os.Args[2], os.Getenv, json.RawMessage(request))
		if err != nil {
			fmt.Print(err)
			os.Exit(1)
		}
		os.Stdout.Write([]byte(strings.TrimSuffix(string(line), "\n")))
	case "small":
		data, err := shares.SideSmall(os.Args[2])
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(3)
		}
		os.Stdout.Write(data)
	case "note":
		fmt.Print(shares.AgentNote)
	case "defaults":
		folder, folderErr := shares.DefaultDirectory(os.Getenv, "linux")
		socket, socketErr := shares.DefaultSocketPath(os.Getenv)
		state, stateErr := uploads.DefaultStatePath()
		for _, each := range []struct {
			path string
			err  error
		}{{folder, folderErr}, {socket, socketErr}, {state, stateErr}} {
			if each.err != nil {
				fmt.Println("error:", each.err)
			} else {
				fmt.Println(each.path)
			}
		}
	case "near":
		near(os.Args[2], os.Args[3])
	case "serve":
		serve(os.Args[2:])
	case "orders":
		orders()
	}
}

// near says how far apart two pictures are: their sizes, kinds, and the largest and the average
// difference of a color, of 255.
func near(one, two string) {
	open := func(path string) (image.Image, string) {
		file, err := os.Open(path)
		if err != nil {
			fmt.Println(err)
			os.Exit(1)
		}
		defer file.Close()
		picture, kind, err := image.Decode(file)
		if err != nil {
			fmt.Println(err)
			os.Exit(1)
		}
		return picture, kind
	}
	a, kindA := open(one)
	b, kindB := open(two)
	if a.Bounds() != b.Bounds() || kindA != kindB {
		fmt.Println("different", kindA, a.Bounds(), kindB, b.Bounds())
		os.Exit(1)
	}
	most, sum, count := 0, 0, 0
	for y := range a.Bounds().Dy() {
		for x := range a.Bounds().Dx() {
			r1, g1, b1, a1 := a.At(x, y).RGBA()
			r2, g2, b2, a2 := b.At(x, y).RGBA()
			for _, pair := range [][2]uint32{{r1, r2}, {g1, g2}, {b1, b2}, {a1, a2}} {
				d := int(pair[0]>>8) - int(pair[1]>>8)
				if d < 0 {
					d = -d
				}
				most, sum, count = max(most, d), sum+d, count+1
			}
		}
	}
	fmt.Printf("%s %dx%d most %d average %.2f\n", kindA, a.Bounds().Dx(), a.Bounds().Dy(), most, float64(sum)/float64(count))
}

func serve(arguments []string) {
	number := func(text string) int64 { n, _ := strconv.ParseInt(text, 10, 64); return n }
	store, err := shares.Open(arguments[0], limit(number(arguments[2])), limit(number(arguments[3])), quiet)
	if err != nil {
		say(answer{Error: err.Error()})
		os.Exit(1)
	}
	defer store.Close()
	listener, err := shares.Listen(arguments[1])
	if err != nil {
		say(answer{Error: err.Error()})
		os.Exit(1)
	}
	lookup := func(ctx context.Context, name string) (shares.Terminal, bool, error) {
			if name != "p1" {
				return shares.Terminal{}, false, nil
			}
			return shares.Terminal{PID: int(number(arguments[6])), PaneID: "p1", TerminalID: "t1", Place: "Harbour · main", Tab: "Tab 1", Agent: "claude", Status: "idle"}, true, nil
	}
	herdrs := shares.Herdrs{TUISocket: "/side/herdr.sock", TUI: lookup, CoreSocket: "/side/core.sock", Core: lookup}
	service := &shares.Service{
		Store: store, Origin: arguments[5], MinRate: number(arguments[4]), Logger: quiet, Tickets: tickets{}, Attribute: herdrs.Attribute,
		Shared: func(records []shares.Record) { say(answer{Words: []string{"shared"}, Files: records}) },
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { service.Serve(ctx, listener); close(done) }()
	say(answer{Words: []string{"ready"}})
	io.Copy(io.Discard, os.Stdin)
	cancel()
	<-done
}

func orders() {
	lines := bufio.NewReader(os.Stdin)
	next := func() (order, bool) {
		line, err := lines.ReadBytes('\n')
		var o order
		return o, err == nil && json.Unmarshal(line, &o) == nil
	}
	reply := func(words []string, err error) {
		if err != nil {
			say(answer{Error: err.Error()})
			return
		}
		say(answer{Words: words})
	}
	for {
		o, ok := next()
		if !ok {
			return
		}
		switch o.Do {
		case "open":
			store, err := shares.Open(o.Words[0], limit(o.N), limit(o.M), quiet)
			if err != nil {
				say(answer{Error: err.Error()})
				continue
			}
			current = limit(o.N)
			store.SetCurrent(func(shares.Source) bool { return true })
			say(answer{Files: store.List()})
			storeOrders(store, next)
			store.Close()
			say(answer{})
		case "uopen":
			manager, err := uploads.Open(o.Words[0], o.Words[1], quiet)
			if err != nil {
				say(answer{Error: err.Error()})
				continue
			}
			say(answer{})
			uploadOrders(manager, next)
			manager.Close()
			say(answer{})
		case "submission":
			reply(server.SideSubmission(o.Words[1:], o.Words[0]))
		case "insertion":
			reply(server.SideInsertion(o.Words))
		case "limit":
			value, err := uploads.ParseLimit(o.Words[0])
			n := value.Bytes
			if value.Unlimited {
				n = -1
			}
			reply([]string{strconv.FormatInt(n, 10)}, err)
		}
	}
}

var current uploads.Limit

func storeOrders(store *shares.Store, next func() (order, bool)) {
	type viewer int64
	for {
		o, ok := next()
		if !ok {
			return
		}
		switch o.Do {
		case "close":
			return
		case "list":
			say(answer{Files: store.List()})
		case "keep":
			say(keep(store, o))
		case "delete":
			deleted, gone, err := store.Delete(o.Words)
			a := answer{Words: []string{words(deleted), words(gone)}}
			if err != nil {
				a.Error = err.Error()
			}
			say(a)
		case "show":
			view := shares.View{All: true}
			if len(o.Words) > 0 {
				view = shares.View{Handle: o.Words[0], Herdr: o.Words[1], PaneID: o.Words[2], TerminalID: o.Words[3]}
			}
			store.SetView(viewer(o.N), &view)
			say(answer{Files: store.List()})
		case "hide":
			store.SetView(viewer(o.N), nil)
			say(answer{})
		case "read":
			file, record, found := store.Open(o.Words[0])
			if !found {
				say(answer{Error: "gone"})
				continue
			}
			data, _ := io.ReadAll(file)
			file.Close()
			sum := sha256.Sum256(data)
			say(answer{Words: []string{hex.EncodeToString(sum[:])}, Files: []shares.Record{record}})
		case "picture":
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			file, record, content, found := store.Thumbnail(ctx, o.Words[0])
			cancel()
			if !found {
				say(answer{Error: "none"})
				continue
			}
			data, _ := io.ReadAll(file)
			file.Close()
			say(answer{Words: []string{content, hex.EncodeToString(data)}, Files: []shares.Record{record}})
		}
	}
}

func keep(store *shares.Store, o order) answer {
	data := o.Words[1]
	size := int64(len(data))
	if o.N != 0 {
		size = o.N
	}
	var source *shares.Source
	if o.M != 0 {
		source = &shares.Source{Herdr: "tui", PaneID: fmt.Sprint("p", o.M), TerminalID: fmt.Sprint("t", o.M), PID: int(o.M), Start: 5, Place: "A <b> & \u2028", Agent: "claude"}
	}
	incoming, err := store.Begin(o.Words[0], size)
	var full *shares.FullError
	switch {
	case errors.Is(err, shares.ErrTooLarge):
		return answer{Error: fmt.Sprint("too large: ", current.Bytes)}
	case errors.As(err, &full):
		return answer{Error: fmt.Sprintf("full: %d of %d", full.Kept, full.Total)}
	case err != nil:
		return answer{Error: err.Error()}
	}
	if err := incoming.Copy(context.Background(), strings.NewReader(data)); err != nil {
		incoming.Abort()
		if !errors.Is(err, io.ErrUnexpectedEOF) {
			return answer{Error: "not written"}
		}
		return answer{Error: err.Error()}
	}
	record, err := incoming.Commit(source)
	if err != nil {
		return answer{Error: err.Error()}
	}
	return answer{Files: []shares.Record{record}}
}

func uploadOrders(manager *uploads.Manager, next func() (order, bool)) {
	for {
		o, ok := next()
		if !ok || o.Do == "close" {
			return
		}
		switch o.Do {
		case "send":
			files := []uploads.File{}
			for _, name := range o.Words[3:] {
				files = append(files, uploads.File{Name: name, Size: int64(len(name)), Data: strings.NewReader(name)})
			}
			outcome := map[string]uploads.ForwardResult{"forwarded": uploads.Forwarded, "not_sent": uploads.NotSent, "occupied": uploads.Occupied, "unknown": uploads.Unknown}[o.Words[2]]
			paths := []string{}
			result, err := manager.StageAndForward(context.Background(), o.Words[0], o.Words[1], files, nil,
				func() error { return nil },
				func(typed []string, check func() error) (uploads.ForwardResult, error) {
					paths = typed
					return outcome, nil
				})
			a := answer{Words: append([]string{string(result)}, paths...)}
			if err != nil {
				a.Error = err.Error()
			}
			say(a)
		case "observe":
			snapshot := herdr.Snapshot{}
			for _, id := range o.Words {
				snapshot.Workspaces = append(snapshot.Workspaces, herdr.WorkspaceInfo{WorkspaceID: id})
			}
			snapshot.NoLayout = o.N == 1
			manager.ObservePublishedSnapshot(snapshot, o.N == 2)
			say(answer{})
		}
	}
}
