package notifications

import (
	"context"
	"crypto/elliptic"
	cryptorand "crypto/rand"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"math/rand/v2"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/luiscleto/shepherdr/internal/herdr"
	"github.com/luiscleto/shepherdr/internal/shares"
	"github.com/luiscleto/shepherdr/internal/tickets"
)

// samples records what today's code does in SIDE_SAMPLES/push, in the form of blood/oracle, for
// push/samples_tests.blood.
func samples(t *testing.T, name, columns string) func(cells ...string) {
	path := filepath.Join(os.Getenv("SIDE_SAMPLES"), "push", name)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { file.Close() })
	fmt.Fprintln(file, columns)
	return func(cells ...string) {
		for i, cell := range cells {
			var plain strings.Builder
			for _, b := range []byte(cell) {
				switch {
				case b == '\\':
					plain.WriteString(`\\`)
				case b < 0x20 || b > 0x7e:
					fmt.Fprintf(&plain, `\x%02x`, b)
				default:
					plain.WriteByte(b)
				}
			}
			cells[i] = plain.String()
		}
		fmt.Fprintln(file, strings.Join(cells, "\t"))
	}
}

func TestSamplePublic(t *testing.T) {
	row, random := samples(t, "public.tsv", "address\tpublic"), rand.New(rand.NewPCG(3, 4))
	public := 0
	add := func(ip net.IP) {
		good := publiclyRoutableIP(ip)
		if good {
			public++
		}
		text := ip.String()
		if len(ip) == 16 && ip.To4() != nil {
			text = "::ffff:" + text
		}
		row(text, fmt.Sprint(good))
	}
	// Both ends of every block, and their neighbours.
	blocks := append(nonPublicPrefixes[:len(nonPublicPrefixes):len(nonPublicPrefixes)], allocatedIPv6GlobalUnicast, wellKnownNAT64Prefix)
	for _, block := range blocks {
		first := block.Masked().Addr()
		last := first.AsSlice()
		for bit := block.Bits(); bit < len(last)*8; bit++ {
			last[bit/8] |= 0x80 >> (bit % 8)
		}
		ends := []net.IP{first.AsSlice(), last}
		if first.Prev().IsValid() {
			ends = append(ends, first.Prev().AsSlice())
		}
		for _, end := range ends {
			add(end)
			if len(end) == 4 {
				add(end.To16())
				add(append([]byte{0, 0x64, 0xff, 0x9b, 0, 0, 0, 0, 0, 0, 0, 0}, end...))
			}
		}
	}
	for i := range 600 {
		ip := make(net.IP, 4+12*(i%2))
		for j := range ip {
			ip[j] = byte(random.Uint32())
		}
		if len(ip) == 16 {
			copy(ip, [][]byte{{0x20, 1}, {0x26, 6}, {0x20, 2}, {0x3f, 0xff}, {0xfe, 0x80}, {0, 0x64, 0xff, 0x9b, 0, 0, 0, 0, 0, 0, 0, 0}, {0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0xff, 0xff}, {}}[random.IntN(8)])
		}
		add(ip)
	}
	t.Logf("%d public", public)
}

// known gives numbers that the sample can name.
type known struct {
	random *rand.ChaCha8
	given  []byte
}

func (k *known) Read(p []byte) (int, error) {
	k.random.Read(p)
	k.given = append(k.given, p...)
	return len(p), nil
}

func TestSampleSeal(t *testing.T) {
	row, random := samples(t, "seal.tsv", "message\tauth\tp256dh\tprivate\tsalt\tbody"), rand.New(rand.NewPCG(5, 6))
	saved := cryptorand.Reader
	defer func() { cryptorand.Reader = saved }()
	_, private := generateKeys(t)
	for i := range 10 {
		subscription := validSubscription(t, "https://push.example/x", EventSettings{})
		if i%3 == 0 {
			subscription.Keys.P256dh += "="
			subscription.Keys.Auth += "=="
		}
		event := Event{Kind: EventWorkspaceOpened, Destination: "/", WorkspaceName: strings.Repeat("é", random.IntN(900))}
		message, _ := eventPayload(event)
		var body []byte
		sender := &webPushSender{client: &http.Client{Transport: roundTripFunc(func(request *http.Request) (*http.Response, error) {
			body, _ = io.ReadAll(request.Body)
			return &http.Response{StatusCode: 201, Body: io.NopCloser(strings.NewReader("")), Header: http.Header{}}, nil
		})}}
		var seed [32]byte
		binary.LittleEndian.PutUint64(seed[:], random.Uint64())
		numbers := &known{random: rand.NewChaCha8(seed)}
		cryptorand.Reader = numbers
		outcome := sender.Send(context.Background(), event, subscription, "mailto:a@b", "unused", private)
		cryptorand.Reader = saved
		if outcome != sendAccepted {
			t.Fatal("not sent")
		}
		salt, secret := numbers.given[:16], numbers.given[16:48]
		secret[1] ^= 0x42
		x, y := elliptic.P256().ScalarBaseMult(secret)
		if string(body[21:86]) != string(elliptic.Marshal(elliptic.P256(), x, y)) {
			t.Fatal("the library takes its numbers in another order")
		}
		row(string(message), subscription.Keys.Auth, subscription.Keys.P256dh, string(secret), string(salt), string(body))
	}
}

