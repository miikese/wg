package realtime

import (
	"context"
	"io"
	"log/slog"
	"sync"
	"testing"
)

func TestConnectionCapsAreAtomicAndReleased(t *testing.T) {
	h := NewHandler(context.Background(), nil, nil, nil, slog.New(slog.NewTextHandler(io.Discard, nil))).WithLimits(4, 2)
	defer h.cancel()
	var wg sync.WaitGroup
	for range 40 {
		wg.Add(1)
		go func() { defer wg.Done(); h.reserveSocket("a") }()
	}
	wg.Wait()
	if h.activeSockets != 2 || h.playerSockets["a"] != 2 {
		t.Fatal("per-player cap exceeded", h.activeSockets)
	}
	if !h.reserveSocket("b") || !h.reserveSocket("c") || h.reserveSocket("d") {
		t.Fatal("global connection cap violated")
	}
	h.releaseSocket("b")
	if !h.reserveSocket("d") {
		t.Fatal("released reservation leaked")
	}
	h.releaseSocket("a")
	h.releaseSocket("a")
	if _, ok := h.playerSockets["a"]; ok {
		t.Fatal("player reservation leaked")
	}
	h.cancel()
	if h.reserveSocket("e") {
		t.Fatal("cancelled gateway admitted a connection")
	}
}
