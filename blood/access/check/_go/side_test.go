package main

import (
	"bufio"
	"bytes"
	"crypto"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	mathrand "math/rand/v2"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/go-webauthn/webauthn/protocol/webauthncbor"
	"github.com/luiscleto/shepherdr/internal/access"
	"github.com/luiscleto/shepherdr/internal/server"
)

const sideOrigin = "https://shepherdr.example"

// orderReader gives random bytes that follow from the order and from how many
// were asked for before, except to notifications and to the checks themselves.
type orderReader struct {
	order string
	draws int
	real  io.Reader
}

func (r *orderReader) Read(p []byte) (int, error) {
	var callers [40]uintptr
	frames := runtime.CallersFrames(callers[:runtime.Callers(2, callers[:])])
	for {
		frame, more := frames.Next()
		if strings.Contains(frame.Function, "/notifications.") || strings.Contains(frame.Function, "/server.New") {
			return r.real.Read(p)
		}
		if !more {
			break
		}
	}
	r.draws++
	var out []byte
	for block := 0; len(out) < len(p); block++ {
		sum := sha256.Sum256([]byte(fmt.Sprintf("%s/%d/%d", r.order, r.draws, block)))
		out = append(out, sum[:]...)
	}
	return copy(p, out), nil
}

type sideClock struct{ now time.Time }

func (c *sideClock) Now() time.Time { return c.now }

type sideNotices struct{ heard strings.Builder }

func (n *sideNotices) TrustedSignInAdded(label string) { fmt.Fprintf(&n.heard, "trusted %s\n", label) }
func (n *sideNotices) RemoveTrustSubscriptions(id, label string) error {
	fmt.Fprintf(&n.heard, "revoked %s %s\n", id, label)
	return nil
}
func (n *sideNotices) ResetProtectedSubscriptions() error { n.heard.WriteString("reset\n"); return nil }

type sideKey struct {
	name   string
	public map[int]any
	sign   func([]byte) []byte
}

type sidePasskey struct {
	id, handle []byte
	key        *sideKey
	count      uint32
	backedUp   bool
}

type sideBrowser struct {
	cookies   map[string]string
	challenge map[string]string
}

type side struct {
	t             *testing.T
	dice          *mathrand.Rand
	random        *orderReader
	clock         *sideClock
	notices       *sideNotices
	theirs, ours  string // the folders
	in            io.Writer
	out           *bufio.Reader
	order         int
	store         *access.Store
	manager       *access.Manager
	handler       http.Handler
	keys          []*sideKey
	passkeys      []*sidePasskey
	browsers      []*sideBrowser
	links, trusts []string
	handle        []byte
	asked         map[string]int
	log           []string
	// calm worlds have few mistakes and little time between orders.
	calm bool
}

func (s *side) tell(kind string, words ...string) []string {
	s.t.Helper()
	line := []string{s.clock.now.Format(time.RFC3339Nano), strconv.Itoa(s.order), kind}
	line = append(line, words...)
	s.log = append(s.log, fmt.Sprintf("%.1500q", line))
	for i, word := range line {
		line[i] = hex.EncodeToString([]byte(word))
	}
	if _, err := io.WriteString(s.in, strings.Join(line, "\t")+"\n"); err != nil {
		s.t.Fatalf("our program is gone: %v", err)
	}
	return s.hear()
}

func (s *side) hear() []string {
	s.t.Helper()
	answer, err := s.out.ReadString('\n')
	if err != nil {
		s.fail("our program is gone: %v", err)
	}
	words := strings.Split(strings.TrimSuffix(answer, "\n"), "\t")
	for i, word := range words {
		plain, err := hex.DecodeString(word)
		if err != nil {
			s.t.Fatal(err)
		}
		words[i] = string(plain)
	}
	return words
}

func (s *side) fail(format string, arguments ...any) {
	s.t.Helper()
	from := max(0, len(s.log)-6)
	s.t.Fatalf("%s\nafter\n%s", fmt.Sprintf(format, arguments...), strings.Join(s.log[from:], "\n"))
}

// next begins an order: from here on both take the same random bytes.
func (s *side) next() {
	s.order++
	s.random.order, s.random.draws = strconv.Itoa(s.order), 0
}

func (s *side) same(what string, theirs, ours []string) {
	s.t.Helper()
	s.asked[what]++
	if !slices.Equal(theirs, ours) {
		s.fail("%s:\n  Go %.2000q\nours %.2000q", what, theirs, ours)
	}
	s.sameFiles()
}

