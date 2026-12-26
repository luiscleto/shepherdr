package access

import (
	"bytes"
	"crypto"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	_ "crypto/sha1"
	"crypto/sha512"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math/big"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/luiscleto/shepherdr/internal/oracle"
)

// This file makes keys and signatures that no honest device makes. Where a key
// is one that anyone could sign for, the signature is made without a private key.

func sum(h crypto.Hash, data []byte) []byte {
	hash := h.New()
	hash.Write(data)
	return hash.Sum(nil)
}

func number(text string) *big.Int {
	value, ok := new(big.Int).SetString(text, 0)
	if !ok {
		panic(text)
	}
	return value
}

var hashNames = map[crypto.Hash]string{crypto.SHA1: "SHA-1", crypto.SHA256: "SHA-256", crypto.SHA384: "SHA-384", crypto.SHA512: "SHA-512"}

// --- ECDSA ---

// integer is a DER integer of exactly these bytes.
func integer(content []byte) []byte {
	return append([]byte{2, byte(len(content))}, content...)
}

// integerOnly is the content of the shortest DER integer of value.
func integerOnly(value *big.Int) []byte {
	if value.Sign() >= 0 {
		data := value.Bytes()
		if len(data) == 0 || data[0] >= 0x80 {
			data = append([]byte{0}, data...)
		}
		return data
	}
	size := value.BitLen()/8 + 1
	data := new(big.Int).Add(value, new(big.Int).Lsh(big.NewInt(1), uint(8*size))).FillBytes(make([]byte, size))
	for len(data) > 1 && data[0] == 0xff && data[1] >= 0x80 {
		data = data[1:]
	}
	return data
}

func lengthSize(der []byte) int {
	if der[1] >= 0x80 {
		return 2 + int(der[1]&0x7f)
	}
	return 2
}

// sequence puts parts into a DER sequence with the shortest length.
func sequence(parts ...[]byte) []byte {
	body := bytes.Join(parts, nil)
	if len(body) < 0x80 {
		return append([]byte{0x30, byte(len(body))}, body...)
	}
	return append([]byte{0x30, 0x81, byte(len(body))}, body...)
}

