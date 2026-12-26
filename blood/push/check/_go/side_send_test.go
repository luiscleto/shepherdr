package notifications

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/hkdf"
	cryptorand "crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"log/slog"
	"math/big"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/luiscleto/shepherdr/internal/herdr"
	"github.com/luiscleto/shepherdr/internal/tickets"
)

func ownFolder(t *testing.T) string {
	folder := filepath.Join(t.TempDir(), "own")
	if err := os.Mkdir(folder, 0o700); err != nil {
		t.Fatal(err)
	}
	return folder
}

// pushServer stands for every push service. It opens what it gets.
type pushServer struct {
	roots    *x509.CertPool
	pem      string
	browser  *ecdh.PrivateKey
	auth     []byte
	mu       sync.Mutex
	requests map[string][]string
	port     string
}

func check[T any](value T, err error) T {
	if err != nil {
		panic(err)
	}
	return value
}

func newPushServer(t *testing.T, port string) *pushServer {
	s := &pushServer{port: port, roots: x509.NewCertPool(), browser: check(ecdh.P256().GenerateKey(cryptorand.Reader)), auth: []byte("0123456789abcdef"), requests: map[string][]string{}}
	authority := func(name string) (*x509.Certificate, *ecdsa.PrivateKey) {
		key := check(ecdsa.GenerateKey(elliptic.P256(), cryptorand.Reader))
		c := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: name}, NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour), IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign}
		return check(x509.ParseCertificate(check(x509.CreateCertificate(cryptorand.Reader, c, c, &key.PublicKey, key)))), key
	}
	ours, oursKey := authority("ours")
	other, otherKey := authority("somebody")
	s.roots.AddCert(ours)
	s.pem = string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: ours.Raw}))
	leaf := func(by *x509.Certificate, byKey *ecdsa.PrivateKey, until time.Duration, names ...string) *tls.Certificate {
		key := check(ecdsa.GenerateKey(elliptic.P256(), cryptorand.Reader))
		c := &x509.Certificate{SerialNumber: big.NewInt(2), NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(until), KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}
		for _, name := range names {
			if ip := net.ParseIP(name); ip != nil {
				c.IPAddresses = append(c.IPAddresses, ip)
			} else {
				c.DNSNames = append(c.DNSNames, name)
			}
		}
		return &tls.Certificate{Certificate: [][]byte{check(x509.CreateCertificate(cryptorand.Reader, c, by, &key.PublicKey, byKey))}, PrivateKey: key}
	}
	good := leaf(ours, oursKey, time.Hour, "push.example", "*.wild.example", "old.example", "8.8.8.8", "2606:4700::1")
	certificates := map[string]*tls.Certificate{
		"wrong.example": leaf(ours, oursKey, time.Hour, "other.example"), "expired.example": leaf(ours, oursKey, -time.Minute, "expired.example"),
		"unknown.example": leaf(other, otherKey, time.Hour, "unknown.example"),
	}
	config := &tls.Config{GetConfigForClient: func(hello *tls.ClientHelloInfo) (*tls.Config, error) {
		c := &tls.Config{Certificates: []tls.Certificate{*good}}
		if mine := certificates[hello.ServerName]; mine != nil {
			c.Certificates[0] = *mine
		}
		if hello.ServerName == "old.example" {
			c.MaxVersion = tls.VersionTLS12
		}
		return c, nil
	}}
	listener := check(tls.Listen("tcp", "127.0.0.1:"+port, config))
	server := &http.Server{Handler: s, ErrorLog: slog.NewLogLogger(slog.DiscardHandler, slog.LevelError)}
	go server.Serve(listener)
	t.Cleanup(func() { server.Close() })
	return s
}

