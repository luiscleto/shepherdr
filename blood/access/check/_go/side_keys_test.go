package main

import (
	"bufio"
	"crypto/rand"
	"encoding/hex"
	"math/big"
	mathrand "math/rand/v2"
	"os"
	"os/exec"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/go-webauthn/webauthn/protocol/webauthncbor"
	"github.com/luiscleto/shepherdr/internal/access"
)

// The points of Ed25519 whose order divides 8, also as they are written with a
// y above the prime.
var smallPoints = []string{
	"0100000000000000000000000000000000000000000000000000000000000000",
	"ecffffffffffffffffffffffffffffffffffffffffffffffffffffffffffff7f",
	"0000000000000000000000000000000000000000000000000000000000000000",
	"26e8958fc2b227b045c3f489f2ef98f0d5dfac05d3c63339b13802886d53fc05",
	"c7176a703d4dd84fba3c0b760d10670f2a2053fa2c39ccc64ec7fd7792ac037a",
	"edffffffffffffffffffffffffffffffffffffffffffffffffffffffffffff7f",
	"eeffffffffffffffffffffffffffffffffffffffffffffffffffffffffffff7f",
}

// oddKey changes a sound key, or makes one that nobody should trust.
func (s *side) oddKey(k *sideKey, primes []*big.Int) map[int]any {
	out := map[int]any{}
	for name, value := range k.public {
		if data, ok := value.([]byte); ok {
			value = slices.Clone(data)
		}
		out[name] = value
	}
	if s.pick(4) == 0 {
		return out
	}
	kind := out[1].(int)
	small := func(limit int) int {
		return pickOf(s, 0, 1, 2, 3, 4, 6, 7, 8, -7, -8, -35, -36, -37, -257, -65535, limit)
	}
	switch s.pick(8) {
	case 0:
		out[3] = small(-259)
	case 1:
		out[1] = small(5)
	case 2:
		out[-1] = small(9)
	case 3:
		delete(out, pickOf(s, 1, 3, -1, -2, -3))
	case 4:
		out[pickOf(s, -4, 2, 4, 5, 100)] = pickOf[any](s, 1, []byte{1}, "x", []int{1, 2})
	default:
		switch kind {
		case 1:
			point, _ := hex.DecodeString(pickOf(s, smallPoints...))
			point[31] |= byte(s.pick(2)) << 7
			if s.pick(3) == 0 {
				for i := range point {
					point[i] = byte(s.pick(256))
				}
			}
			if s.pick(8) == 0 {
				point = s.spoil(point)
			}
			out[-2] = point
		case 2:
			name := pickOf(s, -2, -3)
			value := out[name].([]byte)
			switch s.pick(5) {
			case 0:
				value[s.pick(len(value))] ^= 1 << s.pick(8)
			case 1:
				out[name] = append([]byte{0}, value...)
			case 2:
				out[name] = value[1:]
			case 3:
				out[-2], out[-3] = out[-3], out[-2]
			case 4:
				out[name] = make([]byte, len(value))
			}
		case 3:
			n := new(big.Int).SetBytes(out[-1].([]byte))
			switch s.pick(9) {
			case 0:
				n = primes[s.pick(len(primes))]
			case 1:
				n = new(big.Int).Mul(primes[s.pick(len(primes))], big.NewInt(int64(pickOf(s, 3, 5, 997, 1009, 7919))))
			case 2:
				n = new(big.Int).Mul(primes[s.pick(len(primes))], primes[s.pick(len(primes))])
			case 3:
				data := make([]byte, pickOf(s, 0, 1, 64, 127, 128, 129, 256, 1024, 1025))
				for i := range data {
					data[i] = byte(s.pick(256))
				}
				if len(data) > 0 && s.pick(2) == 0 {
					data[len(data)-1] |= 1
				}
				n = new(big.Int).SetBytes(data)
			case 4:
				n = new(big.Int).Add(n, big.NewInt(int64(s.pick(5)-2)))
			case 5:
				out[-1] = append([]byte{0, 0}, n.Bytes()...)
				return out
			case 6, 7, 8:
				out[-2] = pickOf(s, []byte{3}, []byte{1}, []byte{0}, []byte{}, []byte{2}, []byte{0, 1, 0, 1}, []byte{1, 0, 0, 0, 1}, []byte{0x7f, 0xff, 0xff, 0xff}, []byte{0x80, 0, 0, 1}, []byte{1, 0, 1, 0, 1, 0, 1, 0, 1}, []byte{17})
			}
			out[-1] = n.Bytes()
		}
	}
	return out
}