// signatureCases spoil an ECDSA signature by key. Those that need the key sign
// again until a signature fits.
func signatureCases(t *testing.T, prefix string, key *sampleKey) []change {
	curve := key.key.Public().(*ecdsa.PublicKey).Curve.Params()
	n, size := curve.N, (curve.BitSize+7)/8
	from := func(edit func(r, s *big.Int) []byte) func(*parts) {
		return func(p *parts) {
			got := splitSignature(t, p.signature)
			p.signature = edit(got.R, got.S)
		}
	}
	numbers := func(edit func(r, s *big.Int) (*big.Int, *big.Int)) func(*parts) {
		return from(func(r, s *big.Int) []byte { return joinSignature(edit(r, s)) })
	}
	until := func(fits func(r, s *big.Int) bool, edit func(r, s *big.Int) []byte) func(*parts) {
		return func(p *parts) {
			for range 20000 {
				if got := splitSignature(t, key.sign(t, p.signed())); fits(got.R, got.S) {
					p.signature = edit(got.R, got.S)
					return
				}
			}
			t.Fatal(prefix, "no signature fits")
		}
	}
	zero, der := new(big.Int), func(r, s *big.Int) []byte { return sequence(integer(integerOnly(r)), integer(integerOnly(s))) }
	cases := []change{
		{name: "s plus 1, still good DER", after: numbers(func(r, s *big.Int) (*big.Int, *big.Int) { return r, new(big.Int).Add(s, big.NewInt(1)) })},
		{name: "r and s swapped", after: numbers(func(r, s *big.Int) (*big.Int, *big.Int) { return s, r })},
		{name: "r is 0", after: numbers(func(r, s *big.Int) (*big.Int, *big.Int) { return zero, s })},
		{name: "s is 0", after: numbers(func(r, s *big.Int) (*big.Int, *big.Int) { return r, zero })},
		{name: "both are 0", after: numbers(func(r, s *big.Int) (*big.Int, *big.Int) { return zero, zero })},
		{name: "r is the order", after: numbers(func(r, s *big.Int) (*big.Int, *big.Int) { return n, s })},
		{name: "s is the order", after: numbers(func(r, s *big.Int) (*big.Int, *big.Int) { return r, n })},
		{name: "both are the order", after: numbers(func(r, s *big.Int) (*big.Int, *big.Int) { return n, n })},
		{name: "r is 0 and s is 1", after: numbers(func(r, s *big.Int) (*big.Int, *big.Int) { return zero, big.NewInt(1) })},
		{name: "both are 1", after: numbers(func(r, s *big.Int) (*big.Int, *big.Int) { return big.NewInt(1), big.NewInt(1) })},
		{name: "s plus the order", after: numbers(func(r, s *big.Int) (*big.Int, *big.Int) { return r, new(big.Int).Add(s, n) })},
		{name: "r is negative", after: numbers(func(r, s *big.Int) (*big.Int, *big.Int) { return new(big.Int).Neg(r), s })},
		{name: "s is negative", after: numbers(func(r, s *big.Int) (*big.Int, *big.Int) { return r, new(big.Int).Neg(s) })},
		{name: "r minus the order", after: numbers(func(r, s *big.Int) (*big.Int, *big.Int) { return new(big.Int).Sub(r, n), s })},
		{name: "s minus the order", after: numbers(func(r, s *big.Int) (*big.Int, *big.Int) { return r, new(big.Int).Sub(s, n) })},
		{name: "r with a zero too many", after: from(func(r, s *big.Int) []byte {
			return sequence(integer(append([]byte{0}, integerOnly(r)...)), integer(integerOnly(s)))
		})},
		{name: "s with a zero too many", after: from(func(r, s *big.Int) []byte {
			return sequence(integer(integerOnly(r)), integer(append([]byte{0}, integerOnly(s)...)))
		})},
		{name: "r without the zero it needs", after: until(func(r, s *big.Int) bool { return r.BitLen()%8 == 0 }, func(r, s *big.Int) []byte { return sequence(integer(r.Bytes()), integer(integerOnly(s))) })},
		{name: "s without the zero it needs", after: until(func(r, s *big.Int) bool { return s.BitLen()%8 == 0 }, func(r, s *big.Int) []byte { return sequence(integer(integerOnly(r)), integer(s.Bytes())) })},
		{name: "r of no bytes", after: from(func(r, s *big.Int) []byte { return sequence(integer(nil), integer(integerOnly(s))) })},
		{name: "s of no bytes", after: from(func(r, s *big.Int) []byte { return sequence(integer(integerOnly(r)), integer(nil)) })},
		{name: "the length of r written longer", after: from(func(r, s *big.Int) []byte {
			data := integerOnly(r)
			return sequence(append([]byte{2, 0x81, byte(len(data))}, data...), integer(integerOnly(s)))
		})},
		{name: "the length of s written longer", after: from(func(r, s *big.Int) []byte {
			data := integerOnly(s)
			return sequence(integer(integerOnly(r)), append([]byte{2, 0x81, byte(len(data))}, data...))
		})},
		{name: "a long length", after: from(func(r, s *big.Int) []byte {
			data := der(r, s)
			body := data[lengthSize(data):]
			if len(body) < 0x80 {
				return append([]byte{0x30, 0x81, byte(len(body))}, body...)
			}
			return append([]byte{0x30, 0x82, 0, byte(len(body))}, body...)
		})},
		{name: "a length without an end", after: from(func(r, s *big.Int) []byte {
			data := der(r, s)
			return append(append([]byte{0x30, 0x80}, data[lengthSize(data):]...), 0, 0)
		})},
		{name: "a byte left over inside", after: from(func(r, s *big.Int) []byte {
			return sequence(integer(integerOnly(r)), integer(integerOnly(s)), []byte{0})
		})},
		{name: "a third number", after: from(func(r, s *big.Int) []byte {
			return sequence(integer(integerOnly(r)), integer(integerOnly(s)), integer([]byte{1}))
		})},
		{name: "one number only", after: from(func(r, s *big.Int) []byte { return sequence(integer(integerOnly(r))) })},
		{name: "empty", after: func(p *parts) { p.signature = nil }},
		{name: fmt.Sprintf("r and s as %d plain bytes", 2*size), after: from(func(r, s *big.Int) []byte {
			return append(r.FillBytes(make([]byte, size)), s.FillBytes(make([]byte, size))...)
		})},
		{name: "r is a byte shorter than usual", after: until(func(r, s *big.Int) bool { return len(integerOnly(r)) < size }, der)},
	}
	for _, other := range []crypto.Hash{crypto.SHA1, crypto.SHA256, crypto.SHA384, crypto.SHA512} {
		if other != key.hash {
			cases = append(cases, change{name: "signed with " + hashNames[other], after: func(p *parts) {
				p.signature = (&sampleKey{algorithm: key.algorithm, key: key.key, hash: other}).sign(t, p.signed())
			}})
		}
	}
	for index := range cases {
		cases[index].name, cases[index].key = prefix+cases[index].name, key
	}
	return cases
}

// abovePrime is the point of the curve with the smallest x, and that x written
// with the field's prime added. A check that takes the rest first accepts it.
func abovePrime(curve *elliptic.CurveParams) (x, y *big.Int) {
	for x := int64(0); ; x++ {
		value := big.NewInt(x*x*x - 3*x)
		value.Mod(value.Add(value, curve.B), curve.P)
		if y := new(big.Int).ModSqrt(value, curve.P); y != nil {
			return new(big.Int).Add(big.NewInt(x), curve.P), y
		}
	}
}