// withLists is the one difference that is known: a list that was null or
// missing in a changed file is written as null by Go, and as [] by ours.
func withLists(data []byte) []byte {
	for _, name := range []string{"credentials", "sessions", "invitations"} {
		data = bytes.Replace(data, []byte("\n  \""+name+"\": null"), []byte("\n  \""+name+"\": []"), 1)
	}
	return data
}

func (s *side) sameFiles() {
	s.t.Helper()
	theirs, theirErr := os.ReadFile(filepath.Join(s.theirs, "access.json"))
	ours, ourErr := os.ReadFile(filepath.Join(s.ours, "access.json"))
	theirs, ours = withLists(theirs), withLists(ours)
	if (theirErr == nil) != (ourErr == nil) || !bytes.Equal(theirs, ours) {
		at := 0
		for at < min(len(theirs), len(ours)) && theirs[at] == ours[at] {
			at++
		}
		s.fail("access.json differs at %d:\n  Go %v %.300q\nours %v %.300q", at, theirErr, theirs[max(0, at-80):], ourErr, ours[max(0, at-80):])
	}
	entries, _ := os.ReadDir(s.ours)
	for _, entry := range entries {
		if entry.Name() != "access.json" && entry.Name() != "access.lock" {
			s.fail("ours left %s behind", entry.Name())
		}
		if info, err := entry.Info(); err == nil && info.Mode().Perm() != 0o600 {
			s.fail("%s has mode %v", entry.Name(), info.Mode())
		}
	}
}

func plainError(err error, folder string) string {
	return "error: " + strings.ReplaceAll(err.Error(), folder, "FOLDER")
}

// ownLifetime is what "-lifetime" gave, where "-" stands for none given.
func ownLifetime(lifetime string) string {
	if lifetime == "-" {
		return ""
	}
	return lifetime
}

func (s *side) open(origin, lifetime string) bool {
	s.t.Helper()
	s.next()
	result, err := access.OpenProtected(access.OpenOptions{Path: filepath.Join(s.theirs, "access.json"), PublicOrigin: origin,
		SessionLifetime: ownLifetime(lifetime), SessionLifetimeSet: lifetime != "-", Now: s.clock.now})
	var manager *access.Manager
	if err == nil {
		if manager, err = access.NewManager(result.Store, s.clock); err != nil {
			result.Store.Close()
		}
	}
	theirs := ""
	address := []string{}
	if err == nil {
		address = append(address, manager.Origin().Value)
	}
	if err != nil {
		theirs = plainError(err, s.theirs)
	} else if result.BootstrapToken != "" {
		theirs = result.Origin.InvitationURL(result.BootstrapToken)
		s.links = append(s.links, theirs)
	}
	ours := s.tell("open", filepath.Join(s.ours, "access.json"), origin, lifetime)
	ours[0] = strings.ReplaceAll(ours[0], s.ours, "FOLDER")
	if err == nil {
		manager.SetNotificationAuthority(s.notices)
		s.store, s.manager = result.Store, manager
		web := server.New(fstest.MapFS{"index.html": &fstest.MapFile{Data: []byte("page")}}, nil, nil, nil)
		web.ConfigureProtectedAccess(manager)
		s.handler = web.Handler()
	}
	s.same("open", append([]string{theirs}, address...), ours)
	return err == nil
}

func (s *side) close() {
	s.next()
	if got := s.tell("close"); got[0] != "closed" {
		s.fail("close: %q", got)
	}
	s.manager.Close()
	s.store.Close()
	s.manager = nil
	// They take turns: from here on each has what the other wrote.
	s.sameFiles()
	between := s.theirs + ".between"
	for _, step := range [][2]string{{s.theirs, between}, {s.ours, s.theirs}, {between, s.ours}} {
		if err := os.Rename(step[0], step[1]); err != nil {
			s.t.Fatal(err)
		}
	}
}

func (s *side) command(words ...string) {
	s.t.Helper()
	s.next()
	read, write, err := os.Pipe()
	if err != nil {
		s.t.Fatal(err)
	}
	printed := make(chan []byte)
	go func() { all, _ := io.ReadAll(read); printed <- all }()
	stdout := os.Stdout
	os.Stdout = write
	err = runAccessCommand(words, filepath.Join(s.theirs, "access.json"), filepath.Join(s.theirs+"-notifications", "notifications.json"))
	os.Stdout = stdout
	write.Close()
	theirs := string(<-printed)
	read.Close()
	if err != nil {
		theirs = plainError(err, s.theirs)
	}
	ours := s.tell("command", append([]string{filepath.Join(s.ours, "access.json")}, words...)...)
	s.same("command "+strings.Join(words[:min(1, len(words))], ""), []string{theirs}, []string{strings.ReplaceAll(ours[0], s.ours, "FOLDER")})
	if words := strings.Fields(theirs); err == nil && len(words) > 14 && strings.HasPrefix(theirs, "Trust this device") {
		s.links = append(s.links, strings.Split(theirs, "\n")[2])
	}
}

