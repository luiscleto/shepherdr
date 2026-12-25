package access

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/protocol/webauthncbor"
)

const (
	testPasskeyOrigin = "https://shepherdr.private"
	testPasskeyRPID   = "shepherdr.private"
)

// testPasskey signs real registration and sign-in responses, so these tests
// run the library's own verification instead of the ceremony hooks.
type testPasskey struct {
	id        []byte
	publicKey map[int]any
	// sign returns nil for a message it can't sign.
	sign       func(message []byte) []byte
	userHandle []byte
	counter    uint32
}

// testPasskeyResponse is what a browser and passkey report for one ceremony.
type testPasskeyResponse struct {
	origin         string
	rpID           string
	challenge      string
	toggleFlags    protocol.AuthenticatorFlags
	clientOutputs  string
	passkeyOutputs map[string]any
	breakSignature bool
	// packed attests the new passkey with its own key instead of not at all.
	packed bool
	// alterSigned changes the sign-in authenticator data after it is signed.
	alterSigned func(data []byte)
}

func newTestPasskey(t *testing.T) *testPasskey {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	point, err := key.PublicKey.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	return newTestPasskeyWith(t, map[int]any{1: 2, 3: -7, -1: 1, -2: point[1:33], -3: point[33:]}, func(message []byte) []byte {
		digest := sha256.Sum256(message)
		signature, err := ecdsa.SignASN1(rand.Reader, key, digest[:])
		if err != nil {
			t.Fatal(err)
		}
		return signature
	})
}

func newTestPasskeyWith(t *testing.T, publicKey map[int]any, sign func(message []byte) []byte) *testPasskey {
	t.Helper()
	id := make([]byte, 32)
	if _, err := rand.Read(id); err != nil {
		t.Fatal(err)
	}
	return &testPasskey{id: id, publicKey: publicKey, sign: sign}
}

func (p *testPasskey) authenticatorData(t *testing.T, response testPasskeyResponse, attested []byte) []byte {
	t.Helper()
	rpIDHash := sha256.Sum256([]byte(response.rpID))
	flags := byte(protocol.FlagUserPresent | protocol.FlagUserVerified)
	if attested != nil {
		flags |= byte(protocol.FlagAttestedCredentialData)
	}
	if response.passkeyOutputs != nil {
		flags |= byte(protocol.FlagHasExtensions)
	}
	p.counter++
	data := append(rpIDHash[:], flags^byte(response.toggleFlags))
	data = binary.BigEndian.AppendUint32(data, p.counter)
	data = append(data, attested...)
	if response.passkeyOutputs != nil {
		data = append(data, encodeTestCBOR(t, response.passkeyOutputs)...)
	}
	return data
}

// signedData is authenticator data with its signature. A forger who can't sign
// for one counter tries the next.
func (p *testPasskey) signedData(t *testing.T, response testPasskeyResponse, attested, clientDataHash []byte) (data, signature []byte) {
	t.Helper()
	for range 1000 {
		data = p.authenticatorData(t, response, attested)
		message := slices.Concat(data, clientDataHash)
		if response.breakSignature {
			message[0] ^= 1
		}
		if signature = p.sign(message); signature != nil {
			return data, signature
		}
	}
	t.Fatal("no signature fits any of 1000 counters")
	return nil, nil
}

func (p *testPasskey) register(t *testing.T, options any, response testPasskeyResponse) *http.Request {
	t.Helper()
	creation := options.(*protocol.CredentialCreation)
	p.userHandle = creation.Response.User.ID.(protocol.URLEncodedBase64)
	attested := make([]byte, 16, 128)
	attested = binary.BigEndian.AppendUint16(attested, uint16(len(p.id)))
	attested = append(attested, p.id...)
	attested = append(attested, encodeTestCBOR(t, p.publicKey)...)
	return p.request(t, "webauthn.create", creation.Response.Challenge, response, func(clientDataHash []byte) map[string]any {
		var data []byte
		format, statement := "none", map[string]any{}
		if response.packed {
			var signature []byte
			data, signature = p.signedData(t, response, attested, clientDataHash)
			format, statement = "packed", map[string]any{"alg": p.publicKey[3], "sig": signature}
		} else {
			data = p.authenticatorData(t, response, attested)
		}
		return map[string]any{"attestationObject": base64.RawURLEncoding.EncodeToString(encodeTestCBOR(t, map[string]any{
			"fmt": format, "attStmt": statement, "authData": data,
		}))}
	})
}

