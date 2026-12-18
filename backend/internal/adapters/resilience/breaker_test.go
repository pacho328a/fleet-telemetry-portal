package resilience

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestOpensAfterFailuresAndRecovers(t *testing.T) {
	b := New("t", 20*time.Millisecond)
	calls := 0
	fail := func() error { calls++; return errors.New("down") }
	for range 8 {
		_ = b.Do(fail)
	}
	if calls != 5 || b.State() != "open" {
		t.Fatalf("calls=%d state=%s", calls, b.State())
	}
	time.Sleep(30 * time.Millisecond)
	if err := b.Do(func() error { return nil }); err != nil || b.State() != "closed" {
		t.Fatalf("err=%v state=%s", err, b.State())
	}
}

func TestClientCancellationDoesNotOpen(t *testing.T) {
	b := New("t", time.Second)
	for range 10 {
		_ = b.Do(func() error { return context.Canceled })
	}
	if b.State() != "closed" {
		t.Fatal("opened by client cancellations")
	}
}