// oddCurveKeys are bad public keys for one ECDSA algorithm.
func oddCurveKeys(t *testing.T, name string, algorithm int) []*sampleKey {
	made := newSampleKey(t, "", algorithm)
	curve := made.key.Public().(*ecdsa.PublicKey).Curve.Params()
	size := (curve.BitSize + 7) / 8
	x, y := made.cose(t)[3][1].([]byte), made.cose(t)[4][1].([]byte)
	number := func(data []byte) *big.Int { return new(big.Int).SetBytes(data) }
	fill := func(value *big.Int) []byte { return value.FillBytes(make([]byte, size)) }
	var keys []*sampleKey
	add := func(what string, x, y any, edit func([][2]any) [][2]any) {
		raw := made.cose(t)
		raw[3][1], raw[4][1] = x, y
		if edit != nil {
			raw = edit(raw)
		}
		key := *made
		key.name, key.id, key.raw = name+" key: "+what, newID(), raw
		keys = append(keys, &key)
	}
	add("a point that isn't on the curve", x, fill(new(big.Int).Mod(new(big.Int).Add(number(y), big.NewInt(1)), curve.P)), nil)
	add("the point 0, 0", make([]byte, size), make([]byte, size), nil)
	add("the opposite point", x, fill(new(big.Int).Sub(curve.P, number(y))), nil)
	add("x and y swapped", y, x, nil)
	aboveX, aboveY := abovePrime(curve)
	add("a point of the curve, its x written above the field's prime", fill(aboveX), fill(aboveY), nil)
	add("x and y are the field's prime", fill(curve.P), fill(curve.P), nil)
	add("all bits set", bytes.Repeat([]byte{0xff}, size), bytes.Repeat([]byte{0xff}, size), nil)
	if curve.BitSize%8 != 0 {
		// There is room for the same point written larger, and for bits that the
		// field doesn't have.
		add("x plus the field's prime", fill(new(big.Int).Add(number(x), curve.P)), y, nil)
		add("y plus the field's prime", x, fill(new(big.Int).Add(number(y), curve.P)), nil)
		high := bytes.Clone(x)
		high[0] |= 0x02
		add("x with a bit above the field's size", high, y, nil)
		top := bytes.Clone(y)
		top[0] |= 0x80
		add("y with its first bit set", x, top, nil)
	}
	add(fmt.Sprintf("x of %d bytes", size-1), x[1:], y, nil)
	add(fmt.Sprintf("y of %d bytes", size-1), x, y[1:], nil)
	add(fmt.Sprintf("x of %d bytes, with a zero in front", size+1), append([]byte{0}, x...), y, nil)
	add(fmt.Sprintf("y of %d bytes, with a zero in front", size+1), x, append([]byte{0}, y...), nil)
	add("x and y of no bytes", []byte{}, []byte{}, nil)
	add("y as a sign only", x, y[len(y)-1]&1 == 1, nil)
	add("no y", x, y, func(all [][2]any) [][2]any { return all[:4] })
	add("no curve", x, y, func(all [][2]any) [][2]any { return append(all[:2], all[3:]...) })
	add("the number of P-256", x, y, func(all [][2]any) [][2]any { all[2][1] = 1; return all })
	add("named as ES256", x, y, func(all [][2]any) [][2]any { all[1][1] = -7; return all })
	add("named as ES256, and the number of P-256", x, y, func(all [][2]any) [][2]any { all[1][1], all[2][1] = -7, 1; return all })
	return keys
}

// --- RSA ---

// plainRSA is RSA without the checks of crypto/rsa.
type plainRSA struct{ n, e, d *big.Int }

func (k plainRSA) size() int { return (k.n.BitLen() + 7) / 8 }

// seal raises a whole padded message to the private exponent.
func (k plainRSA) seal(message []byte) []byte {
	value := new(big.Int).SetBytes(message)
	if value.Cmp(k.n) >= 0 {
		panic("the message is larger than the modulus")
	}
	return value.Exp(value, k.d, k.n).FillBytes(make([]byte, k.size()))
}

// newPlainRSA makes a key for any exponent that has an opposite.
func newPlainRSA(bits int, exponent int64) plainRSA {
	e, one := big.NewInt(exponent), big.NewInt(1)
	for {
		p, _ := rand.Prime(rand.Reader, bits/2)
		q, _ := rand.Prime(rand.Reader, bits-bits/2)
		n := new(big.Int).Mul(p, q)
		order := new(big.Int).Mul(new(big.Int).Sub(p, one), new(big.Int).Sub(q, one))
		if d := new(big.Int).ModInverse(e, order); d != nil && n.BitLen() == bits {
			return plainRSA{n, e, d}
		}
	}
}

func fromHex(text string) []byte {
	data, err := hex.DecodeString(text)
	if err != nil {
		panic(err)
	}
	return data
}

// hashHeads is what PKCS #1 puts before a hash: its name, no parameters, and
// the hash's length.
var hashHeads = map[crypto.Hash][]byte{
	crypto.SHA1:   fromHex("3021300906052b0e03021a05000414"),
	crypto.SHA256: fromHex("3031300d060960864801650304020105000420"),
	crypto.SHA384: fromHex("3041300d060960864801650304020205000430"),
	crypto.SHA512: fromHex("3051300d060960864801650304020305000440"),
}

func named(h crypto.Hash, data []byte) []byte {
	return append(bytes.Clone(hashHeads[h]), sum(h, data)...)
}

// blocked is 00 01 ff ... 00 and then the inside, size bytes in all.
func blocked(size int, inside []byte) []byte {
	return slices.Concat([]byte{0, 1}, bytes.Repeat([]byte{0xff}, size-3-len(inside)), []byte{0}, inside)
}

// saltedOptions are the parts of a PSS message that a case can spoil.
type saltedOptions struct {
	hash, mask crypto.Hash
	salt       int
	block      func([]byte)
	message    func([]byte)
}

func salted(bits int, data []byte, o saltedOptions) []byte {
	bits--
	size, hash := (bits+7)/8, sum(o.hash, data)
	salt := make([]byte, o.salt)
	_, _ = rand.Read(salt)
	h := sum(o.hash, slices.Concat(make([]byte, 8), hash, salt))
	block := make([]byte, size-len(h)-1)
	block[len(block)-len(salt)-1] = 1
	copy(block[len(block)-len(salt):], salt)
	if o.block != nil {
		o.block(block)
	}
	var mask []byte
	for count := uint32(0); len(mask) < len(block); count++ {
		mask = append(mask, sum(o.mask, binary.BigEndian.AppendUint32(bytes.Clone(h), count))...)
	}
	for index := range block {
		block[index] ^= mask[index]
	}
	block[0] &= 0xff >> (8*size - bits)
	message := slices.Concat(block, h, []byte{0xbc})
	if o.message != nil {
		o.message(message)
	}
	return message
}

