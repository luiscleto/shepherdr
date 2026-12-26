package access

import (
	"bytes"
	"crypto"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	_ "crypto/sha512"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/asn1"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"math/big"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/protocol/webauthncbor"
	"github.com/go-webauthn/webauthn/webauthn"

	"github.com/luiscleto/shepherdr/internal/oracle"
)

const (
	sampleOrigin = "https://shepherdr.example"
	sampleRPID   = "shepherdr.example"
)

var sampleTime = time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC)

// sampleKey is a passkey made here, for what no browser would send. Its
// private half is never written down.
type sampleKey struct {
	name      string
	algorithm int
	id        []byte
	key       crypto.Signer
	hash      crypto.Hash
	raw       [][2]any            // the public key, when it isn't what key says
	forge     func(*parts) []byte // the signature, when key doesn't make it
	spoilt    []byte              // the whole authenticator data to trust it with
}

// named is the algorithm that the public key says it is for.
func (k *sampleKey) named() int {
	for _, pair := range k.raw {
		if pair[0] == 3 {
			return pair[1].(int)
		}
	}
	return k.algorithm
}

func newID() []byte {
	id := make([]byte, 32)
	_, _ = rand.Read(id)
	return id
}

func newSampleKey(t *testing.T, name string, algorithm int) *sampleKey {
	t.Helper()
	made := &sampleKey{name: name, algorithm: algorithm, id: newID()}
	var err error
	switch algorithm {
	case -7:
		made.key, err = ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	case -35:
		made.key, err = ecdsa.GenerateKey(elliptic.P384(), rand.Reader)
	case -36:
		made.key, err = ecdsa.GenerateKey(elliptic.P521(), rand.Reader)
	case -8:
		_, made.key, err = ed25519.GenerateKey(rand.Reader)
	default:
		made.key, err = rsa.GenerateKey(rand.Reader, 2048)
	}
	if err != nil {
		t.Fatal(err)
	}
	made.hash = map[int]crypto.Hash{-7: crypto.SHA256, -35: crypto.SHA384, -36: crypto.SHA512, -257: crypto.SHA256, -258: crypto.SHA384, -259: crypto.SHA512, -37: crypto.SHA256, -38: crypto.SHA384, -39: crypto.SHA512}[algorithm]
	return made
}

func (k *sampleKey) sign(t *testing.T, data []byte) []byte {
	t.Helper()
	var options crypto.SignerOpts = k.hash
	digest := data
	if k.hash != 0 {
		h := k.hash.New()
		h.Write(data)
		digest = h.Sum(nil)
	}
	if k.algorithm <= -37 && k.algorithm >= -39 {
		options = &rsa.PSSOptions{SaltLength: rsa.PSSSaltLengthEqualsHash, Hash: k.hash}
	}
	signature, err := k.key.Sign(rand.Reader, digest, options)
	if err != nil {
		t.Fatal(err)
	}
	return signature
}

// seal signs a whole response, in the key's own way if it has one.
func (k *sampleKey) seal(t *testing.T, p *parts) []byte {
	t.Helper()
	if k.forge != nil {
		return k.forge(p)
	}
	return k.sign(t, p.signed())
}

// cose is the public key as pairs, so that a case can spoil one.
func (k *sampleKey) cose(t *testing.T) [][2]any {
	t.Helper()
	if k.raw != nil {
		return slices.Clone(k.raw)
	}
	switch public := k.key.Public().(type) {
	case *ecdsa.PublicKey:
		point, err := public.Bytes()
		if err != nil {
			t.Fatal(err)
		}
		size := len(point) / 2
		return [][2]any{{1, 2}, {3, k.algorithm}, {-1, map[int]int{-7: 1, -35: 2, -36: 3}[k.algorithm]}, {-2, point[1 : 1+size]}, {-3, point[1+size:]}}
	case *rsa.PublicKey:
		return [][2]any{{1, 3}, {3, k.algorithm}, {-1, public.N.Bytes()}, {-2, big.NewInt(int64(public.E)).Bytes()}}
	case ed25519.PublicKey:
		return [][2]any{{1, 1}, {3, k.algorithm}, {-1, 6}, {-2, []byte(public)}}
	}
	t.Fatal("no such key")
	return nil
}

func encode(value any) []byte {
	if raw, ok := value.(rawCBOR); ok {
		return raw
	}
	data, err := webauthncbor.Marshal(value)
	if err != nil {
		panic(err)
	}
	return data
}

type rawCBOR []byte

// pairs is a CBOR map with exactly these pairs in this order.
func pairs(all ...[2]any) rawCBOR {
	data := []byte{0xa0 | byte(len(all))}
	for _, each := range all {
		data = append(append(data, encode(each[0])...), encode(each[1])...)
	}
	return data
}

func b64(data []byte) string { return base64.RawURLEncoding.EncodeToString(data) }

func clientData(kind, challenge, origin, more string) []byte {
	return []byte(`{"type":"` + kind + `","challenge":"` + challenge + `","origin":"` + origin + `"` + more + `}`)
}

const (
	up = 1
	uv = 4
	be = 8
	bs = 16
	at = 64
	ed = 128
)

func authenticatorData(rpID string, flags byte, count uint32, more ...[]byte) []byte {
	hash := sha256.Sum256([]byte(rpID))
	data := binary.BigEndian.AppendUint32(append(hash[:], flags), count)
	return append(data, bytes.Join(more, nil)...)
}

func attested(id []byte, cose []byte) []byte {
	return append(binary.BigEndian.AppendUint16(make([]byte, 16), uint16(len(id))), append(bytes.Clone(id), cose...)...)
}

// sample is one finish request against one stored state.
type sample struct {
	name, kind, state, invitation, client, challenge, body string
	now                                                    time.Time
}

type outcome struct{ answer, check, credential string }

func openSample(t *testing.T, state []byte, now time.Time) (*Manager, func()) {
	t.Helper()
	folder, err := os.MkdirTemp(t.TempDir(), "state")
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(folder, "access.json")
	if err := os.WriteFile(path, state, 0o600); err != nil {
		t.Fatal(err)
	}
	opened, err := OpenProtected(OpenOptions{Path: path, Now: now})
	if err != nil {
		t.Fatal(err)
	}
	manager, err := NewManager(opened.Store, &testClock{now: now})
	if err != nil {
		t.Fatal(err)
	}
	return manager, func() { manager.Close(); opened.Store.Close() }
}

func reason(err error) string {
	if err == nil {
		return ""
	}
	text := err.Error()
	var known *protocol.Error
	if errors.As(err, &known) {
		text = known.Details
		if known.DevInfo != "" && !strings.Contains(text, known.DevInfo) {
			text += ": " + known.DevInfo
		}
		if inner := reason(errors.Unwrap(known)); inner != "" && !strings.Contains(text, inner) {
			text += ": " + inner
		}
	}
	return text[:min(len(text), 240)]
}