// TestSideKeys compares the check of public keys and of signatures, for sound
// keys, changed ones, and those that anyone could sign for.
func TestSideKeys(t *testing.T) {
	seconds, _ := strconv.Atoi(os.Getenv("SIDE_SECONDS"))
	seed, _ := strconv.ParseUint(os.Getenv("SIDE_SEED"), 10, 64)
	program := exec.Command(os.Getenv("SIDE_OURS"))
	program.Env, program.Stderr = []string{}, os.Stderr
	in, _ := program.StdinPipe()
	out, _ := program.StdoutPipe()
	if err := program.Start(); err != nil {
		t.Fatal(err)
	}
	defer program.Wait()
	defer in.Close()
	s := &side{t: t, dice: mathrand.New(mathrand.NewPCG(seed, 2)), in: in, out: bufio.NewReaderSize(out, 1<<20), clock: &sideClock{now: time.Unix(1, 0)}, keys: sideKeys(t, rand.Reader)}
	var primes []*big.Int
	for _, bits := range []int{512, 512, 1024, 1024, 1024, 2048} {
		p, err := rand.Prime(rand.Reader, bits)
		if err != nil {
			t.Fatal(err)
		}
		primes = append(primes, p)
	}
	total := map[string]int{}
	for end := time.Now().Add(time.Duration(seconds) * time.Second); time.Now().Before(end); {
		key := s.keys[s.pick(len(s.keys))]
		message := make([]byte, s.pick(200))
		for i := range message {
			message[i] = byte(s.pick(256))
		}
		signature := key.sign(message)
		encoded, err := webauthncbor.Marshal(s.oddKey(key, primes))
		if err != nil {
			t.Fatal(err)
		}
		if s.pick(8) == 0 {
			encoded = s.spoil(encoded)
		}
		if s.pick(3) == 0 {
			signature = pickOf(s, s.spoil(signature), s.keys[s.pick(len(s.keys))].sign(message), append([]byte{1}, make([]byte, 63)...), nil, []byte{0x30, 6, 2, 1, 0, 2, 1, 0})
		}
		if s.pick(12) == 0 {
			message = append(message, 0)
		}
		if len(encoded) > 4096 || len(signature) > 4096 {
			continue
		}
		trouble, fits := access.SideKey(encoded, message, signature)
		theirs := []string{trouble, strconv.FormatBool(fits)}
		if trouble != "unusable" && access.SideNeverOffered(encoded) {
			// Shepherdr never offered ES256K or RSA with SHA-1, and today's program
			// trusts no new passkey for them. The Blood version can't read such a key.
			total["never offered"]++
			theirs = []string{"unusable", "false"}
		}
		ours := s.tell("key", string(encoded), string(message), string(signature))
		if !slices.Equal(theirs, ours) {
			t.Errorf("  Go %q\nours %q\nkey %x\nmessage %x\nsignature %x", theirs, ours, encoded, message, signature)
			if total["wrong"]++; total["wrong"] > 8 {
				t.FailNow()
			}
		}
		total[trouble+" "+theirs[1]]++
	}
	t.Logf("%v", total)
}

// TestSideSlowest times the check of the largest key that can be sent: 8192
// bits and a prime, which takes every round of the test. It is the prime of
// group 18 in RFC 3526, 2^8192 - 2^8128 - 1 + 2^64 * (floor(2^8062 * pi) + 4743158).
func TestSideSlowest(t *testing.T) {
	const guard = 64
	arctan := func(inverse int64) *big.Int {
		term := new(big.Int).Div(new(big.Int).Lsh(big.NewInt(1), 8062+guard), big.NewInt(inverse))
		sum, square := new(big.Int).Set(term), big.NewInt(inverse*inverse)
		for n := int64(1); term.Sign() != 0; n++ {
			term.Div(term, square)
			part := new(big.Int).Div(term, big.NewInt(2*n+1))
			if n%2 == 1 {
				part.Neg(part)
			}
			sum.Add(sum, part)
		}
		return sum
	}
	pi := new(big.Int).Sub(new(big.Int).Mul(big.NewInt(16), arctan(5)), new(big.Int).Mul(big.NewInt(4), arctan(239)))
	power := func(bits uint) *big.Int { return new(big.Int).Lsh(big.NewInt(1), bits) }
	prime := new(big.Int).Sub(power(8192), power(8128))
	prime.Sub(prime, big.NewInt(1))
	middle := new(big.Int).Add(pi.Rsh(pi, guard), big.NewInt(4743158))
	prime.Add(prime, middle.Lsh(middle, 64))
	if !prime.ProbablyPrime(1) {
		t.Fatal("this isn't the prime")
	}
	encoded, err := webauthncbor.Marshal(map[int]any{1: 3, 3: -257, -1: prime.Bytes(), -2: []byte{1, 0, 1}})
	if err != nil {
		t.Fatal(err)
	}
	program := exec.Command(os.Getenv("SIDE_OURS"))
	program.Env, program.Stderr = []string{}, os.Stderr
	in, _ := program.StdinPipe()
	out, _ := program.StdoutPipe()
	if err := program.Start(); err != nil {
		t.Fatal(err)
	}
	defer program.Wait()
	defer in.Close()
	s := &side{t: t, in: in, out: bufio.NewReaderSize(out, 1<<20), clock: &sideClock{now: time.Unix(1, 0)}}
	for range 3 {
		start := time.Now()
		theirs, _ := access.SideKey(encoded, nil, nil)
		between := time.Now()
		ours := s.tell("key", string(encoded), "", "")
		t.Logf("Go %v in %v, ours %v in %v", theirs, between.Sub(start), ours[0], time.Since(between))
		if theirs != "forgeable" || ours[0] != "forgeable" {
			t.Fail()
		}
	}
}
