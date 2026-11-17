package auth

import (
	"crypto/rand"
	"fmt"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

const issuer = "project-mission"
const audience = "project-mission-client"

// Claims adds the token purpose and session family to registered JWT claims.
type Claims struct {
	Use    string `json:"token_use"`
	Family string `json:"family_id,omitempty"`
	jwt.RegisteredClaims
}

// TokenPair is the public authentication response.
type TokenPair struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	TokenType    string `json:"token_type"`
	ExpiresIn    int64  `json:"expires_in"`
}

// Tokens signs and validates access and refresh JWTs.
type Tokens struct {
	key                   []byte
	accessTTL, refreshTTL time.Duration
}

// NewTokens constructs a signer with an environment-managed key.
func NewTokens(key string, accessTTL, refreshTTL time.Duration) (*Tokens, error) {
	if len(key) < 32 || accessTTL < time.Second || refreshTTL <= accessTTL {
		return nil, ErrInvalid
	}
	return &Tokens{key: []byte(key), accessTTL: accessTTL, refreshTTL: refreshTTL}, nil
}

func randomID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16]), nil
}

func (t *Tokens) sign(player, family, use string, ttl time.Duration) (string, *Claims, error) {
	id, err := randomID()
	if err != nil {
		return "", nil, err
	}
	now := time.Now().UTC()
	claims := &Claims{Use: use, Family: family, RegisteredClaims: jwt.RegisteredClaims{
		Issuer: issuer, Subject: player, Audience: jwt.ClaimStrings{audience}, ID: id,
		IssuedAt: jwt.NewNumericDate(now), NotBefore: jwt.NewNumericDate(now), ExpiresAt: jwt.NewNumericDate(now.Add(ttl)),
	}}
	raw, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(t.key)
	return raw, claims, err
}

func (t *Tokens) pair(player, family string) (TokenPair, *Claims, error) {
	access, _, err := t.sign(player, "", "access", t.accessTTL)
	if err != nil {
		return TokenPair{}, nil, err
	}
	refresh, claims, err := t.sign(player, family, "refresh", t.refreshTTL)
	return TokenPair{AccessToken: access, RefreshToken: refresh, TokenType: "Bearer", ExpiresIn: int64(t.accessTTL / time.Second)}, claims, err
}

// Parse validates the signature, expiry, issuer, audience, and token purpose.
func (t *Tokens) Parse(raw, use string) (*Claims, error) {
	if len(raw) > 4096 {
		return nil, ErrUnauthorized
	}
	claims := &Claims{}
	token, err := jwt.ParseWithClaims(raw, claims, func(_ *jwt.Token) (any, error) { return t.key, nil },
		jwt.WithValidMethods([]string{"HS256"}), jwt.WithIssuer(issuer), jwt.WithAudience(audience), jwt.WithExpirationRequired(), jwt.WithIssuedAt())
	if err != nil || !token.Valid || claims.Use != use || !validID(claims.Subject) || !validID(claims.ID) || claims.IssuedAt == nil || claims.NotBefore == nil || (use == "refresh" && !validID(claims.Family)) {
		return nil, ErrUnauthorized
	}
	return claims, nil
}

func validID(id string) bool {
	if len(id) != 36 {
		return false
	}
	for i, c := range id {
		if i == 8 || i == 13 || i == 18 || i == 23 {
			if c != '-' {
				return false
			}
			continue
		}
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f')) {
			return false
		}
	}
	return true
}