// answer gives one request to a real manager with that stored state, asking
// the library first for the check that refuses it.
func answer(t *testing.T, state []byte, s sample) (outcome, []byte) {
	t.Helper()
	m, done := openSample(t, state, s.now)
	defer done()
	request := func() *http.Request {
		return httptest.NewRequest(http.MethodPost, sampleOrigin+"/finish", strings.NewReader(s.body))
	}
	var begin CeremonyBegin
	var err error
	var identity SessionIdentity
	switch s.kind {
	case "trust":
		begin, err = m.BeginTrust(s.client, s.invitation, "Sample")
	case "reauth":
		// The page is signed in with the state's first session.
		// Opening the state may have dropped that session, so look in the file.
		var had State
		if err := json.Unmarshal(state, &had); err != nil || len(had.Sessions) == 0 {
			t.Fatalf("%s: the state has no session: %v", s.name, err)
		}
		identity = SessionIdentity{Digest: had.Sessions[0].Digest, TrustID: had.Sessions[0].TrustID}
		if begin, err = m.BeginReauthentication(s.client, identity); err != nil {
			return outcome{answer: err.Error(), check: "Shepherdr, before it asks for a passkey"}, nil
		}
	default:
		begin, err = m.BeginSignIn(s.client)
	}
	if err != nil {
		t.Fatalf("%s: begin: %v", s.name, err)
	}
	var current *ceremony
	for _, each := range m.ceremonies {
		current = each
	}
	current.session.Challenge = s.challenge

	var checked error
	id, first := []byte(nil), request()
	if checked = dropExtensionOutputs(first); checked == nil {
		var credential *webauthn.Credential
		if s.kind == "trust" {
			user, userErr := m.activeUserLocked()
			if userErr != nil {
				t.Fatal(userErr)
			}
			credential, checked = m.webauthn.FinishRegistration(user, current.session, first)
		} else {
			credential, checked = m.webauthn.FinishDiscoverableLogin(func(rawID, handle []byte) (webauthn.User, error) {
				user, _, err := m.discoverableUserLocked(rawID, handle)
				return user, err
			}, current.session, first)
		}
		if checked == nil {
			id = credential.ID
		}
	}
	switch s.kind {
	case "trust":
		_, err = m.FinishTrust(begin.ClientToken, request(), nil)
	case "reauth":
		_, err = m.FinishReauthentication(begin.ClientToken, request(), identity)
	default:
		_, err = m.FinishSignIn(begin.ClientToken, request(), nil)
	}
	if checked != nil && err == nil {
		t.Fatalf("%s: the library refuses it (%v) and Shepherdr doesn't", s.name, checked)
	}
	if err != nil {
		if checked == nil {
			return outcome{answer: err.Error(), check: "Shepherdr, after the library accepted it"}, nil
		}
		check := reason(checked)
		if check == "Error parsing attestation response" {
			// The library drops the cause here, so ask the part that knows it.
			var sent protocol.CredentialCreationResponse
			if json.Unmarshal([]byte(s.body), &sent) == nil {
				_, cause := sent.AttestationResponse.Parse()
				check += ": " + reason(cause)
			}
		}
		return outcome{answer: err.Error(), check: check}, nil
	}
	after, err := os.ReadFile(m.store.path)
	if err != nil {
		t.Fatal(err)
	}
	for _, record := range m.state.Credentials {
		if bytes.Equal(record.Credential.ID, id) {
			data, err := json.Marshal(record.Credential)
			if err != nil {
				t.Fatal(err)
			}
			return outcome{answer: "accepted", credential: string(data)}, after
		}
	}
	t.Fatalf("%s: accepted without a stored credential", s.name)
	return outcome{}, nil
}

// request is one response in parts. A case changes them before or after the
// signature, or changes the JSON.
type parts struct {
	client, auth, signature []byte
	id, handle              []byte
	object                  []byte // instead of format and statement
	format                  string
	statement               rawCBOR
}

func (p *parts) signed() []byte {
	hash := sha256.Sum256(p.client)
	return append(bytes.Clone(p.auth), hash[:]...)
}

type change struct {
	name   string
	key    *sampleKey
	before func(*parts)
	after  func(*parts)
	fields func(outer, inner map[string]any)
	text   func(string) string
}

func finishBody(t *testing.T, p *parts, c change, inner map[string]any) string {
	t.Helper()
	inner["clientDataJSON"] = b64(p.client)
	outer := map[string]any{"id": b64(p.id), "rawId": b64(p.id), "type": "public-key", "response": inner, "clientExtensionResults": map[string]any{}}
	if c.fields != nil {
		c.fields(outer, inner)
	}
	data, err := json.Marshal(outer)
	if err != nil {
		t.Fatal(err)
	}
	if c.text != nil {
		return c.text(string(data))
	}
	return string(data)
}

func trustBody(t *testing.T, challenge string, c change) string {
	t.Helper()
	p := &parts{client: clientData("webauthn.create", challenge, sampleOrigin, `,"crossOrigin":false`), id: c.key.id, format: "none", statement: pairs()}
	p.auth = authenticatorData(sampleRPID, up|uv|at, 5, attested(c.key.id, pairs(c.key.cose(t)...)))
	if c.before != nil {
		c.before(p)
	}
	if p.object == nil {
		p.object = pairs([2]any{"fmt", p.format}, [2]any{"attStmt", p.statement}, [2]any{"authData", p.auth})
	}
	if c.after != nil {
		c.after(p)
	}
	return finishBody(t, p, c, map[string]any{"attestationObject": b64(p.object), "transports": []string{"internal"}})
}

func signInBody(t *testing.T, challenge string, handle []byte, c change) string {
	t.Helper()
	p := &parts{client: clientData("webauthn.get", challenge, sampleOrigin, `,"crossOrigin":false`), id: c.key.id, handle: handle}
	p.auth = authenticatorData(sampleRPID, up|uv, 6)
	if c.before != nil {
		c.before(p)
	}
	p.signature = c.key.seal(t, p)
	if c.after != nil {
		c.after(p)
	}
	return finishBody(t, p, c, map[string]any{"authenticatorData": b64(p.auth), "signature": b64(p.signature), "userHandle": b64(p.handle)})
}

