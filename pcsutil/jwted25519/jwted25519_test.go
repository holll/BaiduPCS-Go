package jwted25519

import (
	"crypto/ed25519"
	"encoding/base64"
	"errors"
	"testing"

	"github.com/golang-jwt/jwt/v5"
)

func TestLegacyToken(t *testing.T) {
	key := ed25519.NewKeyFromSeed(make([]byte, ed25519.SeedSize))
	public := key.Public().(ed25519.PublicKey)
	token := jwt.NewWithClaims(SigningMethodED25519, jwt.MapClaims{"sub": "fixture"})
	got, err := token.SignedString(key)
	if err != nil {
		t.Fatal(err)
	}
	encode := base64.RawURLEncoding.EncodeToString
	message := encode([]byte(`{"alg":"ED25519","typ":"JWT"}`)) + "." + encode([]byte(`{"sub":"fixture"}`))
	want := message + "." + encode(ed25519.Sign(key, []byte(message)))
	if got != want {
		t.Fatalf("%s does not match legacy token %s", got, want)
	}
	parsed, err := jwt.Parse(want, func(*jwt.Token) (any, error) { return public, nil }, jwt.WithValidMethods([]string{"ED25519"}))
	if err != nil || !parsed.Valid {
		t.Fatalf("legacy token rejected: %v", err)
	}
	if _, err := SigningMethodED25519.Sign(message, ed25519.PrivateKey{}); !errors.Is(err, jwt.ErrInvalidKey) {
		t.Fatalf("invalid private key: got %v", err)
	}
	if err := SigningMethodED25519.Verify(message, nil, ed25519.PublicKey{}); !errors.Is(err, jwt.ErrInvalidKey) {
		t.Fatalf("invalid public key: got %v", err)
	}
}