func (s *pushServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	s.mu.Lock()
	s.requests[r.URL.Query().Get("case")] = append(s.requests[r.URL.Query().Get("case")], s.describe(r, body))
	s.mu.Unlock()
	raw := func(texts ...string) {
		connection, _, err := w.(http.Hijacker).Hijack()
		if err != nil {
			return
		}
		for _, text := range texts {
			io.WriteString(connection, text)
			time.Sleep(50 * time.Millisecond)
		}
		connection.Close()
	}
	long := strings.Repeat("x-a: b\r\n", 1)
	switch what := strings.TrimPrefix(r.URL.Path, "/"); what {
	case "302":
		w.Header().Set("Location", "https://push.example/201?case="+r.URL.Query().Get("case"))
		w.WriteHeader(302)
	case "early":
		raw("HTTP/1.1 103 Early Hints\r\nx: y\r\n\r\n", "HTTP/1.1 201 Created\r\nContent-Length: 0\r\n\r\n")
	case "switch":
		raw("HTTP/1.1 101 Switching Protocols\r\nUpgrade: x\r\nConnection: Upgrade\r\n\r\n")
	case "pieces":
		raw("HTT", "P/1.1 410 Go", "ne\r\nContent-Length: 0\r", "\n\r", "\n")
	case "noreason":
		raw("HTTP/1.1 201\r\nContent-Length: 0\r\n\r\n")
	case "ten":
		raw("HTTP/1.0 200 OK\r\n\r\nhello")
	case "head10":
		raw("HTTP/1.1 201 Created\r\n" + strings.Repeat(long, 1200) + "Content-Length: 0\r\n\r\n")
	case "head40":
		raw("HTTP/1.1 201 Created\r\n" + strings.Repeat(long, 5000) + "Content-Length: 0\r\n\r\n")
	case "garbage":
		raw("SSH-2.0-OpenSSH\r\n\r\n\r\n")
	case "letters":
		raw("HTTP/1.1 2x1 Created\r\n\r\n")
	case "close":
		raw()
	case "half":
		raw("HTTP/1.1 201 Created\r\nx: y\r\n")
	case "endless": // Never a pause, so whoever reads never has to wait.
		connection, _, err := w.(http.Hijacker).Hijack()
		if err != nil {
			return
		}
		many, end := []byte(strings.Repeat("HTTP/1.1 103 Early Hints\r\nx: y\r\n\r\n", 400)), time.Now().Add(20*time.Second)
		for err == nil && time.Now().Before(end) {
			_, err = connection.Write(many)
		}
		connection.Close()
	case "slow":
		time.Sleep(6 * time.Second)
		w.WriteHeader(201)
	case "slowbody":
		w.WriteHeader(201)
		w.(http.Flusher).Flush()
		time.Sleep(time.Second)
		io.WriteString(w, strings.Repeat("b", 9000))
	default:
		var status int
		fmt.Sscan(what, &status)
		if status == 0 {
			status = 201
		}
		w.WriteHeader(status)
	}
}

// describe says everything about a request, with its body and signature opened.
func (s *pushServer) describe(r *http.Request, body []byte) string {
	lines := []string{r.Method + " " + r.RequestURI + " " + r.Proto, "Host: " + r.Host, fmt.Sprintf("%d bytes, close %t", len(body), r.Close)}
	for name, values := range r.Header {
		if name != "User-Agent" && name != "Authorization" {
			lines = append(lines, name+": "+strings.Join(values, ", "))
		}
	}
	slices.Sort(lines[3:])
	message, err := s.open(body)
	lines = append(lines, fmt.Sprintf("message %q %v", message, err), claims(r.Header.Get("Authorization")))
	return strings.Join(lines, "\n")
}

func (s *pushServer) open(body []byte) (string, error) {
	if len(body) < 103 {
		return "", io.ErrUnexpectedEOF
	}
	salt, theirs, sealed := body[:16], body[21:86], body[86:]
	key, err := ecdh.P256().NewPublicKey(theirs)
	if err != nil {
		return "", err
	}
	shared := check(s.browser.ECDH(key))
	input := check(hkdf.Key(sha256.New, shared, s.auth, "WebPush: info\x00"+string(s.browser.PublicKey().Bytes())+string(theirs), 32))
	block := check(aes.NewCipher(check(hkdf.Key(sha256.New, input, salt, "Content-Encoding: aes128gcm\x00", 16))))
	plain, err := check(cipher.NewGCM(block)).Open(nil, check(hkdf.Key(sha256.New, input, salt, "Content-Encoding: nonce\x00", 12)), sealed, nil)
	return strings.TrimRight(string(plain), "\x00"), err
}

func claims(header string) string {
	token, key, _ := strings.Cut(strings.TrimPrefix(header, "vapid t="), ", k=")
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return "bad header " + header
	}
	raw := base64.RawURLEncoding
	signature, point := check(raw.DecodeString(parts[2])), check(raw.DecodeString(key))
	x, y := elliptic.Unmarshal(elliptic.P256(), point)
	sum := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	good := len(signature) == 64 && ecdsa.Verify(&ecdsa.PublicKey{Curve: elliptic.P256(), X: x, Y: y}, sum[:], new(big.Int).SetBytes(signature[:32]), new(big.Int).SetBytes(signature[32:]))
	var said struct {
		Aud, Sub string
		Exp      float64
	}
	json.Unmarshal(check(raw.DecodeString(parts[1])), &said)
	var head map[string]string
	json.Unmarshal(check(raw.DecodeString(parts[0])), &head)
	left := time.Until(time.Unix(int64(said.Exp), 0))
	return fmt.Sprintf("signed %t, %v, for %s, by %s, half a day %t, key %s", good, head, said.Aud, said.Sub, left > 12*time.Hour-time.Minute && left <= 12*time.Hour, key)
}

func (s *pushServer) take(name string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	got := s.requests[name]
	delete(s.requests, name)
	slices.Sort(got) // two senders
	return strings.Join(got, "\n\n")
}