func generateKeys(t *testing.T) (string, string) {
	store, err := OpenStore(filepath.Join(ownFolder(t), "notifications.json"), "mailto:a@b")
	if err != nil {
		t.Fatal(err)
	}
	_, public, private, _, _ := store.deliveryState()
	return public, private
}

// noted keeps the log as lines.
type noted struct{ lines *[]string }

func (n noted) Enabled(context.Context, slog.Level) bool { return true }
func (n noted) WithAttrs([]slog.Attr) slog.Handler       { return n }
func (n noted) WithGroup(string) slog.Handler            { return n }
func (n noted) Handle(_ context.Context, r slog.Record) error {
	line := r.Level.String() + " " + r.Message
	r.Attrs(func(a slog.Attr) bool { line += fmt.Sprintf(" %s=%v", a.Key, a.Value); return true })
	*n.lines = append(*n.lines, line)
	return nil
}

var names = []string{"work", "Work", " a\u202eb ", "12", " 7 ", "", "x1", strings.Repeat("n", 61), strings.Repeat("ä", 161), "a\tb\x00", "e\u0301 👩\u200d💻", "\"quoted\" <b>&"}

func some[T any](random *rand.Rand, all ...T) T { return all[random.IntN(len(all))] }

// shown is what a Herdr with a few terminals shows after some of it changed.
func shown(random *rand.Rand, s *herdr.Snapshot, backend herdr.Backend) {
	statuses := []herdr.Status{herdr.StatusWorking, herdr.StatusBlocked, herdr.StatusIdle, herdr.StatusDone, herdr.StatusUnknown}
	if backend == herdr.BackendCore {
		statuses = append(statuses, herdr.StatusError)
	}
	keep := func() bool { return random.IntN(6) > 0 }
	old := *s
	*s = herdr.Snapshot{}
	for i := range 4 {
		id := fmt.Sprintf("w%d", i)
		if i == 3 && backend == herdr.BackendCore {
			id = herdr.OtherTerminalsID
		}
		if random.IntN(3) == 0 {
			continue
		}
		s.Workspaces = append(s.Workspaces, herdr.WorkspaceInfo{WorkspaceID: id, Label: some(random, names...)})
	}
	s.NoLayout = backend == herdr.BackendCore && random.IntN(4) == 0
	for i := range 3 {
		if i == 0 || keep() {
			s.Tabs = append(s.Tabs, herdr.TabInfo{TabID: fmt.Sprintf("t%d", i), Label: some(random, names...)})
		}
	}
	for i := range 5 {
		if !keep() {
			continue
		}
		id := fmt.Sprintf("w0:p%d&=+ä", i)
		pane := herdr.PaneInfo{PaneID: id, TerminalID: some(random, "x", "x", "x", "y"), TabID: some(random, s.Tabs...).TabID, WorkspaceID: some(random, "w0", "w1", "w2", "w3", herdr.OtherTerminalsID)}
		if random.IntN(2) == 0 && backend == herdr.BackendTUI {
			label := some(random, names...)
			pane.Label = &label
		}
		s.Panes = append(s.Panes, pane)
		if keep() {
			status := some(random, statuses...)
			for _, agent := range old.Agents {
				if agent.PaneID == id && random.IntN(2) == 0 {
					status = agent.AgentStatus
				}
			}
			s.Agents = append(s.Agents, herdr.AgentInfo{PaneID: id, TerminalID: pane.TerminalID, AgentStatus: status, WorkspaceID: pane.WorkspaceID, TabID: pane.TabID})
		}
	}
}

func asJSON(value any) string {
	data, err := json.Marshal(value)
	if err != nil {
		panic(err)
	}
	return string(data)
}