// rsaCases are signatures by the right key over a message padded wrongly, which
// a careless check would take.
func rsaCases(prefix string, key *sampleKey) []change {
	private := key.key.(*rsa.PrivateKey)
	plain := plainRSA{private.N, big.NewInt(int64(private.E)), private.D}
	size := plain.size()
	var cases []change
	add := func(what string, message func(data []byte) []byte) {
		cases = append(cases, change{name: prefix + what, key: key, after: func(p *parts) { p.signature = plain.seal(message(p.signed())) }})
	}
	number := func(what string, value *big.Int) {
		cases = append(cases, change{name: prefix + what, key: key, after: func(p *parts) { p.signature = value.FillBytes(make([]byte, size)) }})
	}
	number("the signature is 1", big.NewInt(1))
	number("the signature is the modulus minus 1", new(big.Int).Sub(plain.n, big.NewInt(1)))
	number("the signature is the modulus", plain.n)
	others := []crypto.Hash{crypto.SHA1, crypto.SHA256, crypto.SHA384, crypto.SHA512}
	if key.algorithm <= -257 {
		add("made here, padded well", func(data []byte) []byte { return blocked(size, named(key.hash, data)) })
		for _, other := range others {
			if other != key.hash {
				add("signed with "+hashNames[other], func(data []byte) []byte { return blocked(size, named(other, data)) })
				add("the right hash under the name of "+hashNames[other], func(data []byte) []byte {
					return blocked(size, append(bytes.Clone(hashHeads[other]), sum(key.hash, data)...))
				})
			}
		}
		add("the hash without its name", func(data []byte) []byte { return blocked(size, sum(key.hash, data)) })
		add("the hash's name without parameters", func(data []byte) []byte {
			head := hashHeads[key.hash]
			// 30 L 30 0d 06 09 name 05 00 04 l becomes 30 L-2 30 0b 06 09 name 04 l.
			short := slices.Concat([]byte{0x30, head[1] - 2, 0x30, head[3] - 2}, head[4:15], head[17:])
			return blocked(size, append(short, sum(key.hash, data)...))
		})
		add("the hash's name with something in the parameters", func(data []byte) []byte {
			head := hashHeads[key.hash]
			odd := slices.Concat([]byte{0x30, head[1] + 8, 0x30, head[3] + 8}, head[4:15], []byte{4, 8, 1, 2, 3, 4, 5, 6, 7, 8}, head[17:])
			return blocked(size, append(odd, sum(key.hash, data)...))
		})
		add("a length written longer", func(data []byte) []byte {
			good := named(key.hash, data)
			return blocked(size, append([]byte{0x30, 0x81}, good[1:]...))
		})
		add("8 bytes of padding, and something after the hash", func(data []byte) []byte {
			good := named(key.hash, data)
			start := append(append([]byte{0, 1, 255, 255, 255, 255, 255, 255, 255, 255}, 0), good...)
			return append(start, bytes.Repeat([]byte{0x5a}, size-len(start))...)
		})
		add("a byte after the hash, inside the padding's length", func(data []byte) []byte { return blocked(size, append(named(key.hash, data), 0)) })
		add("no padding, and something before it", func(data []byte) []byte {
			good := named(key.hash, data)
			return slices.Concat([]byte{0, 1, 0}, bytes.Repeat([]byte{0x5a}, size-4-len(good)), []byte{0}, good)
		})
		for _, each := range []struct {
			what string
			at   int
			to   byte
		}{{"the block's type is 2", 1, 2}, {"the block's type is 0", 1, 0}, {"the first byte is 1", 0, 1}, {"a wrong byte in the padding", 20, 0xfe}, {"a zero in the padding", 20, 0}} {
			add(each.what, func(data []byte) []byte { m := blocked(size, named(key.hash, data)); m[each.at] = each.to; return m })
		}
		add("a byte of padding instead of the zero after it", func(data []byte) []byte {
			good := named(key.hash, data)
			m := blocked(size, good)
			m[size-len(good)-1] = 0xff
			return m
		})
		return cases
	}
	bits := plain.n.BitLen()
	length := key.hash.Size()
	add("made here, padded well", func(data []byte) []byte {
		return salted(bits, data, saltedOptions{hash: key.hash, mask: key.hash, salt: length})
	})
	add("no salt", func(data []byte) []byte { return salted(bits, data, saltedOptions{hash: key.hash, mask: key.hash}) })
	for _, other := range others {
		if other != key.hash {
			add("signed with "+hashNames[other], func(data []byte) []byte {
				return salted(bits, data, saltedOptions{hash: other, mask: other, salt: other.Size()})
			})
			add("a mask made with "+hashNames[other], func(data []byte) []byte {
				return salted(bits, data, saltedOptions{hash: key.hash, mask: other, salt: length})
			})
		}
	}
	for _, each := range []struct {
		what           string
		block, message func([]byte)
	}{
		{what: "the last byte isn't bc", message: func(m []byte) { m[len(m)-1] = 0xcc }},
		{what: "a byte in the padding before the salt", block: func(b []byte) { b[5] = 1 }},
		{what: "no 1 before the salt", block: func(b []byte) { b[len(b)-length-1] = 0 }},
		{what: "a 2 before the salt", block: func(b []byte) { b[len(b)-length-1] = 2 }},
		{what: "a byte of the salt changed", block: func(b []byte) { b[len(b)-1] ^= 1 }},
		{what: "a byte of the hash changed", message: func(m []byte) { m[len(m)-2] ^= 1 }},
	} {
		add(each.what, func(data []byte) []byte {
			return salted(bits, data, saltedOptions{hash: key.hash, mask: key.hash, salt: length, block: each.block, message: each.message})
		})
	}
	add("the first bit set", func(data []byte) []byte {
		for {
			m := salted(bits, data, saltedOptions{hash: key.hash, mask: key.hash, salt: length, message: func(m []byte) { m[0] |= 0x80 }})
			if new(big.Int).SetBytes(m).Cmp(plain.n) < 0 {
				return m
			}
		}
	})
	return cases
}