// caller leads every call to the server, as Wires does in ours.
type caller struct {
	port  string
	mu    sync.Mutex
	calls []string
}

func (c *caller) DialContext(ctx context.Context, network, address string) (net.Conn, error) {
	c.mu.Lock()
	c.calls = append(c.calls, address)
	c.mu.Unlock()
	port := c.port
	if strings.HasPrefix(address, "8.8.4.4:") {
		port = "1"
	}
	return netDialer().DialContext(ctx, network, "127.0.0.1:"+port)
}

// resolver gives every name the same addresses, as Names does in ours.
type resolver struct{ addresses []net.IPAddr }

func (r resolver) LookupIPAddr(_ context.Context, name string) ([]net.IPAddr, error) {
	if len(r.addresses) == 0 {
		return nil, &net.DNSError{Err: "no such host", Name: name, IsNotFound: true}
	}
	return r.addresses, nil
}

func addresses(text string) resolver {
	r := resolver{}
	for each := range strings.FieldsSeq(text) {
		r.addresses = append(r.addresses, net.IPAddr{IP: net.ParseIP(each)})
	}
	return r
}

func TestSideSend(t *testing.T) {
	server := newPushServer(t, "13470")
	event := []string{"shared"}
	type side struct {
		name, host, path, names, contact string
		events                           []string
	}
	cases := []side{}
	for _, path := range []string{"201", "200", "204", "299", "300", "302", "400", "404", "410", "429", "500", "early", "switch", "pieces", "noreason", "ten", "head10", "head40", "garbage", "letters", "close", "half", "endless", "slow", "slowbody"} {
		cases = append(cases, side{host: "push.example", path: "/" + path})
	}
	for _, host := range []string{"push.example:443", "push.example:", "push.example:8443", "PUSH.example", "a.wild.example", "a.b.wild.example", "8.8.8.8", "8.8.8.8:443", "[2606:4700::1]", "[2606:4700::1]:99", "wrong.example", "expired.example", "unknown.example", "old.example",
		"127.0.0.1", "10.0.0.1:443", "[::1]", "[::ffff:127.0.0.1]", "localhost"} {
		cases = append(cases, side{host: host, path: "/201"})
	}
	for _, path := range []string{"", "/", "/a%20b/%C3%A4", "/ä b", "/a//b;c=1"} {
		cases = append(cases, side{host: "push.example", path: path})
	}
	for _, names := range []string{"none", "127.0.0.1", "8.8.8.8 10.0.0.1", "192.168.1.1 8.8.8.8", "::1", "8.8.4.4 8.8.8.8", "2606:4700::1", "8.8.4.4", "8.8.8.8 fe80::1", "64:ff9b::7f00:1"} {
		cases = append(cases, side{host: "push.example", path: "/201", names: names})
	}
	cases = append(cases, side{host: "push.example", path: "/201", contact: "https://operator.example/ä?b"},
		side{host: "push.example", path: "/201", events: []string{"5 commented -", "wait", "5 commented -", "5 answered started", "6 commented -", "5 answered for_you", "5 created open"}},
		side{host: "push.example", path: "/500", events: []string{"5 commented -", "wait", "5 commented -", "wait", "5 answered started"}},
		side{host: "push.example", path: "/410", events: []string{"5 commented -", "wait", "6 commented -"}})
	var done sync.WaitGroup
	places := make(chan int, 6)
	k := &kinds{t: t}
	var mu sync.Mutex
	for i, c := range cases {
		c.name = fmt.Sprint(i)
		if c.names == "" {
			c.names = "8.8.8.8"
		} else if c.names == "none" {
			c.names = ""
		}
		if c.contact == "" {
			c.contact = "mailto:operator@example.com"
		}
		if c.events == nil {
			c.events = event
		}
		folders := []string{ownFolder(t), ownFolder(t)}
		for j, folder := range folders {
			path := filepath.Join(folder, "notifications.json")
			if j == 1 {
				os.WriteFile(path, check(os.ReadFile(filepath.Join(folders[0], "notifications.json"))), 0o600)
				continue
			}
			store := check(OpenStore(path, c.contact))
			all := EventSettings{FileShared: true, TicketForYou: true, TicketCommented: true, TicketCreated: true, TicketStarted: true}
			subscription := Subscription{Endpoint: "https://" + c.host + c.path + "?case=" + c.name, Events: all, Keys: SubscriptionKeys{Auth: base64.RawURLEncoding.EncodeToString(server.auth), P256dh: base64.RawURLEncoding.EncodeToString(server.browser.PublicKey().Bytes())}}
			if err := store.Upsert(subscription); err != nil {
				t.Fatal(c, err)
			}
		}
		ours := newSide(t)
		done.Go(func() {
			places <- 1
			defer func() { <-places }()
			theirs := goSends(server, folders[0], c.names, c.events) + "\n\n" + server.take(c.name) + "\n" + kept(folders[0])
			mine := ours.tell(append([]string{"send", folders[1], server.pem, c.names, server.port}, c.events...)...) + "\n\n" + server.take(c.name) + "\n" + kept(folders[1])
			mu.Lock()
			defer mu.Unlock()
			if c.host == "old.example" { // Blood speaks only TLS 1.3.
				t.Logf("TLS 1.2\n  Go %.200q\nours %.200q", theirs, mine)
				return
			}
			t.Logf("%s%s %q: %d bytes of notes", c.host, c.path, c.names, len(theirs))
			k.compare(fmt.Sprint(c.host, c.path, " ", c.names, c.events), theirs, mine)
		})
	}
	done.Wait()
}

