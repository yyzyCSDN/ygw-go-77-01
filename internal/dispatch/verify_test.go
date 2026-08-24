package dispatch_test

import (
	"context"
	"testing"
	"time"

	"campusmicrogrid/internal/alarm"
	"campusmicrogrid/internal/dispatch"
	"campusmicrogrid/internal/grid"
	"campusmicrogrid/internal/pv"
	"campusmicrogrid/internal/storage"
)

type silentDevice struct {
	ack chan bool
}

func (d *silentDevice) Apply(ctx context.Context, m storage.Mode) error {
	return nil
}

func (d *silentDevice) Ack(ctx context.Context) bool {
	select {
	case <-ctx.Done():
		return false
	case <-d.ack:
		return true
	}
}

func TestDispatchWaitTimeoutCancelled(t *testing.T) {
	alarms := alarm.NewManager(alarm.NewDeduplicator(time.Minute), nil)
	device := &silentDevice{ack: make(chan bool)}
	storageCtrl := storage.NewController(device, 800, alarms)
	pvCtrl := pv.NewController(500)
	gear := grid.NewSwitchGear([]string{"B1"})
	sync := grid.NewPhaseSync(time.Second)
	sync.MarkAligned()
	gridCtrl := grid.NewController(gear, sync, alarms)
	executor := dispatch.NewExecutor(storageCtrl, pvCtrl, gridCtrl, 80*time.Millisecond)
	plan := dispatch.Plan{Commands: []dispatch.Command{{Kind: "storage", Mode: "discharge"}}}
	done := make(chan error, 1)
	go func() {
		done <- executor.Execute(context.Background(), plan)
	}()
	select {
	case <-done:
	case <-time.After(600 * time.Millisecond):
		t.Fatal("dispatch execute must return after the ack timeout")
	}
	state := executor.State()
	if state == "dispatching" || state == "executing" {
		t.Fatalf("dispatch stuck in %s after timeout", state)
	}
	close(device.ack)
}