func (s *side) ask(b *sideBrowser, method, path string, body []byte, cookies []string) *httptest.ResponseRecorder {
	s.t.Helper()
	s.next()
	request := httptest.NewRequest(method, sideOrigin+path, bytes.NewReader(body))
	if method != http.MethodGet && method != http.MethodHead {
		request.Header.Set("Origin", sideOrigin)
		request.Header.Set("Content-Type", "application/json")
	}
	for _, cookie := range cookies {
		request.Header.Add("Cookie", cookie)
	}
	recorder := httptest.NewRecorder()
	s.handler.ServeHTTP(recorder, request)
	theirs := []string{strconv.Itoa(recorder.Code), recorder.Body.String(), s.notices.heard.String()}
	s.notices.heard.Reset()
	theirs = append(theirs, recorder.Header().Values("Set-Cookie")...)
	ours := s.tell("ask", append([]string{method, path, string(body)}, cookies...)...)
	s.same(fmt.Sprintf("%s %d", path, recorder.Code), theirs, ours)
	if recorder.Header().Get("Cache-Control") != "no-store" || recorder.Header().Get("Content-Type") != "application/json" {
		s.fail("%s: other headers: %v", path, recorder.Header())
	}
	for _, cookie := range recorder.Result().Cookies() {
		if cookie.MaxAge < 0 {
			delete(b.cookies, cookie.Name)
		} else {
			b.cookies[cookie.Name] = cookie.Value
		}
	}
	return recorder
}

func (s *side) pick(n int) int { return s.dice.IntN(n) }

func pickOf[T any](s *side, all ...T) T { return all[s.dice.IntN(len(all))] }

