package access

import (
	"crypto/rsa"
	"errors"
	"math/big"
	"slices"

	"github.com/go-webauthn/webauthn/protocol/webauthncose"
)

// maxRSABits is crypto/tls's own limit. Authenticators make RSA keys of up to
// 4096 bits, and testing a far larger modulus for a prime would take minutes.
const maxRSABits = 8192

var (
	errForgeableKey = errors.New("anyone can sign for this passkey's public key")
	errUnusableKey  = errors.New("no signature fits this passkey's public key")

	// The field and the curve constant of Ed25519.
	edPrime = new(big.Int).Sub(new(big.Int).Lsh(big.NewInt(1), 255), big.NewInt(19))
	edD     = new(big.Int).Mod(new(big.Int).Mul(big.NewInt(-121665), new(big.Int).ModInverse(big.NewInt(121666), edPrime)), edPrime)
)

// checkPasskeyKey refuses a public key that can't be used, and one that anyone
// can sign for without its private key. The library checks neither when an
// unattested passkey is trusted, nor the second ever. An elliptic curve or
// Ed25519 key it parses has the algorithm and curve that fit its type, and the
// first is a point of a curve with no weak ones.
func checkPasskeyKey(encoded []byte) error {
	parsed, err := webauthncose.ParsePublicKey(encoded)
	if err != nil {
		return err
	}
	switch key := parsed.(type) {
	case webauthncose.EC2PublicKeyData:
		return nil
	case webauthncose.OKPPublicKeyData:
		return checkEd25519Key(key.XCoord)
	case webauthncose.RSAPublicKeyData:
		return checkRSAKey(&key)
	}
	return errUnusableKey
}

// checkEd25519Key refuses the points whose order divides 8. For them the
// neutral point with 0 is a signature of at least every eighth message.
//
// A point is written as its y and the sign of its x, and like crypto/ed25519
// this takes a y above the prime. On the curve -x² + y² = 1 + dx²y², the order
// is 1 or 2 where y is 1 or -1, 4 where y is 0, and 8 where x² = -y², which
// makes dy⁴ + 2y² = 1.
func checkEd25519Key(point []byte) error {
	littleEndian := slices.Clone(point)
	slices.Reverse(littleEndian)
	littleEndian[0] &= 0x7f
	one := big.NewInt(1)
	y := new(big.Int).SetBytes(littleEndian)
	y2 := new(big.Int).Exp(y, big.NewInt(2), edPrime)
	dy2 := new(big.Int).Mul(edD, y2)
	sum := new(big.Int).Mul(y2, new(big.Int).Add(dy2, big.NewInt(2)))
	if y2.Sign() == 0 || y2.Cmp(one) == 0 || sum.Mod(sum, edPrime).Cmp(one) == 0 {
		return errForgeableKey
	}
	// x² is (y² - 1) / (dy² + 1), a square when their product is one.
	product := new(big.Int).Mul(new(big.Int).Sub(y2, one), dy2.Add(dy2, one))
	if big.Jacobi(product.Mod(product, edPrime), edPrime) != 1 {
		return errUnusableKey
	}
	return nil
}

// checkRSAKey refuses a modulus that is a prime or has a tiny prime factor,
// because its private key then follows from the public one. A sound modulus is
// the product of large primes.
func checkRSAKey(key *webauthncose.RSAPublicKeyData) error {
	modulus := new(big.Int).SetBytes(key.Modulus)
	if modulus.BitLen() > maxRSABits {
		return errUnusableKey
	}
	// Sign-in verifies this way. It finds a signature wrong only after it took
	// the key's algorithm, which parsing doesn't look at, and the key itself.
	if _, err := key.Verify(nil, make([]byte, (modulus.BitLen()+7)/8)); !errors.Is(err, rsa.ErrVerification) {
		return errors.Join(errUnusableKey, err)
	}
	for factor := int64(3); factor < 1000; factor += 2 {
		if new(big.Int).Mod(modulus, big.NewInt(factor)).Sign() == 0 {
			return errForgeableKey
		}
	}
	// A prime passes every round of this test, so none beyond the Baillie-PSW
	// test, which 0 leaves, is needed to refuse one. More rounds could only save
	// a sound modulus taken for a prime, and no product of primes is known that
	// passes this one.
	if modulus.ProbablyPrime(0) {
		return errForgeableKey
	}
	return nil
}