func (p *testPasskey) signIn(t *testing.T, options any, response testPasskeyResponse) *http.Request {
	t.Helper()
	assertion := options.(*protocol.CredentialAssertion)
	return p.request(t, "webauthn.get", assertion.Response.Challenge, response, func(clientDataHash []byte) map[string]any {
		data, signature := p.signedData(t, response, nil, clientDataHash)
		if response.alterSigned != nil {
			response.alterSigned(data)
		}
		return map[string]any{
			"authenticatorData": base64.RawURLEncoding.EncodeToString(data),
			"signature":         base64.RawURLEncoding.EncodeToString(signature),
			"userHandle":        base64.RawURLEncoding.EncodeToString(p.userHandle),
		}
	})
}

func (p *testPasskey) request(t *testing.T, kind string, challenge protocol.URLEncodedBase64, response testPasskeyResponse, answer func(clientDataHash []byte) map[string]any) *http.Request {
	t.Helper()
	if response.challenge == "" {
		response.challenge = challenge.String()
	}
	clientData, err := json.Marshal(map[string]any{
		"type": kind, "challenge": response.challenge, "origin": response.origin, "crossOrigin": false,
	})
	if err != nil {
		t.Fatal(err)
	}
	clientDataHash := sha256.Sum256(clientData)
	fields := answer(clientDataHash[:])
	fields["clientDataJSON"] = base64.RawURLEncoding.EncodeToString(clientData)
	if response.clientOutputs == "" {
		response.clientOutputs = "{}"
	}
	id := base64.RawURLEncoding.EncodeToString(p.id)
	body, err := json.Marshal(map[string]any{
		"id": id, "rawId": id, "type": "public-key", "response": fields,
		"clientExtensionResults": json.RawMessage(response.clientOutputs),
	})
	if err != nil {
		t.Fatal(err)
	}
	return httptest.NewRequest(http.MethodPost, testPasskeyOrigin+"/api/auth/finish", bytes.NewReader(body))
}

