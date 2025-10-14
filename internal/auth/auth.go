package auth

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// Claims captures relevant JWT claims and a permissive roles field for future authz.
type Claims struct {
	Sub   string
	Roles []string
	jwt.RegisteredClaims
}

// KeyStore resolves keys by kid for signature verification.
type KeyStore interface {
	GetPublicKey(ctx context.Context, kid string) (any, error)
	Ready(ctx context.Context) bool
}

// Validator validates JWTs against issuer/audience/exp and allowed algorithms.
type Validator struct {
	Issuer      string
	Audience    string
	AllowedAlgs map[string]struct{}
	Leeway      time.Duration
	Keys        KeyStore
}

func NewValidator(issuer, audience string, allowedAlgs []string, leeway time.Duration, ks KeyStore) *Validator {
	m := make(map[string]struct{}, len(allowedAlgs))
	for _, a := range allowedAlgs {
		m[a] = struct{}{}
	}
	return &Validator{Issuer: issuer, Audience: audience, AllowedAlgs: m, Leeway: leeway, Keys: ks}
}

func (v *Validator) ParseAndValidate(ctx context.Context, tokenStr string) (*Claims, error) {
	if tokenStr == "" {
		return nil, errors.New("empty token")
	}
	parser := jwt.NewParser(jwt.WithValidMethods(v.validAlgs()), jwt.WithLeeway(v.Leeway))

	claims := &Claims{}
	token, err := parser.ParseWithClaims(tokenStr, claims, func(t *jwt.Token) (any, error) {
		kid, _ := t.Header["kid"].(string)
		if kid == "" {
			return nil, errors.New("missing kid")
		}
		return v.Keys.GetPublicKey(ctx, kid)
	})
	if err != nil {
		return nil, fmt.Errorf("parse token: %w", err)
	}
	if !token.Valid {
		return nil, errors.New("invalid token")
	}
	if claims.Issuer != v.Issuer {
		return nil, errors.New("invalid issuer")
	}
	if v.Audience != "" {
		ok := false
		for _, a := range claims.Audience {
			if a == v.Audience {
				ok = true
				break
			}
		}
		if !ok {
			return nil, errors.New("invalid audience")
		}
	}
	return claims, nil
}

func (v *Validator) validAlgs() []string {
	out := make([]string, 0, len(v.AllowedAlgs))
	for a := range v.AllowedAlgs {
		out = append(out, a)
	}
	return out
}

// Middleware validates Authorization: Bearer <token> and injects Claims in context.
func (v *Validator) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hdr := r.Header.Get("Authorization")
		if hdr == "" || !strings.HasPrefix(hdr, "Bearer ") {
			http.Error(w, `{"error":"missing bearer"}`, http.StatusUnauthorized)
			return
		}
		tokenStr := strings.TrimPrefix(hdr, "Bearer ")
		claims, err := v.ParseAndValidate(r.Context(), tokenStr)
		if err != nil {
			http.Error(w, `{"error":"unauthorized"}`, http.StatusUnauthorized)
			return
		}
		ctx := WithClaims(r.Context(), claims)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

type ctxKey int

const claimsKey ctxKey = 1

func WithClaims(ctx context.Context, c *Claims) context.Context {
	return context.WithValue(ctx, claimsKey, c)
}
func FromContext(ctx context.Context) (*Claims, bool) {
	c, ok := ctx.Value(claimsKey).(*Claims)
	return c, ok
}
