package notifications

import (
	"bufio"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// side asks the Blood program (SIDE_OURS) the same as today's code.
type side struct {
	in  io.Writer
	out *bufio.Reader
	t   *testing.T
}

func newSide(t *testing.T) *side {
	t.Helper()
	program := exec.Command(os.Getenv("SIDE_OURS"))
	program.Env, program.Stderr = []string{}, os.Stderr
	in, _ := program.StdinPipe()
	out, _ := program.StdoutPipe()
	if err := program.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		in.Close()
		if err := program.Wait(); err != nil {
			t.Error(err)
		}
	})
	return &side{in: in, out: bufio.NewReaderSize(out, 1<<20), t: t}
}

func (s *side) tell(words ...string) string {
	line := make([]string, len(words))
	for i, word := range words {
		line[i] = hex.EncodeToString([]byte(word))
	}
	fmt.Fprintln(s.in, strings.Join(line, "\t"))
	answer, err := s.out.ReadString('\n')
	if err != nil {
		s.t.Fatalf("no answer to %q: %v", words, err)
	}
	text, _ := hex.DecodeString(strings.TrimSpace(answer))
	return string(text)
}

func said(answer string, err error) string {
	if err != nil {
		return "error: " + err.Error()
	}
	return answer
}

// kinds collects differences, each kind once.
type kinds struct {
	t    *testing.T
	seen map[string]bool
}

func (k *kinds) compare(what, theirs, ours string) {
	if theirs == ours {
		return
	}
	if k.seen == nil {
		k.seen = map[string]bool{}
	}
	text := fmt.Sprintf("%.300s\n  Go %.500q\nours %.500q", what, theirs, ours)
	if len(k.seen) < 20 && !k.seen[text] {
		k.t.Error(text)
	}
	k.seen[text] = true
}

var pieces = []string{"https://", "HTTPS://", "http://", "mailto:", "a", "push.example", "@", ":", "443", "/", "//", "?", "#", "%", "%25", "%41", "%c3%a4", "%2f", "ä", " ", "\t", "\u00a0",
	"[", "]", "[::1]", "[fe80::1%25eth0]", "[2606:4700::1]", "1.2.3.4", "[1.2.3.4]", "IPv6:", "::ffff:1.2.3.4", ".", "..", "\"", "<", ">", "(x)", "\\", ",", ";", "=", "&", "*", "!", "'", "|", "~", "+", "\x7f", "x y", "%zz", "%2", "Name <a@b.c>", "01.2.3.4"}

func TestSideAddresses(t *testing.T) {
	s, k, random := newSide(t), &kinds{t: t}, rand.New(rand.NewPCG(1, 2))
	starts := []string{"https://push.example/a?b=c", "mailto:operator@example.com", "https://[2606:4700::1]:443/x", "mailto:a@[1.2.3.4]", "mailto:a@[IPv6:::1]", "https://host", "", "mailto:", "https://ho%25st/%7Ea/(b)"}
	good := 0
	for range 60000 {
		text := []byte(starts[random.IntN(len(starts))])
		for range random.IntN(4) {
			piece, at := pieces[random.IntN(len(pieces))], random.IntN(len(text)+1)
			to := min(len(text), at+random.IntN(3)*random.IntN(4))
			text = slices.Concat(text[:at], []byte(piece), text[to:])
		}
		if random.IntN(300) == 0 {
			text = append(text, strings.Repeat("a", 990+random.IntN(1100))...)
		}
		value := strings.ToValidUTF8(string(text), "")
		contact, err := ValidateContact(value)
		if err == nil {
			good++
		}
		k.compare("contact "+value, said(contact, err), s.tell("contact", value))
	}
	t.Logf("%d good contacts, %d kinds of difference", good, len(k.seen))
}

func owner(n int) string {
	return base64.RawURLEncoding.EncodeToString(append(make([]byte, 15), byte(n)))
}

// Go spells out a type without a name; ours has one.
var anonymous = regexp.MustCompile(`(?s)of type struct \{.*\}`)

var temporary = regexp.MustCompile(`\.notifications-\d+`)