// oddRSAKeys are bad public keys, each with the signature that its own
// arithmetic asks for.
func oddRSAKeys(name string, algorithm int, hash crypto.Hash) []*sampleKey {
	var keys []*sampleKey
	message := func(bits int, data []byte) []byte {
		if algorithm <= -257 {
			return blocked((bits+7)/8, named(hash, data))
		}
		return salted(bits, data, saltedOptions{hash: hash, mask: hash, salt: hash.Size()})
	}
	add := func(what string, modulus, exponent []byte, sign func(data []byte) []byte) {
		keys = append(keys, &sampleKey{name: name + " key: " + what, algorithm: algorithm, id: newID(), hash: hash,
			raw:   [][2]any{{1, 3}, {3, algorithm}, {-1, modulus}, {-2, exponent}},
			forge: func(p *parts) []byte { return sign(p.signed()) }})
	}
	with := func(key plainRSA) func([]byte) []byte {
		return func(data []byte) []byte { return key.seal(message(key.n.BitLen(), data)) }
	}
	usual := []byte{1, 0, 1}
	good, three := newPlainRSA(2048, 65537), newPlainRSA(2048, 3)
	add("exponent 3", three.n.Bytes(), []byte{3}, with(three))
	// With exponent 1 a signature is the message itself: anyone can write it.
	itself := func(data []byte) []byte { return message(2048, data) }
	add("exponent 1", good.n.Bytes(), []byte{1}, itself)
	add("exponent 0", good.n.Bytes(), []byte{0}, itself)
	add("no exponent", good.n.Bytes(), []byte{}, itself)
	add("an even exponent", good.n.Bytes(), []byte{1, 0, 0}, with(good))
	small := newPlainRSA(1024, 65537)
	add("1024 bits", small.n.Bytes(), usual, with(small))
	if algorithm != -257 {
		return keys
	}
	add("exponent of 4 bytes", good.n.Bytes(), []byte{0, 1, 0, 1}, with(good))
	large := newPlainRSA(2048, 1<<31+11)
	add("an exponent of 32 bits", large.n.Bytes(), large.e.Bytes(), with(large))
	add("an exponent of 9 bytes", good.n.Bytes(), []byte{1, 0, 0, 0, 0, 0, 0, 0, 1}, with(good))
	add("no modulus", []byte{}, usual, with(good))
	add("a modulus of zeros", make([]byte, 256), usual, func([]byte) []byte { return make([]byte, 256) })
	add("a modulus with a zero in front", append([]byte{0}, good.n.Bytes()...), usual, with(good))
	add("modulus 1", []byte{1}, usual, func([]byte) []byte { return []byte{0} })
	// Anyone who sees such a public key can work out the private one.
	for _, bits := range []int{512, 1023} {
		key := newPlainRSA(bits, 65537)
		add(fmt.Sprintf("%d bits", bits), key.n.Bytes(), usual, with(key))
	}
	for {
		prime, _ := rand.Prime(rand.Reader, 2048)
		if d := new(big.Int).ModInverse(big.NewInt(65537), new(big.Int).Sub(prime, big.NewInt(1))); d != nil {
			add("a modulus that is a prime, signed without a private key", prime.Bytes(), usual, with(plainRSA{prime, big.NewInt(65537), d}))
			break
		}
	}
	half, _ := rand.Prime(rand.Reader, 2047)
	even := new(big.Int).Lsh(half, 1)
	add("an even modulus", even.Bytes(), usual, with(plainRSA{even, big.NewInt(65537), new(big.Int).ModInverse(big.NewInt(65537), new(big.Int).Sub(half, big.NewInt(1)))}))
	big4 := newPlainRSA(4096, 65537)
	add("4096 bits", big4.n.Bytes(), usual, with(big4))
	return keys
}

// cubeForgery is Bleichenbacher's forgery: with exponent 3, a number whose cube
// starts like a well padded message is found without the private key. It passes
// where what comes after the hash isn't looked at.
func cubeForgery(p *parts, size int) []byte {
	start := slices.Concat([]byte{0, 1, 255, 255, 255, 255, 255, 255, 255, 255, 0}, named(crypto.SHA256, p.signed()))
	low := new(big.Int).SetBytes(append(bytes.Clone(start), make([]byte, size-len(start))...))
	root := new(big.Int)
	for bit := low.BitLen()/3 + 1; bit >= 0; bit-- {
		root.SetBit(root, bit, 1)
		if new(big.Int).Exp(root, big.NewInt(3), nil).Cmp(low) > 0 {
			root.SetBit(root, bit, 0)
		}
	}
	root.Add(root, big.NewInt(1))
	cube := new(big.Int).Exp(root, big.NewInt(3), nil).FillBytes(make([]byte, size))
	if !bytes.HasPrefix(cube, start) {
		panic("no cube starts like that")
	}
	return root.FillBytes(make([]byte, size))
}