// kept says how many subscriptions are left.
func kept(folder string) string {
	return fmt.Sprint(strings.Count(string(check(os.ReadFile(filepath.Join(folder, "notifications.json")))), `"endpoint"`), " kept")
}

func goSends(server *pushServer, folder, names string, events []string) string {
	var lines []string
	var mu sync.Mutex
	m := NewManager(check(OpenStore(filepath.Join(folder, "notifications.json"), "")), slog.New(locked{noted{&lines}, &mu}))
	calls := &caller{port: server.port}
	m.validator = newEndpointValidator(addresses(names))
	sender := newWebPushSender(m.validator)
	transport := sender.client.Transport.(*http.Transport)
	transport.DialContext = (&safeDialer{validator: m.validator, dialer: calls}).DialContext
	transport.TLSClientConfig = &tls.Config{RootCAs: server.roots}
	m.sender = sender
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	m.Start(ctx)
	for _, event := range events {
		switch event {
		case "shared":
			m.FileShared("", herdr.Snapshot{}, "", "", "")
		case "wait":
			time.Sleep(300 * time.Millisecond)
		default:
			var number int
			var what, to string
			fmt.Sscan(event, &number, &what, &to)
			added := []tickets.Entry{{Who: tickets.Who{Kind: tickets.Outside}, What: tickets.What(what), To: tickets.State(to)}}
			m.TicketChanged(tickets.Change{Ticket: tickets.Ticket{Number: number, Trail: added}, Added: added}, nil)
		}
	}
	m.WaitPending()
	slices.Sort(lines)
	return strings.Join(lines, "\n") + "\n\n" + strings.Join(calls.calls, " ")
}

type locked struct {
	noted
	mu *sync.Mutex
}

func (l locked) Handle(ctx context.Context, r slog.Record) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.noted.Handle(ctx, r)
}

// The end of Shepherdr breaks off what is being sent.
func TestSideStop(t *testing.T) {
	server, s, folder := newPushServer(t, "13471"), newSide(t), ownFolder(t)
	store := check(OpenStore(filepath.Join(folder, "notifications.json"), "mailto:a@b"))
	if err := store.Upsert(validSubscription(t, "https://push.example/slow", EventSettings{FileShared: true})); err != nil {
		t.Fatal(err)
	}
	started := time.Now()
	answer := s.tell("send", folder, server.pem, "8.8.8.8", server.port, "shared", "shared", "shared", "wait", "stop")
	if took := time.Since(started); took > time.Second || len(server.requests) != 1 {
		t.Errorf("stopped after %v", took)
	}
	t.Log(answer)
}

func TestSideCheck(t *testing.T) {
	s, k := newSide(t), &kinds{t: t}
	good := validSubscription(t, "", EventSettings{}).Keys
	for _, endpoint := range []string{"https://push.example/x", "https://push.example:8443", "https://8.8.8.8/x", "https://127.0.0.1", "https://[::1]:443/", "https://[2606:4700::1]/", "https://127.1/", "https://0x7f.1/", "http://push.example/", "https://a@push.example/", "https://push.example/#a", ""} {
		for _, names := range []string{"", "8.8.8.8", "8.8.8.8 127.0.0.1", "::1", "fc00::1", "2606:4700::1", "::ffff:10.0.0.1"} {
			folders := []string{ownFolder(t), ownFolder(t)}
			for _, folder := range folders {
				check(OpenStore(filepath.Join(folder, "notifications.json"), "mailto:a@b"))
			}
			m := NewManager(check(OpenStore(filepath.Join(folders[0], "notifications.json"), "")), nil)
			m.validator = newEndpointValidator(addresses(names))
			browser := BrowserSubscription{Endpoint: endpoint, Keys: good}
			theirs := said("saved", m.Save(context.Background(), browser, EventSettings{})) + kept(folders[0])
			ours := strings.TrimSpace(s.tell("send", folders[1], "", names, "1", asJSON(browser))) + kept(folders[1])
			k.compare(endpoint+" "+names, theirs, ours)
		}
	}
}
