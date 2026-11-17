package auth

import (
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

func TestTokens(t *testing.T) {
	tokens, err := NewTokens(strings.Repeat("k", 32), time.Minute, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	player, err := randomID()
	if err != nil {
		t.Fatal(err)
	}
	family, err := randomID()
	if err != nil {
		t.Fatal(err)
	}
	pair, claims, err := tokens.pair(player, family)
	if err != nil {
		t.Fatal(err)
	}
	if claims.Family != family || pair.ExpiresIn != 60 {
		t.Fatal("incorrect token metadata")
	}
	for _, tc := range []struct {
		raw, use string
		valid    bool
	}{
		{pair.AccessToken, "access", true}, {pair.RefreshToken, "refresh", true},
		{pair.AccessToken, "refresh", false}, {pair.RefreshToken, "access", false},
		{pair.AccessToken + "x", "access", false}, {"garbage", "access", false},
	} {
		got, parseErr := tokens.Parse(tc.raw, tc.use)
		if (parseErr == nil) != tc.valid || (tc.valid && got.Subject != player) {
			t.Fatalf("parse %s: %v", tc.use, parseErr)
		}
	}
	for _, change := range []func(*Claims){
		func(c *Claims) { c.ExpiresAt = jwt.NewNumericDate(time.Now().Add(-time.Second)) },
		func(c *Claims) { c.Issuer = "foreign" }, func(c *Claims) { c.Audience = jwt.ClaimStrings{"foreign"} },
		func(c *Claims) { c.Subject = "not-a-uuid" }, func(c *Claims) { c.ExpiresAt = nil },
		func(c *Claims) { c.IssuedAt = jwt.NewNumericDate(time.Now().Add(time.Hour)) },
	} {
		_, original, signErr := tokens.sign(player, "", "access", time.Minute)
		if signErr != nil {
			t.Fatal(signErr)
		}
		change(original)
		raw, signErr := jwt.NewWithClaims(jwt.SigningMethodHS256, original).SignedString(tokens.key)
		if signErr != nil {
			t.Fatal(signErr)
		}
		if _, parseErr := tokens.Parse(raw, "access"); parseErr == nil {
			t.Fatal("invalid claims accepted")
		}
	}
	raw, err := jwt.NewWithClaims(jwt.SigningMethodHS384, claims).SignedString(tokens.key)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tokens.Parse(raw, "refresh"); err == nil {
		t.Fatal("wrong signing algorithm accepted")
	}
	other, err := NewTokens(strings.Repeat("z", 32), time.Minute, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := other.Parse(pair.AccessToken, "access"); err == nil {
		t.Fatal("wrong signing key accepted")
	}
}