func encodeTestCBOR(t *testing.T, value any) []byte {
	t.Helper()
	data, err := webauthncbor.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func openPasskeyManager(t *testing.T) (manager *Manager, token string) {
	t.Helper()
	clock := &testClock{now: time.Date(2026, 8, 22, 10, 0, 0, 0, time.UTC)}
	path := filepath.Join(t.TempDir(), "state", "access.json")
	result, err := OpenProtected(OpenOptions{Path: path, PublicOrigin: testPasskeyOrigin, Now: clock.Now()})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(result.Store.Close)
	manager, err = NewManager(result.Store, clock)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(manager.Close)
	return manager, result.BootstrapToken
}

func registerTestPasskey(t *testing.T, manager *Manager, token string, response testPasskeyResponse) (*testPasskey, error) {
	t.Helper()
	passkey := newTestPasskey(t)
	return passkey, trustTestPasskey(t, manager, token, passkey, response)
}

func trustTestPasskey(t *testing.T, manager *Manager, token string, passkey *testPasskey, response testPasskeyResponse) error {
	t.Helper()
	begin, err := manager.BeginTrust("", token, "Phone")
	if err != nil {
		t.Fatal(err)
	}
	_, err = manager.FinishTrust(begin.ClientToken, passkey.register(t, begin.Options, response), nil)
	return err
}

func signInTestPasskey(t *testing.T, manager *Manager, passkey *testPasskey, response testPasskeyResponse) error {
	t.Helper()
	begin, err := manager.BeginSignIn("")
	if err != nil {
		t.Fatal(err)
	}
	_, err = manager.FinishSignIn(begin.ClientToken, passkey.signIn(t, begin.Options, response), nil)
	return err
}

// The browser page sends extension outputs through JSON.stringify, which turns
// binary values into {}.
var unrequestedClientOutputs = map[string]string{
	"known outputs":           `{"credProps":{"rk":true},"prf":{"enabled":true},"largeBlob":{"supported":true}}`,
	"binary prf result":       `{"prf":{"results":{"first":{}}}}`,
	"binary large blob":       `{"largeBlob":{"blob":{}}}`,
	"binary hmac secret":      `{"hmacGetSecret":{"output1":{}}}`,
	"unexpected type":         `{"appid":"yes","credProps":true}`,
	"outputs nobody defined":  `{"credBlob":true,"vendorExtension":{"value":[1,2,3]}}`,
	"outputs that are a null": `{"prf":null}`,
}

func TestPasskeySendingUnrequestedExtensionOutputsIsAccepted(t *testing.T) {
	for name, outputs := range unrequestedClientOutputs {
		t.Run(name, func(t *testing.T) {
			manager, token := openPasskeyManager(t)
			response := testPasskeyResponse{
				origin: testPasskeyOrigin, rpID: testPasskeyRPID, clientOutputs: outputs,
				passkeyOutputs: map[string]any{"credProtect": 2, "hmac-secret": true},
			}
			passkey, err := registerTestPasskey(t, manager, token, response)
			if err != nil {
				t.Fatalf("register: %v", err)
			}
			response.passkeyOutputs = map[string]any{"credBlob": []byte("blob")}
			if err := signInTestPasskey(t, manager, passkey, response); err != nil {
				t.Fatalf("sign in: %v", err)
			}
		})
	}
}

func TestPasskeyVerificationStaysExact(t *testing.T) {
	valid := testPasskeyResponse{
		origin: testPasskeyOrigin, rpID: testPasskeyRPID, clientOutputs: `{"prf":{"enabled":true}}`,
		toggleFlags: protocol.FlagBackupEligible,
	}
	wrong := map[string]func(*testPasskeyResponse){
		"another origin":          func(r *testPasskeyResponse) { r.origin = "https://evil.private" },
		"another port":            func(r *testPasskeyResponse) { r.origin = testPasskeyOrigin + ":8443" },
		"plain HTTP":              func(r *testPasskeyResponse) { r.origin = "http://shepherdr.private" },
		"another RP ID":           func(r *testPasskeyResponse) { r.rpID = "evil.private" },
		"parent RP ID":            func(r *testPasskeyResponse) { r.rpID = "private" },
		"another challenge":       func(r *testPasskeyResponse) { r.challenge = base64.RawURLEncoding.EncodeToString(make([]byte, 32)) },
		"no user verification":    func(r *testPasskeyResponse) { r.toggleFlags ^= protocol.FlagUserVerified },
		"app ID nobody requested": func(r *testPasskeyResponse) { r.clientOutputs, r.rpID = `{"appid":true}`, "evil.private" },
	}
	for name, change := range wrong {
		t.Run("register "+name, func(t *testing.T) {
			manager, token := openPasskeyManager(t)
			response := valid
			change(&response)
			if _, err := registerTestPasskey(t, manager, token, response); !errors.Is(err, ErrInvitationGeneric) {
				t.Fatalf("register result = %v", err)
			}
		})
	}
	manager, token := openPasskeyManager(t)
	passkey, err := registerTestPasskey(t, manager, token, valid)
	if err != nil {
		t.Fatal(err)
	}
	wrong["a wrong signature"] = func(r *testPasskeyResponse) { r.breakSignature = true }
	// The passkey signs one thing and the request says another. Except for
	// backup eligibility, which may never change, the altered data would be
	// accepted if it were signed, so only the signature check refuses it.
	alterFlag := func(flag protocol.AuthenticatorFlags) func([]byte) {
		return func(data []byte) { data[32] ^= byte(flag) }
	}
	wrong["RP ID hash altered after signing"] = func(r *testPasskeyResponse) {
		r.rpID = "evil.private"
		r.alterSigned = func(data []byte) {
			hash := sha256.Sum256([]byte(testPasskeyRPID))
			copy(data, hash[:])
		}
	}
	wrong["user presence altered after signing"] = func(r *testPasskeyResponse) {
		r.toggleFlags ^= protocol.FlagUserPresent
		r.alterSigned = alterFlag(protocol.FlagUserPresent)
	}
	wrong["user verification altered after signing"] = func(r *testPasskeyResponse) {
		r.toggleFlags ^= protocol.FlagUserVerified
		r.alterSigned = alterFlag(protocol.FlagUserVerified)
	}
	wrong["backup eligibility altered after signing"] = func(r *testPasskeyResponse) {
		r.alterSigned = alterFlag(protocol.FlagBackupEligible)
	}
	wrong["backup state altered after signing"] = func(r *testPasskeyResponse) {
		r.alterSigned = alterFlag(protocol.FlagBackupState)
	}
	wrong["counter altered after signing"] = func(r *testPasskeyResponse) {
		r.alterSigned = func(data []byte) { data[33] ^= 1 }
	}
	wrong["extension data altered after signing"] = func(r *testPasskeyResponse) {
		r.passkeyOutputs = map[string]any{"credBlob": []byte("blob")}
		r.alterSigned = func(data []byte) { data[len(data)-1] ^= 1 }
	}
	for name, change := range wrong {
		t.Run("sign in "+name, func(t *testing.T) {
			response := valid
			change(&response)
			if err := signInTestPasskey(t, manager, passkey, response); !errors.Is(err, ErrUnauthorized) {
				t.Fatalf("sign-in result = %v", err)
			}
		})
	}
	if err := signInTestPasskey(t, manager, passkey, valid); err != nil {
		t.Fatalf("valid sign in after refusals: %v", err)
	}
}
