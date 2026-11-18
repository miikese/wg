package world

import (
	"context"
	"testing"
	"time"
)

func TestWorldObserver(t *testing.T) {
	c := testContent(t)
	clock, err := NewClock(time.Now(), 24*time.Minute, c.Clock)
	if err != nil {
		t.Fatal(err)
	}
	observed := make(chan time.Duration, 4)
	w, err := StartObserved(context.Background(), c, clock, func(work time.Duration, players int) {
		if players != 0 {
			t.Error("unexpected members", players)
		}
		select {
		case observed <- work:
		default:
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	select {
	case work := <-observed:
		if work <= 0 {
			t.Fatal("invalid work duration", work)
		}
	case <-time.After(time.Second):
		t.Fatal("tick observer not invoked")
	}
}
