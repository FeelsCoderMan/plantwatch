package tokens_test

import (
	"crypto/x509"
	"encoding/pem"
	"errors"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/go-cmp/cmp"

	"github.com/FeelsCoderMan/plantwatch/backend/internal/adapter/tokens"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/domain/access"
	"github.com/FeelsCoderMan/plantwatch/backend/internal/testutil/testtokens"
)

// The verifier trusts only the identity service's access tokens: RS256 with
// its key, unexpired, issued by it for this backend. Everything else, forged
// or merely wrong, is access.ErrInvalidToken.
func TestRS256_Verify(t *testing.T) {
	identity := testtokens.New()
	stranger := testtokens.New()
	caps := []access.Capability{access.ReadSensor, access.WriteRelay}
	valid := testtokens.AccessClaims("operator", caps, 5*time.Minute)
	with := func(change func(*testtokens.Claims)) testtokens.Claims {
		c := valid
		change(&c)
		return c
	}

	tests := map[string]struct {
		token   func(t *testing.T) string
		want    access.Identity
		refused bool
	}{
		"an access token from the identity service": {
			token: func(t *testing.T) string { return identity.Sign(t, valid) },
			want:  access.Identity{Username: "operator", Capabilities: caps},
		},
		"signed with another key": {
			token:   func(t *testing.T) string { return stranger.Sign(t, valid) },
			refused: true,
		},
		"HS256, keyed with the public key (algorithm confusion)": {
			token: func(t *testing.T) string {
				return sign(t, jwt.SigningMethodHS256, identity.PublicKeyPEM(), testtokens.MapClaims(valid))
			},
			refused: true,
		},
		"unsigned (alg none)": {
			token: func(t *testing.T) string {
				return sign(t, jwt.SigningMethodNone, jwt.UnsafeAllowNoneSignatureType, testtokens.MapClaims(valid))
			},
			refused: true,
		},
		"without an expiry": {
			token: func(t *testing.T) string {
				claims := testtokens.MapClaims(valid)
				delete(claims, "exp")
				return sign(t, jwt.SigningMethodRS256, identity.PrivateKey(), claims)
			},
			refused: true,
		},
		"expired beyond the leeway": {
			token: func(t *testing.T) string {
				return identity.Sign(t, with(func(c *testtokens.Claims) { c.TTL = -time.Minute }))
			},
			refused: true,
		},
		"issued by someone else": {
			token: func(t *testing.T) string {
				return identity.Sign(t, with(func(c *testtokens.Claims) { c.Issuer = "someone-else" }))
			},
			refused: true,
		},
		"meant for another service": {
			token: func(t *testing.T) string {
				return identity.Sign(t, with(func(c *testtokens.Claims) { c.Audience = "another-service" }))
			},
			refused: true,
		},
		"a refresh token": {
			token: func(t *testing.T) string {
				return identity.Sign(t, with(func(c *testtokens.Claims) { c.TokenType = "refresh" }))
			},
			refused: true,
		},
		"not a token at all": {
			token:   func(*testing.T) string { return "not-a-token" },
			refused: true,
		},
	}

	verifier, err := tokens.NewRS256(identity.PublicKeyPEM())
	if err != nil {
		t.Fatalf("NewRS256: %v", err)
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			got, err := verifier.Verify(tc.token(t))
			if tc.refused {
				if !errors.Is(err, access.ErrInvalidToken) {
					t.Fatalf("Verify: want access.ErrInvalidToken, got %v", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("Verify: %v", err)
			}
			got.ExpiresAt = time.Time{} // compared below, against now
			if diff := cmp.Diff(tc.want, got); diff != "" {
				t.Fatalf("identity mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

func TestRS256_ExpiresAtComesFromTheToken(t *testing.T) {
	identity := testtokens.New()
	verifier, err := tokens.NewRS256(identity.PublicKeyPEM())
	if err != nil {
		t.Fatalf("NewRS256: %v", err)
	}

	id, err := verifier.Verify(identity.Access(t, "viewer", nil, 5*time.Minute))
	if err != nil {
		t.Fatalf("Verify: %v", err)
	}

	if left := time.Until(id.ExpiresAt); left < 4*time.Minute || left > 5*time.Minute {
		t.Fatalf("ExpiresAt is %v away, want about 5 minutes", left)
	}
}

func TestNewRS256_RefusesWhatIsntAnRSAPublicKey(t *testing.T) {
	tests := map[string][]byte{
		"empty":         nil,
		"not PEM":       []byte("not a key"),
		"a private key": privateKeyPEM(t),
	}
	for name, key := range tests {
		t.Run(name, func(t *testing.T) {
			if _, err := tokens.NewRS256(key); err == nil {
				t.Fatal("NewRS256: want an error")
			}
		})
	}
}

// sign signs claims with any method and key, for forged tokens.
func sign(t *testing.T, method jwt.SigningMethod, key any, claims jwt.MapClaims) string {
	t.Helper()
	signed, err := jwt.NewWithClaims(method, claims).SignedString(key)
	if err != nil {
		t.Fatalf("sign forged token: %v", err)
	}
	return signed
}

// privateKeyPEM is a PEM private key, which a verifier must refuse.
func privateKeyPEM(t *testing.T) []byte {
	t.Helper()
	der, err := x509.MarshalPKCS8PrivateKey(testtokens.New().PrivateKey())
	if err != nil {
		t.Fatalf("encode private key: %v", err)
	}
	return pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der})
}