// --- Ed25519 ---

// The curve in plain arithmetic, for points that crypto/ed25519 never makes.
var (
	edPrime    = new(big.Int).Sub(new(big.Int).Lsh(big.NewInt(1), 255), big.NewInt(19))
	edOrder    = number("7237005577332262213973186563042994240857116359379907606001950938285454250989")
	edConstant = new(big.Int).Mod(new(big.Int).Mul(big.NewInt(-121665), new(big.Int).ModInverse(big.NewInt(121666), edPrime)), edPrime)
	edBase     = edPoint{number("15112221349535400772501151409588531511454012693041857206046113283949847762202"), number("46316835694926478169428394003475163141307993866256225615783033603165251855960")}
	edNeutral  = edPoint{big.NewInt(0), big.NewInt(1)}
)

type edPoint struct{ x, y *big.Int }

func (a edPoint) add(b edPoint) edPoint {
	times := func(a, b *big.Int) *big.Int { v := new(big.Int).Mul(a, b); return v.Mod(v, edPrime) }
	cross := times(edConstant, times(times(a.x, b.x), times(a.y, b.y)))
	one := big.NewInt(1)
	x := new(big.Int).Add(times(a.x, b.y), times(a.y, b.x))
	y := new(big.Int).Add(times(a.y, b.y), times(a.x, b.x))
	return edPoint{times(x, new(big.Int).ModInverse(new(big.Int).Add(one, cross), edPrime)), times(y, new(big.Int).ModInverse(new(big.Int).Mod(new(big.Int).Sub(one, cross), edPrime), edPrime))}
}

func (a edPoint) times(scalar *big.Int) edPoint {
	sum := edNeutral
	for bit := scalar.BitLen() - 1; bit >= 0; bit-- {
		sum = sum.add(sum)
		if scalar.Bit(bit) == 1 {
			sum = sum.add(a)
		}
	}
	return sum
}

func little(value *big.Int) []byte {
	data := value.FillBytes(make([]byte, 32))
	slices.Reverse(data)
	return data
}

func fromLittle(data []byte) *big.Int {
	data = bytes.Clone(data)
	slices.Reverse(data)
	return new(big.Int).SetBytes(data)
}

func (a edPoint) bytes() []byte {
	data := little(a.y)
	data[31] |= byte(a.x.Bit(0) << 7)
	return data
}

// edPointAt finds the point with this y, if there is one.
func edPointAt(y *big.Int) (edPoint, bool) {
	square := new(big.Int).Mul(y, y)
	above := new(big.Int).Sub(square, big.NewInt(1))
	below := new(big.Int).Add(new(big.Int).Mul(edConstant, square), big.NewInt(1))
	below.Mod(below, edPrime)
	x := new(big.Int).ModSqrt(new(big.Int).Mod(new(big.Int).Mul(above, new(big.Int).ModInverse(below, edPrime)), edPrime), edPrime)
	return edPoint{x, y}, x != nil
}

// edSmall gives the 8 points of small order, by how often one of order 8 is added.
func edSmall() []edPoint {
	for y := int64(2); ; y++ {
		point, ok := edPointAt(big.NewInt(y))
		if !ok {
			continue
		}
		point = point.times(edOrder)
		if point.times(big.NewInt(4)).y.Cmp(big.NewInt(1)) == 0 {
			continue
		}
		all := []edPoint{edNeutral}
		for range 7 {
			all = append(all, all[len(all)-1].add(point))
		}
		return all
	}
}

func edHash(r, a, data []byte) *big.Int {
	hash := sha512.Sum512(slices.Concat(r, a, data))
	value := fromLittle(hash[:])
	return value.Mod(value, edOrder)
}

func edSecret(key *sampleKey) *big.Int {
	hash := sha512.Sum512(key.key.(ed25519.PrivateKey).Seed())
	hash[0] &= 248
	hash[31] = hash[31]&127 | 64
	return fromLittle(hash[:32])
}

// again changes the counter, which is signed, for another try.
func again(p *parts, count uint32) { binary.BigEndian.PutUint32(p.auth[33:], count) }

// edWithout forges a signature for a public key of small order, without a
// private key: S is 0 and R is one of eight points.
func edWithout(public []byte) func(p *parts) []byte {
	var points [][]byte
	for _, point := range edSmall() {
		points = append(points, point.bytes())
	}
	return func(p *parts) []byte {
		var signature []byte
		for count := uint32(100); count < 200; count++ {
			again(p, count)
			for _, point := range points {
				signature = append(bytes.Clone(point), make([]byte, 32)...)
				if len(public) == 32 && ed25519.Verify(public, p.signed(), signature) {
					return signature
				}
			}
		}
		return signature
	}
}

