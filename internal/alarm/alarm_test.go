package alarm

import (
	"context"
	"testing"
	"time"
)

func TestRaiseAndDedup(t *testing.T) {
	dedup := NewDeduplicator(time.Minute)
	manager := NewManager(dedup, nil)
	ctx := context.Background()
	if err := manager.Raise(ctx, Event{Source: "storage", Kind: "switch-failure", Message: "apply failed"}); err != nil {
		t.Fatal(err)
	}
	if manager.Count() != 1 {
		t.Fatalf("count = %d, want 1", manager.Count())
	}
	if err := manager.Raise(ctx, Event{Source: "storage", Kind: "switch-failure", Message: "apply failed"}); err != nil {
		t.Fatal(err)
	}
	if manager.Count() != 1 {
		t.Fatalf("dedup failed, count = %d", manager.Count())
	}
	if err := manager.Raise(ctx, Event{Source: "grid", Kind: "island", Message: "islanded"}); err != nil {
		t.Fatal(err)
	}
	if manager.Count() != 2 {
		t.Fatalf("count = %d, want 2", manager.Count())
	}
}

func TestNotifierReceivesEvents(t *testing.T) {
	notifier := NewLogNotifier()
	manager := NewManager(NewDeduplicator(time.Minute), notifier)
	if err := manager.Raise(context.Background(), Event{Source: "grid", Kind: "sync-failure", Message: "timeout"}); err != nil {
		t.Fatal(err)
	}
	if notifier.Len() != 1 {
		t.Fatalf("notifier len = %d, want 1", notifier.Len())
	}
}

func TestDedupWindowExpiry(t *testing.T) {
	dedup := NewDeduplicator(10 * time.Millisecond)
	manager := NewManager(dedup, nil)
	ctx := context.Background()
	event := Event{Source: "meter", Kind: "conn", Message: "leak"}
	if err := manager.Raise(ctx, event); err != nil {
		t.Fatal(err)
	}
	if err := manager.Raise(ctx, event); err != nil {
		t.Fatal(err)
	}
	if manager.Count() != 1 {
		t.Fatalf("count = %d, want 1", manager.Count())
	}
	time.Sleep(30 * time.Millisecond)
	if err := manager.Raise(ctx, event); err != nil {
		t.Fatal(err)
	}
	if manager.Count() != 2 {
		t.Fatalf("count = %d, want 2 after window", manager.Count())
	}
}