func TestRecordPasskeys(t *testing.T) {
	table := oracle.Create(t, "passkeys/cases.tsv", "case", "kind", "state", "invitation", "time", "challenge", "body", "answer", "check", "stored credential")
	out := filepath.Join(os.Getenv("ORACLE_OUT"), "passkeys", "states")
	if err := os.MkdirAll(out, 0o755); err != nil {
		t.Fatal(err)
	}
	states := map[string][]byte{}
	save := func(name string, data []byte) {
		states[name] = data
		if err := os.WriteFile(filepath.Join(out, name+".json"), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	count := 0
	accepted := map[string]bool{}
	run := func(s sample) []byte {
		if s.now.IsZero() {
			s.now = sampleTime.Add(time.Minute)
		}
		got, after := answer(t, states[s.state], s)
		table.Row(s.name, s.kind, s.state, s.invitation, s.now.Format(time.RFC3339Nano), s.challenge, s.body, got.answer, got.check, got.credential)
		accepted[s.name] = got.answer == "accepted"
		count++
		return after
	}
	challenge := func() string { data := make([]byte, 32); _, _ = rand.Read(data); return b64(data) }

	path := filepath.Join(t.TempDir(), "state", "access.json")
	opened, err := OpenProtected(OpenOptions{Path: path, PublicOrigin: sampleOrigin, Now: sampleTime})
	if err != nil {
		t.Fatal(err)
	}
	invitation := opened.BootstrapToken
	handle, _ := base64.RawURLEncoding.DecodeString(opened.Store.state.UserHandle)
	first, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	opened.Store.Close()
	save("new", first)

	// Every algorithm, from a new state to a sign-in.
	keys := map[string]*sampleKey{}
	order := []*sampleKey{}
	for _, each := range []struct {
		name      string
		algorithm int
	}{{"ES256", -7}, {"ES384", -35}, {"ES512", -36}, {"RS256", -257}, {"RS384", -258}, {"RS512", -259}, {"PS256", -37}, {"PS384", -38}, {"PS512", -39}, {"EdDSA", -8}} {
		key := newSampleKey(t, each.name, each.algorithm)
		keys[each.name] = key
		order = append(order, key)
		c := challenge()
		save(each.name+"-trusted", run(sample{name: each.name + " is trusted", kind: "trust", state: "new", invitation: invitation, challenge: c, body: trustBody(t, c, change{key: key})}))
		c = challenge()
		save(each.name+"-signed-in", run(sample{name: each.name + " signs in", kind: "sign-in", state: each.name + "-trusted", now: sampleTime.Add(2 * time.Minute), challenge: c, body: signInBody(t, c, handle, change{key: key})}))
	}

	// One state with every kind of device, two that count from 0 or can be
	// backed up, and a revoked one.
	zero, backed, revoked := newSampleKey(t, "zero", -7), newSampleKey(t, "backed up", -7), newSampleKey(t, "revoked", -7)
	trust := func(manager *Manager, key *sampleKey, token string, edit func(*parts)) {
		t.Helper()
		if token == "" {
			link, _, err := manager.CreateLocalInvitation()
			if err != nil {
				t.Fatal(err)
			}
			_, token, _ = strings.Cut(link, "#trust=")
		}
		begin, err := manager.BeginTrust("", token, key.name)
		if err != nil {
			t.Fatal(err)
		}
		body := trustBody(t, begin.Options.(*protocol.CredentialCreation).Response.Challenge.String(), change{key: key, before: edit})
		if _, err := manager.FinishTrust(begin.ClientToken, httptest.NewRequest("POST", sampleOrigin, strings.NewReader(body)), nil); err != nil {
			t.Fatal(key.name, err)
		}
	}
	manager, done := openSample(t, first, sampleTime.Add(time.Minute))
	for index, key := range order {
		trust(manager, key, map[bool]string{true: invitation}[index == 0], nil)
	}
	trust(manager, zero, "", func(p *parts) { copy(p.auth[33:37], []byte{0, 0, 0, 0}) })
	trust(manager, backed, "", func(p *parts) { p.auth[32] |= be })
	trust(manager, revoked, "", nil)
	for _, record := range manager.state.Credentials {
		if record.Label == "revoked" {
			if _, err := manager.RevokeLocal(record.TrustID); err != nil {
				t.Fatal(err)
			}
		}
	}
	link, _, err := manager.CreateLocalInvitation()
	if err != nil {
		t.Fatal(err)
	}
	_, second, _ := strings.Cut(link, "#trust=")
	many, err := os.ReadFile(manager.store.path)
	if err != nil {
		t.Fatal(err)
	}
	done()
	save("devices", many)

	// One request each, signed for c unless the case says otherwise.
	for _, each := range signInCases(t, keys, zero, backed, revoked, handle) {
		if each.key == nil {
			each.key = keys["ES256"]
		}
		c := challenge()
		run(sample{name: each.name, kind: "sign-in", state: "devices", now: sampleTime.Add(3 * time.Minute), challenge: c, body: signInBody(t, c, handle, each)})
	}
	fresh := newSampleKey(t, "new", -7)
	for _, each := range trustCases(t, fresh) {
		if each.key == nil {
			each.key = fresh
		}
		c := challenge()
		run(sample{name: each.name, kind: "trust", state: "new", invitation: invitation, challenge: c, body: trustBody(t, c, each)})
	}
	// The library stores a key without looking at it when the statement is none.
	// These are such keys. Each is trusted that way and, if Go stores it, signs in
	// from a state that holds it. A state has room for 32 devices, so each family
	// has its own.
	var plain []*sampleKey
	for index, each := range trustCases(t, fresh) {
		if strings.HasPrefix(each.name, "key: ") && accepted[each.name] {
			key := newSampleKey(t, each.name, -7)
			p := &parts{id: key.id, auth: authenticatorData(sampleRPID, up|uv|at, 5, attested(key.id, pairs(key.cose(t)...)))}
			trustCases(t, key)[index].before(p)
			key.spoilt = p.auth
			plain = append(plain, key)
		}
	}
	curves := append(oddCurveKeys(t, "ES384", -35), oddCurveKeys(t, "ES512", -36)...)
	numbers := append(oddRSAKeys("RS256", -257, crypto.SHA256), oddRSAKeys("PS256", -37, crypto.SHA256)...)
	for _, family := range []struct {
		state string
		keys  []*sampleKey
	}{{"odd-keys", plain}, {"odd-es384", curves[:len(curves)/2]}, {"odd-es512", curves[len(curves)/2:]}, {"odd-rsa", numbers}, {"odd-eddsa", oddEdwardsKeys(t)}} {
		var stored []*sampleKey
		manager, done := openSample(t, first, sampleTime.Add(time.Minute))
		for _, key := range family.keys {
			trusted := change{name: key.name, key: key}
			if key.spoilt != nil {
				trusted.before = func(p *parts) { p.auth = bytes.Clone(key.spoilt) }
			} else {
				c := challenge()
				run(sample{name: key.name, kind: "trust", state: "new", invitation: invitation, challenge: c, body: trustBody(t, c, trusted)})
			}
			if key.spoilt != nil || accepted[key.name] {
				trust(manager, key, "", trusted.before)
				stored = append(stored, key)
			}
			// A device can also sign for its own new key. Then the library has to look at it.
			c := challenge()
			run(sample{name: "packed by the key itself, " + key.name, kind: "trust", state: "new", invitation: invitation, challenge: c, body: trustBody(t, c, change{key: key, before: func(p *parts) {
				if trusted.before != nil {
					trusted.before(p)
				}
				p.format, p.statement = "packed", nil
				signature := key.seal(t, p)
				p.statement = pairs([2]any{"alg", key.named()}, [2]any{"sig", signature})
			}})})
		}
		data, err := os.ReadFile(manager.store.path)
		if err != nil {
			t.Fatal(err)
		}
		done()
		save(family.state, data)
		for _, key := range stored {
			every := []change{{key: key}}
			switch key.name {
			case "RS256 key: exponent 3":
				every = append(every, change{name: "a cube made without the private key", key: key, after: func(p *parts) { p.signature = cubeForgery(p, 256) }})
			case "EdDSA key: the neutral point, signed without a private key":
				every = append(every, neutralCases(key)...)
			}
			for _, each := range every {
				c, name := challenge(), "signs in with "+key.name
				if each.name != "" {
					name += "; " + each.name
				}
				run(sample{name: name, kind: "sign-in", state: family.state, now: sampleTime.Add(3 * time.Minute), challenge: c, body: signInBody(t, c, handle, each)})
			}
		}
	}
	// Each algorithm's good key signing for itself, and under another's name.
	for _, key := range order {
		for _, named := range []int{key.algorithm, -65535} {
			c := challenge()
			run(sample{name: "packed by the key itself, " + key.name + map[bool]string{false: ", named as another algorithm"}[named == key.algorithm], kind: "trust", state: "new", invitation: invitation, challenge: c, body: trustBody(t, c, change{key: key, before: func(p *parts) {
				p.format, p.statement = "packed", pairs([2]any{"alg", named}, [2]any{"sig", key.seal(t, p)})
			}})})
		}
	}

	// Signing in once more, as Shepherdr asks before it trusts or revokes a
	// device. The page has the state's first session, that of ES256.
	for _, each := range reauthCases(t, keys, revoked) {
		if each.key == nil {
			each.key = keys["ES256"]
		}
		c := challenge()
		after := run(sample{name: each.name, kind: "reauth", state: "devices", now: sampleTime.Add(3 * time.Minute), challenge: c, body: signInBody(t, c, handle, each)})
		switch each.name {
		case "a good passkey":
			save("reauth-done", after)
		case "the passkey of another trusted device":
			save("reauth-done-by-another", after)
		}
	}
	c := challenge()
	run(sample{name: "the session has ended", kind: "reauth", state: "devices", now: sampleTime.Add(400 * 24 * time.Hour), challenge: c, body: signInBody(t, c, handle, change{key: keys["ES256"]})})

	storedCases(t, states["devices"], func(name string, data []byte) {
		save(name, data)
		for _, key := range order[:4] {
			c := challenge()
			after := run(sample{name: "signs in from an older file, " + key.name, kind: "sign-in", state: name, now: sampleTime.Add(3 * time.Minute), challenge: c, body: signInBody(t, c, handle, change{key: key})})
			if key == order[0] {
				save(name+"-signed-in", after)
			}
		}
	})

	c = challenge()
	run(sample{name: "a passkey that is already trusted", kind: "trust", state: "devices", invitation: second, now: sampleTime.Add(3 * time.Minute), challenge: c, body: trustBody(t, c, change{key: keys["ES256"]})})
	c = challenge()
	run(sample{name: "a revoked passkey is trusted again", kind: "trust", state: "devices", invitation: second, now: sampleTime.Add(3 * time.Minute), challenge: c, body: trustBody(t, c, change{key: revoked})})
	t.Logf("%d cases", count)
}

type signatureParts struct{ R, S *big.Int }

func splitSignature(t *testing.T, signature []byte) signatureParts {
	t.Helper()
	var got signatureParts
	if _, err := asn1.Unmarshal(signature, &got); err != nil {
		t.Fatal(err)
	}
	return got
}

func joinSignature(r, s *big.Int) []byte {
	data, err := asn1.Marshal(signatureParts{r, s})
	if err != nil {
		panic(err)
	}
	return data
}

// clientCases spoil the client data, the same for both kinds.
func clientCases(kind string) []change {
	client := func(origin, more string) func(*parts) {
		return func(p *parts) {
			var had struct{ Challenge string }
			_ = json.Unmarshal(p.client, &had)
			p.client = clientData(kind, had.Challenge, origin, more)
		}
	}
	rawClient := func(edit func(string) string) func(*parts) {
		return func(p *parts) { p.client = []byte(edit(string(p.client))) }
	}
	var cases []change
	for _, origin := range []string{"https://evil.example", "https://shepherdr.example:443", "https://shepherdr.example:8443", "http://shepherdr.example", "https://shepherdr.example/", "https://shepherdr.example/path?x#y", "https://SHEPHERDR.example", "HTTPS://shepherdr.example", "https://user@shepherdr.example", "https://a.shepherdr.example", "https://shepherdr.example.", " https://shepherdr.example", "shepherdr.example", "https://shepherdr.example:", "null", ""} {
		cases = append(cases, change{name: "origin: " + origin, before: client(origin, "")})
	}
	cases = append(cases, []change{
		{name: "client data: crossOrigin true", before: client(sampleOrigin, `,"crossOrigin":true`)},
		{name: "client data: no crossOrigin", before: client(sampleOrigin, "")},
		{name: "client data: crossOrigin null", before: client(sampleOrigin, `,"crossOrigin":null`)},
		{name: "client data: crossOrigin is text", before: client(sampleOrigin, `,"crossOrigin":"false"`)},
		{name: "client data: topOrigin", before: client(sampleOrigin, `,"topOrigin":"`+sampleOrigin+`"`)},
		{name: "client data: topOrigin and crossOrigin", before: client(sampleOrigin, `,"crossOrigin":true,"topOrigin":"`+sampleOrigin+`"`)},
		{name: "client data: topOrigin empty", before: client(sampleOrigin, `,"topOrigin":""`)},
		{name: "client data: an unknown field", before: client(sampleOrigin, `,"other_keys_can_be_added_here":"x"`)},
		{name: "client data: tokenBinding present without an id", before: client(sampleOrigin, `,"tokenBinding":{"status":"present"}`)},
		{name: "client data: tokenBinding of an unknown status", before: client(sampleOrigin, `,"tokenBinding":{"status":"x"}`)},
		{name: "client data: tokenBinding supported", before: client(sampleOrigin, `,"tokenBinding":{"status":"supported"}`)},
		{name: "client data: origin twice, the last is right", before: rawClient(func(s string) string {
			return strings.Replace(s, `"origin"`, `"origin":"https://evil.example","origin"`, 1)
		})},
		{name: "client data: names in capitals", before: rawClient(func(s string) string { return strings.Replace(s, `"origin"`, `"ORIGIN"`, 1) })},
		{name: "client data: spaces and another order", before: rawClient(func(s string) string {
			var had struct{ Challenge string }
			_ = json.Unmarshal([]byte(s), &had)
			return "{ \"origin\" : \"" + sampleOrigin + "\",\n\t\"challenge\":\"" + had.Challenge + "\", \"type\":\"" + kind + "\" }\n"
		})},
		{name: "client data: a byte order mark", before: rawClient(func(s string) string { return "\ufeff" + s })},
		{name: "client data: text after it", before: rawClient(func(s string) string { return s + "x" })},
		{name: "client data: cut short", before: rawClient(func(s string) string { return s[:len(s)-1] })},
		{name: "client data: empty", before: func(p *parts) { p.client = nil }},
		{name: "client data: bytes that aren't UTF-8 in an unknown field", before: client(sampleOrigin, ",\"x\":\"\xff\"")},
		{name: "client data: changed after signing", after: rawClient(func(s string) string { return strings.Replace(s, "{", "{ ", 1) })},
	}...)
	return cases
}

func reauthCases(t *testing.T, keys map[string]*sampleKey, revoked *sampleKey) []change {
	swap := func(from, to string) func(*parts) {
		return func(p *parts) { p.client = []byte(strings.Replace(string(p.client), from, to, 1)) }
	}
	flags := func(flags byte) func(*parts) { return func(p *parts) { p.auth[32] = flags } }
	return []change{
		{name: "a good passkey"},
		{name: "the passkey of another trusted device", key: keys["EdDSA"]},
		{name: "the passkey of a revoked device", key: revoked},
		{name: "a passkey nobody trusted", key: newSampleKey(t, "", -7)},
		{name: "signed by an unknown key", after: func(p *parts) { p.signature = newSampleKey(t, "", -7).sign(t, p.signed()) }},
		{name: "no signature", after: func(p *parts) { p.signature = nil }},
		{name: "challenge: another", before: swap(`"challenge":"`, `"challenge":"x`)},
		{name: "type: create", before: swap("webauthn.get", "webauthn.create")},
		{name: "origin: another", before: swap(sampleOrigin, "https://evil.example")},
		{name: "crossOrigin true", before: swap("false", "true")},
		{name: "RP ID: another", before: func(p *parts) { copy(p.auth, authenticatorData("evil.example", 0, 0)[:32]) }},
		{name: "flags: no user present", before: flags(uv)},
		{name: "flags: no user verified", before: flags(up)},
		{name: "counter: going back", before: func(p *parts) { again(p, 4) }},
		{name: "user handle: another", after: func(p *parts) { p.handle = bytes.Repeat([]byte{1}, 64) }},
		{name: "user handle: empty", after: func(p *parts) { p.handle = nil }},
	}
}

func signInCases(t *testing.T, keys map[string]*sampleKey, zero, backed, revoked *sampleKey, handle []byte) []change {
	client := func(kind, origin, more string) func(*parts) {
		return func(p *parts) {
			var had struct{ Challenge string }
			_ = json.Unmarshal(p.client, &had)
			p.client = clientData(kind, had.Challenge, origin, more)
		}
	}
	rawClient := func(edit func(string) string) func(*parts) {
		return func(p *parts) { p.client = []byte(edit(string(p.client))) }
	}
	flags := func(flags byte) func(*parts) { return func(p *parts) { p.auth[32] = flags } }
	counter := func(value uint32) func(*parts) {
		return func(p *parts) { binary.BigEndian.PutUint32(p.auth[33:], value) }
	}
	rpID := func(name string) func(*parts) {
		return func(p *parts) { p.auth = authenticatorData(name, up|uv, 6) }
	}
	signature := func(edit func([]byte) []byte) func(*parts) {
		return func(p *parts) { p.signature = edit(p.signature) }
	}
	order := elliptic.P256().Params().N
	numbers := func(edit func(r, s *big.Int) (*big.Int, *big.Int)) func(*parts) {
		return signature(func(old []byte) []byte {
			got := splitSignature(t, old)
			return joinSignature(edit(got.R, got.S))
		})
	}
	extended := func(data []byte) func(*parts) {
		return func(p *parts) { p.auth = append(authenticatorData(sampleRPID, up|uv|ed, 6), data...) }
	}
	set := func(outer bool, name string, value any) func(outer, inner map[string]any) {
		return func(o, i map[string]any) {
			if outer {
				o[name] = value
			} else {
				i[name] = value
			}
		}
	}
	drop := func(outer bool, name string) func(outer, inner map[string]any) {
		return func(o, i map[string]any) {
			if outer {
				delete(o, name)
			} else {
				delete(i, name)
			}
		}
	}
	cases := []change{
		{name: "a good sign-in"},
		{name: "signed by another trusted device's key", after: func(p *parts) { p.signature = newKeyLike(keys["ES256"], zero).sign(t, p.signed()) }},
		{name: "signed by an unknown key", after: func(p *parts) { p.signature = newSampleKey(t, "", -7).sign(t, p.signed()) }},
		{name: "another trusted device's id with this device's signature", after: func(p *parts) { p.id = zero.id }},
		{name: "a revoked device", key: revoked},
		{name: "a device nobody trusted", key: newSampleKey(t, "", -7)},

		{name: "challenge: another", before: rawClient(func(s string) string { return strings.Replace(s, `"challenge":"`, `"challenge":"x`, 1) })},
		{name: "challenge: empty", before: func(p *parts) { p.client = clientData("webauthn.get", "", sampleOrigin, "") }},
		{name: "challenge: padded", before: rawClient(func(s string) string { return strings.Replace(s, `","origin`, `=","origin`, 1) })},
		{name: "challenge: missing", before: func(p *parts) { p.client = []byte(`{"type":"webauthn.get","origin":"` + sampleOrigin + `"}`) }},
		{name: "type: create", before: client("webauthn.create", sampleOrigin, "")},
		{name: "type: other case", before: client("Webauthn.get", sampleOrigin, "")},
	}
	cases = append(cases, clientCases("webauthn.get")...)
	cases = append(cases, []change{
		{name: "RP ID: another", before: rpID("evil.example")},
		{name: "RP ID: the parent", before: rpID("example")},
		{name: "RP ID: with the scheme", before: rpID(sampleOrigin)},
		{name: "RP ID: in capitals", before: rpID("SHEPHERDR.example")},
		{name: "RP ID: right only after signing", before: rpID("evil.example"), after: func(p *parts) { copy(p.auth, authenticatorData(sampleRPID, 0, 0)[:32]) }},

		{name: "flags: none", before: flags(0)},
		{name: "flags: no user present", before: flags(uv)},
		{name: "flags: no user verified", before: flags(up)},
		{name: "flags: user verified only after signing", before: flags(up), after: flags(up | uv)},
		{name: "flags: user present only after signing", before: flags(uv), after: flags(up | uv)},
		{name: "flags: may be backed up, which it couldn't before", before: flags(up | uv | be)},
		{name: "flags: may be backed up only after signing", after: flags(up | uv | be)},
		{name: "flags: backed up, and may not be", before: flags(up | uv | bs)},
		{name: "flags: backed up, as it may be", key: backed, before: flags(up | uv | be | bs)},
		{name: "flags: may be backed up and isn't", key: backed, before: flags(up | uv | be)},
		{name: "flags: may no longer be backed up", key: backed, before: flags(up | uv)},
		{name: "flags: reserved 2 and 32", before: flags(up | uv | 2 | 32)},
		{name: "flags: a key is said to follow and doesn't", before: flags(up | uv | at)},
		{name: "flags: extensions are said to follow and don't", before: flags(up | uv | ed)},
		{name: "a key follows, as at registration", before: func(p *parts) {
			p.auth = authenticatorData(sampleRPID, up|uv|at, 6, attested(p.id, pairs(keys["ES256"].cose(t)...)))
		}},

		{name: "counter: 7 after 5", before: counter(7)},
		{name: "counter: the largest", before: counter(1<<32 - 1)},
		{name: "counter: the same", before: counter(5)},
		{name: "counter: going back", before: counter(4)},
		{name: "counter: 0 after 5", before: counter(0)},
		{name: "counter: 0 after 0", key: zero, before: counter(0)},
		{name: "counter: 1 after 0", key: zero, before: counter(1)},
		{name: "counter: changed after signing", after: counter(9)},

		{name: "authenticator data: empty", before: func(p *parts) { p.auth = nil }},
		{name: "authenticator data: 36 bytes", before: func(p *parts) { p.auth = p.auth[:36] }},
		{name: "authenticator data: a byte left over", before: func(p *parts) { p.auth = append(p.auth, 0) }},
		{name: "extensions: a map", before: extended(encode(map[string]any{"credProtect": 2}))},
		{name: "extensions: an empty map", before: extended(pairs())},
		{name: "extensions: not a map", before: extended([]byte{0x01})},
		{name: "extensions: the same name twice", before: extended(pairs([2]any{"a", 1}, [2]any{"a", 2}))},
		{name: "extensions: a tag", before: extended(pairs([2]any{"a", rawCBOR{0xc0, 0x61, 'x'}}))},
		{name: "extensions: a map without a length", before: extended([]byte{0xbf, 0x61, 'a', 1, 0xff})},
		{name: "extensions: a byte left over", before: extended(append(pairs([2]any{"a", 1}), 0))},
		{name: "extensions: cut short", before: extended([]byte{0xa1, 0x61, 'a'})},
		{name: "extensions: changed after signing", before: extended(pairs([2]any{"a", 1})), after: func(p *parts) { p.auth[len(p.auth)-1] = 2 }},

		{name: "signature: s replaced by the order minus s", after: numbers(func(r, s *big.Int) (*big.Int, *big.Int) { return r, new(big.Int).Sub(order, s) })},
		{name: "signature: s plus 1, still good DER", after: numbers(func(r, s *big.Int) (*big.Int, *big.Int) { return r, new(big.Int).Add(s, big.NewInt(1)) })},
		{name: "signature: r and s swapped", after: numbers(func(r, s *big.Int) (*big.Int, *big.Int) { return s, r })},
		{name: "signature: r is 0", after: numbers(func(r, s *big.Int) (*big.Int, *big.Int) { return new(big.Int), s })},
		{name: "signature: s is 0", after: numbers(func(r, s *big.Int) (*big.Int, *big.Int) { return r, new(big.Int) })},
		{name: "signature: both are 0", after: numbers(func(r, s *big.Int) (*big.Int, *big.Int) { return new(big.Int), new(big.Int) })},
		{name: "signature: r is the order", after: numbers(func(r, s *big.Int) (*big.Int, *big.Int) { return order, s })},
		{name: "signature: s is the order", after: numbers(func(r, s *big.Int) (*big.Int, *big.Int) { return r, order })},
		{name: "signature: r plus the order", after: numbers(func(r, s *big.Int) (*big.Int, *big.Int) { return new(big.Int).Add(r, order), s })},
		{name: "signature: s plus the order", after: numbers(func(r, s *big.Int) (*big.Int, *big.Int) { return r, new(big.Int).Add(s, order) })},
		{name: "signature: r is negative", after: numbers(func(r, s *big.Int) (*big.Int, *big.Int) { return new(big.Int).Neg(r), s })},
		{name: "signature: s of 100 bytes", after: numbers(func(r, s *big.Int) (*big.Int, *big.Int) { return r, new(big.Int).Lsh(s, 550) })},
		{name: "signature: empty", after: signature(func(s []byte) []byte { return nil })},
		{name: "signature: a byte left over", after: signature(func(s []byte) []byte { return append(s, 0) })},
		{name: "signature: a byte left over inside", after: signature(func(s []byte) []byte { s = append(s, 0); s[1]++; return s })},
		{name: "signature: a third number", after: signature(func(s []byte) []byte { s = append(s, 2, 1, 1); s[1] += 3; return s })},
		{name: "signature: cut short", after: signature(func(s []byte) []byte { return s[:len(s)-1] })},
		{name: "signature: a long length", after: signature(func(s []byte) []byte { return append([]byte{0x30, 0x81, s[1]}, s[2:]...) })},
		{name: "signature: a length without an end", after: signature(func(s []byte) []byte { return append(append([]byte{0x30, 0x80}, s[2:]...), 0, 0) })},
		{name: "signature: r with a zero too many", after: signature(func(s []byte) []byte {
			return append([]byte{0x30, s[1] + 1, 2, s[3] + 1, 0}, s[4:]...)
		})},
		{name: "signature: r as a bit string", after: signature(func(s []byte) []byte { s[2] = 3; return s })},
		{name: "signature: a set instead of a sequence", after: signature(func(s []byte) []byte { s[0] = 0x31; return s })},
		{name: "signature: r and s as 64 plain bytes", after: signature(func(s []byte) []byte {
			got := splitSignature(t, s)
			return append(got.R.FillBytes(make([]byte, 32)), got.S.FillBytes(make([]byte, 32))...)
		})},

		{name: "user handle: another", after: func(p *parts) { p.handle = bytes.Repeat([]byte{1}, 64) }},
		{name: "user handle: cut short", after: func(p *parts) { p.handle = p.handle[:63] }},
		{name: "user handle: empty", after: func(p *parts) { p.handle = nil }},
		{name: "user handle: missing", fields: drop(false, "userHandle")},
		{name: "user handle: null", fields: set(false, "userHandle", nil)},
		{name: "authenticatorData missing", fields: drop(false, "authenticatorData")},
		{name: "clientDataJSON missing", fields: drop(false, "clientDataJSON")},
		{name: "signature missing", fields: drop(false, "signature")},
		{name: "signature a number", fields: set(false, "signature", 1)},
		{name: "response missing", fields: drop(true, "response")},
		{name: "response null", fields: set(true, "response", nil)},
		{name: "an unknown field inside", fields: set(false, "extra", 1)},
	}...)
	for _, name := range []string{"ES384", "ES512", "RS256", "RS384", "RS512", "PS256", "PS384", "PS512", "EdDSA"} {
		key := keys[name]
		cases = append(cases,
			change{name: name + ": a good sign-in", key: key},
			change{name: name + ": the counter changed after signing", key: key, after: counter(9)},
			change{name: name + ": the last byte of the signature changed", key: key, after: signature(func(s []byte) []byte { s[len(s)-1] ^= 1; return s })},
			change{name: name + ": the signature is a byte short", key: key, after: signature(func(s []byte) []byte { return s[:len(s)-1] })},
			change{name: name + ": the signature is a byte long", key: key, after: signature(func(s []byte) []byte { return append(s, 0) })},
			change{name: name + ": another key", key: key, after: func(p *parts) { p.signature = newSampleKey(t, "", key.algorithm).sign(t, p.signed()) }},
		)
		if public, ok := key.key.Public().(*ecdsa.PublicKey); ok {
			n := public.Curve.Params().N
			cases = append(cases, change{name: name + ": s replaced by the order minus s", key: key, after: numbers(func(r, s *big.Int) (*big.Int, *big.Int) { return r, new(big.Int).Sub(n, s) })},
				change{name: name + ": r plus the order", key: key, after: numbers(func(r, s *big.Int) (*big.Int, *big.Int) { return new(big.Int).Add(r, n), s })})
		}
		if public, ok := key.key.Public().(*rsa.PublicKey); ok {
			cases = append(cases, change{name: name + ": the signature plus the modulus", key: key, after: signature(func(s []byte) []byte {
				return new(big.Int).Add(new(big.Int).SetBytes(s), public.N).Bytes()
			})}, change{name: name + ": the signature with a zero in front", key: key, after: signature(func(s []byte) []byte { return append([]byte{0}, s...) })},
				change{name: name + ": the signature is all zeros", key: key, after: signature(func(s []byte) []byte { return make([]byte, len(s)) })})
			if strings.HasPrefix(name, "PS") {
				for _, salt := range []int{20, rsa.PSSSaltLengthAuto} {
					cases = append(cases, change{name: name + ": salt of " + map[int]string{20: "20 bytes", rsa.PSSSaltLengthAuto: "the most bytes"}[salt], key: key, after: func(p *parts) {
						h := key.hash.New()
						h.Write(p.signed())
						p.signature, _ = key.key.Sign(rand.Reader, h.Sum(nil), &rsa.PSSOptions{SaltLength: salt, Hash: key.hash})
					}})
				}
			}
			other := map[string]string{"RS": "PS", "PS": "RS"}[name[:2]] + name[2:]
			cases = append(cases, change{name: name + ": signed the way of " + other, key: key, after: func(p *parts) {
				p.signature = (&sampleKey{algorithm: keys[other].algorithm, key: key.key, hash: key.hash}).sign(t, p.signed())
			}})
		}
	}
	// The order of the group that Ed25519 works in.
	group, _ := new(big.Int).SetString("7237005577332262213973186563042994240857116359379907606001950938285454250989", 10)
	cases = append(cases, change{name: "EdDSA: S plus the group's order", key: keys["EdDSA"], after: signature(func(s []byte) []byte {
		big1 := make([]byte, 32)
		for index := range 32 {
			big1[index] = s[63-index]
		}
		sum := new(big.Int).Add(new(big.Int).SetBytes(big1), group).FillBytes(make([]byte, 32))
		for index := range 32 {
			s[63-index] = sum[index]
		}
		return s
	})})
	// What the cases above leave out, by the name they would have.
	had := map[string]bool{}
	for _, each := range cases {
		had[each.name] = true
	}
	for _, each := range signatureCases(t, "signature: ", keys["ES256"]) {
		if !had[each.name] {
			cases = append(cases, each)
		}
	}
	for _, name := range []string{"ES384", "ES512"} {
		cases = append(cases, signatureCases(t, name+": ", keys[name])...)
	}
	for _, name := range []string{"RS256", "RS384", "RS512", "PS256", "PS384", "PS512"} {
		cases = append(cases, rsaCases(name+": ", keys[name])...)
	}
	cases = append(cases, eddsaCases(keys["EdDSA"])...)
	return append(cases, bodyCases()...)
}

// newKeyLike signs with other's key and keeps the id of the first.
func newKeyLike(_, other *sampleKey) *sampleKey { return other }

// bodyCases spoil the JSON around the response, the same for both kinds.
func bodyCases() []change {
	outer := func(name string, value any) func(outer, inner map[string]any) {
		return func(o, _ map[string]any) { o[name] = value }
	}
	without := func(name string) func(outer, inner map[string]any) {
		return func(o, _ map[string]any) { delete(o, name) }
	}
	with := func(name string, edit func(string) string) func(outer, inner map[string]any) {
		return func(o, _ map[string]any) { o[name] = edit(o[name].(string)) }
	}
	padded := func(s string) string { return s + "=" }
	return []change{
		{name: "body: id missing", fields: without("id")},
		{name: "body: rawId missing", fields: without("rawId")},
		{name: "body: type missing", fields: without("type")},
		{name: "body: type another", fields: outer("type", "password")},
		{name: "body: type in capitals", fields: outer("type", "Public-Key")},
		{name: "body: id empty", fields: outer("id", "")},
		{name: "body: id isn't rawId", fields: outer("id", "AAAA")},
		{name: "body: id padded", fields: with("id", padded)},
		{name: "body: rawId padded", fields: with("rawId", padded)},
		{name: "body: id and rawId padded", fields: func(o, _ map[string]any) { o["id"] = padded(o["id"].(string)); o["rawId"] = o["id"] }},
		{name: "body: rawId with a line end inside", fields: with("rawId", func(s string) string { return s[:4] + "\n" + s[4:] })},
		{name: "body: id a number", fields: outer("id", 1)},
		{name: "body: an unknown field", fields: outer("extra", map[string]any{"a": 1})},
		{name: "body: authenticatorAttachment unknown", fields: outer("authenticatorAttachment", "other")},
		{name: "body: authenticatorAttachment a number", fields: outer("authenticatorAttachment", 1)},
		{name: "body: no extension results", fields: without("clientExtensionResults")},
		{name: "body: extension results of a wrong type", fields: outer("clientExtensionResults", "x")},
		{name: "body: known extension results of a wrong type", fields: outer("clientExtensionResults", map[string]any{"appid": "yes", "prf": nil})},
		{name: "body: names in capitals", text: func(s string) string { return strings.Replace(s, `"rawId"`, `"RAWID"`, 1) }},
		{name: "body: id twice, the last is right", text: func(s string) string { return strings.Replace(s, `{`, `{"id":"AAAA",`, 1) }},
		{name: "body: something after it", text: func(s string) string { return s + "{}" }},
		{name: "body: a line end after it", text: func(s string) string { return s + "\r\n" }},
		{name: "body: cut short", text: func(s string) string { return s[:len(s)-1] }},
		{name: "body: empty", text: func(string) string { return "" }},
		{name: "body: null", text: func(string) string { return "null" }},
		{name: "body: a list", text: func(s string) string { return "[" + s + "]" }},
	}
}

func trustCases(t *testing.T, key *sampleKey) []change {
	cose := func(edit func([][2]any) [][2]any) func(*parts) {
		return func(p *parts) {
			p.auth = authenticatorData(sampleRPID, up|uv|at, 5, attested(p.id, pairs(edit(key.cose(t))...)))
		}
	}
	value := func(name int, to any) func(*parts) {
		return cose(func(all [][2]any) [][2]any {
			for index := range all {
				if all[index][0] == name {
					all[index][1] = to
				}
			}
			return all
		})
	}
	rawKey := func(data []byte) func(*parts) {
		return func(p *parts) { p.auth = authenticatorData(sampleRPID, up|uv|at, 5, attested(p.id, data)) }
	}
	flags := func(flags byte) func(*parts) { return func(p *parts) { p.auth[32] = flags } }
	client := func(edit func(string) string) func(*parts) {
		return func(p *parts) { p.client = []byte(edit(string(p.client))) }
	}
	swap := func(from, to string) func(*parts) {
		return client(func(s string) string { return strings.Replace(s, from, to, 1) })
	}
	object := func(make func(p *parts) []byte) func(*parts) {
		return func(p *parts) { p.object = make(p) }
	}
	longID := func(size int) func(*parts) {
		return func(p *parts) {
			p.id = bytes.Repeat([]byte{7}, size)
			p.auth = authenticatorData(sampleRPID, up|uv|at, 5, attested(p.id, pairs(key.cose(t)...)))
		}
	}
	other := func(algorithm int, edit func([][2]any) [][2]any) func(*parts) {
		made := newSampleKey(t, "", algorithm)
		return func(p *parts) {
			p.auth = authenticatorData(sampleRPID, up|uv|at, 5, attested(p.id, pairs(edit(made.cose(t))...)))
		}
	}
	coordinate := func(index int) []byte { return key.cose(t)[index][1].([]byte) }
	packed := func(edit func(p *parts) rawCBOR) func(*parts) {
		return func(p *parts) { p.format, p.statement = "packed", edit(p) }
	}
	certificateKey, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	certificate := func(change func(*x509.Certificate)) []byte {
		template := &x509.Certificate{SerialNumber: big.NewInt(1), NotBefore: sampleTime.Add(-24 * time.Hour), NotAfter: sampleTime.AddDate(20, 0, 0), BasicConstraintsValid: true,
			Subject: pkix.Name{Country: []string{"PT"}, Organization: []string{"Sample"}, OrganizationalUnit: []string{"Authenticator Attestation"}, CommonName: "Sample"}}
		change(template)
		data, err := x509.CreateCertificate(rand.Reader, template, template, &certificateKey.PublicKey, certificateKey)
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	withCertificate := func(change func(*x509.Certificate)) func(*parts) {
		data := certificate(change)
		return packed(func(p *parts) rawCBOR {
			signature := (&sampleKey{algorithm: -7, key: certificateKey, hash: crypto.SHA256}).sign(t, p.signed())
			return pairs([2]any{"alg", -7}, [2]any{"sig", signature}, [2]any{"x5c", [][]byte{data}})
		})
	}
	u2f := func(p *parts, spoil bool) rawCBOR {
		hash, client := sha256.Sum256([]byte(sampleRPID)), sha256.Sum256(p.client)
		data := append([]byte{0}, hash[:]...)
		data = append(append(data, client[:]...), p.id...)
		data = append(append(append(data, 4), coordinate(3)...), coordinate(4)...)
		if spoil {
			data[0] = 1
		}
		signature := (&sampleKey{algorithm: -7, key: certificateKey, hash: crypto.SHA256}).sign(t, data)
		return pairs([2]any{"sig", signature}, [2]any{"x5c", [][]byte{certificate(func(*x509.Certificate) {})}})
	}
	plain := func(p *parts) [][2]any {
		return [][2]any{{"fmt", "none"}, {"attStmt", pairs()}, {"authData", p.auth}}
	}
	cases := []change{
		{name: "a good registration"},
		{name: "challenge: another", before: swap(`"challenge":"`, `"challenge":"x`)},
		{name: "type: get", before: swap("webauthn.create", "webauthn.get")},
		{name: "RP ID: another", before: func(p *parts) { copy(p.auth, authenticatorData("evil.example", 0, 0)[:32]) }},
		{name: "flags: no user present", before: flags(uv | at)},
		{name: "flags: no user verified", before: flags(up | at)},
		{name: "flags: may be backed up", before: flags(up | uv | at | be)},
		{name: "flags: backed up, and may not be", before: flags(up | uv | at | bs)},
		{name: "flags: no key said to follow, and one does", before: flags(up | uv)},
		{name: "no key", before: func(p *parts) { p.auth = authenticatorData(sampleRPID, up|uv, 5) }},
		{name: "counter: 0", before: func(p *parts) { copy(p.auth[33:37], []byte{0, 0, 0, 0}) }},
		{name: "extensions: a map", before: func(p *parts) {
			p.auth = append(p.auth, pairs([2]any{"credProtect", 2})...)
			p.auth[32] |= ed
		}},
		{name: "authenticator data: a byte left over", before: func(p *parts) { p.auth = append(p.auth, 0) }},

		{name: "id: not the attested one", after: func(p *parts) { p.id = bytes.Repeat([]byte{9}, 32) }},
		{name: "id: 1 byte", before: longID(1)},
		{name: "id: 1023 bytes", before: longID(1023)},
		{name: "id: 1024 bytes", before: longID(1024)},
		{name: "id: no bytes", before: longID(0)},
		{name: "id: no attested bytes, and one outside", before: longID(0), after: func(p *parts) { p.id = []byte{7} }},
		{name: "id: longer than what follows", before: func(p *parts) { p.auth = p.auth[:60] }},

		{name: "key: a point that isn't on the curve", before: value(-3, bytes.Repeat([]byte{1}, 32))},
		{name: "key: a coordinate not below the field's prime", before: cose(func(all [][2]any) [][2]any {
			x, y := abovePrime(elliptic.P256().Params())
			all[3][1], all[4][1] = x.FillBytes(make([]byte, 32)), y.FillBytes(make([]byte, 32))
			return all
		})},
		{name: "key: the point 0, 0", before: cose(func(all [][2]any) [][2]any {
			all[3][1], all[4][1] = make([]byte, 32), make([]byte, 32)
			return all
		})},
		{name: "key: x of 31 bytes", before: value(-2, coordinate(3)[1:])},
		{name: "key: x with a zero in front", before: value(-2, append([]byte{0}, coordinate(3)...))},
		{name: "key: y as a sign only", before: value(-3, true)},
		{name: "key: no y", before: cose(func(all [][2]any) [][2]any { return all[:4] })},
		{name: "key: no kind", before: cose(func(all [][2]any) [][2]any { return all[1:] })},
		{name: "key: no algorithm", before: cose(func(all [][2]any) [][2]any { return append(all[:1], all[2:]...) })},
		{name: "key: an unknown kind", before: value(1, 9)},
		{name: "key: kind of another algorithm", before: value(1, 3)},
		{name: "key: an algorithm that wasn't offered (-47)", before: value(3, -47)},
		{name: "key: algorithm of a larger curve", before: value(3, -35)},
		{name: "key: another curve's number", before: value(-1, 2)},
		{name: "key: an unknown field", before: cose(func(all [][2]any) [][2]any { return append(all, [2]any{-70, 1}) })},
		{name: "key: another order", before: cose(func(all [][2]any) [][2]any { all[0], all[4] = all[4], all[0]; return all })},
		{name: "key: a field twice", before: cose(func(all [][2]any) [][2]any { return append(all, [2]any{3, -7}) })},
		{name: "key: a number written longer than needed", before: cose(func(all [][2]any) [][2]any { all[0][1] = rawCBOR{0x18, 2}; return all })},
		{name: "key: a map without a length", before: func(p *parts) {
			data := pairs(key.cose(t)...)
			data[0] = 0xbf
			p.auth = authenticatorData(sampleRPID, up|uv|at, 5, attested(p.id, append(data, 0xff)))
		}},
		{name: "key: a tag", before: cose(func(all [][2]any) [][2]any {
			all[3][1] = rawCBOR(append([]byte{0xc2}, encode(all[3][1])...))
			return all
		})},
		{name: "key: a list", before: rawKey([]byte{0x80})},
		{name: "key: cut short", before: func(p *parts) { p.auth = p.auth[:len(p.auth)-1] }},
		{name: "ES384 key: a good registration", before: other(-35, func(all [][2]any) [][2]any { return all })},
		{name: "key: no curve", before: cose(func(all [][2]any) [][2]any { return append(all[:2], all[3:]...) })},

		{name: "statement: none with something in it", before: func(p *parts) { p.statement = pairs([2]any{"a", 1}) }},
		{name: "statement: an unknown format", before: func(p *parts) { p.format = "other" }},
		{name: "statement: an empty format", before: func(p *parts) { p.format = "" }},
		{name: "statement: packed by the key itself", before: packed(func(p *parts) rawCBOR { return pairs([2]any{"alg", -7}, [2]any{"sig", key.sign(t, p.signed())}) })},
		{name: "statement: packed, signed by another key", before: packed(func(p *parts) rawCBOR {
			return pairs([2]any{"alg", -7}, [2]any{"sig", newSampleKey(t, "", -7).sign(t, p.signed())})
		})},
		{name: "statement: packed, another algorithm", before: packed(func(p *parts) rawCBOR { return pairs([2]any{"alg", -8}, [2]any{"sig", key.sign(t, p.signed())}) })},
		{name: "statement: packed, no signature", before: packed(func(*parts) rawCBOR { return pairs([2]any{"alg", -7}) })},
		{name: "statement: packed, no algorithm", before: packed(func(p *parts) rawCBOR { return pairs([2]any{"sig", key.sign(t, p.signed())}) })},
		{name: "statement: packed with a certificate", before: withCertificate(func(*x509.Certificate) {})},
		{name: "statement: packed, a certificate that has ended", before: withCertificate(func(c *x509.Certificate) { c.NotAfter = sampleTime.Add(-time.Hour) })},
		{name: "statement: packed, a certificate of an authority", before: withCertificate(func(c *x509.Certificate) { c.IsCA = true })},
		{name: "statement: packed, a certificate for something else", before: withCertificate(func(c *x509.Certificate) { c.Subject.OrganizationalUnit = []string{"Other"} })},
		{name: "statement: packed, a certificate that isn't one", before: packed(func(p *parts) rawCBOR {
			return pairs([2]any{"alg", -7}, [2]any{"sig", key.sign(t, p.signed())}, [2]any{"x5c", [][]byte{{1, 2, 3}}})
		})},
		{name: "statement: fido-u2f", before: func(p *parts) { p.format, p.statement = "fido-u2f", u2f(p, false) }},
		{name: "statement: fido-u2f, signed for something else", before: func(p *parts) { p.format, p.statement = "fido-u2f", u2f(p, true) }},

		{name: "object: another order", before: object(func(p *parts) []byte { all := plain(p); all[0], all[2] = all[2], all[0]; return pairs(all...) })},
		{name: "object: an unknown field", before: object(func(p *parts) []byte { return pairs(append(plain(p), [2]any{"extra", 1})...) })},
		{name: "object: no fmt", before: object(func(p *parts) []byte { return pairs(plain(p)[1:]...) })},
		{name: "object: no attStmt", before: object(func(p *parts) []byte { all := plain(p); return pairs(all[0], all[2]) })},
		{name: "object: no authData", before: object(func(p *parts) []byte { return pairs(plain(p)[:2]...) })},
		{name: "object: fmt twice", before: object(func(p *parts) []byte { return pairs(append(plain(p), [2]any{"fmt", "none"})...) })},
		{name: "object: names in capitals", before: object(func(p *parts) []byte { all := plain(p); all[0][0] = "FMT"; return pairs(all...) })},
		{name: "object: a tag around it", before: object(func(p *parts) []byte { return append([]byte{0xd9, 0xd9, 0xf7}, pairs(plain(p)...)...) })},
		{name: "object: a map without a length", before: object(func(p *parts) []byte { data := pairs(plain(p)...); data[0] = 0xbf; return append(data, 0xff) })},
		{name: "object: authData in two parts", before: object(func(p *parts) []byte {
			all := plain(p)
			all[2][1] = rawCBOR(append(append(append([]byte{0x5f}, encode(p.auth[:9])...), encode(p.auth[9:])...), 0xff))
			return pairs(all...)
		})},
		{name: "object: authData as text", before: object(func(p *parts) []byte { all := plain(p); all[2][1] = "text"; return pairs(all...) })},
		{name: "object: 5 levels deep in an unknown field", before: object(func(p *parts) []byte {
			return pairs(append(plain(p), [2]any{"x", rawCBOR{0x81, 0x81, 0x81, 0x81, 1}})...)
		})},
		{name: "object: 6 levels deep in an unknown field", before: object(func(p *parts) []byte {
			return pairs(append(plain(p), [2]any{"x", rawCBOR{0x81, 0x81, 0x81, 0x81, 0x81, 1}})...)
		})},
		{name: "object: text that isn't UTF-8 in an unknown field", before: object(func(p *parts) []byte { return pairs(append(plain(p), [2]any{"x", rawCBOR{0x61, 0xff}})...) })},
		{name: "object: a length larger than what follows", before: object(func(p *parts) []byte {
			return pairs(append(plain(p), [2]any{"x", rawCBOR{0x5b, 0x7f, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff}})...)
		})},
		{name: "object: a byte left over", before: object(func(p *parts) []byte { return append(pairs(plain(p)...), 0) })},
		{name: "object: cut short", before: object(func(p *parts) []byte { data := pairs(plain(p)...); return data[:len(data)-1] })},
		{name: "object: empty", before: object(func(*parts) []byte { return []byte{} })},

		{name: "attestationObject missing", fields: func(_, i map[string]any) { delete(i, "attestationObject") }},
		{name: "clientDataJSON missing", fields: func(_, i map[string]any) { delete(i, "clientDataJSON") }},
		{name: "transports missing", fields: func(_, i map[string]any) { delete(i, "transports") }},
		{name: "transports unknown", fields: func(_, i map[string]any) { i["transports"] = []string{"usb", "other", "usb"} }},
		{name: "transports not a list", fields: func(_, i map[string]any) { i["transports"] = "usb" }},
		{name: "publicKey another", fields: func(_, i map[string]any) { i["publicKey"], i["publicKeyAlgorithm"] = "AAAA", -8 }},
		{name: "authenticatorData another", fields: func(_, i map[string]any) { i["authenticatorData"] = "AAAA" }},
	}
	cases = append(cases, clientCases("webauthn.create")...)
	return append(cases, bodyCases()...)
}

// TestCheckPasskeys gives every recorded finish request to Go again, those of
// the browser included, and wants the recorded answers.
func TestCheckPasskeys(t *testing.T) {
	folder := filepath.Join(os.Getenv("ORACLE_OUT"), "passkeys")
	rows := readSampleTable(t, filepath.Join(folder, "cases.tsv"))
	for _, row := range rows {
		state, err := os.ReadFile(filepath.Join(folder, "states", row[2]+".json"))
		if err != nil {
			t.Fatal(err)
		}
		now, err := time.Parse(time.RFC3339Nano, row[4])
		if err != nil {
			t.Fatal(err)
		}
		got, _ := answer(t, state, sample{name: row[0], kind: row[1], invitation: row[3], now: now, challenge: row[5], body: row[6]})
		if got != (outcome{row[7], row[8], row[9]}) {
			t.Errorf("%s: %+v", row[0], got)
		}
	}
	t.Logf("%d cases give the same answers", len(rows))
	stored := readSampleTable(t, filepath.Join(folder, "stored.tsv"))
	for _, row := range stored {
		if credential, failed := readStored(t, row[1]); failed != row[2] || credential != row[3] {
			t.Errorf("%s: %s, %s", row[0], failed, credential)
		}
	}
	t.Logf("%d stored files are read the same", len(stored))

	var state, invitation, challenge string
	finishes := 0
	all := readSampleTable(t, filepath.Join(folder, "browser.tsv"))
	for index, row := range all {
		head, body, _ := strings.Cut(row[2], "\n\n")
		switch {
		case row[1] == "access.json":
			state = row[2]
		case strings.HasPrefix(head, "POST /api/auth/trust/begin"):
			var sent struct{ Token string }
			_ = json.Unmarshal([]byte(body), &sent)
			invitation = sent.Token
		case strings.Contains(body, `"challenge"`):
			var got struct{ PublicKey struct{ Challenge string } }
			if err := json.Unmarshal([]byte(body), &got); err != nil {
				t.Fatal(err)
			}
			challenge = got.PublicKey.Challenge
		case strings.HasPrefix(head, "POST ") && strings.Contains(head, "/finish"):
			var after State
			for _, later := range all[index:] {
				if later[1] == "access.json" {
					if err := json.Unmarshal([]byte(later[2]), &after); err != nil {
						t.Fatal(err)
					}
					break
				}
			}
			var sent struct{ RawID protocol.URLEncodedBase64 }
			_ = json.Unmarshal([]byte(body), &sent)
			for _, record := range after.Credentials {
				if !bytes.Equal(record.Credential.ID, sent.RawID) {
					continue
				}
				before, kind := state, "sign-in"
				if strings.Contains(head, "/trust/") {
					kind = "trust"
					before = withInvitation(t, state, invitation, record.CreatedAt)
				}
				got, _ := answer(t, []byte(before), sample{name: "browser line " + strconv.Itoa(index+2), kind: kind, invitation: invitation, now: record.LastUsedAt, challenge: challenge, body: body})
				want, _ := json.Marshal(record.Credential)
				if got.answer != "accepted" || got.credential != string(want) {
					t.Errorf("browser line %d: %+v, want %s", index+2, got, want)
				}
				finishes++
			}
		}
	}
	t.Logf("%d of the browser's responses store the same credential", finishes)
	if finishes != 13 {
		t.Error("the browser gave 13 when this was written")
	}
}

// withInvitation adds the invitation that the page asked for just before.
func withInvitation(t *testing.T, data, token string, now time.Time) string {
	t.Helper()
	var state State
	if err := json.Unmarshal([]byte(data), &state); err != nil {
		t.Fatal(err)
	}
	for _, record := range state.Invitations {
		if record.Digest == digestToken(token) {
			return data
		}
	}
	issued := now.Add(-time.Minute)
	state.Invitations = append(state.Invitations, InvitationRecord{Digest: digestToken(token), IssuedAt: issued, ExpiresAt: issued.Add(InvitationLifetime)})
	changed, err := json.Marshal(state)
	if err != nil {
		t.Fatal(err)
	}
	return string(changed)
}

func readSampleTable(t *testing.T, path string) [][]string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var rows [][]string
	for _, line := range strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")[1:] {
		fields := strings.Split(line, "\t")
		for index, field := range fields {
			var out strings.Builder
			for at := 0; at < len(field); at++ {
				if field[at] != '\\' {
					out.WriteByte(field[at])
				} else if field[at+1] == '\\' {
					out.WriteByte('\\')
					at++
				} else {
					value, err := strconv.ParseUint(field[at+2:at+4], 16, 8)
					if err != nil {
						t.Fatal(err)
					}
					out.WriteByte(byte(value))
					at += 3
				}
			}
			fields[index] = out.String()
		}
		rows = append(rows, fields)
	}
	return rows
}