func eddsaCases(key *sampleKey) []change {
	secret, public := edSecret(key), []byte(key.key.Public().(ed25519.PublicKey))
	small := edSmall()
	above := func(point edPoint) []byte { return little(new(big.Int).Add(point.y, edPrime)) }
	// with signs for R as given, of which only nonce times the base is known.
	with := func(r []byte, nonce *big.Int) func(*parts) {
		return func(p *parts) {
			s := new(big.Int).Mul(edHash(r, public, p.signed()), secret)
			s.Add(s, nonce)
			p.signature = append(bytes.Clone(r), little(s.Mod(s, edOrder))...)
		}
	}
	scalar := func(value *big.Int) func(*parts) {
		return func(p *parts) { copy(p.signature[32:], little(value)) }
	}
	nonce := new(big.Int).SetInt64(1234567)
	point := edBase.times(nonce)
	signed := edNeutral.bytes()
	signed[31] |= 0x80
	cases := []change{
		{name: "S is the group's order", after: scalar(edOrder)},
		{name: "S is 0", after: scalar(new(big.Int))},
		{name: "S with its first bits set", after: func(p *parts) { p.signature[63] |= 0xe0 }},
		{name: "all zeros", after: func(p *parts) { p.signature = make([]byte, 64) }},
		{name: "empty", after: func(p *parts) { p.signature = nil }},
		{name: "R is all ones", after: func(p *parts) { copy(p.signature, bytes.Repeat([]byte{0xff}, 32)) }},
		{name: "made here with a known R", after: with(point.bytes(), nonce)},
		{name: "R is the neutral point, S fits", after: with(edNeutral.bytes(), new(big.Int))},
		{name: "R is the neutral point written above the prime, S fits", after: with(above(edNeutral), new(big.Int))},
		{name: "R is the neutral point written with a sign, S fits", after: with(signed, new(big.Int))},
		{name: "R is of order 2, S fits but for that", after: with(small[4].bytes(), new(big.Int))},
		{name: "R is of order 4 (32 zeros or the like), S fits but for that", after: with(small[2].bytes(), new(big.Int))},
		{name: "R is of order 8, S fits but for that", after: with(small[1].bytes(), new(big.Int))},
		{name: "R plus a point of order 8, S fits but for that", after: with(point.add(small[1]).bytes(), nonce)},
	}
	for index := range cases {
		cases[index].name, cases[index].key = "EdDSA: "+cases[index].name, key
	}
	return cases
}

// oddEdwardsKeys are bad public keys and, where anyone can sign for one, a
// signature that was made that way.
func oddEdwardsKeys(t *testing.T) []*sampleKey {
	made := newSampleKey(t, "", -8)
	public, small := []byte(made.key.Public().(ed25519.PublicKey)), edSmall()
	var keys []*sampleKey
	add := func(what string, x []byte, forge func(*parts) []byte, edit func([][2]any) [][2]any) *sampleKey {
		raw := [][2]any{{1, 1}, {3, -8}, {-1, 6}, {-2, x}}
		if edit != nil {
			raw = edit(raw)
		}
		key := &sampleKey{name: "EdDSA key: " + what, algorithm: -8, id: newID(), key: made.key, raw: raw, forge: forge}
		keys = append(keys, key)
		return key
	}
	without := func(what string, x []byte) { add(what+", signed without a private key", x, edWithout(x), nil) }
	without("all zeros", make([]byte, 32))
	without("the neutral point", edNeutral.bytes())
	signed := edNeutral.bytes()
	signed[31] |= 0x80
	without("the neutral point written with a sign", signed)
	without("the neutral point written above the prime", little(new(big.Int).Add(edPrime, big.NewInt(1))))
	without("the prime, which is 0", little(edPrime))
	without("a point of order 2", small[4].bytes())
	without("a point of order 8", small[1].bytes())
	point, _ := edPointAt(fromLittle(append(bytes.Clone(public[:31]), public[31]&0x7f)))
	if point.x.Bit(0) != uint(public[31]>>7) {
		point.x = new(big.Int).Sub(edPrime, point.x)
	}
	// The equation for a mixed key holds only when the hash is a multiple of 8,
	// or when the check multiplies both sides by 8.
	mixed, secret := point.add(small[1]).bytes(), edSecret(made)
	for _, fits := range []bool{true, false} {
		add(map[bool]string{true: "a good point plus one of order 8, and a hash that is a multiple of 8", false: "a good point plus one of order 8, and another hash"}[fits], mixed, func(p *parts) []byte {
			nonce := big.NewInt(7654321)
			r := edBase.times(nonce).bytes()
			for count := uint32(100); ; count++ {
				again(p, count)
				k := edHash(r, mixed, p.signed())
				if (new(big.Int).And(k, big.NewInt(7)).Sign() == 0) == fits {
					s := new(big.Int).Mul(k, secret)
					return append(bytes.Clone(r), little(s.Mod(s.Add(s, nonce), edOrder))...)
				}
			}
		}, nil)
	}
	add("31 bytes", public[:31], nil, nil)
	add("33 bytes", append(bytes.Clone(public), 0), nil, nil)
	add("no bytes", []byte{}, nil, nil)
	missing := int64(2)
	for ; ; missing++ {
		if _, ok := edPointAt(big.NewInt(missing)); !ok {
			break
		}
	}
	add("not a point", little(big.NewInt(missing)), nil, nil)
	add("another curve's number", public, nil, func(all [][2]any) [][2]any { all[2][1] = 7; return all })
	add("no curve", public, nil, func(all [][2]any) [][2]any { return append(all[:2], all[3]) })
	add("named as ES256", public, nil, func(all [][2]any) [][2]any { all[1][1] = -7; return all })
	return keys
}

