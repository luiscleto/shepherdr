package main

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/sha512"
	"fmt"
	"math/big"
	mrand "math/rand"
)

func main() {
	r := mrand.New(mrand.NewSource(7))
	msg := func() []byte { b := make([]byte, r.Intn(200)); r.Read(b); return b }
	row := func(kind string, ok bool, parts ...[]byte) {
		fmt.Printf("%s\t%t", kind, ok)
		for _, p := range parts {
			fmt.Printf("\t%x", p)
		}
		fmt.Println()
	}
	for name, c := range map[string]elliptic.Curve{"p256": elliptic.P256(), "p384": elliptic.P384(), "p521": elliptic.P521()} {
		size := (c.Params().BitSize + 7) / 8
		for i := 0; i < 40; i++ {
			k, _ := ecdsa.GenerateKey(c, rand.Reader)
			m := msg()
			var d []byte
			switch name {
			case "p256":
				h := sha256.Sum256(m)
				d = h[:]
			case "p384":
				h := sha512.Sum384(m)
				d = h[:]
			default:
				h := sha512.Sum512(m)
				d = h[:]
			}
			s, _ := ecdsa.SignASN1(rand.Reader, k, d)
			x := k.X.FillBytes(make([]byte, size))
			y := k.Y.FillBytes(make([]byte, size))
			row(name, true, x, y, d, s)
			// n - s is also right; changed bytes mostly aren't.
			bad := append([]byte{}, s...)
			bad[r.Intn(len(bad))] ^= 1 << r.Intn(8)
			row(name, ecdsa.VerifyASN1(&k.PublicKey, d, bad), x, y, d, bad)
			d2 := append([]byte{}, d...)
			d2[r.Intn(len(d2))] ^= 1
			row(name, ecdsa.VerifyASN1(&k.PublicKey, d2, s), x, y, d2, s)
		}
	}
	for i := 0; i < 40; i++ {
		pub, priv, _ := ed25519.GenerateKey(rand.Reader)
		m := msg()
		s := ed25519.Sign(priv, m)
		row("ed25519", true, pub, m, s)
		bad := append([]byte{}, s...)
		bad[r.Intn(64)] ^= 1 << r.Intn(8)
		row("ed25519", ed25519.Verify(pub, m, bad), pub, m, bad)
		wild := make([]byte, 32)
		r.Read(wild)
		row("ed25519", ed25519.Verify(wild, m, s), wild, m, s)
	}
	for _, size := range []int{1024, 1025, 2047, 2048, 3072, 4096} {
		k, err := rsa.GenerateKey(rand.Reader, size)
		if err != nil {
			panic(err)
		}
		e := big.NewInt(int64(k.E)).Bytes()
		for i, h := range []crypto.Hash{crypto.SHA256, crypto.SHA384, crypto.SHA512} {
			m := msg()
			hh := h.New()
			hh.Write(m)
			d := hh.Sum(nil)
			s, err := rsa.SignPKCS1v15(nil, k, h, d)
			if err != nil {
				panic(err)
			}
			row(fmt.Sprintf("rs%d", i), true, k.N.Bytes(), e, m, s)
			bad := append([]byte{}, s...)
			bad[r.Intn(len(bad))] ^= 1
			row(fmt.Sprintf("rs%d", i), rsa.VerifyPKCS1v15(&k.PublicKey, h, d, bad) == nil, k.N.Bytes(), e, m, bad)
			for _, salt := range []int{0, 7, h.Size(), rsa.PSSSaltLengthAuto} {
				s, err := rsa.SignPSS(rand.Reader, k, h, d, &rsa.PSSOptions{SaltLength: salt})
				if err != nil {
					continue
				}
				row(fmt.Sprintf("ps%d", i), true, k.N.Bytes(), e, m, s)
				bad := append([]byte{}, s...)
				bad[r.Intn(len(bad))] ^= 1
				row(fmt.Sprintf("ps%d", i), rsa.VerifyPSS(&k.PublicKey, h, d, bad, nil) == nil, k.N.Bytes(), e, m, bad)
			}
		}
	}
	// Numbers and whether today's version takes them for primes.
	prime := func(n *big.Int) { row("prime", n.ProbablyPrime(0), n.Bytes()) }
	for i := int64(1); i < 300; i++ {
		prime(big.NewInt(i))
	}
	for _, n := range []int64{2047, 3277, 4033, 4681, 8321, 989, 3239, 5777, 10877, 27971, 29681, 30739, 31631, 39059, 72389, 73919, 75077, 1093 * 1093, 3511 * 3511, 62 * 62 * 4, 59 * 59, 61 * 61, 4294967291, 4294967297} {
		prime(big.NewInt(n))
	}
	for i := 0; i < 12; i++ {
		p, _ := rand.Prime(rand.Reader, 60+i*40)
		q, _ := rand.Prime(rand.Reader, 60+i*40)
		prime(p)
		prime(new(big.Int).Mul(p, p))
		prime(new(big.Int).Mul(p, q))
	}
	for _, b := range []uint{127, 521, 607, 1279, 2203} {
		prime(new(big.Int).Sub(new(big.Int).Lsh(big.NewInt(1), b), big.NewInt(1)))
	}
	for _, b := range []uint{128, 521 + 1, 1024, 1536, 2048} {
		prime(new(big.Int).Sub(new(big.Int).Lsh(big.NewInt(1), b), big.NewInt(1)))
	}
	for i := 0; i < 400; i++ {
		a := big.NewInt(int64(r.Intn(10000))*int64(r.Intn(10000)) + 5)
		n := new(big.Int).Rand(r, new(big.Int).Lsh(big.NewInt(1), uint(8+i)))
		n.SetBit(n, 0, 1)
		fmt.Printf("jacobi\t%d\t%s\t%x\n", big.Jacobi(a, n), a, n.Bytes())
	}
}
