package access

import (
	"errors"
	"time"

	"github.com/go-webauthn/webauthn/protocol/webauthncose"
)

// SideNow is the time for a manager that was made without a clock.
var SideNow func() time.Time

// SideExpire ends what is over, as the manager does each second by itself.
func SideExpire(m *Manager) error {
	runtimes, err := m.expireNow()
	WaitRuntimes(runtimes)
	return err
}

// SideKey is today's answer to a public key: what is wrong with it, and
// whether a signature fits.
func SideKey(encoded, message, signature []byte) (trouble string, fits bool) {
	switch err := checkPasskeyKey(encoded); {
	case errors.Is(err, errForgeableKey):
		trouble = "forgeable"
	case err != nil:
		trouble = "unusable"
	}
	parsed, err := webauthncose.ParsePublicKey(encoded)
	if err != nil {
		return trouble, false
	}
	fits, err = webauthncose.VerifySignature(parsed, message, signature)
	return trouble, fits && err == nil
}

// SideNeverOffered tells whether a key is for ES256K, or for RSA with SHA-1.
func SideNeverOffered(encoded []byte) bool {
	parsed, _ := webauthncose.ParsePublicKey(encoded)
	switch key := parsed.(type) {
	case webauthncose.RSAPublicKeyData:
		return key.Algorithm == int64(webauthncose.AlgRS1)
	case webauthncose.EC2PublicKeyData:
		return key.Algorithm == int64(webauthncose.AlgES256K)
	}
	return false
}