// neutralCases sign in with the neutral point as the key, where every S that
// counts as 0 fits.
func neutralCases(key *sampleKey) []change {
	r := func(first []byte, s *big.Int) func(*parts) {
		return func(p *parts) { p.signature = append(bytes.Clone(first), little(s)...) }
	}
	signed := edNeutral.bytes()
	signed[31] |= 0x80
	return []change{
		{name: "S is the group's order instead of 0", key: key, after: r(edNeutral.bytes(), edOrder)},
		{name: "R is the neutral point written above the prime", key: key, after: r(little(new(big.Int).Add(edPrime, big.NewInt(1))), new(big.Int))},
		{name: "R is the neutral point written with a sign", key: key, after: r(signed, new(big.Int))},
		{name: "R is of order 8", key: key, after: r(edSmall()[1].bytes(), new(big.Int))},
	}
}

// --- The stored file ---

// storedCases writes what Go reads from credentials in older or odd shapes to
// stored.tsv, and gives the caller an older file to sign in from.
func storedCases(t *testing.T, state []byte, use func(string, []byte)) {
	table := oracle.Create(t, "passkeys/stored.tsv", "case", "access.json", "error", "credential, as Go writes it next")
	// A state with one device keeps these short.
	var one map[string]json.RawMessage
	var devices []json.RawMessage
	if json.Unmarshal(state, &one) != nil || json.Unmarshal(one["credentials"], &devices) != nil {
		t.Fatal("the state isn't JSON")
	}
	all := devices
	short := func(devices []json.RawMessage) string {
		one["credentials"], _ = json.Marshal(devices)
		one["sessions"], one["invitations"] = json.RawMessage("[]"), json.RawMessage("[]")
		data, err := json.Marshal(one)
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	good := short(all[:1])
	const now, format = `"attestationType":"none","attestationFormat":"none"`, `"attestationType":"none"`
	if strings.Count(good, now) != 1 || strings.Count(good, `"credential":{`) != 1 {
		t.Fatal("a credential has another shape: " + good)
	}
	swap := func(from, to string) string {
		changed := strings.Replace(good, from, to, 1)
		if changed == good {
			t.Fatal("nothing to change: " + from)
		}
		return changed
	}
	kinds := func(text string) string { return swap(now, text) }
	start := func(text string) string { return swap(`"credential":{`, `"credential":{`+text) }
	for _, each := range [][2]string{
		{"as it is now", good},
		{"older: the format in attestationType", kinds(format)},
		{"older: packed in attestationType", kinds(`"attestationType":"packed"`)},
		{"older: fido-u2f in attestationType", kinds(`"attestationType":"fido-u2f"`)},
		{"older: tpm in attestationType, an empty format", kinds(`"attestationType":"tpm","attestationFormat":""`)},
		{"a type that is no format", kinds(`"attestationType":"basic_full"`)},
		{"a type in capitals", kinds(`"attestationType":"NONE"`)},
		{"an unknown type", kinds(`"attestationType":"other"`)},
		{"both", kinds(`"attestationType":"packed","attestationFormat":"none"`)},
		{"a format and no type", kinds(`"attestationFormat":"none"`)},
		{"neither", kinds(`"x":1`)},
		{"the type is null", kinds(`"attestationType":null`)},
		{"the type is a number", kinds(`"attestationType":1`)},
		{"an unknown field in the credential", start(`"extra":{"a":[1]},`)},
		{"an unknown field in the credential's flags", swap(`"flags":{`, `"flags":{"extra":1,`)},
		{"an unknown field in the credential's authenticator", swap(`"authenticator":{`, `"authenticator":{"extra":1,`)},
		{"a field of the credential twice", start(`"id":"AAAA",`)},
		{"a field of the credential in capitals", swap(`"publicKey"`, `"PUBLICKEY"`)},
		{"no public key", swap(`"publicKey"`, `"extra"`)},
		{"no attestation", swap(`"attestation":{`, `"extra":{`)},
		{"an unknown field in the device", swap(`"trust_id"`, `"extra":1,"trust_id"`)},
		{"an unknown field in the file", swap(`{`, `{"extra":1,`)},
	} {
		credential, failed := readStored(t, each[1])
		table.Row(each[0], each[1], failed, credential)
	}

	// Four devices: today's shape, an older one, unknown fields, and both.
	older := make([]json.RawMessage, 4)
	for index := range older {
		var short bytes.Buffer
		if err := json.Compact(&short, all[index]); err != nil {
			t.Fatal(err)
		}
		text := short.String()
		if index&1 == 1 {
			text = strings.Replace(text, now, format, 1)
		}
		if index&2 == 2 {
			text = strings.Replace(text, `"credential":{`, `"credential":{"extra":{"a":[1]},`, 1)
		}
		if index > 0 && text == short.String() {
			t.Fatal("nothing to change in an older file")
		}
		older[index] = json.RawMessage(text)
	}
	use("older", []byte(short(older)))
}

func readStored(t *testing.T, state string) (credential, failed string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "state", "access.json")
	if err := os.Mkdir(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(state), 0o600); err != nil {
		t.Fatal(err)
	}
	opened, err := OpenProtected(OpenOptions{Path: path, Now: sampleTime.Add(time.Minute)})
	if err != nil {
		return "", err.Error()
	}
	defer opened.Store.Close()
	data, err := json.Marshal(opened.Store.state.Credentials[0].Credential)
	if err != nil {
		t.Fatal(err)
	}
	return string(data), ""
}
