package access

import (
	"bytes"
	"crypto"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"encoding/hex"
	"errors"
	"fmt"
	"maps"
	"math/big"
	"slices"
	"strings"
	"testing"

	"github.com/go-webauthn/webauthn/protocol"
)

var testKeyResponse = testPasskeyResponse{origin: testPasskeyOrigin, rpID: testPasskeyRPID}

func testDigest(hash crypto.Hash, message []byte) []byte {
	digest := hash.New()
	digest.Write(message)
	return digest.Sum(nil)
}

func newECTestPasskey(t *testing.T, algorithm, number int, curve elliptic.Curve, hash crypto.Hash) *testPasskey {
	t.Helper()
	key, err := ecdsa.GenerateKey(curve, rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	point, err := key.PublicKey.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	half := len(point) / 2
	public := map[int]any{1: 2, 3: algorithm, -1: number, -2: point[1 : 1+half], -3: point[1+half:]}
	return newTestPasskeyWith(t, public, func(message []byte) []byte {
		signature, err := ecdsa.SignASN1(rand.Reader, key, testDigest(hash, message))
		if err != nil {
			t.Fatal(err)
		}
		return signature
	})
}

func newRSATestPasskey(t *testing.T, algorithm int, key *rsa.PrivateKey, hash crypto.Hash) *testPasskey {
	t.Helper()
	public := map[int]any{1: 3, 3: algorithm, -1: key.N.Bytes(), -2: big.NewInt(int64(key.E)).Bytes()}
	return newTestPasskeyWith(t, public, func(message []byte) []byte {
		var signature []byte
		var err error
		if algorithm <= -257 {
			signature, err = rsa.SignPKCS1v15(rand.Reader, key, hash, testDigest(hash, message))
		} else {
			signature, err = rsa.SignPSS(rand.Reader, key, hash, testDigest(hash, message), nil)
		}
		if err != nil {
			t.Fatal(err)
		}
		return signature
	})
}

func newEdTestPasskey(t *testing.T) *testPasskey {
	t.Helper()
	public, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return newTestPasskeyWith(t, edTestKey(public), func(message []byte) []byte { return ed25519.Sign(private, message) })
}

func edTestKey(point []byte) map[int]any { return map[int]any{1: 1, 3: -8, -1: 6, -2: point} }

// rsaTestKey makes a private key with this public exponent, which crypto/rsa
// no longer lets a caller choose.
func rsaTestKey(t *testing.T, bits, exponent int) *rsa.PrivateKey {
	t.Helper()
	one, e := big.NewInt(1), big.NewInt(int64(exponent))
	for {
		p, err := rand.Prime(rand.Reader, bits/2)
		if err != nil {
			t.Fatal(err)
		}
		q, err := rand.Prime(rand.Reader, bits-bits/2)
		if err != nil {
			t.Fatal(err)
		}
		n := new(big.Int).Mul(p, q)
		d := new(big.Int).ModInverse(e, new(big.Int).Mul(new(big.Int).Sub(p, one), new(big.Int).Sub(q, one)))
		if d == nil || p.Cmp(q) == 0 || n.BitLen() != bits {
			continue
		}
		key := &rsa.PrivateKey{PublicKey: rsa.PublicKey{N: n, E: exponent}, D: d, Primes: []*big.Int{p, q}}
		key.Precompute()
		if err := key.Validate(); err != nil {
			t.Fatal(err)
		}
		return key
	}
}

// forgedRSATestPasskey signs for a modulus that is a prime, or with tiny one
// times the prime tiny. Anyone can find its factors, so it takes what it needs
// from the public key alone.
func forgedRSATestPasskey(t *testing.T, tiny int64) *testPasskey {
	t.Helper()
	var n, d *big.Int
	for d == nil { // About one prime in 65537 leaves the exponent no inverse.
		prime, err := rand.Prime(rand.Reader, 2048)
		if err != nil {
			t.Fatal(err)
		}
		n = new(big.Int).Mul(prime, big.NewInt(tiny))
		order := new(big.Int).Sub(prime, big.NewInt(1))
		d = new(big.Int).ModInverse(big.NewInt(65537), order.Mul(order, big.NewInt(max(tiny-1, 1))))
	}
	public := map[int]any{1: 3, 3: -257, -1: n.Bytes(), -2: []byte{1, 0, 1}}
	return newTestPasskeyWith(t, public, func(message []byte) []byte {
		size := (n.BitLen() + 7) / 8
		sha256Name, _ := hex.DecodeString("3031300d060960864801650304020105000420")
		end := append(sha256Name, testDigest(crypto.SHA256, message)...)
		block := slices.Concat([]byte{0, 1}, bytes.Repeat([]byte{0xff}, size-3-len(end)), []byte{0}, end)
		return new(big.Int).Exp(new(big.Int).SetBytes(block), d, n).FillBytes(make([]byte, size))
	})
}

// smallOrderTestKeys are all the ways to write the eight points of Ed25519
// whose order divides 8.
func smallOrderTestKeys(t *testing.T) map[string][]byte {
	t.Helper()
	keys := map[string][]byte{}
	for name, text := range map[string]string{
		"all zeros, order 4":        "0000000000000000000000000000000000000000000000000000000000000000",
		"neutral point":             "0100000000000000000000000000000000000000000000000000000000000000",
		"order 2":                   "ecffffffffffffffffffffffffffffffffffffffffffffffffffffffffffff7f",
		"order 8":                   "26e8958fc2b227b045c3f489f2ef98f0d5dfac05d3c63339b13802886d53fc05",
		"order 8, the opposite":     "c7176a703d4dd84fba3c0b760d10670f2a2053fa2c39ccc64ec7fd7792ac037a",
		"the prime, which is 0":     "edffffffffffffffffffffffffffffffffffffffffffffffffffffffffffff7f",
		"neutral, written above it": "eeffffffffffffffffffffffffffffffffffffffffffffffffffffffffffff7f",
	} {
		point, err := hex.DecodeString(text)
		if err != nil {
			t.Fatal(err)
		}
		signed := bytes.Clone(point)
		signed[31] |= 0x80
		keys[name], keys[name+", with a sign"] = point, signed
	}
	return keys
}

// forgedEdSignature is the neutral point and 0, made without a private key. It
// fits wherever the hash is a multiple of the key's order.
func forgedEdSignature() []byte {
	signature := make([]byte, ed25519.SignatureSize)
	signature[0] = 1
	return signature
}

func TestEverySoundPasskeyIsTrustedAndSignsIn(t *testing.T) {
	passkeys := map[string]func(*testing.T) *testPasskey{
		"ES256": func(t *testing.T) *testPasskey { return newECTestPasskey(t, -7, 1, elliptic.P256(), crypto.SHA256) },
		"ES384": func(t *testing.T) *testPasskey { return newECTestPasskey(t, -35, 2, elliptic.P384(), crypto.SHA384) },
		"ES512": func(t *testing.T) *testPasskey { return newECTestPasskey(t, -36, 3, elliptic.P521(), crypto.SHA512) },
		"EdDSA": newEdTestPasskey,
	}
	rsaKeys := map[string]*rsa.PrivateKey{
		"1024 bits":             rsaTestKey(t, 1024, 65537),
		"1024 bits, exponent 3": rsaTestKey(t, 1024, 3),
		"2048 bits":             rsaTestKey(t, 2048, 65537),
		"2048 bits, exponent 3": rsaTestKey(t, 2048, 3),
	}
	algorithms := map[int]bool{-7: true, -35: true, -36: true, -8: true}
	for name, rsaKind := range map[string]struct {
		algorithm int
		hash      crypto.Hash
	}{
		"RS256": {-257, crypto.SHA256}, "RS384": {-258, crypto.SHA384}, "RS512": {-259, crypto.SHA512},
		"PS256": {-37, crypto.SHA256}, "PS384": {-38, crypto.SHA384}, "PS512": {-39, crypto.SHA512},
	} {
		algorithms[rsaKind.algorithm] = true
		for size, key := range rsaKeys {
			passkeys[name+", "+size] = func(t *testing.T) *testPasskey {
				return newRSATestPasskey(t, rsaKind.algorithm, key, rsaKind.hash)
			}
		}
	}
	manager, token := openPasskeyManager(t)
	begin, err := manager.BeginTrust("", token, "Phone")
	if err != nil {
		t.Fatal(err)
	}
	offered := begin.Options.(*protocol.CredentialCreation).Response.Parameters
	for _, parameter := range offered {
		if !algorithms[int(parameter.Algorithm)] {
			t.Errorf("algorithm %d is offered and not tested", parameter.Algorithm)
		}
	}
	if len(offered) != len(algorithms) {
		t.Errorf("%d algorithms are offered and %d tested", len(offered), len(algorithms))
	}
	for name, create := range passkeys {
		for format, packed := range map[string]bool{"none": false, "packed": true} {
			t.Run(name+" "+format, func(t *testing.T) {
				manager, token := openPasskeyManager(t)
				passkey, response := create(t), testKeyResponse
				response.packed = packed
				if err := trustTestPasskey(t, manager, token, passkey, response); err != nil {
					t.Fatalf("trust: %v", err)
				}
				if err := signInTestPasskey(t, manager, passkey, response); err != nil {
					t.Fatalf("sign in: %v", err)
				}
			})
		}
	}
}

func TestGeneratedKeysAreNeverRefused(t *testing.T) {
	for range 2000 {
		point, _, err := ed25519.GenerateKey(rand.Reader)
		if err != nil {
			t.Fatal(err)
		}
		if err := checkPasskeyKey(encodeTestCBOR(t, edTestKey(point))); err != nil {
			t.Fatalf("%x: %v", []byte(point), err)
		}
	}
	for range 20 {
		key := rsaTestKey(t, 1024, 3)
		if err := checkPasskeyKey(encodeTestCBOR(t, newRSATestPasskey(t, -257, key, crypto.SHA256).publicKey)); err != nil {
			t.Fatalf("%x: %v", key.N, err)
		}
	}
}

func forgeableTestPasskeys(t *testing.T) map[string]*testPasskey {
	t.Helper()
	passkeys := map[string]*testPasskey{
		"a prime modulus":                  forgedRSATestPasskey(t, 1),
		"a modulus with a tiny factor":     forgedRSATestPasskey(t, 3),
		"a modulus with the last tiny one": forgedRSATestPasskey(t, 997),
	}
	for name, point := range smallOrderTestKeys(t) {
		passkeys[name] = newTestPasskeyWith(t, edTestKey(point), func(message []byte) []byte {
			if signature := forgedEdSignature(); ed25519.Verify(point, message, signature) {
				return signature
			}
			return nil
		})
	}
	return passkeys
}

// Every key below must fall to a forger who tries a few messages, or refusing
// it would prove nothing.
func TestSmallOrderKeysCanBeForged(t *testing.T) {
	for name, point := range smallOrderTestKeys(t) {
		forged := false
		for counter := byte(0); counter < 255 && !forged; counter++ {
			forged = ed25519.Verify(point, []byte{counter}, forgedEdSignature())
		}
		if !forged {
			t.Errorf("%s: no signature fits", name)
		}
	}
}

func TestForgeablePasskeysAreNotTrusted(t *testing.T) {
	for name, passkey := range forgeableTestPasskeys(t) {
		for format, packed := range map[string]bool{"none": false, "packed": true} {
			t.Run(name+" "+format, func(t *testing.T) {
				manager, token := openPasskeyManager(t)
				response := testKeyResponse
				response.packed = packed
				if err := trustTestPasskey(t, manager, token, passkey, response); !errors.Is(err, ErrInvitationGeneric) {
					t.Fatalf("trust = %v", err)
				}
				if devices := manager.LocalDevices(); len(devices) != 0 {
					t.Fatalf("devices = %+v", devices)
				}
			})
		}
	}
}

func TestPasskeysThatCouldNeverSignInAreNotTrusted(t *testing.T) {
	good := newTestPasskey(t).publicKey
	rsaKey := rsaTestKey(t, 1024, 65537)
	even := new(big.Int).Lsh(rsaKey.N, 1)
	small := rsaTestKey(t, 1016, 65537)
	notAPoint := make([]byte, 32)
	notAPoint[0] = 2
	x, y := good[-2].([]byte), good[-3].([]byte)
	for name, key := range map[string]map[int]any{
		"no kind":                       {3: -7, -1: 1, -2: x, -3: y},
		"no y":                          {1: 2, 3: -7, -1: 1, -2: x},
		"y as a sign only":              {1: 2, 3: -7, -1: 1, -2: x, -3: true},
		"not on the curve":              {1: 2, 3: -7, -1: 1, -2: y, -3: x},
		"another curve's number":        {1: 2, 3: -7, -1: 2, -2: x, -3: y},
		"EdDSA of 31 bytes":             edTestKey(make([]byte, 31)),
		"EdDSA that is not a point":     edTestKey(notAPoint),
		"RSA without a modulus":         {1: 3, 3: -257, -2: []byte{1, 0, 1}},
		"RSA of 1016 bits":              {1: 3, 3: -257, -1: small.N.Bytes(), -2: []byte{1, 0, 1}},
		"RSA with an even modulus":      {1: 3, 3: -257, -1: even.Bytes(), -2: []byte{1, 0, 1}},
		"RSA with exponent 1":           {1: 3, 3: -257, -1: rsaKey.N.Bytes(), -2: []byte{1}},
		"RSA with an even exponent":     {1: 3, 3: -257, -1: rsaKey.N.Bytes(), -2: []byte{1, 0, 0}},
		"RSA with exponent of 32 bits":  {1: 3, 3: -257, -1: rsaKey.N.Bytes(), -2: []byte{255, 255, 255, 255}},
		"RSA of 100,000 bits, to stall": {1: 3, 3: -257, -1: bytes.Repeat([]byte{0xff}, 12_500), -2: []byte{1, 0, 1}},
	} {
		t.Run(name, func(t *testing.T) {
			manager, token := openPasskeyManager(t)
			if err := trustTestPasskey(t, manager, token, newTestPasskeyWith(t, key, nil), testKeyResponse); !errors.Is(err, ErrInvitationGeneric) {
				t.Fatalf("trust = %v", err)
			}
		})
	}
}

// Sign-in verifies with the algorithm a key names, so its type and curve must be
// that algorithm's.
func TestPasskeysWhoseAlgorithmDoesNotFitAreNotTrusted(t *testing.T) {
	rsaKey := rsaTestKey(t, 1024, 65537)
	keys := map[string]map[int]any{
		"P-256":   newECTestPasskey(t, -7, 1, elliptic.P256(), crypto.SHA256).publicKey,
		"P-384":   newECTestPasskey(t, -35, 2, elliptic.P384(), crypto.SHA384).publicKey,
		"P-521":   newECTestPasskey(t, -36, 3, elliptic.P521(), crypto.SHA512).publicKey,
		"Ed25519": newEdTestPasskey(t).publicKey,
		"RSA":     newRSATestPasskey(t, -257, rsaKey, crypto.SHA256).publicKey,
	}
	fits := map[int]string{-7: "P-256", -35: "P-384", -36: "P-521", -8: "Ed25519"}
	manager, token := openPasskeyManager(t)
	begin, err := manager.BeginTrust("", token, "Phone")
	if err != nil {
		t.Fatal(err)
	}
	for _, parameter := range begin.Options.(*protocol.CredentialCreation).Response.Parameters {
		algorithm := int(parameter.Algorithm)
		fit, named := fits[algorithm]
		if !named {
			fit = "RSA"
		}
		for kind, key := range keys {
			t.Run(fmt.Sprintf("%v with a key of %s", parameter.Algorithm, kind), func(t *testing.T) {
				manager, token := openPasskeyManager(t)
				key = maps.Clone(key)
				key[3] = algorithm
				err := trustTestPasskey(t, manager, token, newTestPasskeyWith(t, key, nil), testKeyResponse)
				if kind == fit {
					if err != nil {
						t.Fatalf("a key that fits: trust = %v", err)
					}
				} else if !errors.Is(err, ErrInvitationGeneric) {
					t.Fatalf("trust = %v", err)
				}
			})
		}
	}
}

// A device trusted before the check stays in the list and can be revoked, but
// nobody signs in with its key.
func TestForgeableTrustedDeviceIsListedAndCannotSignIn(t *testing.T) {
	for name, passkey := range forgeableTestPasskeys(t) {
		t.Run(name, func(t *testing.T) {
			manager, token := openPasskeyManager(t)
			sound := newTestPasskey(t)
			begin, err := manager.BeginTrust("", token, "Phone")
			if err != nil {
				t.Fatal(err)
			}
			issue, err := manager.FinishTrust(begin.ClientToken, sound.register(t, begin.Options, testKeyResponse), nil)
			if err != nil {
				t.Fatal(err)
			}
			link, _, err := manager.CreateLocalInvitation()
			if err != nil {
				t.Fatal(err)
			}
			_, invitation, _ := strings.Cut(link, "#trust=")
			if err := trustTestPasskey(t, manager, invitation, newTestPasskey(t), testKeyResponse); err != nil {
				t.Fatal(err)
			}
			passkey.id, passkey.userHandle = sound.id, sound.userHandle
			manager.gate.Lock()
			updated, err := cloneState(manager.state)
			if err == nil {
				updated.Credentials[0].Credential.PublicKey = encodeTestCBOR(t, passkey.publicKey)
				err = manager.commitLocked(updated)
			}
			manager.gate.Unlock()
			if err != nil {
				t.Fatal(err)
			}
			if err := signInTestPasskey(t, manager, passkey, testKeyResponse); !errors.Is(err, ErrUnauthorized) {
				t.Errorf("sign in = %v", err)
			}
			identity, ok := manager.AuthenticateToken(issue.Token)
			if !ok {
				t.Fatal("the device's session ended")
			}
			begin, err = manager.BeginReauthentication("", identity)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := manager.FinishReauthentication(begin.ClientToken, passkey.signIn(t, begin.Options, testKeyResponse), identity); !errors.Is(err, ErrUnauthorized) {
				t.Errorf("reauthentication = %v", err)
			}
			if devices := manager.LocalDevices(); len(devices) != 2 {
				t.Errorf("devices = %+v", devices)
			}
			if _, err := manager.RevokeLocal(issue.TrustID); err != nil {
				t.Errorf("revoke = %v", err)
			}
		})
	}
}