// cookieLines are the browser's cookies, now and then not as a browser sends them.
func (s *side) cookieLines(b *sideBrowser) []string {
	var parts []string
	for name, value := range b.cookies {
		parts = append(parts, name+"="+value)
	}
	slices.Sort(parts)
	n := s.pick(40)
	if s.calm {
		n = 1
	}
	switch n {
	case 0:
		return nil
	case 1:
		return parts
	case 2:
		for i, part := range parts {
			name, value, _ := strings.Cut(part, "=")
			parts[i] = pickOf(s, name+`="`+value+`"`, " "+part+"\t", name+" ="+value, name, name+`="`+value, part+"=", part+"\x7f", name+"= "+value, name+"=;"+part, part+`\`, strings.ToUpper(part), name+"=\xff;"+part)
		}
	case 3:
		parts = append(parts, pickOf(s, "a=b; c", ";;", "=x", strings.Repeat("a=b;", 2996), strings.Repeat(";", 3000), "__Host-shepherdr_session="+strings.Repeat("A", 43)))
		if s.pick(2) == 0 {
			slices.Reverse(parts)
		}
	}
	if len(parts) == 0 {
		return nil
	}
	return []string{strings.Join(parts, "; ")}
}

var sideLabels = []string{"Phone", "  My laptop ", "", " \u2003", "<b>&\u2028", strings.Repeat("x", 160), strings.Repeat("x", 161), "\u202eabc", "日本語", "a\nb", "\\\"", "a\x00b", "\xff"}

func jsonOf(value any) []byte { data, _ := json.Marshal(value); return data }

func (s *side) begin(b *sideBrowser, kind string) {
	path := map[string]string{"sign-in": "/api/auth/sign-in/begin", "trust": "/api/auth/trust/begin", "reauth": "/api/auth/reauthenticate/begin"}[kind]
	body := []byte("{}")
	if kind == "trust" {
		token := "no"
		if len(s.links) > 0 {
			link := s.links[len(s.links)-1]
			if s.pick(4) == 0 {
				link = s.links[s.pick(len(s.links))]
			}
			_, token, _ = strings.Cut(link, "#trust=")
		}
		body = jsonOf(map[string]string{"label": pickOf(s, sideLabels...), "token": token})
		if s.pick(3) > 0 {
			body = jsonOf(map[string]string{"label": "Device " + strconv.Itoa(s.pick(100)), "token": token})
		}
	}
	if s.pick(25) == 0 {
		body = s.spoil(body)
	}
	recorder := s.ask(b, http.MethodPost, path, body, s.cookieLines(b))
	var got struct {
		PublicKey struct {
			Challenge string
			User      struct{ ID string }
		}
	}
	if json.Unmarshal(recorder.Body.Bytes(), &got) == nil && got.PublicKey.Challenge != "" {
		b.challenge[kind] = got.PublicKey.Challenge
		if got.PublicKey.User.ID != "" {
			s.handle, _ = base64.RawURLEncoding.DecodeString(got.PublicKey.User.ID)
		}
	}
}

func (s *side) finish(b *sideBrowser, kind string) {
	path := map[string]string{"sign-in": "/api/auth/sign-in/finish", "trust": "/api/auth/trust/finish", "reauth": "/api/auth/reauthenticate/finish"}[kind]
	var p *sidePasskey
	if kind == "trust" && (len(s.passkeys) == 0 || s.pick(12) > 0) {
		id := make([]byte, pickOf(s, 16, 32, 64, 32, 1, 1023))
		for i := range id {
			id[i] = byte(s.pick(256))
		}
		p = &sidePasskey{id: id, key: s.keys[s.pick(len(s.keys))], backedUp: s.pick(2) == 0}
	} else if len(s.passkeys) == 0 {
		s.ask(b, http.MethodPost, path, []byte("{}"), s.cookieLines(b))
		return
	} else {
		p = s.passkeys[len(s.passkeys)-1-min(s.pick(len(s.passkeys)), s.pick(len(s.passkeys)))]
	}
	odd := s.pick(5) == 0 && !s.calm
	oddly := func(n int) bool { return odd && s.pick(n) == 0 }
	challenge, origin, name := b.challenge[kind], sideOrigin, "shepherdr.example"
	if oddly(6) {
		challenge = pickOf(s, "", "AAAA", challenge+"=", strings.Repeat("A", 43))
	}
	if oddly(6) {
		origin = pickOf(s, "https://other.example", sideOrigin+":443", "HTTPS://Shepherdr.Example", sideOrigin+"/x", "http://shepherdr.example", "null", "", sideOrigin+"%2e")
	}
	if oddly(8) {
		name = pickOf(s, "other.example", "", "SHEPHERDR.EXAMPLE")
	}
	use := map[string]string{"trust": "webauthn.create"}[kind]
	if use == "" {
		use = "webauthn.get"
	}
	if oddly(8) {
		use = pickOf(s, "webauthn.create", "webauthn.get", "payment.get")
	}
	client := map[string]any{"type": use, "challenge": challenge, "origin": origin, "crossOrigin": false}
	if oddly(6) {
		client[pickOf(s, "topOrigin", "tokenBinding", "crossOrigin", "other", "Type")] = pickOf[any](s, true, "x", nil, map[string]any{"status": "supported"}, sideOrigin)
	}
	clientData := jsonOf(client)
	clientHash := sha256.Sum256(clientData)
	siteHash := sha256.Sum256([]byte(name))
	flags := byte(0x05)
	if p.backedUp {
		flags |= 0x18
	}
	if oddly(4) {
		flags ^= 1 << s.pick(8)
	}
	switch s.pick(12) {
	case 0:
		p.count = 0
	case 1:
	default:
		p.count += uint32(s.pick(3))
	}
	fields := map[string]any{"clientDataJSON": base64.RawURLEncoding.EncodeToString(clientData)}
	if kind == "trust" {
		public, err := webauthncbor.Marshal(p.key.public)
		if err != nil {
			s.t.Fatal(err)
		}
		data := binary.BigEndian.AppendUint32(append(siteHash[:], flags|0x40), p.count)
		data = append(data, make([]byte, 16)...)
		data = binary.BigEndian.AppendUint16(data, uint16(len(p.id)))
		data = append(append(data, p.id...), public...)
		format, statement := "none", map[string]any{}
		if s.pick(4) == 0 {
			format = "packed"
			statement = map[string]any{"alg": p.key.public[3], "sig": p.key.sign(append(slices.Clone(data), clientHash[:]...))}
			if oddly(4) {
				statement["alg"] = pickOf(s, -7, -8, 0)
			}
		}
		if oddly(6) {
			statement["x"] = 1
		}
		if oddly(6) {
			data = append(data, byte(s.pick(256)))
		}
		object, err := webauthncbor.Marshal(map[string]any{"fmt": format, "attStmt": statement, "authData": data})
		if err != nil {
			s.t.Fatal(err)
		}
		if oddly(3) {
			object = s.spoil(object)
		}
		fields["attestationObject"] = base64.RawURLEncoding.EncodeToString(object)
		if s.pick(2) == 0 {
			fields["transports"] = pickOf[any](s, []string{"internal", "hybrid"}, []string{}, []string{"<usb>", ""}, nil)
		}
	} else {
		data := binary.BigEndian.AppendUint32(append(siteHash[:], flags), p.count)
		if oddly(6) {
			data = append(data, byte(s.pick(256)))
		}
		signature := p.key.sign(append(slices.Clone(data), clientHash[:]...))
		if oddly(4) {
			signature = s.spoil(signature)
		}
		fields["authenticatorData"] = base64.RawURLEncoding.EncodeToString(data)
		fields["signature"] = base64.RawURLEncoding.EncodeToString(signature)
		handle := s.handle
		if oddly(5) {
			handle = pickOf(s, nil, []byte("x"), append(slices.Clone(handle), 0))
		}
		fields["userHandle"] = base64.RawURLEncoding.EncodeToString(handle)
	}
	id := base64.RawURLEncoding.EncodeToString(p.id)
	all := map[string]any{"id": id, "rawId": id, "type": "public-key", "response": fields, "clientExtensionResults": map[string]any{}}
	if s.pick(4) == 0 {
		all["authenticatorAttachment"] = pickOf[any](s, "platform", "cross-platform", "x<", "", nil)
	}
	if oddly(5) {
		all[pickOf(s, "id", "rawId", "type", "ID", "clientExtensionResults", "extra")] = pickOf[any](s, "AAAA", "", nil, 1, "public-key", []int{1})
	}
	body := jsonOf(all)
	if oddly(4) {
		body = s.spoil(body)
	}
	recorder := s.ask(b, http.MethodPost, path, body, s.cookieLines(b))
	if kind == "trust" && recorder.Code == http.StatusOK && !slices.Contains(s.passkeys, p) {
		s.passkeys = append(s.passkeys, p)
	}
}

// spoil makes a few small changes.
func (s *side) spoil(data []byte) []byte {
	out := slices.Clone(data)
	for range 1 + s.pick(3) {
		at := s.pick(len(out) + 1)
		switch s.pick(6) {
		case 0:
			out = slices.Insert(out, at, byte(s.pick(256)))
		case 1:
			if at < len(out) {
				out = slices.Delete(out, at, min(len(out), at+1+s.pick(6)))
			}
		case 2:
			if at < len(out) {
				out[at] ^= 1 << s.pick(8)
			}
		case 3:
			out = slices.Insert(out, at, []byte(pickOf(s, "null", "{}", "[]", `"`, ",", ":", "\\u0000", "\xff", "1e9", " ", "true", "0", "-1", `"x":1,`))...)
		case 4:
			if at < len(out) {
				end := min(len(out), at+1+s.pick(40))
				out = slices.Insert(out, at, slices.Clone(out[at:end])...)
			}
		case 5:
			if s.pick(6) == 0 {
				out = append(out, bytes.Repeat([]byte(" "), max(0, 128<<10-len(out)+s.pick(3)-1))...)
			}
		}
	}
	return out
}

// whole begins and finishes at once.
func (s *side) whole(b *sideBrowser, kind string) {
	s.begin(b, kind)
	s.finish(b, kind)
}

// burst asks for the same many times, so that limits are reached.
func (s *side) burst(b *sideBrowser) {
	switch s.pick(5) {
	case 0:
		// Browsers without a cookie, as many as there is room for and more.
		for range 120 + s.pick(20) {
			s.begin(&sideBrowser{map[string]string{}, map[string]string{}}, "sign-in")
		}
		s.finish(b, "sign-in")
	case 1:
		for range 6 + s.pick(30) {
			s.ask(b, http.MethodPost, "/api/devices/invitations", []byte("{}"), s.cookieLines(b))
		}
	case 2:
		for range 7 {
			s.begin(b, "sign-in")
			s.ask(b, http.MethodPost, "/api/auth/sign-in/finish", []byte(pickOf(s, "{}", "")), s.cookieLines(b))
		}
	case 3:
		for range 7 {
			s.begin(b, "trust")
			s.ask(b, http.MethodPost, "/api/auth/trust/finish", []byte("{}"), s.cookieLines(b))
		}
	case 4:
		// The same passkey signs in at many browsers.
		for range 20 + s.pick(60) {
			s.clock.now = s.clock.now.Add(time.Second)
			s.whole(&sideBrowser{map[string]string{}, map[string]string{}}, "sign-in")
		}
	}
}

func (s *side) step() {
	b := s.browsers[s.pick(len(s.browsers))]
	if s.calm && s.pick(5) > 0 {
		s.clock.now = s.clock.now.Add(time.Duration(s.pick(20)) * time.Second)
		switch n := s.pick(20); {
		case n < 5:
			s.whole(b, "trust")
		case n < 9:
			s.whole(b, "sign-in")
		case n < 12:
			s.whole(b, "reauth")
		case n < 16:
			recorder := s.ask(b, http.MethodPost, "/api/devices/invitations", []byte("{}"), s.cookieLines(b))
			var got struct{ Link string }
			if json.Unmarshal(recorder.Body.Bytes(), &got) == nil && got.Link != "" {
				s.links = append(s.links, got.Link)
			}
		case n < 17 && s.pick(3) == 0:
			s.burst(b)
		default:
			s.commandWhileOpen()
		}
		return
	}
	switch n := s.pick(100); {
	case n < 12:
		s.begin(b, "trust")
	case n < 24:
		s.finish(b, "trust")
	case n < 34:
		s.begin(b, "sign-in")
	case n < 46:
		s.finish(b, "sign-in")
	case n < 52:
		s.begin(b, "reauth")
	case n < 59:
		s.finish(b, "reauth")
	case n < 62:
		s.ask(b, http.MethodPost, "/api/auth/sign-out", pickOf(s, []byte("{}"), []byte(" {} "), []byte("null"), []byte("[]"), []byte(`{"a":1}`)), s.cookieLines(b))
	case n < 68:
		recorder := s.ask(b, pickOf(s, "GET", "GET", "HEAD"), "/api/devices", nil, s.cookieLines(b))
		var got struct {
			Devices []struct {
				TrustID string `json:"trust_id"`
			}
		}
		if json.Unmarshal(recorder.Body.Bytes(), &got) == nil && len(got.Devices) > 0 {
			s.trusts = nil
			for _, device := range got.Devices {
				s.trusts = append(s.trusts, device.TrustID)
			}
		}
	case n < 76:
		recorder := s.ask(b, http.MethodPost, "/api/devices/invitations", []byte("{}"), s.cookieLines(b))
		var got struct{ Link string }
		if json.Unmarshal(recorder.Body.Bytes(), &got) == nil && got.Link != "" {
			s.links = append(s.links, got.Link)
		}
	case n < 80:
		id := "nobody"
		if len(s.trusts) > 0 {
			id = s.trusts[s.pick(len(s.trusts))]
		}
		s.ask(b, http.MethodPost, "/api/devices/revoke", jsonOf(map[string]string{"trust_id": id}), s.cookieLines(b))
	case n < 82:
		s.ask(b, http.MethodPost, pickOf(s, "/api/auth/sign-in/finish", "/api/auth/trust/finish", "/api/auth/reauthenticate/finish", "/api/devices/revoke", "/api/auth/trust/begin"),
			s.spoil([]byte(pickOf(s, "{}", `{"trust_id":"x"}`, `{"TOKEN":"a","Label":"b"}`, "null", "", `{"id":"AA","rawId":"AA","type":"public-key","response":{}}`))), s.cookieLines(b))
	case n < 92:
		s.clock.now = s.clock.now.Add(pickOf(s, 0, 1, time.Millisecond, 999*time.Millisecond, time.Second, time.Minute, 4*time.Minute+59*time.Second,
			5*time.Minute, 5*time.Minute+1, 9*time.Minute, 10*time.Minute, time.Hour, 23*time.Hour, -time.Minute, -time.Nanosecond))
		if s.pick(8) == 0 {
			s.clock.now = s.clock.now.Add(pickOf(s, 24*time.Hour, 29*24*time.Hour, 30*24*time.Hour))
		}
	case n < 94:
		s.next()
		theirs := ""
		if err := access.SideExpire(s.manager); err != nil {
			theirs = err.Error()
		}
		s.same("expire", []string{theirs}, s.tell("expire"))
	case n < 95:
		delete(b.cookies, pickOf(s, "__Host-shepherdr_session", "__Host-shepherdr_ceremony_signin", "__Host-shepherdr_ceremony_trust"))
	default:
		s.close()
		s.between()
	}
}

// commandWhileOpen is refused, because Shepherdr runs. Each program sees that
// from the lock of the other too, and doesn't start beside it.
func (s *side) commandWhileOpen() {
	s.t.Helper()
	const refusal = "Stop Shepherdr first"
	for _, folder := range []string{s.theirs, s.ours} {
		path := filepath.Join(folder, "access.json")
		if err := runAccessCommand([]string{"devices"}, path, ""); err == nil || err.Error() != refusal {
			s.fail("their command in %s: %v", folder, err)
		}
		if got := s.tell("command", path, "devices"); got[0] != "error: "+refusal {
			s.fail("our command in %s: %q", folder, got)
		}
	}
	options := access.OpenOptions{Path: filepath.Join(s.theirs, "access.json"), Now: s.clock.now}
	_, theirs := access.OpenProtected(options)
	options.Path = filepath.Join(s.ours, "access.json")
	_, beside := access.OpenProtected(options)
	if theirs == nil || beside == nil || theirs.Error() != beside.Error() {
		s.fail("they start beside a running one: %v, %v", theirs, beside)
	}
	if got := s.tell("open", filepath.Join(s.theirs, "access.json"), "", "-"); got[0] != "error: "+theirs.Error() {
		s.fail("ours starts beside a running one: %q, %v", got, theirs)
	}
	s.asked["kept out by the other's lock"]++
}

func (s *side) between() {
	for s.pick(3) > 0 {
		id := "nobody"
		if len(s.trusts) > 0 {
			id = s.trusts[s.pick(len(s.trusts))]
		}
		switch s.pick(9) {
		case 0, 1, 2:
			s.command("invite")
		case 3, 4:
			s.command("devices")
		case 5:
			s.command("revoke", id)
		case 6:
			if s.pick(4) == 0 {
				s.command("reset")
			}
		case 7:
			s.command(pickOf(s, []string{}, []string{"invite", "x"}, []string{"devices", "x"}, []string{"revoke"}, []string{"reset", "x"}, []string{"a\"b\n\u202e"}, []string{"revoke", id, "x"})...)
		case 8:
			s.broken()
		}
	}
	for !s.open(pickOf(s, "", "", sideOrigin, sideOrigin, sideOrigin+"/", "https://other.example", "http://x", "https://localhost"), pickOf(s, "-", "-", "-", "30d", "1d", "none", "365d", "366d", "", "0d", "-1d")) {
	}
}

// broken lets both read a file that was changed by something else.
func (s *side) broken() {
	good, err := os.ReadFile(filepath.Join(s.theirs, "access.json"))
	if err != nil {
		s.t.Fatal(err)
	}
	put := func(data []byte) {
		for _, folder := range []string{s.theirs, s.ours} {
			if err := os.WriteFile(filepath.Join(folder, "access.json"), data, 0o600); err != nil {
				s.t.Fatal(err)
			}
		}
	}
	for range 1 + s.pick(6) {
		bad := s.spoil(good)
		if s.pick(2) == 0 {
			bad = s.revalue(good)
		}
		put(bad)
		if s.pick(3) == 0 {
			s.command("devices")
		} else if s.open("", "-") {
			for range s.pick(6) {
				b := s.browsers[s.pick(len(s.browsers))]
				s.finish(b, pickOf(s, "sign-in", "reauth", "trust"))
				s.begin(b, pickOf(s, "sign-in", "reauth", "trust"))
				s.ask(b, "GET", "/api/devices", nil, s.cookieLines(b))
			}
			s.close()
		}
	}
	put(good)
}

// revalue changes one value in a document that stays JSON.
func (s *side) revalue(data []byte) []byte {
	var all any
	if json.Unmarshal(data, &all) != nil {
		return data
	}
	var places []func(any)
	var walk func(any)
	walk = func(x any) {
		switch x := x.(type) {
		case map[string]any:
			names := make([]string, 0, len(x))
			for name := range x {
				names = append(names, name)
			}
			slices.Sort(names)
			for _, name := range names {
				places = append(places, func(v any) {
					if v == "delete" {
						delete(x, name)
					} else if v == "add" {
						x[name+"x"] = x[name]
					} else {
						x[name] = v
					}
				})
				walk(x[name])
			}
		case []any:
			for i := range x {
				places = append(places, func(v any) { x[i] = v })
				walk(x[i])
			}
		}
	}
	walk(all)
	places[s.pick(len(places))](pickOf[any](s, "delete", "delete", "add", nil, "", "x", 0, 1, -1, 1.5, 2, true, false, []any{}, map[string]any{}, "2026-13-01T00:00:00Z",
		"2026-01-01T00:00:00Z", "2027-01-01T00:00:00.123456789+01:00", "0001-01-01T00:00:00Z", "AAAA", strings.Repeat("A", 43), "none", "1d", sideOrigin, "packed", 1<<33))
	out, _ := json.MarshalIndent(all, "", "  ")
	return out
}

func sideKeys(t *testing.T, random io.Reader) []*sideKey {
	var keys []*sideKey
	digest := func(hash crypto.Hash, message []byte) []byte { h := hash.New(); h.Write(message); return h.Sum(nil) }
	for _, each := range []struct {
		alg, curve int
		of         elliptic.Curve
		hash       crypto.Hash
	}{{-7, 1, elliptic.P256(), crypto.SHA256}, {-35, 2, elliptic.P384(), crypto.SHA384}, {-36, 3, elliptic.P521(), crypto.SHA512}} {
		key, err := ecdsa.GenerateKey(each.of, random)
		if err != nil {
			t.Fatal(err)
		}
		point, _ := key.PublicKey.Bytes()
		half := (len(point) - 1) / 2
		keys = append(keys, &sideKey{public: map[int]any{1: 2, 3: each.alg, -1: each.curve, -2: point[1 : 1+half], -3: point[1+half:]}, sign: func(m []byte) []byte {
			out, err := ecdsa.SignASN1(random, key, digest(each.hash, m))
			if err != nil {
				t.Fatal(err)
			}
			return out
		}})
	}
	public, private, err := ed25519.GenerateKey(random)
	if err != nil {
		t.Fatal(err)
	}
	keys = append(keys, &sideKey{public: map[int]any{1: 1, 3: -8, -1: 6, -2: []byte(public)}, sign: func(m []byte) []byte { return ed25519.Sign(private, m) }})
	key, err := rsa.GenerateKey(random, 2048)
	if err != nil {
		t.Fatal(err)
	}
	for alg, hash := range map[int]crypto.Hash{-257: crypto.SHA256, -258: crypto.SHA384, -259: crypto.SHA512, -37: crypto.SHA256, -38: crypto.SHA384, -39: crypto.SHA512} {
		keys = append(keys, &sideKey{public: map[int]any{1: 3, 3: alg, -1: key.N.Bytes(), -2: []byte{1, 0, 1}}, sign: func(m []byte) []byte {
			var out []byte
			var err error
			if alg < -200 {
				out, err = rsa.SignPKCS1v15(random, key, hash, digest(hash, m))
			} else {
				out, err = rsa.SignPSS(random, key, hash, digest(hash, m), &rsa.PSSOptions{SaltLength: rsa.PSSSaltLengthEqualsHash})
			}
			if err != nil {
				t.Fatal(err)
			}
			return out
		}})
	}
	// ES256K, which was never offered: its curve's own point, and no real signature.
	x, _ := hex.DecodeString("79be667ef9dcbbac55a06295ce870b07029bfcdb2dce28d959f2815b16f81798")
	y, _ := hex.DecodeString("483ada7726a3c4655da4fbfc0e1108a8fd17b448a68554199c47d08ffb10d4b8")
	keys = append(keys, &sideKey{public: map[int]any{1: 2, 3: -47, -1: 8, -2: x, -3: y}, sign: func(m []byte) []byte {
		return []byte{0x30, 6, 2, 1, 1, 2, 1, 1}
	}})
	return keys
}

// TestSide gives today's Shepherdr and ours the same orders at the same times,
// with the same random bytes, and compares each answer and each access.json.
// After every stop each goes on with the file that the other wrote.
func TestSide(t *testing.T) {
	seconds, _ := strconv.Atoi(os.Getenv("SIDE_SECONDS"))
	seed, _ := strconv.ParseUint(os.Getenv("SIDE_SEED"), 10, 64)
	random := &orderReader{real: rand.Reader}
	keys := sideKeys(t, random.real)
	rand.Reader = random
	total := map[string]int{}
	end := time.Now().Add(time.Duration(seconds) * time.Second)
	worlds := 0
	for ; time.Now().Before(end); worlds++ {
		func() {
			program := exec.Command(os.Getenv("SIDE_OURS"))
			program.Env = []string{}
			program.Stderr = os.Stderr
			in, _ := program.StdinPipe()
			out, _ := program.StdoutPipe()
			if err := program.Start(); err != nil {
				t.Fatal(err)
			}
			defer program.Wait()
			defer in.Close()
			root := t.TempDir()
			s := &side{t: t, dice: mathrand.New(mathrand.NewPCG(seed, uint64(worlds))), random: random, notices: &sideNotices{}, in: in, out: bufio.NewReaderSize(out, 1<<20),
				clock: &sideClock{now: time.Date(2026, 12, 25, 10, 0, 0, 123456789, time.UTC)}, theirs: filepath.Join(root, "a"), ours: filepath.Join(root, "b"), keys: keys, asked: total}
			access.SideNow = s.clock.Now
			t.Logf("world %d", worlds)
			s.calm = worlds%2 == 1
			for range 1 + s.pick(4) {
				s.browsers = append(s.browsers, &sideBrowser{map[string]string{}, map[string]string{}})
			}
			for _, folder := range []string{s.theirs, s.ours} {
				if err := os.Mkdir(folder, 0o700); err != nil {
					t.Fatal(err)
				}
			}
			for !s.open(pickOf(s, "", sideOrigin, sideOrigin), pickOf(s, "-", "-", "2d", "none")) {
			}
			for range 400 {
				s.step()
				if time.Now().After(end) {
					break
				}
			}
			s.close()
		}()
	}
	names := make([]string, 0, len(total))
	all := 0
	for name, count := range total {
		names = append(names, fmt.Sprintf("%6d %s", count, name))
		all += count
	}
	slices.Sort(names)
	t.Logf("%d worlds, %d answers and files the same\n%s", worlds, all, strings.Join(names, "\n"))
}
