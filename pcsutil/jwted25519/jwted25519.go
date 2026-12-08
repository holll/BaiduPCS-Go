package jwted25519

import (
	"crypto/ed25519"

	"github.com/golang-jwt/jwt/v5"
)

// SigningMethodEd25519 implements the legacy ED25519 JWT algorithm name.
// The signature format is the same as EdDSA, but existing tokens use ED25519.
type SigningMethodEd25519 struct{}

var SigningMethodED25519 = &SigningMethodEd25519{}

func init() {
	jwt.RegisterSigningMethod(SigningMethodED25519.Alg(), func() jwt.SigningMethod {
		return SigningMethodED25519
	})
}

func (*SigningMethodEd25519) Alg() string {
	return "ED25519"
}

func (*SigningMethodEd25519) Sign(signingString string, key any) ([]byte, error) {
	privkey, ok := key.(ed25519.PrivateKey)
	if !ok {
		return nil, jwt.ErrInvalidKeyType
	}
	if len(privkey) != ed25519.PrivateKeySize {
		return nil, jwt.ErrInvalidKey
	}
	return ed25519.Sign(privkey, []byte(signingString)), nil
}

func (*SigningMethodEd25519) Verify(signingString string, signature []byte, key any) error {
	pubkey, ok := key.(ed25519.PublicKey)
	if !ok {
		return jwt.ErrInvalidKeyType
	}
	if len(pubkey) != ed25519.PublicKeySize {
		return jwt.ErrInvalidKey
	}
	if !ed25519.Verify(pubkey, []byte(signingString), signature) {
		return jwt.ErrSignatureInvalid
	}
	return nil
}
