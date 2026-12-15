package osc

import "testing"

type option[T any] struct {
	v  T
	ok bool
}

func opt[T any](v T, ok bool) option[T] { return option[T]{v, ok} }

func wantSome[T comparable](t *testing.T, o option[T], want T) {
	t.Helper()
	if !o.ok || o.v != want {
		t.Fatalf("got %v (ok %v), want %v", o.v, o.ok, want)
	}
}

func wantNone[T any](t *testing.T, o option[T]) {
	t.Helper()
	if o.ok {
		t.Fatalf("got %v, want none", o.v)
	}
}

func eq[T comparable](t *testing.T, got, want T) {
	t.Helper()
	if got != want {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func as[T Command](t *testing.T, cmd Command) T {
	t.Helper()
	c, ok := cmd.(T)
	if !ok {
		t.Fatalf("got %T (%v), want %T", cmd, cmd, c)
	}
	return c
}

func wantNil(t *testing.T, cmd Command) {
	t.Helper()
	if cmd != nil {
		t.Fatalf("got %T (%v), want nil", cmd, cmd)
	}
}

func feed(p *Parser, s string) {
	for i := range len(s) {
		p.Next(s[i])
	}
}
