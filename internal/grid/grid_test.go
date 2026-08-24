package grid

import (
	"context"
	"testing"
	"time"

	"campusmicrogrid/internal/alarm"
)

func TestSwitchGearIdempotentOpen(t *testing.T) {
	gear := NewSwitchGear([]string{"B1", "B2"})
	if err := gear.Open("B1"); err != nil {
		t.Fatal(err)
	}
	if err := gear.Open("B1"); err != nil {
		t.Fatal(err)
	}
	if len(gear.Ops()) != 1 {
		t.Fatalf("ops = %d, want 1", len(gear.Ops()))
	}
	if gear.IsClosed("B1") {
		t.Fatal("B1 must be open")
	}
}

func TestControllerIslandReconnect(t *testing.T) {
	alarms := alarm.NewManager(alarm.NewDeduplicator(time.Minute), nil)
	gear := NewSwitchGear([]string{"B1", "B2"})
	sync := NewPhaseSync(50 * time.Millisecond)
	sync.MarkAligned()
	ctrl := NewController(gear, sync, alarms)
	if err := ctrl.Island(context.Background(), []string{"B1", "B2"}); err != nil {
		t.Fatal(err)
	}
	if ctrl.State() != StateIslanded {
		t.Fatalf("state = %v, want islanded", ctrl.State())
	}
	if err := ctrl.Reconnect(context.Background(), []string{"B1", "B2"}); err != nil {
		t.Fatal(err)
	}
	if ctrl.State() != StateGridConnected {
		t.Fatalf("state = %v, want grid-connected", ctrl.State())
	}
}

func TestPhaseSyncAlignedReturnsImmediately(t *testing.T) {
	sync := NewPhaseSync(time.Second)
	sync.MarkAligned()
	if err := sync.Wait(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func TestCanShaveOnlyClosedBreakers(t *testing.T) {
	alarms := alarm.NewManager(alarm.NewDeduplicator(time.Minute), nil)
	gear := NewSwitchGear([]string{"B1", "B2"})
	sync := NewPhaseSync(time.Second)
	ctrl := NewController(gear, sync, alarms)
	if !ctrl.CanShave("B1") {
		t.Fatal("B1 should be shaveable while grid connected")
	}
	if err := ctrl.Island(context.Background(), []string{"B1"}); err != nil {
		t.Fatal(err)
	}
	if ctrl.CanShave("B1") {
		t.Fatal("B1 must not be shaveable while islanded")
	}
}