func TestSampleEvents(t *testing.T) {
	row, random := samples(t, "events.tsv", "what\tgiven\tmore\tno-layout\tlog\tchoices\tmessages"), rand.New(rand.NewPCG(7, 8))
	count := map[string]int{}
	for range 8 {
		var lines []string
		m := NewManager(nil, slog.New(noted{&lines}))
		now := map[herdr.Backend]*herdr.Snapshot{herdr.BackendTUI: {}, herdr.BackendCore: {}}
		seen := map[herdr.Backend]herdr.SnapshotObserver{}
		for backend := range now {
			seen[backend] = m.Observer(backend)
		}
		current := func(backend herdr.Backend) herdr.Snapshot { return *now[backend] }
		row("new", "", "", "", "", "", "")
		for range 25 {
			var order [4]string
			backend := some(random, herdr.BackendTUI, herdr.BackendCore)
			var source *shares.Source
			if random.IntN(5) > 0 {
				source = &shares.Source{Herdr: string(backend), PaneID: fmt.Sprintf("w0:p%d&=+ä", random.IntN(5)), TerminalID: "x", PID: 5, Place: some(random, names...)}
			}
			from := func(s *shares.Source) []string {
				if s == nil {
					return nil
				}
				return []string{s.Herdr, s.PaneID, s.TerminalID, s.Place}
			}
			switch random.IntN(6) {
			case 0, 1, 2:
				first := random.IntN(12) == 0
				shown(random, now[backend], backend)
				seen[backend].ObserveSnapshot(*now[backend], first)
				order = [4]string{"heard " + string(backend), asJSON(now[backend]), fmt.Sprint(first), fmt.Sprint(now[backend].NoLayout)}
			case 3:
				if source == nil {
					m.FileShared("", herdr.Snapshot{}, "", "", "")
					order = [4]string{"shared", asJSON(from(nil)), "", ""}
				} else {
					m.FileShared(backend, current(backend), source.PaneID, source.TerminalID, source.Handle())
					order = [4]string{"shared", asJSON(from(source)), source.Handle(), ""}
				}
			case 4:
				label := some(random, names...)
				m.TrustedSignInAdded(label)
				order = [4]string{"trusted", label, "", ""}
			case 5:
				change := tickets.Change{Ticket: tickets.Ticket{Number: 1 + random.IntN(1000)}}
				entry := func() tickets.Entry {
					e := tickets.Entry{
						What: some(random, tickets.Created, tickets.Asked, tickets.Commented, tickets.Assigned, tickets.Assigned, tickets.NotWoken, tickets.Answered),
						To:   some(random, "", "", tickets.ForYou, tickets.Open, tickets.Started, tickets.Paused, tickets.Finished, tickets.Dropped),
					}
					switch random.IntN(8) {
					case 0:
						e.Who.Kind = tickets.ThePerson
					case 1, 2:
						e.Who.Kind = tickets.Shepherdr
					case 3:
						e.Who.Kind = tickets.Outside
					default:
						e.Who = tickets.Who{Kind: tickets.Terminal, Terminal: source}
					}
					if e.What == tickets.Assigned {
						e.Whom = &tickets.Who{Kind: some(random, tickets.ThePerson, tickets.Terminal, tickets.Outside)}
					}
					return e
				}
				for range random.IntN(3) {
					change.Ticket.Trail = append(change.Ticket.Trail, entry())
				}
				for range 1 + random.IntN(3) {
					change.Added = append(change.Added, entry())
				}
				if random.IntN(4) == 0 {
					change.Added = append(change.Added, tickets.Entry{Who: tickets.Who{Kind: tickets.Shepherdr}, What: tickets.NotWoken, Text: string(tickets.UnsentTooMany)})
				}
				change.Ticket.Trail = append(change.Ticket.Trail, change.Added...)
				steps := func(all []tickets.Entry) string {
					list := [][]string{}
					for _, e := range all {
						whom := ""
						if e.Whom != nil {
							whom = string(e.Whom.Kind)
						}
						list = append(list, append([]string{string(e.What), string(e.To), whom, string(e.Who.Kind)}, from(e.Who.Terminal)...))
					}
					return asJSON(list)
				}
				m.TicketChanged(change, current)
				if change.StoppedWaking() {
					order = [4]string{"stopped", fmt.Sprint(change.Ticket.Number), steps(change.Ticket.Trail), ""}
				} else {
					order = [4]string{"ticket", fmt.Sprint(change.Ticket.Number), steps(change.Added), ""}
				}
			}
			var messages []string
			var settings EventSettings
			for i := range reflect.TypeFor[EventSettings]().NumField() {
				reflect.ValueOf(&settings).Elem().Field(i).SetBool(random.IntN(3) > 0)
			}
			for len(m.events) > 0 {
				event := <-m.events
				if !event.selected(settings) {
					messages = append(messages, "not chosen")
					continue
				}
				if event.Kind == EventTicket {
					event.ticket = &ticketChange{event.ticket.number, []TicketKind{event.ticketKind(settings)}}
				}
				count[string(event.Kind)]++
				payload, _ := eventPayload(event)
				messages = append(messages, string(payload))
			}
			row(order[0], order[1], order[2], order[3], strings.Join(lines, "\n"), asJSON(settings), strings.Join(messages, "\n"))
			lines = nil
		}
	}
	t.Log(count)
}
