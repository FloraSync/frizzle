package auth

import (
	"crypto/rand"
	"crypto/rsa"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

func genKeys(t *testing.T) (*rsa.PrivateKey, *rsa.PublicKey) {
	t.Helper()
	k, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("gen key: %v", err)
	}
	return k, &k.PublicKey
}

func TestValidator_IssAudExp(t *testing.T) {
	priv, pub := genKeys(t)
	ks := NewMapKeyStore()
	ks.Put("kid1", pub)
	v := NewValidator("iss", "aud", []string{"RS256"}, 5*time.Second, ks)

	now := time.Now()
	claims := jwt.RegisteredClaims{
		Issuer:    "iss",
		Audience:  []string{"aud"},
		ExpiresAt: jwt.NewNumericDate(now.Add(1 * time.Minute)),
		IssuedAt:  jwt.NewNumericDate(now),
	}
	token := jwt.NewWithClaims(jwt.SigningMethodRS256, claims)
	token.Header["kid"] = "kid1"
	s, err := token.SignedString(priv)
	if err != nil {
		t.Fatalf("sign: %v", err)
	}

	if _, err := v.ParseAndValidate(nil, s); err != nil {
		t.Fatalf("validate: %v", err)
	}
}

func TestValidator_RejectWrongIssuer(t *testing.T) {
	priv, pub := genKeys(t)
	ks := NewMapKeyStore()
	ks.Put("kid1", pub)
	v := NewValidator("right-iss", "aud", []string{"RS256"}, 0, ks)

	claims := jwt.RegisteredClaims{
		Issuer:    "wrong-iss",
		Audience:  []string{"aud"},
		ExpiresAt: jwt.NewNumericDate(time.Now().Add(1 * time.Minute)),
	}
	token := jwt.NewWithClaims(jwt.SigningMethodRS256, claims)
	token.Header["kid"] = "kid1"
	s, _ := token.SignedString(priv)
	if _, err := v.ParseAndValidate(nil, s); err == nil {
		t.Fatalf("expected error for wrong issuer")
	}
}

func TestValidator_RejectWrongAudience(t *testing.T) {
	priv, pub := genKeys(t)
	ks := NewMapKeyStore()
	ks.Put("kid1", pub)
	v := NewValidator("iss", "aud", []string{"RS256"}, 0, ks)

	claims := jwt.RegisteredClaims{
		Issuer:    "iss",
		Audience:  []string{"other"},
		ExpiresAt: jwt.NewNumericDate(time.Now().Add(1 * time.Minute)),
	}
	token := jwt.NewWithClaims(jwt.SigningMethodRS256, claims)
	token.Header["kid"] = "kid1"
	s, _ := token.SignedString(priv)
	if _, err := v.ParseAndValidate(nil, s); err == nil {
		t.Fatalf("expected error for wrong audience")
	}
}

func TestMapKeyStore_Interface(t *testing.T) {
	priv, pub := genKeys(t)
	_ = priv
	ks := NewMapKeyStore()
	if ks.Ready(nil) {
		t.Fatalf("expected not ready with no keys")
	}
	ks.Put("kid", pub)
	if !ks.Ready(nil) {
		t.Fatalf("expected ready after putting a key")
	}
}
