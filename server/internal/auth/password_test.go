package auth

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func TestPasswords(t *testing.T) {
	p := NewPasswords(1)
	ctx := context.Background()
	first, err := p.Hash(ctx, " correct horse battery ")
	if err != nil {
		t.Fatal(err)
	}
	second, err := p.Hash(ctx, " correct horse battery ")
	if err != nil {
		t.Fatal(err)
	}
	if first == second || strings.Contains(first, "horse") {
		t.Fatal("password hashes must be salted and opaque")
	}
	for _, tc := range []struct {
		password, hash string
		want           bool
	}{
		{" correct horse battery ", first, true}, {"correct horse battery", first, false},
		{"wrong password", first, false}, {" correct horse battery ", "$argon2id$v=19$m=999999999,t=2,p=1$x$y", false},
		{" correct horse battery ", "broken", false},
	} {
		ok, verifyErr := p.Verify(ctx, tc.password, tc.hash)
		if ok != tc.want || (tc.want && verifyErr != nil) {
			t.Fatalf("verify = %v, %v", ok, verifyErr)
		}
	}
	for _, password := range []string{"short", strings.Repeat("a", 129)} {
		if _, err := p.Hash(ctx, password); !errors.Is(err, ErrInvalid) {
			t.Fatalf("invalid password: %v", err)
		}
	}
	p.slots <- struct{}{}
	if _, err := p.Hash(ctx, "correct horse battery"); !errors.Is(err, ErrBusy) {
		t.Fatalf("expected busy: %v", err)
	}
	<-p.slots
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := p.Hash(cancelled, "correct horse battery"); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected cancellation: %v", err)
	}
}