// goodState is a file as today's program writes it.
func goodState(t *testing.T, folder string) []byte {
	path := filepath.Join(folder, "notifications.json")
	store, err := OpenStore(path, "mailto:operator@example.com")
	if err != nil {
		t.Fatal(err)
	}
	when := 1234567890123.5
	for i := range 4 {
		subscription := validSubscription(t, fmt.Sprintf("https://push.example/<%d>&é?q", i), DefaultEventSettings())
		if i%2 == 0 {
			subscription.ExpirationTime = &when
		}
		if i == 3 {
			err = store.Upsert(subscription)
		} else {
			err = store.UpsertOwned(subscription, owner(i))
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	data, _ := os.ReadFile(path)
	return data
}

// pair is a folder for each program, with the same in it.
type pair struct{ theirs, ours string }

func (p pair) plain(text string) string {
	text = strings.NewReplacer(p.theirs, "DIR", p.ours, "DIR").Replace(text)
	return temporary.ReplaceAllString(text, ".notifications-N")
}

func (p pair) files() (string, string) {
	a, _ := os.ReadFile(filepath.Join(p.theirs, "notifications.json"))
	b, _ := os.ReadFile(filepath.Join(p.ours, "notifications.json"))
	return string(a), string(b)
}

func TestSideDamagedFiles(t *testing.T) {
	s, k, random := newSide(t), &kinds{t: t}, rand.New(rand.NewPCG(3, 4))
	good := string(goodState(t, privateDir(t)))
	p := pair{privateDir(t), privateDir(t)}
	tokens := []string{"null", "[]", "{}", "true", "0", "-1", "1e400", "-0", "3", "2", "1", "\"\"", "\"x\"", ",", ":", "\"version\"", "\"Version\"", "\"trust_id\"", "\"events\"", "\"error\": null,", "\"working\": true,", "\"unknown_name\": 1,",
		"\"trust_id\": \"AAAA\",", "\"expiration_time\": null,", "\"expiration_time\": 1e21,", "=", "\\n", "\\u0041", "\n", " ", "\"events\": null,", "\"ERROR\": false,", "\"ticket_paused\": 7,"}
	accepted := 0
	edges := regexp.MustCompile(`"[^"]*"|\d+|true|false|[{}\[\],:]`).FindAllStringIndex(good, -1)
	for i := range 12000 {
		text := good
		switch i {
		case 0:
		case 1:
			text = good + strings.Repeat(" ", maxStateBytes-len(good))
		case 2:
			text = good + strings.Repeat(" ", maxStateBytes-len(good)+1)
		case 3:
			text = ""
		default:
			if random.IntN(3) == 0 {
				text = strings.Replace(text, `"version": 3`, fmt.Sprintf(`"version": %d`, random.IntN(5)), 1)
			}
			for range 1 + random.IntN(2) {
				edge, token := edges[random.IntN(len(edges))], tokens[random.IntN(len(tokens))]
				if edge[1] > len(text) {
					continue
				}
				switch random.IntN(5) {
				case 0:
					text = text[:edge[0]] + token + text[edge[0]:]
				case 1:
					text = text[:edge[0]] + token + text[edge[1]:]
				case 2:
					text = text[:edge[0]] + text[edge[1]:]
				case 3:
					other := edges[random.IntN(len(edges))]
					text = text[:edge[0]] + good[other[0]:other[1]] + text[edge[1]:]
				case 4:
					at := edge[0] + random.IntN(edge[1]-edge[0])
					text = text[:at] + string(rune('!'+random.IntN(90))) + text[at+1:]
				}
			}
		}
		for _, folder := range []string{p.theirs, p.ours} {
			if err := os.WriteFile(filepath.Join(folder, "notifications.json"), []byte(text), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		store, err := OpenStore(filepath.Join(p.theirs, "notifications.json"), "https://new.example/<")
		ours := s.tell("open", filepath.Join(p.ours, "notifications.json"), "https://new.example/<")
		theirs := anonymous.ReplaceAllString(said("", err), "of type notifications.EventSettings")
		k.compare("open", p.plain(theirs), p.plain(ours))
		if err == nil {
			accepted++
			keep := []string{owner(1), owner(2)}
			err = store.EnableProtected(map[string]struct{}{keep[0]: {}, keep[1]: {}})
			k.compare("keep", said("", err), s.tell(append([]string{"keep"}, keep...)...))
		}
		a, b := p.files()
		k.compare("file", a, b)
	}
	t.Logf("%d of 12000 accepted, %d kinds of difference", accepted, len(k.seen))
}

func TestSideOrders(t *testing.T) {
	s, k, random := newSide(t), &kinds{t: t}, rand.New(rand.NewPCG(5, 6))
	p := pair{privateDir(t), privateDir(t)}
	data := goodState(t, p.theirs)
	path, ourPath := filepath.Join(p.theirs, "notifications.json"), filepath.Join(p.ours, "notifications.json")
	if err := os.WriteFile(ourPath, data, 0o600); err != nil {
		t.Fatal(err)
	}
	store, _ := OpenStore(path, "")
	k.compare("open", "", s.tell("open", ourPath, ""))
	var known []Subscription
	for i := range 270 {
		known = append(known, validSubscription(t, fmt.Sprintf("https://push.example/%d", i), EventSettings{}))
	}
	known[3].Keys.Auth += "=="
	known[4].Keys.Auth += "x"
	known[5].Keys.P256dh = known[5].Keys.P256dh[:80] + "AAAAAAA"
	negative := -1.0
	known[6].ExpirationTime = &negative
	known[7].Endpoint = "http://push.example"
	for i := range 3000 {
		known := known
		if i%1500 < 700 {
			known = known[:14] // few browsers, so that they meet each other
		}
		one := known[random.IntN(len(known))]
		who := owner(random.IntN(4))
		word := who
		free := random.IntN(4) == 0
		if free {
			word = "-"
		}
		theirs, ours, what := "", "", ""
		switch random.IntN(12) {
		case 0:
			what = "remove"
			var was bool
			var err error
			if free {
				was, err = store.Remove(one.Endpoint)
			} else {
				was, err = store.RemoveOwned(one.Endpoint, who)
			}
			theirs, ours = said(fmt.Sprint(was), err), s.tell(what, one.Endpoint, word)
		case 1, 2:
			what = "look"
			var events EventSettings
			var found bool
			var err error
			if free {
				events, found, err = store.Lookup(one.Endpoint)
			} else {
				events, found, err = store.LookupOwned(one.Endpoint, who)
			}
			theirs = "none"
			if found {
				text, _ := json.Marshal(events)
				theirs = string(text)
			}
			theirs, ours = said(theirs, err), s.tell(what, one.Endpoint, word)
		case 3:
			if random.IntN(20) == 0 {
				what = "device"
				theirs, ours = said("", store.RemoveTrustSubscriptions(who)), s.tell(what, who)
			} else if random.IntN(20) == 0 {
				what = "all"
				theirs, ours = said("", store.ResetProtectedSubscriptions()), s.tell(what)
			} else if random.IntN(10) == 0 {
				what = "keep"
				theirs, ours = said("", store.EnableProtected(map[string]struct{}{who: {}, "": {}})), s.tell(what, who, "")
			} else if random.IntN(3) == 0 {
				what = "open"
				contact := fmt.Sprintf("mailto:c%d@example.com", random.IntN(3))
				var err error
				store, err = OpenStore(path, contact)
				theirs, ours = said("", err), s.tell(what, ourPath, contact)
			}
		default:
			what = "save"
			choices := map[string]any{}
			for _, name := range []string{"working", "blocked", "error", "idle", "done", "trusted_sign_in_added", "ticket_for_you", "ticket_stopped", "ticket_paused", "nonsense"} {
				switch random.IntN(5) {
				case 0:
					choices[name] = true
				case 1:
					choices[name] = false
				case 2:
					if random.IntN(3) == 0 {
						choices[name] = nil
					}
				}
			}
			if random.IntN(20) != 0 {
				delete(choices, "nonsense")
			}
			text, _ := json.Marshal(choices)
			browser, _ := json.Marshal(BrowserSubscription{Endpoint: one.Endpoint, ExpirationTime: one.ExpirationTime, Keys: one.Keys})
			ours = s.tell(what, string(browser), string(text), word)
			var events EventSettings
			err := json.Unmarshal(text, &events)
			if err != nil {
				theirs = "error: choices: " + err.Error()
				break
			}
			one.Events = events
			if err = validateSubscriptionShape(one); err == nil {
				if free {
					err = store.Upsert(one)
				} else {
					err = store.UpsertOwned(one, who)
				}
			}
			text, _ = json.Marshal(events)
			theirs = said(string(text), err)
		}
		k.compare(what, p.plain(theirs), p.plain(ours))
		a, b := p.files()
		k.compare("file after "+what, a, b)
	}
	t.Logf("%d kinds of difference", len(k.seen))
}

func look(folder string) string {
	var all []string
	filepath.WalkDir(folder, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		info, _ := entry.Info()
		data := []byte{}
		if info.Mode().IsRegular() {
			data, _ = os.ReadFile(path)
		}
		name, _ := filepath.Rel(folder, path)
		all = append(all, fmt.Sprintf("%s %v %.60q", temporary.ReplaceAllString(name, ".notifications-N"), info.Mode(), data))
		return nil
	})
	return strings.Join(all, "\n")
}

func TestSideFolders(t *testing.T) {
	s, k := newSide(t), &kinds{t: t}
	good := goodState(t, privateDir(t))
	must := func(err error) {
		if err != nil {
			t.Fatal(err)
		}
	}
	type arrange func(folder, state string)
	put := func(path string, mode os.FileMode) {
		must(os.WriteFile(path, good, 0o600))
		must(os.Chmod(path, mode))
	}
	usual := func(more arrange) arrange {
		return func(folder, state string) {
			must(os.Mkdir(folder, 0o700))
			put(state, 0o600)
			more(folder, state)
		}
	}
	cases := map[string]arrange{
		"as it should be": usual(func(string, string) {}),
		"no folder":       func(string, string) {},
		"no folder above": func(folder, _ string) { must(os.Remove(filepath.Dir(folder))) },
		"empty folder":    func(folder, _ string) { must(os.Mkdir(folder, 0o700)) },
		"folder is file":  func(folder, _ string) { put(folder, 0o600) },
		"folder is link": func(folder, _ string) {
			must(os.Mkdir(folder+"x", 0o700))
			put(folder+"x/notifications.json", 0o600)
			must(os.Symlink(folder+"x", folder))
		},
		"folder leads nowhere": func(folder, _ string) { must(os.Symlink(folder+"x", folder)) },
		"state is link": usual(func(folder, state string) {
			must(os.Rename(state, state+"x"))
			must(os.Symlink(state+"x", state))
		}),
		"state leads nowhere": usual(func(_, state string) { must(os.Remove(state)); must(os.Symlink(state+"x", state)) }),
		"state twice":         usual(func(_, state string) { must(os.Link(state, state+"x")) }),
		"state is folder":     usual(func(_, state string) { must(os.Remove(state)); must(os.Mkdir(state, 0o700)) }),
		"state is full folder": usual(func(_, state string) {
			must(os.Remove(state))
			must(os.MkdirAll(state+"/in", 0o700))
		}),
		"leftovers": usual(func(folder, _ string) {
			for _, name := range []string{"1", "1234567890", "12345678901", "", "x", "12a", "backup"} {
				put(folder+"/.notifications-"+name, 0o600)
			}
			put(folder+"/.notifications-22", 0o640)
			put(folder+"/.notifications-23", 0o400)
			must(os.Mkdir(folder+"/.notifications-24", 0o700))
			must(os.Symlink("x", folder+"/.notifications-25"))
			put(folder+"/\xff", 0o600)
		}),
	}
	for _, mode := range []os.FileMode{0o755, 0o701, 0o500, 0o600, 0o000} {
		cases[fmt.Sprintf("folder %o", mode)] = usual(func(folder, _ string) { must(os.Chmod(folder, mode)) })
	}
	for _, mode := range []os.FileMode{0o644, 0o400, 0o700, 0o000, 0o601} {
		cases[fmt.Sprintf("state %o", mode)] = usual(func(_, state string) { must(os.Chmod(state, mode)) })
	}
	if os.Geteuid() == 0 {
		cases["somebody else's folder"] = usual(func(folder, _ string) { must(os.Chown(folder, 1, 1)) })
		cases["somebody else's state"] = usual(func(_, state string) { must(os.Chown(state, 1, 1)) })
	}
	for name, make := range cases {
		for _, order := range []string{"open", "open with a contact", "reset"} {
			p := pair{t.TempDir(), t.TempDir()}
			var said1, said2 string
			for i, base := range []string{p.theirs, p.ours} {
				folder := filepath.Join(base, "above", "shepherdr")
				state := filepath.Join(folder, "notifications.json")
				must(os.Mkdir(filepath.Dir(folder), 0o700))
				make(folder, state)
				contact := ""
				if order != "open" {
					contact = "mailto:new@example.com"
				}
				switch {
				case i == 0 && order == "reset":
					said1 = said("", Reset(state))
				case i == 0:
					_, err := OpenStore(state, contact)
					said1 = said("", err)
				case order == "reset":
					said2 = s.tell("reset", state)
				default:
					said2 = s.tell("open", state, contact)
				}
			}
			if order == "reset" && strings.HasPrefix(name, "folder ") && strings.HasPrefix(said1, "error: remove") && strings.HasPrefix(said2, "error: inspect") {
				said1, said2 = "", "" // known: ours opens the folder first, so it says only that this failed
			}
			k.compare(name+", "+order, p.plain(said1), p.plain(said2))
			modes := func(base string) string {
				folder := filepath.Join(base, "above", "shepherdr")
				info, err := os.Lstat(folder)
				if err != nil {
					return "no folder"
				}
				// Only now can all of it be read.
				if info.IsDir() {
					must(os.Chmod(folder, 0o700))
				}
				return info.Mode().String() + "\n" + look(base)
			}
			one, two := modes(p.theirs), modes(p.ours)
			k.compare(name+", "+order+", after", p.plain(one), p.plain(two))
		}
	}
	// Each reads the keys that the other made.
	folder := privateDir(t)
	path := filepath.Join(folder, "notifications.json")
	for range 50 {
		os.Remove(path)
		k.compare("new", "", s.tell("open", path, "mailto:a@example.com"))
		store, err := OpenStore(path, "")
		contact, key, _, _ := store.Config()
		k.compare("new keys", said(contact+" "+key, err), s.tell("setup"))
	}
	if _, err := os.Stat(path); errors.Is(err, fs.ErrNotExist) {
		t.Error("no new file")
	}
	t.Logf("%d cases, %d kinds of difference", len(cases)*3, len(k.seen))
}
